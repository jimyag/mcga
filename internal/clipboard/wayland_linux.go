package clipboard

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

// Wayland tells only the focused window about the clipboard, so GTK's clipboard
// is silent in a background app. The data-control protocol exists for clipboard
// managers. This is a client for just that protocol, on a connection of its own.

// ownMIME marks this app's own copies, which Watch leaves out.
const ownMIME = "application/x-mcga"

const (
	readTimeout = 5 * time.Second
	// maxTransfer bounds one format of a copy; a 4K screenshot is about 30 MB as PNG at most.
	maxTransfer = 128 << 20
)

// Object ids that are the same on every connection.
const (
	displayID uint32 = iota + 1
	registryID
	firstFreeID
)

type offer struct {
	id    uint32
	mimes []string
}

type waylandBoard struct {
	conn *net.UnixConn

	mu         sync.Mutex // guards writes to conn and everything below
	nextID     uint32
	manager    uint32
	device     uint32
	offers     map[uint32]*offer
	current    *offer
	sources    map[uint32]map[string][]byte
	lastSource uint32
	closed     bool

	changed chan struct{} // holds one token while current is unread
	done    chan struct{}
	err     error // why done closed

	syncs   map[uint32]chan struct{}
	globals map[string]uint32 // interface to registry name
	buf     []byte
	fds     []int
}

// OpenWayland connects to the compositor. It fails with ErrUnsupported when
// the compositor has no data-control protocol, as GNOME.
func OpenWayland() (Board, error) {
	name := os.Getenv("WAYLAND_DISPLAY")
	if name == "" {
		return nil, ErrUnsupported
	}
	if !filepath.IsAbs(name) {
		name = filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), name)
	}
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: name, Net: "unix"})
	if err != nil {
		return nil, err
	}
	b := &waylandBoard{
		conn: conn, nextID: firstFreeID, offers: map[uint32]*offer{}, sources: map[uint32]map[string][]byte{},
		changed: make(chan struct{}, 1), done: make(chan struct{}), syncs: map[uint32]chan struct{}{}, globals: map[string]uint32{},
	}
	go b.readLoop()
	if err := b.setup(); err != nil {
		return nil, errors.Join(err, b.Close())
	}
	return b, nil
}

func (b *waylandBoard) setup() error {
	b.mu.Lock()
	err := b.send(displayID, 1, message{}.uint(registryID)) // get_registry
	b.mu.Unlock()
	if err := errors.Join(err, b.roundTrip()); err != nil {
		return err
	}
	b.mu.Lock()
	seat, hasSeat := b.globals["wl_seat"]
	iface := "ext_data_control_manager_v1"
	manager, ok := b.globals[iface]
	if !ok {
		iface = "zwlr_data_control_manager_v1" // the same messages, before it was standardized
		manager, ok = b.globals[iface]
	}
	if !ok || !hasSeat {
		b.mu.Unlock()
		return ErrUnsupported
	}
	seatID, managerID, deviceID := b.newID(), b.newID(), b.newID()
	err = errors.Join(
		b.send(registryID, 0, message{}.uint(seat).string("wl_seat").uint(1).uint(seatID)),
		b.send(registryID, 0, message{}.uint(manager).string(iface).uint(1).uint(managerID)),
		b.send(managerID, 1, message{}.uint(deviceID).uint(seatID)), // get_data_device
	)
	b.manager, b.device = managerID, deviceID
	b.mu.Unlock()
	// The compositor announces the present selection first, which is no new copy.
	if err := errors.Join(err, b.roundTrip()); err != nil {
		return err
	}
	select {
	case <-b.changed:
	default:
	}
	return nil
}

// roundTrip waits until the compositor has handled everything sent so far.
func (b *waylandBoard) roundTrip() error {
	b.mu.Lock()
	id, reached := b.newID(), make(chan struct{})
	b.syncs[id] = reached
	err := b.send(displayID, 0, message{}.uint(id))
	b.mu.Unlock()
	if err != nil {
		return err
	}
	select {
	case <-reached:
		return nil
	case <-b.done:
		return b.err
	case <-time.After(readTimeout):
		return errors.New("the compositor does not answer")
	}
}

func (b *waylandBoard) newID() uint32 {
	id := b.nextID
	b.nextID++
	return id
}

func (b *waylandBoard) Watch(fn func(Content)) error {
	for {
		select {
		case <-b.done:
			b.mu.Lock()
			defer b.mu.Unlock()
			if b.closed {
				return nil
			}
			return b.err
		case <-b.changed:
			if c, ok := b.read(); ok {
				fn(c)
			}
		}
	}
}

// read takes the current selection; ok is false when it is this app's own,
// holds nothing of use or was replaced meanwhile.
func (b *waylandBoard) read() (Content, bool) {
	b.mu.Lock()
	o := b.current
	b.mu.Unlock()
	if o == nil || slices.Contains(o.mimes, ownMIME) {
		return Content{}, false
	}
	pick := func(wanted ...string) (string, int) {
		for _, w := range wanted {
			if i := slices.Index(o.mimes, w); i >= 0 {
				return w, i
			}
		}
		return "", -1
	}
	if hint, _ := pick("x-kde-passwordManagerHint"); hint != "" {
		if value, err := b.receive(o, hint); err != nil || string(value) == "secret" {
			return Content{}, false
		}
	}
	if list, _ := pick("text/uri-list"); list != "" {
		if data, err := b.receive(o, list); err == nil {
			if files := parseURIList(string(data)); len(files) > 0 {
				return Content{Files: files}, true
			}
		}
	}
	var text string
	textMIME, textAt := pick("text/plain;charset=utf-8", "UTF8_STRING", "text/plain", "TEXT", "STRING")
	if textMIME != "" {
		if data, err := b.receive(o, textMIME); err == nil && utf8.Valid(data) {
			text = strings.TrimRight(string(data), "\x00")
		}
	}
	imageMIME, imageAt := pick("image/png", "image/jpeg", "image/heic", "image/heif", "image/gif", "image/webp", "image/tiff", "image/bmp")
	if imageMIME != "" && prefersImage(text, imageAt < textAt) {
		if data, err := b.receive(o, imageMIME); err == nil && len(data) > 0 {
			return Content{Image: data}, true
		}
	}
	return Content{Text: text}, text != ""
}

var errReplaced = errors.New("the selection was replaced")

func (b *waylandBoard) receive(o *offer, mime string) ([]byte, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b.mu.Lock()
	// A replaced offer is destroyed; naming it would be a protocol error.
	if b.current != o {
		err = errReplaced
	} else {
		err = b.send(o.id, 0, message{}.string(mime), int(w.Fd()))
	}
	b.mu.Unlock()
	w.Close()
	if err != nil {
		return nil, err
	}
	if err := r.SetReadDeadline(time.Now().Add(readTimeout)); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(r, maxTransfer+1))
	if err == nil && len(data) > maxTransfer {
		err = errors.New("the copy is too large")
	}
	return data, err
}

func (b *waylandBoard) WriteText(text string) error {
	data := []byte(text)
	return b.offer(map[string][]byte{"text/plain;charset=utf-8": data, "text/plain": data, "UTF8_STRING": data, "STRING": data, "TEXT": data})
}

func (b *waylandBoard) WriteImage(data []byte, mime string) error {
	return b.offer(map[string][]byte{mime: data})
}

func (b *waylandBoard) WriteFiles(paths []string) error {
	list := uriList(paths)
	return b.offer(map[string][]byte{
		"text/uri-list":                []byte(list),
		"x-special/gnome-copied-files": []byte("copy\n" + strings.TrimSpace(strings.ReplaceAll(list, "\r\n", "\n"))),
		"text/plain;charset=utf-8":     []byte(strings.Join(paths, "\n")),
	})
}

func (b *waylandBoard) OwnsSelection() bool {
	select {
	case <-b.done:
		return false
	default:
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return !b.closed && b.sources[b.lastSource] != nil && b.current != nil && slices.Contains(b.current.mimes, ownMIME)
}

func (b *waylandBoard) offer(formats map[string][]byte) error {
	formats[ownMIME] = nil
	b.mu.Lock()
	defer b.mu.Unlock()
	id := b.newID()
	b.sources[id] = formats
	b.lastSource = id
	err := b.send(b.manager, 0, message{}.uint(id)) // create_data_source
	for mime := range formats {
		err = errors.Join(err, b.send(id, 0, message{}.string(mime)))
	}
	return errors.Join(err, b.send(b.device, 0, message{}.uint(id))) // set_selection
}

func (b *waylandBoard) Close() error {
	b.mu.Lock()
	b.closed = true
	b.mu.Unlock()
	err := b.conn.Close()
	<-b.done
	return err
}

// message builds the arguments of a request.
type message []byte

func (m message) uint(v uint32) message { return binary.NativeEndian.AppendUint32(m, v) }

func (m message) string(s string) message {
	m = append(m.uint(uint32(len(s)+1)), s...)
	return append(m, make([]byte, 4-len(s)%4)...) // a NUL, then padding to 32 bits
}

// send writes one request; callers hold mu.
func (b *waylandBoard) send(object, opcode uint32, args message, fds ...int) error {
	msg := message{}.uint(object).uint(uint32(8+len(args))<<16 | opcode)
	var rights []byte
	if len(fds) > 0 {
		rights = syscall.UnixRights(fds...)
	}
	_, _, err := b.conn.WriteMsgUnix(append(msg, args...), rights, nil)
	return err
}

func (b *waylandBoard) readLoop() {
	defer close(b.done)
	chunk, oob := make([]byte, 64<<10), make([]byte, 1024)
	for {
		n, oobn, _, _, err := b.conn.ReadMsgUnix(chunk, oob)
		if err == nil && n == 0 {
			err = io.EOF
		}
		if err != nil {
			b.err = fmt.Errorf("lost the compositor: %w", err)
			return
		}
		if controls, err := syscall.ParseSocketControlMessage(oob[:oobn]); err == nil {
			for _, c := range controls {
				if fds, err := syscall.ParseUnixRights(&c); err == nil {
					b.fds = append(b.fds, fds...)
				}
			}
		}
		b.buf = append(b.buf, chunk[:n]...)
		for len(b.buf) >= 8 {
			object, word := binary.NativeEndian.Uint32(b.buf), binary.NativeEndian.Uint32(b.buf[4:])
			size := int(word >> 16)
			if size < 8 {
				b.err = errors.New("malformed message from the compositor")
				return
			}
			if len(b.buf) < size {
				break
			}
			err := b.dispatch(object, word&0xffff, reader{b.buf[8:size]})
			b.buf = b.buf[size:]
			if err != nil {
				b.err = err
				return
			}
		}
	}
}

// reader takes the arguments of an event; a short event reads as zeros.
type reader struct{ data []byte }

func (r *reader) uint() uint32 {
	if len(r.data) < 4 {
		return 0
	}
	v := binary.NativeEndian.Uint32(r.data)
	r.data = r.data[4:]
	return v
}

func (r *reader) string() string {
	n := int(r.uint())
	if n == 0 || n > len(r.data) {
		return ""
	}
	s := string(r.data[:n-1])
	r.data = r.data[min((n+3)&^3, len(r.data)):]
	return s
}

func (b *waylandBoard) dispatch(object, opcode uint32, args reader) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch object {
	case displayID:
		if opcode == 0 { // error
			id, code, text := args.uint(), args.uint(), args.string()
			return fmt.Errorf("wayland protocol error %d on object %d: %s", code, id, text)
		}
		return nil
	case registryID:
		if opcode == 0 { // global
			name, iface := args.uint(), args.string()
			if _, known := b.globals[iface]; !known {
				b.globals[iface] = name
			}
		}
		return nil
	case b.device:
		return b.deviceEvent(opcode, args)
	}
	if reached, ok := b.syncs[object]; ok {
		close(reached)
		delete(b.syncs, object)
	} else if o, ok := b.offers[object]; ok {
		o.mimes = append(o.mimes, args.string())
	} else if formats, ok := b.sources[object]; ok {
		if opcode == 1 { // cancelled: another app copied
			delete(b.sources, object)
			return b.send(object, 1, nil)
		}
		if len(b.fds) == 0 {
			return errors.New("send event without a file descriptor")
		}
		fd := b.fds[0]
		b.fds = b.fds[1:]
		go serve(fd, formats[args.string()])
	}
	return nil
}

func (b *waylandBoard) deviceEvent(opcode uint32, args reader) error {
	id := args.uint()
	switch opcode {
	case 0: // data_offer
		b.offers[id] = &offer{id: id}
	case 1: // selection
		old := b.current
		b.current = b.offers[id]
		if b.current != nil {
			select {
			case b.changed <- struct{}{}:
			default:
			}
		}
		if old != nil && old != b.current {
			return b.drop(old.id)
		}
	case 2: // finished
		return errors.New("the compositor ended clipboard access")
	case 3: // primary_selection, the middle-click clipboard
		if id != 0 {
			return b.drop(id)
		}
	}
	return nil
}

func (b *waylandBoard) drop(id uint32) error {
	delete(b.offers, id)
	return b.send(id, 1, nil)
}

// serve gives a pasting app the data. The app may stop reading, or never start.
func serve(fd int, data []byte) {
	if err := syscall.SetNonblock(fd, true); err != nil {
		syscall.Close(fd)
		return
	}
	f := os.NewFile(uintptr(fd), "paste")
	defer f.Close()
	if err := f.SetWriteDeadline(time.Now().Add(30 * time.Second)); err != nil {
		return
	}
	_, _ = f.Write(data) // the other app gave up; there is no one to tell
}

package clipboard

import (
	"time"

	"github.com/egoist/mygo"
)

// native is the clipboard as MyGo reaches it: on macOS, Windows and X11.
type native struct {
	// ownUntil is when a change stops being taken for the last write here. It
	// belongs to the main thread, where changes arrive and the app writes.
	ownUntil time.Time
	done     chan struct{}
}

// OpenNative opens the clipboard of a system that tells every app of copies.
func OpenNative() Board { return &native{done: make(chan struct{})} }

func (n *native) Watch(fn func(Content)) error {
	off := mygo.Clipboard.OnChanged(func() {
		if time.Now().Before(n.ownUntil) {
			n.ownUntil = time.Time{}
			return
		}
		if c := readNative(); len(c.Files) > 0 || len(c.Image) > 0 || c.Text != "" {
			fn(c)
		}
	})
	defer off()
	<-n.done
	return nil
}

func readNative() Content {
	if files, err := mygo.Clipboard.ReadFiles(); err == nil && len(files) > 0 {
		return Content{Files: files}
	}
	text := mygo.Clipboard.ReadText()
	if prefersImage(text, true) {
		if image := mygo.Clipboard.ReadImage(); len(image) > 0 {
			return Content{Image: image}
		}
	}
	return Content{Text: text}
}

func (n *native) own() { n.ownUntil = time.Now().Add(time.Second) }

func (n *native) WriteText(text string) error {
	n.own()
	mygo.Clipboard.WriteText(text)
	return nil
}

func (n *native) WriteImage(data []byte, _ string) error {
	n.own()
	return mygo.Clipboard.WriteImage(data)
}

func (n *native) WriteFiles(paths []string) error {
	n.own()
	return mygo.Clipboard.WriteFiles(paths...)
}

func (n *native) Close() error {
	close(n.done)
	return nil
}

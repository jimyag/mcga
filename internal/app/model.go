// Package app is MCGA's windows and what they show.
package app

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"log"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"github.com/jimyag/mcga/internal/clipboard"
	"github.com/jimyag/mcga/internal/core"
	"github.com/jimyag/mcga/internal/history"
)

// Model is what the windows show. All but the work it starts runs on the main thread.
type Model struct {
	Prefs     *Prefs
	Downloads *Downloads

	Entries *ui.Signal[[]history.Entry]
	Paused  *ui.Signal[bool]
	Notice  *ui.Signal[bool] // "copied", for a moment
	Engine  *ui.Signal[*core.Engine]
	// Warning is a problem that keeps the app from working, such as a clipboard it cannot watch.
	Warning *ui.Signal[string]

	// OnResults gets a copy's results as they arrive. id changes with every copy.
	OnResults func(id int, content string, results []core.Result)

	store        *history.Store
	board        clipboard.Board
	fetch        core.Fetch
	customConfig string
	configTime   time.Time
	post         func(func())

	generation int
	// current is the clipboard text now, whether copied elsewhere or here; copying it again is no new copy.
	current string
	// previous is the text before the current copy, for the b64 and db64 keywords.
	previous    string
	noticeCount int
}

// NewModel makes the model; post runs a function on the main thread.
func NewModel(prefs *Prefs, store *history.Store, board clipboard.Board, customConfig string, fetch core.Fetch, post func(func())) *Model {
	m := &Model{
		Prefs: prefs, store: store, board: board, customConfig: customConfig, fetch: fetch, post: post,
		Entries: ui.NewSignalFunc[[]history.Entry](nil, nil), Paused: ui.NewSignal(false), Notice: ui.NewSignal(false),
		Engine: ui.NewSignal[*core.Engine](nil), Warning: ui.NewSignal(""), Downloads: newDownloads(post),
	}
	m.ReloadEngine()
	m.refresh()
	return m
}

// Tr is a text in the app's language, which bindings follow.
func (m *Model) Tr(zh, en string) string { return m.Prefs.Lang.Get().Tr(zh, en) }

// tr is Tr for a binding.
func (m *Model) tr(zh, en string) func() string { return func() string { return m.Tr(zh, en) } }

// now is Tr for what is made once. The history window closes before the
// language can change, and is made anew the next time.
func (m *Model) now(zh, en string) string { return m.Prefs.Lang.Peek().Tr(zh, en) }

// Category is the category of the parser a result names.
func (m *Model) Category(parser string) core.Category { return m.Engine.Peek().Category(parser) }

// ReloadEngine picks up a language change or an edit to the custom parser config.
func (m *Model) ReloadEngine() {
	m.configTime = m.configModTime()
	m.Engine.Set(core.NewEngine(m.Prefs.Lang.Peek(), m.customConfig, m.fetch))
}

func (m *Model) reloadIfConfigChanged() {
	if !m.configModTime().Equal(m.configTime) {
		m.ReloadEngine()
	}
}

func (m *Model) configModTime() time.Time {
	info, err := os.Stat(m.customConfig)
	if err != nil {
		return time.Time{} // no config
	}
	return info.ModTime()
}

func (m *Model) refresh() { m.Entries.Set(m.store.Entries()) }

// edit changes the history and shows it.
func (m *Model) edit(err error) {
	if err != nil {
		log.Printf("history: %v", err)
	}
	m.refresh()
}

func (m *Model) SetPinned(id uint64, pinned bool) { m.edit(m.store.SetPinned(id, pinned)) }
func (m *Model) Delete(id uint64)                 { m.edit(m.store.Delete(id)) }
func (m *Model) ClearHistory()                    { m.edit(m.store.Clear()) }
func (m *Model) ApplyRetention()                  { m.edit(m.store.SetRetention(m.Prefs.RetentionDays.Peek())) }

// Copied handles a copy made in another app. It runs off the main thread.
func (m *Model) Copied(c clipboard.Content) {
	m.post(func() {
		if m.Paused.Peek() {
			return
		}
		switch {
		case len(c.Files) > 0:
			m.recordAttachments(func() []error {
				var errs []error
				for _, path := range c.Files {
					errs = append(errs, m.store.AddAttachment(history.File, filepath.Base(path)+"\n"+path, fileAttachment(path, m.store.AssetsDir)))
				}
				return errs
			})
		case len(c.Image) > 0:
			m.recordAttachments(func() []error {
				a, err := history.SaveImage(c.Image, m.store.AssetsDir)
				if err != nil {
					return []error{err}
				}
				a.FileType = "Image"
				return []error{m.store.AddAttachment(history.Image, fmt.Sprintf("Image %d x %d", a.ImageWidth, a.ImageHeight), a)}
			})
		case c.Text != "" && c.Text != m.current:
			m.parse(c.Text)
		}
	})
}

// recordAttachments runs add in the background: decoding a large image takes a while.
func (m *Model) recordAttachments(add func() []error) {
	m.generation++
	m.current = ""
	go func() {
		for _, err := range add() {
			if err != nil {
				log.Printf("recording a copy: %v", err)
			}
		}
		m.post(m.refresh)
	}()
}

func (m *Model) parse(content string) {
	m.generation++
	generation, previous := m.generation, m.previous
	m.previous, m.current = content, content
	m.reloadIfConfigChanged()
	engine, disabled := m.Engine.Peek(), maps.Clone(m.Prefs.Disabled.Peek())
	go func() {
		var id uint64
		engine.Parse(context.Background(), content, previous, func(name string) bool { return !disabled[name] }, func(results []core.Result) {
			var err error
			if id == 0 {
				id, err = m.store.AddText(content, results)
			} else {
				err = m.store.SetResults(id, results)
			}
			m.post(func() {
				// A newer copy took over; these results still went to history.
				if generation == m.generation && len(results) > 0 && m.OnResults != nil {
					m.OnResults(generation, content, results)
				}
				m.edit(err)
			})
		})
	}()
}

// Payload is what copying takes from an entry: text, a file or an image file.
type Payload struct{ Text, File, Image string }

// Copy puts something from history on the clipboard, which does not parse it again.
func (m *Model) Copy(p Payload) error {
	var err error
	switch {
	case p.File != "":
		err = m.board.WriteFiles([]string{p.File})
	case p.Image != "":
		ext := strings.ToLower(filepath.Ext(p.Image))
		if ext == ".heic" || ext == ".heif" {
			// Paste the full image as PNG for applications without an HEIC decoder.
			img, readErr := history.ReadImage(p.Image)
			if readErr != nil {
				err = readErr
				break
			}
			var out bytes.Buffer
			if err = png.Encode(&out, img); err == nil {
				err = m.board.WriteImage(out.Bytes(), "image/png")
			}
			break
		}
		var data []byte
		if data, err = os.ReadFile(p.Image); err == nil {
			mime := map[string]string{".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif"}[ext]
			if mime == "" {
				mime = "image/png"
			}
			err = m.board.WriteImage(data, mime)
		}
	default:
		err = m.board.WriteText(p.Text)
	}
	if err != nil {
		log.Printf("copying: %v", err)
		return err
	}
	m.current = p.Text
	if p.Text != "" {
		m.previous = p.Text
	}
	m.noticeCount++
	count := m.noticeCount
	m.Notice.Set(true)
	time.AfterFunc(1400*time.Millisecond, func() {
		m.post(func() {
			if count == m.noticeCount {
				m.Notice.Set(false)
			}
		})
	})
	return nil
}

// CopyAndRecord copies text taken out of the overlay, which is a new copy:
// it is parsed and recorded, and shows its results.
func (m *Model) CopyAndRecord(text string) {
	if !m.Paused.Peek() && text != m.current {
		m.parse(text)
	}
	_ = m.Copy(Payload{Text: text}) // logged; the overlay has no place for an error
}

// CopyEntry copies part of an entry and makes the entry the newest.
func (m *Model) CopyEntry(id uint64, p Payload) error {
	if err := m.Copy(p); err != nil {
		return err
	}
	m.edit(m.store.Promote(id))
	return nil
}

const textPreviewBytes = 256 * 1024

func fileAttachment(path, assets string) *history.Attachment {
	a := &history.Attachment{PreviewKind: "none"}
	info, err := os.Stat(path)
	if err == nil && info.Mode().IsRegular() {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".tif", ".tiff", ".heic", ".heif":
			if preview, err := history.PreviewImageFile(path, assets); err == nil {
				a = preview
			}
		default:
			if info.Size() <= textPreviewBytes {
				if data, err := os.ReadFile(path); err == nil && len(data) > 0 && utf8.Valid(data) && !strings.Contains(string(data), "\x00") {
					a.PreviewKind, a.TextPreview = history.Text, string(data)
				}
			}
		}
		a.FileSize = info.Size()
	}
	a.FilePath, a.FileName = path, filepath.Base(path)
	a.FileType = strings.ToUpper(strings.TrimPrefix(filepath.Ext(path), "."))
	return a
}

// showInFolder names the action as the platform's file manager is called.
func (m *Model) showInFolder() string {
	switch runtime.GOOS {
	case "darwin":
		return m.Tr("在 Finder 中显示", "Show in Finder")
	case "windows":
		return m.Tr("在资源管理器中显示", "Show in Explorer")
	}
	return m.Tr("在文件管理器中显示", "Show in file manager")
}

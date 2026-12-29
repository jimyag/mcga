package app

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/jimyag/mcga/internal/clipboard"
	"github.com/jimyag/mcga/internal/core"
	"github.com/jimyag/mcga/internal/history"
)

type fakeBoard struct {
	clipboard.Board
	text  string
	files []string
}

func (b *fakeBoard) WriteText(t string) error        { b.text = t; return nil }
func (b *fakeBoard) WriteFiles(f []string) error     { b.files = f; return nil }
func (b *fakeBoard) WriteImage([]byte, string) error { return nil }

// mainThread runs what the model posts when the test asks, as the app's loop does.
type mainThread struct {
	mu    sync.Mutex
	queue []func()
}

func (l *mainThread) post(fn func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.queue = append(l.queue, fn)
}

func (l *mainThread) until(t *testing.T, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		l.mu.Lock()
		queue := l.queue
		l.queue = nil
		l.mu.Unlock()
		for _, fn := range queue {
			fn()
		}
		if done() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
	}
}

type fixture struct {
	*Model
	board *fakeBoard
	main  *mainThread
	shown []core.Result
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	prefs, err := LoadPrefs(filepath.Join(dir, "config", "preferences.json"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := history.Open(filepath.Join(dir, "history.json"))
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{board: &fakeBoard{}, main: &mainThread{}}
	f.Model = NewModel(prefs, store, f.board, filepath.Join(dir, "custom_parsers.json"), nil, f.main.post)
	f.OnResults = func(_ int, _ string, r []core.Result) { f.shown = r }
	return f
}

func (f *fixture) copyText(t *testing.T, texts ...string) {
	t.Helper()
	for _, text := range texts {
		f.Copied(clipboard.Content{Text: text})
		f.main.until(t, func() bool {
			e := f.Entries.Peek()
			return slices.ContainsFunc(e, func(e history.Entry) bool { return e.Original == text })
		})
	}
}

func TestCopies(t *testing.T) {
	f := newFixture(t)
	f.copyText(t, "404")
	if len(f.shown) == 0 || f.shown[0].Parser != "HTTP Status" {
		t.Fatalf("shown %+v", f.shown)
	}
	// The same text again is no new copy; nor is anything while paused.
	f.Copied(clipboard.Content{Text: "404"})
	f.main.until(t, func() bool { return true })
	f.Paused.Set(true)
	f.Copied(clipboard.Content{Text: "500"})
	f.main.until(t, func() bool { return true })
	if n := len(f.Entries.Peek()); n != 1 {
		t.Fatalf("%d entries", n)
	}
	f.Paused.Set(false)

	// b64 encodes what was copied before it.
	f.copyText(t, "hello", "b64")
	if len(f.shown) != 1 || f.shown[0].Parsed != "aGVsbG8=" {
		t.Errorf("b64: %+v", f.shown)
	}

	path := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(path, []byte("in a file"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.Copied(clipboard.Content{Files: []string{path}})
	f.main.until(t, func() bool { return len(f.Entries.Peek()) == 4 })
	if e := f.Entries.Peek()[0]; e.Kind != history.File || e.Attachment.TextPreview != "in a file" {
		t.Errorf("file entry %+v", e)
	}
}

func TestPrefsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "preferences.json")
	p, err := LoadPrefs(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "linux" && (!p.ShortcutOn.Peek() || p.Shortcut.Peek() != (ui.KeyShortcut{Mods: ui.Super | ui.Shift, Key: ui.KeyV})) {
		t.Fatal("expected Meta+Shift+V enabled")
	}
	p.ShortcutOn.Set(false)
	custom := ui.KeyShortcut{Mods: ui.Ctrl | ui.Alt, Key: ui.KeyH}
	p.Shortcut.Set(custom)
	p.Lang.Set(core.En)
	p.Theme.Set("dark")
	p.OverlaySeconds.Set(9)
	setName(p.Silent, "JSON", true)
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPrefs(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Lang.Peek() != core.En || got.Theme.Peek() != "dark" || got.OverlaySeconds.Peek() != 9 || !got.Silent.Peek()["JSON"] || got.ShortcutOn.Peek() || got.Shortcut.Peek() != custom {
		t.Errorf("read back %+v", got)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if p, err := LoadPrefs(path); err == nil || !p.Overlay.Peek() {
		t.Errorf("damaged settings: %v", err)
	}
}

func fill(t *testing.T, f *fixture) {
	f.copyText(t, "just some words", "https://example.com/a?x=1", "1700000000", `{"name":"mcga","tags":["a","b"]}`, "192.168.1.0/24", "200", "404")
}

func TestHistoryKeys(t *testing.T) {
	f := newFixture(t)
	fill(t, f)
	h := newHistoryView(f.Model)
	closed, pasted := 0, 0
	h.close, h.paste, h.openSettings, h.openUpdate = func() { closed++ }, func() { pasted++ }, func() {}, func() {}
	h.reset()
	w := ui.NewTester(h.view, historyWidth, historyHeight)
	if h.entry().Original != "404" {
		t.Fatalf("starts at %q", h.entry().Original)
	}
	w.Key(0, ui.KeyDown)
	if h.entry().Original != "200" {
		t.Errorf("down: %q", h.entry().Original)
	}
	w.Key(0, ui.KeyRight)
	w.Key(ui.Cmd, ui.KeyEnter)
	if f.board.text == "" || f.board.text == "200" || h.entry().Original != "200" {
		t.Errorf("copied %q of %q", f.board.text, h.entry().Original)
	}
	w.Key(ui.Cmd, ui.KeyBackspace)
	if len(f.Entries.Peek()) != 6 || h.entry() == nil {
		t.Errorf("after deleting: %d entries, chosen %v", len(f.Entries.Peek()), h.entry())
	}
	w.Type("example.com")
	if e := h.entry(); e == nil || !strings.Contains(e.Original, "example.com") || len(h.shown.Peek()) != 1 {
		t.Errorf("search chose %+v of %d", e, len(h.shown.Peek()))
	}
	w.Key(0, ui.KeyEnter)
	if closed != 1 || pasted != 1 || f.board.text != "https://example.com/a?x=1" {
		t.Errorf("enter: closed %d pasted %d copied %q", closed, pasted, f.board.text)
	}
	w.Key(0, ui.KeyTab)
	w.Key(0, ui.KeyTab)
	if len(h.shown.Peek()) != 0 || h.entry() != nil {
		t.Error("the image filter shows text")
	}
	w.Key(0, ui.KeyEscape)
	if closed != 2 {
		t.Error("escape did not close")
	}
	if u := w.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestSettingsParsers(t *testing.T) {
	f := newFixture(t)
	v := newSettingsView(f.Model)
	v.tab.Set(1)
	v.query.Set("http status")
	w := ui.NewTester(v.view, 560, 620)
	if !w.HasText("HTTP Status") || w.HasText("Cron") {
		t.Fatalf("shows %v", w.Texts())
	}
	setName(f.Prefs.Disabled, "HTTP Status", true)
	f.shown = nil
	f.copyText(t, "404")
	if slices.ContainsFunc(f.shown, func(r core.Result) bool { return r.Parser == "HTTP Status" }) {
		t.Error("a disabled parser ran")
	}
}

func TestOverlayTimesOut(t *testing.T) {
	f := newFixture(t)
	fill(t, f)
	closed := false
	o := newOverlay(f.Model, 1, "404", f.shown)
	var height float32
	o.resize = func(h float32) { height = h }
	o.close = func() { closed = true }
	w := ui.NewTester(o.view, overlayWidth, 400)
	w.Advance(4 * time.Second)
	if height < 150 {
		t.Errorf("three results take only %v", height)
	}
	if closed {
		t.Fatal("closed early")
	}
	w.Advance(2 * time.Second)
	if !closed {
		t.Error("still open")
	}
}

func TestImageViewer(t *testing.T) {
	f := newFixture(t)
	img := image.NewRGBA(image.Rect(0, 0, 160, 100))
	for i := 0; i < 100; i++ {
		img.Set(80, i, color.White)
	}
	closed := false
	w := ui.NewTester(func() {
		imageViewer(f.Model, ui.NewSignal(ui.NewBitmap(img)), ui.NewSignal(false), func() { closed = true })
	}, 480, 320)
	defer w.Close()
	if err := w.Click("放大"); err != nil || !w.HasText("125%") {
		t.Fatal(err, w.Texts())
	}
	before := w.Image()
	w.Drag(ui.Point{X: 220, Y: 130}, ui.Point{X: 260, Y: 130})
	if bytes.Equal(before.Pix, w.Image().Pix) {
		t.Fatal("drag did not move the image")
	}
	if err := w.Click("适应窗口"); err != nil || !w.HasText("100%") {
		t.Fatal(err, w.Texts())
	}
	w.Key(0, ui.KeyEscape)
	if !closed {
		t.Fatal("Escape did not close the viewer")
	}
}

func TestPreviewStream(t *testing.T) {
	data := []byte(`{"entries":[{"http_headers":{"Referer":"https://example.org/"},"formats":[
	{"url":"file:///tmp/foo","ext":"mp4","acodec":"aac","height":8000},
	{"url":"https://host/silent","ext":"mp4","height":2160,"acodec":"none"},
	{"url":"https://host/webm","ext":"webm","height":1080,"acodec":"opus"},
	{"url":"https://host/muxed","ext":"mp4","height":720,"acodec":"aac"}]}]}`)
	info, _, err := decodeVideo(data)
	if err != nil || info.Stream != "https://host/muxed" {
		t.Fatal(info, err)
	}
	if _, _, err := decodeVideo([]byte(`{"url":"file:///video.mp4","ext":"mp4"}`)); err == nil {
		t.Fatal("accepted local video")
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Referer() != "https://example.org/" || r.Header.Get("Range") != "bytes=5-" || r.Header.Get("Cookie") != "" {
			t.Error("wrong preview headers")
		}
		w.Header().Set("Content-Range", "bytes 5-6/7")
		w.WriteHeader(http.StatusPartialContent)
	}))
	defer upstream.Close()
	info.Stream = upstream.URL
	info.Headers["Cookie"] = "ignored"
	url, stop, err := previewURL(info)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Range", "bytes=5-")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 206 || resp.Header.Get("Content-Range") != "bytes 5-6/7" {
		t.Fatal(resp.Status)
	}
}

func TestVideoNeedsTool(t *testing.T) {
	f := newFixture(t)
	f.Downloads.tool = func(string) string { return "" }
	const link = "https://www.youtube.com/watch?v=dQw4w9WgXcQ"
	f.copyText(t, link)
	o := newOverlay(f.Model, 1, link, f.shown)
	o.resize, o.close = func(float32) {}, func() {}
	w := ui.NewTester(o.view, overlayWidth, 400)
	w.Advance(200 * time.Millisecond)
	if !w.HasText("下载不可用：缺少 yt-dlp") {
		t.Errorf("shows %v", w.Texts())
	}
}

func TestDownloadOutput(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "v.mp4")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var d Download
	d.read(progressPrefix+`{"status":"downloading","filename":"/x/v.mp4","total_bytes":200,"downloaded_bytes":50,"speed":null}`, dir)
	if d.Phase != Downloading || d.Fraction != 0.25 || d.Name != "v.mp4" {
		t.Errorf("progress: %+v", d)
	}
	if d.read(filePrefix+`"/etc/passwd"`, dir); d.File != "" {
		t.Error("took a file outside the folder")
	}
	if d.read(filePrefix+`"`+filepath.ToSlash(file)+`"`, dir); d.File != file {
		t.Errorf("file: %+v", d)
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"1.10.0", "1.9.9", true}, {"1.0.0", "1.0.0", false}, {"1.0", "1.0.1", false}, {"2.0.0", "0.0.0-dev", true}} {
		if newer(c.a, c.b) != c.want {
			t.Errorf("newer(%s, %s) != %v", c.a, c.b, c.want)
		}
	}
}

// TestPictures draws the windows into the folder MCGA_PICTURES names, to look at.
func TestPictures(t *testing.T) {
	dir := os.Getenv("MCGA_PICTURES")
	if dir == "" {
		t.Skip("MCGA_PICTURES is not set")
	}
	f := newFixture(t)
	fill(t, f)
	f.SetPinned(f.Entries.Peek()[3].ID, true)
	h := newHistoryView(f.Model)
	h.reset()
	v := newSettingsView(f.Model)
	v.version = "1.0.0"
	parsers := newSettingsView(f.Model)
	parsers.tab.Set(1)
	o := newOverlay(f.Model, 1, "404", f.shown)
	o.resize = func(float32) {}
	for _, dark := range []bool{false, true} {
		suffix := map[bool]string{false: "", true: "-dark"}[dark]
		for name, p := range map[string]struct {
			view func()
			w, h float32
		}{"history": {h.view, historyWidth, historyHeight}, "settings": {v.view, 560, 620}, "parsers": {parsers.view, 560, 620}, "overlay": {o.view, overlayWidth, 320}} {
			w := ui.NewTester(p.view, p.w, p.h)
			w.SetDark(dark)
			w.Advance(400 * time.Millisecond)
			save(t, filepath.Join(dir, name+suffix+".png"), w.Image())
		}
	}
}

func save(t *testing.T, path string, img image.Image) {
	t.Helper()
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(png.Encode(out, img), out.Close()); err != nil {
		t.Fatal(err)
	}
}

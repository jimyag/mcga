// Package clipboard watches, reads and writes the system clipboard while the
// app is in the background.
package clipboard

import (
	"errors"
	"net/url"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// Content is what was copied: files, an image or text, the first that is set.
type Content struct {
	Files []string
	Image []byte // encoded
	Text  string
}

// Board is a clipboard. Its writes do not come back through Watch.
type Board interface {
	// Watch calls fn with each new copy, one call at a time, until Close,
	// after which it returns nil. It is not for the main thread.
	Watch(fn func(Content)) error
	WriteText(text string) error
	WriteImage(data []byte, mime string) error
	WriteFiles(paths []string) error
	Close() error
}

// ErrUnsupported means the system has no way to watch the clipboard from the background.
var ErrUnsupported = errors.New("the compositor offers no data-control protocol")

// prefersImage decides for a copy with both text and an image. Browsers put
// an image's address next to it; anywhere else the text is what was meant, as
// spreadsheets and editors add a picture of the text.
func prefersImage(text string, imageFirst bool) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return true
	}
	if !imageFirst || strings.ContainsAny(text, " \t\r\n") {
		return false
	}
	u, err := url.Parse(text)
	return err == nil && slices.Contains([]string{"http", "https", "file", "data", "blob"}, strings.ToLower(u.Scheme))
}

func parseURIList(data string) []string {
	var paths []string
	for line := range strings.Lines(data) {
		u, err := url.Parse(strings.TrimSpace(line))
		if err != nil || u.Scheme != "file" || u.Path == "" {
			continue
		}
		p := u.Path
		if runtime.GOOS == "windows" {
			p = strings.TrimPrefix(p, "/")
		}
		paths = append(paths, filepath.FromSlash(p))
	}
	return paths
}

func uriList(paths []string) string {
	var b strings.Builder
	for _, p := range paths {
		b.WriteString((&url.URL{Scheme: "file", Path: p}).String() + "\r\n")
	}
	return b.String()
}

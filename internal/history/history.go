// Package history keeps what was copied, with its results, in a JSON file.
package history

import (
	"bytes"
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jimyag/mcga/internal/core"
)

const (
	maxEntries    = 500
	previewLength = 200
)

// Kind is what an entry holds.
type Kind string

const (
	Text  Kind = "text"
	Image Kind = "image"
	File  Kind = "file"
)

// UnmarshalText also takes the capitalized names of the former Windows app.
func (k *Kind) UnmarshalText(b []byte) error {
	*k = Kind(strings.ToLower(string(b)))
	return nil
}

// Entry is one thing that was copied.
type Entry struct {
	ID        uint64    `json:"id"`
	Timestamp time.Time `json:"timestamp"`
	Kind      Kind      `json:"contentKind"`
	// Original is empty with Truncated set when the text was too large to keep.
	Original   string        `json:"originalContent,omitzero"`
	Truncated  bool          `json:"originalContentTruncated,omitzero"`
	Preview    string        `json:"originalPreview"`
	Results    []core.Result `json:"results"`
	Attachment *Attachment   `json:"attachment,omitzero"`
	// Pinned entries come first and outlive the retention period and the entry limit.
	Pinned bool `json:"pinned,omitzero"`
}

// Attachment describes a copied image or file.
type Attachment struct {
	PreviewKind Kind `json:"previewKind"` // Text, Image or "none"
	// AssetPath is the preview image.
	AssetPath string `json:"assetPath,omitzero"`
	// OriginalAssetPath is a copied image as it was copied, so copying it back loses nothing.
	OriginalAssetPath string `json:"originalAssetPath,omitzero"`
	FilePath          string `json:"filePath,omitzero"`
	FileName          string `json:"fileName,omitzero"`
	FileType          string `json:"fileType,omitzero"`
	FileSize          int64  `json:"fileSize,omitzero"`
	ImageWidth        int    `json:"imageWidth,omitzero"`
	ImageHeight       int    `json:"imageHeight,omitzero"`
	TextPreview       string `json:"textPreview,omitzero"`
}

func (a *Attachment) assets() []string {
	if a == nil {
		return nil
	}
	return slices.DeleteFunc([]string{a.AssetPath, a.OriginalAssetPath}, func(p string) bool { return p == "" })
}

// Store is the history file. Entries are kept in memory, oldest first, and
// written after each change. It is safe for concurrent use.
type Store struct {
	path      string
	AssetsDir string

	mu        sync.Mutex
	entries   []Entry
	retention int // days, 0 for no limit
}

// DefaultPath is the history file, shared with the former native apps.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	name := "history.json"
	if runtime.GOOS == "darwin" {
		name = "history-swift.json"
	}
	return filepath.Join(home, ".local", "share", "mcga", name), nil
}

// Open reads the history. A file that cannot be read as history is set aside
// rather than overwritten, and reported in the error next to a usable store.
func Open(path string) (*Store, error) {
	s := &Store{path: path, AssetsDir: filepath.Join(filepath.Dir(path), "history-assets")}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &s.entries, json.MatchCaseInsensitiveNames(true)); err != nil {
		s.entries = nil
		aside := fmt.Sprintf("%s.unreadable-%d", path, time.Now().Unix())
		if renameErr := os.Rename(path, aside); renameErr != nil {
			return nil, errors.Join(err, renameErr)
		}
		return s, fmt.Errorf("history moved to %s: %w", aside, err)
	}
	seen := map[uint64]bool{}
	next := s.nextID()
	for i := range s.entries {
		e := &s.entries[i]
		if seen[e.ID] {
			e.ID = next
			next++
		}
		seen[e.ID] = true
		e.Kind = cmp.Or(e.Kind, Text)
	}
	return s, nil
}

// Entries returns pinned entries first, then the rest; each group newest first.
func (s *Store) Entries() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := slices.Clone(s.entries)
	slices.Reverse(out)
	slices.SortStableFunc(out, func(a, b Entry) int {
		switch {
		case a.Pinned == b.Pinned:
			return 0
		case a.Pinned:
			return -1
		}
		return 1
	})
	return out
}

// AddText returns the entry's id. Copying the same text again moves its entry
// up and replaces its results instead of adding a duplicate.
func (s *Store) AddText(original string, results []core.Result) (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := Entry{ID: s.nextID(), Kind: Text, Original: original, Preview: original}
	if len(original) > core.MaximumInputBytes {
		e.Original, e.Truncated = "", true
	} else {
		key := core.GitHubKey(original)
		s.entries = slices.DeleteFunc(s.entries, func(old Entry) bool {
			if old.Kind != Text || old.Truncated {
				return false
			}
			if old.Original != original && (key == "" || core.GitHubKey(old.Original) != key) {
				return false
			}
			// A different URL gets a fresh ID so late results cannot overwrite its details.
			if old.Original == original {
				e.ID = old.ID
			}
			e.Pinned = e.Pinned || old.Pinned
			return true
		})
	}
	if runes := []rune(e.Preview); len(runes) > previewLength+3 {
		e.Preview = string(runes[:previewLength]) + "..."
	}
	e.Timestamp, e.Results = time.Now(), results
	s.entries = append(s.entries, e)
	return e.ID, s.save()
}

// AddAttachment records a copied image or file.
func (s *Store) AddAttachment(kind Kind, preview string, a *Attachment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Snipaste and other Qt apps rewrite an unchanged clipboard image, which is not a new copy.
	if n := len(s.entries); n > 0 && s.entries[n-1].Kind == kind && sameAsset(s.entries[n-1].Attachment, a) {
		return removeAssets(a)
	}
	s.entries = append(s.entries, Entry{ID: s.nextID(), Timestamp: time.Now(), Kind: kind, Preview: preview, Attachment: a})
	return s.save()
}

func sameAsset(old, added *Attachment) bool {
	if old == nil || old.FilePath != added.FilePath || old.AssetPath == "" || added.AssetPath == "" {
		return false
	}
	a, errA := os.ReadFile(old.AssetPath)
	b, errB := os.ReadFile(added.AssetPath)
	return errA == nil && errB == nil && bytes.Equal(a, b)
}

// SetResults replaces an entry's results: slow parsers report after it is recorded.
func (s *Store) SetResults(id uint64, results []core.Result) error {
	return s.edit(id, func(i int) { s.entries[i].Results = results })
}

// SetPinned pins or unpins an entry.
func (s *Store) SetPinned(id uint64, pinned bool) error {
	return s.edit(id, func(i int) { s.entries[i].Pinned = pinned })
}

// Promote makes an entry the newest.
func (s *Store) Promote(id uint64) error {
	return s.edit(id, func(i int) {
		e := s.entries[i]
		e.Timestamp = time.Now()
		s.entries = append(slices.Delete(s.entries, i, i+1), e)
	})
}

// Delete removes an entry and its images.
func (s *Store) Delete(id uint64) error {
	var gone *Attachment
	err := s.edit(id, func(i int) {
		gone = s.entries[i].Attachment
		s.entries = slices.Delete(s.entries, i, i+1)
	})
	return errors.Join(err, removeAssets(gone))
}

func (s *Store) edit(id uint64, fn func(i int)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.entries, func(e Entry) bool { return e.ID == id })
	if i < 0 {
		return nil // removed meanwhile, as by Clear or the entry limit
	}
	fn(i)
	return s.save()
}

// SetRetention drops unpinned entries older than days, now and from then on; 0 keeps all.
func (s *Store) SetRetention(days int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.retention = days
	return s.save()
}

// Clear removes all but the pinned entries, and any image no entry refers to.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = slices.DeleteFunc(s.entries, func(e Entry) bool { return !e.Pinned })
	if err := s.save(); err != nil {
		return err
	}
	kept := map[string]bool{}
	for _, e := range s.entries {
		for _, p := range e.Attachment.assets() {
			kept[filepath.Base(p)] = true
		}
	}
	files, err := os.ReadDir(s.AssetsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	for _, f := range files {
		if !kept[f.Name()] {
			err = errors.Join(err, os.Remove(filepath.Join(s.AssetsDir, f.Name())))
		}
	}
	return err
}

func (s *Store) nextID() uint64 {
	var last uint64
	for _, e := range s.entries {
		last = max(last, e.ID)
	}
	return last + 1
}

// save prunes and writes the entries, then removes the images of those dropped.
func (s *Store) save() error {
	excess := -maxEntries
	for _, e := range s.entries {
		if !e.Pinned {
			excess++
		}
	}
	cutoff := time.Now().AddDate(0, 0, -s.retention)
	var dropped []*Attachment
	s.entries = slices.DeleteFunc(s.entries, func(e Entry) bool {
		if e.Pinned {
			return false
		}
		excess--
		drop := excess >= 0 || s.retention > 0 && e.Timestamp.Before(cutoff)
		if drop {
			dropped = append(dropped, e.Attachment)
		}
		return drop
	})
	data, err := json.Marshal(s.entries, jsontext.WithIndent("  "))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	if err := WriteFile(s.path, data); err != nil {
		return err
	}
	return removeAssets(dropped...)
}

// removeAssets removes only the files of entries leaving the history: a new
// image's files are written before its entry is added.
func removeAssets(attachments ...*Attachment) error {
	var errs []error
	for _, a := range attachments {
		for _, p := range a.assets() {
			if err := os.Remove(p); !errors.Is(err, fs.ErrNotExist) {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// WriteFile replaces a private file in one step, so a crash never leaves half of it.
func WriteFile(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

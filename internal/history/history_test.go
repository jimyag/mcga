package history

import (
	"bytes"
	"encoding/json/v2"
	"image"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/disintegration/imaging"
	"github.com/jimyag/mcga/internal/core"
)

func open(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func ids(s *Store) []uint64 {
	out := []uint64{}
	for _, e := range s.Entries() {
		out = append(out, e.ID)
	}
	return out
}

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "history.json")
	s := open(t, path)
	id := must[uint64](t)
	a, b, c := id(s.AddText("a", nil)), id(s.AddText("b", nil)), uint64(0)
	check(t, s.Promote(a))
	c = id(s.AddText("c", nil))
	if got := ids(s); !slices.Equal(got, []uint64{c, a, b}) {
		t.Fatalf("order after promotion: %v", got)
	}
	// Copying the same text again moves its entry up rather than adding one.
	if again := id(s.AddText("a", []core.Result{{Parser: "Local"}})); again != a || !slices.Equal(ids(s), []uint64{a, c, b}) {
		t.Fatalf("repeated text: %d %v", again, ids(s))
	}
	check(t, s.SetResults(a, []core.Result{{Parser: "Slow", Parsed: "x"}}))
	check(t, s.SetPinned(b, true))
	check(t, s.Delete(c))
	s = open(t, path)
	if e := s.Entries(); !slices.Equal(ids(s), []uint64{b, a}) || e[1].Results[0].Parser != "Slow" {
		t.Fatalf("read back: %+v", e)
	}
	check(t, s.Clear())
	if !slices.Equal(ids(s), []uint64{b}) {
		t.Fatalf("clearing keeps pinned entries: %v", ids(s))
	}
	for i := range maxEntries + 5 {
		id(s.AddText(strconv.Itoa(i), nil))
	}
	if e := s.Entries(); len(e) != maxEntries+1 || !e[0].Pinned || e[len(e)-1].Original != "5" {
		t.Fatalf("limit: %d entries, last %q", len(e), e[len(e)-1].Original)
	}
	id(s.AddText(string(make([]byte, core.MaximumInputBytes+1)), nil))
	if e := s.Entries()[1]; !e.Truncated || e.Original != "" {
		t.Fatal("oversized text was kept whole")
	}
}

func TestGitHubHistory(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "history.json"))
	add := func(url string) uint64 { return must[uint64](t)(s.AddText(url, nil)) }
	const pr = "https://github.com/Org/Repo/pull/42"
	first := add(pr + "/files")
	s.entries = append(s.entries, Entry{ID: 11, Kind: Text, Original: pr + "/commits/123"})
	check(t, s.SetPinned(first, true))
	last := add(pr + "?q=x#discussion")
	check(t, s.SetResults(first, []core.Result{{Parser: "URL", Parsed: "stale"}}))
	if got := s.Entries(); len(got) != 1 || got[0].ID != last || !got[0].Pinned || got[0].Original != pr+"?q=x#discussion" || len(got[0].Results) > 0 {
		t.Fatal(got)
	}
	add("https://github.com/org/repo/issues/8")
	add("https://github.com/Org/Repo/issues/8/comments#test")
	add("Review " + pr)
	add("Also review " + pr)
	add(pr + "/files，" + pr)
	add(pr + "0")
	if len(s.Entries()) != 6 {
		t.Fatal("lost unrelated entries")
	}
}

func TestRetentionAndOldFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	old := time.Now().AddDate(0, 0, -10)
	data := must[[]byte](t)(json.Marshal([]Entry{{ID: 1, Timestamp: old, Kind: Text, Pinned: true}, {ID: 2, Timestamp: old, Kind: Text}, {ID: 2, Timestamp: time.Now(), Kind: Text}}))
	check(t, os.WriteFile(path, data, 0o600))
	s := open(t, path)
	if got := ids(s); !slices.Equal(got, []uint64{1, 3, 2}) {
		t.Fatalf("duplicate ids: %v", got)
	}
	check(t, s.SetRetention(1))
	if got := ids(s); !slices.Equal(got, []uint64{1, 3}) {
		t.Fatalf("retention keeps pinned entries: %v", got)
	}

	// As the Windows and macOS apps wrote it.
	check(t, os.WriteFile(path, []byte(`[{"id":7,"timestamp":"2026-12-01T10:00:00.1234567+08:00","contentKind":"Image","originalContent":null,"originalContentTruncated":null,"originalPreview":"Image","results":[],"attachment":{"previewKind":"Image","assetPath":"C:\\a.png","fileSize":null},"pinned":null},
	 {"id":8,"timestamp":"2026-12-01T02:00:00Z","contentKind":"text","originalContent":"x","originalPreview":"x","results":[{"parserName":"JSON","parsed":"p","details":null}]}]`), 0o600))
	e := open(t, path).Entries()
	if len(e) != 2 || e[1].Kind != Image || e[1].Attachment.PreviewKind != Image || e[0].Results[0].Parser != "JSON" {
		t.Fatalf("old file: %+v", e)
	}

	check(t, os.WriteFile(path, []byte("[{"), 0o600))
	s, err := Open(path)
	if err == nil || s == nil {
		t.Fatal("a damaged file must be reported and leave a usable store")
	}
	if aside, _ := filepath.Glob(path + ".unreadable-*"); len(aside) != 1 {
		t.Fatal("a damaged file must be set aside, not lost")
	}
}

func picture(w, h int, f imaging.Format) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		img.Set(x, h/2, color.NRGBA{R: uint8(x), G: 90, B: 200, A: 255})
	}
	var b bytes.Buffer
	if err := imaging.Encode(&b, img, f); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func size(t *testing.T, path string) image.Point {
	t.Helper()
	return must[image.Image](t)(imaging.Open(path)).Bounds().Size()
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func TestHEIC(t *testing.T) {
	if _, err := exec.LookPath(magick); err != nil {
		t.Skip("HEIC requires ImageMagick")
	}
	dir := t.TempDir()
	cmd := exec.Command(magick, "png:-", "heic:-")
	cmd.Stdin = bytes.NewReader(picture(64, 48, imaging.PNG))
	data := must[[]byte](t)(cmd.Output())
	a := must[*Attachment](t)(SaveImage(data, dir))
	if !bytes.Equal(must[[]byte](t)(os.ReadFile(a.OriginalAssetPath)), data) || filepath.Ext(a.OriginalAssetPath) != ".heic" || size(t, a.AssetPath) != image.Pt(64, 48) {
		t.Fatal("lost HEIC original or preview")
	}
	file := must[*Attachment](t)(PreviewImageFile(a.OriginalAssetPath, dir))
	if file.ImageWidth != 64 || file.ImageHeight != 48 {
		t.Fatal(file)
	}
	if _, err := SaveImage(data[:18], dir); err == nil {
		t.Fatal("accepted truncated HEIC")
	}
}

func TestImages(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "history.json"))
	save := func(data []byte) *Attachment {
		t.Helper()
		return must[*Attachment](t)(SaveImage(data, s.AssetsDir))
	}
	png := picture(2000, 1000, imaging.PNG)
	first := save(png)
	if kept := must[[]byte](t)(os.ReadFile(first.OriginalAssetPath)); !bytes.Equal(kept, png) || first.ImageWidth != 2000 || first.ImageHeight != 1000 {
		t.Fatal("PNG is not kept as copied")
	}
	if got := size(t, first.AssetPath); got != image.Pt(900, 450) {
		t.Fatalf("preview %v", got)
	}
	tiff := save(picture(1200, 600, imaging.TIFF))
	if filepath.Ext(tiff.OriginalAssetPath) != ".png" || size(t, tiff.OriginalAssetPath) != image.Pt(1200, 600) {
		t.Fatalf("TIFF kept as %s", tiff.OriginalAssetPath)
	}
	if _, err := SaveImage([]byte("not an image"), s.AssetsDir); err == nil {
		t.Fatal("accepted data that is no image")
	}

	check(t, s.AddAttachment(Image, "Image", first))
	again := save(png)
	check(t, s.AddAttachment(Image, "Image", again))
	if len(s.Entries()) != 1 || !exists(first.OriginalAssetPath) || exists(again.OriginalAssetPath) {
		t.Fatal("a rewritten unchanged image must be recorded once")
	}
	must[uint64](t)(s.AddText("between", nil))
	check(t, s.AddAttachment(Image, "Image", save(png)))
	if len(s.Entries()) != 3 {
		t.Fatal("the same image after other content is a new copy")
	}
	check(t, s.Delete(1))
	if exists(first.OriginalAssetPath) || exists(first.AssetPath) || !exists(tiff.AssetPath) {
		t.Fatal("deleting removes the entry's files and no others")
	}
	check(t, s.Clear())
	if left := must[[]os.DirEntry](t)(os.ReadDir(s.AssetsDir)); len(left) != 0 {
		t.Fatalf("clearing leaves %d files", len(left))
	}
}

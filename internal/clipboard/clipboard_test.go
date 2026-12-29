package clipboard

import (
	"runtime"
	"slices"
	"testing"
)

func TestPrefersImage(t *testing.T) {
	for _, c := range []struct {
		text       string
		imageFirst bool
		want       bool
	}{
		{"", false, true},
		{"https://example.com/a.png", true, true},
		{"https://example.com/a.png", false, false},
		{"see https://example.com/a.png", true, false},
		{"A1\tB1", true, false},
	} {
		if prefersImage(c.text, c.imageFirst) != c.want {
			t.Errorf("prefersImage(%q, %v) != %v", c.text, c.imageFirst, c.want)
		}
	}
}

func TestURIList(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("only Wayland exchanges these lists")
	}
	paths := []string{"/tmp/a b.txt", "/tmp/中文#1%.md"}
	if got := parseURIList("# comment\r\nhttps://x.y/\r\n" + uriList(paths)); !slices.Equal(got, paths) {
		t.Errorf("got %q", got)
	}
}

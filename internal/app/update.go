package app

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	releasesPage  = "https://github.com/jimyag/mcga/releases/latest"
	latestRelease = "https://api.github.com/repos/jimyag/mcga/releases/latest"
)

// latestVersion asks GitHub for the version of the newest release.
func latestVersion(ctx context.Context, url string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", errors.New(resp.Status)
	}
	var release struct {
		Tag string `json:"tag_name"`
	}
	if err := json.UnmarshalRead(resp.Body, &release); err != nil {
		return "", err
	}
	return strings.TrimPrefix(release.Tag, "v"), nil
}

// newer reports whether version a, as 1.2.3, comes after b.
func newer(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(as), len(bs)) {
		if x, y := part(as, i), part(bs, i); x != y {
			return x > y
		}
	}
	return false
}

func part(parts []string, i int) int {
	if i >= len(parts) {
		return 0
	}
	number, _, _ := strings.Cut(parts[i], "-")
	n, err := strconv.Atoi(number)
	if err != nil {
		return 0 // no release has such a version
	}
	return n
}

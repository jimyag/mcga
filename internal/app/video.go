package app

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/jimyag/mcga/internal/core"
)

// VideoInfo is what yt-dlp says about a link.
type VideoInfo struct {
	Stream    string
	Headers   map[string]string
	Title     string
	Duration  float64 // seconds
	Thumbnail *ui.Bitmap
}

// VideoState is one link's: loading while both fields are empty.
type VideoState struct {
	Info  *VideoInfo
	Error string
}

// Phase is how far the download is.
type Phase int

const (
	NoDownload Phase = iota
	Preparing
	Downloading
	Processing
	Completed
	Failed
	Cancelled
)

// Running reports whether the download can still be cancelled.
func (p Phase) Running() bool { return p >= Preparing && p <= Processing }

// Download is the state of the one download.
type Download struct {
	Phase    Phase
	Source   string // the text with the link
	Name     string
	Fraction float64 // negative when unknown
	Speed    float64 // bytes a second, 0 when unknown
	ETA      float64 // seconds, 0 when unknown
	Error    string
	File     string
}

// Downloads looks up and downloads videos with yt-dlp.
type Downloads struct {
	States  *ui.Signal[map[string]VideoState] // by URL
	Current *ui.Signal[Download]

	browsers map[string]string // the login that resolved a URL
	cancel   context.CancelFunc
	post     func(func())
	folder   func() (string, error)
	tool     func(name string) string
}

func newDownloads(post func(func())) *Downloads {
	return &Downloads{
		States: ui.NewSignalFunc(map[string]VideoState{}, nil), Current: ui.NewSignal(Download{}),
		browsers: map[string]string{}, post: post, tool: findTool,
		folder: func() (string, error) {
			home, err := os.UserHomeDir()
			return filepath.Join(home, "Downloads"), err
		},
	}
}

// loginBrowsers are those whose cookies yt-dlp may read when the user asks.
func loginBrowsers() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{"safari", "chrome", "firefox"}
	case "windows":
		return []string{"edge", "chrome", "firefox"}
	}
	return []string{"chrome", "chromium", "firefox"}
}

func searchPath() []string {
	dirs := []string{}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".local", "bin"))
	}
	if runtime.GOOS != "windows" {
		dirs = append(dirs, "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin")
	}
	return append(dirs, filepath.SplitList(os.Getenv("PATH"))...)
}

// findTool looks beyond PATH, which a desktop app may get without the shell's additions.
func findTool(name string) string {
	for _, dir := range searchPath() {
		if path, err := exec.LookPath(filepath.Join(dir, name)); err == nil && filepath.IsAbs(path) {
			return path
		}
	}
	return ""
}

// Missing names the tools a download needs that are not installed.
func (d *Downloads) Missing() []string {
	return slices.DeleteFunc([]string{"yt-dlp", "ffmpeg"}, func(name string) bool { return d.tool(name) != "" })
}

func (d *Downloads) command(ctx context.Context, tool string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, tool, args...)
	cmd.Env = append(os.Environ(), "PATH="+strings.Join(searchPath(), string(os.PathListSeparator)))
	killTree(cmd)
	cmd.WaitDelay = 2 * time.Second
	return cmd
}

// Resolve looks a link up once, or again with retry.
func (d *Downloads) Resolve(content, browser string, retry bool) {
	target, ok := core.FindVideo(content)
	if !ok {
		return
	}
	state, known := d.States.Peek()[target.URL]
	if known && (!retry || state == VideoState{}) {
		return
	}
	d.setState(target.URL, VideoState{})
	tool := d.tool("yt-dlp")
	if tool == "" {
		d.setState(target.URL, VideoState{Error: "yt-dlp"})
		return
	}
	go func() {
		info, err := d.probe(tool, target.URL, browser)
		d.post(func() {
			if err != nil {
				d.setState(target.URL, VideoState{Error: err.Error()})
				return
			}
			d.browsers[target.URL] = browser
			d.setState(target.URL, VideoState{Info: info})
		})
	}()
}

func (d *Downloads) setState(link string, s VideoState) {
	states := d.States.Peek()
	states[link] = s
	d.States.Set(states)
}

func cookieArgs(browser string) []string {
	if slices.Contains(loginBrowsers(), browser) {
		return []string{"--cookies-from-browser", browser}
	}
	return nil
}

func (d *Downloads) probe(tool, link, browser string) (*VideoInfo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	args := append([]string{"--ignore-config", "--no-playlist", "--skip-download", "--dump-single-json", "--no-warnings",
		"--socket-timeout", "15", "--retries", "1"}, cookieArgs(browser)...)
	cmd := d.command(ctx, tool, append(args, "--", link)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		text := strings.TrimSpace(stderr.String())
		return nil, errors.New(cmp.Or(text[:min(len(text), 1500)], err.Error()))
	}
	info, thumbnail, err := decodeVideo(stdout.Bytes())
	if err != nil {
		return nil, err
	}
	if thumbnail != "" {
		// The picture is a nicety; the video is there without it.
		if info.Thumbnail, err = fetchPicture(ctx, thumbnail); err != nil {
			log.Printf("video thumbnail: %v", err)
		}
	}
	return info, nil
}

type videoJSON struct {
	Title     string            `json:"title"`
	Duration  float64           `json:"duration"`
	Thumbnail string            `json:"thumbnail"`
	URL       string            `json:"url"`
	Ext       string            `json:"ext"`
	Codec     string            `json:"vcodec"`
	Audio     string            `json:"acodec"`
	Height    float64           `json:"height"`
	Headers   map[string]string `json:"http_headers"`
	Formats   []videoJSON       `json:"formats"`
	Entries   []videoJSON       `json:"entries"`
}

func isWeb(link string) bool {
	u, err := url.Parse(link)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

var errNoVideo = errors.New("未解析到可播放的视频 / No playable video found")

func decodeVideo(data []byte) (info *VideoInfo, thumbnail string, err error) {
	var v videoJSON
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, "", err
	}
	if len(v.Entries) > 0 {
		v = v.Entries[0]
	}
	// Match the Swift preview. Download format selection remains up to yt-dlp.
	var best videoJSON
	score := -1.0
	for _, f := range append(v.Formats, v) {
		known := f.Codec != "" || slices.Contains([]string{"mp4", "webm", "mov", "mkv"}, f.Ext)
		if f.Codec == "none" || !known || !isWeb(f.URL) {
			continue
		}
		rank := f.Height
		if f.Audio != "" && f.Audio != "none" {
			rank += 1_000_000
		}
		if f.Ext == "mp4" {
			rank += 100_000
		}
		if rank > score {
			best, score = f, rank
		}
	}
	if best.URL == "" {
		return nil, "", errNoVideo
	}
	if best.Headers == nil {
		best.Headers = v.Headers
	}
	if !isWeb(v.Thumbnail) {
		v.Thumbnail = ""
	}
	return &VideoInfo{Title: cmp.Or(v.Title, "Video"), Duration: v.Duration, Stream: best.URL, Headers: best.Headers}, v.Thumbnail, nil
}

func fetchPicture(ctx context.Context, link string) (*ui.Bitmap, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, err
	}
	return ui.DecodeBitmapScaled(data, 900)
}

// Start downloads the video of a link at its best quality. One at a time.
func (d *Downloads) Start(content, browser string) {
	target, ok := core.FindVideo(content)
	if !ok || d.cancel != nil {
		return
	}
	state := Download{Phase: Preparing, Source: content, Name: target.Host, Fraction: -1}
	fail := func(err error) {
		state.Phase, state.Error = Failed, err.Error()
		d.Current.Set(state)
	}
	if missing := d.Missing(); len(missing) > 0 {
		fail(errors.New("yt-dlp / ffmpeg: " + strings.Join(missing, ", ")))
		return
	}
	folder, err := d.folder()
	if err == nil {
		err = os.MkdirAll(folder, 0o755)
	}
	if err != nil {
		fail(err)
		return
	}
	args := []string{"--ignore-config", "--no-playlist", "--no-overwrites", "--no-colors",
		"--socket-timeout", "30", "--retries", "3", "--fragment-retries", "3",
		"--newline", "--progress", "--progress-delta", "0.3", "--no-simulate",
		"--format", "bestvideo+bestaudio/best", "--ffmpeg-location", filepath.Dir(d.tool("ffmpeg")),
		"--paths", folder, "--output", "%(title).150B [%(id)s].%(ext)s",
		"--progress-template", "download:" + progressPrefix + "%(progress)j",
		"--progress-template", "postprocess:" + processingPrefix,
		"--print", "after_move:" + filePrefix + "%(filepath)j"}
	args = append(args, cookieArgs(cmp.Or(browser, d.browsers[target.URL]))...)
	ctx, cancel := context.WithCancel(context.Background())
	cmd := d.command(ctx, d.tool("yt-dlp"), append(args, "--", target.URL)...)
	r, w := io.Pipe()
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Start(); err != nil {
		cancel()
		fail(err)
		return
	}
	d.cancel = cancel
	d.Current.Set(state)
	go func() {
		waited := make(chan error, 1)
		go func() {
			err := cmd.Wait()
			w.Close()
			waited <- err
		}()
		lines := bufio.NewScanner(r)
		lines.Buffer(nil, 1<<20)
		for lines.Scan() {
			if state.read(strings.TrimSpace(lines.Text()), folder) {
				next := state
				d.post(func() {
					if d.Current.Peek().Phase.Running() {
						d.Current.Set(next)
					}
				})
			}
		}
		if err := lines.Err(); err != nil {
			r.CloseWithError(err) // an overlong line; let the tool finish without a reader
		}
		err := <-waited
		d.post(func() {
			cancel()
			d.cancel = nil
			if d.Current.Peek().Phase == Cancelled {
				return
			}
			switch {
			case err == nil && state.File != "":
				state.Phase, state.Fraction = Completed, 1
			case state.Error == "" && err != nil:
				state.Phase, state.Error = Failed, err.Error()
			case state.Error == "":
				state.Phase, state.Error = Failed, errNoVideo.Error()
			default:
				state.Phase = Failed
			}
			d.Current.Set(state)
		})
	}()
}

const (
	progressPrefix   = "MCGA_PROGRESS:"
	processingPrefix = "MCGA_PROCESSING"
	filePrefix       = "MCGA_FILE:"
)

// read takes a line of yt-dlp's output and reports whether the state changed.
func (s *Download) read(line, folder string) bool {
	if data, ok := strings.CutPrefix(line, progressPrefix); ok {
		var p struct {
			Status     string  `json:"status"`
			Filename   string  `json:"filename"`
			Total      float64 `json:"total_bytes"`
			Estimate   float64 `json:"total_bytes_estimate"`
			Downloaded float64 `json:"downloaded_bytes"`
			Speed      float64 `json:"speed"`
			ETA        float64 `json:"eta"`
		}
		if json.Unmarshal([]byte(data), &p) != nil {
			return false
		}
		s.Phase = Downloading
		if p.Status == "finished" {
			s.Phase = Processing
		}
		if p.Filename != "" {
			s.Name = filepath.Base(p.Filename)
		}
		s.Fraction, s.Speed, s.ETA = -1, p.Speed, p.ETA
		if total := cmp.Or(p.Total, p.Estimate); total > 0 {
			s.Fraction = min(1, max(0, p.Downloaded/total))
		}
		return true
	}
	if strings.HasPrefix(line, processingPrefix) {
		s.Phase, s.Fraction, s.Speed, s.ETA = Processing, -1, 0, 0
		return true
	}
	if data, ok := strings.CutPrefix(line, filePrefix); ok {
		var path string
		if json.Unmarshal([]byte(data), &path) != nil {
			return false
		}
		path = filepath.Clean(path)
		if rel, err := filepath.Rel(folder, path); err != nil || !filepath.IsLocal(rel) {
			return false
		}
		if _, err := os.Stat(path); err != nil {
			return false
		}
		s.File, s.Name = path, filepath.Base(path)
		return true
	}
	if strings.HasPrefix(line, "ERROR:") {
		s.Error = line[:min(len(line), 1500)]
	}
	return false
}

// Cancel stops the download and what it started, such as ffmpeg.
func (d *Downloads) Cancel() {
	s := d.Current.Peek()
	if d.cancel == nil || !s.Phase.Running() {
		return
	}
	s.Phase = Cancelled
	d.Current.Set(s)
	d.cancel()
}

// Dismiss hides a finished download.
func (d *Downloads) Dismiss() {
	if d.cancel == nil {
		d.Current.Set(Download{})
	}
}

func formatBytes(n float64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	i := 0
	for n >= 1000 && i < len(units)-1 {
		n /= 1000
		i++
	}
	if i == 0 || n >= 100 {
		return fmt.Sprintf("%.0f %s", n, units[i])
	}
	return fmt.Sprintf("%.1f %s", n, units[i])
}

func formatSeconds(s float64) string {
	n := int(math.Round(s))
	if n >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", n/3600, n/60%60, n%60)
	}
	return fmt.Sprintf("%d:%02d", n/60, n%60)
}

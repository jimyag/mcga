package app

import (
	"crypto/rand"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

var gstPlugins string

func inlineVideo(m *Model, info *VideoInfo) {
	open := ui.NewSignal(false)
	frame := s.Of(s.Width(s.Fill), s.Height(190), s.Radius(8), s.Background(s.Palette.Surface))
	ui.Show(open.Get, func() {
		player, err := openPreview(info)
		if err != nil {
			ui.Text(m.tr("无法打开视频预览", "Cannot open video preview"))
			return
		}
		ui.OnCleanup(player.Close)
		ui.Video(player).Fit(ui.Contain).Style(frame)
		ui.Show(func() bool { return player.Err() != nil }, func() { ui.Text(m.tr("视频播放失败", "Playback failed")) }, func() {
			progress := ui.NewSignal(0.0)
			ui.Effect(func() {
				if d := player.Duration(); d > 0 {
					progress.Set(float64(player.Position()) / float64(d))
				}
			})
			ui.Slider(progress, 0, 1).Style(s.Width(s.Fill)).OnChange(func() {
				if d := player.Duration(); d > 0 {
					player.Seek(time.Duration(float64(d) * progress.Peek()))
				}
			})
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				smallButton(func() string {
					if player.IsPlaying() {
						return m.Tr("暂停", "Pause")
					}
					return m.Tr("播放", "Play")
				}, func() {
					if player.Playing() {
						player.Pause()
					} else {
						player.Play()
					}
				})
				muted := ui.NewSignal(false)
				smallButton(func() string {
					if muted.Get() {
						return m.Tr("取消静音", "Unmute")
					}
					return m.Tr("静音", "Mute")
				}, func() { muted.Set(!muted.Peek()); player.SetMuted(muted.Peek()) })
				ui.Text(func() string { return formatSeconds(player.Position().Seconds()) }).Style(small)
			})
		})
	}, func() {
		if info.Thumbnail != nil {
			ui.Image(info.Thumbnail).Fit(ui.Contain).Style(frame)
		}
	})
	smallButton(func() string {
		if open.Get() {
			return m.Tr("关闭预览", "Close preview")
		}
		return m.Tr("预览视频", "Preview video")
	}, func() { open.Set(!open.Peek()) })
}

func openPreview(info *VideoInfo) (*ui.VideoPlayer, error) {
	if gstPlugins != "" && os.Getenv("GST_PLUGIN_PATH_1_0") == "" {
		if err := os.Setenv("GST_PLUGIN_PATH_1_0", gstPlugins); err != nil {
			return nil, err
		}
	}
	link := info.Stream
	u, err := url.Parse(link)
	if err != nil {
		return nil, err
	}
	// HLS playlists need their original base URL for relative segment paths.
	if len(info.Headers) > 0 && !strings.HasSuffix(strings.ToLower(u.Path), ".m3u8") {
		url, closeRelay, err := previewURL(info)
		if err != nil {
			return nil, err
		}
		ui.OnCleanup(closeRelay)
		link = url
	}
	return video.OpenURL(link)
}

// MyGo accepts a URL but no request headers. Serve just this stream to the
// native player while the preview is visible, preserving byte-range seeks.
func previewURL(info *VideoInfo) (string, func(), error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	path := "/" + rand.Text()
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 15 * time.Second}
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path || (r.Method != "GET" && r.Method != "HEAD") {
			http.NotFound(w, r)
			return
		}
		req, err := http.NewRequestWithContext(r.Context(), r.Method, info.Stream, nil)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		for name, value := range info.Headers {
			switch http.CanonicalHeaderKey(name) {
			case "User-Agent", "Referer", "Origin", "Accept", "Accept-Language":
				req.Header.Set(name, value)
			}
		}
		if v := r.Header.Get("Range"); v != "" {
			req.Header.Set("Range", v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		for _, key := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "Last-Modified", "ETag"} {
			if v := resp.Header.Get(key); v != "" {
				w.Header().Set(key, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		if _, err := io.Copy(w, resp.Body); err != nil {
			panic(http.ErrAbortHandler)
		}
	})
	go func() {
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			logError("serving preview", err)
		}
	}()
	return "http://" + listener.Addr().String() + path, func() { logError("closing preview", server.Close()) }, nil
}

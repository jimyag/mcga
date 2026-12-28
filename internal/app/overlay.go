package app

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/jimyag/mcga/internal/core"
)

const (
	overlayWidth  = 360
	overlayMargin = 8
	maxOverlays   = 2
	tick          = 100 * time.Millisecond
)

// shownResult is a result with its place, which decides how it looks.
type shownResult struct {
	Index int
	core.Result
}

// overlay is the card of one copy.
type overlay struct {
	m       *Model
	id      int
	content string
	results *ui.Signal[[]shownResult]
	left    *ui.Signal[float64] // of the display time, 1 to 0
	// resize is told the height the content takes.
	resize      func(height float32)
	openHistory func()
	close       func()
}

func newOverlay(m *Model, id int, content string, results []core.Result) *overlay {
	o := &overlay{m: m, id: id, content: content, results: ui.NewSignalFunc[[]shownResult](nil, slices.Equal), left: ui.NewSignal(1.0)}
	o.set(results)
	return o
}

func (o *overlay) set(results []core.Result) {
	shown := make([]shownResult, len(results))
	for i, r := range results {
		shown[i] = shownResult{i, r}
	}
	o.results.Set(shown)
}

func (o *overlay) view() {
	c := ui.Current()
	useTheme()
	c.Root().Style(s.Background(s.Transparent))
	hovering := false
	m := o.m
	ui.Column().Style(cardStyle, s.Height(s.Fill)).OnHover(func(in bool) { hovering = in }).Children(func() {
		header := o.header()
		var body, content ui.Element
		body = ui.ScrollView().Selectable().Style(s.Grow(1), s.Height(0), s.Width(s.Fill)).Children(func() {
			content = ui.Column().Style(s.Padding(0, 12, 14, 14), s.Gap(10), s.Width(s.Fill), s.NoShrink(true)).Children(func() {
				ui.For(o.results, func(r shownResult) shownResult { return r }, o.result)
			})
		})
		const barAndBorders = 3 + 2
		followHeight(func() float32 { return header.Size().Get().Height + content.Size().Get().Height + barAndBorders }, o.resize)
		// Selecting copies, as in a terminal: the card never needs the keyboard.
		ui.Watch(func() string {
			if body.Selecting() {
				return ""
			}
			var parts []string
			for _, t := range body.SelectedTexts() {
				parts = append(parts, string([]rune(t.Text)[t.Start:t.End]))
			}
			return strings.Join(parts, "\n")
		}, func(text, _ string) {
			if text != "" {
				m.CopyAndRecord(text)
			}
		})
		ui.Box().Style(s.Height(3), s.Width(s.Fill), s.NoShrink(true), s.Background(s.Palette.Surface)).Children(func() {
			ui.Box().Style(s.Height(3), s.Background(s.Palette.Accent), s.Width(func() s.Length { return s.Percent(float32(o.left.Get() * 100)) }))
		})
	})

	// The time runs only while the pointer is elsewhere, so a result being read stays.
	life := time.Duration(m.Prefs.OverlaySeconds.Peek()) * time.Second
	left := life
	var count func()
	count = func() {
		if hovering || o.resolving() {
			left = life
		} else {
			left -= tick
		}
		if left <= 0 {
			o.close()
			return
		}
		o.left.Set(float64(left) / float64(life))
		c.After(tick, count)
	}
	c.After(tick, count)
}

// resolving reports whether a video is still being looked up.
func (o *overlay) resolving() bool {
	target, ok := core.FindVideo(o.content)
	if !ok || !slices.ContainsFunc(o.results.Peek(), func(r shownResult) bool { return r.Parser == core.VideoDownload }) {
		return false
	}
	return o.m.Downloads.States.Peek()[target.URL] == VideoState{}
}

var cardStyle = s.Of(s.Width(overlayWidth), s.Radius(14), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip))

// followHeight tells resize of the height content takes, as it changes.
func followHeight(height func() float32, resize func(float32)) {
	ui.Watch(height, func(h, before float32) {
		if before > 0 { // else nothing is laid out yet
			resize(h)
		}
	})
}

func (o *overlay) header() ui.Element {
	m := o.m
	first := func() core.Result {
		if r := o.results.Get(); len(r) > 0 {
			return r[0].Result
		}
		return core.Result{}
	}
	return ui.Row().Style(s.Padding(12, 10, 10, 14), s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		ui.Dynamic(func() { glyph(categoryIcons[m.Category(first().Parser)], 22) })
		preview := []rune(strings.Join(strings.Fields(o.content), " "))
		ui.Text(string(preview[:min(len(preview), 80)])).Style(small, codeFont(o.content), muted, s.SingleLine(true), s.Grow(1), s.Width(0))
		iconButton(iconHistory, m.tr("在历史中打开", "Open in history"), o.openHistory)
		iconButton(iconCopy, m.tr("复制第一条结果", "Copy first result"), func() {
			r := first()
			m.CopyAndRecord(m.Category(r.Parser).Content(r))
		})
		iconButton(iconClose, m.tr("关闭", "Close"), o.close)
	})
}

func (o *overlay) result(r shownResult) {
	category := o.m.Category(r.Parser)
	ui.Column().Style(s.Gap(8), s.Width(s.Fill), s.NoShrink(true)).Children(func() {
		if r.Index > 0 {
			ui.Divider()
		}
		ui.Row().Unselectable().Children(func() { parserBadge(r.Parser, r.Index == 0) })
		if r.Parser == core.VideoDownload {
			ui.Column().Unselectable().Style(s.Width(s.Fill)).Children(func() { videoPreview(o.m, o.content) })
		}
		// Data formats only describe the input in Parsed; the content follows it.
		if category == core.DataFormat {
			ui.Text(r.Parsed).Style(small, muted)
			if r.Details != "" {
				resultText(r.Details, false, 12.5)
			}
			return
		}
		resultText(category.Content(r.Result), category.ShowsFields(), 16)
	})
}

func downloadCard(m *Model, resize func(float32)) {
	useTheme()
	ui.Current().Root().Style(s.Background(s.Transparent))
	d := m.Downloads
	phase := func() Phase { return d.Current.Get().Phase }
	title := func() string {
		switch phase() {
		case Preparing:
			return m.Tr("准备下载…", "Preparing…")
		case Downloading:
			return m.Tr("正在下载", "Downloading")
		case Processing:
			return m.Tr("正在处理…", "Processing…")
		case Completed:
			return m.Tr("下载完成", "Download complete")
		case Failed:
			return m.Tr("下载失败", "Download failed")
		case Cancelled:
			return m.Tr("已取消", "Cancelled")
		}
		return ""
	}
	el := ui.Column().Style(cardStyle, s.Padding(14), s.Gap(8), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			icon(iconDownload, 16)
			ui.Text(title).Style(s.FontSize(13), semi, s.Grow(1))
			ui.Show(func() bool { return phase().Running() },
				func() { smallButton(m.tr("取消", "Cancel"), d.Cancel) },
				func() { iconButton(iconClose, m.tr("关闭", "Close"), d.Dismiss) })
		})
		ui.Text(func() string { return d.Current.Get().Name }).Style(small, muted, s.MaxLines(2), s.BreakAll(true))
		ui.Show(func() bool { return phase().Running() }, func() {
			ui.ProgressBar(func() float64 { return d.Current.Get().Fraction }).Label(title)
			ui.Text(func() string {
				st := d.Current.Get()
				var parts []string
				if st.Speed > 0 {
					parts = append(parts, formatBytes(st.Speed)+"/s")
				}
				if st.ETA > 0 {
					parts = append(parts, m.Tr("剩余 ", "left ")+formatSeconds(st.ETA))
				}
				return strings.Join(parts, " · ")
			}).Style(s.FontSize(11), muted)
		})
		ui.Show(func() bool { return phase() == Completed }, func() {
			ui.Row().Style(s.Gap(8)).Children(func() {
				smallButton(m.tr("打开", "Open"), func() { logError("opening the video", mygo.Shell.OpenPath(d.Current.Peek().File)) })
				smallButton(m.showInFolder, func() { logError("showing the video", mygo.Shell.RevealItem(d.Current.Peek().File)) })
			})
		})
		ui.Show(func() bool { return phase() == Failed || phase() == Cancelled }, func() {
			ui.Text(func() string { return d.Current.Get().Error }).Style(s.FontSize(11), muted, s.MaxLines(4))
			ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
				smallButton(m.tr("重试", "Retry"), func() { d.Start(d.Current.Peek().Source, "") })
				loginMenu(m, m.tr("使用登录状态重试", "Retry with login"), func(b string) { d.Start(d.Current.Peek().Source, b) })
			})
		})
	})
	followHeight(func() float32 { return el.Size().Get().Height }, resize)
}

// overlays places the cards near the top right corner, the newest on top.
type overlays struct {
	m           *Model
	openHistory func()
	cards       []*card // oldest first
	download    *card
	lastID      int // the last copy that got a card
}

type card struct {
	*overlay // nil for the download
	win      *mygo.Window
	// height is what the content takes. The window's own lags behind it.
	height int
}

func workArea() mygo.Rectangle {
	return mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).WorkArea
}

// open shows a card. view gets the function to tell its height.
func (p *overlays) open(c *card, title string, view func(resize func(float32))) {
	area := workArea()
	c.height = 120
	resize := func(h float32) {
		c.height = min(int(math.Ceil(float64(h))), area.Height/2) // beyond which the content scrolls
		if c.win != nil {                                         // nil while the window lays out its first frame
			p.layout()
		}
	}
	// Frameless, above others and out of the taskbar is what makes it a
	// surface of the layer shell on Wayland, where only those have a position.
	c.win = mygo.NewWindow(mygo.WindowOptions{
		Title: title, Frameless: true, Transparent: true, AlwaysOnTop: true, SkipTaskbar: true, Hidden: true, DisableResize: true, CornerRadius: 14,
		Width: overlayWidth, Height: c.height,
		Position: &mygo.Point{X: area.X + area.Width - overlayWidth - overlayMargin, Y: area.Y + overlayMargin},
		Content:  ui.View(func() { view(resize) }),
	})
	p.layout()
	c.win.ShowInactive()
}

// show shows a copy's results, or adds later ones to its card. Once the card
// is gone, later results stay in history instead of popping up again.
func (p *overlays) show(id int, content string, results []core.Result) {
	if i := slices.IndexFunc(p.cards, func(c *card) bool { return c.id == id }); i >= 0 {
		p.cards[i].set(results)
		return
	}
	if id == p.lastID {
		return
	}
	p.lastID = id
	for len(p.cards) >= maxOverlays {
		p.remove(p.cards[0])
	}
	c := &card{overlay: newOverlay(p.m, id, content, results)}
	c.openHistory = p.openHistory
	c.close = func() { p.remove(c) }
	p.cards = append(p.cards, c)
	p.open(c, "MCGA", func(resize func(float32)) { c.resize = resize; c.view() })
}

func (p *overlays) remove(c *card) {
	i := slices.Index(p.cards, c)
	if i < 0 {
		return
	}
	p.cards = slices.Delete(p.cards, i, i+1)
	c.win.Destroy()
	p.layout()
}

// showDownload follows the download with a card above the others.
func (p *overlays) showDownload(active bool) {
	switch {
	case active && p.download == nil:
		p.download = &card{}
		p.open(p.download, "MCGA Download", func(resize func(float32)) { downloadCard(p.m, resize) })
	case !active && p.download != nil:
		p.download.win.Destroy()
		p.download = nil
		p.layout()
	}
}

func (p *overlays) layout() {
	area := workArea()
	y := area.Y + overlayMargin
	place := func(c *card) {
		c.win.SetBounds(mygo.Rectangle{X: area.X + area.Width - overlayWidth - overlayMargin, Y: y, Width: overlayWidth, Height: c.height})
		y += c.height + max(10, area.Height*12/1000)
	}
	if p.download != nil {
		place(p.download)
	}
	for _, c := range slices.Backward(p.cards) {
		place(c)
	}
}

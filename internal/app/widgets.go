package app

import (
	"runtime"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/jimyag/mcga/internal/core"
	"github.com/jimyag/mcga/internal/history"
)

func svg(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

var (
	iconSearch   = svg(`<circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/>`)
	iconClose    = svg(`<path d="M6 6l12 12M18 6 6 18"/>`)
	iconSettings = svg(`<path d="M4 7h9M19 7h1M4 17h1M11 17h9"/><circle cx="16" cy="7" r="3"/><circle cx="8" cy="17" r="3"/>`)
	iconPause    = svg(`<path d="M9 5v14M15 5v14"/>`)
	iconTrash    = svg(`<path d="M4 6h16M9 6V4h6v2M6 6l1 14h10l1-14M10 11v5M14 11v5"/>`)
	iconPin      = svg(`<path d="M12 16v6M8 3h8M9 3v7l-3 4v2h12v-2l-3-4V3"/>`)
	iconUnpin    = svg(`<path d="M12 16v6M8 3h8M9 3v7l-3 4v2h12v-2l-3-4V3M3 3l18 18"/>`)
	iconCopy     = svg(`<rect x="9" y="9" width="12" height="12" rx="2"/><path d="M5 15H3V5a2 2 0 0 1 2-2h10v2"/>`)
	iconHistory  = svg(`<path d="M3 4v5h5M3.5 9a9 9 0 1 1-.5 5M12 7v5l3 2"/>`)
	iconWarning  = svg(`<path d="M12 3 2 20h20zM12 10v4M12 17v.1"/>`)
	iconCheck    = svg(`<path d="m5 12 5 5 9-10"/>`)
	iconDownload = svg(`<circle cx="12" cy="12" r="9"/><path d="M12 7v9M8.500 12.500 12 16l3.500-3.500"/>`)
	iconBell     = svg(`<path d="M6 9a6 6 0 0 1 12 0c0 6 2 8 2 8H4s2-2 2-8M10 21h4"/>`)
	iconBellOff  = svg(`<path d="M6 9a6 6 0 0 1 12 0c0 6 2 8 2 8H4s2-2 2-8M10 21h4M3 3l18 18"/>`)
	iconArrow    = svg(`<path d="M5 12h14M13 6l6 6-6 6"/>`)
	iconInbox    = svg(`<path d="M3 13h5l2 3h4l2-3h5M6 5h12l3 8v6H3v-6z"/>`)
	iconImage    = svg(`<rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="8.500" cy="9.500" r="1.500"/><path d="m4 18 5-5 3 3 4-4 4 4"/>`)
	iconFile     = svg(`<path d="M6 3h8l5 5v13H6zM14 3v5h5"/>`)
	iconText     = svg(`<path d="M4 6h16M4 12h16M4 18h10"/>`)

	categoryIcons = map[core.Category]*ui.SVG{
		core.Custom:     svg(`<path d="m5 7 5 5-5 5M12 18h7"/>`),
		core.Generator:  svg(`<path d="M12 3l2 7 7 2-7 2-2 7-2-7-7-2 7-2z"/>`),
		core.Identifier: svg(`<path d="M5 9h15M4 15h15M10 4 8 20M16 4l-2 16"/>`),
		core.Network:    svg(`<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c5 5 5 13 0 18M12 3c-5 5-5 13 0 18"/>`),
		core.Time:       svg(`<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>`),
		core.DataFormat: svg(`<path d="M8 4C4 4 7 11 3.500 12 7 13 4 20 8 20M16 4c4 0 1 7 4.500 8-3.500 1-.5 8-4.500 8"/>`),
		core.Text:       iconText,
	}
)

func categoryTitle(m *Model, c core.Category) string {
	switch c {
	case core.Custom:
		return m.Tr("自定义命令", "Custom commands")
	case core.Generator:
		return m.Tr("生成器 · 输入关键词触发", "Generators · triggered by keywords")
	case core.Identifier:
		return m.Tr("标识与编号", "Identifiers & numbers")
	case core.Network:
		return m.Tr("网络", "Network")
	case core.Time:
		return m.Tr("时间", "Time")
	case core.DataFormat:
		return m.Tr("数据格式", "Data formats")
	}
	return m.Tr("文本与编码", "Text & encoding")
}

func kindTitle(m *Model, k history.Kind) string {
	switch k {
	case history.Image:
		return m.now("图片", "Image")
	case history.File:
		return m.now("文件", "File")
	}
	return m.now("文本", "Text")
}

func entryIcon(m *Model, e history.Entry) *ui.SVG {
	switch {
	case len(e.Results) > 0:
		return categoryIcons[m.Category(e.Results[0].Parser)]
	case e.Kind == history.Image:
		return iconImage
	case e.Kind == history.File:
		return iconFile
	}
	return iconText
}

var (
	warningText = s.LightDark(s.Hex("#B85C00"), s.Hex("#F0A04B"))
	warningFill = s.LightDark(s.Hex("#FCE9D8"), s.Hex("#3A2918"))
	badgeFill   = s.LightDark(s.Hex("#DDE6E5"), s.Hex("#243033"))
	keyCapFill  = s.LightDark(s.Hex("#F4F7F6"), s.Hex("#202B2E"))
	cardFill    = s.LightDark(s.Hex("#F8FAFA"), s.Hex("#1A2124"))
	accentTint  = s.Palette.Accent.Alpha(0.18)
)

// useTheme gives a window MCGA's colors, light and dark.
func useTheme() {
	set := func(t ui.Theme, window, surface, hover, border, text, muted, accent string) *ui.Theme {
		t.Background, t.Surface, t.SurfaceHover, t.Border = s.Hex(window), s.Hex(surface), s.Hex(hover), s.Hex(border)
		t.Text, t.TextMuted, t.Accent, t.Focus = s.Hex(text), s.Hex(muted), s.Hex(accent), s.Hex(accent)
		t.InactiveAccent = s.Color{} // the overlay never becomes active
		return &t
	}
	ui.Current().SetThemes(
		set(*ui.LightTheme(), "#F4F7F6", "#E4EBEA", "#DCE7E5", "#CBD8D6", "#142122", "#4C6163", "#1A7E8C"),
		set(*ui.DarkTheme(), "#101314", "#263236", "#243236", "#324246", "#F2F7F7", "#AFC2C4", "#3FA7B6"),
	)
}

var (
	muted = s.TextColor(s.Palette.TextMuted)
	semi  = s.FontWeight(s.Semibold)
	small = s.FontSize(12)

	iconButtonStyle = s.Of(s.Width(28), s.Height(28), s.Radius(7), s.NoShrink(true), muted,
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Pressed(s.Background(s.Palette.SurfacePressed)))
)

func icon(v *ui.SVG, size float32) ui.Element {
	return ui.Icon(v).Style(s.Width(size), s.Height(size), s.NoShrink(true))
}

// codeFont is fixed-width, but for text with Chinese, which it would space out.
func codeFont(text string) s.Attr {
	if strings.ContainsFunc(text, func(r rune) bool { return r >= 0x2E80 }) {
		return s.Of()
	}
	return s.Font("monospace")
}

// iconButton is a button with only an icon, named by its tooltip.
func iconButton(v *ui.SVG, label func() string, click func()) ui.Element {
	return ui.ButtonBase().Label(label).Tooltip(label).KeepFocus().OnClick(click).Style(iconButtonStyle).
		Children(func() { icon(v, 15) })
}

func smallButton(label func() string, click func()) ui.Element {
	return ui.Button(label).KeepFocus().OnClick(click).Style(small, s.Padding(4, 10), s.NoShrink(true))
}

// glyph is an icon on a soft square, as at the start of a history row.
func glyph(v *ui.SVG, size float32) {
	ui.Box().Style(s.Width(size), s.Height(size), s.Radius(size*0.25), s.NoShrink(true), s.Background(badgeFill), muted, s.Align(s.Center), s.Justify(s.Center)).
		Children(func() { icon(v, size*0.55) })
}

func parserBadge(name string, primary bool) {
	look := s.Of(s.Background(badgeFill), muted)
	if primary {
		look = s.Of(s.Background(accentTint), s.TextColor(s.Palette.Accent))
	}
	ui.Text(name).Style(s.FontSize(11.5), semi, s.Padding(2, 8), s.Radius(9), s.AlignSelf(s.Start), s.SingleLine(true), look)
}

func keyCap(key string) {
	ui.Text(key).Style(s.FontSize(11), s.Padding(1, 5), s.MinWidth(18), s.TextAlign(s.Center), s.Radius(4), s.NoShrink(true),
		s.NoWrap(true), s.Background(keyCapFill), s.BorderWidth(1), s.BorderColor(s.Palette.Border), muted)
}

// modKey is the key of the app's shortcuts as this system's keyboards name it.
func modKey() string {
	if runtime.GOOS == "darwin" {
		return "⌘"
	}
	return "Ctrl"
}

func shortcutText(key string) string {
	if runtime.GOOS == "darwin" {
		return "⌘" + key
	}
	return "Ctrl+" + key
}

// maxShown bounds what is laid out: a 256 KiB copy would be slow, and copying still takes all of it.
const maxShown = 4000

func shorten(text string) string {
	if len(text) <= maxShown {
		return text
	}
	runes := []rune(text)
	if len(runes) <= maxShown {
		return text
	}
	return string(runes[:maxShown]) + "…"
}

// resultText shows a result: fields in two columns, or the text as it is.
func resultText(text string, fields bool, headline float32) {
	if fields {
		if head, rows, ok := core.Layout(text); ok {
			ui.Column().Style(s.Gap(5), s.Width(s.Fill)).Children(func() {
				if head != "" {
					ui.Text(shorten(head)).Style(s.FontSize(headline), semi, s.BreakAll(false))
				}
				ui.Box().Style(s.Columns(s.Tracks(s.FitContent(), s.Fr(1))), s.GapY(5), s.GapX(12), s.Width(s.Fill)).Children(func() {
					for _, f := range rows {
						ui.Text(f.Label).Style(s.FontSize(12.5), muted, s.NoWrap(true))
						ui.Text(shorten(f.Value)).Style(s.FontSize(12.5), codeFont(f.Value), s.BreakAll(true))
					}
				})
			})
			return
		}
	}
	size := float32(12.5)
	if len(text) <= 40 && !strings.Contains(text, "\n") {
		size = headline
	}
	ui.Text(shorten(text)).Style(s.FontSize(size), codeFont(text), s.Width(s.Fill), s.BreakAll(true))
}

// segmented is a row of choices, of which sig holds the index.
func segmented(sig *ui.Signal[int], label func() string, n int, name func(i int) string, content func(i int)) {
	ui.Row().Role(ui.RoleRadioGroup).Label(label).Style(s.Padding(2), s.Gap(1), s.Radius(7), s.Background(s.Palette.Surface), s.NoShrink(true)).Children(func() {
		for i := range n {
			chosen := func() bool { return sig.Get() == i }
			title := func() string { return name(i) }
			ui.ButtonBase().Role(ui.RoleRadio).Checked(chosen).Label(title).Tooltip(title).KeepFocus().OnClick(func() { sig.Set(i) }).
				Style(s.Height(22), s.MinWidth(30), s.Padding(0, 9), s.Radius(5), s.FontSize(11.5), muted,
					s.Hover(s.TextColor(s.Palette.Text)),
					s.Checked(s.Background(s.Palette.Background), s.TextColor(s.Palette.Text), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.15)}))).
				Children(func() { content(i) })
		}
	})
}

// step moves a choice of n by offset, around either end.
func step(sig *ui.Signal[int], n, offset int) { sig.Set((sig.Peek() + offset + n) % n) }

// videoPreview shows what is known about a link's video, and offers the download.
func videoPreview(m *Model, content string) {
	target, ok := core.FindVideo(content)
	if !ok {
		return
	}
	d := m.Downloads
	ui.Current().Post(func() { d.Resolve(content, "", false) }) // which tells the views, so not while one is made
	state := ui.NewMemo(func() VideoState { return d.States.Get()[target.URL] })
	ui.Dynamic(func() {
		st := state.Get()
		ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
			switch {
			case st.Info != nil:
				ui.Text(st.Info.Title).Style(s.FontSize(14), semi, s.MaxLines(3))
				if st.Info.Thumbnail != nil {
					ui.Image(st.Info.Thumbnail).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(190), s.Radius(8), s.Background(s.Palette.Surface))
				}
				if st.Info.Duration > 0 {
					ui.Text(func() string { return m.Tr("时长：", "Duration: ") + formatSeconds(st.Info.Duration) }).Style(small, muted)
				}
				downloadButton(m, content)
			case st.Error == "yt-dlp":
				ui.Text(m.tr("下载不可用：缺少 yt-dlp", "Download unavailable: missing yt-dlp")).Style(small, muted)
			case st.Error != "":
				ui.Text(m.tr("视频解析不可用", "Video unavailable")).Style(small, semi)
				ui.Text(st.Error).Style(s.FontSize(11), muted, s.MaxLines(4))
				ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
					smallButton(m.tr("重新解析", "Retry"), func() { d.Resolve(content, "", true) })
					loginMenu(m, m.tr("使用登录状态解析", "Resolve with login"), func(browser string) { d.Resolve(content, browser, true) })
				})
			default:
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Spinner()
					ui.Text(m.tr("正在解析视频…", "Resolving video…")).Style(small)
				})
			}
		})
	})
}

// loginMenu lets yt-dlp read a browser's cookies, which only the user's click does.
func loginMenu(m *Model, label func() string, use func(browser string)) {
	ui.MenuButton(ui.Untrack(label), func(menu *ui.Menu) {
		for _, b := range loginBrowsers() {
			menu.Item(strings.ToUpper(b[:1]) + b[1:]).OnClick(func() { use(b) })
		}
	}).Style(small, s.Padding(4, 10))
}

func downloadButton(m *Model, content string) {
	missing := m.Downloads.Missing()
	ui.Button("").Label(m.tr("下载视频（最高画质）", "Download video (best quality)")).KeepFocus().
		Disabled(func() bool { return len(missing) > 0 || m.Downloads.Current.Get().Phase.Running() }).
		OnClick(func() { m.Downloads.Start(content, "") }).Style(small, s.AlignSelf(s.Start), s.Gap(6)).Children(func() {
		icon(iconDownload, 14)
		ui.Text(m.tr("下载视频（最高画质）", "Download video (best quality)"))
	})
	if len(missing) > 0 {
		ui.Text(func() string {
			return m.Tr("下载不可用：缺少 ", "Download unavailable: missing ") + strings.Join(missing, ", ")
		}).Style(small, muted)
	}
}

func countDistinct(names []string) int {
	names = slices.Clone(names)
	slices.Sort(names)
	return len(slices.Compact(names))
}

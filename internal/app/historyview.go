package app

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/jimyag/mcga/internal/core"
	"github.com/jimyag/mcga/internal/history"
)

const (
	historyWidth  = 720
	historyHeight = 680
)

var (
	kinds   = []history.Kind{"", history.Text, history.Image, history.File} // "" for all
	dayRows = []int{0, 1, 7, 30}                                            // calendar days back, today included; 0 for all
)

// historyRow is an entry or, without one, the title of a day.
type historyRow struct {
	title string
	entry *history.Entry
}

func (r historyRow) key() string {
	if r.entry == nil {
		return "title " + r.title
	}
	return fmt.Sprint(r.entry.ID)
}

// historyView is the history window. Its keys act on the chosen entry, or on
// one of its results while onResults is set.
type historyView struct {
	m            *Model
	query        *ui.Signal[string]
	kind         *ui.Signal[int] // index of kinds
	days         *ui.Signal[int] // index of dayRows
	category     *ui.Signal[int] // 0 for all, else 1 + index of core.Categories
	chosen       *ui.Signal[uint64]
	onResults    *ui.Signal[bool]
	resultIndex  *ui.Signal[int]
	confirmClear *ui.Signal[bool]
	update       *ui.Signal[string] // a newer version

	shown  *ui.Memo[[]history.Entry]
	rows   *ui.Memo[[]historyRow]
	list   *ui.ListElement[historyRow, string]
	search *ui.TextInputElement

	openSettings, openUpdate, close func()
	// paste types the copied payload into the app used before, where the system allows it.
	paste    func()
	canPaste bool
}

func newHistoryView(m *Model) *historyView {
	return &historyView{
		m: m, query: ui.NewSignal(""), kind: ui.NewSignal(0), days: ui.NewSignal(0), category: ui.NewSignal(0),
		chosen: ui.NewSignal[uint64](0), onResults: ui.NewSignal(false), resultIndex: ui.NewSignal(0),
		confirmClear: ui.NewSignal(false), update: ui.NewSignal(""),
	}
}

// reset is how the window opens: everything, with the newest entry chosen.
func (h *historyView) reset() {
	h.query.Set("")
	h.kind.Set(0)
	h.days.Set(0)
	h.category.Set(0)
	h.confirmClear.Set(false)
	h.m.refresh() // the times shown are relative
	h.onResults.Set(false)
	h.resultIndex.Set(0)
	h.chosen.Set(0)
	if entries := h.m.Entries.Peek(); len(entries) > 0 {
		h.chosen.Set(entries[0].ID)
	}
}

func (h *historyView) filter() []history.Entry {
	query := strings.ToLower(strings.TrimSpace(h.query.Get()))
	kind, days, category := kinds[h.kind.Get()], dayRows[h.days.Get()], h.category.Get()
	since := startOfDay(time.Now()).AddDate(0, 0, 1-days)
	var out []history.Entry
	for _, e := range h.m.Entries.Get() {
		if kind != "" && e.Kind != kind || days > 0 && e.Timestamp.Before(since) {
			continue
		}
		if category > 0 && !slices.ContainsFunc(e.Results, func(r core.Result) bool { return h.m.Category(r.Parser) == core.Categories[category-1] }) {
			continue
		}
		if query == "" || matches(e, query) {
			out = append(out, e)
		}
	}
	return out
}

func matches(e history.Entry, query string) bool {
	has := func(text string) bool { return strings.Contains(strings.ToLower(text), query) }
	if has(e.Original) || has(e.Preview) {
		return true
	}
	if a := e.Attachment; a != nil && (has(a.FilePath) || has(a.FileType) || has(a.TextPreview)) {
		return true
	}
	return slices.ContainsFunc(e.Results, func(r core.Result) bool { return has(r.Parser) || has(r.Parsed) || has(r.Details) })
}

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Local().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

func (h *historyView) grouped() []historyRow {
	var rows []historyRow
	last := ""
	entries := h.shown.Get()
	for i := range entries {
		title := h.m.now("置顶", "Pinned")
		if !entries[i].Pinned {
			title = h.dayTitle(entries[i].Timestamp)
		}
		if title != last {
			rows = append(rows, historyRow{title: title})
			last = title
		}
		rows = append(rows, historyRow{entry: &entries[i]})
	}
	return rows
}

func (h *historyView) dayTitle(t time.Time) string {
	switch day, today := startOfDay(t), startOfDay(time.Now()); {
	case day.Equal(today):
		return h.m.now("今天", "Today")
	case day.Equal(today.AddDate(0, 0, -1)):
		return h.m.now("昨天", "Yesterday")
	}
	return t.Local().Format(h.m.now("2006年1月2日", "Jan 2, 2006"))
}

func (h *historyView) rowTime(t time.Time) string {
	if !startOfDay(t).Equal(startOfDay(time.Now())) {
		return t.Local().Format("15:04")
	}
	switch ago := time.Since(t); {
	case ago < time.Minute:
		return h.m.now("刚刚", "Just now")
	case ago < time.Hour:
		return fmt.Sprintf(h.m.now("%d 分钟前", "%d min ago"), int(ago.Minutes()))
	default:
		return fmt.Sprintf(h.m.now("%d 小时前", "%d hr ago"), int(ago.Hours()))
	}
}

// entry is the chosen one, nil for none.
func (h *historyView) entry() *history.Entry {
	entries := h.shown.Get()
	i := slices.IndexFunc(entries, func(e history.Entry) bool { return e.ID == h.chosen.Get() })
	if i < 0 {
		return nil
	}
	return &entries[i]
}

// choose chooses the entry at i of those shown.
func (h *historyView) choose(i int) {
	entries := h.shown.Peek()
	if len(entries) == 0 {
		h.chosen.Set(0)
		return
	}
	i = min(max(i, 0), len(entries)-1)
	h.chosen.Set(entries[i].ID)
	h.onResults.Set(false)
	h.resultIndex.Set(0)
	row := slices.IndexFunc(h.rows.Peek(), func(r historyRow) bool { return r.entry != nil && r.entry.ID == entries[i].ID })
	if h.list != nil && row >= 0 {
		if i == 0 {
			row = 0 // with its title
		}
		h.list.ScrollTo(row, 0)
	}
}

func (h *historyView) index() int {
	return slices.IndexFunc(h.shown.Peek(), func(e history.Entry) bool { return e.ID == h.chosen.Peek() })
}

func (h *historyView) move(by int) {
	if !h.onResults.Peek() {
		h.choose(h.index() + by)
		return
	}
	if e := h.entry(); e != nil && len(e.Results) > 0 {
		h.resultIndex.Set(min(max(h.resultIndex.Peek()+by, 0), len(e.Results)-1))
	}
}

func original(e *history.Entry) Payload {
	if a := e.Attachment; a != nil {
		if a.FilePath != "" {
			return Payload{File: a.FilePath}
		}
		// Entries from before copied images were kept have only the preview.
		return Payload{Image: cmp.Or(a.OriginalAssetPath, a.AssetPath)}
	}
	return Payload{Text: cmp.Or(e.Original, e.Preview)}
}

func (h *historyView) payload(e *history.Entry) Payload {
	if !h.onResults.Peek() {
		return original(e)
	}
	if len(e.Results) > 0 {
		r := e.Results[min(h.resultIndex.Peek(), len(e.Results)-1)]
		return Payload{Text: h.m.Category(r.Parser).Content(r)}
	}
	if e.Attachment != nil && e.Attachment.TextPreview != "" {
		return Payload{Text: e.Attachment.TextPreview}
	}
	return original(e)
}

func (h *historyView) copy() {
	if e := h.entry(); e != nil {
		_ = h.m.CopyEntry(e.ID, h.payload(e)) // logged, and no notice shows
	}
}

// pasteEntry copies, closes the window and pastes into the app used before.
// Where the system has no way to paste, the user does it.
func (h *historyView) pasteEntry(e *history.Entry, p Payload) {
	if h.m.CopyEntry(e.ID, p) != nil {
		return
	}
	h.close()
	h.paste()
}

func (h *historyView) delete(id uint64) {
	i := h.index()
	wasChosen := h.chosen.Peek() == id
	h.m.Delete(id)
	if wasChosen {
		h.choose(i)
	}
}

// key handles a key anywhere in the window. The search field has the focus,
// and gives the arrows up while it is not composing.
func (h *historyView) key(ev ui.KeyEvent) bool {
	if h.search != nil && h.search.Composing() {
		return false
	}
	back := 1
	if ev.Mods&ui.Shift != 0 {
		back = -1
	}
	switch ev.Mods &^ ui.Shift {
	case 0:
		switch ev.Key {
		case ui.KeyUp:
			h.move(-1)
		case ui.KeyDown:
			h.move(1)
		case ui.KeyLeft:
			h.onResults.Set(false)
		case ui.KeyRight:
			h.onResults.Set(true)
		case ui.KeyTab:
			step(h.kind, len(kinds), back)
		case ui.KeyEnter:
			if e := h.entry(); e != nil {
				h.pasteEntry(e, h.payload(e))
			}
		case ui.KeyEscape:
			h.close()
		default:
			return false
		}
		return true
	case ui.Cmd:
		switch {
		case ev.Key == ui.KeyT:
			step(h.days, len(dayRows), back)
		case ev.Key == ui.KeyP:
			step(h.category, len(core.Categories)+1, back)
		case ev.Key == ui.KeyEnter:
			h.copy()
		case ev.Key == ui.KeyBackspace:
			if id := h.chosen.Peek(); id != 0 {
				h.delete(id)
			}
		case ev.Key == ui.KeyComma:
			h.openSettings()
		case ev.Key >= ui.Key1 && ev.Key <= ui.Key9:
			if e := h.shown.Peek(); int(ev.Key-ui.Key1) < len(e) {
				entry := &e[ev.Key-ui.Key1]
				h.pasteEntry(entry, original(entry))
			}
		default:
			return false
		}
		return true
	}
	return false
}

func (h *historyView) view() {
	m := h.m
	useTheme()
	ui.Current().Root().Style(s.Background(s.Transparent))
	h.shown = ui.NewMemoFunc(h.filter, nil)
	h.rows = ui.NewMemoFunc(h.grouped, nil)
	h.list = nil // the last window's
	// A choice that a filter or a deletion took away moves to the first entry.
	ui.WatchFunc(h.shown.Get, func(entries, _ []history.Entry) {
		if h.index() < 0 {
			h.choose(0)
		}
	}, nil)
	ui.Column().OnKey(h.key).Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(16), s.Overflow(s.Clip), s.Background(s.Palette.Background),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		h.header()
		h.filters()
		ui.Show(func() bool { return m.Paused.Get() }, h.pausedBanner)
		ui.Show(func() bool { return m.Warning.Get() != "" }, func() {
			ui.Text(m.Warning.Get).Style(s.FontSize(12.5), s.Padding(8, 16), s.Background(warningFill), s.TextColor(warningText))
		})
		ui.Divider()
		ui.Show(func() bool { return len(h.shown.Get()) > 0 }, func() {
			ui.Row().Style(s.Grow(1), s.Height(0), s.Align(s.Stretch), s.Width(s.Fill)).Children(func() {
				h.sidebar()
				ui.Box().Style(s.Width(1), s.NoShrink(true), s.Background(s.Palette.Border))
				ui.Column().Style(s.Grow(1), s.Width(0)).Children(h.detail)
			})
			ui.Divider()
			h.footer()
		}, h.empty)
		ui.Show(func() bool { return m.Notice.Get() }, func() {
			ui.Row().Style(s.Position(s.Absolute), s.Top(98), s.Left(historyWidth/2-40), s.Gap(6), s.Align(s.Center), s.Padding(6, 12), s.Radius(15),
				s.Background(cardFill), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.TextColor(s.Palette.Accent),
				s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.15)})).Children(func() {
				icon(iconCheck, 13)
				ui.Text(m.tr("已复制", "Copied")).Style(small, semi)
			})
		})
	})
}

func (h *historyView) header() {
	m := h.m
	ui.Row().DragWindow().Style(s.Height(56), s.Padding(0, 12), s.Gap(10), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		icon(iconSearch, 17).Style(muted, s.Margin(0, 0, 0, 6))
		h.search = ui.TextInput(h.query).Placeholder(m.tr("搜索原文或解析结果", "Search original or parsed content"))
		h.search.Label(m.tr("搜索原文或解析结果", "Search original or parsed content")).AutoFocus().
			OnKey(h.key). // before the field, which would move its caret or delete a word
			Style(s.Grow(1), s.Width(0), s.FontSize(16), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.Focused(s.BorderColor(s.Transparent)))
		ui.Show(func() bool { return h.update.Get() != "" }, func() {
			ui.PrimaryButton(func() string { return m.Tr("更新到 ", "Update to ") + h.update.Get() }).KeepFocus().OnClick(func() { h.openUpdate() }).Style(small, s.Padding(4, 10))
		})
		state := func() string {
			if m.Paused.Get() {
				return m.Tr("已暂停", "Paused")
			}
			return m.Tr("监听中", "Monitoring")
		}
		toggle := func() string {
			if m.Paused.Get() {
				return m.Tr("继续监听", "Resume")
			}
			return m.Tr("暂停监听", "Pause")
		}
		paused := func() bool { return m.Paused.Get() }
		ui.ButtonBase().Label(toggle).Tooltip(toggle).KeepFocus().OnClick(h.togglePaused).
			Style(s.Height(26), s.Padding(0, 10), s.Gap(6), s.Radius(13), s.BorderWidth(1), s.BorderColor(s.Palette.Border), small, muted, s.NoShrink(true),
				s.Hover(s.Background(s.Palette.SurfaceHover)), s.When(paused, s.Background(warningFill), s.TextColor(warningText))).
			Children(func() {
				ui.Show(paused, func() { icon(iconPause, 11) }, func() {
					ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(s.Palette.Success))
				})
				ui.Text(state)
			})
		iconButton(iconSettings, m.tr("打开设置", "Open settings"), func() { h.openSettings() })
		iconButton(iconClose, m.tr("关闭", "Close"), func() { h.close() })
	})
}

func (h *historyView) togglePaused() { h.m.Paused.Set(!h.m.Paused.Peek()) }

func (h *historyView) kindName(i int) string {
	if i == 0 {
		return h.m.Tr("全部", "All")
	}
	return kindTitle(h.m, kinds[i])
}

func (h *historyView) filters() {
	m := h.m
	dayName := func(i int) string {
		switch dayRows[i] {
		case 0:
			return m.Tr("全部", "All")
		case 1:
			return m.Tr("今天", "Today")
		}
		return fmt.Sprintf(m.Tr("近 %d 天", "%d days"), dayRows[i])
	}
	categoryName := func(i int) string {
		if i == 0 {
			return m.Tr("全部", "All")
		}
		return categoryTitle(m, core.Categories[i-1])
	}
	ui.Row().Style(s.Height(38), s.Padding(0, 12, 10), s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		segmented(h.kind, m.tr("类型", "Type"), len(kinds), func(i int) string { return h.kindName(i) }, func(i int) {
			ui.Text(func() string { return h.kindName(i) })
		})
		period := func() string { return m.Tr("时间：", "Time: ") + dayName(h.days.Get()) }
		ui.ButtonBase().Label(period).Tooltip(func() string { return m.Tr("切换时间范围 ", "Change the period ") + shortcutText("T") }).KeepFocus().
			OnClick(func() { step(h.days, len(dayRows), 1) }).
			Style(s.Height(26), s.Padding(0, 10), s.Radius(7), s.FontSize(11.5), muted, s.Background(s.Palette.Surface), s.NoShrink(true),
				s.Hover(s.TextColor(s.Palette.Text)), s.When(func() bool { return h.days.Get() > 0 }, s.Background(accentTint), s.TextColor(s.Palette.Accent))).
			Children(func() { ui.Text(period) })
		ui.Spacer()
		segmented(h.category, m.tr("解析分类", "Parser category"), len(core.Categories)+1, categoryName, func(i int) {
			if i == 0 {
				ui.Text(func() string { return categoryName(0) })
			} else {
				icon(categoryIcons[core.Categories[i-1]], 13)
			}
		})
	})
}

func (h *historyView) pausedBanner() {
	m := h.m
	ui.Row().Style(s.Height(36), s.Padding(0, 16), s.Gap(10), s.Align(s.Center), s.NoShrink(true), s.Background(warningFill)).Children(func() {
		ui.Text(m.tr("已暂停监听剪贴板，新复制的内容不会解析，也不会记入历史。", "Clipboard monitoring is paused. New copies are not parsed or saved to history.")).
			Style(s.FontSize(12.5), s.TextColor(warningText), s.Grow(1), s.Width(0), s.SingleLine(true))
		smallButton(m.tr("继续监听", "Resume"), h.togglePaused)
	})
}

func (h *historyView) empty() {
	m := h.m
	none := func() bool { return len(m.Entries.Get()) == 0 }
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), muted).Children(func() {
		icon(iconInbox, 36)
		ui.Text(func() string {
			if none() {
				return m.Tr("暂无历史", "No history")
			}
			return m.Tr("没有匹配的历史", "No matching history")
		}).Style(s.FontSize(16), semi)
		ui.Show(none, func() {
			ui.Text(m.tr("复制可解析内容后会在这里显示。", "Copy supported content to show parsed results here.")).Style(s.FontSize(12.5))
		})
	})
}

func (h *historyView) sidebar() {
	m := h.m
	clearable := func() int {
		n := 0
		for _, e := range m.Entries.Get() {
			if !e.Pinned {
				n++
			}
		}
		return n
	}
	ui.Column().Style(s.Width(292), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Height(38), s.Padding(0, 10, 0, 16), s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			// Clearing asks here: a dialog would take the keyboard and close the window.
			ui.Show(func() bool { return h.confirmClear.Get() }, func() {
				ui.Text(func() string { return fmt.Sprintf(m.Tr("清空 %d 条历史？", "Clear %d items?"), clearable()) }).
					Style(small, s.TextColor(warningText), s.Grow(1), s.SingleLine(true))
				smallButton(m.tr("取消", "Cancel"), func() { h.confirmClear.Set(false) })
				smallButton(m.tr("清空", "Clear"), func() { h.confirmClear.Set(false); m.ClearHistory() }).Style(s.TextColor(s.Palette.Danger))
			}, func() {
				ui.Text(func() string { return fmt.Sprintf(m.Tr("%d 条记录", "%d items"), len(h.shown.Get())) }).Style(small, muted, s.Grow(1))
				iconButton(iconTrash, m.tr("清空历史，置顶的保留", "Clear history; pinned items stay"), func() { h.confirmClear.Set(true) }).
					Disabled(func() bool { return clearable() == 0 })
			})
		})
		h.list = ui.List(h.rows, historyRow.key, h.row).KeepFocus().
			Label(m.tr("历史", "History")).Style(s.Grow(1), s.Height(0), s.Padding(0, 6, 8), s.Background(s.Transparent))
	})
}

func (h *historyView) row(r historyRow, lr ui.ListRow) {
	if r.entry == nil {
		ui.Text(r.title).Style(s.FontSize(11), semi, muted, s.Padding(6, 10, 4))
		return
	}
	m, e := h.m, *r.entry
	chosen := func() bool { return h.chosen.Get() == e.ID }
	ui.Row().KeepFocus().Label(rowTitle(m, e)).OnClick(func() { h.choose(slices.IndexFunc(h.shown.Peek(), func(x history.Entry) bool { return x.ID == e.ID })) }).
		ContextMenu(func(menu *ui.Menu) {
			pin := m.Tr("置顶", "Pin")
			if e.Pinned {
				pin = m.Tr("取消置顶", "Unpin")
			}
			menu.Item(pin).OnClick(func() { m.SetPinned(e.ID, !e.Pinned) })
			menu.Item(m.Tr("删除", "Delete")).OnClick(func() { h.delete(e.ID) })
		}).
		Style(s.Height(50), s.Padding(0, 10), s.Gap(10), s.Align(s.Center), s.Radius(10), s.Width(s.Fill),
			s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.6))),
			s.When(chosen, s.Background(s.Palette.Surface)),
			s.When(func() bool { return chosen() && !h.onResults.Get() }, s.Background(accentTint))).
		Children(func() {
			glyph(entryIcon(m, e), 26)
			ui.Column().Style(s.Grow(1), s.Width(0), s.Gap(3)).Children(func() {
				ui.Text(rowTitle(m, e)).Style(s.FontSize(13.5), s.SingleLine(true))
				ui.Row().Style(s.Gap(4), s.Align(s.Center), s.FontSize(11.5), muted).Children(func() {
					if e.Truncated {
						icon(iconWarning, 11).Style(s.TextColor(warningText))
					}
					ui.Text(rowSummary(m, e) + " · " + h.rowTime(e.Timestamp)).Style(s.SingleLine(true))
				})
			})
			if e.Pinned {
				icon(iconPin, 11).Style(muted)
			}
			ui.Text(func() string {
				lr.Index() // the numbers follow the entries as others come and go
				if i := slices.IndexFunc(h.shown.Get(), func(x history.Entry) bool { return x.ID == e.ID }); i >= 0 && i < 9 {
					return shortcutText(fmt.Sprint(i + 1))
				}
				return ""
			}).Style(s.FontSize(11), muted, s.NoWrap(true), s.NoShrink(true))
		})
}

func rowTitle(m *Model, e history.Entry) string {
	switch {
	case e.Kind == history.Image:
		return m.now("图片", "Image")
	case e.Kind == history.File && e.Attachment != nil:
		return cmp.Or(e.Attachment.FileName, e.Preview)
	}
	return strings.Join(strings.Fields(e.Preview), " ")
}

func rowSummary(m *Model, e history.Entry) string {
	if len(e.Results) > 0 {
		names := make([]string, len(e.Results))
		repeats := 0
		for i, r := range e.Results {
			names[i] = r.Parser
			if r.Parser == names[0] {
				repeats++
			}
		}
		text := names[0]
		if repeats > 1 {
			text += fmt.Sprintf(" ×%d", repeats)
		}
		if others := countDistinct(names) - 1; others > 0 {
			text += fmt.Sprintf(" +%d", others)
		}
		return text
	}
	if a := e.Attachment; a != nil {
		if e.Kind == history.Image && a.ImageWidth > 0 {
			return fmt.Sprintf("%d × %d", a.ImageWidth, a.ImageHeight)
		}
		return cmp.Or(a.FileType, kindTitle(m, e.Kind))
	}
	return kindTitle(m, e.Kind)
}

func (h *historyView) meta(e history.Entry) string {
	m := h.m
	var parts []string
	if a := e.Attachment; a != nil {
		if e.Kind == history.Image {
			parts = append(parts, m.now("图片", "Image"))
		} else {
			parts = append(parts, cmp.Or(a.FileType, m.now("文件", "File")))
		}
		if a.ImageWidth > 0 {
			parts = append(parts, fmt.Sprintf("%d × %d", a.ImageWidth, a.ImageHeight))
		}
		if a.FileSize > 0 {
			parts = append(parts, formatBytes(float64(a.FileSize)))
		}
	} else if !e.Truncated {
		parts = append(parts, fmt.Sprintf(m.now("%d 字符", "%d characters"), utf8.RuneCountInString(cmp.Or(e.Original, e.Preview))))
	}
	return strings.Join(append(parts, h.dayTitle(e.Timestamp)+" "+e.Timestamp.Local().Format("15:04:05")), " · ")
}

func (h *historyView) detail() {
	// Made anew for another entry, which then starts at its top.
	ui.Dynamic(func() {
		e := h.entry()
		if e == nil {
			ui.Spacer()
			return
		}
		ui.ScrollView().Style(s.Grow(1), s.Height(0), s.Padding(18, 20, 12), s.Gap(18)).Children(func() {
			h.originalSection(*e)
			if e.Attachment == nil {
				h.resultsSection(*e)
			}
		})
	})
}

func (h *historyView) originalSection(e history.Entry) {
	m := h.m
	ui.Column().Style(s.Gap(8), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), small, muted).Children(func() {
			ui.Text(m.tr("原始内容", "Original")).Style(semi, s.NoShrink(true))
			ui.Text(func() string { return h.meta(e) }).Style(s.SingleLine(true), s.Grow(1), s.Width(0))
			if e.Pinned {
				iconButton(iconUnpin, m.tr("取消置顶", "Unpin"), func() { m.SetPinned(e.ID, false) })
			} else {
				iconButton(iconPin, m.tr("置顶", "Pin"), func() { m.SetPinned(e.ID, true) })
			}
			iconButton(iconTrash, func() string { return m.Tr("删除 ", "Delete ") + shortcutText("⌫") }, func() { h.delete(e.ID) })
			iconButton(iconCopy, m.tr("复制原文", "Copy original"), func() { _ = m.CopyEntry(e.ID, original(&e)) })
		})
		if e.Attachment != nil {
			attachmentPreview(m, e.Attachment)
		} else {
			text := cmp.Or(e.Original, e.Preview)
			size, lines := float32(12.5), 14
			if len(text) <= 96 && !strings.ContainsAny(text, "\r\n") {
				size, lines = 20, 2
			}
			ui.Text(shorten(text)).Selectable().Style(s.FontSize(size), codeFont(text), s.MaxLines(lines), s.BreakAll(true))
		}
		if e.Truncated {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), small, s.TextColor(warningText)).Children(func() {
				icon(iconWarning, 13)
				ui.Text(m.tr("内容过大，历史仅保留预览", "Content too large; history keeps only a preview"))
			})
		}
	})
}

func attachmentPreview(m *Model, a *history.Attachment) {
	if a.FileName != "" {
		ui.Text(a.FileName).Style(s.FontSize(13), semi)
		ui.Text(a.FilePath).Selectable().Style(s.FontSize(11.5), muted, s.BreakAll(true))
	}
	switch a.PreviewKind {
	case history.Image:
		if data, err := os.ReadFile(a.AssetPath); err == nil {
			if bitmap, err := ui.DecodeBitmap(data); err == nil {
				open := func() { showImage(m, a, bitmap) }
				ui.Image(bitmap).Fit(ui.Contain).Style(s.MaxWidth(s.Fill), s.MaxHeight(320), s.Radius(6), s.AlignSelf(s.Start)).OnClick(open)
				smallButton(m.tr("查看原图", "View image"), open)
				return
			}
		}
		ui.Text(m.tr("预览不可用", "Preview unavailable")).Style(s.FontSize(12.5), muted)
	case history.Text:
		ui.Text(shorten(a.TextPreview)).Selectable().Style(small, codeFont(a.TextPreview), s.MaxLines(18), s.BreakAll(true))
	default:
		ui.Text(m.tr("此文件类型不预览。", "Preview is disabled for this file type.")).Style(s.FontSize(12.5), muted)
	}
}

func (h *historyView) resultsSection(e history.Entry) {
	m := h.m
	ui.Column().Style(s.Gap(10), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), muted).Children(func() {
			ui.Text(m.tr("解析结果", "Parsed")).Style(small, semi)
			if len(e.Results) > 0 {
				ui.Textf("%d", len(e.Results)).Style(s.FontSize(11), semi, s.Padding(1, 6), s.Radius(9), s.Background(badgeFill))
			}
		})
		if len(e.Results) == 0 {
			ui.Text(m.tr("无解析结果", "No parsed results")).Style(s.FontSize(12.5), muted)
		}
		for i, r := range e.Results {
			h.resultCard(e, i, r)
		}
	})
}

func (h *historyView) resultCard(e history.Entry, i int, r core.Result) {
	m, category := h.m, h.m.Category(r.Parser)
	headline := float32(13.5)
	if i == 0 && category != core.DataFormat { // which only says what the details are
		headline = 17
	}
	focused := func() bool { return h.onResults.Get() && h.resultIndex.Get() == i }
	el := ui.Column().KeepFocus().OnPressInside(func() { h.onResults.Set(true); h.resultIndex.Set(i) }).
		Style(s.Padding(12, 16), s.Gap(10), s.Radius(12), s.Background(cardFill), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.NoShrink(true),
			s.When(focused, s.Background(accentTint), s.BorderColor(s.Palette.Accent.Alpha(0.5)))).
		Children(func() {
			ui.Row().Style(s.Align(s.Center)).Children(func() {
				parserBadge(r.Parser, i == 0)
				ui.Spacer()
				iconButton(iconCopy, m.tr("复制解析结果", "Copy result"), func() { _ = m.CopyEntry(e.ID, Payload{Text: category.Content(r)}) })
			})
			ui.Column().Selectable().Style(s.Width(s.Fill)).Children(func() { resultText(r.Parsed, category.ShowsFields(), headline) })
			if r.Parser == core.VideoDownload {
				videoPreview(m, cmp.Or(e.Original, e.Preview))
			}
			if r.Details != "" && r.Details != r.Parsed {
				ui.Divider()
				ui.Text(m.tr("详细信息", "Details")).Style(s.FontSize(11), semi, muted)
				ui.Column().Selectable().Style(s.Width(s.Fill), muted).Children(func() { resultText(r.Details, category.ShowsFields(), 13) })
			}
		})
	ui.Watch(focused, func(now, _ bool) {
		if now {
			el.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
		}
	})
}

func (h *historyView) footer() {
	m := h.m
	pasteLabel := func() string {
		results := h.onResults.Get()
		switch {
		case h.canPaste && results:
			return m.Tr("粘贴结果", "Paste result")
		case h.canPaste:
			return m.Tr("粘贴原文", "Paste original")
		case results:
			return m.Tr("复制结果并关闭", "Copy result and close")
		}
		return m.Tr("复制原文并关闭", "Copy original and close")
	}
	copyLabel := func() string {
		if h.onResults.Get() {
			return m.Tr("复制解析结果", "Copy result")
		}
		return m.Tr("复制原文", "Copy original")
	}
	button := s.Of(s.Height(28), s.Padding(0, 8), s.Gap(5), s.FontSize(12.5), s.Radius(7), s.NoShrink(true), s.Hover(s.Background(s.Palette.SurfaceHover)))
	hint := func(text func() string, keys ...string) {
		for _, k := range keys {
			keyCap(k)
		}
		ui.Text(text).Style(s.Margin(0, 10, 0, 2), s.NoWrap(true))
	}
	ui.Row().Style(s.Height(42), s.Padding(0, 8, 0, 16), s.Gap(4), s.Align(s.Center), s.NoShrink(true), s.FontSize(11.5), muted).Children(func() {
		hint(m.tr("选择", "Select"), "↑", "↓")
		hint(m.tr("原文 / 结果", "Original / Results"), "←", "→")
		hint(m.tr("类型", "Type"), "Tab")
		ui.Spacer()
		ui.ButtonBase().Label(copyLabel).KeepFocus().Style(button).OnClick(h.copy).Children(func() {
			ui.Text(copyLabel).Style(s.NoWrap(true))
			keyCap(modKey())
			keyCap("↵")
		})
		ui.ButtonBase().Label(pasteLabel).KeepFocus().Style(button, s.TextColor(s.Palette.Text)).OnClick(func() {
			if e := h.entry(); e != nil {
				h.pasteEntry(e, h.payload(e))
			}
		}).Children(func() {
			ui.Text(pasteLabel).Style(semi, s.NoWrap(true))
			keyCap("↵")
		})
	})
}

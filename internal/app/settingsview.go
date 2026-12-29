package app

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/jimyag/mcga/internal/core"
)

// settingsView is the settings window.
type settingsView struct {
	m     *Model
	tab   *ui.Signal[int]
	query *ui.Signal[string]
	login *ui.Signal[bool]
	// updateState says what the last check for updates found.
	updateState *ui.Signal[string]
	// boundKeys are those the desktop gave the shortcut, where it decides, as on Wayland.
	boundKeys *ui.Signal[string]

	checkUpdates func()
	pasteSetting func()
	version      string
}

func newSettingsView(m *Model) *settingsView {
	return &settingsView{m: m, tab: ui.NewSignal(0), query: ui.NewSignal(""), login: ui.NewSignal(false), updateState: ui.NewSignal(""), boundKeys: ui.NewSignal("")}
}

func (v *settingsView) view() {
	m := v.m
	useTheme()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Row().Style(s.Padding(8), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
			name := func(i int) string {
				if i == 0 {
					return m.Tr("通用", "General")
				}
				return m.Tr("解析器", "Parsers")
			}
			segmented(v.tab, m.tr("设置", "Settings"), 2, name, func(i int) { ui.Text(func() string { return name(i) }).Style(s.Padding(0, 14)) })
		})
		ui.Divider()
		ui.Show(func() bool { return v.tab.Get() == 0 }, v.general, v.parsers)
	})
}

var (
	groupStyle = s.Of(s.Radius(10), s.Background(cardFill), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.NoShrink(true))
	groupTitle = s.Of(small, semi, muted, s.Padding(0, 4))
)

func section(title func() string, rows func()) {
	ui.Column().Style(s.Gap(6), s.NoShrink(true)).Children(func() {
		ui.Text(title).Style(groupTitle)
		ui.Column().Style(groupStyle).Children(rows)
	})
}

func setting(label func() string, control func()) {
	ui.Row().Style(s.MinHeight(42), s.Padding(6, 14), s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.Grow(1))
		control()
	})
}

func (v *settingsView) toggle(label func() string, on *ui.Signal[bool]) {
	setting(label, func() { ui.Switch(on, "").Label(label) })
}

func note(text func() string) { ui.Text(text).Style(small, muted, s.Padding(0, 14, 10)) }

func (v *settingsView) general() {
	m, p := v.m, v.m.Prefs
	choose := func(label func() string, value *ui.Signal[string], values []string, name func(string) string) {
		setting(label, func() { ui.SelectNamed(value, values, name).Label(label).Style(s.Width(170)) })
	}
	// The numbers are edited as the floats the controls take.
	number := func(value *ui.Signal[int], lo, hi int) {
		f := ui.NewSignal(float64(value.Peek()))
		ui.Watch(f.Get, func(n, _ float64) { value.Set(int(n)) })
		ui.NumberInput(f, float64(lo), float64(hi), 1).Style(s.Width(130))
	}
	ui.ScrollView().Style(s.Grow(1), s.Height(0), s.Padding(18), s.Gap(18)).Children(func() {
		section(m.tr("通用", "General"), func() {
			lang := ui.NewSignal(string(p.Lang.Peek()))
			ui.Watch(lang.Get, func(l, _ string) { p.Lang.Set(core.Lang(l)) })
			choose(m.tr("语言", "Language"), lang, []string{"zh", "en"}, func(l string) string {
				return map[string]string{"zh": "中文", "en": "English"}[l]
			})
			ui.Divider()
			choose(m.tr("主题", "Theme"), p.Theme, []string{"system", "light", "dark"}, func(t string) string {
				switch t {
				case "light":
					return m.Tr("浅色", "Light")
				case "dark":
					return m.Tr("深色", "Dark")
				}
				return m.Tr("跟随系统", "System")
			})
			ui.Divider()
			v.toggle(m.tr("开机自启动", "Start at login"), v.login)
			ui.Divider()
			setting(m.tr("历史保留天数（0 为不限）", "Keep history for days (0: no limit)"), func() { number(p.RetentionDays, 0, 3650) })
		})
		section(m.tr("浮层", "Overlay"), func() {
			v.toggle(m.tr("复制后弹出解析浮层", "Show results after copying"), p.Overlay)
			ui.Divider()
			setting(m.tr("浮层停留时间（秒）", "Overlay stays for (seconds)"), func() { number(p.OverlaySeconds, 2, 30) })
		})
		section(m.tr("快捷键", "Shortcut"), func() {
			if v.pasteSetting != nil {
				v.pasteSetting()
				ui.Divider()
			}
			v.toggle(m.tr("启用历史快捷键", "Enable history shortcut"), p.ShortcutOn)
			ui.Show(func() bool { return p.ShortcutOn.Get() }, func() {
				ui.Divider()
				setting(m.tr("历史快捷键", "History shortcut"), func() {
					ui.ShortcutRecorder(p.Shortcut).Label(m.now("历史快捷键", "History shortcut")).Style(s.Width(170))
				})
				ui.Show(func() bool { return v.boundKeys.Get() != "" }, func() { note(v.boundKeys.Get) })
			})
		})
		section(m.tr("更新", "Updates"), func() {
			v.toggle(m.tr("自动检查更新", "Check for updates automatically"), p.CheckUpdates)
			ui.Divider()
			setting(func() string { return m.Tr("当前版本 ", "Version ") + v.version }, func() {
				smallButton(m.tr("检查更新…", "Check for Updates…"), func() { v.checkUpdates() })
			})
			ui.Show(func() bool { return v.updateState.Get() != "" }, func() { note(v.updateState.Get) })
		})
	})
}

func (v *settingsView) parsers() {
	m, p := v.m, v.m.Prefs
	infos := func() []core.ParserInfo { return m.Engine.Get().Infos() }
	ui.Column().Style(s.Grow(1), s.Height(0), s.Gap(12), s.Padding(14, 0, 0)).Children(func() {
		ui.Row().Style(s.Padding(0, 18), s.Gap(12), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			hint := m.tr("搜索名称、描述或示例", "Search names, descriptions, or examples")
			ui.SearchField(v.query).Placeholder(hint).Label(hint).Style(s.Grow(1))
			ui.Text(func() string {
				all := infos()
				on := 0
				for _, i := range all {
					if !p.Disabled.Get()[i.Name] {
						on++
					}
				}
				return fmt.Sprintf(m.Tr("已启用 %d / %d", "%d of %d enabled"), on, len(all))
			}).Style(small, muted, s.NoWrap(true))
		})
		ui.ScrollView().Style(s.Grow(1), s.Height(0), s.Padding(0, 18, 18), s.Gap(16)).Children(func() {
			ui.Show(func() bool { return len(m.Engine.Get().Issues) > 0 }, v.issues)
			ui.Dynamic(func() {
				query := strings.ToLower(strings.TrimSpace(v.query.Get()))
				lang := p.Lang.Get()
				found := slices.DeleteFunc(infos(), func(i core.ParserInfo) bool { return !infoMatches(i, lang, query) })
				for _, c := range core.Categories {
					group := slices.DeleteFunc(slices.Clone(found), func(i core.ParserInfo) bool { return i.Category != c })
					if len(group) > 0 {
						v.group(c, group, lang)
					}
				}
				if len(found) == 0 {
					ui.Text(m.tr("没有匹配的解析器", "No matching parsers")).Style(muted, s.AlignSelf(s.Center), s.Padding(60))
				}
			})
		})
	})
}

func infoMatches(i core.ParserInfo, lang core.Lang, query string) bool {
	fields := []string{i.Name, lang.Tr(i.Zh, i.En)}
	for _, e := range i.Examples {
		fields = append(fields, e.Input, lang.Tr(e.Zh, e.En))
	}
	return slices.ContainsFunc(fields, func(f string) bool { return strings.Contains(strings.ToLower(f), query) })
}

func (v *settingsView) group(c core.Category, infos []core.ParserInfo, lang core.Lang) {
	m := v.m
	ui.Column().Style(s.Gap(6), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinHeight(24)).Children(func() {
			ui.Text(func() string { return categoryTitle(m, c) }).Style(groupTitle)
			ui.Textf("%d", len(infos)).Style(small, muted, s.Grow(1))
			if c == core.Custom {
				v.configLink()
			}
		})
		ui.Column().Style(groupStyle).Children(func() {
			for i, info := range infos {
				if i > 0 {
					ui.Divider()
				}
				v.parser(info, lang)
			}
		})
	})
}

func (v *settingsView) parser(info core.ParserInfo, lang core.Lang) {
	m, p := v.m, v.m.Prefs
	ui.Row().Style(s.Padding(10, 14), s.Gap(14), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Width(0), s.Gap(4)).Children(func() {
			ui.Text(info.Name).Style(s.FontSize(13), semi)
			ui.Text(lang.Tr(info.Zh, info.En)).Style(small, muted)
			for _, e := range info.Examples {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.FontSize(11.5)).Children(func() {
					ui.Text(strings.ReplaceAll(e.Input, "\n", " · ")).Style(codeFont(e.Input), s.SingleLine(true), s.Padding(1, 6), s.Radius(4), s.Background(badgeFill))
					icon(iconArrow, 10).Style(muted)
					ui.Text(lang.Tr(e.Zh, e.En)).Style(muted, s.SingleLine(true))
				})
			}
		})
		silent := func() bool { return p.Silent.Get()[info.Name] }
		help := func() string {
			if silent() {
				return m.Tr("只记历史，不弹浮层，点击恢复弹出", "Keeps results in history only; click to show the overlay again")
			}
			return m.Tr("匹配时弹出浮层，点击改为只记历史", "Shows the overlay when it matches; click to keep results in history only")
		}
		ui.Show(silent, func() { v.bell(iconBellOff, help, info.Name, false) }, func() { v.bell(iconBell, help, info.Name, true) })
		on := ui.NewSignal(!p.Disabled.Peek()[info.Name])
		ui.Watch(on.Get, func(now, _ bool) { setName(p.Disabled, info.Name, !now) })
		ui.Switch(on, "").Label(info.Name)
	})
}

func (v *settingsView) bell(look *ui.SVG, help func() string, name string, silence bool) {
	p := v.m.Prefs
	iconButton(look, help, func() { setName(p.Silent, name, silence) }).
		Disabled(func() bool { return p.Disabled.Get()[name] || !p.Overlay.Get() })
}

func (v *settingsView) issues() {
	m := v.m
	ui.Column().Style(s.Padding(12), s.Gap(6), s.Radius(10), s.Background(warningFill), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.TextColor(warningText)).Children(func() {
			icon(iconWarning, 14)
			ui.Text(m.tr("自定义解析器配置有问题", "Custom parser config problems")).Style(small, semi)
		})
		ui.Dynamic(func() {
			for _, issue := range m.Engine.Get().Issues {
				ui.Text(issue).Selectable().Style(small)
			}
		})
		v.configLink()
	})
}

func (v *settingsView) configLink() {
	path := v.m.customConfig
	shown := path
	if home, err := os.UserHomeDir(); err == nil {
		if rest, ok := strings.CutPrefix(path, home); ok {
			shown = "~" + rest
		}
	}
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text(shown).Style(s.FontSize(11.5), codeFont(shown), muted, s.SingleLine(true))
		smallButton(v.m.showInFolder, func() { logError("showing the config", mygo.Shell.RevealItem(path)) })
	})
}

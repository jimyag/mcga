package app

import (
	"bytes"
	"cmp"
	"context"
	_ "embed"
	"errors"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/jimyag/mcga/internal/clipboard"
	"github.com/jimyag/mcga/internal/core"
	"github.com/jimyag/mcga/internal/history"
)

//go:embed tray.png
var trayIcon []byte

const updateInterval = 24 * time.Hour

func logError(doing string, err error) {
	if err != nil {
		log.Printf("%s: %v", doing, err)
	}
}

// application is the running app: what the windows share and the windows.
type application struct {
	m        *Model
	overlays *overlays
	history  *historyView
	settings *settingsView
	tray     *mygo.Tray

	historyWin, settingsWin *mygo.Window
	// shortcut is the accelerator registered now, "" for none.
	shortcut string
}

// Run runs the app until the user quits. version is this build's, or empty for that of the package.
func Run(version string) error {
	version = cmp.Or(version, mygo.App.Version(), "0.0.0-dev")
	mygo.App.SetName("MCGA")
	if !mygo.App.RequestSingleInstanceLock() {
		return nil // the running one shows its history
	}
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {}) // it lives in the tray
	var startErr error
	mygo.App.WhenReady(func() {
		if startErr = start(version); startErr != nil {
			mygo.App.Quit()
		}
	})
	return errors.Join(mygo.App.Run(), startErr)
}

func start(version string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	config := filepath.Join(home, ".config", "mcga")
	prefs, err := LoadPrefs(filepath.Join(config, "preferences.json"))
	logError("reading the settings", err)
	path, err := history.DefaultPath()
	if err != nil {
		return err
	}
	store, err := history.Open(path)
	if store == nil {
		return err
	}
	logError("reading the history", err)
	logError("applying the retention", store.SetRetention(prefs.RetentionDays.Peek()))
	board, boardErr := clipboard.Open()
	logError("opening the clipboard", boardErr)

	a := &application{m: NewModel(prefs, store, board, filepath.Join(config, "custom_parsers.json"), nil, mygo.RunOnMain)}
	m := a.m
	a.overlays = &overlays{m: m, openHistory: a.showHistory}
	a.history = newHistoryView(m)
	a.history.openSettings, a.history.close = a.showSettings, a.closeHistory
	a.history.openUpdate = func() { logError("opening the release", mygo.Shell.OpenExternal(releasesPage)) }
	a.settings = newSettingsView(m)
	a.setupPaste()
	a.settings.version, a.settings.checkUpdates = version, func() { a.checkUpdates(version, true) }
	a.settings.login.Set(mygo.App.OpenAtLogin())

	m.OnResults = func(id int, content string, results []core.Result) {
		if results = a.loud(results); len(results) > 0 && prefs.Overlay.Peek() {
			a.overlays.show(id, content, results)
		}
	}
	a.follow()
	if boardErr != nil {
		m.Warning.Set(m.Prefs.Lang.Peek().Tr("当前桌面不允许后台应用读取剪贴板，MCGA 收不到新复制的内容。", "This desktop does not let background apps read the clipboard, so MCGA misses new copies."))
	}
	go func() {
		if err := board.Watch(m.Copied); err != nil {
			log.Printf("watching the clipboard: %v", err)
			mygo.RunOnMain(func() {
				m.Warning.Set(m.Prefs.Lang.Peek().Tr("剪贴板监听已中断，请重新启动 MCGA。", "Clipboard monitoring stopped. Restart MCGA."))
			})
		}
	}()
	tray := mygo.TrayOptions{ID: "mcga", Icon: trayIcon, IconIsTemplate: true, ToolTip: "MCGA"}
	if runtime.GOOS == "linux" {
		// Plasma's panel can be dark even when applications use a light theme.
		icon := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">
			<rect x="2" y="3" width="20" height="21" rx="4" fill="#1676ce"/>
			<rect x="7" width="10" height="6" rx="2" fill="white" stroke="#1676ce" stroke-width="1.5"/>
			<path d="M6 11h12M6 15h12M6 19h8" stroke="white" stroke-width="2"/>
		</svg>`))
		var buf bytes.Buffer
		if err := png.Encode(&buf, icon.Image(64, 64, nil)); err != nil {
			return err
		}
		tray.Icon, tray.IconIsTemplate = buf.Bytes(), false
	}
	if a.tray, err = mygo.NewTray(tray); err != nil {
		return err
	}
	a.tray.OnClick(a.toggleHistory)
	a.trayMenu()
	mygo.App.OnSecondInstance(func([]string, string) { a.showHistory() })
	mygo.App.OnQuit(func() {
		m.Downloads.Cancel()
		logError("closing the clipboard", board.Close())
	})
	if prefs.CheckUpdates.Peek() && time.Since(prefs.lastUpdateCheck) > updateInterval {
		a.checkUpdates(version, false)
	}
	return nil
}

// loud drops the results the user keeps in history only.
func (a *application) loud(results []core.Result) []core.Result {
	silent := a.m.Prefs.Silent.Peek()
	var out []core.Result
	for _, r := range results {
		if !silent[r.Parser] {
			out = append(out, r)
		}
	}
	return out
}

// follow puts settings into effect as they change, and saves them.
func (a *application) follow() {
	m, p := a.m, a.m.Prefs
	ui.Watch(p.Lang.Get, func(core.Lang, core.Lang) {
		m.ReloadEngine()
		if a.tray != nil {
			a.trayMenu()
		}
	})
	ui.Effect(func() {
		mygo.Theme.SetSource(map[string]mygo.ThemeSource{"light": mygo.ThemeLight, "dark": mygo.ThemeDark, "system": mygo.ThemeSystem}[p.Theme.Get()])
	})
	ui.Watch(p.RetentionDays.Get, func(int, int) { m.ApplyRetention() })
	ui.Effect(func() {
		want := ""
		if p.ShortcutOn.Get() {
			want = p.Shortcut.Get().Accelerator()
		}
		a.setShortcut(want)
	})
	ui.Watch(a.settings.login.Get, func(on, _ bool) {
		if on != mygo.App.OpenAtLogin() {
			logError("starting at login", mygo.App.SetOpenAtLogin(on))
		}
	})
	ui.Watch(func() Phase { return m.Downloads.Current.Get().Phase }, func(p, _ Phase) { a.overlays.showDownload(p != NoDownload) })
	first := true
	ui.Effect(func() {
		p.Lang.Get()
		p.Theme.Get()
		p.RetentionDays.Get()
		p.Overlay.Get()
		p.OverlaySeconds.Get()
		p.ShortcutOn.Get()
		p.Shortcut.Get()
		p.CheckUpdates.Get()
		p.Disabled.Get()
		p.Silent.Get()
		if !first {
			logError("saving the settings", p.Save())
		}
		first = false
	})
}

func (a *application) setShortcut(want string) {
	if a.shortcut != "" {
		mygo.GlobalShortcut.Unregister(a.shortcut)
		a.shortcut = ""
	}
	note := a.settings.boundKeys
	note.Set("")
	if want == "" {
		return
	}
	lang := a.m.Prefs.Lang.Peek()
	err := mygo.GlobalShortcut.RegisterWith(want, mygo.GlobalShortcutOptions{
		ID: "toggle-history", Description: lang.Tr("显示 MCGA 历史", "Show MCGA history"),
		OnKeys: func(keys string) {
			if keys == "" {
				note.Set(lang.Tr("系统没有绑定快捷键，请在系统设置的快捷键中为 MCGA 指定。", "The desktop bound no keys. Choose them for MCGA in its shortcut settings."))
				return
			}
			note.Set(lang.Tr("系统绑定的按键：", "Keys the desktop bound: ") + keys)
		},
	}, a.toggleHistory)
	if err != nil {
		note.Set(lang.Tr("快捷键不可用：", "Shortcut unavailable: ") + err.Error())
		return
	}
	a.shortcut = want
}

func (a *application) trayMenu() {
	lang := a.m.Prefs.Lang.Peek()
	item := func(zh, en string, click func()) *mygo.MenuItem {
		return &mygo.MenuItem{Label: lang.Tr(zh, en), Click: func(*mygo.MenuItem, *mygo.Window) { click() }}
	}
	a.tray.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		item("历史…", "History…", a.showHistory),
		item("设置…", "Settings…", a.showSettings),
		item("检查更新…", "Check for Updates…", func() { a.showSettings(); a.settings.tab.Set(0); a.settings.checkUpdates() }),
		mygo.Separator(),
		item("退出", "Quit", mygo.App.Quit),
	}))
}

func (a *application) toggleHistory() {
	if a.historyWin != nil {
		a.closeHistory()
		return
	}
	a.showHistory()
}

func (a *application) showHistory() {
	if a.historyWin != nil {
		a.historyWin.Focus()
		return
	}
	a.history.reset()
	area := workArea()
	w := mygo.NewWindow(mygo.WindowOptions{
		Title: "MCGA", Panel: true, Frameless: true, Transparent: true, AlwaysOnTop: true, SkipTaskbar: true, DisableResize: true, CornerRadius: 16,
		Width: historyWidth, Height: historyHeight,
		Position: &mygo.Point{X: area.X + (area.Width-historyWidth)/2, Y: area.Y + max(0, (area.Height-historyHeight)/2)},
		Content:  ui.View(a.history.view),
	})
	a.historyWin = w
	w.OnClosed(func() {
		if a.historyWin == w {
			a.historyWin = nil
		}
	})
	w.OnBlur(a.closeHistory)
}

func (a *application) closeHistory() {
	if w := a.historyWin; w != nil {
		a.historyWin = nil
		w.Destroy()
	}
}

func (a *application) showSettings() {
	a.closeHistory()
	if a.settingsWin != nil {
		a.settingsWin.Focus()
		return
	}
	a.m.reloadIfConfigChanged()
	w := mygo.NewWindow(mygo.WindowOptions{
		Title: a.m.Prefs.Lang.Peek().Tr("MCGA 设置", "MCGA Settings"), Width: 560, Height: 620, MinWidth: 480, MinHeight: 400,
		Content: ui.View(a.settings.view),
	})
	a.settingsWin = w
	w.OnClosed(func() { a.settingsWin = nil })
}

// checkUpdates looks for a newer release. Only a check the user asked for reports a failure.
func (a *application) checkUpdates(version string, asked bool) {
	m, state := a.m, a.settings.updateState
	if asked {
		state.Set(m.Prefs.Lang.Peek().Tr("正在检查更新…", "Checking for updates…"))
	}
	go func() {
		latest, err := latestVersion(context.Background(), latestRelease)
		mygo.RunOnMain(func() {
			lang := m.Prefs.Lang.Peek()
			switch {
			case err != nil:
				log.Printf("checking for updates: %v", err)
				if asked {
					state.Set(lang.Tr("检查更新失败：", "Could not check for updates: ") + err.Error())
				}
				return
			case newer(latest, version):
				a.history.update.Set(latest)
				state.Set(lang.Tr("发现新版本 ", "New version available: ") + latest)
				if asked {
					a.history.openUpdate()
				}
			default:
				state.Set(lang.Tr("已是最新版本", "Up to date"))
			}
			m.Prefs.lastUpdateCheck = time.Now().UTC()
			logError("saving the settings", m.Prefs.Save())
		})
	}()
}

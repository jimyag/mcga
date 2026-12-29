package app

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/jimyag/mcga/internal/core"
	"github.com/jimyag/mcga/internal/history"
)

// savedPrefs is preferences.json, whose names the former Windows app chose.
type savedPrefs struct {
	Language                     string
	Theme                        string
	HistoryRetentionDays         int
	OverlayEnabled               bool
	OverlaySeconds               int
	HistoryShortcutEnabled       bool
	HistoryShortcut              string
	AutomaticallyCheckForUpdates bool
	LastUpdateCheckUtc           time.Time `json:",omitzero"`
	DisabledParserNames          []string
	SilentParserNames            []string
}

// Prefs are the settings, in signals that views follow. Main thread only.
type Prefs struct {
	Lang            *ui.Signal[core.Lang]
	Theme           *ui.Signal[string] // system, light or dark
	RetentionDays   *ui.Signal[int]
	Overlay         *ui.Signal[bool]
	OverlaySeconds  *ui.Signal[int]
	ShortcutOn      *ui.Signal[bool]
	Shortcut        *ui.Signal[ui.KeyShortcut]
	CheckUpdates    *ui.Signal[bool]
	Disabled        *ui.Signal[map[string]bool] // parsers that do not run
	Silent          *ui.Signal[map[string]bool] // parsers whose results only go to history
	lastUpdateCheck time.Time
	path            string
}

func defaultShortcut() ui.KeyShortcut {
	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" {
		return ui.KeyShortcut{Mods: ui.Super | ui.Shift, Key: ui.KeyV}
	}
	return ui.KeyShortcut{Mods: ui.Ctrl | ui.Alt, Key: ui.KeyH}
}

// LoadPrefs reads the settings. With an error the returned settings are the defaults.
func LoadPrefs(path string) (*Prefs, error) {
	saved := savedPrefs{OverlayEnabled: true, OverlaySeconds: 5, HistoryShortcutEnabled: runtime.GOOS == "linux", AutomaticallyCheckForUpdates: true}
	data, err := os.ReadFile(path)
	if err == nil {
		parsed := saved
		if err = json.Unmarshal(data, &parsed); err == nil {
			saved = parsed
		}
	} else if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	lang := core.Zh
	if saved.Language == "En" {
		lang = core.En
	}
	theme := map[string]string{"Light": "light", "Dark": "dark"}[saved.Theme]
	shortcut, shortcutErr := ui.ParseKeyShortcut(saved.HistoryShortcut)
	if shortcutErr != nil || shortcut == (ui.KeyShortcut{}) {
		shortcut = defaultShortcut()
	}
	return &Prefs{
		Lang:            ui.NewSignal(lang),
		Theme:           ui.NewSignal(cmp.Or(theme, "system")),
		RetentionDays:   ui.NewSignal(max(saved.HistoryRetentionDays, 0)),
		Overlay:         ui.NewSignal(saved.OverlayEnabled),
		OverlaySeconds:  ui.NewSignal(min(max(saved.OverlaySeconds, 2), 30)),
		ShortcutOn:      ui.NewSignal(saved.HistoryShortcutEnabled),
		Shortcut:        ui.NewSignal(shortcut),
		CheckUpdates:    ui.NewSignal(saved.AutomaticallyCheckForUpdates),
		Disabled:        nameSet(saved.DisabledParserNames),
		Silent:          nameSet(saved.SilentParserNames),
		lastUpdateCheck: saved.LastUpdateCheckUtc,
		path:            path,
	}, err
}

func nameSet(names []string) *ui.Signal[map[string]bool] {
	set := map[string]bool{}
	for _, n := range names {
		set[n] = true
	}
	return ui.NewSignalFunc(set, maps.Equal)
}

// Save writes the settings as they are.
func (p *Prefs) Save() error {
	language := "Zh"
	if p.Lang.Peek() == core.En {
		language = "En"
	}
	data, err := json.Marshal(savedPrefs{
		Language:                     language,
		Theme:                        map[string]string{"system": "System", "light": "Light", "dark": "Dark"}[p.Theme.Peek()],
		HistoryRetentionDays:         p.RetentionDays.Peek(),
		OverlayEnabled:               p.Overlay.Peek(),
		OverlaySeconds:               p.OverlaySeconds.Peek(),
		HistoryShortcutEnabled:       p.ShortcutOn.Peek(),
		HistoryShortcut:              p.Shortcut.Peek().Accelerator(),
		AutomaticallyCheckForUpdates: p.CheckUpdates.Peek(),
		LastUpdateCheckUtc:           p.lastUpdateCheck,
		DisabledParserNames:          slices.Sorted(maps.Keys(p.Disabled.Peek())),
		SilentParserNames:            slices.Sorted(maps.Keys(p.Silent.Peek())),
	}, jsontext.WithIndent("  "))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p.path), 0o700); err != nil {
		return err
	}
	return history.WriteFile(p.path, data)
}

// setName adds a name to a set of parsers or takes it out.
func setName(set *ui.Signal[map[string]bool], name string, in bool) {
	next := maps.Clone(set.Peek())
	if in {
		next[name] = true
	} else {
		delete(next, name)
	}
	set.Set(next)
}

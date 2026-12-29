package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/godbus/dbus/v5"
)

const (
	portalName = "org.freedesktop.portal.Desktop"
	remote     = "org.freedesktop.portal.RemoteDesktop."
	keyboard   = uint32(1)
)

type portalOptions = map[string]dbus.Variant

type keyboardSession struct {
	restore string
	sending sync.Mutex
	conn    *dbus.Conn
	path    dbus.ObjectPath
	desktop dbus.BusObject
	signals chan *dbus.Signal
}

func (a *application) setupPaste() {
	h, m := a.history, a.m
	h.paste = func() {}
	owner, ok := m.board.(interface{ OwnsSelection() bool })
	if !ok {
		return
	}
	active := ui.NewSignal(false)
	pending := ui.NewSignal(false)
	failed := ui.NewSignal(false)
	remembered := ui.NewSignal(false)
	path := filepath.Join(filepath.Dir(m.Prefs.path), "keyboard.restore")
	token, err := readRestoreToken(path)
	remembered.Set(token != "")
	if err != nil {
		logError("reading keyboard permission", err)
		failed.Set(true)
	}
	save := func(next string) {
		err := saveRestoreToken(path, next)
		if err != nil {
			logError("saving keyboard permission", err)
			token = ""
			// Keep Disable available to retry removing the old file.
			failed.Set(true)
			return
		}
		token = next
		remembered.Set(next != "")
	}
	var session *keyboardSession
	var cancel context.CancelFunc
	generation := 0
	stop := func() {
		generation++
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if session != nil {
			logError("closing keyboard portal", session.conn.Close())
			session = nil
		}
		h.canPaste = false
		active.Set(false)
		pending.Set(false)
	}
	connect := func() {
		ctx, end := context.WithTimeout(context.Background(), 2*time.Minute)
		cancel = end
		id, previous := generation, token
		pending.Set(true)
		failed.Set(false)
		go func() {
			defer end()
			k, err := openKeyboard(ctx, previous)
			mygo.RunOnMain(func() {
				if id != generation {
					if k != nil {
						logError("closing stale keyboard session", k.conn.Close())
					}
					return
				}
				cancel = nil
				pending.Set(false)
				if err != nil {
					logError("requesting keyboard access", err)
					if errors.Is(err, errDeclined) {
						save("")
					}
					failed.Set(true)
					return
				}
				save(k.restore)
				session = k
				h.canPaste = true
				active.Set(true)
				go func() {
					revoked := false
					for sig := range k.signals {
						if sig.Path == k.path && sig.Name == "org.freedesktop.portal.Session.Closed" {
							revoked = true
							break
						}
					}
					mygo.RunOnMain(func() {
						if session == k {
							stop()
							if revoked {
								save("")
							}
						}
					})
				}()
			})
		}()
	}
	toggle := func() {
		if session != nil || pending.Peek() || remembered.Peek() {
			stop()
			failed.Set(false)
			save("")
			return
		}
		connect()
	}
	portalChanged := func(online bool) {
		if !online {
			stop()
			return
		}
		if m.Prefs.ShortcutOn.Peek() {
			a.setShortcut(m.Prefs.Shortcut.Peek().Accelerator())
		}
		if token != "" && !pending.Peek() && session == nil {
			connect()
		}
	}
	watch, err := watchPortal(func(online bool) { mygo.RunOnMain(func() { portalChanged(online) }) })
	logError("monitoring desktop portal", err)
	mygo.App.OnQuit(func() {
		if watch != nil {
			logError("closing portal monitor", watch.Close())
		}
		stop()
	})
	if token != "" {
		connect()
	}
	a.settings.pasteSetting = func() {
		setting(m.tr("自动粘贴到上一窗口", "Paste into previous window"), func() {
			smallButton(func() string {
				if pending.Get() {
					return m.Tr("取消授权请求", "Cancel request")
				}
				if active.Get() || remembered.Get() {
					return m.Tr("停用", "Disable")
				}
				return m.Tr("授权", "Authorize")
			}, toggle)
		})
		note(func() string {
			if active.Get() && remembered.Get() && !failed.Get() {
				return m.Tr("已保存键盘授权，登录或桌面服务重启后自动恢复。", "Keyboard access saved. Restores at login and after portal restarts.")
			}
			if active.Get() {
				return m.Tr("仅本次运行有效。", "Keyboard access lasts for this session only.")
			}
			return m.Tr("关闭历史后向获得焦点的窗口发送 Ctrl+V。可在 KDE 授权框中记住选择。", "Send Ctrl+V to the window that regains focus. KDE may offer to remember your choice.")
		})
		ui.Show(failed.Get, func() {
			note(m.tr("键盘授权或保存失败，请重新授权或手动粘贴。", "Could not authorize or save keyboard access. Authorize again or paste manually."))
		})
	}
	h.paste = func() {
		k := session
		if k == nil {
			return
		}
		count := m.noticeCount
		// Allow KWin to return focus. Never queue input across an authorization dialog.
		time.AfterFunc(120*time.Millisecond, func() {
			mygo.RunOnMain(func() {
				if session != k || a.historyWin != nil || mygo.FocusedWindow() != nil || count != m.noticeCount || !owner.OwnsSelection() {
					return
				}
				go func() {
					if err := k.sendPaste(); err != nil {
						logError("pasting", err)
						mygo.RunOnMain(func() {
							if session == k {
								stop()
								failed.Set(true)
								m.Warning.Set(m.now("自动粘贴失败，请手动粘贴。", "Automatic paste failed. Paste manually."))
							}
						})
					}
				}()
			})
		})
	}
}

func readRestoreToken(path string) (string, error) {
	st, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() > 4096 {
		return "", errors.New("unsafe keyboard token file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// A restore token is single-use. Replace it atomically without putting it in preferences.
func saveRestoreToken(path, token string) error {
	if token == "" {
		err := os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".keyboard-*")
	if err != nil {
		return err
	}
	_, err = f.WriteString(token)
	if err = errors.Join(err, f.Close()); err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	return nil
}

// The broker can restart without the KDE backend closing the old sessions.
func watchPortal(changed func(bool)) (*dbus.Conn, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	signals := make(chan *dbus.Signal, 8)
	conn.Signal(signals)
	const bus = "org.freedesktop.DBus"
	if err := conn.AddMatchSignal(dbus.WithMatchSender(bus), dbus.WithMatchInterface(bus), dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, portalName)); err != nil {
		return nil, errors.Join(err, conn.Close())
	}
	go func() {
		lost := false
		for sig := range signals {
			if sig.Sender != bus || sig.Name != bus+".NameOwnerChanged" || len(sig.Body) != 3 || sig.Body[0] != portalName {
				continue
			}
			if sig.Body[1] != "" {
				lost = true
				changed(false)
			}
			if lost && sig.Body[2] != "" {
				lost = false
				changed(true)
			}
		}
	}()
	return conn, nil
}

func openKeyboard(ctx context.Context, previous string) (*keyboardSession, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	k := &keyboardSession{conn: conn, signals: make(chan *dbus.Signal, 16), desktop: conn.Object(portalName, "/org/freedesktop/portal/desktop")}
	conn.Signal(k.signals)
	if err = conn.AddMatchSignalContext(ctx, dbus.WithMatchSender(portalName), dbus.WithMatchPathNamespace("/org/freedesktop/portal/desktop")); err == nil {
		err = k.authorize(ctx, previous)
	}
	if err != nil {
		return nil, errors.Join(err, conn.Close())
	}
	return k, nil
}

var errDeclined = errors.New("keyboard permission declined")

func (k *keyboardSession) authorize(ctx context.Context, previous string) error {
	request := func(method string, args ...any) (portalOptions, error) {
		var path dbus.ObjectPath
		if err := k.desktop.CallWithContext(ctx, remote+method, 0, args...).Store(&path); err != nil {
			return nil, err
		}
		for {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case sig, ok := <-k.signals:
				if !ok || (sig.Path == k.path && sig.Name == "org.freedesktop.portal.Session.Closed") {
					return nil, errors.New("keyboard session closed")
				}
				if sig.Path != path || sig.Name != "org.freedesktop.portal.Request.Response" {
					continue
				}
				var code uint32
				var results portalOptions
				if err := dbus.Store(sig.Body, &code, &results); err != nil {
					return nil, err
				}
				if code == 1 {
					return nil, errDeclined
				}
				if code != 0 {
					return nil, fmt.Errorf("%s: portal response %d", method, code)
				}
				return results, nil
			}
		}
	}
	result, err := request("CreateSession", portalOptions{"session_handle_token": dbus.MakeVariant("mcga")})
	if err != nil {
		return err
	}
	handle, _ := result["session_handle"].Value().(string)
	k.path = dbus.ObjectPath(handle)
	if !k.path.IsValid() {
		return errors.New("invalid keyboard session")
	}
	opts := portalOptions{"types": dbus.MakeVariant(keyboard), "persist_mode": dbus.MakeVariant(uint32(2))}
	if previous != "" {
		opts["restore_token"] = dbus.MakeVariant(previous)
	}
	if _, err = request("SelectDevices", k.path, opts); err != nil {
		return err
	}
	result, err = request("Start", k.path, "", portalOptions{})
	if err != nil {
		return err
	}
	if result["devices"].Value() != keyboard {
		return errDeclined
	}
	k.restore, _ = result["restore_token"].Value().(string)
	return nil
}

func (k *keyboardSession) sendPaste() error {
	if !k.sending.TryLock() {
		return nil // Do not interleave two Ctrl+V sequences.
	}
	defer k.sending.Unlock()
	const ctrl, v int32 = 0xffe3, 0x76
	key := func(sym int32, down uint32) error {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		return k.desktop.CallWithContext(ctx, remote+"NotifyKeyboardKeysym", 0, k.path, portalOptions{}, sym, down).Err
	}
	if err := key(ctrl, 1); err != nil {
		return errors.Join(err, key(ctrl, 0))
	}
	return errors.Join(key(v, 1), key(v, 0), key(ctrl, 0))
}

package app

import (
	"context"
	"errors"
	"fmt"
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
	var session *keyboardSession
	stop := func() {
		if session != nil {
			logError("closing keyboard portal", session.conn.Close())
			session = nil
		}
		h.canPaste = false
		active.Set(false)
	}
	mygo.App.OnQuit(stop)
	toggle := func() {
		if pending.Peek() {
			return
		}
		if session != nil {
			stop()
			return
		}
		pending.Set(true)
		failed.Set(false)
		go func() {
			k, err := openKeyboard()
			mygo.RunOnMain(func() {
				pending.Set(false)
				if err != nil {
					logError("requesting keyboard access", err)
					failed.Set(true)
					return
				}
				session = k
				h.canPaste = true
				active.Set(true)
				go func() {
					for sig := range k.signals {
						if sig.Path == k.path && sig.Name == "org.freedesktop.portal.Session.Closed" {
							break
						}
					}
					mygo.RunOnMain(func() {
						if session == k {
							stop()
						}
					})
				}()
			})
		}()
	}
	a.settings.pasteSetting = func() {
		setting(m.tr("自动粘贴到上一窗口", "Paste into previous window"), func() {
			smallButton(func() string {
				if pending.Get() {
					return m.Tr("等待授权…", "Waiting…")
				}
				if active.Get() {
					return m.Tr("停用", "Disable")
				}
				return m.Tr("授权", "Authorize")
			}, toggle)
		})
		note(m.tr("仅本次运行允许模拟键盘。关闭历史后，Ctrl+V 会发送到获得焦点的窗口。", "Allow keyboard input for this session. Ctrl+V goes to the window focused after history closes."))
		ui.Show(failed.Get, func() {
			note(m.tr("未获得键盘权限，请手动粘贴。", "Keyboard access unavailable. Paste manually."))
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

func openKeyboard() (*keyboardSession, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	k := &keyboardSession{conn: conn, signals: make(chan *dbus.Signal, 16), desktop: conn.Object(portalName, "/org/freedesktop/portal/desktop")}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	conn.Signal(k.signals)
	if err = conn.AddMatchSignalContext(ctx, dbus.WithMatchSender(portalName), dbus.WithMatchPathNamespace("/org/freedesktop/portal/desktop")); err == nil {
		err = k.authorize(ctx)
	}
	if err != nil {
		return nil, errors.Join(err, conn.Close())
	}
	return k, nil
}

func (k *keyboardSession) authorize(ctx context.Context) error {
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
	if _, err = request("SelectDevices", k.path, portalOptions{"types": dbus.MakeVariant(keyboard)}); err != nil {
		return err
	}
	result, err = request("Start", k.path, "", portalOptions{})
	if err != nil {
		return err
	}
	if result["devices"].Value() != keyboard {
		return errors.New("keyboard access not granted")
	}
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

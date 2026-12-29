//go:build !linux

package app

import "time"

func (a *application) setupPaste() {
	a.history.canPaste = canPaste
	a.history.paste = func() { time.AfterFunc(120*time.Millisecond, paste) }
}

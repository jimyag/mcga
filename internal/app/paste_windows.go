package app

import "syscall"

const canPaste = true

var keybdEvent = syscall.NewLazyDLL("user32.dll").NewProc("keybd_event")

// paste presses Ctrl+V.
func paste() {
	const control, v, keyUp = 0x11, 0x56, 2
	for _, k := range [][2]uintptr{{control, 0}, {v, 0}, {v, keyUp}, {control, keyUp}} {
		keybdEvent.Call(k[0], 0, k[1], 0) // returns nothing
	}
}

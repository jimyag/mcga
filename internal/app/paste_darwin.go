package app

import (
	"log"
	"sync"

	"github.com/ebitengine/purego"
)

const canPaste = true

var events = sync.OnceValues(func() (*eventAPI, error) {
	lib, err := purego.Dlopen("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, err
	}
	api := &eventAPI{}
	purego.RegisterLibFunc(&api.create, lib, "CGEventCreateKeyboardEvent")
	purego.RegisterLibFunc(&api.setFlags, lib, "CGEventSetFlags")
	purego.RegisterLibFunc(&api.post, lib, "CGEventPost")
	purego.RegisterLibFunc(&api.release, lib, "CFRelease")
	return api, nil
})

type eventAPI struct {
	create   func(source uintptr, key uint16, down bool) uintptr
	setFlags func(event uintptr, flags uint64)
	post     func(tap uint32, event uintptr)
	release  func(event uintptr)
}

// paste presses Command+V, which macOS allows once the user has let MCGA control the computer.
func paste() {
	api, err := events()
	if err != nil {
		log.Printf("pasting: %v", err)
		return
	}
	const v, command = 9, 1 << 20
	for _, down := range []bool{true, false} {
		event := api.create(0, v, down)
		if event == 0 {
			return
		}
		api.setFlags(event, command)
		api.post(0, event)
		api.release(event)
	}
}

package clipboard

import "os"

// Open opens the session's clipboard. With an error the board still writes,
// but copies made in other apps may not reach it.
func Open() (Board, error) {
	if os.Getenv("WAYLAND_DISPLAY") == "" {
		return OpenNative(), nil
	}
	board, err := OpenWayland()
	if err != nil {
		return OpenNative(), err
	}
	return board, nil
}

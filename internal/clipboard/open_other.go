//go:build !linux

package clipboard

// Open opens the system's clipboard.
func Open() (Board, error) { return OpenNative(), nil }

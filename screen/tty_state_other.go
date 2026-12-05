//go:build unix && !(linux || darwin || freebsd || netbsd || openbsd || dragonfly)

package screen

// Where the state of the terminal is not read, Suspend does not check it.

func ttyForeground() (fg, ok bool) { return false, false }
func ttyRaw() (raw, ok bool)       { return false, false }

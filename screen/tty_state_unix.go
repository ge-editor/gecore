//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package screen

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// openTTY opens the controlling terminal of the process.
func openTTY() (*os.File, bool) {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, false
	}
	return f, true
}

// ttyForeground reports whether the process group of ge is the foreground
// process group of its terminal; ok is false when it cannot be told.
func ttyForeground() (fg, ok bool) {
	f, ok := openTTY()
	if !ok {
		return false, false
	}
	defer f.Close()
	pgrp, err := unix.IoctlGetInt(int(f.Fd()), unix.TIOCGPGRP)
	if err != nil {
		return false, false
	}
	return pgrp == syscall.Getpgrp(), true
}

// ttyRaw reports whether the terminal is in raw input: no line input
// (ICANON) and no echo (ECHO); ok is false when it cannot be told.
func ttyRaw() (raw, ok bool) {
	f, ok := openTTY()
	if !ok {
		return false, false
	}
	defer f.Close()
	t, err := unix.IoctlGetTermios(int(f.Fd()), ioctlReadTermios)
	if err != nil {
		return false, false
	}
	return t.Lflag&(unix.ICANON|unix.ECHO) == 0, true
}

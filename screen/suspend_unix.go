//go:build unix

package screen

import (
	"syscall"
)

// Suspend gives the terminal back and stops ge (Ctrl+Z, job control); the
// shell continues it (fg) and the screen is taken again.
//
// The process is stopped with kill(2): SIGSTOP stops all its threads. (It was
// tgkill(2), which Linux alone has; ge did not build for macOS and the BSDs,
// or it called tcell's Suspend, which does not resume.)
func (screen *Screen) Suspend() {
	screen.SuspendTerminal()

	// suspend the process
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGSTOP); err != nil {
		panic(err)
	}

	// reset the state so we can get back to work again
	if err := screen.Resume(); err != nil {
		panic(err)
	}
}

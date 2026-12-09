//go:build unix

package graphics

import (
	"os"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// probeTerminal writes the queries to the terminal (/dev/tty) in raw mode and
// reads the answers until the device attributes come, at most timeout. The
// terminal is left as it was.
func probeTerminal(timeout time.Duration) ProbeResult {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		return ProbeResult{}
	}
	defer f.Close()
	fd := int(f.Fd())

	old, err := term.MakeRaw(fd)
	if err != nil {
		return ProbeResult{}
	}
	defer term.Restore(fd, old)

	if _, err := f.WriteString(queryGraphics + queryVersion + queryDA1); err != nil {
		return ProbeResult{}
	}

	var answer []byte
	buf := make([]byte, 1024)
	deadline := time.Now().Add(timeout)
	for {
		left := time.Until(deadline)
		if left <= 0 {
			break
		}
		fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		n, err := unix.Poll(fds, int(left/time.Millisecond)+1)
		if err == unix.EINTR {
			continue
		}
		if err != nil || n == 0 {
			break
		}
		m, err := unix.Read(fd, buf)
		if m > 0 {
			answer = append(answer, buf[:m]...)
			if reDA1.Match(answer) {
				break
			}
		}
		if err != nil && err != unix.EINTR && err != unix.EAGAIN {
			break
		}
	}
	return parseProbe(answer)
}

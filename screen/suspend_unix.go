//go:build unix

package screen

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ge-editor/gelog"
)

// Suspend gives the terminal back and stops ge (Ctrl+Z, job control); the
// shell continues it (fg) and the screen is taken again.
//
// The process group of ge is stopped with kill(2) and SIGTSTP, as the
// terminal does for C-z in line input: the shell that waits for the job sees
// it stopped even when ge is not the leader of the job (run from a shell
// script that does not exec it), and continues the whole group on fg. With
// ge alone stopped, the script it was run from went on waiting, the shell
// did not see the job stopped and no one read the terminal. SIGTSTP stops ge
// only while nothing catches it (signal.Notify): tcell catches SIGWINCH alone.
// (It was tgkill(2), which Linux alone has; ge did not build for macOS and
// the BSDs, or it called tcell's Suspend, which does not resume.)
//
// The terminal could be left in line input with echo after fg (the keys
// shown as ^[OB, ge not getting them, and C-c then killing ge), depending on
// the timing. The restore of the terminal that giving it away does can be
// late: if ge is stopped before it is done, it is done after fg, over the
// raw mode that taking the terminal again set. So:
//
//   - ge is stopped only once the terminal is really given back (its line
//     discipline is in line input again), waiting for it a while.
//   - ge stops again while it is not in the foreground (continued with bg).
//   - After the terminal is taken again, its line discipline is checked a
//     few times; when it was put back to line input, the terminal is given
//     away and taken once more.
//
// A failure to take the terminal is logged, not a panic. The steps can be
// written to a file to see what happened: GE_DEBUG_SUSPEND=/tmp/ge-suspend.log.
func (screen *Screen) Suspend() {
	trace("suspend: start, raw=%s", rawString())
	screen.SuspendTerminal()
	waitTerminalReleased()

	stopSelf()
	trace("suspend: continued, raw=%s", rawString())
	waitForeground()

	if err := screen.Resume(); err != nil {
		gelog.Error("Suspend: resume", "err", err)
		trace("suspend: resume error: %v", err)
	}
	trace("suspend: resumed, raw=%s", rawString())
	screen.ensureRawTerminal()
}

// stopWait bounds the wait for the stop in stopSelf, for when the signal does
// not stop ge at all (the kernel drops SIGTSTP for an orphaned process group).
const stopWait = 200 * time.Millisecond

// stopSelf stops the process group of ge (SIGTSTP) until it is continued
// (SIGCONT). When the group cannot be signalled, ge alone is stopped.
//
// kill(2) can return before ge is stopped: another thread may take the
// signal, and this one runs on until the stop reaches it. Resume could then
// take the terminal before the stop, and the shell put it back to line input
// on fg. So it returns only once SIGCONT has come.
func stopSelf() {
	cont := make(chan os.Signal, 1)
	signal.Notify(cont, syscall.SIGCONT)
	defer signal.Stop(cont)

	if err := syscall.Kill(0, syscall.SIGTSTP); err != nil {
		gelog.Error("Suspend: SIGTSTP to the process group", "err", err)
		trace("suspend: SIGTSTP to the process group error: %v", err)
		if err := syscall.Kill(syscall.Getpid(), syscall.SIGSTOP); err != nil {
			gelog.Error("Suspend: SIGSTOP", "err", err)
			trace("suspend: SIGSTOP error: %v", err)
			return
		}
	}

	select {
	case <-cont:
	case <-time.After(stopWait): // may also have run out during the stop
	}
}

// releaseWait bounds the wait for the terminal to be given back.
const releaseWait = time.Second

// waitTerminalReleased waits until the terminal is in line input again (the
// restore of giving it away is done), at most releaseWait. Where the state
// of the terminal cannot be read it does not wait.
func waitTerminalReleased() {
	start := time.Now()
	for {
		raw, ok := ttyRaw()
		if !ok || !raw {
			trace("suspend: released after %v (readable=%v)", time.Since(start), ok)
			return
		}
		if time.Since(start) >= releaseWait {
			gelog.Warn("Suspend: the terminal is still raw after giving it away")
			trace("suspend: still raw after %v; stopping anyway", releaseWait)
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// waitForeground stops the process again while it is not the foreground
// process group of its terminal (it was continued with bg). A terminal
// whose foreground group cannot be read is taken as ours.
func waitForeground() {
	for range 100 {
		fg, ok := ttyForeground()
		if !ok || fg {
			return
		}
		trace("suspend: continued in the background; stopping again")
		stopSelf()
	}
}

// rawCheckDelays are the times between the checks of the line discipline
// after taking the terminal: right away, and later for a restore that comes
// late.
var rawCheckDelays = []time.Duration{0, 30 * time.Millisecond, 100 * time.Millisecond, 200 * time.Millisecond}

// ensureRawTerminal checks that the terminal is in raw input (no line input,
// no echo) after Resume, and takes the terminal again when it is not (at
// most twice).
func (screen *Screen) ensureRawTerminal() {
	repairs := 0
	for _, d := range rawCheckDelays {
		time.Sleep(d)
		raw, ok := ttyRaw()
		if !ok || raw {
			continue
		}
		if repairs == 2 {
			gelog.Error("Suspend: the terminal is still in line input after taking it again")
			trace("suspend: still in line input after %d repairs", repairs)
			return
		}
		gelog.Warn("Suspend: the terminal was in line input after resume; taking it again")
		trace("suspend: line input found after resume; taking the terminal again")
		screen.SuspendTerminal()
		waitTerminalReleased()
		if err := screen.Resume(); err != nil {
			gelog.Error("Suspend: resume again", "err", err)
			trace("suspend: resume again error: %v", err)
		}
		repairs++
	}
	trace("suspend: done, raw=%s, repairs=%d", rawString(), repairs)
}

// rawString is the line discipline for the trace: "yes", "no" or "?".
func rawString() string {
	raw, ok := ttyRaw()
	switch {
	case !ok:
		return "?"
	case raw:
		return "yes"
	}
	return "no"
}

// trace appends a line to the file GE_DEBUG_SUSPEND names, if it is set. It
// does not depend on the build of gelog (the release build logs nothing).
func trace(format string, args ...any) {
	path := os.Getenv("GE_DEBUG_SUSPEND")
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("15:04:05.000"), fmt.Sprintf(format, args...))
}

package screen

import (
	"sync/atomic"

	"github.com/gdamore/tcell/v3"
)

// The event queue (EventQ) is shared: tcell puts the keys, the mouse and the
// resizes of the terminal in it, and ge puts its own events in it to wake the
// event loop up (a background job is done, a file changed). The loop is the
// only reader, and it does not read while the terminal is given away (Ctrl+Z,
// ESC x shell): ge must not fill the queue then, or tcell cannot put its
// events in it when it takes the terminal again, and waits for room that
// never comes (the terminal stays as the shell left it and ge hangs).

// suspended is set while the terminal is given away (SuspendTerminal to
// Resume).
var suspended atomic.Bool

// Post puts ev in the event queue without waiting. ev is dropped when the
// queue is full, while the terminal is given away and once the screen is
// closed; ok reports whether it was put. It may be called from any
// goroutine.
func (s *Screen) Post(ev tcell.Event) (ok bool) {
	if s == nil || suspended.Load() {
		return false
	}
	// EventQ is closed by Fini: a goroutine that is done while ge quits
	// must not panic.
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	select {
	case s.EventQ() <- ev:
		return true
	default:
		return false
	}
}

// SuspendTerminal gives the terminal to another program (a shell, the job
// control of the shell that started ge): tcell leaves it as it found it.
// Resume takes it again. Until then Post drops the events.
func (s *Screen) SuspendTerminal() {
	suspended.Store(true)
	s.Screen.Suspend()
}

// drainQueue takes the events out of the queue and returns those to put
// back after Resume: the keys and the other input as they are, in their
// order, and an interrupt once for each of its markers (the wake-ups of ge:
// a job waits for one of them). The resizes are dropped: Resume makes every
// pane draw itself again anyway.
func drainQueue(q chan tcell.Event) []tcell.Event {
	var keep []tcell.Event
	seen := map[any]bool{}
	for {
		select {
		case ev, ok := <-q:
			if !ok {
				return keep
			}
			switch ev := ev.(type) {
			case *tcell.EventResize:
				continue
			case *tcell.EventInterrupt:
				data := ev.Data()
				if isComparable(data) {
					if seen[data] {
						continue
					}
					seen[data] = true
				}
			}
			keep = append(keep, ev)
		default:
			return keep
		}
	}
}

// isComparable reports whether v can be a map key (the data of an
// interrupt may be anything).
func isComparable(v any) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	_ = map[any]bool{v: true}
	return true
}

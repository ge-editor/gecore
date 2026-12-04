package screen

import (
	"testing"

	"github.com/gdamore/tcell/v3"
)

func TestDrainQueue(t *testing.T) {
	q := make(chan tcell.Event, 10)
	k1 := tcell.NewEventKey(tcell.KeyRune, "a", tcell.ModNone)
	k2 := tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone)
	q <- tcell.NewEventResize(80, 24)
	q <- tcell.NewEventInterrupt("x")
	q <- k1
	q <- tcell.NewEventInterrupt("x")
	q <- tcell.NewEventResize(80, 24)
	q <- tcell.NewEventInterrupt("y")
	q <- k2
	q <- tcell.NewEventInterrupt([]int{1}) // not comparable: kept

	keep := drainQueue(q)
	if len(q) != 0 {
		t.Fatalf("%d left", len(q))
	}
	if len(keep) != 5 {
		t.Fatalf("kept %d: %v", len(keep), keep)
	}
	if keep[1] != tcell.Event(k1) || keep[3] != tcell.Event(k2) {
		t.Fatalf("keys out of order: %v", keep)
	}
	if i, ok := keep[0].(*tcell.EventInterrupt); !ok || i.Data() != "x" {
		t.Fatalf("first: %v", keep[0])
	}
	if i, ok := keep[2].(*tcell.EventInterrupt); !ok || i.Data() != "y" {
		t.Fatalf("third: %v", keep[2])
	}
}

func TestPostWhileSuspended(t *testing.T) {
	var s *Screen
	if s.Post(tcell.NewEventInterrupt(nil)) {
		t.Fatal("posted to no screen")
	}
	suspended.Store(true)
	defer suspended.Store(false)
	s = &Screen{}
	if s.Post(tcell.NewEventInterrupt(nil)) {
		t.Fatal("posted while the terminal is given away")
	}
}

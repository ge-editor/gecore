package screen

import (
	"sync/atomic"

	"github.com/gdamore/tcell/v3"
)

// The panes of the tree can leave their cells as they are when nothing they
// show has changed (see editorleaf: Editorleaf.Draw): tcell keeps the cells of
// the screen from one frame to the next, and draws only the ones that changed.
// What a pane cannot know by itself is whether its cells are still its own:
// another RootTree may have been shown in its place, a popup or the labels of
// the window operations may have been drawn over it, the terminal may have
// been given back after a suspension. This is kept here.
//
// The draw runs on the UI goroutine's lock (ge/main.go); ForceRedraw may be
// called from anywhere.

var (
	frameSeq     atomic.Uint64 // the frame being drawn (BeginFrame)
	overdrawnSeq atomic.Uint64 // the last frame something was drawn over the panes
	redrawGen    atomic.Uint64 // ForceRedraw
)

// BeginFrame starts the drawing of a frame. It returns its number.
func BeginFrame() uint64 { return frameSeq.Add(1) }

// Frame is the number of the frame being drawn.
func Frame() uint64 { return frameSeq.Load() }

// MarkOverdrawn records that something was drawn over the panes in this frame
// (a popup menu, the labels of the window operations). In the next frame every
// pane draws itself again: what was drawn over them may be gone, or smaller.
func MarkOverdrawn() { overdrawnSeq.Store(frameSeq.Load()) }

// ForceRedraw makes every pane draw itself again in the next frame, for a
// change that the panes cannot see by themselves (the gutter marks of git, a
// terminal given back after a suspension, a new size of the screen).
func ForceRedraw() { redrawGen.Add(1) }

// RedrawGeneration changes with every ForceRedraw. A pane keeps it with what it
// drew: a different one means draw again.
func RedrawGeneration() uint64 { return redrawGen.Load() }

// PaneCellsIntact reports whether the cells a pane drew in the frame shown
// (0: none) are still on the screen as it drew them: it was shown in the
// frame just before this one, and nothing was drawn over it after it.
func PaneCellsIntact(shown uint64) bool {
	cur := frameSeq.Load()
	return shown != 0 && shown+1 == cur && overdrawnSeq.Load() != shown
}

// Resume gives the terminal back to the screen after SuspendTerminal (or
// tcell's Suspend), and makes every pane draw itself again: the terminal was
// used by something else meanwhile (a shell, a job control stop).
//
// The queue is emptied first, so that tcell has room for the events it puts
// in it as it takes the terminal (see post.go); the keys and the other input
// that were waiting in it are put back after it, and one resize wakes the
// event loop up to draw.
func (s *Screen) Resume() error {
	var keep []tcell.Event
	func() {
		defer func() { _ = recover() }() // closed by Fini
		keep = drainQueue(s.EventQ())
	}()

	err := s.Screen.Resume()
	suspended.Store(false)
	ForceRedraw()

	for _, ev := range keep {
		s.Post(ev)
	}
	s.Post(tcell.NewEventResize(s.Size()))
	return err
}

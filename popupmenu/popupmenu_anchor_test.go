package popupmenu

import (
	"testing"

	"github.com/ge-editor/gecore/screen"
)

func anchoredMenu(n, x, y, maxRows int, area screen.Rect) *PopupmenuStruct {
	p := NewPopupmenu()
	items := make([]string, n)
	for i := range items {
		items[i] = "item"
	}
	p.Resize(area)
	p.SetItems(items, 0)
	p.SetAnchor(func() (int, int, bool) { return x, y, true }, maxRows)
	return p
}

// The anchored menu goes under the anchor, one cell to its left, and shows
// at most maxRows items.
func TestAnchorBelow(t *testing.T) {
	p := anchoredMenu(50, 10, 5, 8, screen.Rect{X: 0, Y: 0, Width: 80, Height: 30})
	want := screen.Rect{X: 9, Y: 6, Width: MIN_WIDTH, Height: 8}
	if p.popupRect != want {
		t.Fatalf("popupRect = %+v, want %+v", p.popupRect, want)
	}

	// Fewer items: fewer rows.
	p = anchoredMenu(3, 10, 5, 8, screen.Rect{X: 0, Y: 0, Width: 80, Height: 30})
	if p.popupRect.Height != 3 || p.popupRect.Y != 6 {
		t.Fatalf("popupRect = %+v, want 3 rows at 6", p.popupRect)
	}
}

// Near the bottom the menu goes above the anchor, when there is more room
// there.
func TestAnchorAbove(t *testing.T) {
	p := anchoredMenu(50, 10, 26, 8, screen.Rect{X: 0, Y: 0, Width: 80, Height: 30})
	if p.popupRect.Y != 18 || p.popupRect.Height != 8 {
		t.Fatalf("popupRect = %+v, want 8 rows at 18", p.popupRect)
	}

	// Little room on both sides: the larger one, cut to fit.
	p = anchoredMenu(50, 10, 4, 8, screen.Rect{X: 0, Y: 0, Width: 80, Height: 7})
	if p.popupRect.Y != 0 || p.popupRect.Height != 4 {
		t.Fatalf("popupRect = %+v, want 4 rows at 0", p.popupRect)
	}
}

// At the right edge the menu is moved left rather than cut.
func TestAnchorRightEdge(t *testing.T) {
	p := anchoredMenu(5, 75, 5, 8, screen.Rect{X: 0, Y: 0, Width: 80, Height: 30})
	if p.popupRect.X != 80-MIN_WIDTH || p.popupRect.Width != MIN_WIDTH {
		t.Fatalf("popupRect = %+v, want x %d", p.popupRect, 80-MIN_WIDTH)
	}
}

// The menu follows the anchor at every draw (placeAtAnchor), and stays
// where it was when the anchor is not known.
func TestAnchorFollows(t *testing.T) {
	x, y, ok := 10, 5, true
	p := NewPopupmenu()
	p.Resize(screen.Rect{X: 0, Y: 0, Width: 80, Height: 30})
	p.SetItems([]string{"a", "b"}, 0)
	p.SetAnchor(func() (int, int, bool) { return x, y, ok }, 8)

	x, y = 20, 12
	p.placeAtAnchor()
	if p.popupRect.X != 19 || p.popupRect.Y != 13 {
		t.Fatalf("popupRect = %+v, want at 19,13", p.popupRect)
	}
	ok = false
	x, y = 1, 1
	p.placeAtAnchor()
	if p.popupRect.X != 19 || p.popupRect.Y != 13 {
		t.Fatalf("popupRect = %+v, want unchanged", p.popupRect)
	}
}

// onSelect is told about every movement of the selection and new items.
func TestOnSelect(t *testing.T) {
	p := NewPopupmenu()
	p.Resize(screen.Rect{X: 0, Y: 0, Width: 80, Height: 30})
	var got []int
	p.SetOnSelect(func(i int) { got = append(got, i) })
	p.SetItems([]string{"a", "b", "c"}, 0)
	p.CursorForward()
	p.CursorEnd()
	p.CursorBackward()
	p.SetItems(nil, 0)
	want := []int{0, 1, 2, 1, -1}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

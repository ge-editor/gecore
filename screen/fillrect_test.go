package screen

import (
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/utils"
)

// grid is a cellScreen that remembers where FillRect writes. A wide character
// is a cell of width 2 followed by a cell that has width 0.
type grid struct {
	w, h   int
	ch     map[[2]int]rune
	st     map[[2]int]tcell.Style
	writes [][2]int
}

func newGrid(w, h int) *grid {
	return &grid{w: w, h: h, ch: map[[2]int]rune{}, st: map[[2]int]tcell.Style{}}
}

func (g *grid) Get(x, y int) (string, tcell.Style, int) {
	if x < 0 || y < 0 || x >= g.w || y >= g.h {
		return "", tcell.StyleDefault, 0
	}
	r, ok := g.ch[[2]int{x, y}]
	if !ok {
		return " ", tcell.StyleDefault, 1
	}
	return string(r), g.st[[2]int{x, y}], utils.RuneWidth(r)
}

func (g *grid) SetContent(x, y int, r rune, _ []rune, st tcell.Style) {
	if x < 0 || y < 0 || x >= g.w || y >= g.h {
		return
	}
	g.writes = append(g.writes, [2]int{x, y})
	g.ch[[2]int{x, y}] = r
	g.st[[2]int{x, y}] = st
}

func (g *grid) wide(x, y int, st tcell.Style) {
	g.ch[[2]int{x, y}] = '日'
	g.st[[2]int{x, y}] = st
}

// The row below must not be touched: rows above the cursor are drawn from the
// bottom up, so the row below may already be drawn. A write at (endX, y+1)
// blanked the wide character that sat on the column limit of the row below.
func TestFillRectDoesNotWriteOnTheRowBelow(t *testing.T) {
	over := tcell.StyleDefault.Background(tcell.ColorRed)
	g := newGrid(20, 4)
	g.wide(9, 1, over) // old content of the filled row: a wide character at endX
	g.wide(9, 2, over) // the row below, already drawn: a wide character at endX

	bounds := Rect{X: 0, Y: 0, Width: 20, Height: 4}
	fillRect(g, bounds, Rect{X: 2, Y: 1, Width: 8, Height: 1}, 0, tcell.StyleDefault)

	if r := g.ch[[2]int{9, 2}]; r != '日' {
		t.Errorf("the character on the row below was overwritten with %q", r)
	}
	for _, p := range g.writes {
		if p[1] != 1 {
			t.Errorf("wrote outside the filled row: %v", p)
		}
	}
}

// A wide character cut by the right edge loses both halves, on its own row.
func TestFillRectBlanksWideCharacterCutOnTheRight(t *testing.T) {
	g := newGrid(20, 3)
	g.wide(9, 1, tcell.StyleDefault)

	bounds := Rect{X: 0, Y: 0, Width: 20, Height: 3}
	fillRect(g, bounds, Rect{X: 2, Y: 1, Width: 8, Height: 1}, ' ', tcell.StyleDefault)

	if r := g.ch[[2]int{10, 1}]; r != ' ' {
		t.Errorf("the right half was left: %q", r)
	}
}

// A wide character cut by the left edge loses both halves too.
func TestFillRectBlanksWideCharacterCutOnTheLeft(t *testing.T) {
	g := newGrid(20, 3)
	g.wide(1, 1, tcell.StyleDefault) // cells 1 and 2

	bounds := Rect{X: 0, Y: 0, Width: 20, Height: 3}
	fillRect(g, bounds, Rect{X: 2, Y: 1, Width: 8, Height: 1}, ' ', tcell.StyleDefault)

	if r := g.ch[[2]int{1, 1}]; r != ' ' {
		t.Errorf("the left half was left: %q", r)
	}
}

// The line number area is filled after the text, so the cell right of it may
// be drawn already (the first column of the text). It is not the right half of
// the wide character that was in the old gutter, whatever the old style was:
// it must stay as it was drawn.
func TestFillRectKeepsWhatWasDrawnRightOfAWideCharacter(t *testing.T) {
	popup := tcell.StyleDefault.Background(tcell.ColorRed) // the style of the popupmenu
	text := tcell.StyleDefault.Foreground(tcell.ColorGreen)

	g := newGrid(20, 3)
	g.wide(9, 1, popup) // the left half, in the last cell of the gutter
	g.ch[[2]int{10, 1}] = 'a'
	g.st[[2]int{10, 1}] = text // the text, drawn after the popupmenu

	bounds := Rect{X: 0, Y: 0, Width: 20, Height: 3}
	fillRect(g, bounds, Rect{X: 2, Y: 1, Width: 8, Height: 1}, 0, tcell.StyleDefault)

	if r, st := g.ch[[2]int{10, 1}], g.st[[2]int{10, 1}]; r != 'a' || st != text {
		t.Errorf("the text was overwritten: %q in %v", r, st)
	}
	if r := g.ch[[2]int{9, 1}]; r == '日' {
		t.Error("the left half was left")
	}
}

// What the wide character left there is still blanked: the cell is its right
// half, in its style.
func TestFillRectStillBlanksTheRightHalfThatIsLeft(t *testing.T) {
	popup := tcell.StyleDefault.Background(tcell.ColorRed)

	g := newGrid(20, 3)
	g.wide(9, 1, popup)
	g.ch[[2]int{10, 1}] = 0 // the right half of a wide character
	g.st[[2]int{10, 1}] = popup

	bounds := Rect{X: 0, Y: 0, Width: 20, Height: 3}
	fillRect(g, bounds, Rect{X: 2, Y: 1, Width: 8, Height: 1}, 0, tcell.StyleDefault)

	if r := g.ch[[2]int{10, 1}]; r != ' ' {
		t.Errorf("the right half was left: %q", r)
	}
}

// The line number area gets wider when the opened file has more lines. The
// text of the file before is still on the screen, and a wide character of it
// can be in the last cell of the new area, its right half being the first
// column of the text. The first character of the text, drawn before the area,
// has the same style as that old character (the default one); it must not be
// blanked, whether it is a narrow or a wide character.
func TestFillRectKeepsFirstCharacterOfTheSameStyle(t *testing.T) {
	same := tcell.StyleDefault.Foreground(tcell.ColorGreen)

	for _, first := range []rune{'a', '日'} {
		g := newGrid(20, 3)
		g.wide(9, 1, same) // a character of the old text, in the last cell of the area
		g.ch[[2]int{10, 1}] = first
		g.st[[2]int{10, 1}] = same // the first column of the new text, the same style

		bounds := Rect{X: 0, Y: 0, Width: 20, Height: 3}
		fillRect(g, bounds, Rect{X: 2, Y: 1, Width: 8, Height: 1}, 0, tcell.StyleDefault)

		if r := g.ch[[2]int{10, 1}]; r != first {
			t.Errorf("the first character %q of the text was blanked: %q", first, r)
		}
	}
}

// A space that was drawn there, in the same style, may be written again: it is
// the same cell.
func TestFillRectSpaceOfTheSameStyleStaysASpace(t *testing.T) {
	same := tcell.StyleDefault.Foreground(tcell.ColorGreen)

	g := newGrid(20, 3)
	g.wide(9, 1, same)
	g.ch[[2]int{10, 1}] = ' '
	g.st[[2]int{10, 1}] = same

	bounds := Rect{X: 0, Y: 0, Width: 20, Height: 3}
	fillRect(g, bounds, Rect{X: 2, Y: 1, Width: 8, Height: 1}, 0, tcell.StyleDefault)

	if r, st := g.ch[[2]int{10, 1}], g.st[[2]int{10, 1}]; r != ' ' || st != same {
		t.Errorf("got %q in %v", r, st)
	}
}

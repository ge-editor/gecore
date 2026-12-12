package screen

import (
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/theme"
	"github.com/ge-editor/utils"
)

var (
	screen     *Screen
	screenOnce sync.Once
)

// Get returns the screen, creating it (and putting the terminal into the
// full-screen mode) on the first call. It is deliberately not done in
// init(): "ge --remote ..." is a plain command line tool that imports this
// package too, and must leave the terminal alone.
// Get returns nil when the terminal cannot be initialized.
func Get() *Screen {
	screenOnce.Do(func() {
		var err error
		screen, err = newScreen()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	})
	return screen
}

type Alignment int

const (
	AlignLeft Alignment = iota
	AlignCenter
	AlignRight
)

type Screen struct {
	tcell.Screen
	Rect
	CX, CY int // cursor position
	echo   []string
}

// called to get the new size after a resize.
func newScreen() (*Screen, error) {
	tcellScreen, err := tcell.NewScreen()
	if err != nil {
		return screen, err
	}
	err = tcellScreen.Init()
	if err != nil {
		return screen, err
	}

	w, h := tcellScreen.Size()

	screen = &Screen{
		Screen: tcellScreen,
		Rect:   Rect{X: 0, Y: 0, Width: w, Height: h},
	}
	return screen, nil
}

// Return Screen Rect without Minibuffer
func (s *Screen) RootRect() Rect {
	return Rect{X: 0, Y: 0, Width: s.Width, Height: s.Height - 1}
}

// CellPixelSize returns the size of a cell in pixels, when the terminal gives
// the size of the window in pixels.
func (s *Screen) CellPixelSize() (w, h int, ok bool) {
	tty, ok := s.Tty()
	if !ok || tty == nil {
		return 0, 0, false
	}
	ws, err := tty.WindowSize()
	if err != nil || ws.Width <= 0 || ws.Height <= 0 || ws.PixelWidth <= 0 || ws.PixelHeight <= 0 {
		return 0, 0, false
	}
	return ws.PixelWidth / ws.Width, ws.PixelHeight / ws.Height, true
}

// ShowCursor sets the cursor position to (x, y).
func (s *Screen) ShowCursor(x, y int) {
	s.CX, s.CY = x, y
	s.Screen.ShowCursor(x, y)
}

func (s *Screen) HideCursor() {
	s.CX, s.CY = -s.CX, -s.CY
	s.Screen.ShowCursor(-1, -1)
}

// cellScreen is what FillRect needs of the screen: tcell.Screen has both.
type cellScreen interface {
	Get(x, y int) (string, tcell.Style, int)
	SetContent(x, y int, primary rune, combining []rune, style tcell.Style)
}

func (s *Screen) FillRect(dest Rect, r rune, style tcell.Style) {
	fillRect(s.Screen, s.Rect, dest, r, style)
}

// fillRect fills dest (clipped to bounds) with r in style.
//
// A wide character that is cut by an edge of dest is replaced by spaces, so
// that no half of it is left. It writes only on the row of the cut: the left
// neighbor of the first cell and the right neighbor of the last one.
func fillRect(scr cellScreen, bounds, dest Rect, r rune, style tcell.Style) {
	dest = bounds.Intersection(dest)
	if dest.Width <= 0 || dest.Height <= 0 {
		return
	}

	step := utils.RuneWidth(r)
	if step < 1 {
		step = 1
	} // guarantee a width of at least 1

	startY := dest.Y
	endY := dest.Y + dest.Height - 1
	startX := dest.X
	endX := dest.X + dest.Width - 1

	for y := startY; y <= endY; y++ {
		// --- Left edge cleanup ---
		// Writing at startX would remove the right half of a width-2 character at startX-1,
		// so blank that character to avoid leaving half of it behind
		if _, st, w := scr.Get(startX-1, y); w == 2 {
			scr.SetContent(startX-1, y, ' ', nil, st)
		}

		// --- Right edge cleanup ---
		// A width-2 character starting at endX has its right half at endX+1 (outside dest).
		// After blanking endX, if the right half remains at endX+1, blank it too so that
		// the character is not split.
		// (Not (endX, y+1): the row below may already have been drawn.)
		//
		// The right half remains only when endX+1 is blank (or 0) and has the same
		// style as that character. Anything else is not a right half but a character
		// that has already been drawn. The line-number band is sometimes painted
		// after the text (drawLineNumber); then endX+1 is the first column of the
		// text area and has already been drawn.
		//   - Different style: overwriting it with a blank in the old character's style
		//     leaves a reversed blank after a popupmenu that drew a full-width character
		//     on the border between the band and the text is closed, and the character
		//     at the start of the row disappears.
		//   - Same style: when the number of line-number digits changes for the opened
		//     file, a full-width character from the previous file's text remains at the
		//     edge of the band. When it and the new first character of the row have the
		//     same style (such as the default colors), the first character disappears.
		//     If a character has been drawn there, it is not a right half even with the same style.
		if _, st, w := scr.Get(endX, y); w == 2 {
			text, next, _ := scr.Get(endX+1, y)
			scr.SetContent(endX, y, ' ', nil, style)
			if next == st && isBlankCell(text) {
				scr.SetContent(endX+1, y, ' ', nil, st)
			}
		}

		// --- Main drawing loop ---
		for x := startX; x <= endX; {
			// If the remaining width is less than step, the character does not fit, so fill with blanks
			if x+step-1 > endX {
				scr.SetContent(x, y, ' ', nil, style)
				x++
				continue
			}

			scr.SetContent(x, y, r, nil, style)
			x += step // advance by the character width
		}
	}
}

// isBlankCell tells whether the text that Get gives for a cell is a space or
// nothing: no character was drawn there. The right half of a wide character
// is left like that.
func isBlankCell(text string) bool {
	return text == "" || text == " " || text == "\x00"
}

// Resizes the Buffer, buffer contents are invalid after the resize.
func (s *Screen) Resize(w, h int) {
	s.Width = w
	s.Height = h
}

type LabelParams struct {
	Style          tcell.Style
	Align          Alignment
	Ellipsis       rune
	CenterEllipsis bool
}

func (s *Screen) DrawLabel(dest Rect, params *LabelParams, text string) {

	ellipsisWidth := utils.RuneWidth(params.Ellipsis)
	runs := []rune(text)

	ellipsisFlag := false
	var leftWidth, rightWidth int
	var leftRunes []rune
	// The right part is taken from the end of the text: it is kept last
	// rune first and turned round at the end (prepending each rune copied
	// the whole part every time).
	var rightRev []rune

	for leftIndex, rightIndex := 0, len(runs)-1; leftIndex <= rightIndex; {
		if (params.Align == AlignRight || params.CenterEllipsis) && leftWidth > rightWidth {
			ch := runs[rightIndex]
			w := utils.RuneWidth(ch)
			if leftWidth+rightWidth+w > dest.Width {
				ellipsisFlag = true
				break
			}
			rightWidth += w
			rightRev = append(rightRev, ch)
			rightIndex--
		} else {
			ch := runs[leftIndex]
			w := utils.RuneWidth(ch)
			if leftWidth+rightWidth+w > dest.Width {
				ellipsisFlag = true
				break
			}
			leftWidth += w
			leftRunes = append(leftRunes, ch)
			leftIndex++
		}
	}

	if ellipsisFlag {
		// Delete letters to make room for ellipsis
		for leftWidth+rightWidth+ellipsisWidth > dest.Width {
			if leftWidth > rightWidth {
				if len(leftRunes) == 0 {
					break
				}
				ch := leftRunes[len(leftRunes)-1]
				leftWidth -= utils.RuneWidth(ch)
				leftRunes = leftRunes[:len(leftRunes)-1]
			} else {
				if len(rightRev) == 0 {
					break
				}
				ch := rightRev[len(rightRev)-1] // the first rune of the right part
				rightWidth -= utils.RuneWidth(ch)
				rightRev = rightRev[:len(rightRev)-1]
			}
		}
	}
	rightRunes := make([]rune, len(rightRev))
	for i, ch := range rightRev {
		rightRunes[len(rightRev)-1-i] = ch
	}

	max := dest.Width - leftWidth - rightWidth // for space
	var str string
	if ellipsisFlag {
		max -= ellipsisWidth
		if params.CenterEllipsis {
			str = string(leftRunes) + string(params.Ellipsis) + string(rightRunes)
		} else {
			str = string(leftRunes) + string(rightRunes) + string(params.Ellipsis)
		}
	} else {
		str = string(leftRunes) + string(rightRunes)
	}

	// The spaces are made at once (strings.Repeat), not one by one. On the
	// left of the label there are none to add: DrawString fills the rest of
	// dest.Width with spaces of the same style.
	switch {
	case max <= 0:
	case params.Align == AlignCenter:
		max1 := max / 2
		str = strings.Repeat(" ", max1) + str + strings.Repeat(" ", max-max1)
	case params.Align == AlignLeft:
	default:
		str = strings.Repeat(" ", max) + str
	}
	s.DrawString(dest.X, dest.Y, dest.Width, str, params.Style)
}

// fill space if width > 0
func (s *Screen) DrawString(x, y, width int, str string, style tcell.Style) {
	// if _, _, _, w := s.GetContent(x-1, y); w == 2 { // tcell/v2
	if _, _, w := s.Get(x-1, y); w == 2 { // tcell/v3
		s.SetContent(x-1, y, 0, nil, theme.ColorDefault)
	}

	width += x
	for _, ch := range str {
		w := utils.RuneWidth(ch)
		if width > 0 && x+w > width {
			break
		}
		s.SetContent(x, y, ch, nil, style)
		for i := 1; i < w; i++ {
			s.SetContent(x+i, y, 0, nil, style)
		}
		x += w
	}

	// fill space if width > 0
	for ; x < width; x++ {
		s.SetContent(x, y, ' ', nil, style)
	}

}

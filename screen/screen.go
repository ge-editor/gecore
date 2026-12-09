package screen

import (
	"fmt"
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
			fmt.Println(err)
		}
		// screen.EnableMouse()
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
	} // 最低1幅を保証

	startY := dest.Y
	endY := dest.Y + dest.Height - 1
	startX := dest.X
	endX := dest.X + dest.Width - 1

	for y := startY; y <= endY; y++ {
		// --- 左端のクリーンアップ ---
		// startX に書き込むことで、startX-1 にある幅2の文字の右半分が消えるのを防ぐ
		if _, st, w := scr.Get(startX-1, y); w == 2 {
			scr.SetContent(startX-1, y, ' ', nil, st)
		}

		// --- 右端のクリーンアップ ---
		// endX から始まる幅2の文字は、右半分が endX+1 (dest の外) にある。
		// endX を空白にしたあと、endX+1 に右半分が残っていれば、それも空白にして、
		// 文字が分断されるのを防ぐ。
		// (endX, y+1 ではない: 下の行は、すでに描画済みかもしれない)
		//
		// 右半分が残っているのは、endX+1 が空白 (または 0) で、その文字と同じ
		// スタイルのときだけ。それ以外は、右半分ではなく、すでに描画された
		// 文字である。行番号の帯を、テキストの後で塗ることがある
		// (drawLineNumber)。そのとき endX+1 はテキスト領域の先頭の桁で、もう
		// 描画済みである。
		//   - スタイルが違う: 古い文字のスタイルの空白で上書きすると、popupmenu が
		//     全角文字を帯とテキストの境目に描いていた場合に、閉じた後も反転した
		//     空白が残り、行頭の文字が消える。
		//   - スタイルが同じ: 開いたファイルの行番号の桁数が変わると、前の
		//     ファイルのテキストの全角文字が帯の端に残る。その文字と、新しい行頭の
		//     文字が同じスタイル (既定の色など) のとき、行頭の文字が消える。
		//     文字が描かれていれば、スタイルが同じでも右半分ではない。
		if _, st, w := scr.Get(endX, y); w == 2 {
			text, next, _ := scr.Get(endX+1, y)
			scr.SetContent(endX, y, ' ', nil, style)
			if next == st && isBlankCell(text) {
				scr.SetContent(endX+1, y, ' ', nil, st)
			}
		}

		// --- メインの描画ループ ---
		for x := startX; x <= endX; {
			// 残りの幅が step 未満なら、文字を置けないので空白で埋める
			if x+step-1 > endX {
				scr.SetContent(x, y, ' ', nil, style)
				x++
				continue
			}

			scr.SetContent(x, y, r, nil, style)
			x += step // 文字幅分だけ進める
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

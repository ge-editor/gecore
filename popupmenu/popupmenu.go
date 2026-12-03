// gecore/popupmenu/popupmenu.go
package popupmenu

import (
	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/gecore/screen"
	"github.com/ge-editor/keychord"
	"github.com/ge-editor/theme"
	"github.com/ge-editor/utils"
)

const MIN_WIDTH = 21

type Session struct {
	Popupmenu *PopupmenuStruct
	Keymap    *keychord.RootNode
}

func NewSession(
	items []string,
	bind func(*keychord.RootNode, *PopupmenuStruct),
) *Session {
	pm := NewPopupmenu()
	pm.SetItems(items, 0)

	km := keychord.NewRootNode()
	if bind != nil {
		bind(km, pm)
	}
	pm.SetKeyDispatcher(km)
	pm.Active(true)

	return &Session{
		Popupmenu: pm,
		Keymap:    km,
	}
}

// ------------------------

const CURSOR_THRESHOLD = 2

type PopupmenuStruct struct {
	columnTitle string
	items       []string
	itemIndex   int
	active      bool

	overlayRect screen.Rect // popupmenu を配置する領域
	popupRect   screen.Rect // popupmenu の位置とサイズ

	startIndex int

	keyDispatcher *keychord.RootNode

	// Anchored placement (SetAnchor): the menu is put next to a cell of
	// the screen instead of at the bottom of the area.
	anchor   func() (x, y int, ok bool)
	maxRows  int
	areaRect screen.Rect // the area as given to Resize, without the top space

	keysDisabled bool            // see SetKeysEnabled
	onSelect     func(index int) // see SetOnSelect
}

func NewPopupmenu() *PopupmenuStruct {
	return &PopupmenuStruct{
		items:     []string{},
		itemIndex: 0,
		popupRect: screen.Rect{
			X:      8,
			Y:      10,
			Width:  40,
			Height: 20,
		},
	}
}

// IsVisible reports whether the popupmenu is actually drawn.
// It uses the same condition as Draw: active and has at least one item.
func (p *PopupmenuStruct) IsVisible() bool {
	return p.active && len(p.items) > 0
}

/*
	 func (p *PopupmenuStruct) IsVisible() bool {
		return p.active && len(p.items) > 0
	}
*/

func (p *PopupmenuStruct) Active(b bool) {
	p.active = b
}

func (p *PopupmenuStruct) IsActive() bool {
	return p.active
}

func (p *PopupmenuStruct) SetKeyDispatcher(km *keychord.RootNode) {
	p.keyDispatcher = km
}

// Overlay interface
func (p *PopupmenuStruct) RequiredHeight() int {
	return p.popupRect.Height
}

func (p *PopupmenuStruct) Resize(rect screen.Rect) {
	p.areaRect = rect
	p.overlayRect = rect
	// p.overlayRect.Height -= 2 // top space + mode line
	p.overlayRect.Height -= 1 // top space
	p.overlayRect.Y += 1      // top space

	p.calcPupupHeight()
	p.calcPupupWidth()
}

// SetAnchor puts the menu next to the screen cell that anchor returns, as
// the list of an IDE's completion: on the rows below it, or above it when
// there is more room there, with at most maxRows items (it scrolls), and
// its first column one cell to the left of the cell (the items begin one
// cell in). anchor is asked again at every draw, so the menu follows the
// cell; when it returns ok false the menu stays where it was. A nil anchor
// gives back the default placement, at the bottom of the area.
func (p *PopupmenuStruct) SetAnchor(anchor func() (x, y int, ok bool), maxRows int) {
	p.anchor = anchor
	p.maxRows = max(maxRows, 1)
	p.calcPupupHeight()
	p.calcPupupWidth()
}

// SetKeysEnabled turns the navigation keys of the menu (ge's popupmenu key
// layer) on and off; see KeysEnabled. They are on by default.
func (p *PopupmenuStruct) SetKeysEnabled(b bool) {
	p.keysDisabled = !b
}

// KeysEnabled reports whether the navigation keys go to the menu.
func (p *PopupmenuStruct) KeysEnabled() bool {
	return !p.keysDisabled
}

// SetOnSelect sets a function that is called with the index of the
// selected item (-1 when there is none) every time the selection may have
// changed: by a cursor movement or by new items.
func (p *PopupmenuStruct) SetOnSelect(f func(index int)) {
	p.onSelect = f
}

func (p *PopupmenuStruct) selectionChanged() {
	if p.onSelect == nil {
		return
	}
	if len(p.items) == 0 {
		p.onSelect(-1)
		return
	}
	p.onSelect(p.itemIndex)
}

/*
	 func (p *PopupmenuStruct) SetPopupRect(rect screen.Rect) {
		p.popupRect = rect
	}
*/

func (p *PopupmenuStruct) SetPopupPos(x, y int) {
	p.popupRect.X = x
	p.popupRect.Y = y
}

func (p *PopupmenuStruct) SetColumnTitle(title string) {
	p.columnTitle = title
	p.calcPupupHeight()
	p.calcPupupWidth()
}

func (p *PopupmenuStruct) Draw() {
	if !p.active || len(p.items) == 0 {
		return
	}
	// Drawn over the panes: they draw themselves again in the next frame
	// (the menu may be gone or smaller by then).
	screen.MarkOverdrawn()

	// Anchored: follow the anchor, which the panes drawn before the menu
	// in this frame may have moved.
	if p.anchor != nil {
		p.placeAtAnchor()
	}

	// clamp index
	if p.itemIndex < 0 {
		p.itemIndex = 0
	}
	if p.itemIndex >= len(p.items) {
		p.itemIndex = len(p.items) - 1
	}

	p.calcStartIndex()

	progress, ch := p.sliderPosAndRune()
	rowOffset := 0
	if p.columnTitle != "" {
		screen.Get().DrawLabel(
			screen.Rect{X: p.popupRect.X, Y: p.popupRect.Y, Width: p.popupRect.Width - 1, Height: 1},
			&screen.LabelParams{Style: theme.ColorPopupmenuForeground, Align: screen.AlignLeft, Ellipsis: '…'},
			" "+p.columnTitle,
		)
		screen.Get().SetContent(p.popupRect.X+p.popupRect.Width-1, p.popupRect.Y, ' ', nil, theme.ColorPopupmenuForeground)
		rowOffset = 1
	}

	for row := 0; row < p.contentHeight(); row++ {
		i := p.startIndex + row
		if i >= len(p.items) {
			break
		}

		style := theme.ColorPopupmenuBackground
		mark := " "
		if i == p.itemIndex {
			style = theme.ColorPopupmenuForeground
			if p.anchor != nil {
				// The completion list: the selection must stand out
				// whatever the colours of the terminal.
				style = style.Bold(true)
				mark = ">"
			}
		}

		screen.Get().DrawLabel(
			screen.Rect{
				X:      p.popupRect.X,
				Y:      p.popupRect.Y + rowOffset + row,
				Width:  p.popupRect.Width - 1,
				Height: 1,
			},
			&screen.LabelParams{
				Style:    style,
				Align:    screen.AlignLeft,
				Ellipsis: '…',
			},
			mark+p.items[i],
		)

		r := ' '
		if row == progress {
			r = ch
		}
		screen.Get().SetContent(p.popupRect.X+p.popupRect.Width-1, p.popupRect.Y+rowOffset+row, r, nil, theme.ColorPopupmenuForeground)
	}
}

func (p *PopupmenuStruct) DispatchKey(ev tcell.EventKey) (string, keychord.KeyDispatchTransition) {
	if p.keyDispatcher == nil {
		// gelog.Info("pm.keyDispatcher == nil")
		return "", keychord.DispatchNotFound
	}

	s, res := p.keyDispatcher.Dispatch(ev)
	/* 	switch res {
	   	case keychord.DispatchNotFound:
	   	case keychord.DispatchPrefix:
	   	case keychord.DispatchExecuted:
	   	}
	*/
	return s, res
}

// ------------------------
// Items
// ------------------------

func (p *PopupmenuStruct) SetItems(items []string, index int) {
	p.items = items
	if index < 0 {
		index = 0
	}
	if index >= len(items) {
		index = len(items) - 1
	}
	p.itemIndex = index

	p.calcPupupHeight()
	p.calcPupupWidth()
	p.selectionChanged()
}

func (p *PopupmenuStruct) GetItem() (int, string) {
	if len(p.items) == 0 {
		return -1, ""
	}
	return p.itemIndex, p.items[p.itemIndex]
}

// ------------------------
// Cursor
// ------------------------

func (p *PopupmenuStruct) CursorForward() {
	if p.itemIndex < len(p.items)-1 {
		p.itemIndex++
	}
	p.selectionChanged()
}

func (p *PopupmenuStruct) CursorBackward() {
	if p.itemIndex > 0 {
		p.itemIndex--
	}
	p.selectionChanged()
}

func (p *PopupmenuStruct) CursorHome() {
	p.itemIndex = 0
	p.selectionChanged()
}

// CursorPageForward moves the selection down by one page: the number of rows
// that are shown. It stops at the last item.
func (p *PopupmenuStruct) CursorPageForward() {
	if len(p.items) == 0 {
		return
	}
	p.itemIndex = min(p.itemIndex+p.pageSize(), len(p.items)-1)
	p.selectionChanged()
}

// CursorPageBackward moves the selection up by one page: the number of rows
// that are shown. It stops at the first item.
func (p *PopupmenuStruct) CursorPageBackward() {
	if len(p.items) == 0 {
		return
	}
	p.itemIndex = max(p.itemIndex-p.pageSize(), 0)
	p.selectionChanged()
}

// pageSize is the number of items to move for one page: the rows that are
// shown, and at least one (the size is 0 until the first layout).
func (p *PopupmenuStruct) pageSize() int {
	return max(p.contentHeight(), 1)
}

func (p *PopupmenuStruct) CursorEnd() {
	p.itemIndex = len(p.items) - 1
	p.selectionChanged()
}

// ------------------------
// Scroll logic
// ------------------------

func (p *PopupmenuStruct) calcPupupHeight() {
	if p.anchor != nil {
		p.placeAtAnchor()
		return
	}
	itemHeight := p.overlayRect.Height
	if p.columnTitle != "" {
		itemHeight--
	}
	if itemHeight < 0 {
		itemHeight = 0
	}
	if len(p.items) < itemHeight {
		itemHeight = len(p.items)
	}
	height := itemHeight
	if p.columnTitle != "" && p.overlayRect.Height > 0 {
		height++
	}

	// in case of interaction minibuffer
	p.popupRect.Height = height
	p.popupRect.Y = p.overlayRect.Y + (p.overlayRect.Height - height)
}

func (p *PopupmenuStruct) calcPupupWidth() {
	if p.anchor != nil {
		p.placeAtAnchor()
		return
	}
	itemMaxWidth := p.itemMaxWidth()
	width := p.overlayRect.Width - p.popupRect.X - 3 // -3: scrollbar of popup, left space of popup and right space of screen
	if itemMaxWidth < width {
		width = itemMaxWidth
	}
	p.popupRect.Width = width
}

// itemMaxWidth is the width that shows the title and every item whole:
// the text, the cell before it and the scroll bar.
func (p *PopupmenuStruct) itemMaxWidth() int {
	itemMaxWidth := MIN_WIDTH
	if p.columnTitle != "" {
		if w := utils.WidthOnScreen([]byte(p.columnTitle)) + 2; w > itemMaxWidth {
			itemMaxWidth = w
		}
	}
	for _, item := range p.items {
		w := utils.WidthOnScreen([]byte(item)) + 2 // +2: 多分 drawlabel がおかしい?
		if w > itemMaxWidth {
			itemMaxWidth = w
		}
	}
	return itemMaxWidth
}

// placeAtAnchor computes popupRect for the anchored placement (SetAnchor)
// in areaRect. The menu goes on the rows below the anchor when its items
// fit there, else on the side that has more rows; its width shows the
// longest item when the area is wide enough, and it is moved left rather
// than cut at the right edge.
func (p *PopupmenuStruct) placeAtAnchor() {
	x, y, ok := p.anchor()
	if !ok {
		return
	}
	area := p.areaRect
	if area.Width <= 0 || area.Height <= 0 {
		p.popupRect.Height = 0
		return
	}
	y = min(max(y, area.Y), area.Y+area.Height-1) // a cell of the area

	rows := min(len(p.items), p.maxRows)
	if p.columnTitle != "" {
		rows++
	}
	below := area.Y + area.Height - (y + 1) // rows under the anchor
	above := y - area.Y                     // rows over it
	switch {
	case rows <= below:
		p.popupRect.Y = y + 1
	case above > below:
		rows = min(rows, above)
		p.popupRect.Y = y - rows
	default:
		rows = max(below, 0)
		p.popupRect.Y = y + 1
	}
	p.popupRect.Height = rows

	width := min(p.itemMaxWidth(), area.Width)
	p.popupRect.Width = width
	left := x - 1
	left = min(left, area.X+area.Width-width)
	p.popupRect.X = max(left, area.X)
}

func (p *PopupmenuStruct) calcStartIndex() {
	height := p.contentHeight()
	if height == 0 {
		p.startIndex = 0
		return
	}
	threshold := utils.Threshold(CURSOR_THRESHOLD, height)

	if p.itemIndex <= p.startIndex+threshold {
		p.startIndex = p.itemIndex - threshold
	}
	if p.itemIndex >= p.startIndex+height-threshold {
		p.startIndex = p.itemIndex + threshold - height + 1
	}

	max := len(p.items) - height
	if p.startIndex > max {
		p.startIndex = max
	}

	if p.startIndex < 0 {
		p.startIndex = 0
	}
}

func (p *PopupmenuStruct) contentHeight() int {
	height := p.popupRect.Height
	if p.columnTitle != "" {
		height--
	}
	if height < 0 {
		return 0
	}
	return height
}

func (p *PopupmenuStruct) sliderPosAndRune() (int, rune) {
	height := p.contentHeight()
	if len(p.items) <= 1 || height <= 0 {
		return 0, ' '
	}

	// Position the thumb from the selected item rather than the scroll offset,
	// so it moves from the first item and reaches the bottom at the last item.
	steps := height*2 - 1
	indexRange := len(p.items) - 1
	progress := (p.itemIndex*steps + indexRange - 1) / indexRange
	if p.itemIndex >= len(p.items)-1 {
		return height - 1, '▄'
	}
	if progress >= steps {
		progress = steps - 1
	}

	if progress&1 == 0 {
		return progress / 2, '▀'
	}
	return progress / 2, '▄'
}

/*
func (p *PopupmenuStruct) sliderPosAndRune() (int, rune) {
	max := len(p.items) - p.popupRect.Height
	if max <= 0 {
		return 0, ' '
	}

	progress := int(float32(p.startIndex) / float32(max) * float32(p.popupRect.Height*2))
	if p.startIndex == max {
		return p.popupRect.Height - 1, '▄'
	}

	if progress&1 == 0 {
		return progress / 2, '▀'
	}
	return progress / 2, '▄'
}
*/

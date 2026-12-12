// gecore/manager/popupmenu_manager.go

package manager

import (
	"context"
	"slices"
	"sync/atomic"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/overlay"
	"github.com/ge-editor/gecore/popupmenu"
	"github.com/ge-editor/gecore/screen"
	"github.com/ge-editor/keychord"
)

// currentManager is the manager whose popupmenu currently receives the
// popupmenu navigation keys (see ge/popupmenu_layer.go).
// Start sets it and Close clears it.
var currentManager atomic.Pointer[PopupmenuManagerStruct]

// CurrentPopupmenu returns the popupmenu of the started and not yet closed
// manager, or nil when there is none.
func CurrentPopupmenu() *popupmenu.PopupmenuStruct {
	if m := currentManager.Load(); m != nil {
		return m.Popupmenu()
	}
	return nil
}

func NewPopupmenuManager() *PopupmenuManagerStruct {
	return &PopupmenuManagerStruct{}
}

// Required implement Overlay interface
type PopupmenuManagerStruct struct {
	active bool
	// dispatchActive bool
	session     *popupmenu.Session
	overlayRect screen.Rect
}

func (pm *PopupmenuManagerStruct) Popupmenu() *popupmenu.PopupmenuStruct {
	if pm.session == nil {
		return nil
	}
	return pm.session.Popupmenu
}

func (pm *PopupmenuManagerStruct) Start(session *popupmenu.Session) {
	pm.session = session
	pm.active = true
	currentManager.Store(pm)

	overlay.OverlayManager().Add(pm)
	gecore.CancelManager().Register(pm)

	pm.Resize(pm.overlayRect)
	overlay.OverlayManager().Layout(screen.Get().Rect)
}

func (pm *PopupmenuManagerStruct) Close() {
	pm.session = nil
	pm.active = false
	currentManager.CompareAndSwap(pm, nil)

	overlay.OverlayManager().Remove(pm)
	gecore.CancelManager().Unregister(pm)

	overlay.OverlayManager().Layout(screen.Get().Rect)
}

func (pm *PopupmenuManagerStruct) Cancel() {
	pm.Close()
}

func (pm *PopupmenuManagerStruct) Priority() int {
	return 32 // arbitrary
}

func (pm *PopupmenuManagerStruct) Active(b bool) {
	pm.active = b
}

func (pm *PopupmenuManagerStruct) IsActive() bool {
	return pm.active
}

func (pm *PopupmenuManagerStruct) RequiredHeight() int {
	if !pm.active || pm.session == nil {
		return 0
	}
	return pm.session.Popupmenu.RequiredHeight()
}

func (pm *PopupmenuManagerStruct) Resize(overallRect screen.Rect) {
	pm.overlayRect = overallRect

	if !pm.active || pm.session == nil {
		return
	}

	pm.session.Popupmenu.Resize(overallRect)
	// overlay.OverlayManager().Layout(screen.Get().Rect) ///////////////no!
}

func (pm *PopupmenuManagerStruct) Draw(ctx context.Context) bool {
	if !pm.active || pm.session == nil {
		return false
	}
	pm.session.Popupmenu.Draw()
	return false
}

// SetItems replaces the items of the menu.
//
// The lists are built again after every key, and they put the best match of
// the filter first, so the selection is:
//
//   - kept when the items are the same as before (a key that did not change
//     the filter: a cursor key);
//   - kept at its place when the only change is that the selected row was
//     removed (Delete in the Mark list): the row that took its place is
//     selected;
//   - otherwise the first row (the filter changed: its best match).
func (pm *PopupmenuManagerStruct) SetItems(items []string) {
	if pm.session == nil {
		return
	}
	p := pm.session.Popupmenu
	index, _ := p.GetItem()
	old := p.Items()
	switch {
	case slices.Equal(old, items):
	case removedAt(old, items, index):
	default:
		index = 0
	}
	p.SetItems(items, index)
	// pm.session.Popupmenu.Resize(pm.overlayRect) ///////////
}

// removedAt tells whether items is old without its row i.
func removedAt(old, items []string, i int) bool {
	if i < 0 || i >= len(old) || len(items) != len(old)-1 {
		return false
	}
	return slices.Equal(old[:i], items[:i]) && slices.Equal(old[i+1:], items[i:])
}

// GetItem returns the selected item.
func (pm *PopupmenuManagerStruct) GetItem() (int, string) {
	if pm.session == nil {
		return -1, ""
	}
	return pm.session.Popupmenu.GetItem()
}

func (pm *PopupmenuManagerStruct) Dispatch(ev tcell.EventKey) keychord.KeyDispatchTransition {
	if !pm.active {
		return keychord.DispatchNotFound
	}

	_, res := pm.session.Popupmenu.DispatchKey(ev)
	return res
}

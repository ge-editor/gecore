package mode

import (
	"context"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/keychord"
)

// InputOverMinibuffer is implemented by modes that receive keys first even while the minibuffer is active.
type InputOverMinibuffer interface {
	OverMinibuffer() bool
}

// PassThrough lets a mode choose, per key, to "leave the mode on this key and
// have the key handled as if the mode were not there".
//
// When PassThrough(ev) returns true, the mode is left (Cancel) and ev is passed
// to the layer below (rootKey once no mode remains, then the leaf). When it
// returns false, ev is handled by the mode's own key definitions.
//
// If a mode instead left itself inside its own key definitions and re-sent the
// same key, that key would be recorded twice in a keyboard macro. This avoids that.
type PassThrough interface {
	PassThrough(ev tcell.EventKey) bool
}

// Mode is an editing mode with key definitions, drawing and a lifecycle.
//
// - Name()        : mode name shown in the UI
// - Keys()        : key definitions specific to this mode (keychord RootNode)
// - WillEnter()   : called just before entering the mode
// - WillExit()    : called just before leaving the mode
// - Draw()        : mode-specific drawing
// - CurrentMode() : returns the current Mode
type Mode interface {
	Name() string
	Keys() *keychord.RootNode

	WillEnter()
	WillExit()
	Draw(ctx context.Context)

	// CurrentMode returns the current Mode.
	CurrentMode() Mode
}

// Manager manages modes as a stack.
//
// - stack  : stack of the currently active modes (the last one is the top)
// - global : global key definitions that are always active
// - active : the RootNode that currently receives input
type Manager struct {
	stack  []*Mode
	global *keychord.RootNode
	active *keychord.RootNode
}

// NOTE: do not add something like the following to Mode
// type modeManagerArray []*Manager

// NewManager initializes a Manager.
//
// global holds the key definitions that are always active;
// they are used when the mode stack is empty.
func NewManager(global *keychord.RootNode) *Manager {
	m := &Manager{
		global: global,
		active: global,
	}
	return m
}

// ActiveKeys returns the key definitions currently in effect.
//
// The event loop always dispatches through this.
func (m *Manager) ActiveKeys() *keychord.RootNode {
	return m.active
}

// CurrentMode returns the currently active Mode.
// It returns nil if the stack is empty.
func (m *Manager) CurrentMode() Mode {
	if len(m.stack) == 0 {
		return nil
	}
	return *m.stack[len(m.stack)-1]
}

// Push enters a new mode.
//
// 1. Call WillExit() on the current top mode, if any
// 2. Push the new mode onto the stack
// 3. Call the new mode's WillEnter()
// 4. Switch input to the new mode's key definitions
func (m *Manager) Push(mode Mode) {
	// Suspend the current top mode
	if len(m.stack) > 0 {
		top := (*m.stack[len(m.stack)-1])
		top.WillExit()
	}

	// Push the new mode onto the stack
	m.stack = append(m.stack, &mode)

	// Start the new mode
	mode.WillEnter()
	m.active = mode.Keys()
}

// Pop leaves the current mode.
//
// 1. Call the current mode's WillExit()
// 2. Remove it from the stack
// 3. Resume the mode below it, if any
// 4. Otherwise return to the global key definitions
func (m *Manager) Pop() {
	if len(m.stack) == 0 {
		return
	}

	// Leave the current mode
	top := (*m.stack[len(m.stack)-1])
	top.WillExit()

	// Remove it from the stack
	m.stack = m.stack[:len(m.stack)-1]

	// Return to the mode below, or to the global keys
	if len(m.stack) > 0 {
		prev := (*m.stack[len(m.stack)-1])
		prev.WillEnter()
		m.active = prev.Keys()
	} else {
		m.active = m.global
	}
}

func (m *Manager) IsInMode() bool {
	return len(m.stack) > 0
}

func (m *Manager) Cancel() {
	// Reset any partially entered key sequence
	if m.active != nil {
		m.active.Reset()
	}

	// Pop if a mode is on the stack
	if len(m.stack) > 0 {
		m.Pop()
	}
}

func (m *Manager) CancelAll() {
	for len(m.stack) > 0 {
		m.Cancel()
	}
}

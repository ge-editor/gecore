// gecore/cancelable_manager.go
package gecore

import (
	"slices"
	"sort"
)

type Cancelable interface {
	Cancel()        // Ctrl-G
	IsActive() bool // whether it is currently a target for cancellation
	Priority() int  // lower values come first (0 is the highest priority)
}

type CancelManagerStruct struct {
	list []Cancelable
}

var cancelManager = &CancelManagerStruct{}

func CancelManager() *CancelManagerStruct {
	return cancelManager
}

// Register registers a manager as a Cancelable.
// Cancelable = manager
// Session = state
// Popupmenu / Editorleaf = components
// CancelManager is the single point that aggregates Cancel / Close / Dispatch.
func (m *CancelManagerStruct) Register(c Cancelable) {
	if c == nil {
		return
	}

	if slices.Contains(m.list, c) {
		return
	}

	m.list = append(m.list, c)
}

func (m *CancelManagerStruct) Unregister(c Cancelable) {
	for i, v := range m.list {
		if v == c {
			m.list = append(m.list[:i], m.list[i+1:]...)
			return
		}
	}
}

func (m *CancelManagerStruct) CancelAll() {
	// Sort by ascending Priority (cancel the lowest values first)
	sort.SliceStable(m.list, func(i, j int) bool {
		return m.list[i].Priority() < m.list[j].Priority()
	})

	// Collect only the elements to keep into a new slice
	newList := []Cancelable{}

	for _, it := range m.list {
		if it != nil && it.IsActive() {
			it.Cancel()
			// Deciding whether to keep it by Priority is another possible approach
			newList = append(newList, it) // keep it once it has been canceled
		}
	}

	// Do not empty m.list: it contains singletons
	m.list = newList
}

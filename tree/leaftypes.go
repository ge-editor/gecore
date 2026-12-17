package tree

import (
	"context"
	"fmt"
	"sort"

	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gelog"
)

var ECM *gecore.EventCancelManager

func init() {
	// The root is never canceled: the draws and the other events are
	// canceled by the managers ECM makes for them.
	ECM = gecore.NewEventCancelManager(context.Background())
}

var LeafTypes *LeafTypesStruct // User Views

func NewLeafTypes() *LeafTypesStruct {
	return &LeafTypesStruct{
		names: map[string]int{},
	}
}

type LeafTypeFactory func() LeafType

type leafTypeEntry struct {
	name     string
	priority int
	factory  LeafTypeFactory
	made     LeafType // made by factory the first time it is asked for
}

// leafType returns the LeafType of the entry at i. It is made once: a
// LeafType holds no state of a pane, and making one rotates the draw context
// (SetCtx), which a split or a minibuffer did each time.
func (vs *LeafTypesStruct) leafType(i int) LeafType {
	e := &vs.entries[i]
	if e.made == nil {
		e.made = e.factory()
	}
	return e.made
}

type LeafTypesStruct struct {
	entries []leafTypeEntry
	names   map[string]int
}

// Names returns the registered names, in priority order (the default
// leaf type first).
func (vs *LeafTypesStruct) Names() []string {
	names := make([]string, len(vs.entries))
	for i, e := range vs.entries {
		names[i] = e.name
	}
	return names
}

// Register LeafType with priority
// return false if name already exists
func (vs *LeafTypesStruct) Register(f LeafTypeFactory, priority int, specifyName ...string) error {
	var name string
	if len(specifyName) > 0 {
		name = specifyName[0]
	} else {
		name = f().Name()
	}

	// Check for duplicates
	if _, exists := vs.names[name]; exists {
		return fmt.Errorf("LeafType already registered: %s (%s)", name, f().RealName())
	}

	vs.entries = append(vs.entries, leafTypeEntry{
		name:     name,
		priority: priority,
		factory: func() LeafType {
			leaf := f()
			leaf.SetRegisteredName(name)
			leaf.SetCtx(&LeafContext{
				CancelManager: ECM,
			})
			return leaf
		},
	})

	// Sort by ascending priority
	sort.SliceStable(vs.entries, func(i, j int) bool {
		return vs.entries[i].priority < vs.entries[j].priority
	})

	// Rebuild the index
	vs.names = make(map[string]int, len(vs.entries))
	for i, e := range vs.entries {
		vs.names[e.name] = i
	}

	return nil
}

// Return LeafType by name
func (vs *LeafTypesStruct) GetLeafTypeByReginsterName(name string) (LeafType, bool) {
	idx, ok := vs.names[name]
	if !ok {
		gelog.Error("GetLeafTypeByReginsterName", "name", name)
		return nil, false
	}
	return vs.leafType(idx), true
}

// Return highest-priority LeafType as default
func (vs *LeafTypesStruct) GetDefaultLeafType() LeafType {
	if len(vs.entries) == 0 {
		return nil
	}
	return vs.leafType(0)
}

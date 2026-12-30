package tree

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"

	"github.com/ge-editor/gecore/screen"
)

// RootTreeStruct is one screen layout (a Tree of windows) that can be
// switched to. RootTrees (this package) is the single owner; a Workspace
// only keeps cross references (see RemoveRootTree).
type RootTreeStruct struct {
	Name string
	Root *Tree

	// Active is the active window of this RootTree. It is kept per
	// RootTree so that switching away and back restores the focus.
	Active *Tree

	// Owner is an opaque reference to the owning Workspace. tree does not
	// import the workspace package.
	Owner any

	// lastLeaf is, for the name of a leaf type, the leaf of that type that
	// had the focus last. See LastTree.
	lastLeaf map[string]Leaf
}

// leafTypeName is the registered name of the type of l, or "".
func leafTypeName(l Leaf) string {
	if l == nil || l.LeafType() == nil {
		return ""
	}
	return l.LeafType().Name()
}

// noteFocus keeps l as the leaf of its type that had the focus last. A leaf
// that is not shown in rt (it was just closed) is not kept.
func (rt *RootTreeStruct) noteFocus(l Leaf) {
	name := leafTypeName(l)
	if name == "" || rt.Root.treeOfLeaf(l) == nil {
		return
	}
	if rt.lastLeaf == nil {
		rt.lastLeaf = map[string]Leaf{}
	}
	rt.lastLeaf[name] = l
}

// pruneFocus forgets the leaves that are no longer shown in rt, which would
// be kept alive otherwise.
func (rt *RootTreeStruct) pruneFocus() {
	for name, l := range rt.lastLeaf {
		if rt.Root.treeOfLeaf(l) == nil {
			delete(rt.lastLeaf, name)
		}
	}
}

// LastTree returns the pane of rt that shows the leaf of the type name (its
// registered name) that has the focus, or had it last, however the focus left
// it. When that is not known (it was closed, or none had the focus yet) it is
// the first pane that shows a leaf of the type, and nil when there is none.
func (rt *RootTreeStruct) LastTree(name string) *Tree {
	if rt == nil || rt.Root == nil {
		return nil
	}
	if rt.Active != nil && leafTypeName(rt.Active.GetLeaf()) == name {
		return rt.Active
	}
	if l := rt.lastLeaf[name]; l != nil {
		if tr := rt.Root.treeOfLeaf(l); tr != nil {
			return tr
		}
	}
	var first *Tree
	rt.Root.Traverse(func(tr *Tree) {
		if first == nil && leafTypeName(tr.GetLeaf()) == name {
			first = tr
		}
	})
	return first
}

// RootTrees holds every RootTree, shown or not.
// Mutate and iterate it from the main (UI) goroutine only. The draw
// goroutine must use CurrentRootOverlay / CurrentRootTree instead.
var RootTrees []*RootTreeStruct

// currentRoot is the RootTree being displayed. It is atomic because the
// draw goroutine reads it while the main goroutine may switch it.
var currentRoot atomic.Pointer[RootTreeStruct]

// CurrentRootTree returns the RootTree being displayed (nil before init).
func CurrentRootTree() *RootTreeStruct {
	return currentRoot.Load()
}

// AddRootTree registers rt. Registering the same rt twice is a no-op.
func AddRootTree(rt *RootTreeStruct) {
	if rt == nil || slices.Contains(RootTrees, rt) {
		return
	}
	RootTrees = append(RootTrees, rt)
}

// RemoveRootTree unregisters rt and calls WillClose on its leaves.
// The current RootTree cannot be removed: SwitchRootTree to another one
// first. The caller (Workspace.Close) also drops its own reference.
func RemoveRootTree(rt *RootTreeStruct) error {
	i := slices.Index(RootTrees, rt)
	if i < 0 {
		return errors.New("tree: root tree is not registered")
	}
	if currentRoot.Load() == rt {
		return errors.New("tree: cannot remove the current root tree; switch first")
	}
	if rt.Root != nil {
		rt.Root.ForEachLeaf(func(l Leaf) bool {
			if l != nil {
				l.WillClose()
			}
			return true
		})
	}
	RootTrees = slices.Delete(RootTrees, i, i+1)
	rt.Active = nil
	rt.lastLeaf = nil
	return nil
}

// SwitchRootTree makes rt the displayed RootTree.
//
// It does not lay out the screen. The caller must then call
// overlay.OverlayManager().Layout(screen.Get().Rect) (and request a draw)
// so that the leaves of rt are resized.
func SwitchRootTree(rt *RootTreeStruct) error {
	if rt == nil || rt.Root == nil {
		return errors.New("tree: invalid root tree")
	}
	if !slices.Contains(RootTrees, rt) {
		return errors.New("tree: root tree is not registered")
	}
	old := currentRoot.Load()
	if old == rt {
		return nil
	}

	if old != nil && old.Active != nil {
		if l := old.Active.GetLeaf(); l != nil {
			l.Active(false)
		}
	}
	if rt.Active == nil {
		rt.Active = rt.Root.firstLeafNode()
	}
	currentRoot.Store(rt)
	if l := rt.Active.GetLeaf(); l != nil {
		l.Active(true)
	}

	// Window swap helpers refer to *Tree of the previous RootTree.
	tree1, tree2 = nil, nil
	return nil
}

// ForEachLeafAll calls fn for every leaf of every RootTree, including
// the ones that are not displayed. Use it instead of
// GetRootTree().ForEachLeaf wherever state shared through an EditBuffer
// (cursor, boundary cache, marks) must be kept in sync.
// fn must not add or remove RootTrees. The walk stops when fn returns false.
func ForEachLeafAll(fn func(Leaf) bool) {
	for _, rt := range RootTrees {
		if rt.Root != nil && !rt.Root.ForEachLeaf(fn) {
			return
		}
	}
}

// CurrentRootOverlay implements overlay.Overlay and always delegates to the
// RootTree being displayed, so that overlay.SetTree does not have to be
// called again when the RootTree is switched.
type CurrentRootOverlay struct{}

func (CurrentRootOverlay) RequiredHeight() int { return -1 }
func (CurrentRootOverlay) IsActive() bool      { return true }

func (CurrentRootOverlay) Resize(rect screen.Rect) {
	if rt := currentRoot.Load(); rt != nil && rt.Root != nil {
		rt.Root.Resize(rect)
	}
}

func (CurrentRootOverlay) Draw(ctx context.Context) bool {
	if rt := currentRoot.Load(); rt != nil && rt.Root != nil {
		return rt.Root.Draw(ctx)
	}
	return false
}

// RootTreeOfLeaf returns the RootTree, displayed or not, that has a pane
// showing leaf, or nil when no RootTree has (the leaf is closed).
// Its Owner is the workspace the leaf belongs to.
func RootTreeOfLeaf(leaf Leaf) *RootTreeStruct {
	if leaf == nil {
		return nil
	}
	for _, rt := range RootTrees {
		if rt.Root != nil && rt.Root.treeOfLeaf(leaf) != nil {
			return rt
		}
	}
	return nil
}

// TreeOfLeaf returns the pane of the displayed RootTree that shows leaf, or
// nil when no pane of it does (the leaf is closed, or in a RootTree
// that is not displayed).
func TreeOfLeaf(leaf Leaf) *Tree {
	rt := currentRoot.Load()
	if rt == nil || rt.Root == nil || leaf == nil {
		return nil
	}
	return rt.Root.treeOfLeaf(leaf)
}

// treeOfLeaf is nil-safe: while a pane is split, the tree has a node whose
// left is set and whose right is not yet (the new leaf is being made, and a
// leaf may look for its RootTree then).
func (tr *Tree) treeOfLeaf(leaf Leaf) *Tree {
	if tr == nil {
		return nil
	}
	switch {
	case tr.left != nil:
		if t := tr.left.treeOfLeaf(leaf); t != nil {
			return t
		}
		return tr.right.treeOfLeaf(leaf)
	case tr.top != nil:
		if t := tr.top.treeOfLeaf(leaf); t != nil {
			return t
		}
		return tr.bottom.treeOfLeaf(leaf)
	}
	if tr.leaf == leaf {
		return tr
	}
	return nil
}

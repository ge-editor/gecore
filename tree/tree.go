package tree

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/ge-editor/gecore/screen"
)

// RootTrees in roottrees.go owns the RootTree.
// The following are compatibility accessors for the RootTree currently displayed.
func GetRootTree() *Tree {
	rt := currentRoot.Load()
	if rt == nil {
		return nil
	}
	return rt.Root
}

// SetRootTree sets the Root of the current RootTreeStruct.
// If none exists yet, a "default" RootTreeStruct is created, registered
// in RootTrees and made current.
func SetRootTree(tr *Tree) {
	rt := currentRoot.Load()
	if rt == nil {
		rt = &RootTreeStruct{Name: "default"}
		AddRootTree(rt)
		currentRoot.Store(rt)
	}
	rt.Root = tr
}

// SetActiveTree sets the active Tree of the current RootTreeStruct.
//
// Exactly one leaf of the RootTree ends up with Active(true). Every other
// leaf is deactivated by walking the tree instead of trusting rt.Active:
// the split operations (SplitHorizontally, InsertRight, ...) turn the
// previously active node into a split node (its leaf is moved into a child
// and tr.leaf becomes nil) before calling this function, so rt.Active.GetLeaf()
// is already nil there and the old leaf would otherwise stay active. Two
// active leaves make the cursor (drawn by whichever active leaf is drawn
// last) disagree with the window that receives keys.
//
// Both the leaf that loses the focus and the one that gets it are noted for
// LastTree: SelectLeaf and SwitchRootTree make a leaf the active one without
// this function, so it may not have been noted when it got the focus.
func SetActiveTree(tr *Tree) {
	rt := currentRoot.Load()
	if rt == nil || tr == nil {
		return
	}
	next := tr.GetLeaf()

	if rt.Active != nil && rt.Active != tr {
		if l := rt.Active.GetLeaf(); l != nil && l != next {
			l.Active(false)
			rt.noteFocus(l)
		}
	}
	if rt.Root != nil {
		rt.Root.ForEachLeaf(func(l Leaf) bool {
			if l != nil && l != next {
				l.Active(false)
			}
			return true
		})
	}

	rt.Active = tr
	if next != nil {
		next.Active(true)
		rt.noteFocus(next)
	}
	rt.pruneFocus()
}

func GetActiveTree() *Tree {
	rt := currentRoot.Load()
	if rt == nil {
		return nil
	}
	return rt.Active
}

// Create a new Tree and assign view
func NewRootTree(lt LeafType) *Tree {
	return &Tree{
		parent: nil,
		leaf:   lt.NewLeaf(),
	}
}

// Required implement Overlay interface
type Tree struct {
	// At the same time only one of these groups can be valid:
	// 1) 'left', 'right' and 'split'
	// 2) 'top', 'bottom' and 'split'
	// 3) 'leaf'
	parent *Tree

	left  *Tree
	right *Tree

	top    *Tree
	bottom *Tree

	split float32
	// split saved before maximizing (valid only while splitSaved is true)
	savedSplit float32
	splitSaved bool
	// restoreActive is populated from a saved LayoutNode.Active marker.
	restoreActive bool

	screen.Rect

	leaf Leaf
}

func (tr *Tree) Parent() *Tree {
	return tr.parent
}

func (tr *Tree) GetLeaf() Leaf {
	return tr.leaf
}

// SelectLeaf shows a new leaf of the registered type name in this pane,
// created with its LeafType's NewLeaf.
//
// The leaf that was shown is closed (WillClose, and Close when it has one),
// like a pane that is deleted: it must release what it registered elsewhere
// (an Editorleaf unsubscribes from its buffer), or it would stay alive, and
// keep reacting to the edits of its buffer, for as long as ge runs. Its state
// is not kept: selecting its type again makes a new one. The buffers of an
// Editorleaf stay open (they belong to BufferSets).
func (tr *Tree) SelectLeaf(name string) error {
	if tr == nil || tr.leaf == nil {
		return errors.New("tree: not a leaf pane")
	}
	cur := tr.leaf
	if cur.LeafType() != nil && cur.LeafType().Name() == name {
		return nil
	}

	var next Leaf
	if LeafTypes == nil {
		return errors.New("tree: leaf types are not initialized")
	}
	lt, ok := LeafTypes.GetLeafTypeByReginsterName(name)
	if !ok {
		return fmt.Errorf("tree: unknown leaf type %q", name)
	}
	next = lt.NewLeaf()

	isActive := tr == GetActiveTree()

	cur.Active(false)
	tr.leaf = next
	cleanupAfterCloseLeaf(cur)
	if isActive {
		next.Active(true)
	}

	tr.Resize(tr.Rect)
	next.Resume()
	return nil
}

func (tr *Tree) Draw(ctx context.Context) bool {
	if tr.left != nil {
		if tr.left.Draw(ctx) {
			return true
		}
		return tr.right.Draw(ctx)
	} else if tr.top != nil {
		if tr.top.Draw(ctx) {
			return true
		}
		return tr.bottom.Draw(ctx)
	} else {
		return tr.leaf.Draw(ctx)
	}
}

func (tr *Tree) ForEachLeaf(fn func(Leaf) bool) bool {
	if tr.left != nil {
		if !tr.left.ForEachLeaf(fn) {
			return false
		}
		return tr.right.ForEachLeaf(fn)
	} else if tr.top != nil {
		if !tr.top.ForEachLeaf(fn) {
			return false
		}
		return tr.bottom.ForEachLeaf(fn)
	}

	return fn(tr.leaf)
}

// RequiredHeight is meaningless for a tree: it uses all the height the overlays leave.
func (tr *Tree) RequiredHeight() int {
	return -1
}

// or error
func (tr *Tree) Resize(rect screen.Rect) {
	tr.Rect = rect

	if tr.left != nil {
		// horizontal split, use 'w'
		w := rect.Width
		lw := int(float32(w) * tr.split)
		rw := w - lw
		tr.left.Resize(screen.Rect{X: rect.X, Y: rect.Y, Width: lw, Height: rect.Height})
		tr.right.Resize(screen.Rect{X: rect.X + lw /* + 1 */, Y: rect.Y, Width: rw, Height: rect.Height})
	} else if tr.top != nil {
		// vertical split, use 'h', no need to reserve one line for
		// splitter, because splitters are part of the buffer's output
		// (their modelines act like a splitter)
		h := rect.Height
		th := int(float32(h) * tr.split)
		bh := h - th
		tr.top.Resize(screen.Rect{X: rect.X, Y: rect.Y, Width: rect.Width, Height: th})
		tr.bottom.Resize(screen.Rect{X: rect.X, Y: rect.Y + th, Width: rect.Width, Height: bh})
	} else {
		tr.leaf.Resize( /* s.Width, s.Height, */ rect)
	}
}

// Return the Leaf for the new Tree created by split screen
func (tr *Tree) newLeaf(direction string) Leaf {
	current := tr.GetLeaf().LeafType()
	v, ok := LeafTypes.GetLeafTypeByReginsterName(current.Name())
	if !ok {
		// Not registered (a leaf made outside LeafTypes): the leaf's own
		// type makes the new one, rather than a nil LeafType panicking.
		v = current
	}
	return v.NewSiblingLeaf(direction, tr.GetLeaf()) // New Leaf
}

// Split Tree. Set new Active Tree to active.
func (tr *Tree) SplitVertically() {
	tr.top = &Tree{
		parent: tr,
		leaf:   tr.leaf,
	}
	tr.bottom = &Tree{
		parent: tr,
		leaf:   tr.newLeaf("bottom"),
	}
	tr.split = 0.5
	tr.leaf = nil

	SetActiveTree(tr.top)
	tr.Resize(tr.Rect)
}

// Split Tree. Set new Active Tree to active.
func (tr *Tree) SplitHorizontally() {
	tr.left = &Tree{
		parent: tr,
		leaf:   tr.leaf,
	}
	tr.right = &Tree{
		parent: tr,
		leaf:   tr.newLeaf("right"),
	}
	tr.split = 0.5
	tr.leaf = nil

	SetActiveTree(tr.left)
	tr.Resize(tr.Rect)
}

func (tr *Tree) InsertTop(target *Tree) (*Tree, *Tree) {
	if target == nil {
		return nil, nil
	}

	// Move target's current contents to the new bottom.
	bottom := &Tree{
		parent: target,
		left:   target.left,
		right:  target.right,
		top:    target.top,
		bottom: target.bottom,
		split:  target.split,
		leaf:   target.leaf,
		Rect:   target.Rect,
	}

	if bottom.left != nil {
		bottom.left.parent = bottom
		bottom.right.parent = bottom
	} else if bottom.top != nil {
		bottom.top.parent = bottom
		bottom.bottom.parent = bottom
	}

	// Turn target itself into the new vertical split node.
	target.left = nil
	target.right = nil
	target.top = &Tree{
		parent: target,
		leaf:   tr.newLeaf("top"),
	}
	target.bottom = bottom
	target.leaf = nil
	target.split = 0.5

	SetActiveTree(target.top)
	target.Resize(target.Rect)

	return target.top, target.bottom
}

func (tr *Tree) InsertBottom(target *Tree) (*Tree, *Tree) {
	if target == nil {
		return nil, nil
	}

	// Move target's current contents to the new top.
	top := &Tree{
		parent: target,
		left:   target.left,
		right:  target.right,
		top:    target.top,
		bottom: target.bottom,
		split:  target.split,
		leaf:   target.leaf,
		Rect:   target.Rect,
	}

	if top.left != nil {
		top.left.parent = top
		top.right.parent = top
	} else if top.top != nil {
		top.top.parent = top
		top.bottom.parent = top
	}

	// Turn target itself into the new vertical split node.
	target.left = nil
	target.right = nil
	target.top = top
	target.bottom = &Tree{
		parent: target,
		leaf:   tr.newLeaf("bottom"),
	}
	target.leaf = nil
	target.split = 0.5

	SetActiveTree(target.bottom)
	target.Resize(target.Rect)

	return target.top, target.bottom
}

func (tr *Tree) InsertRight(target *Tree) (*Tree, *Tree) {
	if target == nil {
		return nil, nil
	}

	// Move target's current contents to the new left.
	left := &Tree{
		parent: target,
		left:   target.left,
		right:  target.right,
		top:    target.top,
		bottom: target.bottom,
		split:  target.split,
		leaf:   target.leaf,
		Rect:   target.Rect,
	}

	if left.left != nil {
		left.left.parent = left
		left.right.parent = left
	} else if left.top != nil {
		left.top.parent = left
		left.bottom.parent = left
	}

	// Turn target itself into the new horizontal split node.
	target.left = left
	target.right = &Tree{
		parent: target,
		leaf:   tr.newLeaf("right"),
	}
	target.top = nil
	target.bottom = nil
	target.leaf = nil
	target.split = 0.5

	SetActiveTree(target.right)
	target.Resize(target.Rect)

	return target.left, target.right
}

func (tr *Tree) InsertLeft(target *Tree) (*Tree, *Tree) {
	if target == nil {
		return nil, nil
	}

	// Move target's current contents to the new right.
	right := &Tree{
		parent: target,
		left:   target.left,
		right:  target.right,
		top:    target.top,
		bottom: target.bottom,
		split:  target.split,
		leaf:   target.leaf,
		Rect:   target.Rect,
	}

	if right.left != nil {
		right.left.parent = right
		right.right.parent = right
	} else if right.top != nil {
		right.top.parent = right
		right.bottom.parent = right
	}

	// Turn target itself into the new horizontal split node.
	target.left = &Tree{
		parent: target,
		leaf:   tr.newLeaf("left"),
	}
	target.right = right
	target.top = nil
	target.bottom = nil
	target.leaf = nil
	target.split = 0.5

	SetActiveTree(target.left)
	target.Resize(target.Rect)

	return target.left, target.right
}

// Minimum number of cells left to the squeezed side when maximizing
const minOtherCells = 1

// maximize-active-window
// MaximizeActive moves the split ratios on the path from the active leaf to the
// root toward ratio (e.g. 0.99) and minimizes the other leaves. The original
// splits are saved only on the first call.
func (tr *Tree) MaximizeActive(ratio float32) {
	active := GetActiveTree()
	if active == nil || active.parent == nil { // nothing to do for a single view
		return
	}
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}

	child := active
	for p := child.parent; p != nil; child, p = p, p.parent {
		// Keep the first (original) split even when called repeatedly
		if !p.splitSaved {
			p.savedSplit = p.split
			p.splitSaved = true
		}

		// Leave at least minOtherCells on the other side (avoid zero-size leaves)
		size := p.Rect.Height
		if p.left != nil {
			size = p.Rect.Width
		}
		r := ratio
		if size > 0 {
			if limit := 1 - float32(minOtherCells)/float32(size); r > limit {
				r = limit
			}
		}

		// split is the left/top fraction, so invert it when active is on the right/bottom side
		if child == p.right || child == p.bottom {
			r = 1 - r
		}
		p.split = r
	}

	GetRootTree().Resize(screen.Get().RootRect())
}

// restore-window-sizes
// RestoreSplits restores the splits saved by MaximizeActive on all nodes.
func (tr *Tree) RestoreSplits() {
	root := GetRootTree()
	if root == nil {
		return
	}
	root.restoreSplits()
	root.Resize(screen.Get().RootRect())
}

func (tr *Tree) restoreSplits() {
	if tr.splitSaved {
		tr.split = tr.savedSplit
		tr.splitSaved = false
	}
	if tr.left != nil {
		tr.left.restoreSplits()
		tr.right.restoreSplits()
	} else if tr.top != nil {
		tr.top.restoreSplits()
		tr.bottom.restoreSplits()
	}
}

// IsMaximized reports whether a window is maximized.
func (tr *Tree) IsMaximized() bool {
	maximized := false
	var walk func(*Tree)
	walk = func(t *Tree) {
		if t.splitSaved {
			maximized = true
			return
		}
		if t.left != nil {
			walk(t.left)
			walk(t.right)
		} else if t.top != nil {
			walk(t.top)
			walk(t.bottom)
		}
	}
	walk(GetRootTree())
	return maximized
}

// ToggleMaximizeActive restores if maximized, and maximizes otherwise.
func (tr *Tree) ToggleMaximizeActive(ratio float32) {
	if tr.IsMaximized() {
		tr.RestoreSplits()
	} else {
		tr.MaximizeActive(ratio)
	}
}

var tree1, tree2 *Tree

func (tr *Tree) SwitchSplitDirection() {
	if tr.parent.top != nil {
		if tr.parent.top == tree1 && tr.parent.bottom == tree2 {
			tr.parent.left = tr.parent.bottom
			tr.parent.right = tr.parent.top
		} else {
			tr.parent.left = tr.parent.top
			tr.parent.right = tr.parent.bottom
		}
		tr.parent.top = nil
		tr.parent.bottom = nil

		tree1 = tr.parent.left
		tree2 = tr.parent.right
	} else if tr.parent.left != nil {
		tr.parent.top = tr.parent.left
		tr.parent.bottom = tr.parent.right
		tr.parent.left = nil
		tr.parent.right = nil
	}

	tr.parent.Resize(tr.parent.Rect)
}

// This method recursively traverses the tree and applies a callback function cb to each node it visits.
func (tr *Tree) Traverse(cb func(*Tree)) {
	if tr.left != nil {
		tr.left.Traverse(cb)
		tr.right.Traverse(cb)
	} else if tr.top != nil {
		tr.top.Traverse(cb)
		tr.bottom.Traverse(cb)
	} else {
		cb(tr)
	}
}

func (tr *Tree) NearestVSplit() *Tree {
	tr = tr.parent
	for tr != nil {
		if tr.top != nil {
			return tr
		}
		tr = tr.parent
	}
	return nil
}

func (tr *Tree) NearestHSplit() *Tree {
	tr = tr.parent
	for tr != nil {
		if tr.left != nil {
			return tr
		}
		tr = tr.parent
	}
	return nil
}

// StepResizeWindow makes the window tr larger by n steps (smaller if n is
// negative), like enlarge-window / shrink-window of Emacs: horizontal is the
// width, otherwise the height. The nearest split of that direction above tr
// is moved, to the side that grows tr whichever side of the split tr is on.
// Nothing happens when there is no such split.
func (tr *Tree) StepResizeWindow(horizontal bool, n int) {
	child := tr
	for p := child.parent; p != nil; child, p = p, p.parent {
		switch {
		case horizontal && p.left != nil:
			if child != p.left {
				n = -n // tr is the right one: its edge is moved to the left
			}
			p.StepResize(n)
			return
		case !horizontal && p.top != nil:
			if child != p.top {
				n = -n // tr is the bottom one: its edge is moved up
			}
			p.StepResize(n)
			return
		}
	}
}

func (tr *Tree) oneStep() float32 {
	if tr.top != nil {
		return 1.0 / float32(tr.Height)
	} else if tr.left != nil {
		return 1.0 / float32(tr.Width-1)
	}
	return 0.0
}

func (tr *Tree) normalizeSplit() {
	var off int
	if tr.top != nil {
		off = int(float32(tr.Height) * tr.split)
	} else {
		off = int(float32(tr.Width-1) * tr.split)
	}
	tr.split = float32(off) * tr.oneStep()
}

func (tr *Tree) StepResize(n int) {
	if tr.Width <= 1 || tr.Height <= 0 {
		// avoid division by zero, result is really bad
		return
	}

	one := tr.oneStep()
	tr.normalizeSplit()
	tr.split += one*float32(n) + (one * 0.5)
	if tr.split > 1.0 {
		tr.split = 1.0
	}
	if tr.split < 0.0 {
		tr.split = 0.0
	}
	tr.Resize(tr.Rect)
}

// Find subling Tree
func (tr *Tree) Sibling() *Tree {
	if tr.parent == nil {
		return nil
	}
	switch {
	case tr == tr.parent.left:
		return tr.parent.right
	case tr == tr.parent.right:
		return tr.parent.left
	case tr == tr.parent.top:
		return tr.parent.bottom
	case tr == tr.parent.bottom:
		return tr.parent.top
	}
	panic("sibling unreachable")
}

func (tr *Tree) firstLeafNode() *Tree {
	if tr.left != nil {
		return tr.left.firstLeafNode()
	} else if tr.top != nil {
		return tr.top.firstLeafNode()
	} else if tr.leaf != nil {
		return tr
	}
	panic("unreachable")
}

// delete-window
// C-x 0
func (tr *Tree) DeleteWindow() {
	if deleteActiveWindow() {
		GetRootTree().Resize(screen.Get().RootRect())
	}
}

// deleteActiveWindow does the work of DeleteWindow without the final
// re-layout (which needs the terminal screen). It reports whether the tree
// was changed: the only window is not deleted.
func deleteActiveWindow() bool {
	active := GetActiveTree()
	if active == nil || active.parent == nil { // Root Tree
		return false
	}

	// The leaf being removed must release what it registered elsewhere
	// (e.g. Editorleaf unsubscribes from its buffer's syntax Worker).
	if l := active.GetLeaf(); l != nil {
		l.WillClose()
	}

	// The sibling takes the place of the parent, with its own split ratio
	// when it is a split.
	parent := active.parent
	parent.replaceWith(active.Sibling())
	SetActiveTree(parent.firstLeafNode())
	return true
}

// replaceWith makes tr take over the contents of sib (its child).
// The children of sib are re-parented to tr. Without this their parent
// would keep pointing at the discarded sib node, and later operations that
// walk or edit through parent (DeleteWindow, Sibling, SwitchSplitDirection,
// nextInCycle) would work on a node that is no longer in the tree.
func (tr *Tree) replaceWith(sib *Tree) {
	tr.left = sib.left
	tr.right = sib.right
	tr.top = sib.top
	tr.bottom = sib.bottom
	tr.split = sib.split
	tr.savedSplit = sib.savedSplit
	tr.splitSaved = sib.splitSaved
	tr.leaf = sib.leaf

	if tr.left != nil {
		tr.left.parent = tr
		tr.right.parent = tr
	} else if tr.top != nil {
		tr.top.parent = tr
		tr.bottom.parent = tr
	}
}

// removeLeaf removes target from the tree and promotes its sibling to the parent.
// The root pointer is kept.
func (tr *Tree) removeLeaf(target Leaf) {
	if tr == nil || tr.leaf != nil {
		return
	}

	if tr.left != nil { // left/right split
		if tr.left.leaf == target {
			tr.replaceWith(tr.right) // remove left → promote right
			return
		}
		if tr.right.leaf == target {
			tr.replaceWith(tr.left) // remove right → promote left
			return
		}
		tr.left.removeLeaf(target)
		tr.right.removeLeaf(target)
		return
	}

	if tr.top != nil { // top/bottom split
		if tr.top.leaf == target {
			tr.replaceWith(tr.bottom) // remove top → promote bottom
			return
		}
		if tr.bottom.leaf == target {
			tr.replaceWith(tr.top) // remove bottom → promote top
			return
		}
		tr.top.removeLeaf(target)
		tr.bottom.removeLeaf(target)
	}
}

// findTreeForLeaf returns the Tree node that holds the given leaf.
func (tr *Tree) findTreeForLeaf(target Leaf) *Tree {
	if tr == nil {
		return nil
	}
	if tr.leaf == target {
		return tr
	}
	if tr.left != nil {
		if t := tr.left.findTreeForLeaf(target); t != nil {
			return t
		}
		return tr.right.findTreeForLeaf(target)
	}
	if tr.top != nil {
		if t := tr.top.findTreeForLeaf(target); t != nil {
			return t
		}
		return tr.bottom.findTreeForLeaf(target)
	}
	return nil
}

// DeleteOtherWindows is delete-other-windows (C-x 1): it closes the leaves
// other than the active one.
//
// targets and excludes are leaf type names (LeafType().Name()). When targets
// is not empty, only leaves of those types are closed; leaves of the types in
// excludes are never closed. The leaves that are not closed stay in the
// layout, so with targets or excludes more than one leaf can remain.
func (tr *Tree) DeleteOtherWindows(targets, excludes []string) {
	if !deleteOtherWindows(targets, excludes) {
		return
	}
	GetRootTree().Resize(screen.Get().RootRect())
}

// deleteOtherWindows does the work of DeleteOtherWindows without the final
// re-layout (which needs the terminal screen). It reports whether the tree
// was changed.
func deleteOtherWindows(targets, excludes []string) bool {
	active := GetActiveTree()
	root := GetRootTree()
	if active == nil || root == nil {
		return false
	}
	// Nothing to do if there is already a single leaf
	if root.leaf != nil {
		return false
	}

	keep := active.leaf
	if keep == nil {
		return false
	}

	contains := func(list []string, target string) bool {
		for _, v := range list {
			if v == target {
				return true
			}
		}
		return false
	}

	// 1. Collect the leaves to close first (do not modify the tree while walking it)
	var toClose []Leaf
	root.ForEachLeaf(func(l Leaf) bool {
		if l == keep {
			return true
		}
		name := ""
		if lt := l.LeafType(); lt != nil {
			name = lt.Name()
		}

		// If targets are given, do not close leaves that are not among them
		if len(targets) > 0 && !contains(targets, name) {
			return true
		}
		// Do not close leaves listed in excludes
		if len(excludes) > 0 && contains(excludes, name) {
			return true
		}

		toClose = append(toClose, l)
		return true
	})

	// 2. Remove the collected leaves one by one (release resources + restructure the tree)
	for _, l := range toClose {
		cleanupAfterCloseLeaf(l)
		root.removeLeaf(l)
	}

	// 3. Find the node holding keep and make it active
	//    (the original active node may have disappeared through promotion)
	if at := root.findTreeForLeaf(keep); at != nil {
		SetActiveTree(at)
	} else {
		// Just in case
		SetActiveTree(root)
	}

	return true
}

// cleanupAfterCloseLeaf is implemented only for leaves that need cleanup when discarded.
func cleanupAfterCloseLeaf(l Leaf) {
	if l == nil {
		return
	}
	l.WillClose()
	if c, ok := l.(interface{ Close() }); ok {
		c.Close()
	}
}

func (tr *Tree) NextInCycle() {
	next := GetActiveTree().nextInCycle()
	if next != nil && next.leaf != nil {
		SetActiveTree(next)
	}
}

// nextInCycle returns the next view
// after v, eventually cycling
// through all views.
func (tr *Tree) nextInCycle() *Tree {
	root := tr
	for root.parent != nil {
		root = root.parent
	}

	var nodes []*Tree
	root.Traverse(func(w *Tree) {
		nodes = append(nodes, w)
	})
	if len(nodes) == 0 {
		return nil
	}

	// If tr is not in the tree (index -1), start from the first leaf
	// rather than silently treating tr as the first one.
	idx := slices.Index(nodes, tr)
	return nodes[(idx+1)%len(nodes)]
}

// Implement overlay
func (tr *Tree) IsActive() bool {
	return true
}

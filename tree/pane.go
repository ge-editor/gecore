package tree

// A host can take a pane out of the layout and put it back later, with its
// leaf as it was (a pane that is shown and hidden). DeleteWindow and
// SelectLeaf close the leaf, and the Insert functions make a new one.

// InsertLeafBottom shows leaf in a new pane below target, which may be a
// split (the root: a pane below all the others). ratio is the part of the
// height that target keeps. The new pane becomes the active one.
func InsertLeafBottom(target *Tree, leaf Leaf, ratio float32) *Tree {
	return insertLeaf(target, leaf, ratio, PlaceBottom)
}

// InsertLeafRight is InsertLeafBottom at the right of target.
func InsertLeafRight(target *Tree, leaf Leaf, ratio float32) *Tree {
	return insertLeaf(target, leaf, ratio, PlaceRight)
}

// Place is the side of a pane, or of a split, at which a new pane is made.
type Place int

const (
	PlaceTop Place = iota
	PlaceRight
	PlaceBottom
	PlaceLeft
)

// horizontal reports whether the new pane is beside the target, so that its
// size is a width.
func (p Place) horizontal() bool { return p == PlaceLeft || p == PlaceRight }

// InsertLeafAt shows leaf in a new pane at the place side of target, which
// may be a split (the root: a pane beside all the others). size is in cells:
// the width of the new pane at the left or the right, its height at the top or
// the bottom. It is at most half of target. The new pane becomes the active
// one.
func InsertLeafAt(target *Tree, leaf Leaf, place Place, size int) *Tree {
	if target == nil {
		return nil
	}
	total := target.Height
	if place.horizontal() {
		total = target.Width
	}
	split := float32(0.5)
	if total >= 2 {
		first := max(1, min(size, total/2))
		if place == PlaceRight || place == PlaceBottom {
			first = total - first
		}
		// Half a cell more: Resize cuts off the fraction.
		split = (float32(first) + 0.5) / float32(total)
	}
	return insertLeaf(target, leaf, split, place)
}

// insertLeaf makes the pane of leaf at the place side of target. ratio is the
// part of the left or top side, as Tree.split is.
func insertLeaf(target *Tree, leaf Leaf, ratio float32, place Place) *Tree {
	if target == nil || leaf == nil {
		return nil
	}
	if ratio <= 0 || ratio >= 1 {
		ratio = 0.5
	}

	// target becomes the new split; what it was moves into old.
	old := &Tree{parent: target, Rect: target.Rect, restoreActive: target.restoreActive}
	old.replaceWith(target)
	pane := &Tree{parent: target, leaf: leaf}

	target.leaf = nil
	target.left, target.right, target.top, target.bottom = nil, nil, nil, nil
	target.split, target.savedSplit, target.splitSaved = ratio, 0, false
	target.restoreActive = false
	switch place {
	case PlaceTop:
		target.top, target.bottom = pane, old
	case PlaceRight:
		target.left, target.right = old, pane
	case PlaceBottom:
		target.top, target.bottom = old, pane
	case PlaceLeft:
		target.left, target.right = pane, old
	}

	SetActiveTree(pane)
	target.Resize(target.Rect)
	return pane
}

// DetachLeaf takes the pane of leaf out of the RootTree that is displayed.
// The leaf is not closed: it belongs to the caller now, which shows it again
// (InsertLeafBottom) or closes it (WillClose). The pane next to it gets its
// room; when leaf was the active one, the first pane becomes active.
//
// It returns false when leaf is not displayed, or is the only pane.
func DetachLeaf(leaf Leaf) bool {
	tr := TreeOfLeaf(leaf)
	if tr == nil || tr.parent == nil {
		return false
	}
	rt := CurrentRootTree()
	parent, sib := tr.parent, tr.Sibling()
	wasActive, sibActive := rt.Active == tr, rt.Active == sib

	parent.replaceWith(sib)
	leaf.Active(false)
	switch {
	case wasActive:
		SetActiveTree(parent.firstLeafNode())
	case sibActive:
		SetActiveTree(parent) // sib is no longer in the tree
	}
	parent.Resize(parent.Rect)
	return true
}

package tree

import (
	"testing"

	"github.com/ge-editor/gecore/screen"
)

// A leaf that is put below a layout and taken out again leaves the layout as
// it was: the splits, the sizes and the parents.
func TestInsertAndDetachLeaf(t *testing.T) {
	setupFakeTree(t)
	root := GetRootTree()
	root.Resize(screen.Rect{Width: 100, Height: 40})
	root.SplitHorizontally()
	root.split = 0.3
	root.savedSplit, root.splitSaved = 0.5, true
	root.Resize(root.Rect)
	left, right := root.left.leaf, root.right.leaf
	SetActiveTree(root.right)

	lt, _ := LeafTypes.GetLeafTypeByReginsterName("other")
	leaf := lt.NewLeaf()
	pane := InsertLeafBottom(root, leaf, 0.75)
	if GetActiveTree() != pane || pane.GetLeaf() != leaf {
		t.Fatal("the new pane is not the active one")
	}
	if pane.Rect != (screen.Rect{Y: 30, Width: 100, Height: 10}) {
		t.Fatalf("rect %+v", pane.Rect)
	}
	if got := TreeOfLeaf(left).Rect; got != (screen.Rect{Width: 30, Height: 30}) {
		t.Fatalf("left %+v", got)
	}

	SetActiveTree(TreeOfLeaf(right))
	if !DetachLeaf(leaf) {
		t.Fatal("not detached")
	}
	if GetRootTree() != root || root.split != 0.3 || root.savedSplit != 0.5 || !root.splitSaved {
		t.Fatalf("the split was changed: %+v", root)
	}
	if root.left.leaf != left || root.right.leaf != right || root.left.parent != root || root.right.parent != root {
		t.Fatal("the tree was changed")
	}
	if root.left.Rect != (screen.Rect{Width: 30, Height: 40}) {
		t.Fatalf("left %+v", root.left.Rect)
	}
	if GetActiveTree() != root.right {
		t.Fatal("the active pane was changed")
	}
	if TreeOfLeaf(leaf) != nil || DetachLeaf(leaf) {
		t.Fatal("the leaf is still in the tree")
	}
}

// The active pane next to the detached one, and the last pane.
func TestDetachLeafKeepsAnActivePane(t *testing.T) {
	setupFakeTree(t)
	root := GetRootTree()
	first := root.leaf
	lt, _ := LeafTypes.GetLeafTypeByReginsterName("other")

	a := lt.NewLeaf()
	InsertLeafRight(root, a, 0.5)
	SetActiveTree(TreeOfLeaf(first))
	if !DetachLeaf(a) || GetActiveTree() != root || root.leaf != first {
		t.Fatal("the pane that was active is not active")
	}

	InsertLeafRight(root, a, 0.5) // active
	if !DetachLeaf(a) || GetActiveTree() != root {
		t.Fatal("no pane is active")
	}
	if DetachLeaf(first) {
		t.Fatal("the only pane was detached")
	}
}

// A new pane at each side of a split root has the size in cells that was
// asked for, at most half of the root.
func TestInsertLeafAt(t *testing.T) {
	for _, c := range []struct {
		place Place
		size  int
		want  screen.Rect
	}{
		{PlaceLeft, 30, screen.Rect{Width: 30, Height: 41}},
		{PlaceRight, 30, screen.Rect{X: 71, Width: 30, Height: 41}},
		{PlaceTop, 10, screen.Rect{Width: 101, Height: 10}},
		{PlaceBottom, 10, screen.Rect{Y: 31, Width: 101, Height: 10}},
		{PlaceLeft, 90, screen.Rect{Width: 50, Height: 41}},
		{PlaceBottom, 0, screen.Rect{Y: 40, Width: 101, Height: 1}},
	} {
		setupFakeTree(t)
		root := GetRootTree()
		root.Resize(screen.Rect{Width: 101, Height: 41})
		root.SplitHorizontally()
		a, b := root.left.leaf, root.right.leaf

		lt, _ := LeafTypes.GetLeafTypeByReginsterName("other")
		leaf := lt.NewLeaf()
		pane := InsertLeafAt(root, leaf, c.place, c.size)
		if pane.Rect != c.want {
			t.Errorf("place %d size %d: rect %+v, want %+v", c.place, c.size, pane.Rect, c.want)
		}
		if GetActiveTree() != pane || pane.GetLeaf() != leaf || pane.parent != root {
			t.Errorf("place %d: the new pane is not the active one below the root", c.place)
		}
		checkOneActive(t, "InsertLeafAt")
		if !DetachLeaf(leaf) || root.left.leaf != a || root.right.leaf != b {
			t.Errorf("place %d: the layout was changed", c.place)
		}
	}
}

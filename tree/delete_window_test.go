package tree

import (
	"testing"

	"github.com/ge-editor/gecore/screen"
)

// Deleting a window (C-x 0) next to a split keeps the ratio of that split,
// its direction and the parents of its windows.
func TestDeleteWindowKeepsSiblingSplit(t *testing.T) {
	for _, horizontal := range []bool{true, false} {
		setupFakeTree(t)
		root := GetRootTree()
		root.Resize(screen.Rect{Width: 100, Height: 40})
		if horizontal {
			root.SplitHorizontally()
		} else {
			root.SplitVertically()
		}
		root.split = 0.3
		var before []Leaf
		root.ForEachLeaf(func(l Leaf) bool { before = append(before, l); return true })

		root.firstLeafNode().InsertBottom(root) // the new window is the active one
		root.split = 0.75

		if !deleteActiveWindow() {
			t.Fatal("nothing was deleted")
		}
		if root.split != 0.3 {
			t.Errorf("horizontal %v: split %v, want 0.3", horizontal, root.split)
		}
		if (root.left != nil) != horizontal || (root.top != nil) == horizontal {
			t.Errorf("horizontal %v: the direction was changed", horizontal)
		}
		i := 0
		root.Traverse(func(tr *Tree) {
			if tr.parent != root || tr.leaf != before[i] {
				t.Errorf("horizontal %v: window %d was changed", horizontal, i)
			}
			i++
		})
		if a := GetActiveTree(); a != root.firstLeafNode() {
			t.Errorf("horizontal %v: the first window is not active", horizontal)
		}
	}
}

func TestDeleteWindowNextToALeaf(t *testing.T) {
	setupFakeTree(t)
	root := GetRootTree()
	first := root.leaf
	root.SplitHorizontally()
	SetActiveTree(root.right)
	if !deleteActiveWindow() || root.leaf != first || root.left != nil || GetActiveTree() != root {
		t.Fatal("the other window did not take the place")
	}
	if deleteActiveWindow() {
		t.Fatal("the only window was deleted")
	}
}

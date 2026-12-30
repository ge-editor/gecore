package tree

import "testing"

// LastTree follows the focus, however it moves.
func TestLastTree(t *testing.T) {
	setupFakeTree(t)
	rt := CurrentRootTree()
	first := rt.Active.GetLeaf()
	if rt.LastTree("other") != nil {
		t.Fatal("a leaf that is not shown")
	}

	GetActiveTree().InsertRight(GetActiveTree()) // the split moves first to a new node
	second := rt.Active.GetLeaf()
	other := &fakeLeaf{lt: &fakeLeafType{name: "other"}}
	InsertLeafRight(rt.Active, other, 0.5)
	if tr := rt.LastTree("other"); tr != rt.Active {
		t.Fatal("not the active one")
	}
	if tr := rt.LastTree("fake"); tr == nil || tr.GetLeaf() != second {
		t.Fatal("not the one that had the focus last")
	}
	SetActiveTree(TreeOfLeaf(first))
	SetActiveTree(TreeOfLeaf(other))
	if tr := rt.LastTree("fake"); tr == nil || tr.GetLeaf() != first {
		t.Fatal("the last focus was not noted")
	}

	// SelectLeaf replaces the leaf that has the focus.
	if err := rt.Active.SelectLeaf("fake"); err != nil {
		t.Fatal(err)
	}
	selected := rt.Active.GetLeaf()
	InsertLeafRight(rt.Root, other, 0.5)
	if tr := rt.LastTree("fake"); tr == nil || tr.GetLeaf() != selected {
		t.Fatal("the selected leaf was not noted")
	}

	// A leaf that was closed is forgotten: the first one.
	SetActiveTree(TreeOfLeaf(selected))
	if !deleteActiveWindow() {
		t.Fatal("setup")
	}
	SetActiveTree(TreeOfLeaf(other))
	for _, l := range rt.lastLeaf {
		if l == selected {
			t.Fatal("the closed leaf is kept")
		}
	}
	if rt.LastTree("fake") == nil {
		t.Fatal("no leaf was found")
	}
}

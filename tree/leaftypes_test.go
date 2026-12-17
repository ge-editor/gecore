package tree

import "testing"

// A LeafType is made once and given again: making one rotates the draw
// context (SetCtx).
func TestLeafTypeMadeOnce(t *testing.T) {
	setupFakeTree(t)
	a, _ := LeafTypes.GetLeafTypeByReginsterName("other")
	b, _ := LeafTypes.GetLeafTypeByReginsterName("other")
	if a != b || a.Name() != "other" {
		t.Fatalf("got %p %q and %p", a, a.Name(), b)
	}
	if LeafTypes.GetDefaultLeafType() != LeafTypes.GetDefaultLeafType() {
		t.Fatal("the default LeafType was made twice")
	}
}

// Splitting a pane whose LeafType is not registered makes the new pane with
// that LeafType instead of panicking.
func TestSplitUnregisteredLeafType(t *testing.T) {
	setupFakeTree(t)
	stray := &fakeLeafType{name: "stray"}
	tr := GetActiveTree()
	tr.leaf = stray.NewLeaf()
	tr.SplitVertically()
	if got := tr.bottom.leaf.LeafType(); got != stray {
		t.Fatalf("new leaf type = %v", got)
	}
}

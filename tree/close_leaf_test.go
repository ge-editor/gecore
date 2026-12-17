package tree

import "testing"

// A leaf that leaves the tree is closed once: it must release what it
// registered elsewhere (an Editorleaf unsubscribes from its buffer).

func TestSelectLeafClosesReplacedLeaf(t *testing.T) {
	setupFakeTree(t)
	w := GetActiveTree()
	old := w.GetLeaf().(*fakeLeaf)
	if err := w.SelectLeaf("other"); err != nil {
		t.Fatal(err)
	}
	if old.closed != 1 {
		t.Fatalf("replaced leaf closed %d times, want 1", old.closed)
	}
	if cur := w.GetLeaf().(*fakeLeaf); cur.closed != 0 {
		t.Fatal("the new leaf was closed")
	}
	checkOneActive(t, "after SelectLeaf")
}

package workspace

import (
	"slices"
	"testing"

	"github.com/ge-editor/gecore/tree"
)

// A Close that cannot be done changes nothing: no RootTree is removed and
// the workspace stays registered.
func TestCloseFailsWhole(t *testing.T) {
	def := &Workspace{ID: "id-def", Name: "default"}
	w := &Workspace{ID: "id-1", Name: "one"}
	withWorkspaces(t, def, w)
	savedTrees, savedHooks := tree.RootTrees, closeHooks
	t.Cleanup(func() { tree.RootTrees, closeHooks = savedTrees, savedHooks })

	a := &tree.RootTreeStruct{Name: "a", Owner: w}
	b := &tree.RootTreeStruct{Name: "b", Owner: w} // not in tree.RootTrees
	w.RootTrees = []*tree.RootTreeStruct{a, b}
	tree.RootTrees = []*tree.RootTreeStruct{a}
	hooked := false
	closeHooks = append(slices.Clone(closeHooks), func(*Workspace) { hooked = true })

	if err := w.Close(); err == nil {
		t.Fatal("Close did not fail")
	}
	if !slices.Contains(tree.RootTrees, a) || len(w.RootTrees) != 2 || a.Owner != any(w) {
		t.Fatal("a RootTree was removed by the failed Close")
	}
	if hooked || !slices.Contains(workspaces, w) {
		t.Fatal("the failed Close ran the hooks or unregistered the workspace")
	}
}

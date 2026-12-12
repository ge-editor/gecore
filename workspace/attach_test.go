package workspace

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/ge-editor/gecore/tree"
)

func TestOnAttach(t *testing.T) {
	def := &Workspace{ID: "id-def", Name: "default"}
	w := &Workspace{ID: "id-1", Name: "one", FilePath: filepath.Join(t.TempDir(), "one.ge-workspace")}
	withWorkspaces(t, def, w)
	savedHooks, savedTrees := attachHooks, tree.RootTrees
	t.Cleanup(func() { attachHooks, tree.RootTrees = savedHooks, savedTrees })

	var got []string
	OnAttach(func(x *Workspace, rt *tree.RootTreeStruct) {
		if rt.Owner != any(x) || !slices.Contains(x.RootTrees, rt) {
			t.Error("the hook must see the RootTree attached")
		}
		got = append(got, x.Name+"."+rt.Name)
	})
	rt := &tree.RootTreeStruct{Name: "main"}
	if err := w.Attach(rt); err != nil {
		t.Fatal(err)
	}
	if err := w.Attach(rt); err != nil { // attached already: no second call
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"one.main"}) {
		t.Errorf("hook calls = %v", got)
	}
}

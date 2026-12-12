package workspace

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/ge-editor/gecore/tree"
)

func TestDisplayNames(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	def, err := DefaultFilePath()
	if err != nil {
		t.Fatal(err)
	}
	initDir, err := InitialDir()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	file := func(parts ...string) string { return filepath.Join(append([]string{root}, parts...)...) }

	cases := []struct {
		name string
		refs []NameRef
		want []string
	}{
		{
			"a name that only one workspace has",
			[]NameRef{{"ge", file("a", "ge.ge-workspace")}, {"web", file("b", "web.ge-workspace")}},
			[]string{"ge", "web"},
		},
		{
			"the parent folder tells them apart, both get it",
			[]NameRef{{"ge", file("a", "ge.ge-workspace")}, {"ge", file("b", "ge.ge-workspace")}},
			[]string{"a/ge", "b/ge"},
		},
		{
			"the same parent folder: one more folder",
			[]NameRef{{"ge", file("w1", "x", "ge.ge-workspace")}, {"ge", file("w2", "x", "ge.ge-workspace")}},
			[]string{"w1/x/ge", "w2/x/ge"},
		},
		{
			"as few folders as tell each apart",
			[]NameRef{
				{"ge", file("w1", "x", "ge.ge-workspace")},
				{"ge", file("w2", "x", "ge.ge-workspace")},
				{"ge", file("w3", "y", "ge.ge-workspace")},
			},
			[]string{"w1/x/ge", "w2/x/ge", "y/ge"},
		},
		{
			"the same file is one workspace",
			[]NameRef{{"ge", file("a", "ge.ge-workspace")}, {"ge", file("a", "ge.ge-workspace")}},
			[]string{"ge", "ge"},
		},
		{
			"the default workspace stays default",
			[]NameRef{{"default", def}, {"default", file("p", "default.ge-workspace")}},
			[]string{"default", "p/default"},
		},
		{
			"a file that was not chosen has no folder",
			[]NameRef{{"ge", filepath.Join(initDir, "x.ge-workspace")}, {"ge", file("a", "ge.ge-workspace")}},
			[]string{"ge", "a/ge"},
		},
		{
			"a folder name with the name separator",
			[]NameRef{{"ge", file("my.proj", "ge.ge-workspace")}, {"ge", file("b", "ge.ge-workspace")}},
			[]string{"my.proj/ge", "b/ge"},
		},
		{
			"an unknown file",
			[]NameRef{{"ge", ""}, {"ge", file("a", "ge.ge-workspace")}, {"ge", file("b", "ge.ge-workspace")}},
			[]string{"ge", "a/ge", "b/ge"},
		},
	}
	for _, c := range cases {
		if got := DisplayNames(c.refs); !slices.Equal(got, c.want) {
			t.Errorf("%s: DisplayNames = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestDisplayNameOfOpenWorkspaces(t *testing.T) {
	root := t.TempDir()
	def := &Workspace{ID: "id-def", Name: "default"}
	a := &Workspace{ID: "id-a", Name: "ge", FilePath: filepath.Join(root, "a", "ge.ge-workspace")}
	withWorkspaces(t, def, a)

	if got := DisplayName(a); got != "ge" {
		t.Fatalf("alone: %q, want ge", got)
	}
	// A workspace of the same name is opened: both get their folder.
	b := &Workspace{ID: "id-b", Name: "ge", FilePath: filepath.Join(root, "b", "ge.ge-workspace")}
	workspaces = append(workspaces, b)
	if got := DisplayName(a); got != "a/ge" {
		t.Errorf("a = %q, want a/ge", got)
	}
	rt := &tree.RootTreeStruct{Name: "main"}
	if got := QualifiedDisplayName(b, rt); got != "b/ge.main" {
		t.Errorf("qualified b = %q, want b/ge.main", got)
	}
	if got := DisplayName(def); got != "default" {
		t.Errorf("default = %q", got)
	}
	// Closed again: back to the name.
	workspaces = workspaces[:2]
	if got := DisplayName(a); got != "ge" {
		t.Errorf("after closing b: %q, want ge", got)
	}
	// Not registered: shown among the open ones.
	if got := DisplayName(b); got != "b/ge" {
		t.Errorf("unregistered b = %q, want b/ge", got)
	}
}

package workspace

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ge-editor/gecore/pathscope"
)

// withWorkspaces makes ws the open workspaces for the test, the first one
// being the default workspace.
func withWorkspaces(t *testing.T, ws ...*Workspace) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	def, err := DefaultFilePath()
	if err != nil {
		t.Fatal(err)
	}
	ws[0].FilePath = def
	saved := workspaces
	workspaces = ws
	t.Cleanup(func() { workspaces = saved })
}

func TestScopeWorkspacesLeavesOutTheDefault(t *testing.T) {
	d0, d1 := t.TempDir(), t.TempDir()
	def := &Workspace{ID: "id-def", Name: "default", Directories: []string{d0}}
	other := &Workspace{ID: "id-1", Name: "one", Directories: []string{d1}, FilePath: filepath.Join(d1, "one.ge-workspace")}
	withWorkspaces(t, def, other)

	// The explorer and the Mark list choose the same workspaces.
	if got := ScopeRoots(def, pathscope.Workspaces); !slices.Equal(got, []string{d1}) {
		t.Fatalf("roots of workspaces = %v, want only %s", got, d1)
	}
	m := NewMatcher(def, pathscope.Workspaces)
	if m.Match("id-def", "") || m.Match("", filepath.Join(d0, "a.go")) {
		t.Fatal("workspaces must leave the default workspace out")
	}
	if !m.Match("id-1", "") || !m.Match("", filepath.Join(d1, "a.go")) {
		t.Fatal("workspaces must have the other workspaces")
	}

	// All: every open workspace for the directories, nothing restricted for
	// the matcher.
	if got := ScopeRoots(def, pathscope.All); !slices.Equal(got, []string{d0, d1}) {
		t.Fatalf("roots of all = %v", got)
	}
	if !NewMatcher(def, pathscope.All).Match("", "/elsewhere/x") {
		t.Fatal("all must restrict nothing")
	}

	// Only the default workspace open: workspaces is empty.
	workspaces = []*Workspace{def}
	if got := ScopeRoots(def, pathscope.Workspaces); len(got) != 0 {
		t.Fatalf("roots = %v, want none", got)
	}
}

func TestScopeOfAWorkspaceWithoutDirectories(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	def := &Workspace{ID: "id-def", Name: "default"} // "ge file.go"
	withWorkspaces(t, def)

	if got := ScopeRoots(def, pathscope.Current); !slices.Equal(got, []string{wd}) {
		t.Fatalf("roots of current = %v, want the working directory %s", got, wd)
	}
	m := NewMatcher(def, pathscope.Current)
	if !m.Match("", filepath.Join(wd, "x.go")) {
		t.Fatal("a file under the working directory must be in current")
	}
	if !m.Match("id-def", "/elsewhere/x.go") {
		t.Fatal("an entry of the workspace must be in current by its ID")
	}
	if m.Match("", "/elsewhere/x.go") {
		t.Fatal("a file elsewhere must not be in current")
	}
	if len(def.Directories) != 0 {
		t.Fatal("the working directory must not become a directory of the workspace")
	}
}

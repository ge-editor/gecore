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

// withoutSessionScopes gives the test an empty sessionScopes.
func withoutSessionScopes(t *testing.T) {
	t.Helper()
	saved := sessionScopes
	sessionScopes = map[string]map[pathscope.Feature]pathscope.Kind{}
	t.Cleanup(func() { sessionScopes = saved })
}

func TestConfiguredScopeOfTheDefaultWorkspace(t *testing.T) {
	withoutSessionScopes(t)
	def := &Workspace{ID: "id-def", Name: "default"}
	other := &Workspace{ID: "id-1", Name: "one", FilePath: filepath.Join(t.TempDir(), "one.ge-workspace")}
	withWorkspaces(t, def, other)

	for _, c := range []struct {
		w    *Workspace
		f    pathscope.Feature
		want pathscope.Kind
	}{
		{def, pathscope.FeatureMark, pathscope.All},
		{def, pathscope.FeatureRecent, pathscope.All},
		{def, pathscope.FeatureFiles, pathscope.Current}, // only mark and recent
		{other, pathscope.FeatureMark, pathscope.Current},
		{other, pathscope.FeatureRecent, pathscope.Current},
	} {
		if got := c.w.Scope(c.f); got != c.want {
			t.Errorf("%s %s = %q, want %q", c.w.Name, c.f, got, c.want)
		}
	}

	// A configured kind wins over the rule of the default workspace, the
	// default of the setting as well as the entry of a feature.
	if err := def.SetScope("", pathscope.Workspaces); err != nil {
		t.Fatal(err)
	}
	if got := def.Scope(pathscope.FeatureRecent); got != pathscope.Workspaces {
		t.Errorf("recent with a default setting = %q, want workspaces", got)
	}
	if err := def.SetScope(pathscope.FeatureMark, pathscope.Current); err != nil {
		t.Fatal(err)
	}
	if got := def.Scope(pathscope.FeatureMark); got != pathscope.Current {
		t.Errorf("mark with an entry = %q, want current", got)
	}
}

func TestSessionScope(t *testing.T) {
	withoutSessionScopes(t)
	def := &Workspace{ID: "id-def", Name: "default"}
	w := &Workspace{ID: "id-1", Name: "one", FilePath: filepath.Join(t.TempDir(), "one.ge-workspace")}
	withWorkspaces(t, def, w)
	if err := w.SetScope(pathscope.FeatureMark, pathscope.All); err != nil {
		t.Fatal(err)
	}

	// The kind chosen in this run wins over the setting, and is not saved.
	before := string(w.marshalSettings())
	w.SetSessionScope(pathscope.FeatureMark, pathscope.Current)
	w.SetSessionScope(pathscope.FeatureFiles, pathscope.Workspaces)
	if got := w.Scope(pathscope.FeatureMark); got != pathscope.Current {
		t.Errorf("mark = %q, want the session kind current", got)
	}
	if got := w.ConfiguredScope(pathscope.FeatureMark); got != pathscope.All {
		t.Errorf("configured mark = %q, want all", got)
	}
	if got := string(w.marshalSettings()); got != before {
		t.Errorf("the session kind must not be saved: %s, was %s", got, before)
	}
	if got := w.NewSession(pathscope.FeatureMark).Kind(); got != pathscope.Current {
		t.Errorf("a new Session starts with %q, want current", got)
	}

	// Invalid kinds and unknown features are ignored; other workspaces are
	// not touched.
	w.SetSessionScope(pathscope.FeatureMark, "future-kind")
	w.SetSessionScope("future-feature", pathscope.All)
	if got := w.Scope(pathscope.FeatureMark); got != pathscope.Current {
		t.Errorf("mark = %q after an invalid kind, want current", got)
	}
	if _, ok := def.SessionScope(pathscope.FeatureMark); ok {
		t.Error("the default workspace must have no session kind")
	}

	// Keyed by the ID: the same workspace opened again keeps it.
	again := &Workspace{ID: "id-1", Name: "renamed"}
	if got := again.Scope(pathscope.FeatureFiles); got != pathscope.Workspaces {
		t.Errorf("files of the workspace opened again = %q, want workspaces", got)
	}

	// A setting drops the session kind of its feature; the default drops all.
	if err := w.SetScope(pathscope.FeatureMark, pathscope.Workspaces); err != nil {
		t.Fatal(err)
	}
	if _, ok := w.SessionScope(pathscope.FeatureMark); ok {
		t.Error("setting mark must drop its session kind")
	}
	if _, ok := w.SessionScope(pathscope.FeatureFiles); !ok {
		t.Error("setting mark must keep the session kind of files")
	}
	if err := w.SetScope("", pathscope.Current); err != nil {
		t.Fatal(err)
	}
	if _, ok := w.SessionScope(pathscope.FeatureFiles); ok {
		t.Error("setting the default must drop every session kind")
	}
}

//go:build linux

package workspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestNameOfFile(t *testing.T) {
	for in, want := range map[string]string{
		"/p/ge-dev.ge-workspace":  "ge-dev",
		"my.proj.ge-workspace":    "my_proj",
		"/p/A.GE-WORKSPACE":       "A",
		"/p/default.ge-workspace": DefaultName,
	} {
		if got := NameOfFile(in); got != want {
			t.Errorf("NameOfFile(%q) = %q, want %q", in, got, want)
		}
	}
}

// newTestWorkspace registers a workspace without RootTrees, and unregisters it
// at the end of the test.
func newTestWorkspace(t *testing.T, name string, dirs []string) *Workspace {
	t.Helper()
	w, err := New(name, dirs)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	return w
}

func TestNameFollowsFile(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))
	proj := filepath.Join(tmp, "a.a")
	if err := os.Mkdir(proj, 0o755); err != nil {
		t.Fatal(err)
	}

	w := newTestWorkspace(t, "a_a", []string{proj})
	if w.PathDecided() || !w.NeedsFile() {
		t.Fatalf("new workspace: decided=%v needsFile=%v", w.PathDecided(), w.NeedsFile())
	}

	// The provisional name is written to the initial file only.
	b, err := MarshalFile(w, w.FilePath)
	if err != nil {
		t.Fatal(err)
	}
	var f File
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	if f.Name != "a_a" {
		t.Errorf("initial file: name = %q, want a_a", f.Name)
	}

	// Renaming without a file changes the provisional name only.
	if err := w.Rename("prov"); err != nil {
		t.Fatal(err)
	}
	if w.Name != "prov" || w.PathDecided() {
		t.Errorf("provisional rename: name=%q decided=%v", w.Name, w.PathDecided())
	}

	// Choosing a file gives w its name.
	file := filepath.Join(proj, "foo.ge-workspace")
	if err := w.SetFile(file); err != nil {
		t.Fatal(err)
	}
	if w.Name != "foo" || w.NeedsFile() {
		t.Errorf("SetFile: name=%q needsFile=%v", w.Name, w.NeedsFile())
	}
	if err := w.Save(); err != nil {
		t.Fatal(err)
	}
	b, err = os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	f = File{}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	if f.Name != "" {
		t.Errorf("chosen file: name = %q, want none", f.Name)
	}

	// Renaming a saved workspace renames its file.
	if err := w.Rename("bar"); err != nil {
		t.Fatal(err)
	}
	renamed := filepath.Join(proj, "bar.ge-workspace")
	if w.Name != "bar" || w.FilePath != renamed {
		t.Errorf("rename: name=%q file=%q", w.Name, w.FilePath)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("old file still there: %v", err)
	}
	if _, err := os.Stat(renamed); err != nil {
		t.Errorf("renamed file: %v", err)
	}

	// An existing file is not overwritten.
	taken := filepath.Join(proj, "taken.ge-workspace")
	if err := os.WriteFile(taken, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := w.Rename("taken"); err == nil {
		t.Errorf("rename over an existing file: no error")
	}
	if w.Name != "bar" || w.FilePath != renamed {
		t.Errorf("after the refused rename: name=%q file=%q", w.Name, w.FilePath)
	}
}

func TestDefaultNameAndRename(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))

	w := newTestWorkspace(t, "x", nil)
	if err := SetDefault(w); err != nil {
		t.Fatal(err)
	}
	if w.Name != DefaultName || w.NeedsFile() {
		t.Fatalf("SetDefault: name=%q needsFile=%v", w.Name, w.NeedsFile())
	}
	defaultFile := w.FilePath

	// The default workspace keeps its file when renamed.
	if err := w.Rename("rename"); err != nil {
		t.Fatal(err)
	}
	if w.FilePath != defaultFile || !w.RenamedDefault() || !w.NeedsFile() {
		t.Errorf("renamed default: file=%q renamed=%v needsFile=%v", w.FilePath, w.RenamedDefault(), w.NeedsFile())
	}
	if err := w.Rename(DefaultName); err != nil {
		t.Fatal(err)
	}
	if w.RenamedDefault() || w.NeedsFile() {
		t.Errorf("renamed back: renamed=%v needsFile=%v", w.RenamedDefault(), w.NeedsFile())
	}
}

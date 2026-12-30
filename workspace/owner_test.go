package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ge-editor/gecore/filestore"
)

// heldByAnother takes the lock of path as another ge would.
func heldByAnother(t *testing.T, path string) *filestore.Lock {
	t.Helper()
	lockPath, err := lockPathOf(fileKey(path))
	if err != nil {
		t.Fatal(err)
	}
	l, err := filestore.TryLock(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestWorkspaceInUseIsNotSaved(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))
	t.Setenv("HOME", tmp)
	t.Setenv("LOCALAPPDATA", tmp)
	old := workspaces
	workspaces = nil
	defer func() { ReleaseFiles(); workspaces = old }()

	def, err := DefaultFilePath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(def), 0o755); err != nil {
		t.Fatal(err)
	}
	const theirs = `{"version":1,"id":"7f3c9a52-6a0e-4d0b-9a55-0d7c0c0a1b2c"}`
	if err := os.WriteFile(def, []byte(theirs), 0o644); err != nil {
		t.Fatal(err)
	}
	other := heldByAnother(t, def)

	w, err := New("first", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := SetDefault(w); err != nil {
		t.Fatal(err)
	}
	if !w.InUse() {
		t.Fatal("the second default workspace must be InUse")
	}
	saves, err := PrepareSaves()
	if err != nil || len(saves) != 0 {
		t.Fatalf("PrepareSaves = %d, %v; want nothing to save", len(saves), err)
	}
	var inUse *InUseError
	if err := w.Save(); !errors.As(err, &inUse) {
		t.Fatalf("Save = %v, want InUseError", err)
	}

	// Saved to a file of its own: the file of the other ge stays.
	id := w.ID
	file := filepath.Join(tmp, "mine.ge-workspace")
	if err := w.SetFile(file); err != nil {
		t.Fatal(err)
	}
	if err := w.Save(); err != nil {
		t.Fatal(err)
	}
	if w.InUse() || w.ID == id {
		t.Errorf("InUse = %v, same ID = %v after SetFile", w.InUse(), w.ID == id)
	}
	if b, _ := os.ReadFile(def); string(b) != theirs {
		t.Errorf("the file of the other ge was changed: %q", b)
	}

	// A file in use cannot be chosen; when it is free again it can.
	if err := w.SetFile(def); !errors.As(err, &inUse) {
		t.Errorf("SetFile = %v, want InUseError", err)
	}
	other.Unlock()
	if err := w.SetFile(def); err != nil {
		t.Error(err)
	}
	// The file left behind is free, the new one is held.
	heldByAnother(t, file).Unlock()
	lockPath, _ := lockPathOf(fileKey(def))
	if _, err := filestore.TryLock(lockPath); !errors.Is(err, filestore.ErrLocked) {
		t.Errorf("the default file is not held: %v", err)
	}
}

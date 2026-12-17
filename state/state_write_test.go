package state

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomic(path, []byte("new")); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != "new" {
		t.Fatalf("content = %q, %v", b, err)
	}
	fi, _ := os.Stat(path)
	if fi.Mode().Perm() != 0o644 {
		t.Errorf("mode = %v, want 0644", fi.Mode().Perm())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("files left in the directory: %d", len(entries))
	}
	// A directory that cannot be written: the old file stays as it was.
	if os.Getuid() != 0 {
		_ = os.Chmod(dir, 0o555)
		defer os.Chmod(dir, 0o755)
		if err := writeFileAtomic(path, []byte("lost")); err == nil {
			t.Fatal("no error in a read-only directory")
		}
		if b, _ := os.ReadFile(path); string(b) != "new" {
			t.Fatalf("content = %q after a failed write", b)
		}
	}
}

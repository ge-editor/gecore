package state

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// twoStates returns two states of the same state.json, as two running ge have
// them.
func twoStates(t *testing.T) (a, b *state) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("LOCALAPPDATA", t.TempDir())
	a, b = newState(), newState()
	a.shared.live, b.shared.live = true, true
	return a, b
}

func recentNames(s *state) (out []string) {
	s.refresh()
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, w := range s.readRecentWorkspaces() {
		out = append(out, filepath.Base(w.Path))
	}
	return out
}

func record(s *state, name string) {
	s.apply(func(s *state) { s.recordRecentWorkspace("/"+name, name, time.Now()) })
}

func want(t *testing.T, s *state, names ...string) {
	t.Helper()
	got := recentNames(s)
	if len(got) != len(names) {
		t.Fatalf("got %v, want %v", got, names)
	}
	for i := range got {
		if got[i] != names[i] {
			t.Fatalf("got %v, want %v", got, names)
		}
	}
}

func TestStateIsSharedByRunningEditors(t *testing.T) {
	a, b := twoStates(t)
	record(b, "b")
	if err := b.flush(); err != nil {
		t.Fatal(err)
	}
	want(t, a, "b") // seen without a restart

	// a quits last: the entry of b stays.
	record(a, "a")
	if err := a.flush(); err != nil {
		t.Fatal(err)
	}
	want(t, b, "a", "b")

	// What one removes does not come back from the other.
	b.apply(func(s *state) { s.removeRecentWorkspace("/a") })
	_ = b.flush()
	record(a, "c")
	want(t, a, "c", "b") // also before it is written
	_ = a.flush()
	want(t, b, "c", "b")
}

func TestStateBrokenFileIsKept(t *testing.T) {
	a, _ := twoStates(t)
	record(a, "a")
	_ = a.flush()
	path, _ := stateFilePath()
	if err := os.WriteFile(path, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	record(a, "b")
	if err := a.flush(); err != nil {
		t.Fatal(err)
	}
	want(t, a, "b", "a")
	if b, _ := os.ReadFile(path + ".corrupt"); string(b) != "{broken" {
		t.Errorf("the broken file was not kept: %q", b)
	}
}

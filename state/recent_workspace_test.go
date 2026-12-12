package state

import (
	"testing"
	"time"
)

func workspacePaths(list []RecentWorkspace) []string {
	out := make([]string, len(list))
	for i, w := range list {
		out[i] = w.Path
	}
	return out
}

func TestRecentWorkspaces(t *testing.T) {
	s := newState()
	t0 := time.Unix(1000, 0)
	s.recordRecentWorkspace("/p/a.ge-workspace", "a", t0)
	s.recordRecentWorkspace("/p/b.ge-workspace", "b", t0.Add(time.Second))
	s.recordRecentWorkspace("/p/a.ge-workspace", "a", t0.Add(2*time.Second)) // again: to the front

	got := s.readRecentWorkspaces()
	if want := []string{"/p/a.ge-workspace", "/p/b.ge-workspace"}; len(got) != 2 || got[0].Path != want[0] || got[1].Path != want[1] {
		t.Fatalf("got %v, want %v", workspacePaths(got), want)
	}
	if got[0].Name != "a" || got[0].OpenedAt != t0.Add(2*time.Second).Unix() {
		t.Errorf("front entry = %+v", got[0])
	}

	// Renamed: the old entry goes, the new one is at the front.
	s.removeRecentWorkspace("/p/b.ge-workspace")
	s.recordRecentWorkspace("/p/c.ge-workspace", "c", t0.Add(3*time.Second))
	got = s.readRecentWorkspaces()
	if len(got) != 2 || got[0].Path != "/p/c.ge-workspace" || got[1].Path != "/p/a.ge-workspace" {
		t.Fatalf("after rename: %v", workspacePaths(got))
	}

	// Removing the last ones drops the key.
	s.removeRecentWorkspace("/p/c.ge-workspace")
	s.removeRecentWorkspace("/p/a.ge-workspace")
	if _, ok := s.Items[recentWorkspacesKey]; ok {
		t.Error("an empty list must not be kept")
	}

	// The limit.
	for i := range recentWorkspacesLimit + 5 {
		s.recordRecentWorkspace("/p/"+string(rune('a'+i%26))+string(rune('a'+i/26))+".ge-workspace", "x", t0)
	}
	if n := len(s.readRecentWorkspaces()); n != recentWorkspacesLimit {
		t.Errorf("len = %d, want %d", n, recentWorkspacesLimit)
	}
}

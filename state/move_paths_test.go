package state

import (
	"encoding/json"
	"slices"
	"testing"
	"time"
)

func TestMovePaths(t *testing.T) {
	s := newState()
	s.recordRecent("/new", time.Unix(1, 0)) // an older file of the new name
	s.recordRecent("/other", time.Unix(2, 0))
	s.recordRecent("/old", time.Unix(3, 0))
	s.Items[legacyPrefix+"/dir/a"] = json.RawMessage(`{}`)

	s.movePaths(func(p string) (string, bool) {
		switch p {
		case "/old":
			return "/new", true
		case "/dir/a":
			return "/dir2/a", true
		}
		return "", false
	})

	got := s.recentFiles()
	if want := []string{"/new", "/other", "/dir2/a"}; !slices.Equal(paths(got), want) {
		t.Fatalf("got %v, want %v", paths(got), want)
	}
	if got[0].OpenedAt != 3 {
		t.Errorf("OpenedAt = %d, want that of the renamed file", got[0].OpenedAt)
	}
}

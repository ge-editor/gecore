package state

import (
	"encoding/json"
	"path/filepath"
	"time"
)

// The list of workspace files that were opened (ESC x workspace-open), the
// most recent first. It is kept with the rest of the state and written by
// StateSave.

const (
	recentWorkspacesKey   = "recent:workspaces"
	recentWorkspacesLimit = 100
)

// RecentWorkspace is one workspace file of the list.
type RecentWorkspace struct {
	Path string `json:"path"` // absolute .ge-workspace file
	// Name is the name of the workspace when it was recorded, shown while
	// the workspace is not open.
	Name string `json:"name"`
	// OpenedAt is the time it was recorded last, in Unix seconds.
	OpenedAt int64 `json:"openedAt"`
}

// RecordRecentWorkspace puts the workspace file path at the front of the
// list.
func RecordRecentWorkspace(path, name string) {
	AppState().recordRecentWorkspace(path, name, time.Now())
}

// ReplaceRecentWorkspace records that the workspace file oldPath is now
// newPath (the file was renamed or moved with the workspace): the entry of
// oldPath goes, newPath is put at the front.
func ReplaceRecentWorkspace(oldPath, newPath, name string) {
	s := AppState()
	s.removeRecentWorkspace(oldPath)
	s.recordRecentWorkspace(newPath, name, time.Now())
}

// RemoveRecentWorkspace removes the workspace file path from the list.
func RemoveRecentWorkspace(path string) {
	AppState().removeRecentWorkspace(path)
}

// RecentWorkspaces returns the list, the most recently opened first.
func RecentWorkspaces() []RecentWorkspace {
	s := AppState()
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.readRecentWorkspaces()
}

func absPath(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

func (s *state) recordRecentWorkspace(path, name string, now time.Time) {
	if path == "" {
		return
	}
	path = absPath(path)

	s.mu.Lock()
	defer s.mu.Unlock()

	list := s.readRecentWorkspaces()
	out := make([]RecentWorkspace, 0, min(len(list)+1, recentWorkspacesLimit))
	out = append(out, RecentWorkspace{Path: path, Name: name, OpenedAt: now.Unix()})
	for _, w := range list {
		if w.Path == path {
			continue
		}
		if len(out) >= recentWorkspacesLimit {
			break
		}
		out = append(out, w)
	}
	s.writeRecentWorkspaces(out)
}

func (s *state) removeRecentWorkspace(path string) {
	if path == "" {
		return
	}
	path = absPath(path)

	s.mu.Lock()
	defer s.mu.Unlock()

	list := s.readRecentWorkspaces()
	out := list[:0]
	for _, w := range list {
		if w.Path != path {
			out = append(out, w)
		}
	}
	s.writeRecentWorkspaces(out)
}

// readRecentWorkspaces decodes the list. The caller holds the lock.
func (s *state) readRecentWorkspaces() []RecentWorkspace {
	b, ok := s.Items[recentWorkspacesKey]
	if !ok {
		return nil
	}
	var list []RecentWorkspace
	if err := json.Unmarshal(b, &list); err != nil {
		return nil
	}
	return list
}

// writeRecentWorkspaces encodes the list. The caller holds the lock.
func (s *state) writeRecentWorkspaces(list []RecentWorkspace) {
	if len(list) == 0 {
		delete(s.Items, recentWorkspacesKey)
		return
	}
	b, err := json.Marshal(list)
	if err != nil {
		return
	}
	s.Items[recentWorkspacesKey] = b
}

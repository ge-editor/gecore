package state

import (
	"encoding/json"
	"strings"
)

// MovePaths makes the list of recent files follow files that were renamed:
// move gives the new path of a path (absolute), ok false for one that was not
// renamed. A new path that is in the list already keeps its most recent
// entry. Like the other items it is saved soon after (shared.go).
func MovePaths(move func(path string) (to string, ok bool)) {
	AppState().apply(func(s *state) { s.movePaths(move) })
}

func (s *state) movePaths(move func(string) (string, bool)) {
	s.mu.Lock()
	defer s.mu.Unlock()

	list := s.readRecent()
	out := make([]RecentFile, 0, len(list))
	seen := make(map[string]bool, len(list))
	changed := false
	for _, f := range list {
		if to, ok := move(f.Path); ok {
			f.Path = to
			changed = true
		}
		if seen[f.Path] {
			continue // the first one is the most recent
		}
		seen[f.Path] = true
		out = append(out, f)
	}
	if changed {
		if b, err := json.Marshal(out); err == nil {
			s.Items[recentKey] = b
		}
	}

	// The cursor entries of earlier versions ("editor:<path>").
	moved := map[string]json.RawMessage{}
	for key, v := range s.Items {
		p, ok := strings.CutPrefix(key, legacyPrefix)
		if !ok {
			continue
		}
		if to, ok := move(p); ok {
			moved[legacyPrefix+to] = v
			delete(s.Items, key)
		}
	}
	for key, v := range moved {
		s.Items[key] = v
	}
}

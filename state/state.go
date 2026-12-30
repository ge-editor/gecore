package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/ge-editor/gecore/filestore"
	"github.com/ge-editor/utils"
)

var (
	stateOnce sync.Once
	stateInst *state
)

type state struct {
	mu sync.RWMutex

	Version int `json:"version"`

	Items map[string]json.RawMessage `json:"items"`

	shared sharedState // shared.go
}

func AppState() *state {
	stateOnce.Do(func() {
		s, err := stateLoad()
		if err != nil {
			s = newState()
		}

		s.shared.live = true
		stateInst = s
	})

	return stateInst
}

func newState() *state {
	return &state{
		Version: 1,
		Items:   map[string]json.RawMessage{},
	}
}

func stateLoad() (*state, error) {
	path, err := stateFilePath()
	if err != nil {
		return nil, err
	}

	stamp := filestore.StampOf(path)
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return newState(), nil
		}
		return nil, err
	}

	s, err := parseState(b)
	if err != nil {
		return nil, err
	}
	s.shared.stamp = stamp
	return s, nil
}

func parseState(b []byte) (*state, error) {
	s := newState()
	if err := json.Unmarshal(b, s); err != nil {
		return nil, err
	}
	if s.Items == nil {
		s.Items = map[string]json.RawMessage{}
	}
	return s, nil
}

// StateSave writes the changes that were not written yet. ge calls it when it
// quits; before, they are written a moment after they were made (shared.go).
func StateSave() error { return AppState().flush() }

// writeFileAtomic replaces path by b (filestore.WriteAtomic).
func writeFileAtomic(path string, b []byte) error { return filestore.WriteAtomic(path, b) }

//

func stateFilePath() (string, error) {
	dir, err := StateDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, "state.json"), nil
}

// ~/.config/ge/config.json		# user settings
// ~/.local/state/ge/state.json	# cursor, history
// ~/.cache/ge/					# temporary cache
func StateDir() (string, error) {
	switch runtime.GOOS {

	case "linux":
		if v := os.Getenv("XDG_STATE_HOME"); v != "" {
			return filepath.Join(v, utils.GetExecutableBaseName()), nil
		}

		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}

		return filepath.Join(home, ".local", "state", utils.GetExecutableBaseName()), nil

	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}

		return filepath.Join(
			home,
			"Library",
			"Application Support",
			utils.GetExecutableBaseName(),
		), nil

	case "windows":
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			base = os.Getenv("APPDATA")
		}

		return filepath.Join(base, utils.GetExecutableBaseName()), nil
	}

	return os.UserConfigDir()
}

// generic-ish API

// Save keeps v under key.
func (s *state) Save(
	key string,
	v any,
) error {

	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	s.apply(func(t *state) {
		t.mu.Lock()
		defer t.mu.Unlock()
		t.Items[key] = b
	})
	return nil
}

func (s *state) Load(
	key string,
	v any,
) bool {

	s.refresh()
	s.mu.RLock()
	b, ok := s.Items[key]
	s.mu.RUnlock()

	if !ok {
		return false
	}

	if err := json.Unmarshal(b, v); err != nil {
		return false
	}

	return true
}

// Delete removes the value saved under key (nothing happens when there is
// none).
func (s *state) Delete(key string) {
	s.mu.RLock()
	_, ok := s.Items[key]
	s.mu.RUnlock()
	if !ok {
		return
	}
	s.apply(func(t *state) {
		t.mu.Lock()
		defer t.mu.Unlock()
		delete(t.Items, key)
	})
}

/*
Example:

// on the editor leaf side
type FileState struct {
	Line    int
	Column  int
	ScrollY int
}

// save:

AppState().Save(
	"editor:"+path,
	FileState{
		Line: line,
		Column: col,
	},
)

// load:

var st FileState

if AppState().Load(
	"editor:"+path,
	&st,
) {
	restore(st)
}
*/

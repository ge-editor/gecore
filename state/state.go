package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"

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
}

func AppState() *state {
	stateOnce.Do(func() {
		s, err := stateLoad()
		if err != nil {
			s = newState()
		}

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

	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return newState(), nil
		}
		return nil, err
	}

	var s state
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}

	if s.Items == nil {
		s.Items = map[string]json.RawMessage{}
	}

	return &s, nil
}

func StateSave() error {
	s := AppState()

	path, err := stateFilePath()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(
		filepath.Dir(path),
		0o755,
	); err != nil {
		return err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	b, err := json.MarshalIndent(
		s,
		"",
		"  ",
	)
	if err != nil {
		return err
	}

	return writeFileAtomic(path, b)
}

// writeFileAtomic writes b to a temporary file in the same directory, syncs
// it and renames it over path, as the workspace and marks files are written:
// a crash or a full disk while writing never leaves a half-written state file
// (which would lose every saved state, as it no longer parses).
func writeFileAtomic(path string, b []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".ge-state-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // nothing left once renamed
	if _, err = tmp.Write(b); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Chmod(0o644); err != nil { // as os.WriteFile made it
		_ = tmp.Close()
		return err
	}
	if err = tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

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

func (s *state) Save(
	key string,
	v any,
) error {

	s.mu.Lock()
	defer s.mu.Unlock()

	b, err := json.Marshal(v)
	if err != nil {
		return err
	}

	s.Items[key] = b
	return nil
}

func (s *state) Load(
	key string,
	v any,
) bool {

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
// none). Like Save, it is written to the file by StateSave.
func (s *state) Delete(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.Items, key)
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

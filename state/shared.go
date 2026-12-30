package state

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/ge-editor/gecore/filestore"
	"github.com/ge-editor/gelog"
)

// state.json is shared by the running ge. None of them writes back what it
// has in memory: a change is kept as a function (apply), which is run on what
// is in the file when it is written (flush). So a change of another ge stays,
// and is seen here when the state is read (refresh).

// flushDelay gathers the changes made together (the files opened at the
// start, for example) into one write, which is done in the background.
const flushDelay = 300 * time.Millisecond

type sharedState struct {
	// live is false for a state that is not the one of state.json: a
	// change is then a change in memory only.
	live bool

	mu      sync.Mutex
	pending []func(*state) // the changes not written yet, oldest first
	stamp   filestore.Stamp
	timer   *time.Timer
	// background is set by StartAutoSave.
	background bool

	flushMu sync.Mutex // one flush at a time
}

// apply makes a change now, and has it written soon. change must give the same
// result when it is run again on a state that has it already.
func (s *state) apply(change func(*state)) {
	sh := &s.shared
	sh.mu.Lock()
	defer sh.mu.Unlock()
	change(s)
	if !sh.live {
		return
	}
	sh.pending = append(sh.pending, change)
	s.scheduleLocked()
}

// StartAutoSave has the changes written soon after they are made, also those
// made before it is called. Without it they wait for StateSave: the tests of
// ge must not write to the state of the user.
func StartAutoSave() {
	s := AppState()
	s.shared.mu.Lock()
	defer s.shared.mu.Unlock()
	s.shared.background = true
	s.scheduleLocked()
}

func (s *state) scheduleLocked() {
	if !s.shared.background || s.shared.timer != nil || len(s.shared.pending) == 0 {
		return // or one is waiting already
	}
	s.shared.timer = time.AfterFunc(flushDelay, func() {
		if err := s.flush(); err != nil {
			gelog.Error("state: save", "err", err)
		}
	})
}

// refresh takes over what another ge wrote. The changes not written yet are
// made on top of it.
func (s *state) refresh() {
	sh := &s.shared
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if !sh.live {
		return
	}
	path, err := stateFilePath()
	if err != nil || sh.stamp.Same(filestore.StampOf(path)) {
		return
	}
	disk, err := stateLoad()
	if err != nil {
		return // keep what is in memory
	}
	s.takeLocked(disk)
	sh.stamp = disk.shared.stamp
}

// takeLocked replaces the items by those of disk with the pending changes.
func (s *state) takeLocked(disk *state) {
	for _, change := range s.shared.pending {
		change(disk)
	}
	s.mu.Lock()
	s.Items = disk.Items
	s.mu.Unlock()
}

// flush writes the pending changes. They stay pending when it fails, and are
// tried again with the next change or when ge quits.
func (s *state) flush() error {
	sh := &s.shared
	sh.flushMu.Lock()
	defer sh.flushMu.Unlock()

	sh.mu.Lock()
	if sh.timer != nil {
		sh.timer.Stop()
		sh.timer = nil
	}
	n := len(sh.pending)
	changes := sh.pending[:n:n]
	sh.mu.Unlock()
	if n == 0 {
		return nil
	}

	path, err := stateFilePath()
	if err != nil {
		return err
	}
	var disk *state
	err = filestore.Update(path, func(old []byte) ([]byte, error) {
		disk = newState()
		if old != nil {
			parsed, err := parseState(old)
			if err != nil {
				gelog.Error("state: "+path+" is broken, kept as .corrupt", "err", err)
				if err := filestore.SetAside(path); err != nil {
					return nil, err
				}
				// What was read before it broke is the best there is.
				s.mu.RLock()
				for k, v := range s.Items {
					disk.Items[k] = v
				}
				s.mu.RUnlock()
			} else {
				disk = parsed
			}
		}
		for _, change := range changes {
			change(disk)
		}
		return json.MarshalIndent(disk, "", "  ")
	})
	if err != nil {
		return err
	}

	sh.mu.Lock()
	sh.pending = sh.pending[n:]
	s.takeLocked(disk)
	// The stamp is not taken here, where another ge may have written again:
	// the next refresh reads the file.
	sh.stamp = filestore.Stamp{}
	sh.mu.Unlock()
	return nil
}

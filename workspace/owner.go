package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/ge-editor/gelog"

	"github.com/ge-editor/gecore/filestore"
	"github.com/ge-editor/gecore/state"
)

// A workspace file is saved by one ge only: the one that opened it first. The
// layouts of two ge cannot be merged, and each would replace that of the
// other at every save. The first one holds a lock (<state dir>/locks) until
// the workspace is closed or ge ends; for the others the workspace is InUse:
// it can be used as any other, but its layout is not kept.
//
// A workspace that is InUse stays so when the first ge quits, because saving
// it then would replace the layout that was just saved there. Only what the
// user asks for (Save, SetFile, Rename) tries to take the file again.

// InUseError tells that another running ge has the workspace file open.
type InUseError struct{ Path string }

func (e *InUseError) Error() string {
	by := "another ge"
	if pid := holderOf(e.Path); pid != 0 {
		by = fmt.Sprintf("another ge (PID %d)", pid)
	}
	return fmt.Sprintf("%s is in use by %s: not saved here", e.Path, by)
}

type ownedFile struct {
	lock *filestore.Lock // nil: the file system has no locks
	w    *Workspace
}

var (
	owned      = map[string]*ownedFile{} // by fileKey
	inUseHooks []func(*Workspace)
)

// InUse reports whether another running ge had the file of w open first, so
// that w is not saved by this one.
func (w *Workspace) InUse() bool { return w.inUse }

// InUseError returns the message for a workspace that is InUse.
func (w *Workspace) InUseError() error { return &InUseError{Path: w.FilePath} }

// OnInUse registers fn to be called when a workspace gets a file that another
// ge has open (loaded, or the default workspace of a second plain start).
func OnInUse(fn func(*Workspace)) { inUseHooks = append(inUseHooks, fn) }

// fileKey names a workspace file, which may not exist yet: the same file
// reached through a symbolic link has the same key.
func fileKey(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = filepath.Clean(path)
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	if dir, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil {
		return filepath.Join(dir, filepath.Base(abs))
	}
	return abs
}

// lockPathOf returns the lock file for a key. It is in the state directory,
// not next to the workspace file, where it would show up in the project.
func lockPathOf(key string) (string, error) {
	dir, err := state.StateDir()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(dir, "locks", hex.EncodeToString(sum[:16])+".lock"), nil
}

func holderOf(path string) int {
	lock, err := lockPathOf(fileKey(path))
	if err != nil {
		return 0
	}
	return filestore.Holder(lock)
}

// ownable takes the lock of path for w, if it is not taken yet, and reports
// whether this process holds it. The file w has now is not given up. Without
// working locks every file can be owned, as before there were any.
func (w *Workspace) ownable(path string) bool {
	key := fileKey(path)
	if f, ok := owned[key]; ok {
		f.w = w
		return true
	}
	lockPath, err := lockPathOf(key)
	var lock *filestore.Lock
	if err == nil {
		lock, err = filestore.TryLock(lockPath)
	}
	if errors.Is(err, filestore.ErrLocked) {
		return false
	}
	if err != nil {
		gelog.Warn("workspace: no lock", "path", path, "err", err)
	}
	owned[key] = &ownedFile{lock: lock, w: w}
	return true
}

// own makes path the file w owns, or w InUse when another ge has it. The lock
// of the file before is released.
func (w *Workspace) own(path string) {
	if path == "" {
		w.disown()
		return
	}
	key := fileKey(path)
	if w.ownedKey != "" && w.ownedKey != key {
		w.disown()
	}
	was := w.inUse
	w.inUse = !w.ownable(path)
	if w.inUse {
		if !was {
			for _, fn := range inUseHooks {
				fn(w)
			}
		}
		return
	}
	w.ownedKey = key
}

// disown releases the lock of the file of w. InUse stays as it was: it tells
// whose file it is also after w was closed.
func (w *Workspace) disown() {
	if f, ok := owned[w.ownedKey]; ok && f.w == w {
		f.lock.Unlock()
		delete(owned, w.ownedKey)
	}
	w.ownedKey = ""
}

// ReleaseFiles releases the locks of all the workspaces. Call it when ge
// quits, after the last save.
func ReleaseFiles() {
	for key, f := range owned {
		f.lock.Unlock()
		delete(owned, key)
	}
}

// renewID gives w a new ID, with the scopes chosen in this run of ge.
func (w *Workspace) renewID() {
	old := w.ID
	w.ID = newID()
	if m, ok := sessionScopes[old]; ok {
		sessionScopes[w.ID] = m
		delete(sessionScopes, old)
	}
}

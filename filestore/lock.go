package filestore

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Lock is a lock that is held for long (while a workspace is open), unlike
// the one of Update. The operating system releases it when the process ends,
// however it ends.
type Lock struct {
	path string
	f    *os.File
}

// TryLock takes the lock file path, without waiting. The error is ErrLocked
// when another process (or another Lock of this one) holds it. The file has
// the process ID of the holder, for messages (Holder).
func TryLock(path string) (*Lock, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	for range 10 {
		f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
		if err != nil {
			return nil, err
		}
		if err := lockFile(f); err != nil {
			f.Close()
			return nil, err
		}
		// The holder before may have removed the file between the open and
		// the lock: this lock is then one of a file nobody else will see.
		mine, err1 := f.Stat()
		now, err2 := os.Stat(path)
		if err1 != nil || err2 != nil || !os.SameFile(mine, now) {
			f.Close()
			continue
		}
		if f.Truncate(0) == nil {
			_, _ = f.WriteAt([]byte(strconv.Itoa(os.Getpid())), 0)
		}
		return &Lock{path: path, f: f}, nil
	}
	return nil, errors.New("filestore: the lock file keeps changing: " + path)
}

// Unlock releases the lock and removes its file.
func (l *Lock) Unlock() {
	if l == nil || l.f == nil {
		return
	}
	if runtime.GOOS == "windows" {
		// An open file cannot be removed there, so neither can the one that
		// another process took in between.
		l.f.Close()
		_ = os.Remove(l.path)
	} else {
		_ = os.Remove(l.path) // while it is held: see TryLock
		l.f.Close()
	}
	l.f = nil
}

// Holder returns the process ID written in the lock file path, or 0.
func Holder(path string) int {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return pid
}

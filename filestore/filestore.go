// Package filestore reads and writes the files that several running ge share
// (state.json, marks.json, the histories, ...).
//
// Each ge keeps what it read in memory. Writing that back as a whole would
// undo what another ge wrote in the meantime, so a shared file is changed with
// Update only: it takes the lock of the directory, reads the file again,
// applies the change to what is there now, and replaces the file.
package filestore

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// lockName is the lock file of a directory. It is empty and stays there: it
// is the operating system that knows who holds the lock, and a ge that
// crashes leaves nothing locked.
const lockName = ".lock"

// lockWait is how long Update waits for another ge. A write takes some
// milliseconds; a longer wait means that the other process is stopped.
const lockWait = 2 * time.Second

// ErrLocked is returned when another process holds the lock.
var ErrLocked = errors.New("locked by another process")

// WithLock runs fn while this process holds the lock of dir, which is created
// when it is missing. Do not nest calls for the same directory. A file system
// without locks runs fn without one.
func WithLock(dir string, fn func() error) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	deadline := time.Now().Add(lockWait)
	for {
		f, err := os.OpenFile(filepath.Join(dir, lockName), os.O_RDWR|os.O_CREATE, 0o600)
		if err != nil {
			return err
		}
		err = lockFile(f)
		if err == nil || !errors.Is(err, ErrLocked) {
			defer f.Close() // releases the lock
			return fn()
		}
		f.Close()
		if time.Now().After(deadline) {
			return fmt.Errorf("%s: %w", dir, ErrLocked)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Update changes the file path. change gets what is in the file now (nil when
// there is no file) and returns the new content; nil leaves the file as it is.
// The content is not written when it did not change.
func Update(path string, change func(old []byte) ([]byte, error)) error {
	return WithLock(filepath.Dir(path), func() error {
		old, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		b, err := change(old)
		if err != nil || b == nil || (old != nil && bytes.Equal(old, b)) {
			return err
		}
		return WriteAtomic(path, b)
	})
}

// WriteAtomic writes b to a temporary file of its own in the same directory,
// syncs it and renames it over path: a crash or a full disk never leaves half
// a file, and two processes never write to the same temporary file.
func WriteAtomic(path string, b []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".ge-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // nothing left once renamed
	if _, err = tmp.Write(b); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Chmod(0o644); err != nil { // as os.WriteFile makes it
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

// SetAside renames a file that cannot be parsed to "<path>.corrupt", so that
// writing a new one does not destroy what could still be recovered by hand.
func SetAside(path string) error { return os.Rename(path, path+".corrupt") }

// Stamp tells whether a file changed since it was read last. The zero value is
// "never read".
type Stamp struct {
	info  os.FileInfo // nil: there was no file
	known bool
}

// StampOf returns the stamp of path as it is now. Take it before reading the
// file: a change in between is then seen as a change the next time.
func StampOf(path string) Stamp {
	info, err := os.Stat(path)
	if err != nil {
		info = nil
	}
	return Stamp{info: info, known: true}
}

// Exists reports whether there was a file.
func (s Stamp) Exists() bool { return s.info != nil }

// Same reports whether both stamps are of the same content. The files are
// replaced by a rename, so the identity of the file is compared too.
func (s Stamp) Same(o Stamp) bool {
	if !s.known || !o.known || (s.info == nil) != (o.info == nil) {
		return false
	}
	return s.info == nil || os.SameFile(s.info, o.info) &&
		s.info.Size() == o.info.Size() && s.info.ModTime().Equal(o.info.ModTime())
}

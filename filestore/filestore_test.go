package filestore

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
)

func TestUpdateLosesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "n")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 10 {
				if err := Update(path, func(old []byte) ([]byte, error) {
					n, _ := strconv.Atoi(string(old))
					return []byte(strconv.Itoa(n + 1)), nil
				}); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	if b, _ := os.ReadFile(path); string(b) != "80" {
		t.Fatalf("content = %s, want 80", b)
	}
}

func TestUpdateNoChangeDoesNotWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	same := func(b []byte) func([]byte) ([]byte, error) {
		return func([]byte) ([]byte, error) { return b, nil }
	}
	if err := Update(path, same(nil)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("nil must not make a file")
	}
	_ = Update(path, same([]byte("x")))
	st := StampOf(path)
	_ = Update(path, same([]byte("x")))
	if !st.Same(StampOf(path)) {
		t.Error("an unchanged file was written again")
	}
	_ = Update(path, same([]byte("y")))
	if st.Same(StampOf(path)) {
		t.Error("a change was not seen")
	}
}

func TestTryLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "locks", "a.lock")
	l, err := TryLock(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := TryLock(path); !errors.Is(err, ErrLocked) {
		t.Fatalf("second lock: %v, want ErrLocked", err)
	}
	if got := Holder(path); got != os.Getpid() {
		t.Errorf("Holder = %d", got)
	}
	l.Unlock()
	if _, err := os.Stat(path); err == nil {
		t.Error("the lock file was left behind")
	}
	l2, err := TryLock(path)
	if err != nil {
		t.Fatal(err)
	}
	l2.Unlock()
}

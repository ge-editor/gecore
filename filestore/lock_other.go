//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly || windows)

package filestore

import "os"

// lockFile: no locks here; the files are still replaced atomically.
func lockFile(*os.File) error { return nil }

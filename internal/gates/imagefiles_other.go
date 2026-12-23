//go:build !linux

package gates

import "io/fs"

// canExecute is not known here; true is the answer that narrows nothing.
func canExecute(string) bool { return true }

// fileOwner is not known here; WalkImage only runs in the image, on Linux.
func fileOwner(fs.FileInfo) (uid, gid uint32, rdev uint64, ok bool) { return 0, 0, 0, false }

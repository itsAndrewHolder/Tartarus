package gates

import (
	"io/fs"
	"syscall"
)

// canExecute reports whether this user may run the file or search the directory.
func canExecute(path string) bool {
	const xOK = 1
	return syscall.Access(path, xOK) == nil
}

// fileOwner is a file's user, group and device number.
func fileOwner(info fs.FileInfo) (uid, gid uint32, rdev uint64, ok bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, 0, false
	}
	return st.Uid, st.Gid, uint64(st.Rdev), true
}

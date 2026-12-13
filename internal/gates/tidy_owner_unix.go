//go:build unix

package gates

import (
	"os"
	"syscall"
)

// ownedByCurrentUser reports whether the current user owns the file, so a
// sweep never touches another user's temp directory.
func ownedByCurrentUser(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid()
}

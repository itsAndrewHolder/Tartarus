//go:build !unix

package gates

import "os"

// ownedByCurrentUser: the per-user temp directory of these systems holds only
// the current user's files.
func ownedByCurrentUser(os.FileInfo) bool { return true }

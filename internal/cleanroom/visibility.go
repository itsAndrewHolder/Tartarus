package cleanroom

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
)

// upstreamDirHashes holds the SHA-256 of each lower-case directory basename
// treated as an upstream reference checkout that must never reside inside the
// implementer workspace. Only hashes are kept so the public tree never names
// the projects; the list itself lives in the private clean-room records.
var upstreamDirHashes = map[string]bool{
	"e4ae0d3b6180c26ffc8ed8f5c98d5e8700088f8d032a5e777845ccbb3ecab037": true,
	"dec0f2b5eae9fb6f36d09badc867328617986704d64724f783432d947fa3beea": true,
	"0764caae46b916511e930ea6d038be344174261b9872fc94c12b7df12cc0091e": true,
	"088dbfbe049ae93c01ffc6f7803e68afd36d00cb3bb593eaeb8d1755b458f27e": true,
	"6a65c7903e9ab28b543386e841a4dfd967540741e57198d20f7cd0b6174438da": true,
}

// upstreamWordHashes extends upstreamDirHashes with further words (authors,
// alternate spellings) that public docs must not contain; see
// TestPublicTreeNamesNoUpstream.
var upstreamWordHashes = map[string]bool{
	"9709d3c9d3b648e871d85a0cb3bb4d8083485b311225cc9324a94129a4ea7cb0": true,
	"f9ec50fe2970ee2796b4a6bc25bda683e45dc871ab3815b3492668668866d382": true,
	"64c7addacc051918bcba3163ddcd77db50055fe03b29093751faf4e39b8a918b": true,
	"c0588b9ebd06d141fc57ee7e06c10ad180e7e2714cc4ddeeecdc9d8b2af6e279": true,
	// Pinned upstream commits identify the projects as surely as names.
	"6b4f73a7f5141f2f958c171e573484556ec14e2f6239c1b0d2499b7cb51cc33f": true,
	"1e3811610ab9cce747f490f501cae264c97e9799400240692314effa0b9090e8": true,
	"f80faa428cfb22c293d71901a62e583de5f5898b9c9c1ca858f4bd8855a99362": true,
}

// IsUpstreamDirName reports whether a directory basename is a known upstream
// reference checkout (compared case-insensitively by hash).
func IsUpstreamDirName(base string) bool {
	return upstreamDirHashes[hashWord(base)]
}

// IsUpstreamWord reports whether a word is a known upstream project, author or
// checkout name (compared case-insensitively by hash).
func IsUpstreamWord(word string) bool {
	k := hashWord(word)
	return upstreamDirHashes[k] || upstreamWordHashes[k]
}

func hashWord(w string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(w)))
	return hex.EncodeToString(sum[:])
}

// DefaultWorkspaceRoot returns TARTARUS_WORKSPACE_ROOT if set, else ~/Work.
func DefaultWorkspaceRoot() string {
	if v := strings.TrimSpace(os.Getenv("TARTARUS_WORKSPACE_ROOT")); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, "Work")
}

// IsInsideDir reports whether target resolves to root or a path inside root.
func IsInsideDir(root, target string) bool {
	if root == "" || target == "" {
		return false
	}
	absRoot, err1 := filepath.Abs(root)
	absTarget, err2 := filepath.Abs(target)
	if err1 != nil || err2 != nil {
		return false
	}
	if r, err := filepath.EvalSymlinks(absRoot); err == nil {
		absRoot = r
	}
	if t, err := filepath.EvalSymlinks(absTarget); err == nil {
		absTarget = t
	}
	absRoot = filepath.Clean(absRoot)
	absTarget = filepath.Clean(absTarget)
	if absTarget == absRoot {
		return true
	}
	return strings.HasPrefix(absTarget, absRoot+string(filepath.Separator))
}

// CheckVisibility returns violation messages if any explicit upstream path is
// inside workspaceRoot, or if a known upstream clone directory exists within
// depth 3 of workspaceRoot (excluding Tartarus/, .subagent-drafts/, and .git/).
func CheckVisibility(workspaceRoot string, upstreamPaths []string) []string {
	var violations []string
	if workspaceRoot == "" {
		return nil
	}
	for _, up := range upstreamPaths {
		if strings.TrimSpace(up) == "" {
			continue
		}
		if IsInsideDir(workspaceRoot, up) {
			violations = append(violations, "declared upstream path is inside implementer workspace ("+workspaceRoot+"): "+up)
		}
	}
	info, err := os.Stat(workspaceRoot)
	if err != nil || !info.IsDir() {
		return violations
	}
	absRoot, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return violations
	}
	if resolved, err := filepath.EvalSymlinks(absRoot); err == nil {
		absRoot = resolved
	}
	_ = filepath.WalkDir(absRoot, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || !d.IsDir() {
			return nil
		}
		if path == absRoot {
			return nil
		}
		rel, err := filepath.Rel(absRoot, path)
		if err != nil {
			return nil
		}
		parts := strings.Split(rel, string(filepath.Separator))
		base := d.Name()
		if base == ".git" || (len(parts) == 1 && (base == "Tartarus" || base == ".subagent-drafts")) {
			return filepath.SkipDir
		}
		if len(parts) > 3 {
			return filepath.SkipDir
		}
		if IsUpstreamDirName(base) {
			violations = append(violations, "upstream reference clone found inside implementer workspace ("+absRoot+"): "+path)
			return filepath.SkipDir
		}
		return nil
	})
	return violations
}

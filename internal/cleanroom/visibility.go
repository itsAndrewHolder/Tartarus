package cleanroom

import (
	"os"
	"path/filepath"
	"strings"
)

// KnownUpstreamNames are directory basenames treated as upstream reference
// checkouts that must never reside inside the implementer workspace.
var KnownUpstreamNames = map[string]bool{
	"jsmn":              true,
	"xr0":               true,
	"xr0-repo":          true,
	"bcon-sha256":       true,
	"crypto-algorithms": true,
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
		if KnownUpstreamNames[base] {
			violations = append(violations, "upstream reference clone found inside implementer workspace ("+absRoot+"): "+path)
			return filepath.SkipDir
		}
		return nil
	})
	return violations
}

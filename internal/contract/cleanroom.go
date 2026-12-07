package contract

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func validateCleanRoomConfig(sliceDir string, cfg *CleanRoomConfig, resolve bool) error {
	if cfg == nil {
		return nil
	}
	if err := validateCleanRoomPath(sliceDir, cfg.Spec, "clean_room.spec", resolve, true); err != nil {
		return err
	}
	if err := validateCleanRoomPath(sliceDir, cfg.EvidenceLog, "clean_room.evidence_log", resolve, false); err != nil {
		return err
	}
	if strings.TrimSpace(cfg.Upstream.Name) == "" {
		return fmt.Errorf("clean_room.upstream.name is required")
	}
	if strings.TrimSpace(cfg.Upstream.URL) == "" {
		return fmt.Errorf("clean_room.upstream.url is required")
	}
	if strings.TrimSpace(cfg.Upstream.Commit) == "" {
		return fmt.Errorf("clean_room.upstream.commit is required")
	}
	if strings.TrimSpace(cfg.Upstream.License) == "" {
		return fmt.Errorf("clean_room.upstream.license is required")
	}
	return nil
}

// cleanRoomBoundaryRoot returns the git repository root containing sliceDir if
// one exists, otherwise sliceDir itself. Clean-room spec and evidence paths may
// live in sliceDir (e.g. spec.md) or repo-level docs (e.g. ../../docs/specs/x.md),
// but must never escape the repository boundary.
func cleanRoomBoundaryRoot(sliceDir string) (string, error) {
	absSlice, err := filepath.Abs(sliceDir)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(absSlice); err == nil {
		absSlice = resolved
	}
	cur := absSlice
	for {
		if _, err := os.Stat(filepath.Join(cur, ".git")); err == nil {
			return cur, nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return absSlice, nil
		}
		cur = parent
	}
}

// resolve=false checks shape only (inside the sandbox, where the repository
// is not mounted); the host resolves the path against the repository root.
func validateCleanRoomPath(sliceDir, rel, field string, resolve, mustExist bool) error {
	if strings.TrimSpace(rel) == "" {
		return fmt.Errorf("%s is required", field)
	}
	if strings.ContainsRune(rel, '\x00') {
		return fmt.Errorf("%s %q contains NUL byte", field, rel)
	}
	if filepath.IsAbs(rel) {
		return fmt.Errorf("%s %q must be a relative path", field, rel)
	}
	if !resolve {
		base := filepath.Base(filepath.Clean(rel))
		if mustExist && (base == "." || base == ".." || strings.HasSuffix(rel, "/")) {
			return fmt.Errorf("%s %q must name a file, not a directory", field, rel)
		}
		return nil
	}
	root, err := cleanRoomBoundaryRoot(sliceDir)
	if err != nil {
		return fmt.Errorf("%s: resolve boundary: %w", field, err)
	}
	absSlice, err := filepath.Abs(sliceDir)
	if err != nil {
		return fmt.Errorf("%s: resolve sliceDir: %w", field, err)
	}
	if resolved, err := filepath.EvalSymlinks(absSlice); err == nil {
		absSlice = resolved
	}
	full := filepath.Clean(filepath.Join(absSlice, filepath.Clean(rel)))
	if full != root && !strings.HasPrefix(full, root+string(filepath.Separator)) {
		return fmt.Errorf("%s %q escapes repository boundary (%s)", field, rel, root)
	}
	if !mustExist {
		return nil
	}
	info, err := os.Stat(full)
	if err != nil {
		return fmt.Errorf("%s %q does not exist: %w", field, rel, err)
	}
	if info.IsDir() {
		return fmt.Errorf("%s %q must be a file, not a directory", field, rel)
	}
	if resolved, err := filepath.EvalSymlinks(full); err == nil {
		if resolved != root && !strings.HasPrefix(resolved, root+string(filepath.Separator)) {
			return fmt.Errorf("%s %q symlink escapes repository boundary (%s)", field, rel, root)
		}
	}
	return nil
}

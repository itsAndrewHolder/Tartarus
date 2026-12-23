package gates

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Automatic tidying (Andrew, 2026-12-11). Two stores grew without bound: the
// gate cache, whose entries are keyed by the image ID so every image rebuild
// orphans the previous set (23,681 entries, 5,614 older than a week), and
// temp directories that a killed run or a test left in the system temp dir
// (a RAM-backed tmpfs on many Linux hosts). `check` tidies both at most once
// a day (AutoTidy); `tartarus cleanup` tidies them on demand.
const (
	// GateCacheMaxAge evicts an entry not written or read for this long; a
	// cache hit refreshes the entry's modification time.
	GateCacheMaxAge = 14 * 24 * time.Hour
	// TempMaxIdle removes a Tartarus temp directory nothing has written to
	// for this long, unless a live process works inside it.
	TempMaxIdle = 12 * time.Hour
	// autoTidyInterval spaces the automatic runs.
	autoTidyInterval = 24 * time.Hour
	autoTidyStamp    = ".last-tidy"
)

// TidyResult counts what one sweep removed.
type TidyResult struct {
	Removed int
	Bytes   int64
}

// Sweep evicts cache entries (and leftover partial writes) whose modification
// time is older than maxAge.
func (c GateCache) Sweep(maxAge time.Duration, now time.Time) TidyResult {
	var res TidyResult
	if c.Dir == "" {
		return res
	}
	entries, err := os.ReadDir(c.Dir)
	if err != nil {
		return res
	}
	cutoff := now.Add(-maxAge)
	for _, e := range entries {
		name := e.Name()
		if !(strings.HasSuffix(name, ".json") || strings.HasPrefix(name, ".gate-")) {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() || !info.ModTime().Before(cutoff) {
			continue
		}
		if os.Remove(filepath.Join(c.Dir, name)) == nil {
			res.Removed++
			res.Bytes += info.Size()
		}
	}
	return res
}

// RunCacheMaxIdle removes a per-verification run cache (make verify-run,
// CP 7.17a) nothing has written to for this long: a verification takes
// about half an hour, and its own trap removes the cache when it ends.
const RunCacheMaxIdle = 48 * time.Hour

// RunCacheRoot is where make verify-run keeps its run caches.
func RunCacheRoot() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".cache", "tartarus", "runs")
}

// SweepRunCaches removes run-* directories under root whose directory and
// gates/ subdirectory were last written over maxIdle ago.
func SweepRunCaches(root string, maxIdle time.Duration, now time.Time) TidyResult {
	var res TidyResult
	if root == "" {
		return res
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return res
	}
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "run-") {
			continue
		}
		dir := filepath.Join(root, e.Name())
		newest := time.Time{}
		for _, p := range []string{dir, filepath.Join(dir, "gates")} {
			if info, err := os.Stat(p); err == nil && info.ModTime().After(newest) {
				newest = info.ModTime()
			}
		}
		if newest.IsZero() || now.Sub(newest) < maxIdle {
			continue
		}
		size := treeSize(dir)
		if os.RemoveAll(dir) == nil {
			res.Removed++
			res.Bytes += size
		}
	}
	return res
}

func treeSize(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

// tempDirPrefixes are the names Tartarus gives its temp directories
// (internal/gates MkdirTemp calls and the e2e build of a 0.4.0 CLI).
var tempDirPrefixes = []string{"tartarus-", "tartarus040-"}

func isTartarusTempName(name string) bool {
	for _, p := range tempDirPrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// SweepTempDirs removes the Tartarus temp directories under root that the
// current user owns, that nothing has written to for maxIdle, and that no
// live process works inside (its working directory or an open file; checked
// through /proc where it exists). Without /proc only the age decides, with
// twice the idle time.
func SweepTempDirs(root string, maxIdle time.Duration, now time.Time) TidyResult {
	var res TidyResult
	entries, err := os.ReadDir(root)
	if err != nil {
		return res
	}
	used, procOK := livePaths()
	if !procOK {
		maxIdle *= 2
	}
	cutoff := now.Add(-maxIdle)
	for _, e := range entries {
		if !e.IsDir() || !isTartarusTempName(e.Name()) {
			continue
		}
		dir := filepath.Join(root, e.Name())
		info, err := os.Lstat(dir)
		if err != nil || !info.IsDir() || !ownedByCurrentUser(info) {
			continue
		}
		newest, size := treeNewestAndSize(dir)
		if !newest.Before(cutoff) || pathInUse(dir, used) {
			continue
		}
		if os.RemoveAll(dir) == nil {
			res.Removed++
			res.Bytes += size
		}
	}
	return res
}

// treeNewestAndSize walks dir once: the newest modification time of any
// entry and the total size of its regular files.
func treeNewestAndSize(dir string) (time.Time, int64) {
	var newest time.Time
	var size int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if info.ModTime().After(newest) {
			newest = info.ModTime()
		}
		if info.Mode().IsRegular() {
			size += info.Size()
		}
		return nil
	})
	return newest, size
}

// livePaths lists the working directories and open files of every process
// this user can inspect. ok is false where /proc does not exist.
func livePaths() ([]string, bool) {
	procs, err := os.ReadDir("/proc")
	if err != nil {
		return nil, false
	}
	var out []string
	for _, p := range procs {
		if !p.IsDir() || strings.TrimLeft(p.Name(), "0123456789") != "" {
			continue
		}
		base := filepath.Join("/proc", p.Name())
		if cwd, err := os.Readlink(filepath.Join(base, "cwd")); err == nil {
			out = append(out, cwd)
		}
		fds, err := os.ReadDir(filepath.Join(base, "fd"))
		if err != nil {
			continue
		}
		for _, fd := range fds {
			if t, err := os.Readlink(filepath.Join(base, "fd", fd.Name())); err == nil && strings.HasPrefix(t, "/") {
				out = append(out, t)
			}
		}
	}
	return out, true
}

func pathInUse(dir string, used []string) bool {
	for _, u := range used {
		if u == dir || strings.HasPrefix(u, dir+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// AutoTidy runs both sweeps when the last run is older than a day. It is
// best-effort and silent: a failure never affects a verdict.
func AutoTidy(c GateCache, now time.Time) {
	if c.Dir == "" {
		return
	}
	stamp := filepath.Join(filepath.Dir(c.Dir), autoTidyStamp)
	if info, err := os.Stat(stamp); err == nil && now.Sub(info.ModTime()) < autoTidyInterval {
		return
	}
	if os.MkdirAll(filepath.Dir(stamp), 0o700) != nil {
		return
	}
	if f, err := os.Create(stamp); err == nil {
		_ = f.Close()
		_ = os.Chtimes(stamp, now, now)
	}
	c.Sweep(GateCacheMaxAge, now)
	ImageFilesStore{Dir: filepath.Join(filepath.Dir(c.Dir), "images")}.Sweep(GateCacheMaxAge, now)
	DefaultProofStore().Sweep(ProofStoreMaxAge, ProofStoreMaxBytes, now)
	ExecStore{Dir: filepath.Join(filepath.Dir(c.Dir), "exec")}.Sweep(ExecStoreMaxAge, now)
	SweepRunCaches(RunCacheRoot(), RunCacheMaxIdle, now)
	SweepTempDirs(os.TempDir(), TempMaxIdle, now)
}

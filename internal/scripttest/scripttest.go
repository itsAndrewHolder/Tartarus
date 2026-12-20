// Package scripttest is for Go tests that start a repo script (CP 8.27b).
//
// Go replays a package's test result while the files its tests opened and the
// environment they read are unchanged. It sees only what the test process
// itself opens: a script's own reads are invisible to it, so a test that just
// starts a script can replay an old pass although the script changed. Stage
// closes that gap: it copies the script and everything the script reads into
// a fresh directory, and the script runs there. The copy is the declaration
// (the test process opens every file), and a path left out is missing for the
// script as well. A test whose inputs cannot be declared calls NeverReplay.
package scripttest

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Stage copies each repo path (a file, a directory tree or a glob, relative to
// root, the repo's root as seen from the test's package) to the same place in
// a fresh directory, scripts still executable, and returns that directory. A
// path or glob that matches nothing fails the test.
func Stage(tb testing.TB, root string, paths ...string) string {
	tb.Helper()
	dst := tb.TempDir()
	for _, p := range paths {
		p = filepath.FromSlash(p)
		// Glob reads the directory through os, so a new match counts as a
		// change too.
		hits, err := filepath.Glob(filepath.Join(root, p))
		if err != nil || len(hits) == 0 {
			tb.Fatalf("scripttest: %s matches nothing in the repo (%v)", p, err)
		}
		for _, hit := range hits {
			if err := copyTree(root, hit, dst); err != nil {
				tb.Fatalf("scripttest: copy %s: %v", p, err)
			}
		}
	}
	return dst
}

func copyTree(root, src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		out := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		info, err := os.Stat(p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		return os.WriteFile(out, data, info.Mode().Perm())
	})
}

// Run runs argv in dir within limit and requires exit 0 and want in the
// output.
func Run(tb testing.TB, dir string, limit time.Duration, want string, argv ...string) {
	tb.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil || !bytes.Contains(out, []byte(want)) {
		tb.Fatalf("%v: %v\n%s", argv, err, out)
	}
	tb.Logf("%s", bytes.TrimSpace(out))
}

// NeverReplay makes Go run the calling test's package every time instead of
// replaying a pass: for a test that depends on something Go cannot key on (a
// Docker image, the whole repo). It declares an input that is never the same
// twice: /proc/self/stat as the go command sees it, whose inode, and so whose
// modification time, is new in every process. Go keys only on paths written
// as inside the module, so the path starts at the package directory and
// climbs out of it. TestReplay holds this to the installed Go.
func NeverReplay(tb testing.TB) {
	tb.Helper()
	wd, err := os.Getwd()
	if err != nil {
		tb.Fatal(err)
	}
	p := wd + strings.Repeat("/..", strings.Count(wd, "/")+1) + "/proc/self/stat"
	if _, err := os.Stat(p); err != nil {
		tb.Fatalf("scripttest: NeverReplay needs Linux's /proc: %v", err)
	}
}

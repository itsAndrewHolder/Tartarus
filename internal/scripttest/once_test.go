package scripttest

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func init() { Once("internal/scripttest") }

// TestOnce starts this test binary, and a copy of it under another name, from
// within itself: both stop before a test runs. -test.run=^$ keeps the child
// harmless should Once ever fail to stop it.
func TestOnce(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(t.TempDir(), "L4-gcc-O2")
	if err := os.WriteFile(copied, b, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, bin := range []string{self, copied} {
		out, err := exec.Command(bin, "-test.run=^$").CombinedOutput()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != onceExit || !strings.Contains(string(out), "started from within themselves") {
			t.Errorf("%s started from within itself: %v, want exit %d\n%s", filepath.Base(bin), err, onceExit, out)
		}
	}
	// Another package's tests above this one are no reason to stop.
	cmd := exec.Command(self, "-test.run=^$")
	cmd.Env = append(os.Environ(), insideEnv+"=internal/scripttest2 cmd/other")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("started from another package's tests: %v\n%s", err, out)
	}
}

// TestOnceIsEverywhere: every package with tests calls Once. Which of them
// start programs is not asked: many do it through another package.
func TestOnceIsEverywhere(t *testing.T) {
	once := map[string]bool{}
	root := filepath.Join("..", "..")
	for _, top := range []string{"cmd", "internal", "scripts", "core", "docs"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && d.Name() == "testdata" {
				return fs.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(p, "_test.go") {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, filepath.Dir(p))
			if err != nil {
				return err
			}
			dir := filepath.ToSlash(rel)
			once[dir] = once[dir] || strings.Contains(string(b), `Once("`+dir+`")`)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for dir, ok := range once {
		if !ok {
			t.Errorf("%s has tests, but none of its test files calls scripttest.Once(%q) from init", dir, dir)
		}
	}
	if len(once) < 20 {
		t.Errorf("only %d packages with tests found: the search is broken", len(once))
	}
}

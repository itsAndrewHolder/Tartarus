package scripttest

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// TestReplay holds Stage and NeverReplay to the installed Go's test cache, in
// a module of its own: a staged script's test replays while nothing changed
// and runs again after the script, a file the script reads or the glob's set
// of files changed; a NeverReplay test never replays.
func TestReplay(t *testing.T) {
	if _, err := os.Stat("/proc/self/stat"); err != nil {
		t.Skip("NeverReplay is Linux only")
	}
	mod := t.TempDir()
	old := time.Now().Add(-time.Hour) // Go never stores a result whose input is under 2 s old
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(mod, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		old = old.Add(time.Second)
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	self, err := os.ReadFile("scripttest.go")
	if err != nil {
		t.Fatal(err)
	}
	write("go.mod", "module replay.invalid\n\ngo 1.21\n")
	write("scripttest/scripttest.go", string(self))
	write("scripts/run.sh", "cat data/a*.txt\necho ok\n")
	write("data/a1.txt", "one\n")
	const testFile = "package %s\n\nimport (\n\t\"testing\"\n\t\"time\"\n\n\t\"replay.invalid/scripttest\"\n)\n\nfunc TestIt(t *testing.T) {\n%s}\n"
	body := func(pkg, stmts string) string {
		return strings.Replace(strings.Replace(testFile, "%s", pkg, 1), "%s", stmts, 1)
	}
	const runIt = "\tdir := scripttest.Stage(t, \"..\", \"scripts\", \"data/a*.txt\")\n\tscripttest.Run(t, dir, time.Minute, \"ok\", \"sh\", \"scripts/run.sh\")\n"
	write("staged/it_test.go", body("staged", runIt))
	write("never/it_test.go", body("never", runIt+"\tscripttest.NeverReplay(t)\n"))

	replayed := func(pkg string) bool {
		t.Helper()
		cmd := exec.Command("go", "test", "./"+pkg)
		cmd.Dir = mod
		cmd.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GO111MODULE=on")
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), "ok") {
			t.Fatalf("go test ./%s: %v\n%s", pkg, err, out)
		}
		return strings.Contains(string(out), "(cached)")
	}
	step := func(pkg, what string, want bool) {
		t.Helper()
		if got := replayed(pkg); got != want {
			t.Errorf("%s: %s: replayed = %v, want %v", pkg, what, got, want)
		}
	}
	step("staged", "first run", false)
	step("staged", "nothing changed", true)
	write("scripts/run.sh", "cat data/a*.txt\necho ok # edited\n")
	step("staged", "the script changed", false)
	step("staged", "nothing changed since", true)
	write("data/a1.txt", "two\n")
	step("staged", "a file the script reads changed", false)
	write("data/a2.txt", "new\n")
	step("staged", "a file the glob matches was added", false)
	step("staged", "nothing changed after that", true)
	step("never", "first run", false)
	step("never", "nothing changed", false)
	step("never", "nothing changed, third run", false)
}

// repoScript matches a Go expression naming the repo's own scripts folder from
// a test's package: the literal "../../scripts/..." or a Join ending there.
var repoScript = regexp.MustCompile(`"(\.\./)+scripts[/"]|Join\(("\.\.", *)+"scripts"`)

// scriptName matches a string that is a script's path from the repo's root, for
// a test that sets the command's directory to the root instead.
var scriptName = regexp.MustCompile(`"scripts/[^" ]+"`)

// TestScriptsAreStaged: a test that starts a script from the repo's own
// scripts folder, not from a Stage copy, could replay an old pass after the
// script changed. No test file may name that folder by a path out of its
// package, and one that names a script from the repo's root calls Stage or
// NeverReplay.
func TestScriptsAreStaged(t *testing.T) {
	for _, s := range []string{`exec.Command("../../scripts/a.sh")`, `filepath.Join("..", "..", "scripts", "a.sh")`, `filepath.Abs("../scripts/a.sh")`} {
		if !repoScript.MatchString(s) {
			t.Fatalf("the pattern misses %s", s)
		}
	}
	var bad []string
	for _, top := range []string{"../../cmd", "../../internal"} {
		err := filepath.WalkDir(top, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, "_test.go") || strings.HasSuffix(p, "internal/scripttest/scripttest_test.go") {
				return err
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			declares := strings.Contains(string(data), "scripttest.Stage(") || strings.Contains(string(data), "scripttest.NeverReplay(")
			for i, line := range strings.Split(string(data), "\n") {
				if repoScript.MatchString(line) || !declares && scriptName.MatchString(line) {
					bad = append(bad, fmt.Sprintf("%s:%d: %s", p, i+1, strings.TrimSpace(line)))
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(bad) > 0 {
		t.Fatalf("run scripts from a scripttest.Stage copy, so Go sees what they read:\n%s", strings.Join(bad, "\n"))
	}
}

// Package closescripts runs the test suites of the scripts that close a card.
package closescripts

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/scripttest"
)

func init() { scripttest.Once("internal/closescripts") }

// TestCloseScripts (CP 9.13c) runs the four suites no test, make target or CI
// job started: they ran only when someone remembered to. image-tests is the
// suite of the script that does the same for the tests that need the image.
func TestCloseScripts(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		reads      []string
	}{
		{"checkpoint-close", "checkpoint-close: all tests passed", []string{"docs", "docker/image-budget.json"}},
		{"drift-check", "drift-check: all tests passed", nil},
		{"report-scripts", "report-scripts: all tests passed", nil},
		{"strictness-check", "test-strictness-check: all tests passed", nil},
		{"image-tests", "test-image-tests: all tests passed", nil},
		{"shellcheck", "test-shellcheck: all tests passed", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := scripttest.Stage(t, "../..", append([]string{"scripts"}, tc.reads...)...)
			scripttest.Run(t, dir, 5*time.Minute, tc.want, "bash", "scripts/test-"+tc.name+".sh")
		})
	}
}

// TestStandaloneScripts (CP 9.13c): scripts that prove a finished card's
// criterion and that only its own Verify block started.
func TestStandaloneScripts(t *testing.T) {
	inside := t.TempDir()
	for _, tc := range []struct {
		name string
		argv []string
		fail bool
		want string
	}{
		{"asm-inventory", []string{"scripts/asm-inventory.sh"}, false, "asm-inventory: "},                                                                                                                // CP 6.10a, 8.21c
		{"asm-inventory-cap", []string{"scripts/asm-inventory.sh", "--max-files", "1"}, true, "asm-inventory"},                                                                                           // CP 8.21c
		{"plan-coherence", []string{"scripts/plan-coherence.sh", "--self-test"}, false, "plan-coherence self-test: pass"},                                                                                // CP 8.21g
		{"banned-includes", []string{"scripts/check-banned-includes.sh", "--self-test"}, false, "self-test OK"},                                                                                          // CP 8.21
		{"banned-includes-repo", []string{"scripts/check-banned-includes.sh", "core", "include", "examples"}, false, " 0 finding(s), 0 error(s)"},                                                        // CP 8.21
		{"named-test", []string{"scripts/named-test.sh", "./internal/version", "TestGeneratedMatchesVERSION"}, false, ""},                                                                                // CP 9.19a
		{"named-test-none", []string{"scripts/named-test.sh", "./internal/version", "TestNobody"}, true, "TestNobody of ./internal/version DID NOT RUN"},                                                 // CP 9.19a
		{"visibility-outside", []string{"scripts/check-cleanroom-visibility.sh", "--workspace", inside, "--upstream", "/nonexistent/elsewhere"}, false, "cleanroom-visibility: PASS"},                    // CP 4.0a
		{"visibility-inside", []string{"scripts/check-cleanroom-visibility.sh", "--workspace", inside, "--upstream", filepath.Join(inside, "upstream")}, true, "FAIL: declared upstream path is inside"}, // CP 4.0a
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			runScript(t, "../..", tc.fail, tc.want, tc.argv...)
		})
	}
	// CP 2.12: the shrink-only check fails once a list gains an entry.
	t.Run("shrink-only", func(t *testing.T) {
		dir := scripttest.Stage(t, "../..", "scripts/check-shrink-only.sh", "docs/misra/own-findings.json")
		git := func(args ...string) {
			t.Helper()
			cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
			cmd.Dir = dir
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
		git("init", "-q")
		git("add", "-A")
		git("commit", "-qm", "base")
		check := []string{"scripts/check-shrink-only.sh", "docs/misra/own-findings.json"}
		runScript(t, dir, false, "check-shrink-only: PASS", check...)
		path := filepath.Join(dir, "docs/misra/own-findings.json")
		var list map[string]any
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &list); err != nil {
			t.Fatal(err)
		}
		entries, _ := list["entries"].([]any)
		list["entries"] = append(entries, map[string]any{"guideline": "Rule 17.2", "file": "include/new.c", "note": "seeded"})
		if raw, err = json.Marshal(list); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		runScript(t, dir, true, "GREW Rule 17.2 include/new.c (seeded): 0 -> 1", check...)
	})
}

// TestLintRuntimesNeedsAnAnswer (CP 9.13h): a tool that dies or prints nothing
// in the container fails lint-runtimes; it once left no finding and passed.
func TestLintRuntimesNeedsAnAnswer(t *testing.T) {
	const answers = "case \"$*\" in *--addon=misra*) printf '<results version=\"2\"><errors></errors></results>' ;; *) echo '[]'; for f; do :; done; echo \"{\\\"judged\\\": [\\\"/src/$f\\\"]}\" ;; esac"
	for _, tc := range []struct {
		name, container, want string
		argv                  []string
		reader                string // bin/tartarus misra-findings
	}{
		{"lint_killed", "exit 137", "fx/a.c: tartarus-lint gave no answer (exit 137)", []string{"--dir", "fx"}, ""},
		{"lint_silent", "exit 0", "fx/a.c: tartarus-lint gave no answer (exit 0)", []string{"--dir", "fx"}, ""},
		{"lint_dies_after_output", "echo '[]'; exit 137", "fx/a.c: tartarus-lint gave no answer (exit 137)", []string{"--dir", "fx"}, ""},
		{"lint_failed_without_a_finding", "echo '[] {\"judged\": [\"/src/fx/a.c\"]}'; exit 1", "did not return a list of findings about it that fits its exit 1", []string{"--dir", "fx"}, ""},
		{"lint_null", "echo 'null {\"judged\": [\"/src/fx/a.c\"]}'", "did not return a list of findings about it that fits its exit 0", []string{"--dir", "fx"}, ""},
		{"lint_no_list", "echo '{} {\"judged\": [\"/src/fx/a.c\"]}'", "did not return a list of findings about it that fits its exit 0", []string{"--dir", "fx"}, ""},
		{"lint_other_file", "echo '[] {\"judged\": [\"/src/fx/b.c\"]}'", "did not return a list of findings about it that fits its exit 0", []string{"--dir", "fx"}, ""},
		{"lint_names_no_file", "echo '[]'", "did not return a list of findings about it that fits its exit 0", []string{"--dir", "fx"}, ""},
		{"cppcheck_cut_short", strings.Replace(answers, "</errors></results>", "", 1), "cppcheck gave no answer", nil, ""},
		{"cppcheck_killed", strings.Replace(answers, ";; *)", "; exit 137 ;; *)", 1), "cppcheck gave no answer", nil, ""},
		{"cppcheck_unread", answers, "the answer of cppcheck cannot be read", nil, "exit 2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := scripttest.Stage(t, repo, "scripts/lint-runtimes.sh", "docs/misra/own-findings.json")
			for name, text := range map[string]string{
				"scripts/docker-bounded.sh": "#!/bin/sh\n" + tc.container + "\n", "bin/tartarus": "#!/bin/sh\ncat >/dev/null\n" + tc.reader + "\n", "include/a.c": "int a;\n", "arch/t.h": "\n", "scripts/runtime-sources.txt": "lint include/a.c\n", "fx/a.c": "int a;\n",
			} {
				if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			runScript(t, dir, true, tc.want, append([]string{"scripts/lint-runtimes.sh"}, tc.argv...)...)
			// CP 9.13i: a runtime file that the list does not name stops the default run.
			if tc.argv == nil {
				if err := os.WriteFile(filepath.Join(dir, "arch", "new.c"), []byte("int b;\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				runScript(t, dir, true, "differ:\narch/new.c", "scripts/lint-runtimes.sh")
			}
		})
	}
}

func runScript(t *testing.T, dir string, fail bool, want string, argv ...string) {
	t.Helper()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if _, exited := err.(*exec.ExitError); err != nil && !exited {
		t.Fatal(err)
	}
	if (err != nil) != fail || !strings.Contains(string(out), want) {
		t.Fatalf("%v: %v, want failure %v and %q:\n%s", argv, err, fail, want, out)
	}
}

// repo is the repository root. Nothing is started from it.
const repo = "../.."

// TestEveryScriptSuiteRuns: each scripts/test-*.sh is started by a Go test or
// by CI, so a new suite cannot be left out.
func TestEveryScriptSuiteRuns(t *testing.T) {
	suites, err := filepath.Glob(filepath.Join(repo, "scripts", "test-*.sh"))
	if err != nil || len(suites) < 13 {
		t.Fatalf("%d suites (%v)", len(suites), err)
	}
	var src strings.Builder
	files, _ := filepath.Glob("../../*/*/*_test.go")
	ci, _ := filepath.Glob("../../.github/workflows/*.yml")
	for _, f := range append(files, ci...) {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src.Write(raw)
	}
	for i, s := range suites {
		suites[i] = filepath.Base(s)
	}
	if left := notStarted(suites, src.String()); len(left) > 0 {
		t.Errorf("no Go test and no CI job starts %v", left)
	}
	if left := notStarted([]string{"test-install.sh", "test-brand-new.sh"}, "run: scripts/"+"test-install.sh"); !slices.Equal(left, []string{"test-brand-new.sh"}) {
		t.Errorf("failing example: got %v", left)
	}
}

func notStarted(suites []string, src string) []string {
	started := map[string]bool{}
	for _, m := range regexp.MustCompile(`scripts/(test-[a-z-]+\.sh)`).FindAllStringSubmatch(src, -1) {
		started[m[1]] = true
	}
	// TestCloseScripts names its suites without the prefix.
	for _, m := range regexp.MustCompile(`(?m)^\t\t\{"([a-z-]+)", "[a-z-]+: all tests passed", `).FindAllStringSubmatch(src, -1) {
		started["test-"+m[1]+".sh"] = true
	}
	return slices.DeleteFunc(slices.Clone(suites), func(s string) bool { return started[s] })
}

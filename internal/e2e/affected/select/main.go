// Command select prints the go test -run pattern of the E2E tests a change
// reaches (CP 7.19b, CP 7.19e; make test-e2e-affected BASE=<commit>). The
// change is every path that differs between BASE and the working tree
// (committed, staged or not, deleted, renamed on both sides) plus untracked
// files. Code is judged by the closure table committed at BASE against a
// fresh walk of the working tree, every other path by the data map. It
// prints "." for the whole suite and an empty line when no test is reached,
// and explains the choice on stderr.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/closure"
	"github.com/itsAndrewHolder/Tartarus/internal/e2e/affected"
)

func main() {
	base := flag.String("base", "", "commit the change is measured from (required)")
	mapFile := flag.String("map", "internal/e2e/affected.json", "affected-test map")
	flag.Parse()
	if *base == "" {
		fmt.Fprintln(os.Stderr, "select: --base <commit> is required")
		os.Exit(2)
	}
	m, err := affected.Load(*mapFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, "select:", err)
		os.Exit(2)
	}
	changed, err := changedPaths(*base)
	if err != nil {
		fmt.Fprintln(os.Stderr, "select:", err)
		os.Exit(2)
	}
	code, err := codeTables(*base)
	if err != nil {
		// A tree that does not type-check (an edit loop) cannot be walked:
		// run the whole suite rather than nothing.
		fmt.Fprintf(os.Stderr, "e2e-affected: closure walk of the working tree failed (%v); whole suite\n", err)
		fmt.Println(".")
		return
	}
	sel := m.SelectCode(changed, code)
	if len(sel.CodePaths) > 0 {
		fmt.Fprintf(os.Stderr, "e2e-affected: %d changed code paths, %d changed declarations\n", len(sel.CodePaths), len(sel.ChangedUnits))
	}
	switch {
	case sel.All:
		why := append(append([]string(nil), sel.Uncovered...), sel.AllBy...)
		if len(why) > 5 {
			why = append(why[:5], fmt.Sprintf("and %d more", len(why)-5))
		}
		fmt.Fprintf(os.Stderr, "e2e-affected: %d changed paths since %s; whole suite (uncovered: %d, whole-suite rules: %d: %s)\n",
			len(changed), *base, len(sel.Uncovered), len(sel.AllBy), strings.Join(why, ", "))
	case len(sel.Tests) == 0:
		fmt.Fprintf(os.Stderr, "e2e-affected: %d changed paths since %s; no E2E test reads them\n", len(changed), *base)
	default:
		fmt.Fprintf(os.Stderr, "e2e-affected: %d changed paths since %s; %d tests: %s\n",
			len(changed), *base, len(sel.Tests), strings.Join(sel.Tests, " "))
	}
	fmt.Println(sel.RunPattern())
}

// codeTables is the closure table committed at base (nil when base has
// none or another schema) and a fresh walk of the working tree.
func codeTables(base string) (*affected.Code, error) {
	head, err := closure.Generate(".", closure.Options{})
	if err != nil {
		return nil, err
	}
	code := &affected.Code{Head: head}
	raw, err := gitBytes("show", base+":"+closure.GeneratedJSON)
	if err != nil {
		fmt.Fprintf(os.Stderr, "e2e-affected: no closure table at %s; any code path selects the whole suite\n", base)
		return code, nil
	}
	if code.Base, err = closure.Parse(raw); err != nil {
		fmt.Fprintf(os.Stderr, "e2e-affected: closure table at %s unreadable (%v); any code path selects the whole suite\n", base, err)
		code.Base = nil
	}
	return code, nil
}

func gitBytes(args ...string) ([]byte, error) {
	var stderr bytes.Buffer
	cmd := exec.Command("git", args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

func changedPaths(base string) ([]string, error) {
	diff, err := git("diff", "--name-only", "--no-renames", base, "--")
	if err != nil {
		return nil, err
	}
	untracked, err := git("ls-files", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, l := range append(diff, untracked...) {
		if l != "" && !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	sort.Strings(out)
	return out, nil
}

func git(args ...string) ([]string, error) {
	var stderr bytes.Buffer
	cmd := exec.Command("git", args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return strings.Split(strings.TrimRight(string(out), "\n"), "\n"), nil
}

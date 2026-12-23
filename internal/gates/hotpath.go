package gates

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/confine"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

// Refusal reasons for a requested t_hot_assert deletion (CP 6.8).
const (
	ReasonUnused      = "removal_would_leave_unused"
	ReasonBreaksBuild = "removal_breaks_build"
)

// hotpathWarnFlags make gcc report every declaration a deletion can orphan:
// objects, parameters, static functions, local typedefs and labels (the
// paraphrased Rules 2.2, 2.3, 2.6 and 2.7).
var hotpathWarnFlags = []string{"-c", "-Wall", "-Wextra", "-Wunused", "-Wunused-parameter",
	"-Wunused-but-set-variable", "-Wunused-but-set-parameter", "-Wunused-function", "-Wunused-local-typedefs",
	"-Wunused-label", "-Wempty-body"}

var reDiagColumn = regexp.MustCompile(`^([^:]+:\d+):\d+: `)

var reQuotedName = regexp.MustCompile("[‘'`]([A-Za-z_][A-Za-z0-9_]*)[’']")

// syntaxWarnings compiles one lowered translation unit and returns its
// diagnostic lines (warnings and errors), with the scratch path removed.
func syntaxWarnings(ctx context.Context, scratch, name string, body []byte, flags []string) ([]string, bool, error) {
	path := filepath.Join(scratch, name)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		return nil, false, err
	}
	cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	// A real compile (not -fsyntax-only): gcc reports unused static
	// functions only from its middle end.
	args := append(append(slices.Clone(flags), hotpathWarnFlags...), "-o", filepath.Join(scratch, "trial.o"), path)
	cmd := exec.CommandContext(cctx, "gcc", args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := confine.Run(ctx, cmd)
	broken := err != nil
	if cctx.Err() != nil {
		return nil, false, fmt.Errorf("hot-path trial compile of %s timed out", name)
	}
	var lines []string
	for _, l := range strings.Split(out.String(), "\n") {
		if strings.Contains(l, "warning:") || strings.Contains(l, "error:") {
			// Drop the column: a deletion may shift columns on its own line.
			lines = append(lines, reDiagColumn.ReplaceAllString(strings.ReplaceAll(l, path, name), "$1: "))
		}
	}
	return lines, broken, nil
}

// labelBefore returns the label that labels the statement starting at
// line/column of src, or "".
func labelBefore(src []byte, line, column int) string {
	off := 0
	for l := 1; l < line && off < len(src); l++ {
		i := strings.IndexByte(string(src[off:]), '\n')
		if i < 0 {
			return ""
		}
		off += i + 1
	}
	off += column - 1
	if off > len(src) {
		return ""
	}
	i := off
	for i > 0 && strings.ContainsRune(" \t\r\n", rune(src[i-1])) {
		i--
	}
	if i == 0 || src[i-1] != ':' {
		return ""
	}
	i--
	for i > 0 && strings.ContainsRune(" \t", rune(src[i-1])) {
		i--
	}
	end := i
	for i > 0 && (src[i-1] == '_' || (src[i-1] >= 'a' && src[i-1] <= 'z') || (src[i-1] >= 'A' && src[i-1] <= 'Z') || (src[i-1] >= '0' && src[i-1] <= '9')) {
		i--
	}
	name := string(src[i:end])
	if name == "" || name == "default" || (name[0] >= '0' && name[0] <= '9') {
		return ""
	}
	j := i
	for j > 0 && strings.ContainsRune(" \t\r\n", rune(src[j-1])) {
		j--
	}
	if j > 0 && !strings.ContainsRune(";{}", rune(src[j-1])) {
		return "" // case constant, ?: arm or bit-field width
	}
	return name
}

// hotpathDeletions decides which requested sites of one source file may be
// deleted: each candidate is deleted alone and the file recompiled; a label
// on the statement, a new unused-declaration warning or any new diagnostic
// keeps the site (CP 6.8 refusal rule).
func hotpathDeletions(ctx context.Context, path, rel string, body, baseline []byte, found []sites.Site, flags []string,
	salts map[string]int, hp *hotpathRequest) (map[uint32]bool, error) {
	var cands []sites.Site
	for _, site := range found {
		if site.Kind == "hot" && hp.del[site.ID] {
			cands = append(cands, site)
		}
	}
	if len(cands) == 0 {
		return nil, nil
	}
	scratch, err := os.MkdirTemp("", "tartarus-hotpath-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(scratch)
	name := filepath.Base(path)
	before, broken, err := syntaxWarnings(ctx, scratch, name, baseline, flags)
	if err != nil {
		return nil, err
	}
	if broken {
		return nil, fmt.Errorf("hot-path baseline of %s does not compile: %s", rel, strings.Join(before, "; "))
	}
	accepted := map[uint32]bool{}
	var order []sites.Site
	for _, site := range cands {
		id := fmt.Sprintf("%08x", site.ID)
		if label := labelBefore(body, site.Line, site.Column); label != "" {
			hp.kept[id] = opencode.KeptSite{Reason: ReasonUnused, Unused: []string{label}}
			continue
		}
		trial, _, err := opencode.DeleteAndOpenCodeAssertFile(ctx, path, rel, body, flags, salts, map[uint32]bool{site.ID: true}, true)
		if err != nil {
			return nil, err
		}
		unused, broken, err := trialDelta(ctx, scratch, name, trial, flags, before)
		if err != nil {
			return nil, err
		}
		switch {
		case len(unused) > 0:
			hp.kept[id] = opencode.KeptSite{Reason: ReasonUnused, Unused: unused}
		case broken:
			hp.kept[id] = opencode.KeptSite{Reason: ReasonBreaksBuild}
		default:
			accepted[site.ID] = true
			order = append(order, site)
		}
	}
	// Each site was tried alone; two sites may each keep a declaration alive
	// for the other. Re-check the joint deletion and give back the latest
	// accepted site until it is clean.
	for len(order) > 0 {
		trial, _, err := opencode.DeleteAndOpenCodeAssertFile(ctx, path, rel, body, flags, salts, accepted, true)
		if err != nil {
			return nil, err
		}
		unused, broken, err := trialDelta(ctx, scratch, name, trial, flags, before)
		if err != nil {
			return nil, err
		}
		if len(unused) == 0 && !broken {
			break
		}
		last := order[len(order)-1]
		order = order[:len(order)-1]
		delete(accepted, last.ID)
		k := opencode.KeptSite{Reason: ReasonUnused, Unused: unused}
		if len(unused) == 0 {
			k = opencode.KeptSite{Reason: ReasonBreaksBuild}
		}
		hp.kept[fmt.Sprintf("%08x", last.ID)] = k
	}
	return accepted, nil
}

// trialDelta compiles a trial body and returns the names it newly leaves
// unused and whether it adds any other diagnostic or fails to compile.
func trialDelta(ctx context.Context, scratch, name string, trial []byte, flags, before []string) ([]string, bool, error) {
	after, broken, err := syntaxWarnings(ctx, scratch, name, trial, flags)
	if err != nil {
		return nil, false, err
	}
	var unused []string
	for _, l := range after {
		if slices.Contains(before, l) {
			continue
		}
		if strings.Contains(l, "unused") || strings.Contains(l, "not used") {
			if m := reQuotedName.FindStringSubmatch(l); m != nil {
				if !slices.Contains(unused, m[1]) {
					unused = append(unused, m[1])
				}
				continue
			}
		}
		broken = true
	}
	sort.Strings(unused)
	return unused, broken, nil
}

// HotpathOverlay is AssertionOverlay for `export --release-hotpath`: it
// deletes the requested t_hot_assert sites of the slice (never a t_assert,
// never a dependency's site) before open-coding the survivors, and reports
// the deletions and the refusals.
func HotpathOverlay(ctx context.Context, dir string, m *contract.Manifest, del []string) (opencode.Overlay, error) {
	hp := &hotpathRequest{del: map[uint32]bool{}, removed: map[string]sites.Site{}, kept: map[string]opencode.KeptSite{}}
	for _, id := range del {
		var v uint32
		if _, err := fmt.Sscanf(id, "%08x", &v); err != nil || fmt.Sprintf("%08x", v) != id {
			return opencode.Overlay{}, fmt.Errorf("invalid site id %q", id)
		}
		hp.del[v] = true
	}
	overlay, err := assertionOverlay(ctx, dir, m, hp)
	if err != nil {
		return overlay, err
	}
	overlay.Removed = hp.removed
	overlay.Kept = hp.kept
	return overlay, nil
}

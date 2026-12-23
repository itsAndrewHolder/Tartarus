package export

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

// TestJoinedFormOfEveryCore compares the joined file of every core with the
// files it was made from, as the compiler reads them (CP 9.13f), on the host's
// lane, on SPARC and on 16-bit DOS. It needs no sandbox: t_assert stays a call
// here in both forms.
func TestJoinedFormOfEveryCore(t *testing.T) {
	manifests, err := filepath.Glob(filepath.Join("..", "..", "core", "*", "tartarus.json"))
	if err != nil || len(manifests) < 32 {
		t.Fatalf("%d manifests under core/ (%v)", len(manifests), err)
	}
	for _, m := range manifests {
		dir := filepath.Dir(m)
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()
			for _, lane := range []string{lanes.HostLane, "sparc-user", lanes.LaneDOS16} {
				_, err := Export(Options{SliceDir: dir, OutDir: t.TempDir(), Version: "9", Verify: true, Lane: lane,
					OpenCode: func() (opencode.Overlay, error) {
						return opencode.Overlay{Table: sites.NewTable(filepath.Base(dir))}, nil
					},
					InlineScan: func() ([]InlineFunc, error) { return nil, nil }})
				// A lane without a version of the assembly is refused
				// (TestExportOtherLanes has the list).
				if ee := (*ExportError)(nil); err != nil && !(errors.As(err, &ee) && ee.RuleID == "T-EXPORT-ASM") {
					t.Errorf("%s: %v", lane, err)
				}
			}
		})
	}
}

// TestSystemHeaderReadAnotherWay: a feature macro of one file (such as
// _GNU_SOURCE before <stdlib.h>) changes what the system declares.
func TestSystemHeaderReadAnotherWay(t *testing.T) {
	read := func(name, decl string) readUnit {
		items, _ := readItems("t_u32 aa_f(void) { return (t_u32)strtol(s, NULL, 0); }", func(int) bool { return false })
		return readUnit{slice: "aa", file: name, items: items, system: map[string]map[string]bool{"strtol": {decl: true}, "abs": {name: true}}}
	}
	plain, other := "long strtol ( ) ;", `long strtol ( ) __asm__ ( "strtol2" ) ;`
	if err := sameItems(read("joined.c", plain), []readUnit{read("aa.c", plain)}); err != nil {
		t.Errorf("the same declaration, and another of a name that nothing uses: %v", err)
	}
	if err := sameItems(read("joined.c", plain), []readUnit{read("aa.c", other)}); err == nil || !strings.Contains(err.Error(), "uses strtol of a system header") {
		t.Errorf("another declaration: %v", err)
	}
}

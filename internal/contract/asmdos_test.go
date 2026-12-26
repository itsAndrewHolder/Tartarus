package contract

import (
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// TestDOSAsmNames (CP 9.14): the 16-bit large model and the 32-bit flat model
// are two calling conventions, so a .asm file names its own, the two stand side
// by side, and they may stand beside the .S files of the other machines.
func TestDOSAsmNames(t *testing.T) {
	six := []string{"demo.c", "t.x86_64.S", "t.i386.S", "t.sparc.S", "t.sparc64.S", "t.dos16.asm", "t.dos32.asm"}
	for name, tc := range map[string]struct {
		sources []string
		targets []string
		want    string // "" is accepted
	}{
		"beside .S":             {six, nil, ""},
		"DOS alone":             {[]string{"demo.c", "t.dos16.asm", "t.dos32.asm"}, []string{lanes.LaneDOS16, lanes.LaneDOS32}, ""},
		"no .S and all targets": {[]string{"demo.c", "t.dos16.asm", "t.dos32.asm"}, nil, "no t.<arch>.S beside it"},
		"another file's .S":     {[]string{"demo.c", "u.x86_64.S", "t.dos16.asm", "t.dos32.asm"}, nil, "no t.<arch>.S beside it"},
		"no .S and one target":  {[]string{"demo.c", "t.dos16.asm", "t.dos32.asm"}, []string{lanes.LaneDOS16, lanes.LaneX8664GCC}, "no t.<arch>.S beside it"},
		"16 bits alone":         {[]string{"demo.c", "t.x86_64.S", "t.dos16.asm"}, nil, "needs t.dos32.asm beside it"},
		"32 bits alone":         {[]string{"demo.c", "t.dos32.asm"}, []string{lanes.LaneDOS32}, "needs t.dos16.asm beside it"},
		"no convention":         {[]string{"demo.c", "t.x86_64.S", "t.asm"}, nil, "<name>.dos16.asm"},
		"the old name":          {[]string{"demo.c", "t.x86_64.S", "t.dos.asm"}, nil, "<name>.dos16.asm"},
		"a machine of GNU as":   {[]string{"demo.c", "t.x86_64.asm"}, nil, "<name>.dos16.asm"},
		"DOS as .S":             {[]string{"demo.c", "t.dos16.S"}, nil, "<name>.<arch>.S"},
	} {
		m := &Manifest{Name: "demo", Sources: tc.sources, Targets: tc.targets}
		var err error
		for _, s := range tc.sources {
			if IsAsmSource(s) && err == nil {
				err = m.validateAsmSource(s)
			}
		}
		if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s: %v, want %q", name, err, tc.want)
		}
	}
	m := &Manifest{Name: "demo", Sources: six}
	for lane, want := range map[string]string{lanes.LaneDOS16: "t.dos16.asm", lanes.LaneDOS32: "t.dos32.asm", lanes.LaneSPARC64User: "t.sparc64.S", lanes.LaneI386Kernel: "t.i386.S"} {
		var got []string
		for _, s := range six[1:] {
			if m.SourceOnLaneFacts(s, lanes.Facts(lane)) {
				got = append(got, s)
			}
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s assembles %v, want %s", lane, got, want)
		}
	}
}

// TestSourceWhenAlternatives (CP 9.14): one C file can serve both DOS
// conventions, so a value may list alternatives; each of them has to select a
// lane, or it is a name that means nothing.
func TestSourceWhenAlternatives(t *testing.T) {
	mk := func(v string) *Manifest {
		return &Manifest{Name: "demo", Sources: []string{"demo.c", "d.c"}, SourceWhen: map[string]map[string]string{"d.c": {"asm_arch": v}}}
	}
	both := mk("dos16|dos32")
	if err := both.validateSourceWhen(); err != nil {
		t.Fatal(err)
	}
	for _, l := range lanes.All() {
		want := l.Name == lanes.LaneDOS16 || l.Name == lanes.LaneDOS32
		if got := both.SourceOnLaneFacts("d.c", l); got != want {
			t.Errorf("%s: selected %v, want %v", l.Name, got, want)
		}
	}
	for v, want := range map[string]string{
		"dos16|dos":    `no lane matches asm_arch "dos"`,
		"dos":          "no lane matches",
		"dos16|":       "empty alternative",
		"|dos16":       "empty alternative",
		"dos16|dos16":  "listed twice",
		"dos16| dos32": `no lane matches asm_arch " dos32"`,
	} {
		if err := mk(v).validateSourceWhen(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("asm_arch %q: %v, want %q", v, err, want)
		}
	}
	// static_checks have the same predicate, and the same mistake is refused.
	for v, want := range map[string]string{
		"dos16|dos32": "",
		"dos16|dos":   `static_checks[0].when: no lane matches asm_arch "dos"`,
	} {
		err := loadEdited(t, "dialect_c23", func(m map[string]any) {
			m["static_checks"] = []any{map[string]any{"expr": "1", "why": "w", "when": map[string]any{"asm_arch": v}}}
		})
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("static check with asm_arch %q: %v, want %q", v, err, want)
		}
	}
	asm := &Manifest{Name: "demo", Sources: []string{"f.x86_64.S"}, SourceWhen: map[string]map[string]string{"f.x86_64.S": {"asm_arch": "x86_64|i386"}}}
	if err := asm.validateSourceWhen(); err == nil || !strings.Contains(err.Error(), "contradicts the file name") {
		t.Errorf("an assembly file for two machines: %v", err)
	}
}

package contract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// TestAsmWrites (CP 9.14a): what the manifest alone can refuse in asm_writes, in
// both schema versions, and that the hash covers every size.
func TestAsmWrites(t *testing.T) {
	load := func(t *testing.T, schema, mode, extra, sources, frames string) (*Manifest, error) {
		t.Helper()
		dir := t.TempDir()
		stamp := "/* @tartarus-file version=" + version.Number + " schema=" + schema + " env=freestanding mem=no_alloc compliance=portable */\n"
		for name, text := range map[string]string{
			"s.h": stamp + "#ifndef S_H\n#define S_H\n#endif\n", "s.c": stamp, "test_s.c": stamp,
			"f.x86_64.S": "/* f */\n", "compile_commands.json": "[]",
			ManifestFilename: `{"schema_version": ` + schema + `, "name": "s", ` + mode + `, "purpose": "frames",
"env": "freestanding", "concurrency": "pure", "memory": "no_alloc", "header": "s.h", "sources": [` + sources + `], "tests": ["test_s.c"],
"unverified_boundary": "the caller's buffer", "max_retries": 10, "max_amendments": 3` + extra + frames + `}`,
		} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return LoadManifest(dir)
	}
	const (
		core   = `"mode": "greenfield", "triage": "tartarus_core"`
		withS  = `"s.c", "f.x86_64.S"`
		aFrame = `{"s_fill": {"dst": "n"}}`
	)
	key := func(frames string) string { return `, "asm_writes": ` + frames }
	for name, c := range map[string]struct{ sources, frames, want string }{
		"one pointer":          {withS, aFrame, ""},
		"every kind of size":   {withS, `{"s_fill": {"dst": "2 * n + 1", "end": "*len bytes", "at": "word"}, "s_two": {"p": "1"}}`, ""},
		"no assembly":          {`"s.c"`, aFrame, "no assembly among its sources"},
		"no pointer":           {withS, `{"s_fill": {}}`, "s_fill has no pointer"},
		"no such name":         {withS, `{"s fill": {"dst": "n"}}`, `"s fill" is not a C identifier`},
		"no such pointer name": {withS, `{"s_fill": {"d-st": "n"}}`, `"d-st" is not a C identifier`},
		"no size":              {withS, `{"s_fill": {"dst": ""}}`, "s_fill: dst: size"},
		"a size of nothing":    {withS, `{"s_fill": {"dst": "0"}}`, "0 is no size"},
		"a size with minus":    {withS, `{"s_fill": {"dst": "n - 1"}}`, "unexpected"},
		"another shape":        {withS, `["s_fill"]`, "asm_writes"},
	} {
		for _, schema := range []string{"1", "2"} {
			t.Run(name+"/v"+schema, func(t *testing.T) {
				m, err := load(t, schema, core, "", c.sources, key(c.frames))
				if c.want != "" {
					if err == nil || !strings.Contains(err.Error(), c.want) {
						t.Fatalf("got %v, want an error with %q", err, c.want)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				with, err := m.CanonicalHash()
				if err != nil {
					t.Fatal(err)
				}
				for _, change := range []func(){
					func() { m.AsmWrites["s_fill"]["dst"] = "n + 7" },
					func() { m.AsmWrites = nil },
				} {
					change()
					if other, err := m.CanonicalHash(); err != nil || with == other {
						t.Errorf("the hash does not cover the key: %v", err)
					}
				}
			})
		}
	}

	// Without the key the manifest loads, so the refusal is the key's.
	for _, c := range []struct{ mode, extra string }{
		{`"mode": "adopted", "triage": "adopted"`, `, "adopted": {"compdb": "compile_commands.json", "test_cmd": "true"}`},
		{`"mode": "brownfield", "triage": "foreign_quarantine"`, `, "foreign_dialect": "c17"`},
	} {
		if _, err := load(t, "2", c.mode, c.extra, `"s.c"`, ""); err != nil {
			t.Fatalf("%s: %v", c.mode, err)
		}
		if _, err := load(t, "2", c.mode, c.extra, `"s.c"`, key(aFrame)); err == nil || !strings.Contains(err.Error(), "has no proofs that could use it") {
			t.Errorf("%s: %v", c.mode, err)
		}
	}
}

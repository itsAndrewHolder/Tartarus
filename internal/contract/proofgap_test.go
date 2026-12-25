package contract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// TestProofGaps (CP 9.13m): what the manifest alone can refuse in proof_gaps, in
// both schema versions, and that the hash covers the key.
func TestProofGaps(t *testing.T) {
	const good = `{"function": "s_f", "unseen": "assembly", "covered_by": "test_s.c", "why": "its body is x86-64 assembly"}`
	edit := func(from, to string) string { return strings.Replace(good, from, to, 1) }
	load := func(t *testing.T, schema, gaps, boundary, concurrency string) (*Manifest, error) {
		t.Helper()
		dir := t.TempDir()
		stamp := "/* @tartarus-file version=" + version.Number + " schema=" + schema + " env=freestanding mem=no_alloc compliance=portable */\n"
		for name, text := range map[string]string{
			"s.h": stamp + "#ifndef S_H\n#define S_H\n#endif\n", "s.c": stamp, "test_s.c": stamp,
			ManifestFilename: `{"schema_version": ` + schema + `, "name": "s", "mode": "greenfield", "triage": "tartarus_core", "purpose": "gaps",
"env": "freestanding", "concurrency": "` + concurrency + `", "memory": "no_alloc", "header": "s.h", "sources": ["s.c"], "tests": ["test_s.c"],
"proof_gaps": [` + gaps + `], "unverified_boundary": "` + boundary + `", "max_retries": 10, "max_amendments": 3}`,
		} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return LoadManifest(dir)
	}
	for name, c := range map[string]struct{ gaps, boundary, concurrency, want string }{
		"a test":                   {good, "s_f is not proved", "pure", ""},
		"a gate":                   {edit("test_s.c", "L4-diff-exec"), "s_f is not proved", "pure", ""},
		"a gate that runs nothing": {edit("test_s.c", "L1-gcc"), "s_f is not proved", "pure", "a gate of the layers 2 to 4"},
		"a review":                 {edit("test_s.c", "review: docs/review-of-s.md"), "s_f is not proved", "pure", ""},
		"threads":                  {edit("assembly", "threads"), "s_f is not proved", "concurrent", ""},
		"the system":               {edit("assembly", "os"), "s_f is not proved", "pure", ""},
		"slow is no reason":        {edit(`"assembly"`, `"slow"`), "s_f is not proved", "pure", "not assembly, os or threads"},
		"no reason":                {edit(`"assembly"`, `""`), "s_f is not proved", "pure", "not assembly, os or threads"},
		"threads in a pure":        {edit(`"assembly"`, `"threads"`), "s_f is not proved", "pure", `needs concurrency "concurrent"`},
		"no function":              {edit("s_f", "s f"), "s_f is not proved", "pure", "not a C identifier"},
		"twice":                    {good + "," + good, "s_f is not proved", "pure", "listed twice"},
		"why is short":             {edit("its body is x86-64 assembly", "asm"), "s_f is not proved", "pure", "why must say"},
		"an unlisted test":         {edit("test_s.c", "test_gone.c"), "s_f is not proved", "pure", "not one of the slice's tests"},
		"the proofs' gate":         {edit("test_s.c", "L5-cbmc"), "s_f is not proved", "pure", "not one of the slice's tests"},
		"a review somewhere":       {edit("test_s.c", "review: yes"), "s_f is not proved", "pure", "where the review is written"},
		"boundary none":            {good, "none", "pure", "say what is not proved"},
		"boundary None.":           {good, " None. ", "pure", "say what is not proved"},
		"a misspelled key":         {edit("covered_by", "coverd_by"), "s_f is not proved", "pure", `covered_by ""`},
	} {
		for _, schema := range []string{"1", "2"} {
			t.Run(name+"/v"+schema, func(t *testing.T) {
				m, err := load(t, schema, c.gaps, c.boundary, c.concurrency)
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
				m.ProofGaps = nil
				if without, err := m.CanonicalHash(); err != nil || with == without {
					t.Errorf("the hash does not cover the key: %v", err)
				}
			})
		}
	}
}

// TestProofGapsMore: a list without entries is no list, an entry is part of the
// contract, and what a boundary says beside one.
func TestProofGapsMore(t *testing.T) {
	const good = `{"function": "demo_fn", "unseen": "assembly", "covered_by": "test_demo.c", "why": "its body is x86-64 assembly"}`
	other := strings.Replace(good, "demo_fn", "demo_other", 1)
	load := func(t *testing.T, gaps, boundary string) (*Manifest, error) {
		t.Helper()
		extra := ""
		if gaps != "" {
			extra = `, "proof_gaps": ` + gaps
		}
		body := strings.Replace(manifestJSON(2, "greenfield", "tartarus_core", extra), `"Caller buffer"`, `"`+boundary+`"`, 1)
		return LoadManifest(writeManifestSlice(t, body))
	}
	for name, c := range map[string]struct{ gaps, boundary, want string }{
		"no key beside none":       {"", "none", ""},
		"no entry beside none":     {"[]", "none", ""},
		"two functions":            {"[" + good + "," + other + "]", "the assembly", ""},
		"none of something":        {"[" + good + "]", "none of the assembly is proved", ""},
		"NONE in capitals":         {"[" + good + "]", "NONE", "say what is not proved"},
		"none known":               {"[" + good + "]", "None known.", "say what is not proved"},
		"nothing at all":           {"[" + good + "]", "Nothing at all", "say what is not proved"},
		"no gaps":                  {"[" + good + "]", "no known gaps", "say what is not proved"},
		"no words":                 {"[" + good + "]", " - ", "say what is not proved"},
		"the test by another path": {"[" + strings.Replace(good, "test_demo.c", "./test_demo.c", 1) + "]", "the assembly", ""},
		"a source is no test":      {"[" + strings.Replace(good, "test_demo.c", "demo.c", 1) + "]", "the assembly", "not one of the slice's tests"},
		"nothing covers it":        {"[" + strings.Replace(good, "test_demo.c", "", 1) + "]", "the assembly", "not one of the slice's tests"},
		"twice, other words":       {"[" + good + "," + strings.Replace(good, "assembly", "os", 1) + "]", "the assembly", "listed twice"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := load(t, c.gaps, c.boundary)
			if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
				t.Errorf("got %v, want an error with %q", err, c.want)
			}
		})
	}
	// Every lock in the repository was made without the key.
	hash := func(gaps string) string {
		m, err := load(t, gaps, "the assembly")
		if err != nil {
			t.Fatal(err)
		}
		h, err := m.CanonicalHash()
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	without, one := hash(""), hash("["+good+"]")
	if hash("[]") != without {
		t.Error("an empty list changes the hash, so it would make a lock stale")
	}
	if one == without || one == hash("["+strings.Replace(good, "x86-64", "arm64", 1)+"]") {
		t.Error("an entry, or its reason, does not change the hash")
	}
}

// TestProofGapsNeedProofs: adopted and quarantined code has no proofs to have gaps
// in.
func TestProofGapsNeedProofs(t *testing.T) {
	const gaps = `, "proof_gaps": [{"function": "demo_fn", "unseen": "assembly", "covered_by": "test_demo.c", "why": "its body is x86-64 assembly"}]`
	slice := func(t *testing.T, body string) string {
		t.Helper()
		dir := writeManifestSlice(t, body)
		if err := os.WriteFile(filepath.Join(dir, "compile_commands.json"), []byte("[]"), 0o600); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	for _, c := range []struct{ mode, triage, extra string }{
		{"adopted", "adopted", `, "adopted": {"compdb": "compile_commands.json", "test_cmd": "true"}`},
		{"brownfield", "foreign_quarantine", `, "foreign_dialect": "c17"`},
	} {
		// Without the key the manifest loads, so the refusal is the key's.
		if _, err := LoadManifest(slice(t, manifestJSON(2, c.mode, c.triage, c.extra))); err != nil {
			t.Fatalf("%s: %v", c.triage, err)
		}
		_, err := LoadManifest(slice(t, manifestJSON(2, c.mode, c.triage, c.extra+gaps)))
		if err == nil || !strings.Contains(err.Error(), "has no gaps in them") {
			t.Errorf("%s: %v", c.triage, err)
		}
	}
}

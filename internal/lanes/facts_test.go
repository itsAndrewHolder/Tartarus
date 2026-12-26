package lanes

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestLaneFacts (CP 7.13a): every registry JSON key is a fact and reads the
// record's own value; asm_arch is set per lane; os_decl.<fn> equals each
// committed arch/<lane>/os_decls.json (empty where there is no table);
// source_when may name only the selection facts; WithFacts overrides only
// os_decl.<fn>, and only on a copy.
func TestLaneFacts(t *testing.T) {
	// Every registry JSON key (from the committed file) is a fact, and the
	// fact equals the record's JSON value.
	b, err := json.Marshal(All())
	if err != nil {
		t.Fatal(err)
	}
	var recs []map[string]any
	if err := json.Unmarshal(b, &recs); err != nil {
		t.Fatal(err)
	}
	keys := FactKeys()
	tl := reflect.TypeOf(Lane{})
	for i := 0; i < tl.NumField(); i++ {
		k := jsonKey(tl.Field(i))
		if k == "" {
			continue
		}
		if !slices.Contains(keys, k) {
			t.Errorf("registry key %q is not in FactKeys", k)
		}
	}
	for i, l := range All() {
		for k, v := range recs[i] {
			got, ok := l.Fact(k)
			if !ok {
				t.Errorf("%s: registry key %q is not a fact", l.Name, k)
				continue
			}
			var want string
			switch x := v.(type) {
			case string:
				want = x
			case float64:
				want = strconv.FormatInt(int64(x), 10)
			case []any:
				parts := make([]string, len(x))
				for j, p := range x {
					parts[j] = p.(string)
				}
				want = strings.Join(parts, ",")
			case map[string]any:
				if k == "paging" {
					want = fmt.Sprintf("%v/%v", x["frames"], x["page_bytes"])
					break
				}
				// The kernel record (CP 7.13d): the fact is its image name.
				want, _ = x["image"].(string)
			}
			if got != want {
				t.Errorf("%s: Fact(%q) = %q, record %q", l.Name, k, got, want)
			}
			if f, _ := l.Field(k); f != got {
				t.Errorf("%s: Field(%q) = %q, Fact %q", l.Name, k, f, got)
			}
		}
		if _, ok := l.Fact(""); ok {
			t.Errorf("%s: the empty key is a fact", l.Name)
		}
		if l.Matches(map[string]string{"": ""}) {
			t.Errorf("%s: a predicate with an empty key matches", l.Name)
		}
		if _, ok := l.Fact("no_such_fact"); ok {
			t.Errorf("%s: an unknown key is a fact", l.Name)
		}
		if _, ok := l.Fact(OSDeclFactPrefix + "printf"); ok {
			t.Errorf("%s: os_decl of a function outside the list is a fact", l.Name)
		}
	}

	// asm_arch per lane.
	wantAsm := map[string]string{
		LaneAnalysis: "", LaneI386: "i386", LaneX8664GCC: "x86_64", LaneX8664Clang: "x86_64",
		LaneX8664Musl: "x86_64", LaneWinLLP64MinGW: "", LaneWinLLP64ClangCL: "",
		LaneDOS16: "dos16", LaneDOS32: "dos32", LaneLeon3Bare: "sparc", LaneSPARCUser: "sparc",
		LaneSPARCKernel: "sparc", LaneI386Kernel: "i386",
		LaneSPARC64User: "sparc64", LaneSPARC64Kernel: "sparc64",
	}
	if len(wantAsm) != len(All()) {
		t.Errorf("asm_arch table has %d lanes, registry %d", len(wantAsm), len(All()))
	}
	for _, l := range All() {
		if got, _ := l.Fact("asm_arch"); got != wantAsm[l.Name] || l.AsmArch != got {
			t.Errorf("%s: asm_arch %q, want %q", l.Name, got, wantAsm[l.Name])
		}
	}

	// os_decl.<fn> equals each committed table; no table means no value.
	tables := 0
	for _, l := range All() {
		raw, err := os.ReadFile(filepath.Join("..", "..", "arch", l.Name, "os_decls.json"))
		var table map[string]string
		if err == nil {
			tables++
			if err := json.Unmarshal(raw, &table); err != nil {
				t.Fatalf("%s: %v", l.Name, err)
			}
		}
		if (err == nil) != (l.OSBackend == OSPosix) {
			t.Errorf("%s: os_decls.json present=%v, os_backend %s", l.Name, err == nil, l.OSBackend)
		}
		for _, f := range OSDeclFuncs {
			got, ok := l.Fact(OSDeclFactPrefix + f.Name)
			if !ok || got != table[f.Name] {
				t.Errorf("%s: os_decl.%s = %q (%v), table %q", l.Name, f.Name, got, ok, table[f.Name])
			}
		}
	}
	if tables == 0 {
		t.Error("no committed os_decls.json was read")
	}

	// source_when may name the selection facts only, and each is a fact.
	sel := SelectionFactKeys()
	for _, k := range sel {
		if !slices.Contains(keys, k) {
			t.Errorf("selection fact %q is not a fact", k)
		}
	}
	for _, k := range []string{"name", "toolchain", "emulator", "arch", "cycle_sources"} {
		if slices.Contains(sel, k) {
			t.Errorf("%q must not be a selection fact", k)
		}
	}

	// WithFacts takes only os_decl.<fn> = libc|thunk, and only on a copy.
	gcc, _ := Get(LaneX8664GCC)
	over, err := gcc.WithFacts(map[string]string{OSDeclFactPrefix + "write": OSDeclThunk})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := over.Fact(OSDeclFactPrefix + "write"); got != OSDeclThunk {
		t.Errorf("override: os_decl.write = %q", got)
	}
	if got, _ := over.Fact(OSDeclFactPrefix + "read"); got != OSDeclLibc {
		t.Errorf("override changed os_decl.read to %q", got)
	}
	if again, _ := Get(LaneX8664GCC); func() string { v, _ := again.Fact(OSDeclFactPrefix + "write"); return v }() != OSDeclLibc {
		t.Error("WithFacts changed the registry lane")
	}
	if got, _ := gcc.Fact(OSDeclFactPrefix + "write"); got != OSDeclLibc {
		t.Error("WithFacts changed its receiver")
	}
	for _, bad := range []map[string]string{
		{"u64_backend": U64Pair},
		{"asm_arch": "sparc"},
		{"name": "x"},
		{OSDeclFactPrefix + "printf": OSDeclThunk},
		{OSDeclFactPrefix + "write": "maybe"},
	} {
		if _, err := gcc.WithFacts(bad); err == nil {
			t.Errorf("WithFacts(%v) accepted", bad)
		}
	}

	// Facts: registry lane, parse-only zero lane, and a bare unknown name.
	if l := Facts(LaneDOS16); l.Name != LaneDOS16 || l.AsmArch != "dos16" {
		t.Errorf("Facts(dos16) = %+v", l)
	}
	if l := Facts(""); l.Name != "" {
		t.Errorf("Facts(\"\") = %+v", l)
	}
	if l := Facts("nope"); l.Name != "nope" || l.U64Backend != "" || l.AsmArch != "" {
		t.Errorf("Facts(nope) = %+v", l)
	}
}

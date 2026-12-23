package gates

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/docs/impl"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// TestImplProfile (CP 2.10): docs/impl holds the probed profile
// (profile.json) and one generated doc per probed lane; every probed value
// appears in its lane's doc, the docs match what RenderImplDoc writes, and
// the trace parser needs every probe key.
func TestImplProfile(t *testing.T) {
	dir := filepath.Join("..", "..", "docs", "impl")
	b, err := os.ReadFile(filepath.Join(dir, "profile.json"))
	if err != nil {
		t.Fatalf("%v: run `tartarus doctor --impl-profile --write-docs docs/impl`", err)
	}
	var prof ImplProfile
	if err := json.Unmarshal(b, &prof); err != nil {
		t.Fatal(err)
	}
	if prof.Schema != ImplProfileSchema {
		t.Errorf("profile schema %d, want %d", prof.Schema, ImplProfileSchema)
	}
	specs := implLanes()
	if len(prof.Lanes) != len(specs) {
		t.Fatalf("profile has %d lanes, the lane table %d", len(prof.Lanes), len(specs))
	}
	docs := map[string]bool{}
	for i, l := range prof.Lanes {
		if l.Lane != specs[i].Lane || l.Gate != specs[i].Gate {
			t.Errorf("lane %d is %s/%s, want %s/%s", i, l.Lane, l.Gate, specs[i].Lane, specs[i].Gate)
		}
		if l.Error != "" {
			t.Errorf("%s: committed profile records a probe failure: %s", l.Lane, l.Error)
		}
		path := filepath.Join(dir, ImplDocName(l.Lane))
		if l.Values != nil && l.Lane == "l4-win-llp64" {
			t.Errorf("%s: probed, although the image has no runtime for it", l.Lane)
		}
		if l.Values == nil {
			if l.NotProbed == "" {
				t.Errorf("%s: neither values nor a not-probed reason", l.Lane)
			}
			// CP 2.10: only a lane with no runtime in the image goes unprobed.
			if l.Lane != "l4-win-llp64" {
				t.Errorf("%s: this lane runs here, so its values must be probed", l.Lane)
			}
			if _, err := os.Stat(path); err == nil {
				t.Errorf("%s: not probed but %s exists", l.Lane, path)
			}
			continue
		}
		docs[ImplDocName(l.Lane)] = true
		doc, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%s: %v", l.Lane, err)
			continue
		}
		if string(doc) != RenderImplDoc(l) {
			t.Errorf("%s is out of date: run `tartarus doctor --impl-profile --write-docs docs/impl`", path)
		}
		if !strings.Contains(string(doc), ExtNameDeclaration) {
			t.Errorf("%s lacks the external-identifier declaration", path)
		}
		rows := map[string]string{}
		for _, line := range strings.Split(string(doc), "\n") {
			cells := strings.Split(line, " | ")
			if len(cells) == 4 && strings.HasPrefix(cells[1], "`") {
				rows[strings.Trim(cells[1], "`")] = cells[2]
			}
		}
		for _, it := range implItems() {
			if got, want := rows[it.Slug], it.Value(l.Values); got != want {
				t.Errorf("%s: row %s = %q, probed value %q", l.Lane, it.Slug, got, want)
			}
		}
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".md") && !docs[e.Name()] {
			t.Errorf("docs/impl/%s belongs to no probed lane", e.Name())
		}
	}

	// The parser turns probe lines into values and refuses partial output.
	lines := []string{
		"T_DIFF:char_bits=8", "T_DIFF:char_min=-128", "T_DIFF:short_size=2", "T_DIFF:int_size=2",
		"T_DIFF:long_size=4", "T_DIFF:pointer_size=4", "T_DIFF:size_t_size=2",
		"T_DIFF:shift_neg8_right1=-4", "T_DIFF:div_neg7_by2=-3", "T_DIFF:mod_neg7_by2=-1",
		"T_DIFF:long_align=2", "T_DIFF:pointer_align=2", "T_DIFF:first_byte_of_0x01020304=1",
		"T_DIFF:float_available=0", "T_DIFF:ext_name_31_distinct=1", "T_DIFF:ext_name_31_case_distinct=0",
	}
	v, err := ParseImplTrace(lines)
	if err != nil {
		t.Fatal(err)
	}
	if v.IntWidth != 16 || v.LongWidth != 32 || !v.CharSigned || v.ByteOrder != "big-endian" ||
		v.DivRounding.Mode != "toward zero" || v.ExtNameSignificance.Significant != 31 || v.ExtNameSignificance.CaseSensitive ||
		v.FloatAvailable || v.MaxAlign != 2 {
		t.Errorf("parsed %+v", *v)
	}
	if !strings.Contains(RenderImplDoc(ImplLane{Lane: "x", Values: v}), "does NOT meet it") {
		t.Error("a case-folding lane must be called out in its doc")
	}
	if _, err := ParseImplTrace(lines[1:]); err == nil {
		t.Error("output without char_bits must be refused")
	}
	withFloat := append(append([]string{}, lines[:len(lines)-3]...), "T_DIFF:float_available=1",
		"T_DIFF:ext_name_31_distinct=1", "T_DIFF:ext_name_31_case_distinct=1")
	if _, err := ParseImplTrace(withFloat); err == nil {
		t.Error("float_available=1 without the float keys must be refused")
	}
}

// TestU64BackendProfile (CP 6.5): the committed Dir 1.1 profile names each
// probed lane's registry lane and t_u64 backend as the registry does, and a
// lane may select the native backend only where the live probe recorded a
// 64-bit unsigned long. A registry lane that is not probed (analysis, i386,
// the clang-cl SDK lane) may never claim native.
func TestU64BackendProfile(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "impl", "profile.json"))
	if err != nil {
		t.Fatal(err)
	}
	var prof ImplProfile
	if err := json.Unmarshal(b, &prof); err != nil {
		t.Fatal(err)
	}
	probed64 := map[string]bool{}
	specs := implLanes()
	for i, l := range prof.Lanes {
		if i < len(specs) && l.Registry != specs[i].Registry {
			t.Errorf("%s: registry_lane %q, lane table %q", l.Lane, l.Registry, specs[i].Registry)
		}
		reg, ok := lanes.Get(l.Registry)
		if !ok {
			t.Errorf("%s: registry_lane %q is not a lane", l.Lane, l.Registry)
			continue
		}
		if l.U64Backend != reg.U64Backend {
			t.Errorf("%s: profile u64_backend %q, registry %q", l.Lane, l.U64Backend, reg.U64Backend)
		}
		if l.Values != nil {
			if l.Values.LongWidth != reg.UnsignedLongBits {
				t.Errorf("%s: probed long_width %d, registry unsigned_long_bits %d", l.Lane, l.Values.LongWidth, reg.UnsignedLongBits)
			}
			if l.Values.LongWidth == 64 {
				probed64[l.Registry] = true
			}
		}
	}
	for _, l := range lanes.All() {
		probed := l.Name
		if l.Kernel != nil {
			// A real-kernel lane is not probed itself: it compiles with the
			// compiler and data model of its user-mode twin
			// (selectionLaterLanes), whose probe is its record.
			twin, ok := lanes.Get(selectionLaterLanes[l.Name])
			if !ok || twin.Toolchain != l.Toolchain || twin.DataModel != l.DataModel || twin.Endian != l.Endian ||
				twin.UnsignedLongBits != l.UnsignedLongBits || twin.U64Backend != l.U64Backend {
				t.Errorf("real-kernel lane %s: its twin %q (selectionLaterLanes) is missing or does not share its compiler, data model and t_u64 backend", l.Name, selectionLaterLanes[l.Name])
				continue
			}
			probed = twin.Name
		}
		if l.U64Backend == lanes.U64Native && !probed64[probed] {
			t.Errorf("lane %s selects the native t_u64 backend without a probe-recorded 64-bit unsigned long", l.Name)
		}
	}
	// CP 7.13e: the 64-bit kernel row builds with exactly the ABI flags of
	// the probed sparc64-user build.
	if k, ok := lanes.Get(lanes.LaneSPARC64Kernel); !ok || k.Kernel == nil || !slices.Equal(k.Kernel.CFlags, sparcUser64.machine) {
		t.Errorf("sparc64-kernel must compile with sparc64-user's ABI flags %v", sparcUser64.machine)
	}
}

// TestFloatEvalProfile (CP 6.10a): every probed lane's measured double
// evaluation equals its registry float_eval (which picks the core/t_f64
// target), no probed lane keeps a*b + c unrounded, every registry lane says
// binary64 or x87, and the probe's three bits decode to the names the
// registry uses (host-measured combinations: SSE, SSE with FMA allowed,
// x87 at 53-bit and at 64-bit precision).
func TestFloatEvalProfile(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "impl", "profile.json"))
	if err != nil {
		t.Fatal(err)
	}
	var prof ImplProfile
	if err := json.Unmarshal(b, &prof); err != nil {
		t.Fatal(err)
	}
	probed := 0
	for _, l := range prof.Lanes {
		reg, ok := lanes.Get(l.Registry)
		if !ok {
			t.Errorf("%s: registry_lane %q is not a lane", l.Lane, l.Registry)
			continue
		}
		if l.FloatEval != reg.FloatEval {
			t.Errorf("%s: profile float_eval %q, registry %q", l.Lane, l.FloatEval, reg.FloatEval)
		}
		if l.Values == nil || !l.Values.FloatAvailable {
			continue
		}
		probed++
		if l.Values.FloatEval != reg.FloatEval {
			t.Errorf("%s: probed float_eval %q, registry %q", l.Lane, l.Values.FloatEval, reg.FloatEval)
		}
		if l.Values.F64MulAddUnrounded {
			t.Errorf("%s: the probe saw a*b + c keep the product unrounded (contraction or excess precision)", l.Lane)
		}
	}
	if probed < 5 {
		t.Errorf("only %d lanes probed float_eval; want every executing lane", probed)
	}
	for _, l := range lanes.All() {
		if l.FloatEval != lanes.FloatEvalBinary64 && l.FloatEval != lanes.FloatEvalX87 {
			t.Errorf("lane %s: float_eval %q is neither binary64 nor x87", l.Name, l.FloatEval)
		}
	}
	for _, c := range []struct {
		add, sub, unrounded bool
		want                string
	}{
		{true, true, false, lanes.FloatEvalBinary64},
		{true, true, true, "unsupported: add_single_round=true mul_subnormal_single=true mul_add_unrounded=true"},
		{true, false, false, lanes.FloatEvalX87},
		{false, true, true, "unsupported: add_single_round=false mul_subnormal_single=true mul_add_unrounded=true"},
	} {
		if got := floatEvalFrom(c.add, c.sub, c.unrounded); got != c.want {
			t.Errorf("floatEvalFrom(%t, %t, %t) = %q, want %q", c.add, c.sub, c.unrounded, got, c.want)
		}
	}
}

func TestExternalIdentifierArgs(t *testing.T) {
	for _, profile := range []string{"", `{"lanes":[{"not_probed":"unavailable"}]}`} {
		args, err := externalIdentifierArgs([]byte(profile))
		if err != nil || len(args) != 0 {
			t.Fatalf("default: %v, %v", args, err)
		}
	}
	args, err := externalIdentifierArgs([]byte(`{"lanes":[
		{"values":{"ext_name_significance":{"significant":12,"case_sensitive":true}}},
		{"values":{"ext_name_significance":{"significant":6,"case_sensitive":true}}}
	]}`))
	if err != nil || !slices.Equal(args, []string{"--ext-ident-limit=6"}) {
		t.Fatalf("shortest prefix: %v, %v", args, err)
	}
	if _, err := externalIdentifierArgs([]byte(`{"lanes":[{"error":"probe failed"}]}`)); err == nil {
		t.Fatal("ignored a probe error")
	}
	if _, err := externalIdentifierArgs([]byte(`{"lanes":[{"values":{}}]}`)); err == nil {
		t.Fatal("accepted a failed probe")
	}
}

func TestExternalIdentifierLintInvocation(t *testing.T) {
	dir := t.TempDir()
	const capture = `#!/bin/sh
printf '%s\n' "$@" > args.txt || exit 1
printf '[]\n'
`
	if err := os.WriteFile(filepath.Join(dir, "tartarus-lint"), []byte(capture), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	dep := func(name string) contract.ResolvedDep {
		return contract.ResolvedDep{Name: name, Dir: filepath.Join(dir, name), Manifest: &contract.Manifest{Header: name + ".h"}}
	}
	m := &contract.Manifest{ResolvedDeps: []contract.ResolvedDep{dep("base")}, SpillDeps: []contract.ResolvedDep{dep("store")}}
	got := runL1TartarusLint(context.Background(), newAccount("L1-tartarus-lint", dir, gatePlan{}), m, nil, "", []string{"unit.c"}, false)
	if len(got.diags) != 0 {
		t.Fatal(got.diags)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "args.txt"))
	if err != nil {
		t.Fatal(err)
	}
	args, _, ok := strings.Cut(string(raw), "\n--\n")
	want, err := externalIdentifierArgs(impldoc.Profile)
	if !ok || err != nil || len(want) != 1 {
		t.Fatalf("lint args %s, profile %v: %v", raw, want, err)
	}
	for _, name := range []string{"base", "store"} {
		want = append(want, "--ext-ident-header="+filepath.Join(dir, name, name+".h"))
	}
	for _, arg := range want {
		if !slices.Contains(strings.Split(args, "\n"), arg) {
			t.Fatalf("missing %s in %s", arg, raw)
		}
	}
}

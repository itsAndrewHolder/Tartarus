package gates

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// proofKeyFixture lays out the directories an L5 key sees: L5's temp dir
// (staged runtime and harness), the staged slice, a dependency and an
// include tree outside every root (the image's include dir).
type proofKeyFixture struct {
	tmp, slice, dep, inc, work string
}

func newProofKeyFixture(t *testing.T, base string) proofKeyFixture {
	t.Helper()
	f := proofKeyFixture{
		tmp: filepath.Join(base, "l5tmp"), slice: filepath.Join(base, "slice"),
		dep: filepath.Join(base, "dep"), inc: filepath.Join(base, "inc"),
	}
	f.work = filepath.Join(f.tmp, "prog-0")
	for path, body := range map[string]string{
		filepath.Join(f.tmp, "cbmc-runtime", "tartarus_runtime.c"): "int rt;\n",
		filepath.Join(f.tmp, "harness", "formal_s.c"):              "void harness(void) {}\n",
		filepath.Join(f.slice, "s.c"):                              "int s(void) { return 1; }\n",
		filepath.Join(f.slice, "s.h"):                              "int s(void);\n",
		filepath.Join(f.dep, "d.h"):                                "#define D 1\n",
		filepath.Join(f.inc, "tartarus_types.h"):                   "typedef int t_i32;\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(f.work, 0o700); err != nil {
		t.Fatal(err)
	}
	// Staging writes absolute temp paths into files (the harness's #line):
	// the key must see them by token, or no run would ever hit.
	staged := "#line 1 \"" + filepath.Join(f.slice, "formal_s.c") + "\"\nvoid staged(void) {}\n"
	if err := os.WriteFile(filepath.Join(f.tmp, "harness", "staged_line.c"), []byte(staged), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f proofKeyFixture) argv(extra ...string) []string {
	args := []string{"--c89", "-D__CPROVER__", "-I" + f.inc, "-I" + f.slice, "-I" + f.dep,
		"--bounds-check", "--unwind", "8", "--unwinding-assertions",
		filepath.Join(f.slice, "s.c"), filepath.Join(f.tmp, "cbmc-runtime", "tartarus_runtime.c")}
	args = append(args, extra...)
	return append(args, filepath.Join(f.tmp, "harness", "formal_s.c"))
}

func (f proofKeyFixture) roots() []proofRoot {
	return []proofRoot{{"l5tmp", f.tmp}, {"slice", f.slice}, {"dep:d", f.dep}}
}

// proofKeyOf builds a fresh scope (roots digested now, as Verify does after
// staging) and returns the program's key.
func proofKeyOf(t *testing.T, image string, f proofKeyFixture, step string, argv, extra []string) string {
	t.Helper()
	key, _ := proofLookup(t, image, nil, f, step, argv, extra)
	return key
}

// proofLookup looks the program up in a session holding records (as the
// host sends them) and returns its key and whether the lookup hit.
func proofLookup(t *testing.T, image string, records []ProofRecord, f proofKeyFixture, step string, argv, extra []string) (string, bool) {
	t.Helper()
	ctx := withProofSession(context.Background(), NewProofSession(&ProofCacheInput{ImageID: image, Records: records}))
	scope := newProofScope(ctx, "t_s", f.roots(), nil)
	if scope == nil {
		t.Fatal("no proof scope")
	}
	scope = scope.withWork(f.work)
	key, ok := scope.key(ctx, step, "cbmc", []string{"cbmc"}, f.work, argv, extra)
	if !ok {
		t.Fatal("no proof key")
	}
	_, hit, _ := scope.lookup(ctx, step, "cbmc", []string{"cbmc"}, f.work, argv, extra)
	return key, hit
}

func setProverVersion(t *testing.T, bin, v string) {
	t.Helper()
	old, had := proverVersions.Load(bin)
	proverVersions.Store(bin, v)
	t.Cleanup(func() {
		if had {
			proverVersions.Store(bin, old)
		} else {
			proverVersions.Delete(bin)
		}
	})
}

func resetOutsideDigests() { outsideDigests = sync.Map{} }

// TestProofCacheKey (CP 7.17a): the proof key covers every input that can
// change a prover run's output, and nothing that cannot (the absolute
// location of the temp and slice directories).
func TestProofCacheKey(t *testing.T) {
	const image = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	setProverVersion(t, "cbmc", "6.6.0 (cbmc-6.6.0)")
	t.Cleanup(resetOutsideDigests)

	t.Run("each_input_misses", func(t *testing.T) {
		resetOutsideDigests()
		f := newProofKeyFixture(t, t.TempDir())
		base := proofKeyOf(t, image, f, "prove", f.argv(), nil)
		// The stored proof of the base inputs, as the host would send it:
		// every case below must miss it, the restored inputs must hit it.
		stored := []ProofRecord{{Schema: proofSchema, Key: base, Engine: "cbmc", EngineVersion: "cbmc: 6.6.0 (cbmc-6.6.0)",
			ImageID: image, Slice: "t_s", Step: "prove", Stdout: "VERIFICATION SUCCESSFUL\n"}}
		if again, hit := proofLookup(t, image, stored, f, "prove", f.argv(), nil); again != base || !hit {
			t.Fatalf("the same inputs did not hit their stored proof (same key %t)", again == base)
		}
		// Lookups for the cases go through the session holding the proof.
		proofKeyOf := func(t *testing.T, img string, f proofKeyFixture, step string, argv, extra []string) string {
			t.Helper()
			key, hit := proofLookup(t, img, stored, f, step, argv, extra)
			if hit {
				t.Errorf("a changed input hit the stored proof (key %s)", key[:12])
			}
			return key
		}
		_ = proofKeyOf
		edit := func(path, body string) func() {
			old, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			return func() { _ = os.WriteFile(path, old, 0o600) }
		}
		cases := []struct {
			name string
			key  func() string
		}{
			{"source", func() string {
				defer edit(filepath.Join(f.slice, "s.c"), "int s(void) { return 2; }\n")()
				return proofKeyOf(t, image, f, "prove", f.argv(), nil)
			}},
			{"slice_header", func() string {
				defer edit(filepath.Join(f.slice, "s.h"), "int s(void); /* changed */\n")()
				return proofKeyOf(t, image, f, "prove", f.argv(), nil)
			}},
			{"new_file_in_slice", func() string {
				p := filepath.Join(f.slice, "extra.h")
				if err := os.WriteFile(p, []byte("int x;\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				defer os.Remove(p)
				return proofKeyOf(t, image, f, "prove", f.argv(), nil)
			}},
			{"dependency_header", func() string {
				defer edit(filepath.Join(f.dep, "d.h"), "#define D 2\n")()
				return proofKeyOf(t, image, f, "prove", f.argv(), nil)
			}},
			{"staged_runtime", func() string {
				defer edit(filepath.Join(f.tmp, "cbmc-runtime", "tartarus_runtime.c"), "int rt2;\n")()
				return proofKeyOf(t, image, f, "prove", f.argv(), nil)
			}},
			{"harness", func() string {
				defer edit(filepath.Join(f.tmp, "harness", "formal_s.c"), "void harness(void) { }\n")()
				return proofKeyOf(t, image, f, "prove", f.argv(), nil)
			}},
			{"include_tree_outside_roots", func() string {
				resetOutsideDigests()
				defer resetOutsideDigests()
				defer edit(filepath.Join(f.inc, "tartarus_types.h"), "typedef long t_i32;\n")()
				return proofKeyOf(t, image, f, "prove", f.argv(), nil)
			}},
			{"flag", func() string {
				return proofKeyOf(t, image, f, "prove", append([]string{"--pointer-check"}, f.argv()...), nil)
			}},
			{"define", func() string {
				return proofKeyOf(t, image, f, "prove", f.argv("-DEXTRA=1"), nil)
			}},
			{"unwind", func() string {
				a := f.argv()
				for i := range a {
					if a[i] == "8" {
						a[i] = "9"
					}
				}
				return proofKeyOf(t, image, f, "prove", a, nil)
			}},
			{"unwinding_assertions", func() string {
				var a []string
				for _, x := range f.argv() {
					if x != "--unwinding-assertions" {
						a = append(a, x)
					}
				}
				return proofKeyOf(t, image, f, "prove", a, nil)
			}},
			{"standard", func() string {
				a := f.argv()
				a[0] = "--c99"
				return proofKeyOf(t, image, f, "prove", a, nil)
			}},
			{"image", func() string {
				return proofKeyOf(t, "sha256:2222222222222222222222222222222222222222222222222222222222222222", f, "prove", f.argv(), nil)
			}},
			{"prover_version", func() string {
				setProverVersion(t, "cbmc", "6.7.0 (cbmc-6.7.0)")
				defer setProverVersion(t, "cbmc", "6.6.0 (cbmc-6.6.0)")
				return proofKeyOf(t, image, f, "prove", f.argv(), nil)
			}},
			{"formal_timeout", func() string {
				old := FormalTimeout
				FormalTimeout = old + time.Second
				defer func() { FormalTimeout = old }()
				return proofKeyOf(t, image, f, "prove", f.argv(), nil)
			}},
			{"step", func() string {
				return proofKeyOf(t, image, f, "asm-prove", f.argv(), nil)
			}},
			{"havoced_symbols", func() string {
				return proofKeyOf(t, image, f, "prove", f.argv(), []string{"t_os_sys_read"})
			}},
		}
		seen := map[string]string{base: "base"}
		for _, c := range cases {
			got := c.key()
			if prev, dup := seen[got]; dup {
				t.Errorf("changing %s did not miss (same key as %s)", c.name, prev)
				continue
			}
			seen[got] = c.name
		}
		if again, hit := proofLookup(t, image, stored, f, "prove", f.argv(), nil); again != base || !hit {
			t.Fatal("restoring every input did not hit the stored proof again")
		}
	})

	t.Run("moved_roots_hit", func(t *testing.T) {
		resetOutsideDigests()
		a := newProofKeyFixture(t, t.TempDir())
		b := newProofKeyFixture(t, t.TempDir())
		// The include tree is outside every root, so it is keyed by
		// content under its path: keep one tree for both.
		b.inc = a.inc
		ka := proofKeyOf(t, image, a, "prove", a.argv(), nil)
		kb := proofKeyOf(t, image, b, "prove", b.argv(), nil)
		if ka != kb {
			t.Fatal("the same staged content at another temp path gave another key")
		}
	})

	t.Run("replay_restores_paths", func(t *testing.T) {
		f := newProofKeyFixture(t, t.TempDir())
		ctx := withProofSession(context.Background(), NewProofSession(&ProofCacheInput{ImageID: image}))
		scope := newProofScope(ctx, "t_s", f.roots(), nil).withWork(f.work)
		out := "file " + filepath.Join(f.slice, "s.c") + " line 1: ok\n" + f.work + "/slice.gb\n"
		norm := scope.normalize(out)
		if strings.Contains(norm, f.slice) || strings.Contains(norm, f.tmp) {
			t.Fatalf("normalized output still names a root: %q", norm)
		}
		if scope.restore(norm) != out {
			t.Fatalf("restore(normalize(x)) != x: %q", scope.restore(norm))
		}
	})

	t.Run("failure_never_stored", func(t *testing.T) {
		f := newProofKeyFixture(t, t.TempDir())
		session := NewProofSession(&ProofCacheInput{ImageID: image})
		ctx := withProofSession(context.Background(), session)
		scope := newProofScope(ctx, "t_s", f.roots(), nil).withWork(f.work)
		for _, res := range []cmdResult{{ExitCode: 10}, {ExitCode: 0, TimedOut: true}, {ExitCode: -1, Signaled: true}, {ExitCode: 6}} {
			_, hit, run := scope.lookup(ctx, "prove", "cbmc", []string{"cbmc"}, f.work, f.argv(), nil)
			if hit || run == nil {
				t.Fatal("unexpected hit on an empty session")
			}
			run.commit(res)
		}
		if stored, _ := session.Results(); len(stored) != 0 {
			t.Fatalf("a failing run was stored: %+v", stored)
		}
		_, _, run := scope.lookup(ctx, "prove", "cbmc", []string{"cbmc"}, f.work, f.argv(), nil)
		run.commit(cmdResult{ExitCode: 0, Stdout: "VERIFICATION SUCCESSFUL\n"})
		stored, _ := session.Results()
		if len(stored) != 1 {
			t.Fatalf("a passing run was not stored: %d", len(stored))
		}
		// The host round trip: store, load, hit with the same output.
		store := ProofStore{Dir: t.TempDir()}
		store.Save(image, "t_s", stored, nil)
		in := store.Load(image, "t_s")
		if in == nil || len(in.Records) != 1 {
			t.Fatalf("store round trip lost the record: %+v", in)
		}
		ctx2 := withProofSession(context.Background(), NewProofSession(in))
		scope2 := newProofScope(ctx2, "t_s", f.roots(), nil).withWork(f.work)
		got, hit, _ := scope2.lookup(ctx2, "prove", "cbmc", []string{"cbmc"}, f.work, f.argv(), nil)
		if !hit || got.Stdout != "VERIFICATION SUCCESSFUL\n" || got.ExitCode != 0 {
			t.Fatalf("no replay of the stored proof: hit=%t %+v", hit, got)
		}
		// CP 8.21e: the store is no longer split by image: another image
		// loads the record, and its key (the goto program and the tool
		// identities, or the input key with the image ID) decides a hit.
		if other := store.Load("sha256:2222222222222222222222222222222222222222222222222222222222222222", "t_s"); other == nil || len(other.Records) != 1 {
			t.Fatalf("the v2 store hid a record from another image: %+v", other)
		}
	})

	t.Run("store_refuses_volatile_dirs", func(t *testing.T) {
		t.Setenv("TARTARUS_PROOF_DIR", filepath.Join(os.TempDir(), "tartarus-proofs"))
		if s := DefaultProofStore(); s.Dir != "" {
			t.Fatalf("a proof store under the temp dir was accepted: %s", s.Dir)
		}
		t.Setenv("TARTARUS_PROOF_DIR", "")
		t.Setenv("TARTARUS_CACHE_DIR", filepath.Join(t.TempDir(), "run-cache"))
		home, err := os.UserHomeDir()
		if err != nil {
			t.Skip("no home directory")
		}
		if s := DefaultProofStore(); s.Dir != filepath.Join(home, ".cache", "tartarus", "proofs") {
			t.Fatalf("the proof store followed TARTARUS_CACHE_DIR: %q", s.Dir)
		}
		t.Setenv("TARTARUS_CACHE_DIR", filepath.Join(home, ".cache", "tartarus", "runs", "test"))
		t.Setenv("TARTARUS_PROOF_DIR", filepath.Join(os.Getenv("TARTARUS_CACHE_DIR"), "proofs"))
		if s := DefaultProofStore(); s.Dir != "" {
			t.Fatal("accepted a proof store inside the disposable run cache")
		}
		t.Setenv("TARTARUS_PROOF_DIR", "")
		t.Setenv("TARTARUS_PROOF_CACHE", "off")
		if s := DefaultProofStore(); s.Dir != "" {
			t.Fatal("TARTARUS_PROOF_CACHE=off did not turn the store off")
		}
	})

	t.Run("store_resolves_missing_child_of_symlink", func(t *testing.T) {
		dir := t.TempDir()
		alias := filepath.Join(dir, "alias")
		if err := os.Symlink(dir, alias); err != nil {
			t.Fatal(err)
		}
		root, err := filepath.EvalSymlinks(dir)
		if err != nil {
			t.Fatal(err)
		}
		got, err := proofStorePath(filepath.Join(alias, "new", "proofs"))
		if err != nil || got != filepath.Join(root, "new", "proofs") {
			t.Fatalf("resolved store = %q, err = %v", got, err)
		}
		t.Setenv("TARTARUS_CACHE_DIR", root)
		t.Setenv("TARTARUS_PROOF_DIR", filepath.Join(alias, "new", "proofs"))
		if s := DefaultProofStore(); s.Dir != "" {
			t.Fatal("accepted a symlink into a disposable cache")
		}
	})

	t.Run("sweep_caps", func(t *testing.T) {
		store := ProofStore{Dir: t.TempDir()}
		dir, _ := store.sliceDir(image, "t_s")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		now := time.Now()
		write := func(name string, age time.Duration, size int) {
			p := filepath.Join(dir, name)
			if err := os.WriteFile(p, make([]byte, size), 0o600); err != nil {
				t.Fatal(err)
			}
			_ = os.Chtimes(p, now.Add(-age), now.Add(-age))
		}
		write(strings.Repeat("a", 64)+".json", 20*24*time.Hour, 10) // too old
		write(strings.Repeat("b", 64)+".json", 2*time.Hour, 100)    // oldest of the rest: over the byte cap
		write(strings.Repeat("c", 64)+".json", time.Hour, 100)
		res := store.Sweep(ProofStoreMaxAge, 150, now)
		if res.Removed != 2 {
			t.Fatalf("sweep removed %d, want 2", res.Removed)
		}
		if _, err := os.Stat(filepath.Join(dir, strings.Repeat("c", 64)+".json")); err != nil {
			t.Fatal("the newest record was evicted")
		}
	})
}

// TestKeyedProgramIsProved (CP 9.14a): goto-cc builds the program of a run once, for its
// key and for the proof, so the key names the program that was proved even when a header
// changes meanwhile. Where the prover reads the C itself, the files are read again before
// the proof is stored, as ever.
func TestKeyedProgramIsProved(t *testing.T) {
	const builds = "BUILDS"
	fakeTool(t, "goto-cc", `out=""; all=""
while [ $# -gt 0 ]; do case "$1" in -o) out="$2"; shift;; -I*/inc) all="$all ${1#-I}/tartarus_types.h";; *.c) all="$all $1";; esac; shift; done
cat $all > "$out"; echo x >> "$`+builds+`"
`)
	for _, bin := range []string{"goto-cc", "goto-instrument", "cbmc"} {
		setProverVersion(t, bin, "6.6.0")
	}
	for _, bin := range []string{"goto-instrument", "cbmc"} {
		fakeTool(t, bin, "exit 0\n")
	}
	header := func(f proofKeyFixture) string { return filepath.Join(f.inc, "tartarus_types.h") }
	source := func(f proofKeyFixture) string { return filepath.Join(f.slice, "s.c") }
	for name, c := range map[string]struct {
		bins   []string
		edit   func(f proofKeyFixture) string // the file that changes while the proof runs
		builds int
		stored bool
	}{
		"nothing changes":                  {[]string{"goto-cc", "goto-instrument", "cbmc"}, nil, 1, true},
		"a header outside the slice":       {[]string{"goto-cc", "goto-instrument", "cbmc"}, header, 1, true},
		"a source of the slice":            {[]string{"goto-cc", "goto-instrument", "cbmc"}, source, 1, false},
		"cbmc reads the C":                 {[]string{"cbmc"}, nil, 2, true},
		"cbmc reads the C, and it changes": {[]string{"cbmc"}, header, 2, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := newProofKeyFixture(t, t.TempDir())
			count := filepath.Join(t.TempDir(), "builds")
			t.Setenv(builds, count)
			session := NewProofSession(&ProofCacheInput{ImageID: "sha256:" + strings.Repeat("1", 64)})
			ctx := withProofSession(context.Background(), session)
			scope := newProofScope(ctx, "t_s", f.roots(), nil).withWork(f.work)
			_, hit, run := scope.lookup(ctx, "asm-prove", "cbmc", c.bins, f.work, f.argv(), nil)
			if hit || run == nil {
				t.Fatal("no run to store")
			}
			if c.edit != nil {
				if err := os.WriteFile(c.edit(f), []byte("typedef long t_i32;\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if c.builds == 1 {
				front, _, inputs := splitAsmCBMCArgs(f.argv())
				gb, res := buildGoto(ctx, f.work, front, inputs, false)
				if raw, err := os.ReadFile(gb); err != nil || res.ExitCode != 0 || strings.Contains(string(raw), "long") {
					t.Errorf("the proof does not take the program of its key: %v %q", err, raw)
				}
			}
			run.commit(cmdResult{Stdout: "VERIFICATION SUCCESSFUL\n"})
			if stored, _ := session.Results(); (len(stored) == 1) != c.stored {
				t.Errorf("stored %d proofs, want one: %t", len(stored), c.stored)
			}
			if raw, _ := os.ReadFile(count); len(raw) != 2*c.builds {
				t.Errorf("built %d times, want %d", len(raw)/2, c.builds)
			}
			dropGoto(f.work)
			if left, _ := filepath.Glob(filepath.Join(f.work, "*.gb*")); len(left) != 0 {
				t.Errorf("left behind: %v", left)
			}
		})
	}
}

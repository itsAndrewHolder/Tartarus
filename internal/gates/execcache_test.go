package gates

import (
	"bytes"
	"context"
	"debug/elf"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
	"github.com/itsAndrewHolder/Tartarus/internal/scripttest"
)

// CP 8.21e: execution results keyed by what runs (execcache.go).

// writeProg writes an executable shell program into dir that records each
// execution in marker and prints body.
func writeProg(t *testing.T, dir, marker, body string) string {
	t.Helper()
	path := filepath.Join(dir, "prog")
	script := "#!/bin/sh\necho ran >> " + marker + "\n" + body + "\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func execRuns(t *testing.T, marker string) int {
	t.Helper()
	raw, err := os.ReadFile(marker)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(raw), "ran\n")
}

// specIn is one run of the program in a fresh work dir (a fresh temp dir,
// as each gate makes), printing the work dir so the replay must restore it.
func specIn(t *testing.T, marker, body string) execSpec {
	t.Helper()
	work := t.TempDir()
	bin := writeProg(t, work, marker, body)
	return execSpec{gate: "L4-gcc-O2", step: "l4-run", timeout: 10 * time.Second, dir: work, bin: bin,
		roots: []proofRoot{{"work", work}}}
}

// session returns a runner session holding the records of earlier sessions.
func session(records []ExecRecord, audit int) *ExecSession {
	return NewExecSession(&ExecCacheInput{Slice: "t_demo", Records: records}, audit)
}

// runAndStore runs spec in a session and returns the records stored when the
// gate passed.
func runAndStore(t *testing.T, s *ExecSession, spec execSpec, passed bool) (cmdResult, []ExecRecord) {
	t.Helper()
	res := runExec(withExecSession(context.Background(), s), spec)
	s.Commit(func(string) bool { return passed })
	recs, _, _ := s.Results()
	return res, recs
}

func TestBinaryKeyedReuse(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	body := `echo "T_DIFF: v=1 dir=$PWD"`

	t.Run("identical_program_replays", func(t *testing.T) {
		marker := filepath.Join(t.TempDir(), "marker")
		first := specIn(t, marker, body)
		res, recs := runAndStore(t, session(nil, 0), first, true)
		if res.ExitCode != 0 || len(recs) != 1 || execRuns(t, marker) != 1 {
			t.Fatalf("cold run: exit %d, %d records, %d runs", res.ExitCode, len(recs), execRuns(t, marker))
		}
		second := specIn(t, marker, body)
		s := session(recs, 0)
		got, stored := runAndStore(t, s, second, true)
		if execRuns(t, marker) != 1 {
			t.Fatalf("identical program ran again (%d runs)", execRuns(t, marker))
		}
		if len(stored) != 0 || s.ReuseNote(second.gate) != "reused: identical program (1 of 1 run(s))" {
			t.Fatalf("stored %d, note %q", len(stored), s.ReuseNote(second.gate))
		}
		// The replay names this run's own work dir, not the stored one.
		if want := "T_DIFF: v=1 dir=" + second.dir; strings.TrimSpace(got.Stdout) != want {
			t.Fatalf("replayed stdout %q, want %q", got.Stdout, want)
		}
	})

	t.Run("any_change_runs", func(t *testing.T) {
		for name, mutate := range map[string]func(*execSpec){
			"program": func(s *execSpec) {
				_ = os.WriteFile(s.bin, append(mustRead(t, s.bin), []byte("echo extra\n")...), 0o755)
			},
			"args":     func(s *execSpec) { s.args = []string{"-x"} },
			"env":      func(s *execSpec) { s.env = []string{"ASAN_OPTIONS=detect_leaks=0"} },
			"deadline": func(s *execSpec) { s.timeout = 11 * time.Second },
			"step":     func(s *execSpec) { s.step = "l3-user" },
			"input_file": func(s *execSpec) {
				in := filepath.Join(s.dir, "input.bin")
				_ = os.WriteFile(in, []byte("changed"), 0o600)
				s.args = []string{in}
			},
		} {
			t.Run(name, func(t *testing.T) {
				marker := filepath.Join(t.TempDir(), "marker")
				first := specIn(t, marker, body)
				if name == "input_file" {
					in := filepath.Join(first.dir, "input.bin")
					_ = os.WriteFile(in, []byte("original"), 0o600)
					first.args = []string{in}
				}
				_, recs := runAndStore(t, session(nil, 0), first, true)
				second := specIn(t, marker, body)
				if name == "input_file" {
					in := filepath.Join(second.dir, "input.bin")
					_ = os.WriteFile(in, []byte("original"), 0o600)
					second.args = []string{in}
				}
				mutate(&second)
				runAndStore(t, session(recs, 0), second, true)
				if execRuns(t, marker) != 2 {
					t.Fatalf("changed %s replayed a stored run (%d runs)", name, execRuns(t, marker))
				}
			})
		}
	})

	t.Run("failed_gate_not_stored", func(t *testing.T) {
		marker := filepath.Join(t.TempDir(), "marker")
		if _, recs := runAndStore(t, session(nil, 0), specIn(t, marker, body), false); len(recs) != 0 {
			t.Fatalf("a run of a failed gate was stored: %d", len(recs))
		}
	})

	t.Run("timeout_not_stored", func(t *testing.T) {
		marker := filepath.Join(t.TempDir(), "marker")
		spec := specIn(t, marker, "exec sleep 5")
		spec.timeout = 200 * time.Millisecond
		if res, recs := runAndStore(t, session(nil, 0), spec, true); !res.TimedOut || len(recs) != 0 {
			t.Fatalf("timed out %t, stored %d", res.TimedOut, len(recs))
		}
	})

	t.Run("outputs_and_words_replay", func(t *testing.T) {
		marker := filepath.Join(t.TempDir(), "marker")
		mk := func(token string) execSpec {
			s := specIn(t, marker, `echo "T_DIFF: boot ${2#-- }" > "$PWD/console.log"`)
			s.args = []string{"-append", "-- " + token}
			s.words = []proofRoot{{"boot-token", token}}
			s.outputs = []string{filepath.Join(s.dir, "console.log")}
			return s
		}
		_, recs := runAndStore(t, session(nil, 0), mk("aaaa1111aaaa1111"), true)
		second := mk("bbbb2222bbbb2222")
		runAndStore(t, session(recs, 0), second, true)
		if execRuns(t, marker) != 1 {
			t.Fatalf("a boot differing only by its token ran again")
		}
		if got := strings.TrimSpace(string(mustRead(t, second.outputs[0]))); got != "T_DIFF: boot bbbb2222bbbb2222" {
			t.Fatalf("replayed output %q", got)
		}
	})

	t.Run("derived_input_keys_its_sources", func(t *testing.T) {
		marker := filepath.Join(t.TempDir(), "marker")
		mk := func(src, stamp string) execSpec {
			s := specIn(t, marker, body)
			img := filepath.Join(s.dir, "fd.img")
			_ = os.WriteFile(img, []byte("floppy "+stamp), 0o600)
			exe := filepath.Join(s.dir, "TEST.EXE")
			_ = os.WriteFile(exe, []byte(src), 0o600)
			s.args = []string{"-drive", "file=" + img + ",format=raw,if=floppy"}
			s.derived = map[string][]string{img: {exe}}
			return s
		}
		_, recs := runAndStore(t, session(nil, 0), mk("exe v1", "12:00"), true)
		runAndStore(t, session(recs, 0), mk("exe v1", "12:01"), true)
		if execRuns(t, marker) != 1 {
			t.Fatal("a floppy differing only by copy time ran again")
		}
		runAndStore(t, session(recs, 0), mk("exe v2", "12:02"), true)
		if execRuns(t, marker) != 2 {
			t.Fatal("a floppy holding another program replayed")
		}
	})

	t.Run("image_digest", func(t *testing.T) {
		raw := hostELF(t)
		base := ImageDigest(raw)
		if !strings.HasPrefix(base, "elf:") {
			t.Fatalf("not read as ELF: %s", base)
		}
		f, err := elf.NewFile(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		// Bytes no segment maps (appended, or a section outside every
		// segment) leave the digest; a byte inside a loaded segment does not.
		if ImageDigest(append(append([]byte(nil), raw...), "trailing symbols"...)) != base {
			t.Error("bytes outside every segment changed the digest")
		}
		var load *elf.Prog
		for _, p := range f.Progs {
			if p.Type == elf.PT_LOAD && p.Filesz > 64 {
				load = p
				break
			}
		}
		if load == nil {
			t.Fatal("no PT_LOAD")
		}
		flipped := append([]byte(nil), raw...)
		flipped[load.Off+load.Filesz/2] ^= 0xff
		if ImageDigest(flipped) == base {
			t.Error("a changed loaded byte kept the digest")
		}
		// e_flags (an ABI choice) is keyed though elf.FileHeader omits it.
		flagged := append([]byte(nil), raw...)
		off := 0x24
		if f.Class == elf.ELFCLASS64 {
			off = 0x30
		}
		flagged[off] ^= 0x01
		if ImageDigest(flagged) == base {
			t.Error("a changed e_flags kept the digest")
		}
		if id := f.Section(".note.gnu.build-id"); id != nil && id.Size > 16 {
			changed := append([]byte(nil), raw...)
			changed[id.Offset+id.Size-1] ^= 0xff
			if ImageDigest(changed) != base {
				t.Error("a changed build-id changed the digest")
			}
		}
		if ImageDigest([]byte("not an elf")) == ImageDigest([]byte("not an elf!")) {
			t.Error("raw digest ignores content")
		}
	})

	t.Run("temp_dir_names_masked", func(t *testing.T) {
		a := []byte("x /tmp/tartarus-l4-x0123456789abcdef/a.c y")
		b := []byte("x /tmp/tartarus-l4-xfedcba9876543210/a.c y")
		if !bytes.Equal(maskTempDirs(a), maskTempDirs(b)) || len(maskTempDirs(a)) != len(a) {
			t.Fatalf("mask: %q vs %q", maskTempDirs(a), maskTempDirs(b))
		}
		if bytes.Equal(maskTempDirs([]byte("/tmp/tartarus-l4-x0123456789abcdef/a.c")), maskTempDirs([]byte("/tmp/tartarus-l4-x0123456789abcdef/b.c"))) {
			t.Fatal("mask hides the file name")
		}
		dir, err := mkdirTempFixed("tartarus-test")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(dir)
		if !tempDirRand.MatchString(dir) {
			t.Fatalf("%s does not have the fixed-length form", dir)
		}
	})

	t.Run("store_round_trip", func(t *testing.T) {
		store := ExecStore{Dir: t.TempDir()}
		rec := ExecRecord{Schema: execSchema, Key: strings.Repeat("a", 64), Slice: "t_demo", Gate: "L4-gcc-O2", Step: "l4-run", Stdout: "T_DIFF: x"}
		store.Save("t_demo", []ExecRecord{rec}, nil)
		got := store.Load("t_demo")
		if len(got.Records) != 1 || got.Records[0].Stdout != "T_DIFF: x" {
			t.Fatalf("load: %+v", got)
		}
		if len(store.Load("t_other").Records) != 0 {
			t.Fatal("another slice read the record")
		}
		store.Delete("t_demo", rec.Key)
		if len(store.Load("t_demo").Records) != 0 {
			t.Fatal("delete kept the record")
		}
	})
}

// A run with threads is one sample of many orders: ThreadSanitizer missed a
// planted race once, and the store repeated that pass (CP 9.13m).
func TestThreadRunsAreNeverStored(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	for _, c := range []struct {
		name, gate, env string
		runs            int
	}{
		{"tsan", "L4-tsan", "TSAN_OPTIONS=halt_on_error=1", 2},
		{"tsan_in_another_gate", "L4-other", "TSAN_OPTIONS=halt_on_error=1", 2},
		{"asan", "L4-asan-ubsan", "ASAN_OPTIONS=detect_leaks=1", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "marker")
			var recs []ExecRecord
			for range 2 {
				spec := specIn(t, marker, `echo "T_DIFF: v=1"`)
				spec.gate, spec.env = c.gate, []string{c.env}
				var stored []ExecRecord
				var res cmdResult
				if res, stored = runAndStore(t, session(recs, 0), spec, true); res.ExitCode != 0 {
					t.Fatalf("exit %d", res.ExitCode)
				}
				recs = append(recs, stored...)
			}
			if got := execRuns(t, marker); got != c.runs || len(recs) != 2-c.runs {
				t.Fatalf("one program checked twice ran %d times and left %d records, want %d and %d", got, len(recs), c.runs, 2-c.runs)
			}
		})
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// hostELF is a copy of an ELF the host runs.
func hostELF(t *testing.T) []byte {
	t.Helper()
	for _, name := range []string{"true", "ls", "sh"} {
		if p, err := exec.LookPath(name); err == nil {
			if raw, err := os.ReadFile(p); err == nil && bytes.HasPrefix(raw, []byte("\x7fELF")) {
				return raw
			}
		}
	}
	t.Skip("no host ELF")
	return nil
}

// fakeProver installs goto-cc and cbmc stand-ins on PATH: goto-cc "compiles"
// by dropping /* */ comments from its inputs and writing them with the
// front-end flags, so a comment edit keeps the goto program and a code edit
// changes it.
func fakeProver(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	gotoCC := `#!/bin/sh
case "$1" in --version) echo "goto-cc 6.6.0 (fake)"; exit 0;; esac
out=""; front=""; inputs=""
while [ $# -gt 0 ]; do
  case "$1" in
    -o) out="$2"; shift 2; continue;;
    -*) front="$front $1";;
    *) inputs="$inputs $1";;
  esac
  shift
done
{ echo "front:$front"; for f in $inputs; do sed -e 's|/\*[^*]*\*/||g' "$f"; done; } > "$out"
`
	cbmc := "#!/bin/sh\necho \"cbmc 6.6.0 (fake)\"\n"
	for name, body := range map[string]string{"goto-cc": gotoCC, "cbmc": cbmc} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	proverVersions.Clear()
	execIdentities.Clear()
	t.Cleanup(func() { proverVersions.Clear(); execIdentities.Clear() })
}

const (
	testImageA = "sha256:" + "1111111111111111111111111111111111111111111111111111111111111111"
	testImageB = "sha256:" + "2222222222222222222222222222222222222222222222222222222222222222"
)

func TestProofKeyedReuse(t *testing.T) {
	if _, err := exec.LookPath("sed"); err != nil {
		t.Skip("no sed")
	}
	fakeProver(t)
	ctx := context.Background()
	// keyFor stages src (and a header) in a fresh dir and returns the proof
	// key a run on image would use, plus whether it is the goto key.
	inc := t.TempDir() // the image's include tree: one fixed path
	keyFor := func(t *testing.T, image, src, header string, extra ...string) (string, bool) {
		t.Helper()
		work := t.TempDir()
		if err := os.WriteFile(filepath.Join(work, "h.c"), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(inc, "t.h"), []byte(header), 0o600); err != nil {
			t.Fatal(err)
		}
		s := NewProofSession(&ProofCacheInput{ImageID: image})
		scope := newProofScope(withProofSession(ctx, s), "t_demo", []proofRoot{{"l5tmp", work}}, map[string]string{})
		if scope == nil {
			t.Fatal("no scope")
		}
		scope = scope.withWork(work)
		argv := append([]string{"--c89", "-I" + inc, "--unwind", "4", "--bounds-check"}, extra...)
		argv = append(argv, filepath.Join(work, "h.c"))
		_, isGoto := scope.gotoKey(ctx, "prove", "cbmc", []string{"cbmc"}, work, argv, nil)
		k, ok := scope.key(ctx, "prove", "cbmc", []string{"cbmc"}, work, argv, nil)
		if !ok {
			t.Fatal("no key")
		}
		return k, isGoto
	}
	src := "/* doc */ int f(int x) { return x + 1; }\n"
	base, isGoto := keyFor(t, testImageA, src, "/* header v1 */\n")
	if !isGoto {
		t.Fatal("the run did not take the goto key")
	}
	t.Run("comment_and_header_and_image_keep", func(t *testing.T) {
		if k, _ := keyFor(t, testImageA, "/* other doc */ int f(int x) { return x + 1; }\n", "/* header v1 */\n"); k != base {
			t.Error("a comment edit changed the key")
		}
		if k, _ := keyFor(t, testImageB, src, "/* header v2, unrelated */\n"); k != base {
			t.Error("an image rebuild or an unrelated header edit changed the key")
		}
	})
	t.Run("code_and_options_change", func(t *testing.T) {
		if k, _ := keyFor(t, testImageA, "int f(int x) { return x + 2; }\n", "/* header v1 */\n"); k == base {
			t.Error("a code edit kept the key")
		}
		if k, _ := keyFor(t, testImageA, src, "/* header v1 */\n", "--pointer-check"); k == base {
			t.Error("a new prover option kept the key")
		}
	})
	t.Run("arch_flag_falls_back_to_input_key", func(t *testing.T) {
		a, isGoto := keyFor(t, testImageA, src, "/* header v1 */\n", "--32")
		if isGoto {
			t.Fatal("--32 took the goto key")
		}
		if b, _ := keyFor(t, testImageB, src, "/* header v1 */\n", "--32"); a == b {
			t.Error("the input key ignores the image")
		}
	})
	t.Run("store_not_split_by_image", func(t *testing.T) {
		store := ProofStore{Dir: t.TempDir()}
		rec := ProofRecord{Schema: proofSchema, Key: base, Engine: "cbmc", EngineVersion: "cbmc 6.6.0", ImageID: testImageA, Slice: "t_demo", Step: "prove"}
		store.Save(testImageA, "t_demo", []ProofRecord{rec}, nil)
		in := store.Load(testImageB, "t_demo")
		if in == nil || len(in.Records) != 1 {
			t.Fatalf("a proof made on image A is not offered on image B: %+v", in)
		}
		store.Delete(testImageB, "t_demo", base)
		if len(store.Load(testImageA, "t_demo").Records) != 0 {
			t.Fatal("delete kept the proof")
		}
	})
}

// TestProofKeySeesWhatTheProverSees (CP 9.13m): cbmc reads C with the macros of gcc's
// own dialect, goto-cc with those of the plain standard. Code that only the first
// one sees is part of the key, or an edit of it would leave an old proof standing.
func TestProofKeySeesWhatTheProverSees(t *testing.T) {
	cc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("no gcc")
	}
	fakeProver(t)
	gotoCC, err := exec.LookPath("goto-cc")
	if err != nil {
		t.Fatal(err)
	}
	fake := "#!/bin/sh\ncase \"$1\" in --version) echo 'goto-cc 6.6.0 (fake)'; exit 0;; esac\nexec " + cc + " -E -P \"$@\"\n"
	if err := os.WriteFile(gotoCC, []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	key := func(std, src string) string {
		work := t.TempDir()
		if err := os.WriteFile(filepath.Join(work, "h.c"), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		scope := newProofScope(withProofSession(ctx, NewProofSession(&ProofCacheInput{ImageID: testImageA})), "t_demo", []proofRoot{{"l5tmp", work}}, map[string]string{}).withWork(work)
		argv := []string{std, "--unwind", "4", filepath.Join(work, "h.c")}
		k, ok := scope.gotoKey(ctx, "prove", "cbmc", []string{"cbmc"}, work, argv, nil)
		if !ok {
			t.Fatal("no goto key")
		}
		return k
	}
	for _, c := range []struct{ std, when string }{
		{"--c89", "#ifndef __STRICT_ANSI__"}, {"--c11", "#ifndef __STRICT_ANSI__"}, {"--c89", "#ifdef linux"}, {"--c89", "#ifdef unix"},
		{"--c99", "#ifdef __STDC_UTF_16__"}, {"--c99", "#ifdef __STDC_UTF_32__"},
	} {
		program := c.when + "\nint f(int x) { return %s; }\n#else\nint f(int x) { return x; }\n#endif\n"
		if key(c.std, fmt.Sprintf(program, "x")) == key(c.std, fmt.Sprintf(program, "100 / x")) {
			t.Errorf("%s: an edit under %q keeps the key, and the prover sees it", c.std, c.when)
		}
		if key(c.std, fmt.Sprintf(program, "x")) != key(c.std, fmt.Sprintf(program, "x")) {
			t.Errorf("%s: the same program has two keys", c.std)
		}
	}
}

func TestCacheAudit(t *testing.T) {
	ctx := context.Background()
	t.Run("exec_planted_wrong_record_fails", func(t *testing.T) {
		marker := filepath.Join(t.TempDir(), "marker")
		first := specIn(t, marker, `echo "T_DIFF: v=1"`)
		_, recs := runAndStore(t, session(nil, 0), first, true)
		planted := recs[0]
		planted.Stdout = "T_DIFF: v=999\n" // a wrong stored verdict
		for _, tc := range []struct {
			name  string
			rec   ExecRecord
			audit int
			match bool
		}{{"wrong", planted, 100, false}, {"right", recs[0], 100, true}} {
			t.Run(tc.name, func(t *testing.T) {
				s := session([]ExecRecord{tc.rec}, tc.audit)
				res := runExec(withExecSession(ctx, s), specIn(t, marker, `echo "T_DIFF: v=1"`))
				_, _, audits := s.Results()
				if len(audits) != 1 || audits[0].Match != tc.match || audits[0].Key != tc.rec.Key || audits[0].Kind != "exec" {
					t.Fatalf("audits %+v", audits)
				}
				if strings.TrimSpace(res.Stdout) != "T_DIFF: v=1" {
					t.Fatalf("an audited run must return the fresh result, got %q", res.Stdout)
				}
			})
		}
		s := session([]ExecRecord{planted}, 0)
		res := runExec(withExecSession(ctx, s), specIn(t, marker, `echo "T_DIFF: v=1"`))
		if _, _, audits := s.Results(); len(audits) != 0 || !strings.Contains(res.Stdout, "999") {
			t.Fatal("audit 0 must replay without re-running")
		}
	})

	t.Run("exec_sanitizer_report_on_stderr_differs", func(t *testing.T) {
		// Same exit code and stdout; the stored run had no sanitizer report
		// and the fresh one prints one on stderr (UBSan without halt).
		marker := filepath.Join(t.TempDir(), "marker")
		_, recs := runAndStore(t, session(nil, 0), specIn(t, marker, `echo "T_DIFF: v=1"; echo "x.c:3:5: runtime error: signed integer overflow" >&2`), true)
		clean := recs[0]
		clean.Stderr = ""
		s := session([]ExecRecord{clean}, 100)
		runExec(withExecSession(ctx, s), specIn(t, marker, `echo "T_DIFF: v=1"; echo "x.c:3:5: runtime error: signed integer overflow" >&2`))
		if _, _, audits := s.Results(); len(audits) != 1 || audits[0].Match {
			t.Fatalf("a sanitizer report on stderr must fail the audit: %+v", audits)
		}
	})

	t.Run("option_value_paths_are_keyed", func(t *testing.T) {
		// In the work root: a file outside every root is an image file,
		// read once per process.
		marker := filepath.Join(t.TempDir(), "marker")
		spec := specIn(t, marker, `echo "T_DIFF: ok"`)
		in := filepath.Join(spec.dir, "kernel.img")
		if err := os.WriteFile(in, []byte("one"), 0o644); err != nil {
			t.Fatal(err)
		}
		spec.args = []string{"--kernel=" + in}
		k1, ok := spec.key(ctx)
		if !ok {
			t.Fatal("no key")
		}
		if err := os.WriteFile(in, []byte("two"), 0o644); err != nil {
			t.Fatal(err)
		}
		if k2, _ := spec.key(ctx); k2 == k1 {
			t.Error("a changed --opt=<path> file kept the key")
		}
	})

	t.Run("proof_mismatch", func(t *testing.T) {
		s := NewProofSessionAudit(&ProofCacheInput{ImageID: testImageA}, 100)
		run := &proofRun{scope: &proofScope{s: s}, key: strings.Repeat("b", 64), step: "prove", audited: true}
		run.audit(cmdResult{ExitCode: 10})
		run2 := &proofRun{scope: &proofScope{s: s}, key: strings.Repeat("c", 64), step: "prove", audited: true}
		run2.audit(cmdResult{ExitCode: 0})
		a := s.Audits()
		if len(a) != 2 || a[0].Match || !a[1].Match {
			t.Fatalf("proof audits %+v", a)
		}
	})

	t.Run("gate_cache_planted_wrong_entry", func(t *testing.T) {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "unit.c"), []byte("int foo(void);"), 0o600); err != nil {
			t.Fatal(err)
		}
		in, err := NewCacheInput(root, &contract.Manifest{Compliance: contract.ComplianceC89LP64}, "sha256:one", []string{"verify"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		in.Plans = testPlans("L3-sparc-leon3")
		passGate := testPass("L3-sparc-leon3")
		failGate := diag.GateResult{Name: "L3-sparc-leon3", Status: diag.StatusFail}
		// The planted entry claims layer3 passed; the fresh run fails it.
		plant := func(c GateCache) {
			c.write(Key(in, "layer3"), VerifyInvocation{Gates: []diag.GateResult{passGate}})
		}
		run := func(c GateCache, fresh diag.GateResult) diag.Report {
			report, err := RunVerifyCached(ctx, c, func() (CacheInput, error) { return in, nil }, "verify",
				func(inputs VerifyInvocations) (VerifyCacheResponse, error) {
					r := VerifyCacheResponse{Report: diag.Report{Phase: diag.PhaseVerify, Status: fresh.Status, Gates: []diag.GateResult{fresh}}}
					if _, replayed := inputs["layer3"]; replayed {
						r.Report = diag.Report{Phase: diag.PhaseVerify, Status: diag.StatusPass, Gates: []diag.GateResult{passGate}}
						return r, nil
					}
					if fresh.Status == diag.StatusPass {
						r.Invocations = VerifyInvocations{"layer3": {Gates: []diag.GateResult{fresh}}}
					}
					return r, nil
				})
			if err != nil {
				t.Fatal(err)
			}
			return report
		}
		t.Setenv(envcfg.CacheAuditEnv, "100")
		c := GateCache{Dir: t.TempDir()}
		plant(c)
		report := run(c, failGate)
		if report.Status != diag.StatusFail || len(report.Diagnostics) == 0 || report.Diagnostics[len(report.Diagnostics)-1].RuleID != "T-CACHE-AUDIT" ||
			!strings.Contains(report.Diagnostics[len(report.Diagnostics)-1].Message, Key(in, "layer3")) {
			t.Fatalf("planted entry not caught: %+v", report)
		}
		var gone VerifyInvocation
		if c.read(Key(in, "layer3"), &gone) {
			t.Fatal("the mismatched entry was not deleted")
		}
		c2 := GateCache{Dir: t.TempDir()}
		plant(c2)
		if report := run(c2, passGate); report.Status != diag.StatusPass {
			t.Fatalf("a right entry failed the audit: %+v", report)
		}
		t.Setenv(envcfg.CacheAuditEnv, "0")
		c3 := GateCache{Dir: t.TempDir()}
		plant(c3)
		if report := run(c3, failGate); report.Status != diag.StatusPass {
			t.Fatal("audit 0 must replay the entry")
		}
	})

	t.Run("verify_run_reads_the_log", func(t *testing.T) {
		// CP 9.13e: a fixture that must fail hides one more error in its
		// report, so the last step of make verify-run reads the audit log.
		in := CacheInput{Tree: "t", Image: "sha256:one", Plans: testPlans("L3-sparc-leon3")}
		t.Setenv(envcfg.CacheAuditEnv, "100")
		stage := scripttest.Stage(t, "../..", "scripts/cache-audit-check.sh")
		check := func(t *testing.T, root, percent string) (string, bool) {
			t.Helper()
			out, err := exec.Command(filepath.Join(stage, "scripts", "cache-audit-check.sh"), root, percent).CombinedOutput()
			return string(out), err == nil
		}
		for _, tc := range []struct {
			name, fresh string
			stack       *diag.StackReport
			traces      []TraceResult
			want        string
			ok          bool
		}{
			{"wrong", diag.StatusFail, nil, nil, "1 of 1 compared results differ", false},
			{"other_stack_report", diag.StatusPass, &diag.StackReport{BudgetBytes: 8192}, nil, "1 of 1 compared results differ", false},
			{"other_trace", diag.StatusPass, nil, []TraceResult{{Gate: "L3-sparc-leon3", Ran: true, DiffLines: []string{"T_DIFF:x=8"}}}, "1 of 1 compared results differ", false},
			{"right", diag.StatusPass, nil, nil, "1 reused results compared with a fresh run at 100%, 0 differ", true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				root := t.TempDir()
				c := GateCache{Dir: filepath.Join(root, "gates")}
				c.write(Key(in, "layer3"), VerifyInvocation{Gates: []diag.GateResult{testPass("L3-sparc-leon3")}})
				report, err := RunVerifyCached(ctx, c, func() (CacheInput, error) { return in, nil }, "verify", func(VerifyInvocations) (VerifyCacheResponse, error) {
					l3 := []diag.GateResult{testPass("L3-sparc-leon3")}
					l3[0].Status = tc.fresh
					return VerifyCacheResponse{
						Report:      diag.Report{Phase: diag.PhaseVerify, Slice: "must_fail", Status: diag.StatusFail, Gates: append([]diag.GateResult{{Name: "L1-gcc", Status: diag.StatusFail}}, l3...)},
						Invocations: VerifyInvocations{"layer3": {Gates: l3, Stack: tc.stack, Traces: tc.traces}},
					}, nil
				})
				if err != nil || report.Status != diag.StatusFail {
					t.Fatalf("the fixture must fail either way: %v, %s", err, report.Status)
				}
				if out, ok := check(t, root, "100"); ok != tc.ok || !strings.Contains(out, tc.want) {
					t.Errorf("cache-audit-check: ok %v, %s", ok, out)
				}
			})
		}
		// A line that cannot be written is not forgotten.
		lost := t.TempDir()
		if err := os.MkdirAll(filepath.Join(lost, "gates", auditLogName), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := (GateCache{Dir: filepath.Join(lost, "gates")}).recordAudits("s", []CacheAudit{{Match: true}}); err != nil {
			t.Errorf("the marker was written: %v", err)
		}
		if err := (GateCache{Dir: filepath.Join(lost, "gates", auditLogName, "x\x00")}).recordAudits("s", []CacheAudit{{Match: true}}); err == nil {
			t.Error("neither the line nor the marker was written, and nothing says so")
		}
		if out, ok := check(t, lost, "5"); ok || !strings.Contains(out, "could not be written") {
			t.Errorf("a lost line: ok %v, %s", ok, out)
		}
		if out, ok := check(t, t.TempDir(), "5"); ok || !strings.Contains(out, "no reused result was compared") {
			t.Errorf("an audit that compared nothing: ok %v, %s", ok, out)
		}
		if out, ok := check(t, t.TempDir(), "0"); !ok {
			t.Errorf("no audit asked for: %s", out)
		}
	})

	t.Run("gate_cache_layer_not_run", func(t *testing.T) {
		// CP 8.21h: fix --apply's reverify is check --fast (L0 and L1). An
		// audited layer3 entry that run never reaches is not a mismatch and
		// stays stored; the same entry is still a mismatch when the fresh run
		// reports a layer3 gate without a clean invocation.
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "unit.c"), []byte("int foo(void);"), 0o600); err != nil {
			t.Fatal(err)
		}
		in, err := NewCacheInput(root, &contract.Manifest{Compliance: contract.ComplianceC89LP64}, "sha256:one", []string{"verify", "--fast"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		in.Plans = testPlans("L1-gcc", "L3-sparc-leon3")
		l1, l3 := testPass("L1-gcc"), testPass("L3-sparc-leon3")
		t.Setenv(envcfg.CacheAuditEnv, "100")
		for _, tc := range []struct {
			name  string
			gates []diag.GateResult
			want  string
			kept  bool
		}{
			{"fast_run_skips_layer3", []diag.GateResult{l1}, diag.StatusPass, true},
			{"layer3_reported_not_clean", []diag.GateResult{l1, {Name: "L3-sparc-leon3", Status: diag.StatusSkipped}}, diag.StatusFail, false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				c := GateCache{Dir: t.TempDir()}
				c.write(Key(in, "layer3"), VerifyInvocation{Gates: []diag.GateResult{l3}})
				report, err := RunVerifyCached(ctx, c, func() (CacheInput, error) { return in, nil }, "verify",
					func(inputs VerifyInvocations) (VerifyCacheResponse, error) {
						if _, replayed := inputs["layer3"]; replayed {
							t.Fatal("an audited entry was replayed")
						}
						return VerifyCacheResponse{Report: diag.Report{Phase: diag.PhaseVerify, Status: diag.StatusPass, Gates: tc.gates},
							Invocations: VerifyInvocations{"layer1": {Gates: []diag.GateResult{l1}}}}, nil
					})
				if err != nil {
					t.Fatal(err)
				}
				if report.Status != tc.want {
					t.Fatalf("status %s, want %s: %+v", report.Status, tc.want, report.Diagnostics)
				}
				var stored VerifyInvocation
				if c.read(Key(in, "layer3"), &stored) != tc.kept {
					t.Fatalf("layer3 entry kept=%v, want %v", !tc.kept, tc.kept)
				}
			})
		}
	})

	t.Run("response_round_trip", func(t *testing.T) {
		raw, _ := json.Marshal(VerifyCacheInput{Invocations: VerifyInvocations{}, Execs: &ExecCacheInput{Slice: "t_demo"}, Audit: 5})
		in, err := DecodeVerifyCacheInput(raw)
		if err != nil || in.Audit != 5 || in.Execs == nil || in.Execs.Slice != "t_demo" {
			t.Fatalf("decode: %+v %v", in, err)
		}
	})
}

// TestSpillMemorySkipReason (CP 8.21e): the allow-listed L4-spill skip text
// is the one spillApplies gives, so layer4 of a no_alloc or static slice is
// stored; and that of a paged slice without a container (CP 9.13b).
func TestSpillMemorySkipReason(t *testing.T) {
	for _, mem := range []string{contract.MemoryNoAlloc, contract.MemoryStatic} {
		out, run := spillApplies(&contract.Manifest{Memory: mem})
		if run || !keyedSkip(out.Gate.Summary) || out.Gate.Summary != spillMemorySkipReason(mem) {
			t.Errorf("memory %q: spillApplies = %+v (run %v); want an allow-listed skip %q", mem, out, run, spillMemorySkipReason(mem))
		}
	}
	if out, run := spillApplies(&contract.Manifest{Memory: contract.MemoryPaged}); run || !keyedSkip(out.Gate.Summary) || out.Gate.Summary != spillNoContainerReason {
		t.Errorf("a paged slice without a container: spillApplies = %+v (run %v); want an allow-listed skip", out, run)
	}
}

// TestThreadProfilesAreKnown reads the gate's source: a profile with
// "-fsanitize=thread" and without TSAN_OPTIONS would be stored in silence.
// Better, if the struct can say it: key the rule on Sanitizer == "tsan".
func TestThreadProfilesAreKnown(t *testing.T) {
	raw, err := os.ReadFile("layer4.go")
	if err != nil {
		t.Fatal(err)
	}
	profiles := regexp.MustCompile(`(?s)(?:buildProfile|qProfile)\{\s*Gate:\s*"L4-tsan".*?\n\t\t\}\)`).FindAllString(string(raw), -1)
	if len(profiles) != 2 {
		t.Fatalf("%d profiles of L4-tsan, want the core's and the quarantine's", len(profiles))
	}
	for _, p := range profiles {
		if !strings.Contains(p, `"TSAN_OPTIONS=`) || !strings.Contains(p, `"tsan"`) {
			t.Errorf("a run of this profile would be stored:\n%s", p)
		}
	}
}

// TestOldThreadRecordIsNotUsed: a run stored before CP 9.13m stays on the host
// until it is old. The runner must run the program, and not audit the record.
func TestOldThreadRecordIsNotUsed(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	for _, audit := range []int{0, 100} {
		marker := filepath.Join(t.TempDir(), "marker")
		spec := specIn(t, marker, `echo "T_DIFF: v=1"`)
		spec.gate, spec.env = "L4-tsan", []string{"TSAN_OPTIONS=halt_on_error=1"}
		key, ok := spec.key(context.Background())
		if !ok {
			t.Fatal("no key")
		}
		s := session([]ExecRecord{{Schema: execSchema, Key: key, Slice: "t_demo", Gate: spec.gate, Step: spec.step, Stdout: "T_DIFF: v=1\n"}}, audit)
		_, stored := runAndStore(t, s, spec, true)
		_, hits, audits := s.Results()
		if execRuns(t, marker) != 1 || len(stored) != 0 || len(hits) != 0 || len(audits) != 0 || s.ReuseNote(spec.gate) != "" {
			t.Errorf("audit %d: %d runs, %d records, hits %q, audits %+v", audit, execRuns(t, marker), len(stored), hits, audits)
		}
	}
}

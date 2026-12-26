package e2e

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/asmframe"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/osgen"
	"github.com/itsAndrewHolder/Tartarus/internal/osgen/frameprobe"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// frameLanes are the gates that run a hosted program with the system-call assembly:
// all four CPU files, on this kernel, under the user-mode emulator and on the kernels
// that Tartarus boots.
var frameLanes = []string{"L4-gcc-O2", "L4-clang-O2", "L4-musl", "L3-sparc-user", "L3-sparc64-user", "L3-kernel"}

// frameSlice writes the slice whose test is the program of internal/osgen/frameprobe.
func frameSlice(t *testing.T, repo string, frames asmframe.Frames, shrunk bool) string {
	t.Helper()
	program, err := frameprobe.Program(frames, shrunk)
	if err != nil {
		t.Fatal(err)
	}
	const stamp = "/* @tartarus-file version=" + version.Number + " schema=2 env=hosted mem=static compliance=portable */\n"
	root := t.TempDir()
	dir := filepath.Join(root, "t_probe")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"t_probe.h":      stamp + "#ifndef T_PROBE_H\n#define T_PROBE_H\n#include \"tartarus.h\"\n\n/* Returns v. */\nt_u32 t_probe_same(t_u32 v);\n\n#endif /* T_PROBE_H */\n",
		"t_probe.c":      stamp + "#include \"t_probe.h\"\n\nt_u32 t_probe_same(t_u32 v)\n{\n    return v;\n}\n",
		"test_t_probe.c": program,
		"tartarus.json": `{"schema_version": 2, "name": "t_probe", "mode": "greenfield", "triage": "tartarus_core", "compliance": "portable",
"purpose": "The frames of the system calls, asked of the machine (CP 9.14a)", "kind": "executable", "env": "hosted", "concurrency": "concurrent", "memory": "static",
"deps": ["../t_os"], "header": "t_probe.h", "sources": ["t_probe.c"], "tests": ["test_t_probe.c"],
"unverified_boundary": "The kernel", "max_retries": 10, "max_amendments": 3}
`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stageFixtureDeps(t, repo, "none", dir, root)
	lockSliceDir(t, dir)
	return dir
}

// TestSystemCallFrames (CP 9.14a): on every lane with the assembly, each system call
// that has a frame runs on its good path, writes to the end of the frame and nothing
// outside it. With every frame one element too small, the same program finds each one.
func TestSystemCallFrames(t *testing.T) {
	t.Parallel()
	bin, image, root := requireE2E(t)
	for name, shrunk := range map[string]bool{"as stated": false, "one element too small": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := frameSlice(t, root, osgen.Frames(), shrunk)
			for _, lane := range frameLanes {
				code, rep, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--only", lane, "--image", image, "--json")
				ran := false
				for _, g := range rep.Gates {
					ran = ran || g.Name == lane && g.Status == diag.StatusPass
					if g.Name == lane {
						t.Logf("%s: %s", lane, g.Summary)
					}
				}
				if code != 0 || !ran {
					t.Errorf("%s: the program did not end well (a result of 20 and more is the pointer %s):\n%s", lane, strings.Join(frameprobe.Pointers(), ", "), raw)
				}
			}
		})
	}
	// A frame that is too large says something that no call shows.
	t.Run("one element too large", func(t *testing.T) {
		t.Parallel()
		frames := osgen.Frames()
		frames["t_os_sys_k_read"] = asmframe.Frame{"buf": "n + 1"}
		at := slices.Index(frameprobe.Pointers(), "read buf")
		dir := frameSlice(t, root, frames, false)
		code, _, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--only", frameLanes[0], "--image", image, "--json")
		if want := fmt.Sprintf("failed (exit %d)", 20+at); code == 0 || !strings.Contains(raw, want) {
			t.Errorf("without %q:\n%s", want, raw)
		}
	})
}

// framedFixture is testdata/asm_frame with each edit (file, old text, new text) made.
func framedFixture(t *testing.T, root string, edits ...[3]string) string {
	t.Helper()
	dir := t.TempDir()
	copyDir(t, filepath.Join(root, "testdata", "asm_frame"), dir)
	for _, e := range edits {
		path := filepath.Join(dir, e[0])
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(raw), e[1]) != 1 {
			t.Fatalf("%s does not hold %q once", e[0], e[1])
		}
		if err := os.WriteFile(path, []byte(strings.Replace(string(raw), e[1], e[2], 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lockSliceDir(t, dir)
	return dir
}

// hostedFrames is the fixture as a hosted slice that depends on t_os, so that the lanes
// with a system run it and its proof links the system-call assembly.
func hostedFrames(t *testing.T, root string, edits ...[3]string) string {
	t.Helper()
	parent := t.TempDir()
	dir := filepath.Join(parent, "t_frame")
	copyDir(t, filepath.Join(root, "testdata", "asm_frame"), dir)
	hosted := strings.NewReplacer("env=freestanding", "env=hosted", `"env": "freestanding"`, `"kind": "executable", "deps": ["../t_os"], "env": "hosted"`, `"concurrency": "pure"`, `"concurrency": "concurrent"`,
		"mem=no_alloc", "mem=static", `"memory": "no_alloc"`, `"memory": "static"`)
	files, err := filepath.Glob(filepath.Join(dir, "*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		text := hosted.Replace(string(raw))
		for _, e := range edits {
			if e[0] == filepath.Base(file) {
				if strings.Count(text, e[1]) != 1 {
					t.Fatalf("%s does not hold %q once", e[0], e[1])
				}
				text = strings.Replace(text, e[1], e[2], 1)
			}
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stageFixtureDeps(t, root, "none", dir, parent)
	lockSliceDir(t, dir)
	return dir
}

const asmWritesText = `,
  "asm_writes": {
    "t_frame_fill": {
      "dst": "n"
    }
  }`

func gateNotes(rep diag.Report, gate string) (status, notes string) {
	for _, g := range rep.Gates {
		if g.Name == gate {
			return g.Status, strings.Join(g.Notes, "\n")
		}
	}
	return "", ""
}

// TestAsmFrameProofs (CP 9.14a): a proof takes any value in what an assembly function
// may write and none elsewhere. It cannot pass on memory that the function changes, a
// function without a frame fails with the line to add, and a frame has to fit the
// object that the caller gives.
func TestAsmFrameProofs(t *testing.T) {
	t.Parallel()
	bin, image, root := requireE2E(t)
	for name, c := range map[string]struct {
		edits  [][3]string
		rule   string
		want   []string
		hosted bool
	}{
		"as stated": {},
		// The words are 0 before the call; the stand-in of CP 9.14 wrote the first alone.
		"the proof reads the second element as it was": {
			edits: [][3]string{{"formal_asm_frame.c", "second <= 0xFFFFFFFFU", "second == 0U"}},
			rule:  "T-L5-CBMC", want: []string{"formal_asm_frame.c"},
		},
		"no frame": {
			edits: [][3]string{{"tartarus.json", asmWritesText, ""}},
			rule:  "T-L5-ASM-FRAME", want: []string{"t_frame_fill is assembly", "dst", `"asm_writes": {"t_frame_fill": {"dst": "n"}}`},
		},
		"more than the caller's object": {
			edits: [][3]string{{"tartarus.json", `"dst": "n"`, `"dst": "n + 2"`}},
			rule:  "T-L5-CBMC", want: []string{"asm_frame.c", "t_frame_fill may write n + 2 element(s) behind dst"},
		},
		"a size that names no parameter": {
			edits: [][3]string{{"tartarus.json", `"dst": "n"`, `"dst": "m"`}},
			rule:  "T-L5-ASM-FRAME", want: []string{"names m, which is no integer parameter"},
		},
		// The address is an integer there, so nothing says what the call writes.
		"a raw system call": {
			edits: [][3]string{
				{"formal_asm_frame.c", `#include "asm_frame.h"`, "#include \"tartarus_os_sys.h\"\n#include \"asm_frame.h\""},
				{"formal_asm_frame.c", "    t_assert(behind == 7U);", "    (void)t_os_sys_call(0U, 0U, 0U, 0U, 0U, 0U, 0U);\n    t_assert(behind == 7U);"},
			},
			rule: "T-L5-CBMC", want: []string{"formal_asm_frame.c", "t_os_sys_call writes behind an address that it gets as an integer, which no frame can say", "Let the harness define the function"}, hosted: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fixture := framedFixture
			if c.hosted {
				fixture = hostedFrames
			}
			code, rep, raw := runTartarusJSON(t, bin, "check", fixture(t, root, c.edits...), "--phase", "verify", "--only", "L5-cbmc", "--image", image, "--json")
			if c.rule == "" {
				if code != 0 {
					t.Fatalf("does not pass:\n%s", raw)
				}
				return
			}
			var said string
			for _, d := range rep.Diagnostics {
				if d.RuleID == c.rule {
					said += d.File + " " + d.Message + " " + d.Hint + "\n"
				}
			}
			if code == 0 || said == "" {
				t.Fatalf("no %s:\n%s", c.rule, raw)
			}
			for _, want := range c.want {
				if !strings.Contains(said, want) {
					t.Errorf("without %q:\n%s", want, said)
				}
			}
		})
	}
}

// TestAsmFrameProvesAgain (CP 9.14a): a proof is stored for the frame that it took for
// true. With that frame it is used again; with another one, though no line of C and no
// check changed, it is not.
func TestAsmFrameProvesAgain(t *testing.T) {
	t.Parallel()
	bin, image, root := requireE2E(t)
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	// No store may stand under /tmp (gates.DefaultProofStore).
	proofs, err := os.MkdirTemp(filepath.Join(cache, "tartarus"), "proof-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(proofs) })
	line := regexp.MustCompile(`proof cache: \S+: \d+ record\(s\) sent, (\d+) reused, (\d+) stored`)
	check := func(what, reused, stored string, edits ...[3]string) {
		t.Helper()
		// Each check has a gate cache of its own, so that the prover is asked, and the
		// proofs of the others. An audited proof would run again.
		cmd := exec.Command(bin, "check", framedFixture(t, root, edits...), "--phase", "verify", "--image", image, "--json")
		cmd.Env = append(os.Environ(), "TARTARUS_CACHE_DIR="+t.TempDir(), "TARTARUS_PROOF_DIR="+proofs, "TARTARUS_PROOF_LOG=1", "TARTARUS_PROOF_CACHE=", "TARTARUS_CACHE_AUDIT=0")
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("%s: %v\n%s%s", what, err, stdout.String(), stderr.String())
		}
		got := line.FindStringSubmatch(stderr.String())
		if got == nil {
			t.Fatalf("%s: nothing about proofs:\n%s", what, stderr.String())
		}
		if !regexp.MustCompile(reused).MatchString(got[1]) || !regexp.MustCompile(stored).MatchString(got[2]) {
			t.Errorf("%s: %s", what, got[0])
		}
	}
	const none, some = `^0$`, `^[1-9]`
	check("nothing stored", none, some)
	check("the same frame", some, none)
	check("another frame of the same size", none, some, [3]string{"tartarus.json", `"dst": "n"`, `"dst": "1 * n"`})
}

// TestAsmFramesOnTheMachine (CP 9.14a): each lane that links a slice's own assembly
// asks whether the function keeps to its frame. One element too few fails there, though
// the tests and the proof pass. What no test showed stands in the report.
func TestAsmFramesOnTheMachine(t *testing.T) {
	t.Parallel()
	bin, image, root := requireE2E(t)
	gates := map[string][]string{"L2-dos": {" on dos16", " on dos32"}, "L3-sparc-leon3": {""}, "L4-gcc-O2": {""}, "L4-clang-O2": {""}, "L4-musl": {""}}
	t.Run("as stated", func(t *testing.T) {
		t.Parallel()
		code, rep, raw := runTartarusJSON(t, bin, "check", framedFixture(t, root), "--image", image, "--json")
		if code != 0 {
			t.Fatalf("does not pass:\n%s", raw)
		}
		for gate, arches := range gates {
			for _, arch := range arches {
				if _, notes := gateNotes(rep, gate); !strings.Contains(notes, "frames that the tests kept to: ") || !strings.Contains(notes, "t_frame_fill behind dst"+arch) || strings.Contains(notes, "never changed") {
					t.Errorf("%s%s does not say that it asked: %q", gate, arch, notes)
				}
			}
		}
		for _, file := range []string{"asm_fill.i386.S", "asm_fill.sparc64.S"} {
			if _, notes := gateNotes(rep, "L4-gcc-O2"); !strings.Contains(notes, "frame not tested: t_frame_fill in "+file+": no lane runs this file") {
				t.Errorf("%s is not listed: %q", file, notes)
			}
		}
	})
	t.Run("one element too small", func(t *testing.T) {
		t.Parallel()
		dir := framedFixture(t, root, [3]string{"tartarus.json", `"dst": "n"`, `"dst": "1"`})
		_, rep, raw := runTartarusJSON(t, bin, "check", dir, "--image", image, "--json")
		for gate, arches := range gates { // the 32-bit DOS program runs only when the 16-bit one passed
			if !slices.ContainsFunc(rep.Diagnostics, func(d diag.Diagnostic) bool {
				return d.Gate == gate && d.RuleID == "T-ASM-FRAME" && strings.Contains(d.Message, "t_frame_fill writes outside its frame"+arches[0])
			}) {
				t.Errorf("%s does not find it:\n%s", gate, raw)
			}
		}
		if status, _ := gateNotes(rep, "L5-cbmc"); status != diag.StatusPass {
			t.Errorf("the proof is no longer blind to it (%s): the fixture shows nothing", status)
		}
	})
	// The same functions in a slice that calls the OS, for the lanes that a freestanding
	// one does not have: SPARC with an OS, 32 and 64 bits, and the kernels.
	t.Run("in a hosted slice", func(t *testing.T) {
		t.Parallel()
		dir := hostedFrames(t, root)
		for gate, want := range map[string]int{"L3-sparc-user": 1, "L3-sparc64-user": 1, "L3-kernel": 3} {
			_, rep, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--only", gate, "--image", image, "--json")
			status, notes := gateNotes(rep, gate)
			if status != diag.StatusPass || strings.Count(notes, "t_frame_fill behind dst") != want || !strings.HasPrefix(notes, "frames that the tests kept to: ") {
				t.Errorf("%s does not say that it asked %d time(s): %q\n%s", gate, want, notes, raw)
			}
		}
	})
	t.Run("no test calls it", func(t *testing.T) {
		t.Parallel()
		dir := framedFixture(t, root, [3]string{"test_asm_frame.c", "t_frame_fill(&one[0], 1U, 5U) != 1U || one[0] != 5U", "one[0] != 0U"},
			[3]string{"test_asm_frame.c", "t_frame_second(9U) == 9U && t_frame_behind(9U) == 7U", "one[0] == 0U"})
		_, rep, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--only", "L4-gcc-O2", "--image", image, "--json")
		if _, notes := gateNotes(rep, "L4-gcc-O2"); !strings.Contains(notes, "frame not tested: t_frame_fill behind dst: no test calls it") {
			t.Errorf("not listed: %q\n%s", notes, raw)
		}
	})
}

// shapesHeader and shapesAsm are functions whose pointers differ in what a wrapper has
// to do: bytes behind void and the pointer given back, a size behind another pointer,
// a volatile object, more than it has room for, an end that is a pointer too, and more
// read than written.
const shapesHeader = `/* @tartarus-file version=` + version.Number + ` schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef T_SHAPE_H
#define T_SHAPE_H

#include "tartarus.h"

/* Copies n bytes and returns dst. */
void *t_shape_copy(void *dst, const void *src, size_t n);

/* Fills buf with *len bytes, sets *len to 0 and returns what it was. */
t_u32 t_shape_take(t_u8 *buf,
                   t_u32 *len);

/* Stores v. */
void t_shape_flag(volatile t_u32 *flag, t_u32 v);

/* Stores n zeros. */
t_u32 t_shape_zero(t_u32 dst[], t_u32 n);

/* Stores a one in each byte from at up to end. */
void t_shape_until(t_u8 *at, const t_u8 *end);

/* Stores p[1] in p[0]. */
void t_shape_down(t_u32 *p);

/* Returns v. */
t_u32 t_shape_same(t_u32 v);

#endif /* T_SHAPE_H */
`

const shapesAsm = `/* @tartarus-asm arch=x86_64 reason=shapes of frames (CP 9.14a) symbols=t_shape_copy,t_shape_take,t_shape_flag,t_shape_zero,t_shape_until,t_shape_down */
	.text
	.globl	t_shape_copy, t_shape_take, t_shape_flag, t_shape_zero, t_shape_until, t_shape_down
t_shape_copy:
	movq	%rdi, %rax
	movq	%rdx, %rcx
	rep movsb
	ret
t_shape_take:
	movl	(%rsi), %ecx
	movl	%ecx, %edx
	movb	$0x5a, %al
	rep stosb
	movl	$0, (%rsi)
	movl	%edx, %eax
	ret
t_shape_flag:
	movl	%esi, (%rdi)
	ret
t_shape_zero:
	movl	%esi, %ecx
	xorl	%eax, %eax
	rep stosl
	movl	%esi, %eax
	ret
t_shape_until:
	cmpq	%rsi, %rdi
	je	1f
	movb	$1, (%rdi)
	incq	%rdi
	jmp	t_shape_until
1:	ret
t_shape_down:
	movl	4(%rdi), %eax
	movl	%eax, (%rdi)
	ret
	.section	.note.GNU-stack,"",@progbits
`

// TestAsmFrameShapes (CP 9.14a): the wrapper that the gate writes from a declaration.
func TestAsmFrameShapes(t *testing.T) {
	t.Parallel()
	bin, image, _ := requireE2E(t)
	const stamp = "/* @tartarus-file version=" + version.Number + " schema=2 env=freestanding mem=no_alloc compliance=portable */\n"
	shape := func(t *testing.T, writes, until string) string {
		dir := t.TempDir()
		for name, text := range map[string]string{
			"t_shape.h": shapesHeader, "t_shape.x86_64.S": shapesAsm,
			"t_shape.c": stamp + "#include \"t_shape.h\"\n\nt_u32 t_shape_same(t_u32 v)\n{\n    return v;\n}\n",
			"test_t_shape.c": stamp + `#include "t_shape.h"

int main(void)
{
    static t_u32 many[200];
    volatile t_u32 flag = 0U;
    t_u8 from[5];
    t_u8 to[7];
    t_u32 len = 3U;
    t_u32 i;
    for (i = 0U; i < 5U; i++) {
        from[i] = (t_u8)(i + 1U);
    }
    for (i = 0U; i < 7U; i++) {
        to[i] = 9U;
    }
    many[199] = 1U;
    t_shape_flag(&flag, 4U);
    if (t_shape_copy(&to[1], &from[0], (size_t)5) != (void *)&to[1] || to[0] != 9U || to[1] != 1U || to[5] != 5U || to[6] != 9U) {
        return 1;
    }
    if (t_shape_take(&to[0], &len) != 3U || len != 0U || to[2] != 0x5AU || to[3] != 3U) {
        return 2;
    }
    if (t_shape_zero(&many[0], 200U) != 200U || many[199] != 0U || flag != 4U || t_shape_same(1U) != 1U) {
        return 3;
    }
` + until + `    return 0;
}
`,
			"tartarus.json": `{"schema_version": 2, "name": "t_shape", "mode": "greenfield", "triage": "tartarus_core", "compliance": "portable",
"purpose": "Shapes of frames (CP 9.14a)", "env": "freestanding", "concurrency": "pure", "memory": "no_alloc",
"header": "t_shape.h", "sources": ["t_shape.c", "t_shape.x86_64.S"], "tests": ["test_t_shape.c"],
"asm_writes": {` + writes + `},
"unverified_boundary": "The assembly", "max_retries": 10, "max_amendments": 3}
`,
		} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		lockSliceDir(t, dir)
		return dir
	}
	run := func(t *testing.T, gate, writes, until string) (string, string) {
		_, rep, raw := runTartarusJSON(t, bin, "check", shape(t, writes, until), "--phase", "verify", "--only", gate, "--image", image, "--json")
		var said string
		for _, d := range rep.Diagnostics {
			said += d.RuleID + " " + d.Message + " " + d.Hint + "\n"
		}
		status, notes := gateNotes(rep, gate)
		if status == "" {
			t.Fatalf("%s did not run:\n%s", gate, raw)
		}
		return said, notes
	}
	const good = `"t_shape_copy": {"dst": "n"}, "t_shape_take": {"buf": "*len", "len": "1"}, "t_shape_flag": {"flag": "1"}, "t_shape_zero": {"dst": "n"}`
	for _, gate := range []string{"L4-gcc-O2", "L4-clang-O2", "L4-musl"} {
		t.Run(gate, func(t *testing.T) {
			t.Parallel()
			said, notes := run(t, gate, good, "")
			for _, want := range []string{
				"frames that the tests kept to: t_shape_copy behind dst, t_shape_take behind buf, t_shape_take behind len",
				"frame not tested: t_shape_zero behind dst: each call may write more than 512 bytes",
				"frame not tested: t_shape_flag: it writes through volatile pointers only",
			} {
				if said != "" || !strings.Contains(notes, want) {
					t.Errorf("without %q: %s\n%s", want, notes, said)
				}
			}
		})
	}
	for name, c := range map[string]struct{ writes, until, want string }{
		"one byte too few behind void":    {strings.Replace(good, `"dst": "n"`, `"dst": "4"`, 1), "", "t_shape_copy writes outside its frame: asm_writes says 4 behind dst"},
		"one byte too few behind a count": {strings.Replace(good, `"buf": "*len"`, `"buf": "2"`, 1), "", "t_shape_take writes outside its frame: asm_writes says 2 behind buf"},
		"an end that is a pointer":        {good + `, "t_shape_until": {"at": "2"}`, "    t_shape_until(&to[0], &to[2]);\n", "compares this pointer with another one"},
		"more read than written":          {good + `, "t_shape_down": {"p": "1"}`, "    many[0] = 1U;\n    many[1] = 2U;\n    t_shape_down(&many[0]);\n    if (many[0] != 2U) {\n        return 4;\n    }\n", "they fail when each assembly function gets memory that holds its frame alone"},
		"the same, stated whole":          {good + `, "t_shape_down": {"p": "2"}`, "    many[0] = 1U;\n    many[1] = 2U;\n    t_shape_down(&many[0]);\n    if (many[0] != 2U) {\n        return 4;\n    }\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if said, _ := run(t, "L4-gcc-O2", c.writes, c.until); (said == "") != (c.want == "") || c.want != "" && !strings.Contains(said, "T-ASM-FRAME ") || !strings.Contains(said, c.want) {
				t.Errorf("without %q:\n%s", c.want, said)
			}
		})
	}
}

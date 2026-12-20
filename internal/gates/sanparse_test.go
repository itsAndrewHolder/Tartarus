package gates

import (
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

func sanRestHas(rest []diag.Location, file string, line, col int) bool {
	for _, l := range rest {
		if l.File == file && l.Line == line && l.Column == col {
			return true
		}
	}
	return false
}

func sanWantPrimary(t *testing.T, p *diag.Location, file string, line, col int) {
	t.Helper()
	if p == nil || p.File != file || p.Line != line || p.Column != col {
		t.Fatalf("primary = %+v, want %s:%d:%d", p, file, line, col)
	}
}

// TestSanitizerTraceASan (CP 2.1): the offending frame is primary; callers and
// the "located in stack" frame go to related; libc frames carry no file.
func TestSanitizerTraceASan(t *testing.T) {
	out := `==42==ERROR: AddressSanitizer: stack-buffer-overflow on address 0x7ffd1c2a3b40 at pc 0x55a6e01528ed bp 0x7ffd1c2a3b10 sp 0x7ffd1c2a3b08
WRITE of size 1 at 0x7ffd1c2a3b40 thread T0
    #0 0x55a6e01528ed in bad_write /workspace/src/bad.c:7:13
    #1 0x55a6e0152735 in main /workspace/src/test_bad.c:3:5
    #2 0x7f10628b9ca7  (/lib/x86_64-linux-gnu/libc.so.6+0x29ca7) (BuildId: 93f70d1a)

Address 0x7ffd1c2a3b40 is located in stack of thread T0 at offset 32 in frame
    #0 0x55a6e01528ed in bad_write /workspace/src/bad.c:4

SUMMARY: AddressSanitizer: stack-buffer-overflow /workspace/src/bad.c:7:13 in bad_write`
	p, rest := ParseSanitizerTrace(out, "/tmp/tartarus-l4-1")
	sanWantPrimary(t, p, "bad.c", 7, 13)
	if !sanRestHas(rest, "test_bad.c", 3, 5) || !sanRestHas(rest, "bad.c", 4, 0) || sanRestHas(rest, "bad.c", 7, 13) {
		t.Fatalf("rest = %+v", rest)
	}
	if len(rest) > maxRestFrames {
		t.Fatalf("rest has %d entries", len(rest))
	}
	if h := sanitizerHeadline(out); !strings.HasPrefix(h, "ERROR: AddressSanitizer: stack-buffer-overflow") {
		t.Fatalf("headline = %q", h)
	}
}

// TestSanitizerTraceUBSan uses a real trace from the image: the
// "runtime error:" line is the primary and is not repeated in related.
func TestSanitizerTraceUBSan(t *testing.T) {
	out := `/workspace/src/uwrap.c:4:14: runtime error: unsigned integer overflow: 4294967295 + 1 cannot be represented in type 'unsigned int'
    #0 0x55a7c46c47af in uwrap_inc /workspace/src/uwrap.c:4:14
    #1 0x55a7c46c4735 in main /workspace/src/test_uwrap.c:2:25
    #2 0x7f99e49caca7  (/lib/x86_64-linux-gnu/libc.so.6+0x29ca7) (BuildId: 93f70d1a)
    #3 0x7f99e49cad64 in __libc_start_main (/lib/x86_64-linux-gnu/libc.so.6+0x29d64) (BuildId: 93f70d1a)
SUMMARY: UndefinedBehaviorSanitizer: undefined-behavior /workspace/src/uwrap.c:4:14
`
	p, rest := ParseSanitizerTrace(out, "")
	sanWantPrimary(t, p, "uwrap.c", 4, 14)
	if len(rest) == 0 || !sanRestHas(rest, "test_uwrap.c", 2, 25) || sanRestHas(rest, "uwrap.c", 4, 14) {
		t.Fatalf("rest = %+v", rest)
	}
	if h := sanitizerHeadline(out); !strings.Contains(h, "runtime error: unsigned integer overflow") {
		t.Fatalf("headline = %q", h)
	}
}

// TestSanitizerTraceTSan: TSan frames have no address and no "in"; frames of
// every stack are kept, the first in-slice one is primary.
func TestSanitizerTraceTSan(t *testing.T) {
	out := `==================
WARNING: ThreadSanitizer: data race (pid=99)
  Write of size 4 at 0x7ffd1c2a3b40 by thread T1:
    #0 race_worker /workspace/src/race.c:15:5 (race+0x12ab) (BuildId: 93f70d1a)
    #1 thread_entry /workspace/src/race.c:25:3 (race+0x13bb) (BuildId: 93f70d1a)

  Previous read of size 4 at 0x7ffd1c2a3b40 by main thread:
    #0 main /workspace/src/test_race.c:9:7 (race+0x1200) (BuildId: 93f70d1a)

SUMMARY: ThreadSanitizer: data race /workspace/src/race.c:15:5 in race_worker
==================`
	p, rest := ParseSanitizerTrace(out, "/tmp/tartarus-l4-3")
	sanWantPrimary(t, p, "race.c", 15, 5)
	if !sanRestHas(rest, "race.c", 25, 3) || !sanRestHas(rest, "test_race.c", 9, 7) {
		t.Fatalf("rest = %+v", rest)
	}
	if h := sanitizerHeadline(out); !strings.HasPrefix(h, "WARNING: ThreadSanitizer: data race") {
		t.Fatalf("headline = %q", h)
	}
}

// TestSanitizerTraceNoFrame: runtime, libc and binary-module frames never
// produce a location (the card's "do not guess").
func TestSanitizerTraceNoFrame(t *testing.T) {
	out := `==7==ERROR: LeakSanitizer: detected memory leaks

Direct leak of 16 byte(s) in 1 object(s) allocated from:
    #0 0x7f00a1b2c3d4 in malloc (/lib/x86_64-linux-gnu/libc.so.6+0x8a1a7) (BuildId: 93f70d1a)
    #1 0x55c0d1e2f3a4  (/tmp/tartarus-l4-1/bin+0x12) (BuildId: 93f70d1a)
    #2 0x7f00a1b2d3e4 in __libc_start_main /usr/lib/libc.c:12:3

SUMMARY: AddressSanitizer: 16 byte(s) leaked in 1 allocation(s).`
	p, _ := ParseSanitizerTrace(out, "/tmp/tartarus-l4-1")
	if p != nil {
		t.Fatalf("primary = %+v, want nil", p)
	}
}

// TestSanitizerTraceTmpDirPrefix: frames under tmpDir become slice-relative.
func TestSanitizerTraceTmpDirPrefix(t *testing.T) {
	out := `/tmp/tartarus-l4-9/uwrap.c:4:14: runtime error: shift exponent 32 is too large for 32-bit type 'int'
    #0 0x55a7c46c47af in uwrap_shl /tmp/tartarus-l4-9/uwrap.c:4:14
    #1 0x55a7c46c4735 in main /tmp/tartarus-l4-9/test_uwrap.c:2:25`
	p, rest := ParseSanitizerTrace(out, "/tmp/tartarus-l4-9")
	sanWantPrimary(t, p, "uwrap.c", 4, 14)
	if len(rest) == 0 || rest[0].File != "test_uwrap.c" || rest[0].Line != 2 {
		t.Fatalf("rest = %+v", rest)
	}
}

// TestSanitizerTraceSkipsParentRelativeLibsanitizer: GCC libsanitizer frames
// compiled with "../../../../src/libsanitizer/..." or mid-path escapes escape
// the slice root and must be skipped in favor of the first in-slice user frame.
func TestSanitizerTraceSkipsParentRelativeLibsanitizer(t *testing.T) {
	out := `==12==ERROR: LeakSanitizer: detected memory leaks

Direct leak of 128 byte(s) in 1 object(s) allocated from:
    #0 0x7f0001 in calloc ../../../../src/libsanitizer/asan/asan_malloc_linux.cpp:77
    #1 0x7f0002 in wrap foo/../../libsanitizer/wrap.cpp:12
    #2 0x7f0003 in winwrap ..\..\libsanitizer\win.cpp:9
    #3 0x550002 in main /tmp/tartarus-adopt-san-1/test_kv.c:33

SUMMARY: AddressSanitizer: 128 byte(s) leaked in 1 allocation(s).`
	p, _ := ParseSanitizerTrace(out, "/tmp/tartarus-adopt-san-1")
	sanWantPrimary(t, p, "test_kv.c", 33, 0)
}

// TestSanitizerTraceSkipsLLVMRuntimeFrame (CP 8.16): an overflow inside an
// intercepted memcpy is placed at the slice's call, not in the runtime's
// relative build path or a reserved-name runtime function.
func TestSanitizerTraceSkipsLLVMRuntimeFrame(t *testing.T) {
	out := `==7==ERROR: AddressSanitizer: stack-buffer-overflow on address 0x7bb393c00024
READ of size 8 at 0x7bb393c00024 thread T0
    #0 0x55d639d52b5e in __asan_memcpy build-llvm/tools/clang/stage2-bins/runtimes/runtimes-bins/compiler-rt/lib/asan/asan_interceptors_memintrinsics.cpp:63:3
    #1 0x55d639d8e2a1 in __interceptor_wrap obj/wrap.c:4:1
    #2 0x55d639d8e2b2 in r21_17_copy /tmp/tartarus-l4-1/r21_17.c:7:11
    #3 0x55d639d8e3c3 in main /tmp/tartarus-l4-1/test_r21_17.c:8:5`
	p, rest := ParseSanitizerTrace(out, "/tmp/tartarus-l4-1")
	sanWantPrimary(t, p, "r21_17.c", 7, 11)
	if len(rest) == 0 || !strings.Contains(rest[0].File, "compiler-rt") {
		t.Fatalf("runtime frame must stay in related, got %+v", rest)
	}
}

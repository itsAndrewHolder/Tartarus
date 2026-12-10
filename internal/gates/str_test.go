package gates

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// strRun builds testdata/cursor_records_harness.c with host gcc against
// core/t_str and core/t_rtmath (the wire reads) for each host lane, under
// ASan and UBSan, runs it in mode and returns its "key value" lines, which
// must agree across lanes. i386 is skipped with a log line when the host
// cannot build it.
func strRun(t *testing.T, mode string) map[string]string {
	t.Helper()
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	str := filepath.Join(f64Repo, "core", "t_str")
	rt := filepath.Join(f64Repo, "core", "t_rtmath")
	var ref string
	kv := map[string]string{}
	for _, ln := range vecLanes {
		bin := filepath.Join(t.TempDir(), "str_"+ln.name)
		args := []string{"-std=c89", "-pedantic-errors", "-O1", "-g", "-Wall", "-Wextra", "-Werror",
			"-fsanitize=address,undefined", "-fno-sanitize-recover=all",
			"-I" + str, "-I" + filepath.Join(f64Repo, "include", "lanes", ln.types), "-I" + filepath.Join(f64Repo, "include"),
			filepath.Join("testdata", "cursor_records_harness.c"), filepath.Join(str, "t_str.c"),
			filepath.Join(rt, "t_rtmath.c"), "-o", bin}
		if ln.flag != "" {
			args = append([]string{ln.flag}, args...)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput()
		if err != nil {
			cancel()
			if ln.flag != "" {
				t.Logf("%s: host cannot build (%v); skipped", ln.name, strings.TrimSpace(string(out)))
				continue
			}
			t.Fatalf("build %s: %v\n%s", ln.name, err, out)
		}
		res, err := exec.CommandContext(ctx, bin, mode).CombinedOutput()
		cancel()
		if err != nil {
			t.Fatalf("run %s %s: %v\n%s", ln.name, mode, err, res)
		}
		if ref == "" {
			ref = string(res)
			for _, l := range strings.Split(strings.TrimSpace(ref), "\n") {
				f := strings.Fields(l)
				if len(f) != 2 {
					t.Fatalf("%s: bad line %q", ln.name, l)
				}
				if _, dup := kv[f[0]]; dup {
					t.Fatalf("%s: duplicate key %q", ln.name, f[0])
				}
				kv[f[0]] = f[1]
			}
		} else if ref != string(res) {
			t.Fatalf("%s output differs from x86_64:\n%s\nvs\n%s", ln.name, res, ref)
		}
	}
	return kv
}

// TestCursorReaderRecords (CP 7.9): core/t_str's cursor reader parses a
// binary record sequence (be32 magic, le16 count, records of u8 tag, le16
// length, payload and be32 checksum) where a program used fmemopen: a known
// file, 2000 random files checked field by field against what a plain byte
// writer wrote, and every truncation of a 5-record file (RANGE at the first
// field that does not fit, the complete records before it intact, no read
// past the prefix under ASan); x86_64 = i386.
func TestCursorReaderRecords(t *testing.T) {
	fixed := strRun(t, "fixed")
	vecWant(t, fixed, map[string]string{
		"fixed_status": "0", "fixed_records": "3",
		"fixed_0": "7/2/256", "fixed_1": "42/0/0", "fixed_2": "128/3/96",
	})
	random := strRun(t, "random")
	// The LCG seeds are fixed, so the counts are exact: a loop that stops
	// early cannot pass.
	vecWant(t, random, map[string]string{"random_files": "2000", "random_records": "12096", "random_bad": "0"})
	trunc := strRun(t, "trunc")
	vecWant(t, trunc, map[string]string{"trunc_cases": "142", "trunc_ran": "142", "trunc_bad": "0"})
}

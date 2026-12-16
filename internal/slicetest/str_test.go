package slicetest

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// strRun builds testdata/cursor_records_harness.c in mode; see strHarness.
func strRun(t *testing.T, mode string) map[string]string {
	t.Helper()
	return strHarness(t, "cursor_records_harness.c", mode)
}

// strHarness builds testdata/<harness> with host gcc against core/t_str,
// core/t_rtmath (the wire reads) and core/t_u64 for each host lane, under
// ASan and UBSan, runs it in mode and returns its "key value" lines, which
// must agree across lanes. x86_64 links the native t_u64 backend and i386
// the pair backend, as the registry selects them (CP 7.10: the two must
// agree). i386 is skipped with a log line when the host cannot build it.
func strHarness(t *testing.T, harness, mode string) map[string]string {
	t.Helper()
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	str := filepath.Join(f64Repo, "core", "t_str")
	rt := filepath.Join(f64Repo, "core", "t_rtmath")
	u64 := filepath.Join(f64Repo, "core", "t_u64")
	var ref string
	kv := map[string]string{}
	for _, ln := range vecLanes {
		bin := filepath.Join(t.TempDir(), "str_"+ln.name)
		backend := "t_u64_pair.c"
		if ln.name == "x86_64" {
			backend = "t_u64_native.c"
		}
		args := []string{"-std=c89", "-pedantic-errors", "-O1", "-g", "-Wall", "-Wextra", "-Werror",
			"-fsanitize=address,undefined", "-fno-sanitize-recover=all",
			"-I" + str, "-I" + u64, "-I" + filepath.Join(f64Repo, "include", "lanes", ln.types),
			"-I" + filepath.Join(f64Repo, "include"),
			filepath.Join("testdata", harness), filepath.Join(str, "t_str.c"),
			filepath.Join(rt, "t_rtmath.c"), filepath.Join(u64, backend), "-o", bin}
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

// TestParseBoundaries (CP 7.10): in every base 2 to 16 the u32 maximum, the
// i32 maximum and minimum and the t_u64 maximum parse exactly (also after
// leading zeros) and each plus one is T_STR_OVERFLOW (7), and 20000 random
// 64-bit values round-trip through all three parsers; x86_64 (native t_u64)
// = i386 (pair t_u64).
func TestParseBoundaries(t *testing.T) {
	t.Run("u32_i32_u64_max_plus_one", func(t *testing.T) {
		kv := strHarness(t, "parse_harness.c", "bounds")
		vecWant(t, kv, map[string]string{
			"u32_max_st": "0", "u32_max_val": "4294967295", "u32_max1_st": "7",
			"i32_max_st": "0", "i32_max_val": "2147483647", "i32_max1_st": "7",
			"i32_min_st": "0", "i32_min_val": "-2147483648", "i32_min1_st": "7",
			"u64_max_st": "0", "u64_max_hi": "4294967295", "u64_max_lo": "4294967295", "u64_max1_st": "7",
			// 15 bases x 14 checks: a loop that stops early cannot pass.
			"bounds_cases": "210", "bounds_bad": "0",
		})
	})
	t.Run("random_round_trip", func(t *testing.T) {
		kv := strHarness(t, "parse_harness.c", "random")
		vecWant(t, kv, map[string]string{"random_bad": "0"})
		if kv["random_cases"] == "" || kv["random_cases"] == "0" {
			t.Fatalf("random_cases = %q", kv["random_cases"])
		}
	})
}

// TestParseTrailing (CP 7.10): digits followed by any byte that is not a
// digit of the base are T_STR_TRAILING (8) for every parser (OVERFLOW (7)
// first for i32 when the digits already exceed it), a non-digit first byte
// is T_STR_BAD_DIGIT (6), the empty view T_STR_EMPTY (5); x86_64 = i386.
func TestParseTrailing(t *testing.T) {
	kv := strHarness(t, "parse_harness.c", "trailing")
	vecWant(t, kv, map[string]string{
		"trailing_cases": "15000", "trailing_bad": "0",
		// u32/i32/u64 statuses.
		"t_12x": "8/8/8", "t_0x10": "8/8/8", "t_sp": "8/8/8", "t_102": "8/8/8",
		"t_neg12a": "6/8/6", "t_empty": "5/5/5", "t_dash": "6/6/6", "t_lead_sp": "6/6/6",
	})
}

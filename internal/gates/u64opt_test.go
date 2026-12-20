package gates

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

func TestU64OptGuard(t *testing.T) {
	t.Run("lane_not_offered", func(t *testing.T) {
		profile32 := &ImplProfile{
			Schema: 1,
			Lanes: []ImplLane{
				{Lane: "dos16", Values: &ImplValues{LongWidth: 32}},
				{Lane: "dos32", Values: &ImplValues{LongWidth: 32}},
				{Lane: "leon3-bare", Values: &ImplValues{LongWidth: 32}},
				{Lane: "sparc-user", Values: &ImplValues{LongWidth: 32}},
				{Lane: "win-llp64-mingw", Values: &ImplValues{LongWidth: 32}},
				{Lane: "x86_64-gcc", Values: &ImplValues{LongWidth: 32}}, // synthetic 32-bit profile
			},
		}
		for _, l := range profile32.Lanes {
			if LaneOffersU64Opt(l.Lane, profile32) {
				t.Errorf("lane %q with 32-bit unsigned long profile must not be offered tartarus_u64opt.h", l.Lane)
			}
		}
		// Registry-only check: non-LP64 lanes are never offered the header.
		for _, lane := range []string{"dos16", "dos32", "leon3-bare", "sparc-user", "win-llp64-mingw", "win-llp64-clang-cl"} {
			if LaneOffersU64Opt(lane, nil) {
				t.Errorf("non-LP64 lane %q must not be offered tartarus_u64opt.h", lane)
			}
			if args := u64OptIncludeArgs(lane, contract.ComplianceC89LP64); len(args) != 0 {
				t.Errorf("non-LP64 lane %q got include args %v, want none", lane, args)
			}
		}
		// Portable and unknown tiers are never offered the header even on LP64 lanes.
		if args := u64OptIncludeArgs("x86_64-gcc", contract.CompliancePortable); len(args) != 0 {
			t.Errorf("portable tier on x86_64-gcc got include args %v, want none", args)
		}
		if TierAllowsU64Opt("bogus_tier") {
			t.Errorf("unknown tier must not be allowed tartarus_u64opt.h")
		}
		// LP64 lane with 64-bit profile IS offered the header.
		profile64 := &ImplProfile{
			Schema: 1,
			Lanes: []ImplLane{
				{Lane: "x86_64-gcc", Values: &ImplValues{LongWidth: 64}},
				{Lane: "x86_64-clang", Values: &ImplValues{LongWidth: 64}},
				{Lane: "x86_64-musl", Values: &ImplValues{LongWidth: 64}},
			},
		}
		for _, l := range profile64.Lanes {
			if !LaneOffersU64Opt(l.Lane, profile64) {
				t.Errorf("LP64 lane %q with 64-bit profile should be offered tartarus_u64opt.h", l.Lane)
			}
		}
	})

	t.Run("header_no_if_no_error", func(t *testing.T) {
		hdrPath := filepath.Join("..", "..", "include", "tartarus_u64opt.h")
		raw, err := os.ReadFile(hdrPath)
		if err != nil {
			t.Fatalf("read %s: %v", hdrPath, err)
		}
		src := string(raw)
		if regexp.MustCompile(`(?m)^\s*#\s*if\b`).MatchString(src) {
			t.Errorf("tartarus_u64opt.h must not contain #if (Q44)")
		}
		if regexp.MustCompile(`(?m)^\s*#\s*error\b`).MatchString(src) {
			t.Errorf("tartarus_u64opt.h must not contain #error (Q44)")
		}
		// CP 8.13: the LP64 lane header defines t_u64n with an 8-byte size
		// check; the opt header pulls it from the include path.
		if !strings.Contains(src, "#include <tartarus_types.h>") {
			t.Errorf("tartarus_u64opt.h must include the lane's tartarus_types.h")
		}
		lp64, err := os.ReadFile(filepath.Join("..", "..", "include", "lanes", "x86_64-gcc", "tartarus_types.h"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(lp64), "typedef unsigned long t_u64n;") ||
			!strings.Contains(string(lp64), "t_sa_u64n_size_8[(sizeof(t_u64n) == 8U) ? 1 : -1]") {
			t.Errorf("the LP64 lane header must define t_u64n with its size check")
		}
	})

	t.Run("scan_includes", func(t *testing.T) {
		src := "/* #include \"tartarus_u64opt.h\" */\n" +
			"const char *s = \"#include \\\"tartarus_u64opt.h\\\"\";\n" +
			"#include \"tartarus_u64opt.h\"\n" +
			"#include <tartarus_u64opt.h>\n" +
			"/* multi-line\n" +
			"*/ #include \"tartarus_u64opt.h\"\n"
		got := scanU64OptIncludes(src)
		if len(got) != 3 || got[0] != 3 || got[1] != 4 || got[2] != 6 {
			t.Errorf("scanU64OptIncludes = %v, want [3 4 6]", got)
		}
	})
}

package contract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// CP 5.11: the five runtime math helpers have one definition, in
// core/t_rtmath/t_rtmath.c, each marked @tartarus-inline; tartarus.h carries
// only their prototypes (no static inline copy, no dual-mode switch). The
// zero-call guarantee for C99/C++ consumers moved to the export tests
// (internal/export TestInlineParity/no_extra_calls, TestHppConsumer).
func TestRTMathSingleDefinition(t *testing.T) {
	core, err := os.ReadFile(filepath.Join("..", "..", "core", "t_rtmath", "t_rtmath.c"))
	if err != nil {
		t.Fatal(err)
	}
	hdr, err := os.ReadFile(filepath.Join("..", "..", "include", "tartarus.h"))
	if err != nil {
		t.Fatal(err)
	}
	// Code only: the header comment may say what the export does.
	var code strings.Builder
	for _, line := range strings.Split(string(hdr), "\n") {
		if l := strings.TrimSpace(line); !strings.HasPrefix(l, "/*") && !strings.HasPrefix(l, "*") {
			code.WriteString(line + "\n")
		}
	}
	for _, banned := range []string{"static inline", "__STDC_VERSION__", "TARTARUS_NO_INLINE_RTMATH", "TARTARUS_RTMATH_INLINE"} {
		if strings.Contains(code.String(), banned) {
			t.Errorf("tartarus.h still carries %q", banned)
		}
	}
	for _, sig := range []string{
		"t_u32 t_wrap_add_u32(t_u32 a, t_u32 b)",
		"t_u32 t_wrap_sub_u32(t_u32 a, t_u32 b)",
		"t_u32 t_wrap_mul_u32(t_u32 a, t_u32 b)",
		"t_u32 t_rotl_u32(t_u32 x, t_u32 n)",
		"t_u32 t_rotr_u32(t_u32 x, t_u32 n)",
	} {
		if !strings.Contains(string(hdr), sig+";") {
			t.Errorf("tartarus.h lacks the prototype %s;", sig)
		}
		i := strings.Index(string(core), "\n"+sig+"\n{")
		if i < 0 {
			t.Fatalf("t_rtmath.c lacks the definition %s", sig)
		}
		before := string(core[:i])
		if j := strings.LastIndex(before, "/* @tartarus-inline */"); j < 0 || strings.Contains(before[j:], "}") {
			t.Errorf("%s is not marked @tartarus-inline", sig)
		}
	}
}

package gates

import (
	"strings"
	"testing"
)

// TestStripCFunctionDefs pins the CP 5.12 hook stripper used for L5's private
// runtime copy: one definition per name, prototypes and look-alike names kept,
// and a signature without a column-0 "{" refused rather than eating the next
// function.
func TestStripCFunctionDefs(t *testing.T) {
	src := "void t_emit_u32(const char *tag, t_u32 val);\n" +
		"void t_emit_u32(const char *tag, t_u32 val)\n{\n    (void)tag;\n}\n" +
		"void t_emit_u32x(void)\n{\n}\n" +
		"void keep(void)\n{\n}\n"
	out, err := stripCFunctionDefs([]byte(src), []string{"t_emit_u32"})
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	if strings.Contains(got, "(void)tag") || !strings.Contains(got, "val);") ||
		!strings.Contains(got, "t_emit_u32x(void)\n{") || !strings.Contains(got, "keep(void)") {
		t.Fatalf("wrong strip:\n%s", got)
	}
	if _, err := stripCFunctionDefs([]byte(src+"void t_emit_u32(const char *tag, t_u32 val)\n{\n}\n"), []string{"t_emit_u32"}); err == nil {
		t.Fatal("two definitions accepted")
	}
	if _, err := stripCFunctionDefs([]byte("void t_nondet_u8(\n    void)\n{\n}\nvoid keep(void)\n{\n}\n"), []string{"t_nondet_u8"}); err == nil {
		t.Fatal("multi-line signature accepted")
	}
}

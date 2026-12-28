package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// planted is the place of a fault that a test put there (CP 9.13h). A finding
// of the same rule anywhere else is not that fault: until then a fixture
// passed as long as its rule fired at all.
type planted struct {
	gate, rule string
	file       string // "" for a finding that names no file
	line       int    // 0 for a finding that names no line
	message    string // a regular expression the finding's text matches
}

func (p planted) String() string {
	return fmt.Sprintf("%s from %s at %s:%d with a hint and a text like %q", p.rule, p.gate, p.file, p.line, p.message)
}

// in reports whether the report has the finding as an error, with a hint and a
// fingerprint.
func (p planted) in(rep diag.Report) bool {
	text := regexp.MustCompile(p.message)
	return slices.ContainsFunc(rep.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity == "error" && d.Gate == p.gate && d.RuleID == p.rule && d.File == p.file && d.Line == p.line && d.Hint != "" && d.Fingerprint != "" && text.MatchString(d.Message)
	})
}

// assertFinding fails the test unless the report has each planted fault.
func assertFinding(t *testing.T, rep diag.Report, sites ...planted) {
	t.Helper()
	if len(sites) == 0 {
		t.Fatal("no place is named for the planted fault (plantedSites)")
	}
	for _, p := range sites {
		if !p.in(rep) {
			raw, _ := json.MarshalIndent(rep.Diagnostics, "", "  ")
			t.Fatalf("no %v in:\n%s", p, raw)
		}
	}
}

// TestPlantedSites (CP 9.13h; no Docker): every row of negativeFixtures names
// its place, the place exists in the fixture, and a finding of the same rule
// at another place is refused.
func TestPlantedSites(t *testing.T) {
	rows := map[string]bool{}
	for _, row := range negativeFixtures {
		rows[row.dir] = true
		sites := plantedSites[row.dir]
		if !slices.ContainsFunc(sites, func(p planted) bool { return p.gate == row.gate && p.rule == row.ruleID }) {
			t.Errorf("%s: no place for %s from %s", row.dir, row.ruleID, row.gate)
		}
		for _, p := range sites {
			if len(regexp.MustCompile(`[A-Za-z0-9]`).FindAllString(p.message, -1)) < 4 {
				t.Errorf("%s: %v: the text names nothing", row.dir, p)
			}
			if p.file == "" {
				continue
			}
			file := p.file
			if p.gate == "L5-cbmc" { // a site of a proof is named slice/file
				file = file[strings.Index(file, "/")+1:]
			}
			src, err := os.ReadFile(filepath.Join("..", "..", "testdata", "negative", row.dir, file))
			if err != nil || p.line < 0 || p.line > strings.Count(string(src), "\n") {
				t.Errorf("%s: %s:%d is no line of the fixture (%v)", row.dir, p.file, p.line, err)
			}
		}
	}
	for dir := range plantedSites {
		if !rows[dir] {
			t.Errorf("%s: a place, but no row in negativeFixtures", dir)
		}
	}

	want := planted{"L1-a", "T-A", "a.c", 3, `^x is bad$`}
	good := diag.Diagnostic{Severity: "error", Gate: "L1-a", RuleID: "T-A", File: "a.c", Line: 3, Message: "x is bad", Hint: "h", Fingerprint: "f"}
	if !want.in(diag.Report{Diagnostics: []diag.Diagnostic{good}}) {
		t.Error("the planted finding itself is refused")
	}
	for name, edit := range map[string]func(*diag.Diagnostic){
		"another file":  func(d *diag.Diagnostic) { d.File = "b.c" },
		"no file":       func(d *diag.Diagnostic) { d.File = "" },
		"another line":  func(d *diag.Diagnostic) { d.Line = 4 },
		"no line":       func(d *diag.Diagnostic) { d.Line = 0 },
		"another gate":  func(d *diag.Diagnostic) { d.Gate = "L1-b" },
		"another rule":  func(d *diag.Diagnostic) { d.RuleID = "T-B" },
		"another fault": func(d *diag.Diagnostic) { d.Message = "y is bad" },
		"no hint":       func(d *diag.Diagnostic) { d.Hint = "" },
		"no print":      func(d *diag.Diagnostic) { d.Fingerprint = "" },
		"no error":      func(d *diag.Diagnostic) { d.Severity = "warning" },
	} {
		d := good
		edit(&d)
		if want.in(diag.Report{Diagnostics: []diag.Diagnostic{d}}) {
			t.Errorf("a finding with %s passes for the planted one", name)
		}
	}
}

// plantedSites names where each fixture of negativeFixtures is found. Each was
// read against the fixture's source: it is the planted fault, and not another
// finding of the same rule.
var plantedSites = map[string][]planted{
	"03_recursion": {{"L1-tartarus-lint", "T-L1-NO-RECURSION", "rec.h", 6, `involving function 'rec_sum'`}},
	"36_recursion_tier0": {
		{"L1-tartarus-lint", "T-L1-NO-RECURSION", "rec.h", 8, `involving function 'rec_sum'`},
		{"L1-tartarus-lint", "T-L1-NO-RECURSION", "rec.h", 10, `involving function 'rec_even'`},
		{"L1-tartarus-lint", "T-L1-NO-RECURSION", "rec.h", 12, `involving function 'rec_odd'`},
	},
	"37_recursion_tier1": {
		{"L1-tartarus-lint", "T-L1-NO-RECURSION", "rec.h", 8, `involving function 'rec_sum'`},
		{"L1-tartarus-lint", "T-L1-NO-RECURSION", "rec.h", 10, `involving function 'rec_even'`},
		{"L1-tartarus-lint", "T-L1-NO-RECURSION", "rec.h", 12, `involving function 'rec_odd'`},
	},
	"38_recursion_tier2": {
		{"L1-tartarus-lint", "T-L1-NO-RECURSION", "rec.h", 8, `involving function 'rec_sum'`},
		{"L1-tartarus-lint", "T-L1-NO-RECURSION", "rec.h", 10, `involving function 'rec_even'`},
		{"L1-tartarus-lint", "T-L1-NO-RECURSION", "rec.h", 12, `involving function 'rec_odd'`},
	},
	"100_recursion_c23": {
		{"L1-tartarus-lint", "T-L1-NO-RECURSION", "rec.h", 8, `involving function 'rec_sum'`},
		{"L1-tartarus-lint", "T-L1-NO-RECURSION", "rec.h", 10, `involving function 'rec_even'`},
		{"L1-tartarus-lint", "T-L1-NO-RECURSION", "rec.h", 12, `involving function 'rec_odd'`},
	},
	"39_recursion_tier3": {
		{"L1-tartarus-lint", "T-L1-NO-RECURSION", "rec.h", 8, `involving function 'rec_sum'`},
		{"L1-tartarus-lint", "T-L1-NO-RECURSION", "rec.h", 10, `involving function 'rec_even'`},
		{"L1-tartarus-lint", "T-L1-NO-RECURSION", "rec.h", 12, `involving function 'rec_odd'`},
	},
	"43_recursion_quarantine": {
		{"L1-quarantine-shell", "T-L1-NO-RECURSION", "qrec.h", 7, `involving function 'qrec_depth'`},
		{"L1-quarantine-shell", "T-L1-NO-RECURSION", "qrec.h", 8, `involving function 'qrec_even'`},
		{"L1-quarantine-shell", "T-L1-NO-RECURSION", "qrec.h", 9, `involving function 'qrec_odd'`},
	},
	"31_tier0_u64opt":      {{"L1-tartarus-lint", "T-L1-TIER0-U64OPT", "u64bad.c", 3, `^tartarus_u64opt\.h requires Tier 1`}},
	"32_kernel_float_fail": {{"L1-tartarus-lint", "T-L1-KERNEL-NO-FLOAT", "kflt.c", 5, `floating-point construct "float"`}},
	"34_asm_call_cliff":    {{"L4-asm-check", "T-L4-ASM-CALL-CLIFF", "t_hot.c", 5, `t_hot_div calls __udivdi3 on lane i386-gcc`}},
	"35_u64_repr": {
		{"L1-tartarus-lint", "T-L1-U64-OPAQUE", "u64_cast.c", 7, `^Cast from a t_u64`},
		{"L1-tartarus-lint", "T-L1-U64-OPAQUE", "u64_member.c", 7, `^Member 'lo'`},
		{"L1-tartarus-lint", "T-L1-U64-OPAQUE", "u64_op.c", 7, `used as an operand`},
		{"L1-tartarus-lint", "T-L1-U64-OPAQUE", "u64_sizeof.c", 7, `^sizeof of t_u64`},
	},
	"33_size_budget":              {{"L4-size", "T-L4-SIZE-BUDGET", "", 0, `^leon3-bare \.text: .* delta \+1 bytes$`}},
	"41_dialect_c99_as_tier0":     {{"L1-gcc", "T-GCC--Wdeclaration-after-statement", "d99bad.c", 7, `forbids mixed declarations`}},
	"42_gnu_analyzer_double_free": {{"L4-gcc-analyzer", "T-L4-GCC-ANALYZER", "g11df.c", 13, `^double-.free.`}},
	"52_cxx_source_as_c_tier":     {{"L0-manifest", "T-L0-MANIFEST", "", 0, `"badcxx\.cpp" must have \.c extension`}},
	"53_cbmc_cxx_assert_fail":     {{"L5-cbmc", "T-L5-CBMC", "formal_cbmc_cxx.cpp", 9, `^Assertion failed: a t_assert condition`}},
	"64_version_skew":             {{"L0-version", "T-L0-VERSION-SKEW", "tartarus.json", 0, `targets Tartarus 0\.2\.0, older than`}},
	"04_fn_macro":                 {{"L1-tartarus-lint", "T-L1-NO-FN-MACRO", "fmac.c", 2, `'ADD_IT'`}},
	"95_pp_conditional_in_tier0":  {{"L1-tartarus-lint", "T-L1-PP-ALLOWLIST", "ppcond.h", 11, `^#ifdef is outside`}},
	"96_pp_fn_like_constant_body": {{"L1-tartarus-lint", "T-L1-PP-ALLOWLIST", "ppbody.c", 7, `'T_BUF' names the object or function 't_alloc_buffer'`}},
	"97_obj_macro_int_constant":   {{"L1-tartarus-lint", "T-L1-OBJ-MACRO-ENUM", "objmac.h", 8, `'K_SENT'`}},
	"98_f64_bare_mul":             {{"L1-tartarus-lint", "T-L1-F64-OP", "f64bad.c", 7, `^Operator '\*' on a double`}},
	"05_backward_goto":            {{"L1-tartarus-lint", "T-L1-GOTO-POLICY", "bgoto.c", 9, `goto 'again'`}},
	"06_no_assert":                {{"L1-tartarus-lint", "T-L1-ASSERT-DENSITY", "noassert.c", 2, `'noassert_calc'`}},
	"07_unbounded_loop":           {{"L1-tartarus-lint", "T-L1-BOUNDED-LOOP", "uloop.c", 4, `^Infinite constant-true loop`}},
	"08_mutable_global":           {{"L1-tartarus-lint", "T-L1-PURE-GLOBALS", "mglob.c", 2, `'g_state'`}},
	"09_memcmp_struct":            {{"L1-tartarus-lint", "T-L1-NO-MEMCMP-STRUCT", "mcmp.c", 6, `memcmp\(\) on struct`}},
	"10_unlocked_shared":          {{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "ulock.c", 5, `'g_shared' accessed without holding`}},
	"11_unsigned_wrap":            {{"L4-asan-ubsan", "T-L4-ASAN-UBSAN", "uwrap.c", 4, `unsigned integer overflow: 4294967295 \+ 1`}},
	"12_uninit_msan":              {{"L4-msan", "T-L4-MSAN", "uninit.c", 8, `use-of-uninitialized-value`}},
	"13_strict_alias_tysan":       {{"L4-tysan", "T-L4-TYSAN", "tys.c", 7, `type-aliasing-violation`}},
	"14_data_race_tsan":           {{"L4-tsan", "T-L4-TSAN", "race.c", 31, `data race`}},
	"15_oob_asan":                 {{"L4-asan-ubsan", "T-L4-ASAN-UBSAN", "oob.c", 9, `index 4 out of bounds`}},
	"16_dos_canary":               {{"L2-dos", "T-L2-DOS-CANARY", "", 0, `canary .*16-bit real mode`}},
	"17_dos_16bit_overflow":       {{"L4-diff-exec", "T-L4-DIFF-DIVERGENCE", "", 0, `scaled=100000"\) and dos16 \("T_DIFF:scaled=34464"`}},
	"18_sparc_unaligned":          {{"L3-sparc-leon3", "T-L3-SPARC-TRAP", "ualign.c", 8, `^UNALIGNED_ACCESS .* in ualign_read$`}},
	"19_endian_divergence":        {{"L4-diff-exec", "T-L4-DIFF-DIVERGENCE", "", 0, `first_byte=4"\) and sparc32-leon3 \("T_DIFF:first_byte=1"`}},
	"20_win_llp64_long":           {{"L4-win-llp64", "T-L4-WIN-LLP64", "llp64.c", 6, `from pointer to integer of different size`}},
	"21_cbmc_symbolic_bug":        {{"L5-cbmc", "T-L5-CBMC", "sym/sym.c", 9, `failed: res < 255U$`}},
	"22_quarantine_unjustified":   {{"L1-quarantine-shell", "T-L1-QUARANTINE-UNJUSTIFIED", "qunj.c", 1, `no statically detected non-C89`}},
	"23_quarantine_too_fat":       {{"L1-quarantine-shell", "T-L1-QUARANTINE-FUNC-LEN", "qfat.c", 4, `'qfat_dispatch' has 46 logical lines`}},
	"24_oracle_behavior_drift":    {{"L4-diff-exec", "T-L4-DIFF-DIVERGENCE", "", 0, `calc_out=99"\) and legacy-oracle \("T_DIFF:calc_out=105"`}},
	"27_line_length":              {{"L1-tartarus-lint", "T-L1-LINE-LEN", "llen.c", 4, `\(109 columns\)`}},
	"28_missing_safety_comment":   {{"L1-tartarus-lint", "T-L1-SAFETY-COMMENT", "safec.c", 6, `lacks a nearby /\* SAFETY`}},
	"29_dos_large_stack_frame":    {{"L1-tartarus-lint", "T-L1-STACK-FRAME", "bigstk.c", 4, `'bigstk_sum' allocates 2105 bytes`}},
	"30_missing_provenance": {
		{"L1-tartarus-lint", "T-L1-PROVENANCE-STAMP", "noprov.c", 1, `missing required Tartarus provenance stamp`},
		{"L1-tartarus-lint", "T-L1-PROVENANCE-STAMP", "noprov.h", 1, `missing required Tartarus provenance stamp`},
		{"L1-tartarus-lint", "T-L1-PROVENANCE-STAMP", "test_noprov.c", 1, `missing required Tartarus provenance stamp`},
	},
	"65_diff_uninit_res": {{"L4-msan", "T-L4-MSAN", "test_t_diff.c", 121, `use-of-uninitialized-value`}},
	"61_asan_located":    {{"L4-asan-ubsan", "T-L4-ASAN-UBSAN", "located.c", 8, `stack-buffer-overflow`}},
	"93_static_check_false": {
		{"L1-tartarus-lint", "T-L1-STATIC-CHECK", "tartarus.json", 0, `\(wire header is 8 bytes\) on lane dos16 `},
		{"L1-tartarus-lint", "T-L1-STATIC-CHECK", "tartarus.json", 0, `\(wire header is 8 bytes\) on lane dos32 `},
		{"L1-tartarus-lint", "T-L1-STATIC-CHECK", "tartarus.json", 0, `\(wire header is 8 bytes\) on lane i386-gcc `},
		{"L1-tartarus-lint", "T-L1-STATIC-CHECK", "tartarus.json", 0, `\(wire header is 8 bytes\) on lane leon3-bare `},
		{"L1-tartarus-lint", "T-L1-STATIC-CHECK", "tartarus.json", 0, `\(wire header is 8 bytes\) on lane win-llp64-mingw `},
		{"L1-tartarus-lint", "T-L1-STATIC-CHECK", "tartarus.json", 0, `\(wire header is 8 bytes\) on lane x86_64-clang `},
		{"L1-tartarus-lint", "T-L1-STATIC-CHECK", "tartarus.json", 0, `\(wire header is 8 bytes\) on lane x86_64-gcc `},
		{"L1-tartarus-lint", "T-L1-STATIC-CHECK", "tartarus.json", 0, `\(wire header is 8 bytes\) on lane x86_64-musl `},
	},
	"67_guest_assert_located": {
		{"L2-dos", "T-L2-DOS-ASSERT", "gassert.c", 5, `failed: v < 8U$`},
		{"L3-sparc-leon3", "T-L3-SPARC-ASSERT", "gassert.c", 5, `failed: v < 8U$`},
	},
	"62_leon3_trap_located":     {{"L3-sparc-leon3", "T-L3-SPARC-TRAP", "trapload.c", 8, `^UNALIGNED_ACCESS .* in trapload_read$`}},
	"68_dos_div_located":        {{"L2-dos", "T-L2-DOS-FAULT", "divz.c", 6, `^divide error \(INT 0\) in divz_ratio`}},
	"74_dos16_undef_extern":     {{"L2-dos", "T-L2-DOS16-LINK", "", 0, `undefined symbol t_missing_symbol_`}},
	"99_dos32_int_width":        {{"L2-dos", "T-L2-DOS-ASSERT", "intwidth.c", 5, `^\[dos32\] assertion failed: bytes == 2U$`}},
	"82_asm_inline":             {{"L1-asm-isolation", "T-L1-ASM-INLINE", "ainl.c", 4, `^inline assembly \(__asm__\)`}},
	"83_asm_undocumented":       {{"L1-asm-isolation", "T-L1-ASM-UNDOCUMENTED", "aund_add.x86_64.S", 1, "^no `@tartarus-asm"}},
	"84_asm_undeclared":         {{"L1-asm-isolation", "T-L1-ASM-UNDECLARED", "adcl_add.x86_64.S", 3, `symbol adcl_hidden_add`}},
	"106_feature_macro_define":  {{"L0-manifest", "T-L0-FEATURE-MACRO", "tartarus.json", 0, `'_POSIX_C_SOURCE' is forbidden in Tier 0 manifest defines`}},
	"107_feature_macro_cflag":   {{"L0-manifest", "T-L0-FEATURE-MACRO", "tartarus.json", 0, `'_GNU_SOURCE' is forbidden in Tier 0 legacy_oracle\.cflags`}},
	"108_indirect_selfdeadlock": {{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "selfdead.c", 17, `^Self-deadlock: mutex 'g_mtx' .* A -> B$`}},
	"109_abba_two_tus":          {{"L1-tartarus-lint", "T-L1-LOCK-ORDER", "a.c", 13, `m1 -> m2 at a\.c:13 .*m2 -> m1 at b\.c:10`}},
	"110_c11_22_11":             {{"L1-tartarus-lint", "T-L1-MISRA-22-11", "c11_22_11.c", 18, `'g_thr' may have already been detached before thrd_join`}},
	"111_c11_22_12":             {{"L1-tartarus-lint", "T-L1-MISRA-22-12", "c11_22_12.c", 13, `^Applying sizeof`}},
	"112_c11_22_13":             {{"L1-tartarus-lint", "T-L1-MISRA-22-13", "c11_22_13.c", 6, `'local_mtx' has automatic storage`}},
	"113_c11_22_14": {
		{"L1-tartarus-lint", "T-L1-MISRA-22-14", "c11_22_14.c", 14, `used by mtx_lock\(\) before initialization`},
		{"L1-tartarus-lint", "T-L1-MISRA-22-14", "c11_22_14.c", 16, `used by mtx_unlock\(\) before initialization`},
		{"L1-tartarus-lint", "T-L1-MISRA-22-14", "c11_22_14.c", 18, `used by mtx_destroy\(\) before initialization`},
	},
	"114_c11_22_15":    {{"L1-tartarus-lint", "T-L1-MISRA-22-15", "c11_22_15.c", 14, `^Destroying mutex 'g_mtx' while it is still locked`}},
	"115_c11_on_tier0": {{"L1-gcc", "T-GCC--Wdeclaration-after-statement", "c11_on_tier0.c", 14, `forbids mixed declarations`}},
	"116_c11_22_16":    {{"L1-tartarus-lint", "T-L1-MISRA-22-16", "c11_22_16.c", 29, `can leave 'g_mtx' locked`}},
	"117_c11_22_17":    {{"L1-tartarus-lint", "T-L1-MISRA-22-17", "c11_22_17.c", 16, `without owning 'g_mtx'`}},
	"118_c11_22_18":    {{"L1-tartarus-lint", "T-L1-MISRA-22-18", "c11_22_18.c", 22, `'g_mtx' acquired again`}},
	"119_c11_22_19":    {{"L1-tartarus-lint", "T-L1-MISRA-22-19", "c11_22_19.c", 30, `'g_ready' used with more than one mutex`}},
	"120_c11_22_20": {
		{"L1-tartarus-lint", "T-L1-MISRA-22-20", "c11_22_20.c", 14, `'g_key' accessed before creation`},
		{"L1-tartarus-lint", "T-L1-MISRA-22-20", "c11_22_20.c", 19, `may overwrite live key 'g_key'`},
	},
	"121_c11_21_26": {{"L1-tartarus-lint", "T-L1-MISRA-21-26", "c11_21_26.c", 17, `'g_mtx' initialized without mtx_timed`}},
	"122_atomic_unordered": {
		{"L1-tartarus-lint", "T-L1-ATOMIC-ORDER-EXPLICIT", "atomic_unordered.c", 5, `^'atomic_unordered_get' forwards`},
		{"L1-tartarus-lint", "T-L1-ATOMIC-ORDER-EXPLICIT", "atomic_unordered.c", 13, `^'t_atomic_u32_load_relaxed' is used as a function pointer`},
		{"L1-tartarus-lint", "T-L1-ATOMIC-ORDER-EXPLICIT", "atomic_unordered.c", 19, `^Call through a function pointer`},
	},
	"123_relaxed_publish": {{"L1-tartarus-lint", "T-L1-RELAXED-PUBLISH", "relaxed_publish.c", 17, `^Store to 'ready' without release order .* at line 15;`}},
	"124_c11_21_25": {
		{"L1-tartarus-lint", "T-L1-MISRA-21-25", "c11_21_25.c", 11, `memory_order_acquire`},
		{"L1-tartarus-lint", "T-L1-MISRA-21-25", "c11_21_25.c", 12, `atomic_thread_fence uses memory_order_release`},
		{"L1-tartarus-lint", "T-L1-MISRA-21-25", "c11_21_25.c", 13, `failure uses memory_order_relaxed`},
	},
	"125_c11_12_6":                 {{"L1-tartarus-lint", "T-L1-MISRA-12-6", "c11_12_6.c", 13, `^Direct member access on an atomic`}},
	"126_c11_11_10":                {{"L1-tartarus-lint", "T-L1-MISRA-11-10", "c11_11_10.c", 5, `^Atomic qualification of void`}},
	"127_c11_atomics_on_tier0":     {{"L1-gcc", "T-GCC--Wpedantic", "c11_atomics_on_tier0.c", 5, `'_Atomic' qualifier`}},
	"128_stack_chain_freestanding": {{"L1-tartarus-lint", "T-L1-STACK-CALLGRAPH", "chain.c", 62, `^Entry 'stack_chain_fs_entry' .*exceeds freestanding budget of 4096 .*worst path: .*chain_step6`}},
	"129_stack_chain_hosted":       {{"L1-tartarus-lint", "T-L1-STACK-CALLGRAPH", "chain.c", 110, `^Entry 'stack_chain_host_entry' .*exceeds hosted budget of 16384 .*worst path: .*host_step10`}},
	"130_stack_budget_over":        {{"L0-manifest", "T-L0-MANIFEST", "", 0, `^stack_budget 8192 exceeds .* 4096 bytes`}},
	"131_thread_create_direct":     {{"L1-tartarus-lint", "T-L1-THREAD-CREATE", "thread_create_direct.c", 13, `call to pthread_create`}},
	"132_thread_create_late":       {{"L1-tartarus-lint", "T-L1-THREAD-CREATE", "thread_create_late.c", 13, `via t_threads_start -> late_create -> t_os_thread_create$`}},
	"133_assert_beside_asm":        {{"L5-cbmc", "T-L5-CBMC", "formal_aba.c", 13, `Assertion failed: a t_assert condition`}},
	"135_lock_depth":               {{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "lockdeep.c", 33, `lock order inversion around 'g_a'`}},
	"136_forged_exit_marker": {
		{"L2-dos", "T-L2-DOS-RUNTIME", "", 0, `^forged exit marker: .* T_DOS_EXIT 2 times`},
		{"L3-sparc-leon3", "T-L3-SPARC-RUNTIME", "", 0, `^forged exit marker: .* T_LEON3_EXIT 2 times`},
	},
	"137_built_exit_marker": {
		{"L2-dos", "T-L2-DOS-RUNTIME", "", 0, `returned non-zero code 1 \(16-bit`},
		{"L3-sparc-leon3", "T-L3-SPARC-RUNTIME", "", 0, `returned non-zero code 1`},
	},
	"138_dos_halt_canary":      {{"L2-dos", "T-L2-DOS-CANARY", "", 0, `canary .*16-bit real mode`}},
	"139_tsan_failed_cas":      {{"L4-tsan", "T-L4-TSAN", "failedcas.c", 27, `data race`}},
	"140_tsan_plain_atomic":    {{"L4-tsan", "T-L4-TSAN", "plainatomic.c", 22, `data race`}},
	"141_win_llp64_atomic_dep": {{"L4-win-llp64", "T-L4-WIN-LLP64", "asmdep.c", 7, `from pointer to integer of different size`}},
	"142_c11_init_depth":       {{"L1-tartarus-lint", "T-L1-MISRA-22-14", "initdeep.c", 26, `Call to 'd1' uses synchronization object 'g_mtx' before initialization`}},
	"143_lock_order_line": {
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "lockline.c", 18, `lock order inversion around 'g_[ab]'`},
		{"L1-no-suppress", "T-L1-SUPPRESSION", "lockline.c", 8, `gives the code after it to a file outside the slice`},
	},
	"144_private_runtime_end":  {{"L1-no-suppress", "T-L1-RUNTIME-PRIVATE", "test_rtfinish.c", 4, `^t_dos_finish belongs to the runtime`}},
	"145_sanitizer_off":        {{"L1-no-suppress", "T-L1-SUPPRESSION", "nosan.c", 4, `no_sanitize`}},
	"146_addon_in_slice":       {{"L1-cppcheck-misra", "T-MISRA-7.1", "octal.c", 6, `^Octal`}},
	"147_untested_header_code": {{"L4-coverage", "T-L4-COVERAGE-FN", "", 0, `^Function coverage 2/3 .*hdrcode_cap`}},
	"149_atomic_word_unlocked": {{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "lockword.c", 21, `^Shared state 'g_word' accessed without holding`}},
	"150_undef_after_quote":    {{"L1-tartarus-lint", "T-L1-NO-FN-MACRO", "quoted.c", 5, `^#undef is forbidden`}},
	"151_unchecked_index":      {{"L5-cbmc", "T-L5-EVERY-INPUT", "look.c", 11, `^look_at fails for i = [0-9]+: array 'table' upper bound in table`}},
	"152_c11_atomic_unlocked": {{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11word.c", 43, `^Shared state 'g_read' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11word.c", 44, `^Shared state 'g_set' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11word.c", 45, `^Shared state 'g_step' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11word.c", 46, `^Shared state 'g_init' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11word.c", 47, `^Shared state 'g_relaxed' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11word.c", 48, `^Shared state 'g_consume' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11word.c", 49, `^Shared state 'g_order' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11word.c", 50, `^Shared state 'g_failure' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11word.c", 52, `^Shared state 'g_handed' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11word.c", 53, `^Shared state 'g_held' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11word.c", 54, `^Shared state 'g_at' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11word.c", 55, `^Shared state 'g_plain' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11word.c", 56, `^Shared state is read and written back in two steps`}},
	"153_c11_atomic_more": {{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11more.c", 41, `^Shared state 'g_store_acquire' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11more.c", 42, `^Shared state 'g_store_acq_rel' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11more.c", 43, `^Shared state 'g_load_release' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11more.c", 44, `^Shared state 'g_fail_release' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11more.c", 46, `^Shared state 'g_rec' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11more.c", 47, `^Shared state 'g_cast' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11more.c", 48, `^Shared state 'g_row' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11more.c", 49, `^Shared state 'g_next' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11more.c", 51, `^Shared state 'g_data' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11more.c", 53, `^Shared state 'g_want' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11more.c", 54, `^Shared state 'g_from' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11more.c", 55, `^Shared state 'g_lent' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11more.c", 56, `^Shared state 'g_asked' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11more.c", 58, `^Shared state 'g_flag' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11more.c", 55, `^Shared state 'g_slot' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11more.c", 59, `^Shared state 'g_to' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11more.c", 60, `^Shared state 'g_num' accessed without holding`},
		{"L1-tartarus-lint", "T-L1-CONCURRENT-LOCK", "c11more.c", 62, `^Shared state 'g_box' accessed without holding`}},
	"154_pragma_operator": {{"L1-no-suppress", "T-L1-SUPPRESSION", "hush.c", 4, `"_Pragma GCC diagnostic"`},
		{"L1-no-suppress", "T-L1-SUPPRESSION", "hush.c", 5, `"_Pragma": _Pragma silences a compiler`}},
	"155_harness_text": {{"L1-cppcheck-misra", "T-MISRA-14.4", "formal_evenly.c", 9, `explicit relational`},
		{"L1-cppcheck-misra", "T-MISRA-15.1", "formal_evenly.c", 10, `^goto statement used`},
		{"L1-tartarus-lint", "T-L1-OBJ-MACRO-ENUM", "formal_evenly.c", 4, `'EVENLY_ODD' is forbidden`}},
	"156_unreached_export":        {{"L5-cbmc", "T-L5-UNREACHED", "gauge.h", 17, `^No proof reaches gauge_width \(g points to an object that the function reads\)`}},
	"157_empty_harness":           {{"L5-cbmc", "T-L5-EMPTY-PROOF", "formal_idle.c", 6, `^No input brings this proof to an exported function of the slice`}},
	"158_false_assumption":        {{"L5-cbmc", "T-L5-EMPTY-PROOF", "formal_quota.c", 7, `^No input brings this proof to the end of its main with the result 0,`}},
	"159_call_against_assumption": {{"L5-cbmc", "T-L5-UNREACHED", "meter.h", 16, `^No proof reaches meter_over \(m points to an object that the function reads\)`}},
	"160_pasted_pragma": {{"L1-tartarus-lint", "T-L1-SUPPRESSION", "mute.c", 9, `^The preprocessor puts a _Pragma together here`},
		{"L1-tartarus-lint", "T-L1-SUPPRESSION", "mute.c", 10, `^A #pragma that silences a compiler is spelled so that`},
		{"L1-no-suppress", "T-L1-SUPPRESSION", "mute.c", 6, `__pragma`}},
	"161_silent_harness":        {{"L5-cbmc", "T-L5-EMPTY-PROOF", "formal_low.c", 6, `^This proof checks nothing of the slice`}},
	"162_harness_ends_with_one": {{"L5-cbmc", "T-L5-EMPTY-PROOF", "formal_idle.c", 6, `^No input brings this proof to the end of its main with the result 0,`}},
	"163_asm_landing_mark":      {{"L4-asm-check", "T-L4-ASM-LANDING", "step.x86_64.S", 8, `^global function step_down begins with lea, not with endbr64`}},
	"164_ctx_stack_too_small":   {{"L3-sparc-leon3", "T-L3-SPARC-TRAP", "", 0, `^STACK_OVERFLOW at pc=0x[0-9a-f]+ in t_ctx_`}},
	"165_bidi_comment": {{"L1-tartarus-lint", "T-L1-UNICODE-BIDI", "door.c", 6, `^Hidden character U\+202E RIGHT-TO-LEFT OVERRIDE: `},
		{"L1-tartarus-lint", "T-L1-UNICODE-BIDI", "door.c", 6, `^Hidden character U\+202C POP DIRECTIONAL FORMATTING: `}},
	"166_text_not_utf8":        {{"L1-tartarus-lint", "T-L1-TEXT-UTF8", "till.c", 6, `^The bytes here are no UTF-8, `}},
	"167_name_lookalike":       {{"L1-tartarus-lint", "T-L1-TEXT-ASCII", "bill.c", 10, `^Character U\+0441 stands outside comments and quoted text, `}},
	"168_resource_undeclared":  {{"L1-tartarus-lint", "T-L1-RESOURCE-UNDECLARED", "desk.h", 22, `^desk_close\(\) takes something back, but no @tartarus-resource declaration names it`}},
	"169_padding_leak":         {{"L1-tartarus-lint", "T-L1-PADDING-LEAK", "tag.c", 15, `^the bytes of 'tag' go by .*, and bytes 1 to 3 of it belong to no member of 'tag_t'`}},
	"170_old_bytes":            {{"L1-tartarus-lint", "T-L1-OLD-BYTES", "badge.c", 27, `^the bytes of 'line' go to .*badge_sum`}},
	"171_sizeof_pointer":       {{"L1-tartarus-lint", "T-L1-SIZEOF-POINTER", "vault.c", 17, `sizeof the same pointer: that is 8 bytes`}},
	"172_nonreentrant_call":    {{"L1-tartarus-lint", "T-L1-NONREENTRANT", "folder.c", 21, `^'readdir' keeps its result in memory of its own`}},
	"173_static_buffer_return": {{"L1-tartarus-lint", "T-L1-NONREENTRANT", "label.c", 22, `^'label_of' hands out 'buffer', static memory that the next call writes over`}},
	"174_nonreentrant_tier0":   {{"L1-tartarus-lint", "T-L1-BANNED-LIBC", "words.c", 14, `libc function 'strtok' is forbidden`}},
	"175_div_int_min": {{"L1-tartarus-lint", "T-L1-DIV-INT-MIN", "share.c", 9, `^This division overflows when the smallest number of its type is divided by -1`},
		{"L1-tartarus-lint", "T-L1-DIV-INT-MIN", "share.c", 17, `^This remainder overflows when the smallest number of its type is divided by -1`}},
	"148_sanitizer_hook":   {{"L4-msan", "T-GATE-ACCOUNT", "", 0, `sets the sanitizer's own options with __msan_default_options`}},
	"134_cxx_bare_runtime": {{"L4-gcc-O2", "T-L4-GCC-O2-COMPILE", "", 0, `undefined reference to .t_assert\(int\)`}},
}

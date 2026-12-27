package diag

import (
	"fmt"
	"strings"
)

// Replacement maps a banned standard-library function or header to its
// compliant Tartarus replacement (CP 7.27, Axiom 11, Q39): a core/ function,
// or a mechanism with a verified example.
//
// M8/M9 contract: every M8 checkpoint (including CP 8.20 and CP 8.21) and
// every later checkpoint that adds a library-facility ban in tartarus-lint MUST
// add its replacement row to Replacements in the same commit. Never add a row
// to internal/diag/replacement_gaps.json; every new ban must name a replacement
// symbol that already exists in core/ with a manifest, unit tests, and a CBMC
// formal harness.
//
// Mechanism rows (CP 8.36, ledger L-074): setlocale, localeconv and strerror
// have no single function to call instead, so their rows name a
// docs/misra/mechanisms.json id and a Tier 0 example slice that shows it.
// The set is closed: a fourth name needs Andrew's ruling and a ledger entry.
// A row has ReplacementSymbol, Slice and Header, or Mechanism and Example.
type Replacement struct {
	Banned            string `json:"banned"`
	RuleID            string `json:"rule_id"`
	ReplacementSymbol string `json:"replacement_symbol,omitempty"`
	Slice             string `json:"slice,omitempty"`
	Header            string `json:"header,omitempty"`
	Mechanism         string `json:"mechanism,omitempty"`
	Example           string `json:"example,omitempty"`
}

// target is what the row offers in place of the banned name and where to
// read it: a symbol and its header, or a mechanism and its example.
func (r Replacement) target() (name, where string) {
	if r.Mechanism != "" {
		return r.Mechanism, r.Example
	}
	return r.ReplacementSymbol, r.Header
}

// Replacements is the single source of truth mapping banned C standard library
// functions and headers to verified Tier 0 core/ symbols or mechanisms. Rule hints for
// T-L1-BANNED-LIBC, T-L1-NO-MALLOC, T-L1-NO-SIGNAL, and the MISRA 21.x
// library/time/stdio rules are generated from this table.
var Replacements = []Replacement{
	// T-L1-BANNED-LIBC (tools/tartarus-lint/src/checks_misra25.cpp
	// kBannedFacilities, CP 8.20; replacement_test.go checks the two agree)
	{Banned: "gets", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_host_read_file", Slice: "core/t_host", Header: "core/t_host/t_host.h"},
	{Banned: "strcpy", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_sb_append_str", Slice: "core/t_sb", Header: "core/t_sb/t_sb.h"},
	{Banned: "strcat", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_sb_append_str", Slice: "core/t_sb", Header: "core/t_sb/t_sb.h"},
	{Banned: "sprintf", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_sb_append_u32_dec", Slice: "core/t_sb", Header: "core/t_sb/t_sb.h"},
	{Banned: "vsprintf", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_sb_append_bytes", Slice: "core/t_sb", Header: "core/t_sb/t_sb.h"},
	{Banned: "scanf", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_str_cur_init", Slice: "core/t_str", Header: "core/t_str/t_str.h"},
	{Banned: "fscanf", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_str_cur_init", Slice: "core/t_str", Header: "core/t_str/t_str.h"},
	{Banned: "sscanf", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_str_cur_init", Slice: "core/t_str", Header: "core/t_str/t_str.h"},
	{Banned: "vscanf", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_str_cur_init", Slice: "core/t_str", Header: "core/t_str/t_str.h"},
	{Banned: "vfscanf", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_str_cur_init", Slice: "core/t_str", Header: "core/t_str/t_str.h"},
	{Banned: "vsscanf", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_str_cur_init", Slice: "core/t_str", Header: "core/t_str/t_str.h"},
	{Banned: "atoi", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_str_parse_i32", Slice: "core/t_str", Header: "core/t_str/t_str.h"},
	{Banned: "atol", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_str_parse_i32", Slice: "core/t_str", Header: "core/t_str/t_str.h"},
	{Banned: "strtok", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_str_split_next", Slice: "core/t_str", Header: "core/t_str/t_str.h"},
	{Banned: "rand", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_prng_u32", Slice: "core/t_prng", Header: "core/t_prng/t_prng.h"},
	{Banned: "srand", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_prng_seed", Slice: "core/t_prng", Header: "core/t_prng/t_prng.h"},
	{Banned: "tmpnam", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_os_temp_open", Slice: "core/t_os", Header: "core/t_os/t_os.h"},
	{Banned: "mktemp", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_os_temp_open", Slice: "core/t_os", Header: "core/t_os/t_os.h"},

	// Rule 21.4 (CP 9.14): leave a stack by a switch, and come back to it
	{Banned: "setjmp", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_ctx_make", Slice: "core/t_ctx", Header: "core/t_ctx/t_ctx.h"},
	{Banned: "longjmp", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_ctx_coro_yield", Slice: "core/t_ctx", Header: "core/t_ctx/t_ctx.h"},

	// T-L1-NO-MALLOC (tools/tartarus-lint/src/checks_ast.cpp isMallocFamilyName)
	{Banned: "malloc", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_arena_alloc", Slice: "core/t_arena", Header: "core/t_arena/t_arena.h"},
	{Banned: "calloc", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_arena_alloc_zero", Slice: "core/t_arena", Header: "core/t_arena/t_arena.h"},
	{Banned: "realloc", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_vec_reserve", Slice: "core/t_vec", Header: "core/t_vec/t_vec.h"},
	{Banned: "free", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_pool_free", Slice: "core/t_pool", Header: "core/t_pool/t_pool.h"},
	{Banned: "alloca", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_arena_alloc", Slice: "core/t_arena", Header: "core/t_arena/t_arena.h"},
	{Banned: "__builtin_alloca", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_arena_alloc", Slice: "core/t_arena", Header: "core/t_arena/t_arena.h"},
	{Banned: "aligned_alloc", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_arena_alloc_aligned", Slice: "core/t_arena", Header: "core/t_arena/t_arena.h"},
	// CP 9.18: the other names that hand out or take back heap memory
	{Banned: "strdup", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_sb_append_str", Slice: "core/t_sb", Header: "core/t_sb/t_sb.h"},
	{Banned: "strndup", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_sb_append_str", Slice: "core/t_sb", Header: "core/t_sb/t_sb.h"},
	{Banned: "wcsdup", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_arena_alloc", Slice: "core/t_arena", Header: "core/t_arena/t_arena.h"},
	{Banned: "reallocarray", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_vec_reserve", Slice: "core/t_vec", Header: "core/t_vec/t_vec.h"},
	{Banned: "posix_memalign", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_arena_alloc_aligned", Slice: "core/t_arena", Header: "core/t_arena/t_arena.h"},
	{Banned: "memalign", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_arena_alloc_aligned", Slice: "core/t_arena", Header: "core/t_arena/t_arena.h"},
	{Banned: "valloc", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_arena_alloc_aligned", Slice: "core/t_arena", Header: "core/t_arena/t_arena.h"},
	{Banned: "pvalloc", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_arena_alloc_aligned", Slice: "core/t_arena", Header: "core/t_arena/t_arena.h"},
	{Banned: "free_sized", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_pool_free", Slice: "core/t_pool", Header: "core/t_pool/t_pool.h"},
	{Banned: "free_aligned_sized", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_pool_free", Slice: "core/t_pool", Header: "core/t_pool/t_pool.h"},
	{Banned: "asprintf", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_sb_append_u32_dec", Slice: "core/t_sb", Header: "core/t_sb/t_sb.h"},
	{Banned: "vasprintf", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_sb_append_bytes", Slice: "core/t_sb", Header: "core/t_sb/t_sb.h"},
	{Banned: "open_memstream", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_sb_append_bytes", Slice: "core/t_sb", Header: "core/t_sb/t_sb.h"},
	{Banned: "open_wmemstream", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_sb_append_bytes", Slice: "core/t_sb", Header: "core/t_sb/t_sb.h"},
	{Banned: "getline", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_host_read_file", Slice: "core/t_host", Header: "core/t_host/t_host.h"},
	{Banned: "getdelim", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_host_read_file", Slice: "core/t_host", Header: "core/t_host/t_host.h"},
	{Banned: "tempnam", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_os_temp_open", Slice: "core/t_os", Header: "core/t_os/t_os.h"},

	// Rule 21.9 and 21.10 functions, Rule 17.1 and 21.4 macros, Rule 21.14
	// and Tier 0 string comparison (CP 8.20)
	{Banned: "qsort", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_sort_records", Slice: "core/t_sort", Header: "core/t_sort/t_sort.h"},
	{Banned: "bsearch", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_sort_search", Slice: "core/t_sort", Header: "core/t_sort/t_sort.h"},
	{Banned: "clock", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_os_clock_mono", Slice: "core/t_os", Header: "core/t_os/t_os.h"},
	{Banned: "time", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_os_clock_real", Slice: "core/t_os", Header: "core/t_os/t_os.h"},
	{Banned: "difftime", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_os_clock_mono", Slice: "core/t_os", Header: "core/t_os/t_os.h"},
	{Banned: "mktime", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_os_clock_real", Slice: "core/t_os", Header: "core/t_os/t_os.h"},
	{Banned: "strftime", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_os_clock_real", Slice: "core/t_os", Header: "core/t_os/t_os.h"},
	{Banned: "localtime", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_os_clock_real", Slice: "core/t_os", Header: "core/t_os/t_os.h"},
	{Banned: "gmtime", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_os_clock_real", Slice: "core/t_os", Header: "core/t_os/t_os.h"},
	{Banned: "asctime", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_os_clock_real", Slice: "core/t_os", Header: "core/t_os/t_os.h"},
	{Banned: "ctime", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_os_clock_real", Slice: "core/t_os", Header: "core/t_os/t_os.h"},
	{Banned: "va_start", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_sb_append_str", Slice: "core/t_sb", Header: "core/t_sb/t_sb.h"},
	{Banned: "va_arg", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_sb_append_str", Slice: "core/t_sb", Header: "core/t_sb/t_sb.h"},
	{Banned: "va_copy", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_sb_append_str", Slice: "core/t_sb", Header: "core/t_sb/t_sb.h"},
	{Banned: "va_end", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_sb_append_str", Slice: "core/t_sb", Header: "core/t_sb/t_sb.h"},
	{Banned: "memcmp", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_str_eq", Slice: "core/t_str", Header: "core/t_str/t_str.h"},
	{Banned: "strcmp", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_str_cmp", Slice: "core/t_str", Header: "core/t_str/t_str.h"},
	{Banned: "strncmp", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_str_cmp", Slice: "core/t_str", Header: "core/t_str/t_str.h"},

	// Rules 21.19 and 21.20 library-owned results, banned in Tier 0 (CP 8.36)
	{Banned: "getenv", RuleID: "T-L1-BANNED-LIBC", ReplacementSymbol: "t_host_getenv", Slice: "core/t_host", Header: "core/t_host/t_host.h"},
	{Banned: "setlocale", RuleID: "T-L1-BANNED-LIBC", Mechanism: "mech-explicit-state", Example: "testdata/mechanism_ok/explicit_conventions"},
	{Banned: "localeconv", RuleID: "T-L1-BANNED-LIBC", Mechanism: "mech-explicit-state", Example: "testdata/mechanism_ok/explicit_conventions"},
	{Banned: "strerror", RuleID: "T-L1-BANNED-LIBC", Mechanism: "mech-explicit-state", Example: "testdata/mechanism_ok/status_text"},

	// T-L1-NO-SIGNAL (calls; the table's FUNCTION rows with that rule)
	{Banned: "signal", RuleID: "T-L1-NO-SIGNAL", ReplacementSymbol: "t_os_signal_watch", Slice: "core/t_os", Header: "core/t_os/t_os.h"},
	{Banned: "raise", RuleID: "T-L1-NO-SIGNAL", ReplacementSymbol: "t_os_raise", Slice: "core/t_os", Header: "core/t_os/t_os.h"},

	// T-L1-BANNED-HEADER (the table's HEADER rows, CP 8.20)
	{Banned: "<stdarg.h>", RuleID: "T-L1-BANNED-HEADER", ReplacementSymbol: "t_sb_append_str", Slice: "core/t_sb", Header: "core/t_sb/t_sb.h"},
	{Banned: "<setjmp.h>", RuleID: "T-L1-BANNED-HEADER", ReplacementSymbol: "t_ctx_make", Slice: "core/t_ctx", Header: "core/t_ctx/t_ctx.h"},
	{Banned: "<signal.h>", RuleID: "T-L1-BANNED-HEADER", ReplacementSymbol: "t_os_signal_watch", Slice: "core/t_os", Header: "core/t_os/t_os.h"},
	{Banned: "<time.h>", RuleID: "T-L1-BANNED-HEADER", ReplacementSymbol: "t_os_clock_mono", Slice: "core/t_os", Header: "core/t_os/t_os.h"},

	// Built M7 replacements for MISRA 21.x bans still owned by later cards
	{Banned: "<fenv.h>", RuleID: "T-MISRA-21.12", ReplacementSymbol: "t_os_fp_round_get", Slice: "core/t_os", Header: "core/t_os/t_os.h"},
	{Banned: "<stdio.h>", RuleID: "T-L1-BANNED-HEADER", ReplacementSymbol: "t_host_read_file", Slice: "core/t_host", Header: "core/t_host/t_host.h"},
	{Banned: "exit", RuleID: "T-MISRA-21.8", ReplacementSymbol: "t_host_exit_code", Slice: "core/t_host", Header: "core/t_host/t_host.h"},
}

// normalizeBannedName canonicalizes a banned identifier or header name for
// lookup so callers may pass either "signal.h" or "<signal.h>".
func normalizeBannedName(name string) string {
	s := strings.TrimSpace(name)
	if strings.HasSuffix(s, ".h") && !strings.HasPrefix(s, "<") {
		return "<" + s + ">"
	}
	return s
}

// LookupReplacement returns the Replacement row for a banned C function or
// header name.
func LookupReplacement(banned string) (Replacement, bool) {
	want := normalizeBannedName(banned)
	for _, r := range Replacements {
		if normalizeBannedName(r.Banned) == want {
			return r, true
		}
	}
	return Replacement{}, false
}

// ReplacementsForRule returns every Replacement row associated with ruleID, in
// table order.
func ReplacementsForRule(ruleID string) []Replacement {
	var out []Replacement
	for _, r := range Replacements {
		if r.RuleID == ruleID {
			out = append(out, r)
		}
	}
	return out
}

// formatReplacementMappings renders a list of Replacement rows into a compact,
// deterministic phrase grouped by header and then by replacement symbol.
func formatReplacementMappings(rows []Replacement) string {
	type symGroup struct {
		symbol string
		banned []string
	}
	type headerGroup struct {
		header string
		syms   []*symGroup
		symIdx map[string]int
	}

	var headers []*headerGroup
	headerIdx := map[string]int{}
	for _, r := range rows {
		name, where := r.target()
		hi, ok := headerIdx[where]
		if !ok {
			hi = len(headers)
			headerIdx[where] = hi
			headers = append(headers, &headerGroup{
				header: where,
				symIdx: map[string]int{},
			})
		}
		hg := headers[hi]
		si, ok := hg.symIdx[name]
		if !ok {
			si = len(hg.syms)
			hg.symIdx[name] = si
			hg.syms = append(hg.syms, &symGroup{symbol: name})
		}
		hg.syms[si].banned = append(hg.syms[si].banned, r.Banned)
	}

	parts := make([]string, 0, len(headers))
	for _, hg := range headers {
		symParts := make([]string, 0, len(hg.syms))
		for _, sg := range hg.syms {
			symParts = append(symParts, fmt.Sprintf("%s -> %s", strings.Join(sg.banned, "/"), sg.symbol))
		}
		parts = append(parts, fmt.Sprintf("%s (%s)", strings.Join(symParts, ", "), hg.header))
	}
	return strings.Join(parts, "; ")
}

// replacementHintForRule builds a rule's Hint string from Replacements so
// rule docs and diagnostics never drift from verified core/ APIs.
func replacementHintForRule(ruleID, prefix, suffix string) string {
	rows := ReplacementsForRule(ruleID)
	body := formatReplacementMappings(rows)
	if body == "" {
		return strings.TrimSpace(prefix + " " + suffix)
	}
	out := prefix + body
	if suffix != "" {
		out += suffix
	}
	return out
}

// replacementHintForBanned builds a rule's Hint string for a specific list of
// banned names looked up from Replacements.
func replacementHintForBanned(prefix, suffix string, banned ...string) string {
	rows := make([]Replacement, 0, len(banned))
	for _, name := range banned {
		if r, ok := LookupReplacement(name); ok {
			rows = append(rows, r)
		}
	}
	body := formatReplacementMappings(rows)
	if body == "" {
		return strings.TrimSpace(prefix + " " + suffix)
	}
	out := prefix + body
	if suffix != "" {
		out += suffix
	}
	return out
}

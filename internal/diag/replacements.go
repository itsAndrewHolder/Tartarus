package diag

import (
	"fmt"
	"strings"
)

// Replacement maps a banned standard-library function or header to its
// compliant Tartarus replacement in core/ (CP 7.27, Axiom 11, Q39).
//
// M8/M9 contract: every M8 checkpoint (including CP 8.20 and CP 8.21) and
// every later checkpoint that adds a library-facility ban in tartarus-lint MUST
// add its replacement row to Replacements in the same commit. Never add a row
// to internal/diag/replacement_gaps.json; every new ban must name a replacement
// symbol that already exists in core/ with a manifest, unit tests, and a CBMC
// formal harness.
type Replacement struct {
	Banned            string `json:"banned"`
	RuleID            string `json:"rule_id"`
	ReplacementSymbol string `json:"replacement_symbol"`
	Slice             string `json:"slice"`
	Header            string `json:"header"`
}

// Replacements is the single source of truth mapping banned C standard library
// functions and headers to verified Tier 0 core/ symbols. Rule hints for
// T-L1-BANNED-LIBC, T-L1-NO-MALLOC, T-L1-NO-SIGNAL, and the MISRA 21.x
// library/time/stdio rules are generated from this table.
var Replacements = []Replacement{
	// T-L1-BANNED-LIBC (tools/tartarus-lint/src/checks_ast.cpp isBannedLibcName)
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

	// T-L1-NO-MALLOC (tools/tartarus-lint/src/checks_ast.cpp isMallocFamilyName)
	{Banned: "malloc", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_arena_alloc", Slice: "core/t_arena", Header: "core/t_arena/t_arena.h"},
	{Banned: "calloc", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_arena_alloc_zero", Slice: "core/t_arena", Header: "core/t_arena/t_arena.h"},
	{Banned: "realloc", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_vec_reserve", Slice: "core/t_vec", Header: "core/t_vec/t_vec.h"},
	{Banned: "free", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_pool_free", Slice: "core/t_pool", Header: "core/t_pool/t_pool.h"},
	{Banned: "alloca", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_arena_alloc", Slice: "core/t_arena", Header: "core/t_arena/t_arena.h"},
	{Banned: "__builtin_alloca", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_arena_alloc", Slice: "core/t_arena", Header: "core/t_arena/t_arena.h"},
	{Banned: "aligned_alloc", RuleID: "T-L1-NO-MALLOC", ReplacementSymbol: "t_arena_alloc_aligned", Slice: "core/t_arena", Header: "core/t_arena/t_arena.h"},

	// T-L1-NO-SIGNAL (checks_ast.cpp VisitCallExpr + checks_pp.cpp InclusionDirective)
	{Banned: "signal", RuleID: "T-L1-NO-SIGNAL", ReplacementSymbol: "t_os_signal_watch", Slice: "core/t_os", Header: "core/t_os/t_os.h"},
	{Banned: "raise", RuleID: "T-L1-NO-SIGNAL", ReplacementSymbol: "t_os_raise", Slice: "core/t_os", Header: "core/t_os/t_os.h"},
	{Banned: "<signal.h>", RuleID: "T-L1-NO-SIGNAL", ReplacementSymbol: "t_os_signal_watch", Slice: "core/t_os", Header: "core/t_os/t_os.h"},

	// Built M7 replacements for MISRA 21.x / planned M8 facility bans
	{Banned: "<time.h>", RuleID: "T-MISRA-21.10", ReplacementSymbol: "t_os_clock_mono", Slice: "core/t_os", Header: "core/t_os/t_os.h"},
	{Banned: "<fenv.h>", RuleID: "T-MISRA-21.12", ReplacementSymbol: "t_os_fp_round_get", Slice: "core/t_os", Header: "core/t_os/t_os.h"},
	{Banned: "<stdio.h>", RuleID: "T-MISRA-21.6", ReplacementSymbol: "t_host_read_file", Slice: "core/t_host", Header: "core/t_host/t_host.h"},
	{Banned: "getenv", RuleID: "T-MISRA-21.8", ReplacementSymbol: "t_host_getenv", Slice: "core/t_host", Header: "core/t_host/t_host.h"},
	{Banned: "exit", RuleID: "T-MISRA-21.8", ReplacementSymbol: "t_host_exit_code", Slice: "core/t_host", Header: "core/t_host/t_host.h"},
	{Banned: "qsort", RuleID: "T-MISRA-21.9", ReplacementSymbol: "t_sort_records", Slice: "core/t_sort", Header: "core/t_sort/t_sort.h"},
	{Banned: "bsearch", RuleID: "T-MISRA-21.9", ReplacementSymbol: "t_sort_search", Slice: "core/t_sort", Header: "core/t_sort/t_sort.h"},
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
		hi, ok := headerIdx[r.Header]
		if !ok {
			hi = len(headers)
			headerIdx[r.Header] = hi
			headers = append(headers, &headerGroup{
				header: r.Header,
				symIdx: map[string]int{},
			})
		}
		hg := headers[hi]
		si, ok := hg.symIdx[r.ReplacementSymbol]
		if !ok {
			si = len(hg.syms)
			hg.symIdx[r.ReplacementSymbol] = si
			hg.syms = append(hg.syms, &symGroup{symbol: r.ReplacementSymbol})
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

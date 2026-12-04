package diag

import (
	"fmt"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
	"sort"
	"strings"
)

// RuleDoc describes a single Tartarus rule ID for `tartarus explain` and hint enrichment.
type RuleDoc struct {
	ID        string `json:"id"`
	Layer     string `json:"layer"`
	Summary   string `json:"summary"`
	Rationale string `json:"rationale"`
	Hint      string `json:"hint"`
	Example   string `json:"example"`
}

var ruleRegistry = map[string]RuleDoc{
	// --- Layer 0: Contract, Manifest, Deps, Lock, Circuit Breaker ---
	"T-L0-MANIFEST": {
		ID: "T-L0-MANIFEST", Layer: "L0",
		Summary:   "tartarus.json manifest is missing or fails schema/path validation.",
		Rationale: "Every Tartarus slice declares its environment, concurrency, memory policy, header, sources, and tests upfront.",
		Hint:      "Fix tartarus.json fields and relative file paths (run 'tartarus init' for a valid template).",
		Example:   "Bad:  \"header\": \"/abs/path.h\"\nGood: \"header\": \"my_slice.h\"",
	},
	"T-L0-STATE": {
		ID: "T-L0-STATE", Layer: "L0",
		Summary:   ".tartarus-state.json is unreadable or corrupt.",
		Rationale: "Retry counts, amendment history, and monotonic ratchet floors are tracked deterministically in .tartarus-state.json.",
		Hint:      "Inspect .tartarus-state.json for valid JSON or remove it if uninitialized.",
		Example:   "Bad:  {corrupt\nGood: {\"attempts\": 0, \"amendments\": []}",
	},
	"T-L0-DEPS": {
		ID: "T-L0-DEPS", Layer: "L0",
		Summary:   "One or more declared slice dependencies in tartarus.json 'deps' could not be resolved.",
		Rationale: "Composed slices must reference valid non-quarantine Tartarus slice directories with unique C identifier names.",
		Hint:      "Ensure every entry in 'deps' is a relative path to a valid Tartarus slice directory.",
		Example:   "\"deps\": [\"../t_json\", \"../t_sha256\"]",
	},
	"T-L0-DEP-CYCLE": {
		ID: "T-L0-DEP-CYCLE", Layer: "L0",
		Summary:   "Circular dependency detected in tartarus.json 'deps'.",
		Rationale: "Tartarus dependency graphs must be strict DAGs so topological linking and lock hashing terminate.",
		Hint:      "Break the dependency cycle so dependencies form a directed acyclic graph.",
		Example:   "Bad: A -> B -> A\nGood: A -> B -> C",
	},
	"T-L0-DEP-UNLOCKED": {
		ID: "T-L0-DEP-UNLOCKED", Layer: "L0",
		Summary:   "A declared dependency slice does not have a .tartarus-lock.json contract lock.",
		Rationale: "Parent slices pin exact dependency lock_digests to prevent silent contract drift across composed modules.",
		Hint:      "Run 'tartarus check <dep_dir> --phase contract' on each dependency before locking or verifying the parent.",
		Example:   "tartarus check ../t_json --phase contract && tartarus check . --phase contract",
	},
	"T-L0-DEP-DRIFT": {
		ID: "T-L0-DEP-DRIFT", Layer: "L0",
		Summary:   "A dependency's .tartarus-lock.json changed or no longer matches the parent's pinned dep_locks.",
		Rationale: "Changes to a dependency's contract require explicit parent re-locking or amendment.",
		Hint:      "Verify the dependency slice and run 'tartarus amend <parent_dir> --reason \"...\"' to re-pin dep_locks.",
		Example:   "tartarus check ../t_sha256 --phase verify && tartarus amend . --reason \"Update t_sha256 dep lock\"",
	},
	"T-L0-LOCK": {
		ID: "T-L0-LOCK", Layer: "L0",
		Summary:   "Failed to compute or write .tartarus-lock.json.",
		Rationale: "Layer 0 freezes SHA-256 digests of manifest, header, tests, formal harnesses, and dep locks.",
		Hint:      "Ensure all files listed in tartarus.json exist and the slice directory is writable.",
		Example:   "tartarus check ./my_slice --phase contract --json",
	},
	"T-L0-CONTRACT-DRIFT": {
		ID: "T-L0-CONTRACT-DRIFT", Layer: "L0",
		Summary:   "Locked contract files (tartarus.json, header, tests, or formal harnesses) were modified after locking.",
		Rationale: "Prevents agents from weakening tests or specs during implementation retries.",
		Hint:      "Restore the locked contract files or run 'tartarus amend <dir> --reason \"...\"' if a contract change is genuinely needed.",
		Example:   "tartarus amend ./my_slice --reason \"Add boundary test case\"",
	},
	"T-L0-CORE-LOCK-VERIFY": {
		ID: "T-L0-CORE-LOCK-VERIFY", Layer: "L0",
		Summary:   "Native C89 tartarus-core lock-verify detected structural or digest corruption in .tartarus-lock.json.",
		Rationale: "Dogfooded C89 t_lock independently cross-checks .tartarus-lock.json schema and SHA-256 lock_digest.",
		Hint:      "Re-lock the contract with 'tartarus check --phase contract' or 'tartarus amend'.",
		Example:   "tartarus check ./my_slice --phase contract --json",
	},
	"T-L0-CIRCUIT-BREAKER": {
		ID: "T-L0-CIRCUIT-BREAKER", Layer: "L0",
		Summary:   "Retry or amendment budget exhausted (abort_and_escalate).",
		Rationale: "Stops infinite blind retry loops and forces architectural review.",
		Hint:      "Stop retrying unchanged code: the message lists the findings that repeated since an earlier attempt. Fix their root cause, or escalate to a human/planner.",
		Example:   "Default budgets: max_retries=10, max_amendments=3",
	},
	"T-L0-SANDBOX": {
		ID: "T-L0-SANDBOX", Layer: "L0",
		Summary:   "Docker sandbox invocation failed before verification could complete.",
		Rationale: "All verification gates execute inside an isolated, resource-capped Docker container.",
		Hint:      "Ensure dockerd is running, then run 'tartarus doctor'. Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:   "tartarus doctor --json",
	},
	"T-L0-RATCHET-FORBIDDEN": {
		ID: "T-L0-RATCHET-FORBIDDEN", Layer: "L0",
		Summary:   ".tartarus-ratchet.json is forbidden on greenfield slices.",
		Rationale: "Shrink-only L1 ratchets exist solely for incremental brownfield adoption; greenfield code must be 100% clean.",
		Hint:      "Delete .tartarus-ratchet.json and resolve all Layer 1 diagnostics.",
		Example:   "rm -f ./my_slice/.tartarus-ratchet.json",
	},
	"T-L0-HEADER-C89": {
		ID: "T-L0-HEADER-C89", Layer: "L0",
		Summary:   "Slice header failed strict ISO C89 (-std=c89 -pedantic-errors) compilation.",
		Rationale: "Every Tartarus slice header must be valid strict C89.",
		Hint:      "Remove C99/C++ syntax (// comments, <stdint.h>, inline, trailing commas) from the .h file.",
		Example:   "Bad:  // comment\nGood: /* comment */",
	},
	"T-L0-HEADER-POLYGLOT": {
		ID: "T-L0-HEADER-POLYGLOT", Layer: "L0",
		Summary:   "Slice header failed C++17 extern \"C\" polyglot compilation.",
		Rationale: "Headers must be directly consumable by both strict C89 and C++17 callers.",
		Hint:      "Wrap declarations in #ifdef __cplusplus extern \"C\" { #endif and avoid C++ keywords (class, new, template).",
		Example:   "#ifdef __cplusplus\nextern \"C\" {\n#endif\n/* API */\n#ifdef __cplusplus\n}\n#endif",
	},
	"T-L0-COMPILE": {
		ID: "T-L0-COMPILE", Layer: "L0",
		Summary:   "Contract phase failed to compile slice sources + tests.",
		Rationale: "Tests and stubs must compile cleanly against the locked header before red-phase verification.",
		Hint:      "Fix syntax or signature mismatches between header, stub .c, and test .c.",
		Example:   "tartarus check ./my_slice --phase contract --json",
	},
	"T-L0-RED-PHASE-FAIL": {
		ID: "T-L0-RED-PHASE-FAIL", Layer: "L0",
		Summary:   "Tests exited 0 against the unimplemented stub (vacuous tests).",
		Rationale: "Greenfield TDD requires proving tests actually fail before implementation.",
		Hint:      "Add real T_ASSERT checks in tests/*.c that fail against the stub return values.",
		Example:   "T_ASSERT(my_slice_ready(1U) == T_TRUE); /* stub returns T_FALSE */",
	},
	"T-L0-RED-PHASE-TIMEOUT": {
		ID: "T-L0-RED-PHASE-TIMEOUT", Layer: "L0",
		Summary:   "Stub test binary timed out during Layer 0 red-phase.",
		Rationale: "Stubs must return deterministic error codes immediately.",
		Hint:      "Remove any infinite loops from the stub or test harness.",
		Example:   "t_i32 my_fn(void) { return -1; }",
	},
	"T-L0-ORACLE-COMPILE": {
		ID: "T-L0-ORACLE-COMPILE", Layer: "L0",
		Summary:   "Brownfield legacy_oracle sources failed to compile.",
		Rationale: "Brownfield characterization locks baseline behavior from the original legacy code.",
		Hint:      "Check legacy_oracle.dialect, sources, include_dirs, and cflags in tartarus.json.",
		Example:   "\"legacy_oracle\": {\"dialect\": \"gnu11\", \"sources\": [\"legacy/old.c\"]}",
	},
	"T-L0-ORACLE-FAIL": {
		ID: "T-L0-ORACLE-FAIL", Layer: "L0",
		Summary:   "Brownfield legacy_oracle test run failed or timed out.",
		Rationale: "Characterization tests must pass against the legacy oracle before locking T_DIFF traces.",
		Hint:      "Fix characterization tests so they pass on the legacy oracle.",
		Example:   "t_emit_u32(\"crc\", legacy_crc(buf, 4U));",
	},
	"T-L0-BASELINE-TEST-FAIL": {
		ID: "T-L0-BASELINE-TEST-FAIL", Layer: "L0",
		Summary:   "Brownfield baseline tests failed during contract locking.",
		Rationale: "In-place brownfield hardening requires a passing baseline before locking.",
		Hint:      "Ensure existing tests pass before running 'tartarus check --phase contract'.",
		Example:   "tartarus check ./brownfield_slice --phase contract --json",
	},
	"T-L0-AMEND-READ": {
		ID: "T-L0-AMEND-READ", Layer: "L0",
		Summary:   "Could not read an amended test file during 'tartarus amend'.",
		Rationale: "All test files listed in tartarus.json must be readable.",
		Hint:      "Verify all paths in tartarus.json 'tests' exist.",
		Example:   "\"tests\": [\"test_my_slice.c\"]",
	},
	"T-L0-AMEND-VACUOUS": {
		ID: "T-L0-AMEND-VACUOUS", Layer: "L0",
		Summary:   "Amended test file lacks T_ASSERT or non-zero failure return paths.",
		Rationale: "Zero-clobber amend checks that tests remain non-vacuous without wiping existing .c code.",
		Hint:      "Include real T_ASSERT(...) checks or non-zero failure return paths in the test file.",
		Example:   "T_ASSERT(fn(0U) == T_TRUE);",
	},
	"T-L0-AMEND-TIMEOUT": {
		ID: "T-L0-AMEND-TIMEOUT", Layer: "L0",
		Summary:   "Amended test binary timed out during 'tartarus amend'.",
		Rationale: "Tests must terminate within TestRunTimeout.",
		Hint:      "Ensure bounded execution in all test cases.",
		Example:   "for (i = 0U; i < 16U; ++i) { ... }",
	},
	"T-L0-INTERNAL": {
		ID: "T-L0-INTERNAL", Layer: "L0",
		Summary:   "Internal sandbox setup error during Layer 0 execution.",
		Rationale: "Temp directory creation inside the container failed.",
		Hint:      "Check container /tmp permissions and disk space.",
		Example:   "tartarus doctor --json",
	},

	// --- Layer 1: Static C89 / AST / PP / Hygiene / Quarantine / Compilers ---
	"T-FIX-LOCKED": {
		ID: "T-FIX-LOCKED", Layer: "Fix",
		Summary:   "tartarus fix refused a mechanical fix because its file is locked by the L0 contract.",
		Rationale: "The manifest, header, tests and formal harnesses are frozen by tartarus.lock; fix never edits them (D14), so it cannot silently change the contract an agent is held to.",
		Hint:      "Apply the change by hand through an explicit contract amendment (tartarus amend), or fix the finding in an unlocked source file.",
		Example:   "T-FIX-LOCKED: Refusing to apply fix provenance-stamp for T-L1-PROVENANCE-STAMP: lib.h is locked by the L0 contract.",
	},
	"T-L1-PROVENANCE-STAMP": {
		ID: "T-L1-PROVENANCE-STAMP", Layer: "L1",
		Summary:   "Line 1 of .h/.c file is missing the required @tartarus-file provenance stamp.",
		Rationale: "Embeds Tartarus version, schema, env, and memory contract directly in every source file.",
		Hint:      "Add line 1: /* @tartarus-file version=" + version.Number + " schema=1 env=<env> mem=<mem> */",
		Example:   "/* @tartarus-file version=" + version.Number + " schema=1 env=freestanding mem=no_alloc */",
	},
	"T-L1-LINE-LEN": {
		ID: "T-L1-LINE-LEN", Layer: "L1",
		Summary:   "Source line exceeds the 100-column limit.",
		Rationale: "Keeps C89 code readable for humans and diff tools without horizontal scrolling.",
		Hint:      "Wrap long declarations, expressions, or string literals to <= 100 columns.",
		Example:   "Bad:  /* 110-char line */\nGood: /* Split across two <=100-col lines */",
	},
	"T-L1-STACK-FRAME": {
		ID: "T-L1-STACK-FRAME", Layer: "L1",
		Summary:   "Function local stack variables exceed 2048 bytes in freestanding mode.",
		Rationale: "Prevents silent stack overflow on 16-bit DOS (8 KB stack) and embedded targets.",
		Hint:      "Move large local buffers to caller-owned arguments or static storage (in tests).",
		Example:   "Bad:  t_u8 buf[4096];\nGood: static t_u8 buf[4096]; /* in tests */",
	},
	"T-L1-SAFETY-COMMENT": {
		ID: "T-L1-SAFETY-COMMENT", Layer: "L1",
		Summary:   "Explicit pointer cast or pointer arithmetic lacks a nearby /* SAFETY: ... */ comment.",
		Rationale: "Forces explicit human-auditable justification for alignment, bounds, and aliasing invariants.",
		Hint:      "Prefer buf[idx] indexing, or add /* SAFETY: ... */ on the same line or within 2 lines above.",
		Example:   "/* SAFETY: buf is 4-byte aligned and len >= 4 checked above. */\np = (const t_u32 *)buf;",
	},
	"T-L1-PUBLIC-DOC": {
		ID: "T-L1-PUBLIC-DOC", Layer: "L1",
		Summary:   "Exported header function or typedef struct/enum lacks a /* ... */ contract comment immediately above it.",
		Rationale: "Public C89 headers must be self-documenting for humans and naive agents (zero tribal knowledge).",
		Hint:      "Add a C89 /* ... */ comment directly above the declaration describing behavior and return values.",
		Example:   "/* Initialize ring buffer with caller-owned storage. Returns 0 on success. */\nint rb_init(...);",
	},
	"T-L1-API-PREFIX": {
		ID: "T-L1-API-PREFIX", Layer: "L1",
		Summary:   "Greenfield exported function or enum constant lacks the <slice_name>_ / <SLICE_NAME>_ prefix.",
		Rationale: "Prevents symbol collisions when multiple Tartarus libraries are linked into one application.",
		Hint:      "Prefix exported functions with '<slice_name>_' and enum constants with '<SLICE_NAME>_'.",
		Example:   "Bad:  int init(void);\nGood: int my_slice_init(void);",
	},
	"T-L1-API-TESTED": {
		ID: "T-L1-API-TESTED", Layer: "L1",
		Summary:   "An exported header function is never called or referenced in slice tests.",
		Rationale: "Every public API entry point must be exercised by tests (no untested dead exports).",
		Hint:      "Add at least one test case calling this exported function in tests/*.c.",
		Example:   "T_ASSERT(my_slice_helper(0U) == T_TRUE);",
	},
	"T-L1-HEADER-POLYGLOT": {
		ID: "T-L1-HEADER-POLYGLOT", Layer: "L1",
		Summary:   "Header is missing #ifndef/#define/#endif guards, extern \"C\", or uses #pragma once.",
		Rationale: "Portable C89 headers must work in both ISO C89 and C++17 without compiler extensions.",
		Hint:      "Use #ifndef NAME_H / #define NAME_H / #ifdef __cplusplus extern \"C\" { #endif / #endif.",
		Example:   "#ifndef FOO_H\n#define FOO_H\n#ifdef __cplusplus\nextern \"C\" {\n#endif\n...\n#endif",
	},
	"T-L1-NO-FN-MACRO": {
		ID: "T-L1-NO-FN-MACRO", Layer: "L1",
		Summary:   "Forbidden function-like macro, #undef, #, or ## token-pasting detected.",
		Rationale: "Only T_ASSERT and T_STATIC_ASSERT are permitted; eliminates preprocessor metaprogramming hazards.",
		Hint:      "Replace function-like macros with typed static/public C89 functions.",
		Example:   "Bad:  #define MAX(a,b) ((a)>(b)?(a):(b))\nGood: static t_u32 max_u32(t_u32 a, t_u32 b) { ... }",
	},
	"T-L1-NO-BITFIELD-PACK": {
		ID: "T-L1-NO-BITFIELD-PACK", Layer: "L1",
		Summary:   "#pragma pack, __attribute__((packed)), or signed bit-field detected.",
		Rationale: "Packed structs cause unaligned word traps on SPARC LEON3 and implementation-defined layouts.",
		Hint:      "Order struct fields naturally and serialize/deserialize wire bytes explicitly.",
		Example:   "Bad:  #pragma pack(1)\nGood: t_u32 load_be32(const t_u8 *b);",
	},
	"T-L1-NO-SIGNAL": {
		ID: "T-L1-NO-SIGNAL", Layer: "L1",
		Summary:   "<signal.h>, signal(), or raise() used in a non-quarantine slice.",
		Rationale: "Asynchronous signal handlers introduce UB and nondeterminism.",
		Hint:      "Return explicit error status codes synchronously instead of using signals.",
		Example:   "Bad:  #include <signal.h>\nGood: return MY_ERR_ABORT;",
	},
	"T-L1-BANNED-LIBC": {
		ID: "T-L1-BANNED-LIBC", Layer: "L1",
		Summary:   "Unsafe or nondeterministic libc function (strcpy, sprintf, atoi, rand, system, etc.) called.",
		Rationale: "Prevents buffer overflows, UB on invalid strings, and non-deterministic execution.",
		Hint:      "Use bounded C89 alternatives with explicit length checks (e.g., strtol with errno/endptr).",
		Example:   "Bad:  atoi(s)\nGood: strtol(s, &endp, 10)",
	},
	"T-L1-NO-MALLOC": {
		ID: "T-L1-NO-MALLOC", Layer: "L1",
		Summary:   "Direct libc heap allocation (malloc/calloc/realloc/free/alloca) used.",
		Rationale: "no_alloc slices use caller-owned buffers; explicit_allocator slices inject an explicit allocator.",
		Hint:      "Pass caller-owned bounded buffers and capacity parameters.",
		Example:   "Bad:  p = malloc(64);\nGood: t_i32 fn(t_u8 *buf, t_u32 cap);",
	},
	"T-L1-NO-MEMCMP-STRUCT": {
		ID: "T-L1-NO-MEMCMP-STRUCT", Layer: "L1",
		Summary:   "memcmp() called on a struct/union pointer.",
		Rationale: "Struct padding bytes are uninitialized and cause false mismatches.",
		Hint:      "Compare struct fields explicitly field-by-field.",
		Example:   "return (a->x == b->x) && (a->y == b->y);",
	},
	"T-L1-CTYPE-CAST": {
		ID: "T-L1-CTYPE-CAST", Layer: "L1",
		Summary:   "Signed or raw 'char' passed to <ctype.h> function without (unsigned char) cast.",
		Rationale: "Negative char values trigger undefined behavior in <ctype.h>.",
		Hint:      "Cast argument to (unsigned char) before calling isdigit/isalpha/isspace/etc.",
		Example:   "Bad:  isdigit(c)\nGood: isdigit((unsigned char)c)",
	},
	"T-L1-FLOAT-EQ": {
		ID: "T-L1-FLOAT-EQ", Layer: "L1",
		Summary:   "Direct == or != comparison on floating-point values.",
		Rationale: "Floating-point rounding makes exact bit equality fragile across architectures.",
		Hint:      "Compare fabs(a - b) <= eps against an explicit tolerance.",
		Example:   "if (fabs(a - b) <= 1e-6) { ... }",
	},
	"T-L1-NO-TENTATIVE-DEF": {
		ID: "T-L1-NO-TENTATIVE-DEF", Layer: "L1",
		Summary:   "Tentative definition in .h or explicit extern declaration inside .c file.",
		Rationale: "Keeps linkage clean: extern declarations belong in .h headers, definitions in .c files.",
		Hint:      "Move extern declarations to the slice .h header and define objects once in .c.",
		Example:   "/* foo.h */ extern const t_u32 foo_table[4];",
	},
	"T-L1-PARAMS": {
		ID: "T-L1-PARAMS", Layer: "L1",
		Summary:   "Function has more than 6 parameters.",
		Rationale: "Keeps interfaces simple and compatible with register-passing ABIs.",
		Hint:      "Group related parameters into a validated struct.",
		Example:   "t_i32 fn(const my_opts_t *opts);",
	},
	"T-L1-PTR-DEPTH": {
		ID: "T-L1-PTR-DEPTH", Layer: "L1",
		Summary:   "Pointer indirection depth exceeds 2 levels (e.g., T ***).",
		Rationale: "Deep pointer chains obscure ownership and alias analysis.",
		Hint:      "Limit pointer depth to <= 2 or wrap handles in structs.",
		Example:   "Bad:  int ***p;\nGood: int **p;",
	},
	"T-L1-FNPTR-CONST": {
		ID: "T-L1-FNPTR-CONST", Layer: "L1",
		Summary:   "Function pointer parameter, variable, or field is not const-qualified.",
		Rationale: "Prevents mutable function-pointer hijacking and simplifies control-flow auditing.",
		Hint:      "Mark function pointers const: ret (* const cb)(...).",
		Example:   "void register_cb(void (* const cb)(void));",
	},
	"T-L1-FUNC-LEN": {
		ID: "T-L1-FUNC-LEN", Layer: "L1",
		Summary:   "Function exceeds 120 logical lines.",
		Rationale: "Small single-purpose functions are easier to audit, test, and verify formally.",
		Hint:      "Extract cohesive static helpers.",
		Example:   "Split a 150-line parser into validate() + parse_header() + parse_body().",
	},
	"T-L1-ASSERT-DENSITY": {
		ID: "T-L1-ASSERT-DENSITY", Layer: "L1",
		Summary:   "Function > 10 logical lines lacks a T_ASSERT(...) invariant check.",
		Rationale: "NASA JPL Rule 5: non-trivial functions must assert preconditions or postconditions.",
		Hint:      "Add a real defensive T_ASSERT(...) precondition or loop postcondition.",
		Example:   "T_ASSERT(buf != NULL);",
	},
	"T-L1-COMPLEXITY": {
		ID: "T-L1-COMPLEXITY", Layer: "L1",
		Summary:   "Function cyclomatic complexity exceeds 20.",
		Rationale: "High branching density multiplies test/CBMC paths exponentially.",
		Hint:      "Extract helpers or use a flat switch dispatch table.",
		Example:   "Move inner branch logic into a static helper function.",
	},
	"T-L1-GOTO-POLICY": {
		ID: "T-L1-GOTO-POLICY", Layer: "L1",
		Summary:   "Backward or non-cleanup goto detected.",
		Rationale: "Only early-return guards and forward-only 'goto cleanup;' resource teardown are allowed.",
		Hint:      "Use bounded loops for iteration, and name forward teardown labels 'cleanup*'.",
		Example:   "if (err) { goto cleanup; }\n...\ncleanup:\n  return rc;",
	},
	"T-L1-BOUNDED-LOOP": {
		ID: "T-L1-BOUNDED-LOOP", Layer: "L1",
		Summary:   "Unbounded, constant-true, or non-progressing loop detected.",
		Rationale: "NASA JPL Rule 2: every loop must have an explicit statically bounded termination condition.",
		Hint:      "Use an explicit counter/capacity upper bound modified on every iteration.",
		Example:   "Bad:  while (1) { ... }\nGood: for (i = 0U; i < max_iters; ++i) { ... }",
	},
	"T-L1-NO-RECURSION": {
		ID: "T-L1-NO-RECURSION", Layer: "L1",
		Summary:   "Direct or mutual recursion detected.",
		Rationale: "NASA JPL Rule 1: recursion risks unbounded stack growth on 16-bit DOS and embedded targets.",
		Hint:      "Rewrite using an explicit bounded loop and fixed-size stack array if needed.",
		Example:   "Replace recursive descent with an explicit iterative state/stack loop.",
	},
	"T-L1-PURE-GLOBALS": {
		ID: "T-L1-PURE-GLOBALS", Layer: "L1",
		Summary:   "Mutable global or static local variable used in 'pure' concurrency mode.",
		Rationale: "Pure slices must be reentrant and thread-safe without hidden mutable state.",
		Hint:      "Move state into a caller-owned context struct or mark read-only tables 'const'.",
		Example:   "Bad:  static t_u32 count = 0U;\nGood: static const t_u32 k_table[4] = { ... };",
	},
	"T-L1-CONCURRENT-LOCK": {
		ID: "T-L1-CONCURRENT-LOCK", Layer: "L1",
		Summary:   "Shared state accessed without holding t_mutex_lock(), imbalanced unlock, or lock-order cycle.",
		Rationale: "Enforces deterministic deadlock-free locking in 'concurrent' slices.",
		Hint:      "Acquire t_mutex_lock() before shared access, unlock on all paths, and keep global lock order consistent.",
		Example:   "t_mutex_lock(&g_mtx);\n/* access shared */\nt_mutex_unlock(&g_mtx);",
	},
	"T-L1-QUARANTINE-UNJUSTIFIED": {
		ID: "T-L1-QUARANTINE-UNJUSTIFIED", Layer: "L1",
		Summary:   "foreign_quarantine slice has no statically detected non-C89, OS, GNU, or C++ dependency.",
		Rationale: "Prevents using foreign_quarantine as an escape hatch for pure portable C89 code.",
		Hint:      "Change triage to 'tartarus_core' or 'extract_core' and verify across all 19 gates.",
		Example:   "\"triage\": \"tartarus_core\"",
	},
	"T-L1-QUARANTINE-LOC": {
		ID: "T-L1-QUARANTINE-LOC", Layer: "L1",
		Summary:   "foreign_quarantine thin shell exceeds logical LOC cap.",
		Rationale: "Quarantine adapters must stay minimal thin shims around unverified foreign boundaries.",
		Hint:      "Extract pure logic into a Tartarus C89 core slice and keep only minimal adapter glue here.",
		Example:   "Default cap: 150 logical LOC (hard ceiling 200).",
	},
	"T-L1-QUARANTINE-FUNC-LEN": {
		ID: "T-L1-QUARANTINE-FUNC-LEN", Layer: "L1",
		Summary:   "foreign_quarantine function exceeds thin-shell line limit.",
		Rationale: "Keeps foreign adapters small and auditable.",
		Hint:      "Move computational logic into a verified C89 slice.",
		Example:   "Default cap: 40 logical lines/fn (hard ceiling 60).",
	},
	"T-L1-QUARANTINE-COMPLEXITY": {
		ID: "T-L1-QUARANTINE-COMPLEXITY", Layer: "L1",
		Summary:   "foreign_quarantine function exceeds thin-shell cyclomatic complexity cap.",
		Rationale: "Complex branching belongs in the verified C89 core, not in quarantine glue.",
		Hint:      "Move branching logic into a Tartarus C89 core slice.",
		Example:   "Default cap: complexity <= 8 (hard ceiling 10).",
	},
	"T-GCC": {
		ID: "T-GCC", Layer: "L1",
		Summary:   "GCC strict ISO C89 diagnostic.",
		Rationale: "GCC -std=c89 -pedantic-errors -Wall -Wextra -Werror -fanalyzer enforces strict portability.",
		Hint:      "Fix the reported C89 syntax, conversion, or analyzer warning.",
		Example:   "Declare all locals at the top of the block before statements.",
	},
	"T-GCC-ERROR": {
		ID: "T-GCC-ERROR", Layer: "L1",
		Summary:   "GCC failed with an unparsed error.",
		Rationale: "GCC could not compile the slice under strict C89 flags.",
		Hint:      "Inspect the GCC error message and fix syntax/include paths.",
		Example:   "tartarus check ./my_slice --phase verify --fast",
	},
	"T-CLANG-ERROR": {
		ID: "T-CLANG-ERROR", Layer: "L1",
		Summary:   "Clang strict ISO C89 diagnostic.",
		Rationale: "Clang -std=c89 -pedantic-errors -Wall -Wextra -Werror catches mixed decls, conversion, and fallthrough.",
		Hint:      "Fix the reported Clang C89 warning or error.",
		Example:   "Use explicit (t_u32) casts and top-of-block declarations.",
	},
	"T-CLANG-TIDY": {
		ID: "T-CLANG-TIDY", Layer: "L1",
		Summary:   "Clang-Tidy bugprone/cert/readability diagnostic.",
		Rationale: "Enforces CERT C and bugprone safety checks.",
		Hint:      "Fix the reported Clang-Tidy finding at the cited file and line.",
		Example:   "Check parameter types, const correctness, and unreachable code.",
	},
	"T-CPPCHECK-TMP": {
		ID: "T-CPPCHECK-TMP", Layer: "L1",
		Summary:   "Failed to create temporary build dir for Cppcheck.",
		Rationale: "Cppcheck MISRA addon requires a writable build directory.",
		Hint:      "Verify container /tmp is writable.",
		Example:   "tartarus doctor --json",
	},
	"T-CPPCHECK-PARSE": {
		ID: "T-CPPCHECK-PARSE", Layer: "L1",
		Summary:   "Failed to parse Cppcheck XML v2 output.",
		Rationale: "Cppcheck must emit valid XML v2 diagnostics.",
		Hint:      "Check Cppcheck stderr output or run 'tartarus doctor'.",
		Example:   "tartarus doctor --json",
	},
	"T-CPPCHECK-ERROR": {
		ID: "T-CPPCHECK-ERROR", Layer: "L1",
		Summary:   "Cppcheck static analysis finding.",
		Rationale: "Cppcheck checks dataflow, null dereferences, variable scope, and portability.",
		Hint:      "Address the reported Cppcheck warning cleanly in the source.",
		Example:   "Move local declarations into the narrowest inner { } block.",
	},
	"T-CPPCHECK-variableScope": {
		ID: "T-CPPCHECK-variableScope", Layer: "L1",
		Summary:   "Local variable scope can be reduced to an inner block.",
		Rationale: "Narrowing variable scope prevents stale reuse and improves readability.",
		Hint:      "Declare the local variable at the top of the innermost { } block where it is used.",
		Example:   "Bad:  t_u32 tmp; if (ok) { tmp = 1U; }\nGood: if (ok) { t_u32 tmp = 1U; }",
	},
	"T-CPPCHECK-nullPointerRedundantCheck": {
		ID: "T-CPPCHECK-nullPointerRedundantCheck", Layer: "L1",
		Summary:   "Pointer was dereferenced before a NULL check, or a redundant NULL check follows dereference.",
		Rationale: "Dereferencing a pointer before checking for NULL is undefined behavior if NULL is passed.",
		Hint:      "Move the NULL check or T_ASSERT(ptr != NULL) BEFORE any dereference of ptr.",
		Example:   "Bad:  x = *p; if (p != NULL) ...\nGood: if (p == NULL) { return ERR; } x = *p;",
	},
	"T-MISRA-10.3": {
		ID: "T-MISRA-10.3", Layer: "L1",
		Summary:   "Implicit narrowing or signedness-changing assignment conversion.",
		Rationale: "Prevents silent truncation or sign-bit corruption across 16/32/64-bit targets.",
		Hint:      "Use an explicit cast matching the target type, e.g. (t_u32)0U instead of 0UL.",
		Example:   "Bad:  t_u32 x = 0UL;\nGood: t_u32 x = (t_u32)0U;",
	},
	"T-MISRA-10.4": {
		ID: "T-MISRA-10.4", Layer: "L1",
		Summary:   "Binary operator mixes mismatched essential types (e.g. signed vs unsigned).",
		Rationale: "Implicit usual arithmetic conversions can silently turn negative signed ints into huge unsigned values.",
		Hint:      "Cast or declare both operands with the exact same essential type before operating.",
		Example:   "Bad:  if (u32_val < 0)\nGood: if (u32_val == (t_u32)0U)",
	},
	"T-MISRA-10.8": {
		ID: "T-MISRA-10.8", Layer: "L1",
		Summary:   "Composite expression cast directly to a wider or different essential type.",
		Rationale: "Arithmetic overflows at the narrower width before the outer cast takes effect.",
		Hint:      "Compute the composite expression in a typed local variable before casting.",
		Example:   "Bad:  (t_i32)(a + b)\nGood: t_u32 sum = a + b; (void)sum;",
	},
	"T-MISRA-15.4": {
		ID: "T-MISRA-15.4", Layer: "L1",
		Summary:   "Loop contains more than one break or goto exit.",
		Rationale: "Multiple loop exits obscure loop invariants and termination proofs.",
		Hint:      "Fold exit conditions into the loop's while/for predicate or a single status variable.",
		Example:   "while ((i < n) && (err == 0)) { ... }",
	},
	"T-MISRA-15.7": {
		ID: "T-MISRA-15.7", Layer: "L1",
		Summary:   "if / else-if chain lacks a terminating else branch.",
		Rationale: "Forces explicit handling of unexpected states.",
		Hint:      "Add a trailing 'else { ... }' branch at the end of every if / else-if chain.",
		Example:   "if (a) { ... } else if (b) { ... } else { return ERR; }",
	},
	"T-MISRA-17.8": {
		ID: "T-MISRA-17.8", Layer: "L1",
		Summary:   "Function parameter variable is modified directly inside the function body.",
		Rationale: "Preserves original input values for debugging, assertions, and readability.",
		Hint:      "Copy the parameter into a local variable and mutate the local instead.",
		Example:   "t_u32 cur = offset; /* mutate cur, not offset */",
	},
	"T-LINT-PARSE": {
		ID: "T-LINT-PARSE", Layer: "L1",
		Summary:   "Failed to parse JSON output from tartarus-lint.",
		Rationale: "tartarus-lint emits structured JSON diagnostics.",
		Hint:      "Check tartarus-lint stderr or run 'tartarus doctor'.",
		Example:   "tartarus doctor --json",
	},
	"T-LINT-ERROR": {
		ID: "T-LINT-ERROR", Layer: "L1",
		Summary:   "tartarus-lint exited non-zero without diagnostic output.",
		Rationale: "Indicates an unexpected Clang LibTooling driver or flag error.",
		Hint:      "Inspect the stderr message and verify include paths in tartarus.json.",
		Example:   "tartarus check ./my_slice --phase verify --fast",
	},

	// --- Layer 2: Open Watcom 16/32-bit DOS + FreeDOS ---
	"T-L2-SETUP": {
		ID: "T-L2-SETUP", Layer: "L2",
		Summary:   "Failed to create temporary DOS build directory.",
		Rationale: "Layer 2 compiles and boots FreeDOS in a temp directory.",
		Hint:      "Verify container /tmp is writable.",
		Example:   "tartarus doctor --json",
	},
	"T-L2-DOS-COMPILE": {
		ID: "T-L2-DOS-COMPILE", Layer: "L2",
		Summary:   "Open Watcom (wcc/wcc386) failed to compile the slice for DOS.",
		Rationale: "Catches 16-bit int vs 32-bit long assumptions, missing UL suffixes, and C89 violations.",
		Hint:      "Use t_u32/t_i32 and UL suffixes for constants > 65535; check Open Watcom compiler errors.",
		Example:   "Bad:  t_u32 mask = 0xFFFFFFFFU;\nGood: t_u32 mask = (t_u32)0xFFFFFFFFUL;",
	},
	"T-L2-DOS-LINK": {
		ID: "T-L2-DOS-LINK", Layer: "L2",
		Summary:   "Open Watcom wlink failed to link DOS executable.",
		Rationale: "Verifies symbol resolution and segment layout for DOS.",
		Hint:      "Ensure all referenced symbols are defined in slice sources or declared deps.",
		Example:   "tartarus check ./my_slice --phase verify",
	},
	"T-L2-FLOPPY": {
		ID: "T-L2-FLOPPY", Layer: "L2",
		Summary:   "Failed to prepare FreeDOS boot floppy image.",
		Rationale: "Layer 2 boots a real FreeDOS 1.4 floppy image in QEMU.",
		Hint:      "Verify /opt/tartarus/dos/freedos-boot.img exists in the container ('tartarus doctor').",
		Example:   "tartarus doctor --json",
	},
	"T-L2-IMAGE": {
		ID: "T-L2-IMAGE", Layer: "L2",
		Summary:   "Failed to inject TEST.EXE onto the FreeDOS floppy image via mtools.",
		Rationale: "Copies the compiled DOS binary into the FreeDOS boot image.",
		Hint:      "Ensure mcopy is installed and executable size fits on the 1.44 MB floppy.",
		Example:   "tartarus doctor --json",
	},
	"T-L2-DOS-TIMEOUT": {
		ID: "T-L2-DOS-TIMEOUT", Layer: "L2",
		Summary:   "FreeDOS QEMU execution timed out.",
		Rationale: "Usually caused by an infinite loop or 16-bit DOS stack overflow.",
		Hint:      "Reduce local stack frame sizes (<= 2048 B) and verify loop bounds.",
		Example:   "Move large test buffers from local stack to static storage.",
	},
	"T-L2-DOS-ASSERT": {
		ID: "T-L2-DOS-ASSERT", Layer: "L2",
		Summary:   "T_ASSERT failed at runtime inside FreeDOS.",
		Rationale: "A test or precondition assertion triggered on 16/32-bit DOS.",
		Hint:      "Check 16-bit int overflow, UL constant suffixes, and pointer/size assumptions.",
		Example:   "Use (t_u32) casts before shifting >= 16 bits.",
	},
	"T-L2-DOS-CANARY": {
		ID: "T-L2-DOS-CANARY", Layer: "L2",
		Summary:   "JPL Rule 10 memory canary corruption detected on DOS exit.",
		Rationale: "Indicates an out-of-bounds write corrupted the guarded scratch canary.",
		Hint:      "Audit array indexing and buffer bounds; run ASan/UBSan to pinpoint the OOB write.",
		Example:   "tartarus check ./my_slice --phase verify",
	},
	"T-L2-DOS-CRASH": {
		ID: "T-L2-DOS-CRASH", Layer: "L2",
		Summary:   "DOS test binary crashed before emitting T_DOS_EXIT.",
		Rationale: "Often indicates 16-bit stack overflow or null pointer dereference in real mode.",
		Hint:      "Check local array sizes in tests and production functions; keep stack frames <= 2048 B.",
		Example:   "static t_u8 big_test_buf[4096];",
	},
	"T-L2-DOS-RUNTIME": {
		ID: "T-L2-DOS-RUNTIME", Layer: "L2",
		Summary:   "DOS test binary exited with a non-zero exit code.",
		Rationale: "A test case returned failure under 16/32-bit DOS.",
		Hint:      "Inspect the failing test case for 16-bit integer width or signedness differences.",
		Example:   "Use t_u32 / t_i32 instead of raw int for values > 32767.",
	},

	// --- Layer 3: 32-bit Big-Endian SPARC (LEON3 + qemu-sparc32plus) ---
	"T-L3-SETUP": {
		ID: "T-L3-SETUP", Layer: "L3",
		Summary:   "Failed to create temporary SPARC build directory.",
		Rationale: "Layer 3 compiles and boots SPARC binaries in a temp directory.",
		Hint:      "Verify container /tmp is writable.",
		Example:   "tartarus doctor --json",
	},
	"T-L3-SPARC-ASM": {
		ID: "T-L3-SPARC-ASM", Layer: "L3",
		Summary:   "Failed to assemble LEON3 crt0.S startup/trap table.",
		Rationale: "Bare-metal LEON3 requires assembling crt0.S for SPARC V8.",
		Hint:      "Run 'tartarus doctor' to verify sparc64-linux-gnu-gcc.",
		Example:   "tartarus doctor --json",
	},
	"T-L3-SPARC-COMPILE": {
		ID: "T-L3-SPARC-COMPILE", Layer: "L3",
		Summary:   "SPARC V8 cross-compiler failed to build the slice.",
		Rationale: "Enforces strict C89 and alignment safety on 32-bit big-endian SPARC.",
		Hint:      "Fix the reported SPARC compiler error or warning.",
		Example:   "Avoid unaligned pointer casts; read multi-byte integers byte-by-byte.",
	},
	"T-L3-SPARC-TIMEOUT": {
		ID: "T-L3-SPARC-TIMEOUT", Layer: "L3",
		Summary:   "SPARC QEMU execution timed out.",
		Rationale: "Indicates an infinite loop or hang on SPARC.",
		Hint:      "Check loop bounds and test termination.",
		Example:   "Ensure all loops have bounded iteration counts.",
	},
	"T-L3-SPARC-TRAP": {
		ID: "T-L3-SPARC-TRAP", Layer: "L3",
		Summary:   "Bare-metal LEON3 hardware trap fired (e.g., UNALIGNED_ACCESS).",
		Rationale: "SPARC V8 traps fatally on unaligned 16/32-bit memory accesses or illegal instructions.",
		Hint:      "Never cast unaligned t_u8* buffers to t_u32*; assemble words byte-by-byte.",
		Example:   "Bad:  *(const t_u32 *)p\nGood: ((t_u32)p[0] << 24U) | ...",
	},
	"T-L3-SPARC-ASSERT": {
		ID: "T-L3-SPARC-ASSERT", Layer: "L3",
		Summary:   "T_ASSERT failed at runtime on big-endian 32-bit SPARC.",
		Rationale: "Catches endianness bugs or alignment assumptions on big-endian hardware.",
		Hint:      "Audit byte-order / endianness logic; avoid host-endian casts.",
		Example:   "Use explicit shifts instead of casting byte arrays to t_u32.",
	},
	"T-L3-SPARC-BOOT": {
		ID: "T-L3-SPARC-BOOT", Layer: "L3",
		Summary:   "LEON3 QEMU kernel crashed before emitting T_LEON3_EXIT.",
		Rationale: "Indicates a fatal boot/stack/trap failure on bare-metal LEON3.",
		Hint:      "Check stack usage and pointer validity.",
		Example:   "tartarus doctor --json",
	},
	"T-L3-SPARC-RUNTIME": {
		ID: "T-L3-SPARC-RUNTIME", Layer: "L3",
		Summary:   "SPARC test binary exited with a non-zero exit code.",
		Rationale: "A test case failed on big-endian 32-bit SPARC.",
		Hint:      "Check endianness and 32-bit word assumptions.",
		Example:   "Use t_emit_u32() to compare values across Linux and SPARC.",
	},

	// --- Layer 4: Linux Compilers, Sanitizers, musl, Win LLP64, Diff-Exec, Coverage ---
	"T-L4-SETUP": {
		ID: "T-L4-SETUP", Layer: "L4",
		Summary:   "Failed to create temporary Layer 4 build directory.",
		Rationale: "Layer 4 compiles and runs multiple Linux/Windows targets in parallel.",
		Hint:      "Verify container /tmp is writable.",
		Example:   "tartarus doctor --json",
	},
	"T-L4-GCC-O0": {
		ID: "T-L4-GCC-O0", Layer: "L4",
		Summary:   "GCC -O0 compile or test execution failed.",
		Rationale: "Verifies unoptimized strict C89 behavior.",
		Hint:      "Fix the reported GCC error or failing test assertion.",
		Example:   "tartarus check ./my_slice --phase verify",
	},
	"T-L4-GCC-O2": {
		ID: "T-L4-GCC-O2", Layer: "L4",
		Summary:   "GCC -O2 -fstrict-aliasing compile or test execution failed.",
		Rationale: "Catches strict-aliasing UB and optimization-sensitive bugs.",
		Hint:      "Avoid type-punning pointer casts; use byte reads or memcpy.",
		Example:   "Bad:  *(t_u32 *)u8_ptr\nGood: memcpy(&v, u8_ptr, sizeof(v));",
	},
	"T-L4-CLANG-O0": {
		ID: "T-L4-CLANG-O0", Layer: "L4",
		Summary:   "Clang -O0 compile or test execution failed.",
		Rationale: "Verifies unoptimized strict C89 behavior under Clang 20.",
		Hint:      "Fix the reported Clang error or failing test assertion.",
		Example:   "tartarus check ./my_slice --phase verify",
	},
	"T-L4-CLANG-O2": {
		ID: "T-L4-CLANG-O2", Layer: "L4",
		Summary:   "Clang -O2 -fstrict-aliasing compile or test execution failed.",
		Rationale: "Catches strict-aliasing and optimizer UB under Clang 20.",
		Hint:      "Eliminate UB and strict-aliasing violations.",
		Example:   "tartarus check ./my_slice --phase verify",
	},
	"T-L4-ASAN-UBSAN": {
		ID: "T-L4-ASAN-UBSAN", Layer: "L4",
		Summary:   "AddressSanitizer, LeakSanitizer, UBSan, or unsigned-integer-overflow tripped.",
		Rationale: "Catches memory safety bugs, leaks, signed/unsigned overflow, and shift UB.",
		Hint:      "For intentional mod-2^32 wraparound or bit rotation, use t_wrap_add_u32 / t_wrap_sub_u32 / t_wrap_mul_u32 / t_rotl_u32 / t_rotr_u32 from tartarus.h.",
		Example:   "Bad:  a + b; /* wraps */\nGood: t_wrap_add_u32(a, b);",
	},
	"T-L4-MSAN": {
		ID: "T-L4-MSAN", Layer: "L4",
		Summary:   "MemorySanitizer detected a read of uninitialized memory.",
		Rationale: "Reading uninitialized stack/heap memory is undefined behavior.",
		Hint:      "Deterministically initialize every local variable, struct, and array before reading.",
		Example:   "t_my_ctx_t ctx; t_secure_zero(&ctx, sizeof(ctx));",
	},
	"T-L4-TYSAN": {
		ID: "T-L4-TYSAN", Layer: "L4",
		Summary:   "TypeSanitizer detected a strict-aliasing violation.",
		Rationale: "Accessing an object through an incompatible lvalue type is UB in C89.",
		Hint:      "Use unsigned char / t_u8 byte accesses or memcpy instead of punning pointers.",
		Example:   "Bad:  *((t_u32 *)u8_buf)\nGood: ((t_u32)u8_buf[0] << 24U) | ...",
	},
	"T-L4-MUSL": {
		ID: "T-L4-MUSL", Layer: "L4",
		Summary:   "musl-gcc strict C89 compile or test execution failed.",
		Rationale: "Verifies zero glibc-specific assumptions.",
		Hint:      "Remove any glibc-only headers or extensions and fix test failures.",
		Example:   "Use pure C89 headers (<stddef.h>, <limits.h>, <string.h>).",
	},
	"T-L4-TSAN": {
		ID: "T-L4-TSAN", Layer: "L4",
		Summary:   "ThreadSanitizer detected a data race or lock order violation.",
		Rationale: "Concurrent slices must be 100% free of data races.",
		Hint:      "Protect all shared state accesses with t_mutex_lock / t_mutex_unlock.",
		Example:   "t_mutex_lock(&mtx); g_val++; t_mutex_unlock(&mtx);",
	},
	"T-L4-WIN-LLP64": {
		ID: "T-L4-WIN-LLP64", Layer: "L4",
		Summary:   "Windows LLP64 (mingw-w64 / clang-msvc / clang-cl UCRT) check failed.",
		Rationale: "On Windows x64, sizeof(long)==4 while sizeof(void*)==8; catches LLP64 truncation and MSVC issues.",
		Hint:      "Never cast pointers to long, and fix any MSVC/mingw-w64 conversion warnings.",
		Example:   "Bad:  (long)ptr\nGood: keep pointers as typed pointers or size_t",
	},
	"T-L4-TIMEOUT": {
		ID: "T-L4-TIMEOUT", Layer: "L4",
		Summary:   "Layer 4 test binary timed out after TestRunTimeout.",
		Rationale: "Tests must complete quickly and deterministically.",
		Hint:      "Reduce test iteration count or fix non-terminating loops.",
		Example:   "Keep unit tests bounded and fast.",
	},
	"T-L4-DIFF-DIVERGENCE": {
		ID: "T-L4-DIFF-DIVERGENCE", Layer: "L4",
		Summary:   "Cross-architecture Differential Execution trace or exit code diverged.",
		Rationale: "Verified C89 slices must produce identical T_DIFF outputs across Linux, DOS, SPARC, and legacy oracles.",
		Hint:      "Eliminate host-endian, 16-bit vs 32-bit int width, or uninitialized-byte differences.",
		Example:   "Use t_u32 / t_i32 and explicit byte-order shifts.",
	},
	"T-L4-COVERAGE-COMPILE": {
		ID: "T-L4-COVERAGE-COMPILE", Layer: "L4",
		Summary:   "Failed to compile slice with clang-20 coverage instrumentation.",
		Rationale: "L4-coverage compiles with -fprofile-instr-generate -fcoverage-mapping.",
		Hint:      "Fix the reported Clang compile error.",
		Example:   "tartarus check ./my_slice --phase verify",
	},
	"T-L4-COVERAGE-RUN": {
		ID: "T-L4-COVERAGE-RUN", Layer: "L4",
		Summary:   "Coverage-instrumented test binary exited non-zero.",
		Rationale: "All unit tests must pass to record valid coverage profiles.",
		Hint:      "Fix failing test assertions.",
		Example:   "tartarus check ./my_slice --phase verify",
	},
	"T-L4-COVERAGE-PROFDATA": {
		ID: "T-L4-COVERAGE-PROFDATA", Layer: "L4",
		Summary:   "llvm-profdata-20 failed to merge .profraw coverage profile.",
		Rationale: "Corrupt or missing profraw data prevents coverage measurement.",
		Hint:      "Ensure tests return cleanly from main() without calling _exit().",
		Example:   "Return 0 from main() in tests/*.c.",
	},
	"T-L4-COVERAGE-EXPORT": {
		ID: "T-L4-COVERAGE-EXPORT", Layer: "L4",
		Summary:   "llvm-cov-20 failed to export coverage summary.",
		Rationale: "Requires valid merged profdata and debug info.",
		Hint:      "Run 'tartarus doctor' to verify llvm-cov-20.",
		Example:   "tartarus doctor --json",
	},
	"T-L4-COVERAGE-PARSE": {
		ID: "T-L4-COVERAGE-PARSE", Layer: "L4",
		Summary:   "Failed to parse JSON output from llvm-cov-20.",
		Rationale: "L4-coverage expects llvm-cov export JSON format.",
		Hint:      "Verify llvm-cov-20 version in the container via 'tartarus doctor'.",
		Example:   "tartarus doctor --json",
	},
	"T-L4-COVERAGE-EMPTY": {
		ID: "T-L4-COVERAGE-EMPTY", Layer: "L4",
		Summary:   "llvm-cov reported zero functions or executable lines for slice production sources.",
		Rationale: "Every slice must have real compiled production functions exercised by tests.",
		Hint:      "Ensure tartarus.json 'sources' lists real .c files called by tests.",
		Example:   "\"sources\": [\"my_slice.c\"]",
	},
	"T-L4-COVERAGE-FN": {
		ID: "T-L4-COVERAGE-FN", Layer: "L4",
		Summary:   "Production function coverage is below the required 100.0%.",
		Rationale: "Untested functions (including internal static helpers) harbor silent bugs.",
		Hint:      "Add test cases in tests/*.c exercising every uncovered function listed in the diagnostic.",
		Example:   "Add tests for error branches and helper paths until 100% of functions are hit.",
	},
	"T-L4-COVERAGE-LINE": {
		ID: "T-L4-COVERAGE-LINE", Layer: "L4",
		Summary:   "Production line coverage is below the required 85.0%.",
		Rationale: "High line coverage ensures error paths, edge cases, and branches are tested.",
		Hint:      "Add tests covering invalid arguments, boundary sizes, and error returns until >= 85.0%.",
		Example:   "Test NULL pointers, zero lengths, capacity limits, and overflow paths.",
	},

	// --- Layer 5: CBMC Formal Verification ---
	"T-L5-SETUP": {
		ID: "T-L5-SETUP", Layer: "L5",
		Summary:   "Failed to create temporary directory for CBMC.",
		Rationale: "CBMC runs inside a temp directory.",
		Hint:      "Verify container /tmp is writable.",
		Example:   "tartarus doctor --json",
	},
	"T-L5-CBMC": {
		ID: "T-L5-CBMC", Layer: "L5",
		Summary:   "CBMC formal verification found an assertion, bounds, pointer, or overflow counterexample.",
		Rationale: "Proves absence of UB, OOB, null deref, and invariant violations across all symbolic inputs.",
		Hint:      "Inspect the failing CBMC property/line; tighten defensive checks or adjust cbmc_unwind if unwinding assertions failed.",
		Example:   "if (len > MAX_CAP) { return ERR_ARG; }",
	},
	"T-L5-CBMC-TIMEOUT": {
		ID: "T-L5-CBMC-TIMEOUT", Layer: "L5",
		Summary:   "CBMC symbolic execution timed out after FormalTimeout (30s).",
		Rationale: "Symbolic loop-driving lengths or 3-level nested loops cause Symex/SAT explosion.",
		Hint:      "Keep loop-driving lengths concrete in formal_*.c (e.g. buf[8]), avoid 3-level nested loops, and use compositional harnesses for multi-dep slices.",
		Example:   "Bad:  t_u32 len = t_nondet_u32(); while (i < len) ...\nGood: t_u8 buf[8]; /* nondet bytes, concrete len=8 */",
	},

	// --- Doctor / Cleanup / Ratchet / Export ---
	"T-DOCTOR-SANDBOX": {
		ID: "T-DOCTOR-SANDBOX", Layer: "Doctor",
		Summary:   "Docker sandbox failed while running 'tartarus doctor'.",
		Rationale: "Doctor verifies all toolchains inside the tartarus:dev container.",
		Hint:      "Ensure the Docker daemon is running. Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:   "TARTARUS_IMAGE=tartarus:dev make image && tartarus doctor",
	},
	"T-DOCTOR-TOOL": {
		ID: "T-DOCTOR-TOOL", Layer: "Doctor",
		Summary:   "Required toolchain binary failed its version/help check.",
		Rationale: "All compilers, emulators, and analyzers must be present in tartarus:dev.",
		Hint:      "Re-run the command. Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:   "TARTARUS_IMAGE=tartarus:dev make image",
	},
	"T-DOCTOR-TMP": {
		ID: "T-DOCTOR-TMP", Layer: "Doctor",
		Summary:   "Failed to create temporary probe directory in doctor.",
		Rationale: "Doctor runs live probes in /tmp.",
		Hint:      "Verify container /tmp permissions.",
		Example:   "tartarus doctor --json",
	},
	"T-DOCTOR-MISRA": {
		ID: "T-DOCTOR-MISRA", Layer: "Doctor",
		Summary:   "Cppcheck MISRA addon probe failed.",
		Rationale: "Layer 1 relies on Cppcheck --addon=misra.",
		Hint:      "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:   "TARTARUS_IMAGE=tartarus:dev make image",
	},
	"T-DOCTOR-SANITIZER-COMPILE": {
		ID: "T-DOCTOR-SANITIZER-COMPILE", Layer: "Doctor",
		Summary:   "Live sanitizer probe failed to compile.",
		Rationale: "Clang 20 sanitizer runtimes must be installed.",
		Hint:      "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:   "TARTARUS_IMAGE=tartarus:dev make image",
	},
	"T-DOCTOR-SANITIZER-RUNTIME": {
		ID: "T-DOCTOR-SANITIZER-RUNTIME", Layer: "Doctor",
		Summary:   "Live sanitizer probe did not catch the injected fault.",
		Rationale: "Confirms ASan/LSan/MSan/TySan/TSan actively catch bugs on this host kernel.",
		Hint:      "Check Docker security flags (--cap-add=SYS_PTRACE) and kernel ASLR/ptrace settings.",
		Example:   "tartarus doctor --json",
	},
	"T-DOCTOR-DOS-BUILD": {
		ID: "T-DOCTOR-DOS-BUILD", Layer: "Doctor",
		Summary:   "Open Watcom 16-bit DOS doctor probe failed to compile/link.",
		Rationale: "Validates Open Watcom installation in /opt/watcom.",
		Hint:      "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:   "TARTARUS_IMAGE=tartarus:dev make image",
	},
	"T-DOCTOR-DOS-IMG": {
		ID: "T-DOCTOR-DOS-IMG", Layer: "Doctor",
		Summary:   "FreeDOS boot image missing in container.",
		Rationale: "Layer 2 boots /opt/tartarus/dos/freedos-boot.img.",
		Hint:      "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:   "TARTARUS_IMAGE=tartarus:dev make image",
	},
	"T-DOCTOR-DOS-RUN": {
		ID: "T-DOCTOR-DOS-RUN", Layer: "Doctor",
		Summary:   "FreeDOS QEMU probe failed to emit expected T_DIFF/exit.",
		Rationale: "Validates headless FreeDOS COM1 serial output.",
		Hint:      "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:   "TARTARUS_IMAGE=tartarus:dev make image",
	},
	"T-DOCTOR-LEON3-ASM": {
		ID: "T-DOCTOR-LEON3-ASM", Layer: "Doctor",
		Summary:   "LEON3 crt0.S assembly probe failed.",
		Rationale: "Validates SPARC V8 assembler.",
		Hint:      "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:   "TARTARUS_IMAGE=tartarus:dev make image",
	},
	"T-DOCTOR-LEON3-BUILD": {
		ID: "T-DOCTOR-LEON3-BUILD", Layer: "Doctor",
		Summary:   "LEON3 unaligned-trap probe failed to compile/link.",
		Rationale: "Validates bare-metal SPARC toolchain and linker script.",
		Hint:      "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:   "TARTARUS_IMAGE=tartarus:dev make image",
	},
	"T-DOCTOR-LEON3-TRAP": {
		ID: "T-DOCTOR-LEON3-TRAP", Layer: "Doctor",
		Summary:   "LEON3 QEMU probe did not catch the injected UNALIGNED_ACCESS trap.",
		Rationale: "Confirms SPARC V8 hardware alignment traps are active.",
		Hint:      "Check arch/leon3/crt0.S. Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:   "TARTARUS_IMAGE=tartarus:dev make image",
	},
	"T-DOCTOR-SPARC32-BUILD": {
		ID: "T-DOCTOR-SPARC32-BUILD", Layer: "Doctor",
		Summary:   "32-bit SPARC user-mode probe failed to compile.",
		Rationale: "Validates 32-bit SPARC glibc cross-compilation.",
		Hint:      "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:   "TARTARUS_IMAGE=tartarus:dev make image",
	},
	"T-DOCTOR-SPARC32-RUN": {
		ID: "T-DOCTOR-SPARC32-RUN", Layer: "Doctor",
		Summary:   "qemu-sparc32plus user-mode probe failed.",
		Rationale: "Validates 32-bit big-endian SPARC execution.",
		Hint:      "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:   "TARTARUS_IMAGE=tartarus:dev make image",
	},
	"T-DOCTOR-CBMC": {
		ID: "T-DOCTOR-CBMC", Layer: "Doctor",
		Summary:   "CBMC live probe did not detect injected symbolic T_ASSERT failure.",
		Rationale: "Confirms CBMC __CPROVER_assert integration works.",
		Hint:      "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:   "TARTARUS_IMAGE=tartarus:dev make image",
	},
	"T-DOCTOR-CSCAN": {
		ID: "T-DOCTOR-CSCAN", Layer: "Doctor",
		Summary:   "tartarus-cscan compat wrapper probe failed.",
		Rationale: "Confirms /usr/local/bin/tartarus-cscan classifies foreign headers.",
		Hint:      "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:   "TARTARUS_IMAGE=tartarus:dev make image",
	},
	"T-DOCTOR-CORE": {
		ID: "T-DOCTOR-CORE", Layer: "Doctor",
		Summary:   "Unified C89 tartarus-core binary probe failed.",
		Rationale: "Confirms cscan, sha256, diff, and lock-verify inside /usr/local/bin/tartarus-core.",
		Hint:      "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:   "TARTARUS_IMAGE=tartarus:dev make image",
	},
	"T-DOCTOR-MSVC": {
		ID: "T-DOCTOR-MSVC", Layer: "Doctor",
		Summary:   "Optional host MSVC UCRT probe failed under clang-cl.",
		Rationale: "Checks ~/.cache/tartarus/msvc-sdk when configured.",
		Hint:      "Re-run 'tartarus setup-msvc --accept-ms-eula' if SDK cache is incomplete.",
		Example:   "tartarus setup-msvc --accept-ms-eula",
	},
	"T-IMAGE-OVER-BUDGET": {
		ID: "T-IMAGE-OVER-BUDGET", Layer: "Doctor",
		Summary:   "The image is larger than its budget: the 4.5 GB cap (plus the Wine lane's measured allowance) or the previous release's size plus recorded additions.",
		Rationale: "Image size is paid on every pull and CI run. Q12 caps v0.4.0 at 4.5 GB and makes size shrink-only between releases except for measured, justified additions (Axiom 8).",
		Hint:      "record a measured, justified addition in docker/image-budget.json or remove content",
		Example:   "{\"cap_bytes\": 4500000000, \"release_bytes\": 3519517397, \"additions\": [{\"checkpoint\": \"12.8\", \"bytes\": 400000000, \"reason\": \"Wine\"}], \"wine_allowance_bytes\": 400000000}",
	},
	"T-IMAGE-BUDGET-FILE": {
		ID: "T-IMAGE-BUDGET-FILE", Layer: "Doctor",
		Summary:   "The image budget file (default docker/image-budget.json) is missing or is not valid JSON.",
		Rationale: "The image report enforces cap_bytes, release_bytes, additions and wine_allowance_bytes from this file and never guesses a budget.",
		Hint:      "Run from the repo root or pass --budget-file <path>, and check the file parses as JSON.",
		Example:   "tartarus doctor --image tartarus:dev --image-report --budget-file docker/image-budget.json --json",
	},
	"T-IMAGE-PULL": {
		ID: "T-IMAGE-PULL", Layer: "Docker",
		Summary:   "The Tartarus sandbox image is missing locally and could not be pulled.",
		Rationale: "The CLI pulls the digest-pinned GHCR image on first use so users never build it (Q36); without it no gate can run.",
		Hint:      "Start the Docker daemon and get online (the ghcr.io package must be public, or run 'docker login ghcr.io'); for a local build run 'TARTARUS_IMAGE=tartarus:dev make image'.",
		Example:   "TARTARUS_IMAGE=tartarus:dev make image && TARTARUS_IMAGE=tartarus:dev tartarus doctor",
	},
	"T-DOCKER-CLEANUP": {
		ID: "T-DOCKER-CLEANUP", Layer: "Docker",
		Summary:   "Failed to list or remove orphaned tartarus.ephemeral=true containers.",
		Rationale: "Host safety relies on cleaning up any stray sandbox containers.",
		Hint:      "Ensure dockerd is reachable and run 'docker ps -a --filter label=tartarus.ephemeral=true'.",
		Example:   "tartarus cleanup --json",
	},
	"T-RATCHET-INVALID": {
		ID: "T-RATCHET-INVALID", Layer: "Ratchet",
		Summary:   ".tartarus-ratchet.json is malformed or unreadable.",
		Rationale: "Brownfield ratchet baselines must be valid JSON.",
		Hint:      "Restore .tartarus-ratchet.json or re-initialize after fixing debt below the recorded floor.",
		Example:   "tartarus ratchet status ./my_slice",
	},
	"T-RATCHET-INFLATE-FORBIDDEN": {
		ID: "T-RATCHET-INFLATE-FORBIDDEN", Layer: "Ratchet",
		Summary:   "Ratchet baseline debt exceeds the monotonic floor in .tartarus-state.json.",
		Rationale: "Ratchets are shrink-only; delete-and-reinit debt inflation is blocked.",
		Hint:      "Fix excess L1 debt below the historical floor before continuing.",
		Example:   "tartarus check ./my_slice --phase verify --fast",
	},
	"T-RATCHET-GREENFIELD-FORBIDDEN": {
		ID: "T-RATCHET-GREENFIELD-FORBIDDEN", Layer: "Ratchet",
		Summary:   "Ratchet commands apply only to brownfield slices.",
		Rationale: "Greenfield slices must pass 100% of Layer 1 checks with zero debt.",
		Hint:      "Fix all Layer 1 diagnostics directly in greenfield mode.",
		Example:   "tartarus check ./my_slice --phase verify --fast",
	},
	"T-RATCHET-MISSING": {
		ID: "T-RATCHET-MISSING", Layer: "Ratchet",
		Summary:   ".tartarus-ratchet.json does not exist yet.",
		Rationale: "Run 'tartarus ratchet init <dir>' to record an initial brownfield L1 baseline.",
		Hint:      "Initialize the ratchet baseline with 'tartarus ratchet init <dir>'.",
		Example:   "tartarus ratchet init ./brownfield_slice",
	},
	"T-RATCHET-ALREADY-EXISTS": {
		ID: "T-RATCHET-ALREADY-EXISTS", Layer: "Ratchet",
		Summary:   ".tartarus-ratchet.json already exists; re-initializing is forbidden.",
		Rationale: "Prevents resetting a shrunk baseline back up.",
		Hint:      "Run 'tartarus ratchet status <dir>' or fix remaining L1 debt.",
		Example:   "tartarus ratchet status ./brownfield_slice",
	},
	"T-RATCHET-WRITE": {
		ID: "T-RATCHET-WRITE", Layer: "Ratchet",
		Summary:   "Failed to write .tartarus-ratchet.json.",
		Rationale: "Persists the shrink-only L1 debt baseline.",
		Hint:      "Check directory permissions.",
		Example:   "tartarus ratchet init ./brownfield_slice",
	},
	"T-RATCHET-UNSAFE-BASELINE": {
		ID: "T-RATCHET-UNSAFE-BASELINE", Layer: "Ratchet",
		Summary:   "Non-ratchetable compiler, sanitizer, DOS, SPARC, diff, or CBMC failure cannot be baselined.",
		Rationale: "Hard safety floor: only L1-tartarus-lint, L1-cppcheck-misra, and L1-clang-tidy debt may be ratcheted.",
		Hint:      "Fix all compiler, sanitizer, and hardware/formal failures before initializing a ratchet.",
		Example:   "tartarus check ./brownfield_slice --phase verify",
	},
	"T-RATCHET-HARD-FLOOR": {
		ID: "T-RATCHET-HARD-FLOOR", Layer: "Ratchet",
		Summary:   "A hard-floor gate (compiler, sanitizer, DOS, SPARC, diff, coverage, or CBMC) failed.",
		Rationale: "Safety-critical gates are never suppressed by a brownfield ratchet.",
		Hint:      "Fix the non-ratchetable failure immediately.",
		Example:   "tartarus check ./brownfield_slice --phase verify",
	},
	"T-RATCHET-REGRESSION": {
		ID: "T-RATCHET-REGRESSION", Layer: "Ratchet",
		Summary:   "Layer 1 debt increased above the recorded shrink-only ratchet baseline.",
		Rationale: "Brownfield debt may only stay flat or shrink.",
		Hint:      "Fix the newly introduced L1 diagnostic.",
		Example:   "tartarus ratchet status ./brownfield_slice",
	},
	"T-EXPORT-MANIFEST": {
		ID: "T-EXPORT-MANIFEST", Layer: "Export",
		Summary:   "Cannot export slice: tartarus.json is missing or invalid.",
		Rationale: "Export requires a valid Tartarus slice manifest.",
		Hint:      "Fix tartarus.json before running 'tartarus export'.",
		Example:   "tartarus export ./my_slice --out ./dist",
	},
	"T-EXPORT-LOCK": {
		ID: "T-EXPORT-LOCK", Layer: "Export",
		Summary:   "Cannot export slice: .tartarus-lock.json is missing or has contract drift.",
		Rationale: "Only contract-locked, verified slices can be exported with provenance banners.",
		Hint:      "Run 'tartarus check <dir> --phase contract && tartarus check <dir> --phase verify' first.",
		Example:   "tartarus check ./my_slice --phase verify && tartarus export ./my_slice --out ./dist",
	},
	"T-EXPORT-DEPS": {
		ID: "T-EXPORT-DEPS", Layer: "Export",
		Summary:   "Cannot export slice: one or more dependencies failed resolution or lock verification.",
		Rationale: "Standalone amalgamation bundles transitive deps and pins their lock digests.",
		Hint:      "Lock and verify every dependency slice before exporting the parent.",
		Example:   "tartarus check ../dep --phase contract && tartarus export . --out ./dist",
	},
	"T-EXPORT-IO": {
		ID: "T-EXPORT-IO", Layer: "Export",
		Summary:   "I/O failure reading slice sources or writing exported artifacts.",
		Rationale: "Exporter must read all slice/dep sources and write output files cleanly.",
		Hint:      "Verify source files exist and --out directory is writable.",
		Example:   "tartarus export ./my_slice --out /tmp/dist",
	},
	"T-EXPORT-NO-COMPILER": {
		ID: "T-EXPORT-NO-COMPILER", Layer: "Export",
		Summary:   "No host C89 compiler (gcc/clang) found to standalone-verify exported files.",
		Rationale: "tartarus export automatically compile-checks exported files unless --no-verify is passed.",
		Hint:      "Install gcc/clang on the host or pass '--no-verify' to skip standalone compile verification.",
		Example:   "tartarus export ./my_slice --out ./dist --no-verify",
	},
	"T-EXPORT-VERIFY": {
		ID: "T-EXPORT-VERIFY", Layer: "Export",
		Summary:   "Exported standalone files failed strict C89 (-std=c89 -pedantic-errors -Werror) or C++17 compile check.",
		Rationale: "Guarantees consumers can drop exported files into C89 or C++17 builds with zero warnings.",
		Hint:      "Inspect the compiler error in the export verify log and ensure slice headers/sources are self-contained.",
		Example:   "gcc -std=c89 -pedantic-errors -Wall -Wextra -Werror -O2 -c my_slice.c",
	},
}

// LookupRule resolves a Tartarus rule ID (exact or dynamic family like T-MISRA-10.3 / T-CPPCHECK-*)
// to a complete RuleDoc with Summary, Rationale, Hint, and Example.
func LookupRule(ruleID string) (RuleDoc, bool) {
	id := strings.TrimSpace(ruleID)
	if id == "" {
		return RuleDoc{}, false
	}
	if doc, ok := ruleRegistry[id]; ok {
		return doc, true
	}
	upper := strings.ToUpper(id)
	if doc, ok := ruleRegistry[upper]; ok {
		return doc, true
	}

	// Dynamic MISRA rule IDs: T-MISRA-<X.Y>
	if strings.HasPrefix(upper, "T-MISRA-") {
		suffix := strings.TrimPrefix(upper, "T-MISRA-")
		if suffix == "" {
			return RuleDoc{}, false
		}
		key := "c2012-" + strings.ToLower(suffix)
		desc := fmt.Sprintf("MISRA C safety rule %s violation.", suffix)
		hint := "Review C89 essential types, conversions, and control flow at this location."
		if tr, ok := misraTranslations[key]; ok {
			desc = tr.Desc
			hint = tr.Hint
		}
		return RuleDoc{
			ID:        "T-MISRA-" + suffix,
			Layer:     "L1",
			Summary:   desc,
			Rationale: "Enforces strict C89 portability, essential-type safety, and predictable control flow.",
			Hint:      hint,
			Example:   "Run 'tartarus guide' for Top 5 Layer 1 / MISRA Gotchas.",
		}, true
	}

	// Dynamic Cppcheck rule IDs: T-CPPCHECK-<id>
	if strings.HasPrefix(id, "T-CPPCHECK-") || strings.HasPrefix(upper, "T-CPPCHECK-") {
		rawID := strings.TrimPrefix(id, "T-CPPCHECK-")
		if rawID == id {
			rawID = strings.TrimPrefix(upper, "T-CPPCHECK-")
		}
		if rawID == "" {
			return RuleDoc{}, false
		}
		hint := cppcheckStyleHints[rawID]
		if hint == "" {
			hint = "Inspect the reported Cppcheck dataflow/null/scope finding and fix the underlying C89 code."
		}
		return RuleDoc{
			ID:        "T-CPPCHECK-" + rawID,
			Layer:     "L1",
			Summary:   fmt.Sprintf("Cppcheck static analysis finding (%s).", rawID),
			Rationale: "Catches dead stores, scope leaks, uninitialized variables, and null-deref hazards.",
			Hint:      hint,
			Example:   "Move local declarations to inner { } blocks and check pointers before dereference.",
		}, true
	}

	// Dynamic Clang-Tidy check IDs: T-CLANG-TIDY-<check>
	if strings.HasPrefix(upper, "T-CLANG-TIDY-") {
		base := ruleRegistry["T-CLANG-TIDY"]
		base.ID = id
		return base, true
	}

	// Dynamic compiler flag suffixes: T-GCC-*, T-CLANG-*, T-CLANG++-*
	if strings.HasPrefix(upper, "T-GCC-") {
		base := ruleRegistry["T-GCC"]
		base.ID = id
		return base, true
	}
	if strings.HasPrefix(upper, "T-CLANG-") || strings.HasPrefix(upper, "T-CLANG++-") {
		base := ruleRegistry["T-CLANG-ERROR"]
		base.ID = id
		return base, true
	}

	// Dynamic L4 compile suffix: T-L4-*-COMPILE
	if strings.HasSuffix(upper, "-COMPILE") {
		stem := strings.TrimSuffix(upper, "-COMPILE")
		if base, ok := ruleRegistry[stem]; ok {
			base.ID = upper
			base.Summary = fmt.Sprintf("%s compilation failed.", stem)
			return base, true
		}
	}

	return RuleDoc{}, false
}

// AllRules returns all statically registered RuleDocs sorted by ID.
func AllRules() []RuleDoc {
	out := make([]RuleDoc, 0, len(ruleRegistry))
	for _, doc := range ruleRegistry {
		out = append(out, doc)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out
}

// FormatRuleHuman renders a RuleDoc cleanly for terminal display.
func FormatRuleHuman(doc RuleDoc) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s [%s]\n", doc.ID, doc.Layer)
	fmt.Fprintf(&b, "  Summary:   %s\n", doc.Summary)
	fmt.Fprintf(&b, "  Rationale: %s\n", doc.Rationale)
	fmt.Fprintf(&b, "  Fix Hint:  %s\n", doc.Hint)
	fmt.Fprintf(&b, "  Example:\n")
	for _, line := range strings.Split(doc.Example, "\n") {
		fmt.Fprintf(&b, "    %s\n", line)
	}
	return b.String()
}

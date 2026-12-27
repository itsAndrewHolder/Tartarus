# Tartarus Rule Reference

This document is the human-readable index of Tartarus diagnostic rule IDs, generated directly from `ruleRegistry` in `internal/diag/rules.go`.

- Inspect any rule (including rationale, C89 example, fingerprint inputs, and fix kind): `tartarus explain <RULE_ID> [--json]`
- List all registered rules from the CLI: `tartarus explain --list [--json]`
- Inspect MISRA C:2025 coverage and Tier 0 Guideline Enforcement Plan: `tartarus explain --misra --list` or [`docs/misra/gep.md`](misra/gep.md)
- CWE weaknesses each rule guards against: the CWE column marks MISRA C:2025 Addendum 5's mapping `(M)` and Tartarus's own fixture-proven claims `(T)`; look a weakness up with `tartarus explain --cwe <id>` or see [`docs/cwe/coverage.md`](cwe/coverage.md)
- Regenerate this file after changing `internal/diag/rules.go`: `scripts/gen-rules-md.sh` (verify with `scripts/gen-rules-md.sh --check` or `make lint-docs`)

> Zero copyrighted MISRA prose is included here or anywhere in Tartarus's rule registry; all descriptions and hints are original Tartarus engineering text.

<!-- BEGIN GENERATED: rule-reference (source: internal/diag/rules.go ruleRegistry; generator: scripts/gen-rules-md.sh; do not edit) -->
<!-- source-sha256: d9e1fe013a3eb5f1b24b950af8c2e540fb27c84e03d05476cfe26064e7a69668 -->

Generated from `internal/diag/rules.go` (`ruleRegistry`): **326 static rules** across **14 layers**, plus **6 dynamic rule families**. For full rationale, C89 examples, and machine-fix metadata run `tartarus explain <RULE_ID>` or `tartarus explain --list [--json]`.

## Dynamic Rule Families

| Pattern | Layer | Cause | Fix |
| :--- | :--- | :--- | :--- |
| `T-MISRA-<X.Y> / T-MISRA-DIR-<X.Y>` | `L1` | MISRA C:2025 guideline violation reported by the static analyzer (re-keyed to MISRA C:2025 numbers; zero copyrighted MISRA prose). | Run `tartarus explain <RULE_ID>` or `tartarus explain --misra <id>` for Tartarus's engineering hint and coverage row; see `docs/misra/gep.md`. |
| `T-CPPCHECK-<id>` | `L1` | Cppcheck dataflow, null-pointer, dead-store, or scope finding. | Run `tartarus explain T-CPPCHECK-<id>` and fix the underlying C89 dataflow or block scope. |
| `T-CLANG-TIDY-<check>` | `L1` | Clang-Tidy static analysis finding. | Run `tartarus explain T-CLANG-TIDY-<check>` and address the reported C89 bug or conversion issue. |
| `T-GCC-<flag>` | `L1` | Strict C89 GCC compile or warning-as-error finding. | Run `tartarus explain T-GCC-<flag>` and fix the strict C89 diagnostic. |
| `T-CLANG-<flag> / T-CLANG++-<flag>` | `L1` | Strict C89 Clang or C++ polyglot header diagnostic. | Run `tartarus explain T-CLANG-<flag>` and fix the reported compiler error or warning. |
| `T-L4-<GATE>-COMPILE` | `L4` | Compilation failed while building a Layer 4 lane or sanitizer target. | Fix the compiler error reported in the diagnostic message, then rerun the failed gate via its `repro` command. |

## Layer L0 (42 rules)

| Rule ID | Layer | Cause | Fix | CWE |
| :--- | :--- | :--- | :--- | :--- |
| `T-ADOPT-MANIFEST` | `L0` | Adopted-mode manifest is missing, malformed, or does not declare mode 'adopted'. | Create or fix tartarus.json with mode='adopted', adopted.compdb (or adopted.build_cmd), and adopted.test_cmd, and omit compliance. _(fix: `none`)_ | - |
| `T-AMEND-L1-FIRST` | `L0` | tartarus amend refused: the slice's Layer 1 gates have no passing result in the gate cache for its current bytes. | Run `tartarus check <dir> --phase verify --fast` after the last edit (a re-recorded review included), fix what it finds, then amend. There is no override: the order is the fix. _(fix: `none`)_ | - |
| `T-AMEND-REVIEW-STALE` | `L0` | tartarus amend refused: a recorded review attestation (.tartarus-review.json) is stale against the manifest or sources. | Re-record each named directive with `tartarus review <dir> --directive <id> --evidence ...` (after any cap change), run check --fast, then amend. _(fix: `none`)_ | - |
| `T-L0-AMEND-READ` | `L0` | Could not read an amended test file during 'tartarus amend'. | Verify all paths in tartarus.json 'tests' exist. _(fix: `none`)_ | - |
| `T-L0-AMEND-TIMEOUT` | `L0` | Amended test binary timed out during 'tartarus amend'. | Ensure bounded execution in all test cases. _(fix: `none`)_ | - |
| `T-L0-AMEND-VACUOUS` | `L0` | Amended test file lacks t_assert or non-zero failure return paths. | Include real t_assert(...) checks or non-zero failure return paths in the test file. _(fix: `none`)_ | - |
| `T-L0-BASELINE-TEST-FAIL` | `L0` | Brownfield baseline tests failed during contract locking. | Ensure existing tests pass before running 'tartarus check --phase contract'. _(fix: `none`)_ | - |
| `T-L0-CIRCUIT-BREAKER` | `L0` | Retry or amendment budget exhausted (abort_and_escalate). | Stop retrying unchanged code: the message lists the findings that repeated since an earlier attempt. Fix their root cause, or escalate to a human/planner. _(fix: `none`)_ | - |
| `T-L0-CLEANROOM-EVIDENCE` | `L0` | Clean-room claim lacks a valid locked clean_room manifest entry, JSON evidence log, or workspace visibility separation. | Declare clean_room in tartarus.json (schema_version 2), record the passing JSON evidence log, and keep upstream clones outside ~/Work. _(fix: `none`)_ | - |
| `T-L0-CLEANROOM-SIMILARITY` | `L0` | Clean-room slice exceeds the winnowed token or non-generic identifier similarity threshold against upstream. | Reimplement the slice in a clean implementer session from a code-free behavioural spec with upstream clones outside ~/Work. _(fix: `none`)_ | - |
| `T-L0-CLEANROOM-SPEC` | `L0` | Clean-room behavioural specification violates the code-free format or embeds upstream internal identifiers. | Include all five required H2 sections (Purpose, Public Contract & Invariants, Edge Cases & Error Semantics, Black-Box Test Vectors, Out-of-Scope / Upstream Gaps) and remove all C code blocks, preprocessor directives, and upstream internal identifiers. _(fix: `none`)_ | - |
| `T-L0-COMPDB` | `L0` | compile_commands.json is unreadable, empty, or malformed. | Regenerate compile_commands.json (e.g. via cmake -DCMAKE_EXPORT_COMPILE_COMMANDS=ON or bear -- make) and verify it is a non-empty JSON array. _(fix: `none`)_ | - |
| `T-L0-COMPDB-DIALECT` | `L0` | A translation unit's compdb -std flag conflicts with its slice compliance tier's StdFlag. | Split translation units with distinct -std dialects into separate slices, or update the slice's compliance tier to match the compdb dialect. _(fix: `none`)_ | - |
| `T-L0-COMPILE` | `L0` | Contract phase failed to compile slice sources + tests. | Fix syntax or signature mismatches between header, stub .c, and test .c. _(fix: `none`)_ | - |
| `T-L0-CONTRACT-DRIFT` | `L0` | Locked contract files (tartarus.json, header, tests, or formal harnesses) were modified after locking. | Restore the locked contract files or run 'tartarus amend <dir> --reason "..."' if a contract change is genuinely needed. _(fix: `none`)_ | - |
| `T-L0-CORE-LOCK-VERIFY` | `L0` | Native C89 tartarus-core lock-verify detected structural or digest corruption in .tartarus-lock.json. | Re-lock the contract with 'tartarus check --phase contract' or 'tartarus amend'. _(fix: `none`)_ | - |
| `T-L0-DEP-CYCLE` | `L0` | Circular dependency detected in tartarus.json 'deps'. | Break the dependency cycle so dependencies form a directed acyclic graph. _(fix: `none`)_ | - |
| `T-L0-DEP-DRIFT` | `L0` | A dependency's .tartarus-lock.json changed or no longer matches the parent's pinned dep_locks. | Verify the dependency slice and run 'tartarus amend <parent_dir> --reason "..."' to re-pin dep_locks. _(fix: `none`)_ | - |
| `T-L0-DEP-UNLOCKED` | `L0` | A declared dependency slice does not have a .tartarus-lock.json contract lock. | Run 'tartarus check <dep_dir> --phase contract' on each dependency before locking or verifying the parent. _(fix: `none`)_ | - |
| `T-L0-DEPS` | `L0` | One or more declared slice dependencies in tartarus.json 'deps' could not be resolved. | Ensure every entry in 'deps' is a relative path to a valid Tartarus slice directory. _(fix: `none`)_ | - |
| `T-L0-DEVIATION-FORBIDDEN` | `L0` | A Tier 0 slice records a deviation or permit (a deviations/ directory or a deviation/permit key in tartarus.json). | Remove the deviations/ directory or the deviation/permit key and fix the findings it covered. _(fix: `none`)_ | - |
| `T-L0-EXEC-ORACLE-DIFF` | `L0` | Candidate executable output or exit status differed from the reference executable on a locked exec_oracle corpus case. | Inspect the reported case name and first differing line, then fix the candidate executable so its normalized stdout, stderr, and exit status match the reference. _(fix: `none`)_ | - |
| `T-L0-EXEC-ORACLE-RUN` | `L0` | An exec_oracle corpus case could not be prepared or one of the commands failed to start or timed out in the sandbox. | Verify exec_oracle.reference_cmd, candidate_cmd, and corpus_dir/<case>/args run cleanly inside the Tartarus sandbox without timing out. _(fix: `none`)_ | - |
| `T-L0-FEATURE-MACRO` | `L0` | A Tier 0 manifest or build flag sets a feature-test macro. | Remove the feature-test macro from tartarus.json defines/cflags and compile_commands.json flags; query the lane capability probe (arch/<lane>/os_decls.json) and use core/t_os for OS interfaces, or move the slice to Tiers 1-3 if it requires platform extensions. _(fix: `none`)_ | - |
| `T-L0-HEADER-C89` | `L0` | Slice header failed compilation under the slice's C standard. | Fix header syntax not permitted by the slice's C standard (e.g., at Tier 0 remove // comments, <stdint.h>, inline, or trailing commas). _(fix: `none`)_ | - |
| `T-L0-HEADER-POLYGLOT` | `L0` | Slice header carries extern "C" (Tier 0) or failed C++17 compilation through the generated <slice>.hpp. | Delete the #ifdef __cplusplus extern "C" block from the Tier 0 header, avoid C++ keywords (class, new, template), and include the generated <slice>.hpp from C++. _(fix: `none`)_ | - |
| `T-L0-INTERNAL` | `L0` | Internal sandbox setup error during Layer 0 execution. | Check container /tmp permissions and disk space. _(fix: `none`)_ | - |
| `T-L0-LOCK` | `L0` | Failed to compute or write .tartarus-lock.json. | Ensure all files listed in tartarus.json exist and the slice directory is writable. _(fix: `none`)_ | - |
| `T-L0-MANIFEST` | `L0` | tartarus.json manifest is missing or fails schema/path validation. | Fix tartarus.json fields and relative file paths (run 'tartarus init' for a valid template). _(fix: `none`)_ | - |
| `T-L0-MEMORY-POLICY` | `L0` | A no_alloc slice depends on a static or paged slice. | Declare the dependent's memory as static or paged (it uses containers through the dependency), or depend on a no_alloc slice instead (compliant-mechanism catalogue mech-static-containers). _(fix: `none`)_ | - |
| `T-L0-ORACLE-COMPILE` | `L0` | Brownfield legacy_oracle sources failed to compile. | Check legacy_oracle.dialect, sources, include_dirs, and cflags in tartarus.json. _(fix: `none`)_ | - |
| `T-L0-ORACLE-FAIL` | `L0` | Brownfield legacy_oracle test run failed or timed out. | Fix characterization tests so they pass on the legacy oracle. _(fix: `none`)_ | - |
| `T-L0-RATCHET-FORBIDDEN` | `L0` | .tartarus-ratchet.json is forbidden on greenfield slices. | Delete .tartarus-ratchet.json and resolve all Layer 1 diagnostics. _(fix: `none`)_ | - |
| `T-L0-RED-PHASE-FAIL` | `L0` | Tests exited 0 against the unimplemented stub (vacuous tests). | Add real t_assert checks in tests/*.c that fail against the stub return values. _(fix: `none`)_ | - |
| `T-L0-RED-PHASE-TIMEOUT` | `L0` | Stub test binary timed out during Layer 0 red-phase. | Remove any infinite loops from the stub or test harness. _(fix: `none`)_ | - |
| `T-L0-REVIEW-DRIFT` | `L0` | The locked review attestation (.tartarus-review.json) changed after the contract lock. | Restore the locked .tartarus-review.json, or re-review the slice and run 'tartarus amend <dir> --reason "..."' if the attestation genuinely changed. _(fix: `none`)_ | - |
| `T-L0-SANDBOX` | `L0` | Docker sandbox invocation failed before verification could complete. | Ensure dockerd is running, then run 'tartarus doctor'. Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image. _(fix: `none`)_ | - |
| `T-L0-STATE` | `L0` | .tartarus-state.json is unreadable, or missing or behind the lock's amendment count. | Repair .tartarus-state.json or restore it from a backup. Never delete it on a locked slice: it holds the amendment history that 'tartarus repin --deps' follows, and deleting it does not reset max_amendments. _(fix: `none`)_ | - |
| `T-L0-TIER-CONTAGION` | `L0` | A slice depends on a slice of a less portable tier, or a non-quarantine slice depends on quarantine code. | Raise the dependent's compliance tier honestly (with a compliance_reason), or move the needed code behind a portable interface in a slice of the dependent's tier or lower. _(fix: `none`)_ | - |
| `T-L0-VERSION-SKEW` | `L0` | The slice's tartarus_version (major.minor) differs from this Tartarus CLI. | Run 'tartarus upgrade <dir> --to <version>' (dry run first, then --apply), or install the release a newer slice targets. _(fix: `none`)_ | - |
| `T-REVIEW-STALE` | `L0` | A review attestation's covers hashes no longer match the slice's manifest, header, or sources. | Re-run 'tartarus review <dir> --directive <id> --evidence "..."' after reading the changed code. _(fix: `none`)_ | - |
| `T-TIER-REGRESSION` | `L0` | A slice declared or targeted a compliance tier weaker than its recorded TierRatchet best tier. | Restore tartarus.json compliance to at least the tier recorded in .tartarus-tier.json, or continue migrating strictly upward with 'tartarus migrate --to <tier>'. _(fix: `none`)_ | - |

## Layer L1 (143 rules)

| Rule ID | Layer | Cause | Fix | CWE |
| :--- | :--- | :--- | :--- | :--- |
| `T-C23-FORWARD` | `L1` | Tier 0 source does not compile as C23. | Rename the identifier (use t_bool, T_TRUE, T_FALSE) or replace the removed construct with its C89-and-C23 form. _(fix: `none`)_ | - |
| `T-CLANG-ERROR` | `L1` | Clang diagnostic under the slice's C standard. | Fix the reported Clang warning or error for the slice's C standard. _(fix: `none`)_ | - |
| `T-CLANG-TIDY` | `L1` | Clang-Tidy bugprone/cert/readability diagnostic. | Fix the reported Clang-Tidy finding at the cited file and line. _(fix: `none`)_ | - |
| `T-CPPCHECK-ERROR` | `L1` | Cppcheck static analysis finding. | Address the reported Cppcheck warning cleanly in the source. _(fix: `none`)_ | - |
| `T-CPPCHECK-PARSE` | `L1` | Failed to parse Cppcheck XML v2 output. | Check Cppcheck stderr output or run 'tartarus doctor'. _(fix: `none`)_ | - |
| `T-CPPCHECK-TMP` | `L1` | Failed to create temporary build dir for Cppcheck. | Verify container /tmp is writable. _(fix: `none`)_ | - |
| `T-CPPCHECK-nullPointerRedundantCheck` | `L1` | Pointer was dereferenced before a NULL check, or a redundant NULL check follows dereference. | Move the NULL check or t_assert(ptr != NULL) BEFORE any dereference of ptr. _(fix: `none`)_ | - |
| `T-CPPCHECK-variableScope` | `L1` | Local variable scope can be reduced to an inner block. | Declare the local variable at the top of the innermost { } block where it is used. _(fix: `none`)_ | - |
| `T-GATE-ACCOUNT` | `L1` | A gate found nothing, but it cannot show that it looked at everything it had to. | The message names what was not looked at. Check that the file exists, is readable and is a file of the slice, then run the gate alone with --only; if it stays, it is a fault of the harness and not of the slice. _(fix: `none`)_ | - |
| `T-GCC` | `L1` | GCC diagnostic under the slice's C standard. | Fix the reported syntax, conversion, or analyzer warning for the slice's C standard. _(fix: `none`)_ | - |
| `T-GCC-ERROR` | `L1` | GCC failed with an unparsed error. | Inspect the GCC error message and fix syntax/include paths. _(fix: `none`)_ | - |
| `T-L1-API-PREFIX` | `L1` | Greenfield exported function or enum constant lacks the <slice_name>_ / <SLICE_NAME>_ prefix. | Prefix exported functions with '<slice_name>_' and enum constants with '<SLICE_NAME>_'. _(fix: `none`)_ | - |
| `T-L1-API-TESTED` | `L1` | An exported header function is never called or referenced in slice tests. | Add at least one test case calling this exported function in tests/*.c. _(fix: `none`)_ | - |
| `T-L1-ASM-INLINE` | `L1` | Inline assembly (asm, __asm__, __asm or #pragma aux) in a Tier 0 C file or header. | Move the instructions into <name>.<arch>.S with an @tartarus-asm annotation, declare the symbol in the slice header, and call it from C. _(fix: `none`)_ | - |
| `T-L1-ASM-TREE-DRIFT` | `L1` | A tree source (arch/ assembly a manifest lists in tree_sources) in the image's arch directory is missing or differs from the copy built into Tartarus, which the lock pins. | Use the image of the same release as the tartarus binary (without --image and TARTARUS_IMAGE it pulls the pinned one). For a local build: TARTARUS_IMAGE=tartarus:dev make image, from the tree of the binary. _(fix: `none`)_ | - |
| `T-L1-ASM-UNDECLARED` | `L1` | A global symbol in an isolated assembly file is not declared in the slice header, or the @tartarus-asm symbols list does not match the file. | Declare each .globl/PUBLIC symbol in the slice header and list exactly those symbols in the @tartarus-asm annotation. _(fix: `suggested`)_ | - |
| `T-L1-ASM-UNDOCUMENTED` | `L1` | An isolated assembly file has no valid @tartarus-asm annotation in its first comment block. | Start the file with a comment containing @tartarus-asm arch=<arch> reason=<why C cannot do this> symbols=<a,b>; arch must match the file name. _(fix: `suggested`)_ | - |
| `T-L1-ASSERT-DENSITY` | `L1` | Function > 10 logical lines lacks a t_assert(...) invariant check. | Add a real defensive t_assert(...) precondition or loop postcondition. _(fix: `none`)_ | - |
| `T-L1-ASSERT-FORM` | `L1` | Tier 0 assertions are t_assert or t_hot_assert expression statements taking one t_bool. | Use t_assert for a condition with side effects. Convert integer conditions using (condition) != 0. _(fix: `machine`)_ | - |
| `T-L1-ATOMIC-ORDER-EXPLICIT` | `L1` | t_atomic_u32 operation whose memory order is not visible at the call site (no order suffix, an unsuffixed forwarding wrapper, or a call through a function pointer). | Call the operation by its order-suffixed name: t_atomic_u32_load_acquire, t_atomic_u32_store_release, the _acqrel read-modify-writes, t_atomic_u32_fence_seqcst (_relaxed only where nothing is published). _(fix: `none`)_ | - |
| `T-L1-BANNED-HEADER` | `L1` | Banned standard header included: <stdarg.h> (Rule 17.1), <setjmp.h> (Rule 21.4), <signal.h> (Rule 21.5) or <time.h> (Rule 21.10). | Use Tier 0 core/ replacements: <stdarg.h> -> t_sb_append_str (core/t_sb/t_sb.h); <setjmp.h> -> t_ctx_make (core/t_ctx/t_ctx.h); <signal.h> -> t_os_signal_watch, <time.h> -> t_os_clock_mono (core/t_os/t_os.h); <stdio.h> -> t_host_read_file (core/t_host/t_host.h). _(fix: `none`)_ | - |
| `T-L1-BANNED-LIBC` | `L1` | Banned standard library facility used: unsafe or nondeterministic calls (strcpy, sprintf, atoi, rand, system, ...), qsort/bsearch (Rule 21.9), <time.h> functions (Rule 21.10), <stdarg.h> or setjmp macros (Rules 17.1, 21.4), memcmp on character data (Rule 21.14), or, in Tier 0 only, strcmp/strncmp, getenv, setlocale, localeconv or strerror (Rules 21.19, 21.20). | Use bounded Tier 0 replacements: gets -> t_host_read_file, getenv -> t_host_getenv (core/t_host/t_host.h); strcpy/strcat/va_start/va_arg/va_copy/va_end -> t_sb_append_str, sprintf -> t_sb_append_u32_dec, vsprintf -> t_sb_append_bytes (core/t_sb/t_sb.h); scanf/fscanf/sscanf/vscanf/vfscanf/vsscanf -> t_str_cur_init, atoi/atol -> t_str_parse_i32, strtok -> t_str_split_next, memcmp -> t_str_eq, strcmp/strncmp -> t_str_cmp (core/t_str/t_str.h); rand -> t_prng_u32, srand -> t_prng_seed (core/t_prng/t_prng.h); tmpnam/mktemp -> t_os_temp_open, clock/difftime -> t_os_clock_mono, time/mktime/strftime/localtime/gmtime/asctime/ctime -> t_os_clock_real (core/t_os/t_os.h); setjmp -> t_ctx_make, longjmp -> t_ctx_coro_yield (core/t_ctx/t_ctx.h); qsort -> t_sort_records, bsearch -> t_sort_search (core/t_sort/t_sort.h); setlocale/localeconv -> mech-explicit-state (testdata/mechanism_ok/explicit_conventions); strerror -> mech-explicit-state (testdata/mechanism_ok/status_text). _(fix: `none`)_ | - |
| `T-L1-BOUNDED-LOOP` | `L1` | Unbounded, constant-true, or non-progressing loop detected. | Use an explicit counter/capacity upper bound modified on every iteration. _(fix: `none`)_ | - |
| `T-L1-C89-HEADER` | `L1` | A Tier 0 (portable) slice includes a header that C89 does not have (CP 9.13f). | Use the sized types and t_bool of tartarus_types.h, core/t_os for the floating-point environment, or declare compliance: c99_strict or higher in tartarus.json. _(fix: `none`)_ | - |
| `T-L1-COMPLEXITY` | `L1` | Function cyclomatic complexity exceeds 20. | Extract helpers or use a flat switch dispatch table. _(fix: `none`)_ | - |
| `T-L1-CONCURRENT-LOCK` | `L1` | Shared state accessed without holding t_mutex_lock(), imbalanced unlock, or lock-order cycle. | Acquire t_mutex_lock() before shared access, unlock on all paths, and keep global lock order consistent. _(fix: `none`)_ | - |
| `T-L1-CTYPE-CAST` | `L1` | Signed or raw 'char' passed to <ctype.h> function without (unsigned char) cast. | Cast argument to (unsigned char) before calling isdigit/isalpha/isspace/etc. _(fix: `none`)_ | - |
| `T-L1-F64-OP` | `L1` | A *, /, *= or /= with a double operand in a Tier 0 slice (outside core/t_f64). | Call t_f64_mul(a, b) or t_f64_div(a, b) from core/t_f64 (include t_f64.h and add the core/t_f64 path to the manifest's deps); x *= y becomes x = t_f64_mul(x, y). _(fix: `suggested`)_ | - |
| `T-L1-FLOAT-EQ` | `L1` | Direct == or != comparison on floating-point values. | Compare fabs(a - b) <= eps against an explicit tolerance. _(fix: `none`)_ | - |
| `T-L1-FNPTR-CONST` | `L1` | Function pointer parameter, variable, or field is not const-qualified. | Mark function pointers const: ret (* const cb)(...). _(fix: `none`)_ | - |
| `T-L1-FUNC-LEN` | `L1` | Function exceeds 120 logical lines. | Extract cohesive static helpers. _(fix: `none`)_ | - |
| `T-L1-GNU-INVENTORY` | `L1` | GNU C extension use recorded by L1-gnu-inventory (informational). | Replace the GNU extension with standard ISO C if you want to retain a MISRA C:2025 claim. _(fix: `none`)_ | - |
| `T-L1-GOTO-POLICY` | `L1` | Backward or non-cleanup goto detected. | Use bounded loops for iteration, and name forward teardown labels 'cleanup*'. _(fix: `none`)_ | - |
| `T-L1-HEADER-POLYGLOT` | `L1` | Header is missing #ifndef/#define/#endif guards, uses #pragma once, or (Tier 0) carries extern "C". | Use #ifndef NAME_H / #define NAME_H / #endif; from C++, include the <slice>.hpp that tartarus export generates. _(fix: `none`)_ | - |
| `T-L1-KERNEL-NO-FLOAT` | `L1` | Floating-point type or operation used in a gnu11_kernel slice. | Replace float/double types and operations with integer or fixed-point arithmetic. _(fix: `none`)_ | - |
| `T-L1-LINE-LEN` | `L1` | Source line exceeds the 100-column limit. | Wrap to <= 100 columns. tartarus fix --apply wraps comment lines; break code, strings and directives yourself, where it reads best. _(fix: `machine`)_ | - |
| `T-L1-LOCK-ORDER` | `L1` | Cross-translation-unit lock-order cycle (ABBA deadlock hazard, Dir 5.2). | Establish a single global lock acquisition order across all translation units so every call path acquires mutexes in the same order. _(fix: `none`)_ | - |
| `T-L1-MISRA-11-10` | `L1` | Atomic qualification of void (Rule 11.10). | For an atomic pointer, qualify the pointer itself with _Atomic(void *). _(fix: `none`)_ | - |
| `T-L1-MISRA-12-6` | `L1` | Direct member access on an atomic struct or union (Rule 12.6). | Load the whole record into a plain value before selecting a member. Update the whole object atomically. _(fix: `none`)_ | - |
| `T-L1-MISRA-21-25` | `L1` | C11 atomic operation or fence with an order other than memory_order_seq_cst (Rule 21.25). | Pass memory_order_seq_cst, or use the plain form (atomic_load, atomic_store, atomic_fetch_add) that implies it. _(fix: `none`)_ | - |
| `T-L1-MISRA-21-26` | `L1` | C11 timed lock on a mutex without timed support (Rule 21.26). | Include mtx_timed at initialization or use an ordinary lock. _(fix: `none`)_ | - |
| `T-L1-MISRA-22-11` | `L1` | C11 thread object is joined or detached more than once, or both joined and detached (Rule 22.11). | Ensure each started thrd_t is either joined once or detached once on every execution path. _(fix: `none`)_ | - |
| `T-L1-MISRA-22-12` | `L1` | C11 thread or synchronization object accessed outside the standard <threads.h> API (Rule 22.12). | Interact with thrd_t, mtx_t, cnd_t and tss_t solely through the standard <threads.h> functions (and compare threads with thrd_equal). _(fix: `none`)_ | - |
| `T-L1-MISRA-22-13` | `L1` | C11 thread or synchronization object lacks static or thread storage duration (Rule 22.13). | Declare thread and synchronization objects with static or _Thread_local storage duration instead of automatic or heap storage. _(fix: `none`)_ | - |
| `T-L1-MISRA-22-14` | `L1` | C11 mutex, condition variable or TSS key used before initialization dominates the use (Rule 22.14). | Call mtx_init(), cnd_init() or tss_create() on a path that dominates every subsequent use and check its return status. _(fix: `none`)_ | - |
| `T-L1-MISRA-22-15` | `L1` | C11 synchronization object destroyed while still locked or while an unjoined thread uses it (Rule 22.15). | Unlock the mutex and join every thread that references the synchronization object before calling mtx_destroy(), cnd_destroy() or tss_delete(). _(fix: `none`)_ | - |
| `T-L1-MISRA-22-16` | `L1` | C11 mutex left locked by its owner (Rule 22.16). | Release the mutex in the acquiring thread before it exits. _(fix: `none`)_ | - |
| `T-L1-MISRA-22-17` | `L1` | C11 unlock or condition wait without ownership (Rule 22.17). | Lock the associated mutex in this thread before waiting or unlocking. _(fix: `none`)_ | - |
| `T-L1-MISRA-22-18` | `L1` | C11 repeated acquisition of a non-recursive mutex (Rule 22.18). | Release the first lock or remove the nested acquisition. _(fix: `none`)_ | - |
| `T-L1-MISRA-22-19` | `L1` | C11 condition variable paired with different mutexes (Rule 22.19). | Use one mutex for every wait on this condition variable. _(fix: `none`)_ | - |
| `T-L1-MISRA-22-20` | `L1` | C11 thread-specific key accessed before creation or overwritten while live (Rule 22.20). | Create the key once before starting users and delete it after they finish. _(fix: `none`)_ | - |
| `T-L1-MUTEX-IDENTITY` | `L1` | Unresolved C11 synchronization object identity. | Review the pointee and ownership at each call site. _(fix: `none`)_ | - |
| `T-L1-NO-BITFIELD-PACK` | `L1` | #pragma pack, __attribute__((packed)), or signed bit-field detected. | Order struct fields naturally and serialize/deserialize wire bytes explicitly. _(fix: `none`)_ | - |
| `T-L1-NO-FN-MACRO` | `L1` | Forbidden function-like macro, #undef, #, or ## token-pasting detected (enforces Dir 4.9). | Replace function-like macros with typed static/public C89 functions. _(fix: `none`)_ | - |
| `T-L1-NO-MALLOC` | `L1` | Direct libc heap allocation (malloc/calloc/realloc/free/alloca) used, by its own name, a __builtin_ name or its address. | Pass caller-owned bounded buffers (no_alloc) or use static/paged containers over caller-supplied storage (mech-static-containers): malloc/alloca/__builtin_alloca -> t_arena_alloc, calloc -> t_arena_alloc_zero, aligned_alloc -> t_arena_alloc_aligned (core/t_arena/t_arena.h); realloc -> t_vec_reserve (core/t_vec/t_vec.h); free -> t_pool_free (core/t_pool/t_pool.h). _(fix: `none`)_ | - |
| `T-L1-NO-MEMCMP-STRUCT` | `L1` | memcmp() called on a struct/union pointer. | Compare struct fields explicitly field-by-field. _(fix: `none`)_ | - |
| `T-L1-NO-RECURSION` | `L1` | Direct or mutual recursion detected. | Replace the recursion with an explicit worklist on t_vec (core/t_vec): put the locals of one call in a frame struct, generate a vec instance for it (tartarus gen container --kind vec --type <frame_t> --type-header <file.h>), then loop while the worklist is not empty: pop a frame, and to descend push that frame back with its next step before pushing the child (see the worklist comment in the generated t_vec.h). A full worklist returns FULL instead of overflowing the stack. _(fix: `none`)_ | CWE-674 (T) |
| `T-L1-NO-SIGNAL` | `L1` | signal() or raise() called in a non-quarantine slice (including <signal.h> is T-L1-BANNED-HEADER). | Return explicit error status codes synchronously instead of signal handlers; for watched signals (INT, TERM, HUP, USR1, USR2, ALRM) use signal -> t_os_signal_watch, raise -> t_os_raise (core/t_os/t_os.h) and poll with t_os_flag_take. _(fix: `none`)_ | - |
| `T-L1-NO-TENTATIVE-DEF` | `L1` | Tentative object definition (Rule 8.18) or explicit extern declaration inside a .c file (Rule 8.19). | Move extern object/function declarations into the slice .h header, and replace tentative definitions with a single initialized definition in one .c file. _(fix: `none`)_ | - |
| `T-L1-OBJ-MACRO-ENUM` | `L1` | Object-like macro constant in Tier 0 C; use an anonymous enum or a typed const object. | (1) enum { K = 64 }; for counts/sizes/discriminants within [-32768, 32767]; (2) wider values: 'extern const t_u32 K;' + .c definition for a header export, block or file 'static const t_u32' when file-private; (3) floats/64-bit: t_const; (4) X-macros: tartarus gen table; (5) case labels/array bounds need an enum (compose 16-bit-safe operands above 32767); (6) MMIO lvalues wait for CP 12.15; (7) cast to (t_u32) at unsigned use sites, never in the enumerator; (8) ARRAY_LEN -> sizeof(a) / sizeof((a)[0]). _(fix: `none`)_ | - |
| `T-L1-PARAMS` | `L1` | Function has more than 6 parameters. | Group related parameters into a validated struct. _(fix: `none`)_ | - |
| `T-L1-PP-ALLOWLIST` | `L1` | Preprocessor directive or macro body outside the Tier 0 allow-list. | Replace the variant with its mechanism: lane types from tartarus gen lanetypes, the sync backend from the lane registry, per-lane implementations from manifest source_when (one backend source per lane), CBMC hooks from the injected tartarus_cprover.h, C++ linkage from the export .hpp, compile-time checks from manifest static_checks. _(fix: `none`)_ | - |
| `T-L1-PROVENANCE-STAMP` | `L1` | Line 1 of .h/.c file is missing the required @tartarus-file provenance stamp, or its mem= differs from the manifest's memory. | Add line 1: /* @tartarus-file version=0.3.0 schema=1 env=<env> mem=<mem> */ (schema_version 2 manifests: schema=2 ... compliance=<portable\|non_portable profile=<tier> reason=<why>>; a schema=1 stamp there means run tartarus upgrade). _(fix: `machine`)_ | - |
| `T-L1-PTR-DEPTH` | `L1` | Pointer indirection depth exceeds 2 levels (e.g., T ***). | Limit pointer depth to <= 2 or wrap handles in structs. _(fix: `none`)_ | - |
| `T-L1-PUBLIC-DOC` | `L1` | Exported header function or typedef struct/enum lacks a /* ... */ contract comment immediately above it. | Add a /* ... */ comment directly above the declaration describing behavior and return values. _(fix: `none`)_ | - |
| `T-L1-PURE-GLOBALS` | `L1` | Mutable global or static local variable used in 'pure' concurrency mode. | Move state into a caller-owned context struct or mark read-only tables 'const'. _(fix: `none`)_ | - |
| `T-L1-QUARANTINE-COMPLEXITY` | `L1` | foreign_quarantine function exceeds thin-shell cyclomatic complexity cap. | Move branching logic into a Tartarus C89 core slice. _(fix: `none`)_ | - |
| `T-L1-QUARANTINE-FUNC-LEN` | `L1` | foreign_quarantine function exceeds thin-shell line limit. | Move computational logic into a verified C89 slice. _(fix: `none`)_ | - |
| `T-L1-QUARANTINE-LOC` | `L1` | foreign_quarantine thin shell exceeds logical LOC cap. | Extract pure logic into a Tartarus C89 core slice and keep only minimal adapter glue here. _(fix: `none`)_ | - |
| `T-L1-QUARANTINE-UNJUSTIFIED` | `L1` | foreign_quarantine slice has no statically detected non-C89, OS, GNU, or C++ dependency. | Change triage to 'tartarus_core' or 'extract_core' and verify across all 19 gates. _(fix: `none`)_ | - |
| `T-L1-RELAXED-PUBLISH` | `L1` | Atomic store or read-modify-write without release order publishes an earlier non-atomic write to shared data that a reader acquires. | Use t_atomic_u32_store_release (or the _acqrel read-modify-write; memory_order_release in C11 code) for the flag that publishes the data. _(fix: `none`)_ | - |
| `T-L1-RESOURCE-FLOW` | `L1` | C23: something that was taken is not given back once on every path, or is used after it was given back. | Give it back once on every path, error paths included, or hand it to the caller through an out-parameter or the return value. Do not use it afterwards. _(fix: `none`)_ | - |
| `T-L1-RESOURCE-UNDECLARED` | `L1` | A public header offers a function that hands something out or takes it back, and no @tartarus-resource declaration names it. | Declare the pair in a comment of the header: @tartarus-resource acquire=<functions> release=<functions> ok=<the status that means success>; key=, lock= or object= names the parameter that ties the calls together where the handle does not. _(fix: `none`)_ | - |
| `T-L1-RESULT-IGNORED` | `L1` | C23: the value that a function returns is thrown away without a (void) cast. | Check the returned _status_t or value first (handle errors); use (void) only for results that carry no information. _(fix: `suggested`)_ | - |
| `T-L1-RUNTIME-PRIVATE` | `L1` | A slice or its test names a symbol that the runtime of a bare lane (DOS, LEON3) keeps to itself. | Use what include/tartarus*.h declares; to end a test, return its status from main. _(fix: `none`)_ | - |
| `T-L1-SAFETY-COMMENT` | `L1` | Explicit pointer cast or pointer arithmetic lacks a nearby /* SAFETY: ... */ comment. | Prefer buf[idx] indexing, or add /* SAFETY: ... */ on the same line or within 2 lines above. _(fix: `none`)_ | - |
| `T-L1-STACK-CALLGRAPH` | `L1` | Worst-case cumulative stack depth along a call chain exceeds the profile, manifest, or lane stack budget (or is unbounded). | Reduce local stack frames along the reported call chain, pass caller-owned buffers, or flatten deep call paths to stay within the stack ceiling. _(fix: `none`)_ | - |
| `T-L1-STACK-FRAME` | `L1` | Function local stack variables exceed 2048 bytes in freestanding mode. | Move large local buffers to caller-owned arguments or static storage (in tests). _(fix: `none`)_ | - |
| `T-L1-STATIC-CHECK` | `L1` | Manifest static check failed. | Fix the layout or the type, or correct the manifest entry. _(fix: `none`)_ | - |
| `T-L1-SUPPRESSION` | `L1` | A suppression marker (cppcheck-suppress, NOLINT, #pragma GCC/clang diagnostic, #pragma warning) or an attribute that switches a sanitizer off (no_sanitize) is in a slice. | Delete the marker and fix the code it hid, or leave the finding visible. _(fix: `none`)_ | - |
| `T-L1-TAGGED-UNION` | `L1` | Unions are permitted only inside a tagged-variant struct with guarded reads and paired tag stores (replaces Disapplied Rule 19.2). | Wrap the union as the second field of a struct immediately after an enum or t_u8/t_u16 tag (no bit-fields), guard every payload read with switch(v.tag) or if(v.tag == ...), and set v.tag in the same compound statement as every payload store. _(fix: `none`)_ | - |
| `T-L1-TEXT-ASCII` | `L1` | A character that is not ASCII stands outside comments and quoted text. | Write the name, number or sign in plain ASCII. _(fix: `none`)_ | - |
| `T-L1-TEXT-UTF8` | `L1` | A text of the slice holds bytes that are no UTF-8. | Save the file as UTF-8. A string that needs these bytes spells them, as in "\351". _(fix: `none`)_ | - |
| `T-L1-THREAD-CREATE` | `L1` | Thread creation bypasses the start-up pool policy (Dir 5.3). | Initialize the pool at start-up with t_threads_init and dispatch work with t_threads_start. _(fix: `none`)_ | - |
| `T-L1-TIER0-U64OPT` | `L1` | A Tier 0 (portable) slice includes tartarus_u64opt.h. | Remove #include "tartarus_u64opt.h" and use opaque t_u64 for Tier 0, or declare compliance: c89_lp64 in tartarus.json. _(fix: `none`)_ | - |
| `T-L1-U64-OPAQUE` | `L1` | Code outside core/t_u64 depends on the t_u64 representation (member access, cast, operator or sizeof). | use `t_u64_add` etc.: the t_u64_* API (t_u64_add, t_u64_sub, t_u64_cmp, t_u64_eq, t_u64_lo, t_u64_hi); only pass, return and assign whole t_u64 values. _(fix: `none`)_ | - |
| `T-L1-UNICODE-BIDI` | `L1` | A text of the slice holds a character that shows as nothing or that moves other text: a control character other than a tab and a line end, a line separator (U+2028, U+2029), or one that Unicode calls Bidi_Control or Default_Ignorable_Code_Point, such as U+202E, U+200B and U+00AD. | Delete the character, or say in visible ASCII text what it is for. A string that needs it spells its bytes, as "\342\200\256" for U+202E. _(fix: `none`)_ | - |
| `T-LINT-COMPILE` | `L1` | A file does not compile, so tartarus-lint could not judge all of it (CP 9.13f). | Fix the compiler error first; the lint rules then see the whole file. _(fix: `none`)_ | - |
| `T-LINT-ERROR` | `L1` | tartarus-lint crashed, timed out, refused its arguments or exited non-zero without diagnostic output. | Inspect the stderr message and verify include paths in tartarus.json. _(fix: `none`)_ | - |
| `T-LINT-PARSE` | `L1` | Failed to parse JSON output from tartarus-lint. | Check tartarus-lint stderr or run 'tartarus doctor'. _(fix: `none`)_ | - |
| `T-M25-D4-13` | `L1` | Something that was taken is not given back once on every path, or is used after it was given back (Dir 4.13). | Give it back once on every path, error paths included, or hand it to the caller through an out-parameter or the return value. Do not use it afterwards. _(fix: `none`)_ | CWE-762 (M), CWE-772 (T), CWE-775 (T), CWE-825 (T), CWE-1341 (T) |
| `T-M25-D4-14` | `L1` | External input reaches a sensitive operation without validation (Dir 4.14). | Validate against the buffer capacity or documented range before use, with a dominating comparison or a declared taint_sanitizers function. _(fix: `none`)_ | CWE-120 (T), CWE-129 (T), CWE-805 (T) |
| `T-M25-D4-15` | `L1` | Floating-point boundary operation lacks a dominating guard (Dir 4.15). | Guard the floating-point divisor against zero, test domain-limited call arguments against the function domain, or test float-to-integer inputs against both lower and upper bounds before converting. _(fix: `none`)_ | CWE-369 (T), CWE-681 (T) |
| `T-M25-D4-5` | `L1` | Two identifiers have look-alike spellings (Dir 4.5). | Rename one identifier so the names differ by a whole word. _(fix: `none`)_ | - |
| `T-M25-D4-6` | `L1` | A declaration uses a basic integer type instead of a sized typedef (Dir 4.6). | Declare it with a sized typedef from tartarus_types.h (t_u8, t_i8, t_u16, t_i16, t_u32, t_i32) or the t_u64 API for 64-bit values; plain char stays for text. _(fix: `suggested`)_ | - |
| `T-M25-D4-8` | `L1` | A unit sees a struct or union complete but only handles pointers to it (Dir 4.8). | Split the header: <slice>.h keeps 'typedef struct x_s x_t;' and the functions, <slice>_impl.h defines 'struct x_s { ... };', and only the units that touch members, sizeof or storage include <slice>_impl.h. _(fix: `none`)_ | - |
| `T-M25-OS-CONFINE` | `L1` | A Tier 0 file uses an OS interface outside core/t_os, or anything from <stdio.h> or <time.h> (CP 8.21). | Write through core/t_host (t_host_out, t_host_write_file, t_host_read_file) or call core/t_os (t_os_*) over t_bytes_t buffers and t_os status codes; only core/t_os includes OS headers or reads errno. _(fix: `none`)_ | CWE-119 (M), CWE-120 (M), CWE-121 (M), CWE-122 (M), CWE-123 (M), CWE-124 (M), CWE-125 (M), CWE-126 (M), CWE-127 (M), CWE-129 (M), CWE-131 (M), CWE-134 (M), CWE-680 (M), CWE-787 (M), CWE-788 (M) |
| `T-M25-R10-2` | `L1` | Arithmetic on a character value outside the digit and letter offset forms (Rule 10.2). | Keep byte data in t_u8 and cast character constants to it ((t_u8)'0'); convert a digit or letter with c - '0', c - 'a' or c - 'A'; or map values through a lookup table ("0123456789"[d]). _(fix: `none`)_ | - |
| `T-M25-R10-5` | `L1` | Explicit cast to an essential type that cannot carry the value's meaning (Rule 10.5). | Turn a Boolean into a number with a choice (b == T_TRUE) ? 1U : 0U and a number into a Boolean with a comparison (x != 0U); map other values into an enum with a switch or lookup table. _(fix: `none`)_ | - |
| `T-M25-R11-1` | `L1` | Conversion between a function pointer and another type (Rule 11.1). | Keep each function-pointer object or table to one function-pointer type whose signature matches every function stored in it; pass data through a typed argument instead of converting the function pointer. _(fix: `none`)_ | CWE-119 (M), CWE-680 (M), CWE-822 (M) |
| `T-M25-R11-11` | `L1` | A condition or logical operator tests a pointer implicitly. | Compare the pointer with NULL using != or ==. _(fix: `machine`)_ | - |
| `T-M25-R11-2` | `L1` | Conversion to or from a pointer whose pointed-to type is not complete (Rule 11.2). | Keep an opaque handle in its own pointer type end to end; only the slice that defines the structure converts or reads it. _(fix: `none`)_ | CWE-119 (M), CWE-680 (M), CWE-822 (M) |
| `T-M25-R11-4` | `L1` | Conversion between a pointer and an arithmetic value. | Use a linker-placed register struct for MMIO, a fixmap window for discovered devices, a handle or index for identity, or a t_bytes_t view for hashing or printing. _(fix: `none`)_ | CWE-119 (M), CWE-587 (M,T), CWE-680 (M), CWE-822 (M) |
| `T-M25-R12-5` | `L1` | sizeof is applied to a parameter declared as an array (Rule 12.5). | Pass the length with the pointer (a t_u32 count or a t_bytes_t) and use it in place of sizeof. _(fix: `none`)_ | - |
| `T-M25-R13-2` | `L1` | The result of an expression depends on which operand runs first (Rule 13.2). | Do one step per statement: store the first value in a local variable, then use that local in the next expression. _(fix: `none`)_ | - |
| `T-M25-R14-1` | `L1` | Loop counter with floating type (Rule 14.1). | Count iterations with an integer (t_u32) and compute the floating value from the count inside the loop (x = start + ((double)i * step)). _(fix: `none`)_ | - |
| `T-M25-R17-12` | `L1` | Function named without a call or a preceding & (Rule 17.12). | Write &name to take the function's address, or call it with an argument list. _(fix: `none`)_ | - |
| `T-M25-R17-13` | `L1` | const or volatile on a function type (Rule 17.13). | Delete the qualifier; where the pointer must not change, qualify the pointer: name its type (typedef step_fn *step_t; const step_t p) or write step_fn *const p. _(fix: `machine`)_ | - |
| `T-M25-R17-7` | `L1` | Non-void function return value discarded without an explicit (void) cast (Rule 17.7, Dir 4.7). | Check the returned _status_t or value first (handle errors); use (void) only for results that carry no information. _(fix: `suggested`)_ | CWE-252 (T) |
| `T-M25-R18-2` | `L1` | Pointer subtraction between pointers not provably into the same array (Rule 18.2). | Replace pointer subtraction with integer array indices or offsets into the same array, or pass a base pointer and index instead of two independent pointers. _(fix: `none`)_ | CWE-469 (T) |
| `T-M25-R18-3` | `L1` | Relational comparison between pointers not provably into the same object (Rule 18.3). | Replace address ordering with integer array indices or t_pool handles instead of comparing pointer addresses. _(fix: `none`)_ | - |
| `T-M25-R18-6` | `L1` | Address of an automatic object escapes its lifetime (Rule 18.6). | Pass caller-supplied storage as a parameter (Q20) or return an index/handle instead of an automatic object's address. _(fix: `none`)_ | CWE-562 (T) |
| `T-M25-R18-9` | `L1` | Array of a temporary value converted to a pointer (Rule 18.9). | Store the structure or union value in a local object first, then index or pass the local object's array member. _(fix: `none`)_ | CWE-562 (M) |
| `T-M25-R19-1` | `L1` | Overlapping storage in a copy or record assignment (Rule 19.1). | Use separate storage or a temporary. If overlap is intended for a byte copy, use memmove. _(fix: `suggested`)_ | - |
| `T-M25-R19-3` | `L1` | Union member read after a different member was stored (Rule 19.3). | Keep reading the member that was last stored, or use the tagged-union pattern (checked tag on every read). _(fix: `none`)_ | - |
| `T-M25-R2-6` | `L1` | A label that nothing jumps to (Rule 2.6). | Delete the label, or restore the goto that should reach it. _(fix: `none`)_ | - |
| `T-M25-R2-8` | `L1` | An object that nothing uses (Rule 2.8). | Delete the definition and its declarations, or use the object. An object meant for other slices is declared in the public header. _(fix: `none`)_ | - |
| `T-M25-R20-1` | `L1` | An include appears after program text in the same file (Rule 20.1). | Group includes before the first declaration in each source and header. _(fix: `none`)_ | - |
| `T-M25-R20-15` | `L1` | #define or #undef of a reserved name (Rule 20.15). | Use a macro name of your own without a leading underscore. For a feature-test macro, ask the capability probe (arch/<lane>/os_decls.json, core/t_os), never define it. _(fix: `none`)_ | - |
| `T-M25-R20-2` | `L1` | A header name contains a quote, backslash or comment opener (Rule 20.2). | Use portable names and single forward slashes between directories. _(fix: `none`)_ | - |
| `T-M25-R20-6` | `L1` | A directive occurs inside a macro argument (Rule 20.6). | Choose the value outside the invocation and pass it as one argument. _(fix: `none`)_ | - |
| `T-M25-R20-8` | `L1` | A conditional directive evaluates to a value outside 0 and 1 (Rule 20.8). | Use an explicit comparison in #if and #elif expressions. _(fix: `none`)_ | - |
| `T-M25-R21-15` | `L1` | memcpy, memmove or memcmp given pointers to different types (Rule 21.15). | Pass two pointers to the same type; move a record to or from bytes field by field, through an accessor or a pack and an unpack function. _(fix: `none`)_ | - |
| `T-M25-R21-18` | `L1` | A string.h count is zero or exceeds an object's available bytes (Rule 21.18). | Pass a positive count no larger than the available bytes at each pointer. _(fix: `none`)_ | - |
| `T-M25-R21-19` | `L1` | A library result reaches a pointer that allows writes, or is written through (Rule 21.19). | Use a pointer to const and make a private copy before editing. _(fix: `suggested`)_ | - |
| `T-M25-R21-20` | `L1` | A library result is used after a later call that may have overwritten it (Rule 21.20). | Copy the data before the next call or reacquire the pointer before use. _(fix: `none`)_ | - |
| `T-M25-R22-2` | `L1` | free or realloc is given memory that no allocator returned, or that is already released (Rule 22.2). | Release only the pointer the allocator returned, once, and set it to NULL afterwards. _(fix: `none`)_ | CWE-119 (M), CWE-401 (M), CWE-415 (M), CWE-416 (M), CWE-590 (M), CWE-680 (M), CWE-761 (M), CWE-762 (M), CWE-763 (M), CWE-825 (M) |
| `T-M25-R22-4` | `L1` | A write targets a read-only stream (Rule 22.4). | Choose an output mode appropriate for the file or remove the write. _(fix: `none`)_ | - |
| `T-M25-R22-5` | `L1` | An expression accesses the contents of a FILE (Rule 22.5). | Pass the pointer to a stream function and keep the object opaque. _(fix: `none`)_ | - |
| `T-M25-R22-6` | `L1` | A pointer is used after its stream was closed (Rule 22.6). | Move the use before fclose or assign a fresh pointer first. _(fix: `none`)_ | - |
| `T-M25-R4-1` | `L1` | Text follows a numeric escape inside a literal (Rule 4.1). | Check the intended digits. Split the string or encode the next character as another escape. _(fix: `suggested`)_ | - |
| `T-M25-R5-1` | `L1` | An external name exceeds the lane limit or shares its significant prefix with another name (Rule 5.1). | Keep the slice prefix and shorten the suffix so each external name is unique within the lane limit. _(fix: `none`)_ | - |
| `T-M25-R5-10` | `L1` | A declaration uses a name reserved for the compiler or the C library (Rule 5.10). | Include the standard header when the library's own name is meant; otherwise pick a name with the slice's prefix and no leading underscore. _(fix: `none`)_ | - |
| `T-M25-R6-3` | `L1` | A union member is a bit-field (Rule 6.3). | Use a whole unsigned field with masks or move the bit-field to a struct. _(fix: `none`)_ | - |
| `T-MISRA-10.3` | `L1` | Implicit narrowing or signedness-changing assignment conversion. | Check the value fits, then cast it to the target type; tartarus fix --apply adds the cast when the target and operand are unambiguous. _(fix: `machine`)_ | - |
| `T-MISRA-10.4` | `L1` | Binary operator mixes mismatched essential types (e.g. signed vs unsigned). | Cast or declare both operands with the exact same essential type before operating. _(fix: `none`)_ | - |
| `T-MISRA-10.8` | `L1` | Composite expression cast directly to a wider or different essential type. | Compute the composite expression in a typed local variable before casting. _(fix: `none`)_ | - |
| `T-MISRA-15.4` | `L1` | Loop has multiple early exit statements (break or goto). | Fold exit conditions into the loop's while/for predicate or a single status variable. _(fix: `none`)_ | - |
| `T-MISRA-15.6` | `L1` | Body of if/else/for/while is not enclosed in braces. | Wrap the body in { }; tartarus fix --apply does it when the body is one plain statement. _(fix: `machine`)_ | - |
| `T-MISRA-15.7` | `L1` | if / else-if chain lacks a terminating else branch. | End the chain with 'else { ... }'; tartarus fix proposes an empty one: decide what it should do. _(fix: `suggested`)_ | - |
| `T-MISRA-17.8` | `L1` | Function parameter variable is modified directly inside the function body. | Copy the parameter into a local variable and mutate the local instead. _(fix: `none`)_ | - |
| `T-STAMP-TIER-MISMATCH` | `L1` | A file's schema=2 provenance stamp disagrees with the manifest's compliance tier. | Make line 1 match tartarus.json: compliance=portable for a portable slice, or compliance=non_portable profile=<compliance> reason=<why> otherwise ('tartarus fix --apply' writes it for a missing stamp). _(fix: `none`)_ | - |
| `T-STAMP-UNJUSTIFIED` | `L1` | A file is stamped non_portable, but nothing in it needs the stamped profile. | Restamp the file compliance=portable and move it to a portable slice, or use the construct the profile exists for; the message names the scanner class found and the minimum evidence. _(fix: `none`)_ | - |

## Layer L2 (12 rules)

| Rule ID | Layer | Cause | Fix | CWE |
| :--- | :--- | :--- | :--- | :--- |
| `T-L2-DOS-ASSERT` | `L2` | t_assert failed at runtime inside FreeDOS. | Check 16-bit int overflow, UL constant suffixes, and pointer/size assumptions. _(fix: `none`)_ | CWE-617 (T) |
| `T-L2-DOS-CANARY` | `L2` | JPL Rule 10 memory canary corruption detected on DOS exit. | Audit array indexing and buffer bounds; run ASan/UBSan to pinpoint the OOB write. _(fix: `none`)_ | CWE-787 (T) |
| `T-L2-DOS-COMPILE` | `L2` | Open Watcom (wcc/wcc386) failed to compile the slice for DOS. | Use t_u32/t_i32 and UL suffixes for constants > 65535; check Open Watcom compiler errors. _(fix: `none`)_ | - |
| `T-L2-DOS-CRASH` | `L2` | DOS test binary crashed before emitting T_DOS_EXIT. | Check local array sizes in tests and production functions; keep stack frames <= 2048 B. _(fix: `none`)_ | - |
| `T-L2-DOS-FAULT` | `L2` | A CPU fault (divide error, INT 0) stopped the 16-bit DOS binary. | Guard the divisor at the reported line: check it is non-zero (and that the quotient fits 16 bits) before dividing. _(fix: `none`)_ | CWE-369 (T) |
| `T-L2-DOS-LINK` | `L2` | Open Watcom wlink failed to link DOS executable. | Ensure all referenced symbols are defined in slice sources or declared deps. _(fix: `none`)_ | - |
| `T-L2-DOS-RUNTIME` | `L2` | DOS test binary exited with a non-zero exit code. | Inspect the failing test case for 16-bit integer width or signedness differences. _(fix: `none`)_ | - |
| `T-L2-DOS-TIMEOUT` | `L2` | FreeDOS QEMU execution timed out. | Reduce local stack frame sizes (<= 2048 B) and verify loop bounds. _(fix: `none`)_ | - |
| `T-L2-DOS16-LINK` | `L2` | A 16-bit DOS link left a symbol undefined; the lane fails instead of retrying in 32-bit mode. | Define the symbol in the slice or a declared dependency; if it belongs to the C library, report it: the image may lack a 16-bit library. _(fix: `none`)_ | - |
| `T-L2-FLOPPY` | `L2` | Failed to prepare FreeDOS boot floppy image. | Verify /opt/tartarus/dos/freedos-boot.img exists in the container ('tartarus doctor'). _(fix: `none`)_ | - |
| `T-L2-IMAGE` | `L2` | Failed to inject TEST.EXE onto the FreeDOS floppy image via mtools. | Ensure mcopy is installed and executable size fits on the 1.44 MB floppy. _(fix: `none`)_ | - |
| `T-L2-SETUP` | `L2` | Failed to create temporary DOS build directory. | Verify container /tmp is writable. _(fix: `none`)_ | - |

## Layer L3 (13 rules)

| Rule ID | Layer | Cause | Fix | CWE |
| :--- | :--- | :--- | :--- | :--- |
| `T-L3-KERNEL-ASM` | `L3` | A real-kernel lane failed to assemble the slice's isolated assembly or an OS-call thunk (CP 7.13d). | Fix the reported assembler error; a generated thunk is regenerated with go generate ./internal/osgen. _(fix: `none`)_ | - |
| `T-L3-KERNEL-BOOT` | `L3` | A real-kernel lane's kernel did not start the guest init (CP 7.13d). | Run 'tartarus doctor' (doc-kernel-<row>) and read the console lines in the message. _(fix: `none`)_ | - |
| `T-L3-KERNEL-COMPILE` | `L3` | A real-kernel lane failed to build a static test program or the guest init (CP 7.13d). | Fix the reported compiler or linker error; run 'tartarus doctor' if the row's static C library is missing. _(fix: `none`)_ | - |
| `T-L3-KERNEL-RUNTIME` | `L3` | A test program failed on a real-kernel lane: an unexpected exit status, an assert, or a signal (CP 7.13d). | Compare with the user-mode lane of the same CPU: a failure only here points at an OS-call thunk or at a kernel behaviour the user-mode emulator models differently. _(fix: `none`)_ | - |
| `T-L3-KERNEL-TIMEOUT` | `L3` | A test program did not report its end on a real-kernel lane: the boot ran over its budget or ended early (CP 7.13d). | Check loop bounds and blocking calls in the named test program; the message holds the last lines of its output and of the console. _(fix: `none`)_ | - |
| `T-L3-SETUP` | `L3` | Failed to create temporary SPARC build directory. | Verify container /tmp is writable. _(fix: `none`)_ | - |
| `T-L3-SPARC-ASM` | `L3` | Failed to assemble LEON3 crt0.S startup/trap table. | Run 'tartarus doctor' to verify sparc64-linux-gnu-gcc. _(fix: `none`)_ | - |
| `T-L3-SPARC-ASSERT` | `L3` | t_assert failed at runtime on big-endian 32-bit SPARC. | Audit byte-order / endianness logic; avoid host-endian casts. _(fix: `none`)_ | - |
| `T-L3-SPARC-BOOT` | `L3` | LEON3 QEMU kernel crashed before emitting T_LEON3_EXIT. | Check stack usage and pointer validity. _(fix: `none`)_ | - |
| `T-L3-SPARC-COMPILE` | `L3` | SPARC V8 cross-compiler failed to build the slice. | Fix the reported SPARC compiler error or warning. _(fix: `none`)_ | - |
| `T-L3-SPARC-RUNTIME` | `L3` | SPARC test binary exited with a non-zero exit code. | Check endianness and 32-bit word assumptions. _(fix: `none`)_ | - |
| `T-L3-SPARC-TIMEOUT` | `L3` | SPARC QEMU execution timed out. | Check loop bounds and test termination. _(fix: `none`)_ | - |
| `T-L3-SPARC-TRAP` | `L3` | Bare-metal LEON3 hardware trap fired (e.g., UNALIGNED_ACCESS). | Never cast unaligned t_u8* buffers to t_u32*; assemble words byte-by-byte. _(fix: `none`)_ | - |

## Layer L4 (40 rules)

| Rule ID | Layer | Cause | Fix | CWE |
| :--- | :--- | :--- | :--- | :--- |
| `T-ASM-FRAME` | `L4` | An assembly function does not keep to the frame that asm_writes states for it. | State a size that holds all that the function uses behind the pointer, or repair the function. Where no size can say it, give the prover a C model (formal_models) in place of the frame. _(fix: `none`)_ | - |
| `T-L4-ASAN-UBSAN` | `L4` | AddressSanitizer, LeakSanitizer, UBSan, or unsigned-integer-overflow tripped. | For intentional mod-2^32 wraparound or bit rotation, use t_wrap_add_u32 / t_wrap_sub_u32 / t_wrap_mul_u32 / t_rotl_u32 / t_rotr_u32 from tartarus.h. _(fix: `none`)_ | CWE-121 (T), CWE-125 (T), CWE-126 (T), CWE-190 (T), CWE-787 (T) |
| `T-L4-ASM-CALL-CLIFF` | `L4` | A marked hot function branches to an out-of-line runtime helper. | Use operations that compile to inline instructions on the named lane. _(fix: `none`)_ | - |
| `T-L4-ASM-FUSED-OP` | `L4` | A disassembled function contains a fused multiply-add instruction. | Build with -ffp-contract=off and never call fma(); keep the multiply and the add as separate rounded operations. _(fix: `none`)_ | - |
| `T-L4-ASM-INSPECT` | `L4` | A hot function could not be inspected on a verification lane. | Check the compiler or disassembler output for the named source and lane. _(fix: `none`)_ | - |
| `T-L4-ASM-LANDING` | `L4` | A global function of an x86_64 assembly file does not begin with the landing mark. | Write endbr64 as the first instruction after the label of every global function in the file; keep data in .rodata or .data. _(fix: `none`)_ | - |
| `T-L4-BENCH-REGRESSION` | `L4` | The candidate benchmark falls below its locked oracle throughput ratio. | Use the candidate and oracle medians to reproduce and investigate the slowdown. _(fix: `none`)_ | - |
| `T-L4-BENCH-RUN` | `L4` | The export benchmark could not complete. | Inspect the reported error and rerun tartarus bench on the slice. _(fix: `none`)_ | - |
| `T-L4-CLANG-O0` | `L4` | Clang -O0 compile or test execution failed. | Fix the reported Clang error or failing test assertion. _(fix: `none`)_ | - |
| `T-L4-CLANG-O2` | `L4` | Clang -O2 -fstrict-aliasing compile or test execution failed. | Eliminate UB and strict-aliasing violations. _(fix: `none`)_ | - |
| `T-L4-COVERAGE-COMPILE` | `L4` | Failed to compile slice with clang-20 coverage instrumentation. | Fix the reported Clang compile error. _(fix: `none`)_ | - |
| `T-L4-COVERAGE-EMPTY` | `L4` | llvm-cov reported zero functions or executable lines for slice production sources. | Ensure tartarus.json 'sources' lists real .c files called by tests. _(fix: `none`)_ | - |
| `T-L4-COVERAGE-EXPORT` | `L4` | llvm-cov-20 failed to export coverage summary. | Run 'tartarus doctor' to verify llvm-cov-20. _(fix: `none`)_ | - |
| `T-L4-COVERAGE-FN` | `L4` | Production function coverage is below the required 100.0%. | Add test cases in tests/*.c exercising every uncovered function listed in the diagnostic. _(fix: `none`)_ | - |
| `T-L4-COVERAGE-LINE` | `L4` | Production line coverage is below the required 85.0%. | Add tests covering invalid arguments, boundary sizes, and error returns until >= 85.0%. _(fix: `none`)_ | - |
| `T-L4-COVERAGE-PARSE` | `L4` | Failed to parse JSON output from llvm-cov-20. | Verify llvm-cov-20 version in the container via 'tartarus doctor'. _(fix: `none`)_ | - |
| `T-L4-COVERAGE-PROFDATA` | `L4` | llvm-profdata-20 failed to merge .profraw coverage profile. | Ensure tests return cleanly from main() without calling _exit(). _(fix: `none`)_ | - |
| `T-L4-COVERAGE-RUN` | `L4` | Coverage-instrumented test binary exited non-zero. | Fix failing test assertions. _(fix: `none`)_ | - |
| `T-L4-DIFF-DIVERGENCE` | `L4` | Cross-architecture Differential Execution trace or exit code diverged. | Eliminate host-endian, 16-bit vs 32-bit int width, uninitialized-byte, or evaluation-order differences (two calls in one expression that share state). _(fix: `none`)_ | CWE-190 (T), CWE-198 (T) |
| `T-L4-GCC-ANALYZER` | `L4` | GCC -fanalyzer detected a static bug (double-free, use-after-free, leak, or null dereference). | Fix the reported memory lifetime, double-free, or null-dereference defect at the cited file:line. _(fix: `none`)_ | CWE-415 (T) |
| `T-L4-GCC-O0` | `L4` | GCC -O0 compile or test execution failed. | Fix the reported GCC error or failing test assertion. _(fix: `none`)_ | - |
| `T-L4-GCC-O2` | `L4` | GCC -O2 -fstrict-aliasing compile or test execution failed. | Avoid type-punning pointer casts; use byte reads or memcpy. _(fix: `none`)_ | - |
| `T-L4-HANDLE-LEAK` | `L4` | A test program ended with t_os handles still open. | close each handle on every path, or end with t_os_fini/t_os_halt and check its status; a test that halts with handles open on purpose declares open_at_halt in its manifest _(fix: `none`)_ | CWE-762 (M) |
| `T-L4-MSAN` | `L4` | MemorySanitizer detected a read of uninitialized memory. | Deterministically initialize every local variable, struct, and array before reading. _(fix: `none`)_ | CWE-457 (T) |
| `T-L4-MUSL` | `L4` | musl-gcc strict C89 compile or test execution failed. | Remove any glibc-only headers or extensions and fix test failures. _(fix: `none`)_ | - |
| `T-L4-NEGPROBE-PASSED` | `L4` | A negative probe passed: the gate it names is blind to the fault the probe injects. | Find out why the gate missed the probe (wrong flags, a sanitizer that is off, an optimised-away fault) and fix the gate or lane; editing the locked probe needs 'tartarus amend'. _(fix: `none`)_ | - |
| `T-L4-NEGPROBE-SKIPPED` | `L4` | A negative probe names a gate that does not run for this slice, so it cannot prove anything. | Move the probe to an L4 gate the tier matrix keeps for this compliance tier (see 'tartarus explain --tiers'), or add the x86_64 assembly variant the native lanes need; editing the locked probe needs 'tartarus amend'. _(fix: `none`)_ | - |
| `T-L4-NEGPROBE-WRONG-CLASS` | `L4` | A negative probe failed with a different fault_class than it expects. | Read the gate output in the message: fix the probe so it reaches the fault (it must compile with the slice sources), or amend the contract if the expected class was wrong. _(fix: `none`)_ | - |
| `T-L4-SETUP` | `L4` | Failed to create temporary Layer 4 build directory. | Verify container /tmp is writable. _(fix: `none`)_ | - |
| `T-L4-SIZE-BUDGET` | `L4` | A linked section or memory region exceeds its byte budget. | Reduce the measured size or raise the budget with a reason. _(fix: `none`)_ | - |
| `T-L4-SIZE-MEASURE` | `L4` | A linked artifact or configured memory region could not be measured. | Inspect the lane artifact and check that the region is declared in the lane's linker script. _(fix: `none`)_ | - |
| `T-L4-SPILL-COMPILE` | `L4` | The L4-spill program did not compile, link or take its fault redirection (CP 7.19). | Fix the compiler or linker error the message quotes; the workload includes its generated instances' headers and links t_spill through spill.deps. _(fix: `none`)_ | - |
| `T-L4-SPILL-DIVERGENCE` | `L4` | Paging changed what a container does: a minimum-cache or spill-fault run of its L4-spill workload differs from the all-resident run, or left the container inconsistent (CP 7.19). | Read the first differing T_DIFF line the message names and the generated spill glue (write_frame, read_frame) or the page cache around it; a permanent fault must leave every acknowledged value readable. _(fix: `none`)_ | - |
| `T-L4-SPILL-NO-WORKLOAD` | `L4` | A paged pool or vec slice declares no L4-spill workload, or no spill dependency offers a fault backend (CP 7.19). | Add a spill block to tartarus.json: a workload, its generated minimum-cache and all-resident instances, and deps on ../t_spill (see core/t_pool and docs/manifest.md). _(fix: `none`)_ | - |
| `T-L4-SPILL-VACUOUS` | `L4` | An L4-spill run proved nothing: the minimum-cache run evicted no page, a fault never fired, or spilling was not available (CP 7.19). | Make the workload touch more pages than the minimum cache holds and reach the spill store after the paging probe; check doctor doc-spill when spilling is unavailable. _(fix: `none`)_ | - |
| `T-L4-TIMEOUT` | `L4` | Layer 4 test binary timed out after TestRunTimeout. | Reduce test iteration count or fix non-terminating loops. _(fix: `none`)_ | - |
| `T-L4-TSAN` | `L4` | ThreadSanitizer detected a data race or lock order violation. | Protect all shared state accesses with t_mutex_lock / t_mutex_unlock. _(fix: `none`)_ | CWE-366 (T), CWE-667 (T) |
| `T-L4-TYSAN` | `L4` | TypeSanitizer detected a strict-aliasing violation. | Use unsigned char / t_u8 byte accesses or memcpy instead of punning pointers. _(fix: `none`)_ | CWE-843 (T) |
| `T-L4-WIN-LLP64` | `L4` | Windows LLP64 (mingw-w64 / clang-msvc / clang-cl UCRT) check failed. | Never cast pointers to long, and fix any MSVC/mingw-w64 conversion warnings. _(fix: `none`)_ | - |
| `T-TEST-EXIT` | `L4` | A test program ended cleanly with a status other than the one its test_exit entry names. | Make the program end with the status test_exit names, or correct test_exit if the expectation is wrong. _(fix: `none`)_ | - |

## Layer L5 (11 rules)

| Rule ID | Layer | Cause | Fix | CWE |
| :--- | :--- | :--- | :--- | :--- |
| `T-L5-ASM-FRAME` | `L5` | Nothing says what an assembly function may write, or what is said does not fit its declaration. | Add the function to asm_writes with a size for each pointer that it writes through, make a pointer const that it only reads, or give the prover a C model (formal_models) where no size can say it. _(fix: `none`)_ | - |
| `T-L5-CBMC` | `L5` | CBMC formal verification found an assertion, bounds, pointer, or overflow counterexample. | Inspect the failing CBMC property/line; tighten defensive checks or adjust cbmc_unwind if unwinding assertions failed. Note: a GNU range designator ([a ... b] = v) in a harness is a known false-failure source in CBMC 6.6.0 (deferred to v0.5.0 Horkos work). _(fix: `none`)_ | CWE-617 (T) |
| `T-L5-CBMC-FRONTEND` | `L5` | CBMC's front end could not parse or convert a Tier 0 slice, so nothing was proved (a skip in other tiers). | Read the raw CBMC line in the message: rewrite the construct CBMC cannot read, or report a CBMC front-end bug with the line. _(fix: `none`)_ | - |
| `T-L5-CBMC-TIMEOUT` | `L5` | CBMC symbolic execution timed out after FormalTimeout (30s). | Keep loop-driving lengths concrete in formal_*.c (e.g. buf[8]), avoid 3-level nested loops, and use compositional harnesses for multi-dep slices. _(fix: `none`)_ | - |
| `T-L5-EMPTY-PROOF` | `L5` | A proof that says nothing: no input brings it to its end, or it checks nothing of the slice. | Assert what the function has to answer, return 0, and take back the assumption that no value meets, or the loop or exit before the end. _(fix: `none`)_ | - |
| `T-L5-EVERY-INPUT` | `L5` | An exported function fails for an input that its callers may give it. | Handle the value (NULL always), or state the duty of the caller: a t_assert at the start of the function that speaks only of its parameters. A function that needs another call first asks its own state and answers with a status. _(fix: `none`)_ | - |
| `T-L5-HANDLE-LEAK` | `L5` | CBMC found a path on which the program ends with a file it opened still open. | Close every handle on every path before the program ends (error paths included); end with t_os_fini and check its status. _(fix: `none`)_ | CWE-762 (M) |
| `T-L5-OOM` | `L5` | A CBMC program was killed (SIGKILL without a timeout): the check container ran out of memory. | Lower TARTARUS_L5_JOBS (1 runs the programs one at a time) or raise TARTARUS_SANDBOX_MEMORY, then run the check again. _(fix: `none`)_ | - |
| `T-L5-PROOF-GAP` | `L5` | An entry of proof_gaps is not true. | Take the entry back, or name the test that calls the function or the gate that checks it. _(fix: `none`)_ | - |
| `T-L5-SETUP` | `L5` | Failed to create temporary directory for CBMC. | Verify container /tmp is writable. _(fix: `none`)_ | - |
| `T-L5-UNREACHED` | `L5` | No proof reaches an exported function. | Add a harness that calls the function where it does its work. Only for what the prover cannot see (assembly, the operating system, other threads) name in proof_gaps what covers it instead. _(fix: `none`)_ | - |

## Layer Adopt (9 rules)

| Rule ID | Layer | Cause | Fix | CWE |
| :--- | :--- | :--- | :--- | :--- |
| `T-ADOPT-ASAN` | `Adopt` | AddressSanitizer detected a memory safety error in the adopted project. | Inspect the symbolized frame and fix the out-of-bounds, use-after-free, or stack-buffer bug in the adopted C code. _(fix: `none`)_ | - |
| `T-ADOPT-BUILD` | `Adopt` | Adopted project failed to compile or link inside the sandbox. | Inspect the compiler or linker error in the diagnostic message and confirm compile_commands.json flags and sandbox dependencies match the project. _(fix: `none`)_ | - |
| `T-ADOPT-CPP17-CONSUMER` | `Adopt` | Export-generated <slice>.hpp failed C++17 direct-include syntax verification inside the sandbox. | Inspect the C++17 compiler diagnostic on the exported header and ensure no C++-incompatible syntax or missing guards leak from the slice header. _(fix: `none`)_ | - |
| `T-ADOPT-FUZZ` | `Adopt` | Opt-in adopted fuzzing failed to build, crashed, or regressed against the recorded baseline. | Fix the crash or harness build error reported in the fuzz output and rerun tartarus adopt --fuzz <harness>. _(fix: `none`)_ | - |
| `T-ADOPT-LSAN` | `Adopt` | LeakSanitizer reported one or more memory leaks in the adopted project. | Free all heap allocations reported by LeakSanitizer before the test oracle exits. _(fix: `none`)_ | - |
| `T-ADOPT-ORACLE` | `Adopt` | Adopted project's upstream test_cmd exited with a non-zero status. | Fix the failing upstream test or adopted.test_cmd invocation inside the sandbox so it exits 0. _(fix: `none`)_ | - |
| `T-ADOPT-PASSENGER` | `Adopt` | A pre-C++17 passenger translation unit failed to compile or link under its recorded compdb flags. | Verify the passenger TU's recorded -std and include flags in compile_commands.json compile cleanly with g++ inside the sandbox. _(fix: `none`)_ | - |
| `T-ADOPT-RATCHET-REGRESSION` | `Adopt` | An adopted project's per-rule finding count or LSan leak count increased above its recorded shrink-only .tartarus-adopted.json baseline. | Fix the newly introduced leak or finding reported in the regression diagnostic and rerun tartarus adopt <dir>; the baseline tightens automatically as counts shrink. _(fix: `none`)_ | - |
| `T-ADOPT-UBSAN` | `Adopt` | UndefinedBehaviorSanitizer detected undefined behaviour in the adopted project. | Inspect the symbolized UBSan frame and guard the arithmetic, shift, or pointer operation that triggered undefined behaviour. _(fix: `none`)_ | - |

## Layer Build (4 rules)

| Rule ID | Layer | Cause | Fix | CWE |
| :--- | :--- | :--- | :--- | :--- |
| `T-BUILD-COMPILE` | `Build` | Sandbox compiler or archiver failed while building slice artifacts for the target lane. | Inspect the compiler diagnostic output and fix the source error before rebuilding. _(fix: `none`)_ | - |
| `T-BUILD-IO` | `Build` | Sandbox execution or artifact I/O failed during tartarus build. | Verify Docker is running, the Tartarus image is built, and the output directory is writable. _(fix: `none`)_ | - |
| `T-BUILD-MANIFEST` | `Build` | Slice manifest (tartarus.json) could not be loaded or validated for build. | Fix the manifest error reported in the message and re-run 'tartarus build'. _(fix: `none`)_ | - |
| `T-BUILD-UNSUPPORTED-TARGET` | `Build` | The slice compliance tier cannot build for the requested target lane. | Choose a compatible --target (such as --target native) or migrate the slice to a portable tier. _(fix: `none`)_ | - |

## Layer Cache (1 rules)

| Rule ID | Layer | Cause | Fix | CWE |
| :--- | :--- | :--- | :--- | :--- |
| `T-CACHE-AUDIT` | `Cache` | A sampled cache audit re-ran a reused result and got a different verdict. | The named entry was deleted; run the check again. A repeat means a key misses an input: report the kind, gate and key. _(fix: `none`)_ | - |

## Layer Docker (2 rules)

| Rule ID | Layer | Cause | Fix | CWE |
| :--- | :--- | :--- | :--- | :--- |
| `T-DOCKER-CLEANUP` | `Docker` | Failed to list or remove orphaned tartarus.ephemeral=true containers. | Ensure dockerd is reachable and run 'docker ps -a --filter label=tartarus.ephemeral=true'. _(fix: `none`)_ | - |
| `T-IMAGE-PULL` | `Docker` | The Tartarus sandbox image is missing locally and could not be pulled. | Start the Docker daemon and get online (the ghcr.io package must be public, or run 'docker login ghcr.io'); for a local build run 'TARTARUS_IMAGE=tartarus:dev make image'. _(fix: `none`)_ | - |

## Layer Doctor (29 rules)

| Rule ID | Layer | Cause | Fix | CWE |
| :--- | :--- | :--- | :--- | :--- |
| `T-DOCTOR-CBMC` | `Doctor` | CBMC live probe did not detect injected symbolic t_assert failure. | Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image. _(fix: `none`)_ | - |
| `T-DOCTOR-CORE` | `Doctor` | Unified C89 tartarus-core binary probe failed. | Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image. _(fix: `none`)_ | - |
| `T-DOCTOR-CSCAN` | `Doctor` | tartarus-cscan compat wrapper probe failed. | Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image. _(fix: `none`)_ | - |
| `T-DOCTOR-DOS-BUILD` | `Doctor` | Open Watcom 16-bit DOS doctor probe failed to compile/link. | Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image. _(fix: `none`)_ | - |
| `T-DOCTOR-DOS-IMG` | `Doctor` | FreeDOS boot image missing in container. | Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image. _(fix: `none`)_ | - |
| `T-DOCTOR-DOS-RUN` | `Doctor` | FreeDOS QEMU probe failed to emit expected T_DIFF/exit. | Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image. _(fix: `none`)_ | - |
| `T-DOCTOR-KERNEL` | `Doctor` | A real-kernel row's kernel did not boot and run the doctor's smoke program (CP 7.13d). | Rebuild the image (the kernels are built by docker/build-kernels.sh from the pinned kernel.org source): TARTARUS_IMAGE=tartarus:dev make image. _(fix: `none`)_ | - |
| `T-DOCTOR-KERNEL-ABI` | `Doctor` | The real-kernel init's ABI numbers (internal/gen/kernelabi.go) do not match the image's headers (CP 8.21). | Set the table in internal/gen/kernelabi.go to the measured values the message lists and run tartarus gen lanetypes. _(fix: `none`)_ | - |
| `T-DOCTOR-LEON3-ASM` | `Doctor` | LEON3 crt0.S assembly probe failed. | Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image. _(fix: `none`)_ | - |
| `T-DOCTOR-LEON3-BUILD` | `Doctor` | LEON3 unaligned-trap probe failed to compile/link. | Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image. _(fix: `none`)_ | - |
| `T-DOCTOR-LEON3-TRAP` | `Doctor` | LEON3 QEMU probe did not catch the injected UNALIGNED_ACCESS trap. | Check arch/leon3/crt0.S. Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image. _(fix: `none`)_ | - |
| `T-DOCTOR-MISRA` | `Doctor` | Cppcheck MISRA addon probe failed. | Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image. _(fix: `none`)_ | - |
| `T-DOCTOR-MSVC` | `Doctor` | Optional host MSVC UCRT probe failed under clang-cl. | Re-run 'tartarus setup-msvc --accept-ms-eula' if SDK cache is incomplete. _(fix: `none`)_ | - |
| `T-DOCTOR-OS-DECLS` | `Doctor` | A posix lane's strict-C89 OS declaration table does not match the lane's headers (CP 7.12). | Re-derive the table with TARTARUS_UPDATE_OSDECLS=1 go test ./internal/gates -run TestOsDeclsProbeFixture; a function the headers lack is supplied by its generated thunk (T-DOCTOR-OS-THUNK). _(fix: `none`)_ | - |
| `T-DOCTOR-OS-HOOKS` | `Doctor` | The committed sanitizer system-call hooks do not match the image's sanitizer header or runtimes (CP 7.13c). | Re-derive the file from the probe output (or go run ./internal/osgen/gen -hooks-from <copy of the image's root>) and run go generate ./internal/osgen. _(fix: `none`)_ | - |
| `T-DOCTOR-OS-SYSCALLS` | `Doctor` | The committed system-call numbers do not match the image's kernel UAPI headers (CP 7.13). | Re-derive the file from the probe output (or go run ./internal/osgen/gen -numbers-from <copy of the image's /usr/include root>) and run go generate ./internal/osgen. _(fix: `none`)_ | - |
| `T-DOCTOR-OS-THUNK` | `Doctor` | A posix lane's table marks a function thunk, but no generated OS-call thunk serves the lane's CPU (CP 7.13). | Add the row to arch/os/syscalls.tbl, re-derive arch/os/syscall_numbers.tbl and run go generate ./internal/osgen. _(fix: `none`)_ | - |
| `T-DOCTOR-SANDBOX` | `Doctor` | Docker sandbox failed while running 'tartarus doctor'. | Ensure the Docker daemon is running. Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image. _(fix: `none`)_ | - |
| `T-DOCTOR-SANITIZER-COMPILE` | `Doctor` | Live sanitizer probe failed to compile. | Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image. _(fix: `none`)_ | - |
| `T-DOCTOR-SANITIZER-RUNTIME` | `Doctor` | Live sanitizer probe did not catch the injected fault. | Check Docker security flags (--cap-add=SYS_PTRACE) and kernel ASLR/ptrace settings. _(fix: `none`)_ | - |
| `T-DOCTOR-SPARC32-BUILD` | `Doctor` | 32-bit SPARC user-mode probe failed to compile. | Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image. _(fix: `none`)_ | - |
| `T-DOCTOR-SPARC32-RUN` | `Doctor` | qemu-sparc32plus user-mode probe failed. | Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image. _(fix: `none`)_ | - |
| `T-DOCTOR-SPARC64-BUILD` | `Doctor` | 64-bit SPARC user-mode probe failed to compile. | Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image. _(fix: `none`)_ | - |
| `T-DOCTOR-SPARC64-RUN` | `Doctor` | qemu-sparc64 user-mode probe failed. | Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image. _(fix: `none`)_ | - |
| `T-DOCTOR-SPILL` | `Doctor` | The sandbox cannot spill a page: the doc-spill probe could not create an anonymous temporary file, or write one page and read it back through t_spill and t_os (CP 7.19). | Check that the sandbox's /tmp is writable and its file system supports O_TMPFILE (tmpfs and ext4 do). _(fix: `none`)_ | - |
| `T-DOCTOR-TMP` | `Doctor` | Failed to create temporary probe directory in doctor. | Verify container /tmp permissions. _(fix: `none`)_ | - |
| `T-DOCTOR-TOOL` | `Doctor` | Required toolchain binary failed its version/help check. | Re-run the command. Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image. _(fix: `none`)_ | - |
| `T-IMAGE-BUDGET-FILE` | `Doctor` | The image budget file (default docker/image-budget.json) is missing or is not valid JSON. | Run from the repo root or pass --budget-file <path>, and check the file parses as JSON. _(fix: `none`)_ | - |
| `T-IMAGE-OVER-BUDGET` | `Doctor` | The image is larger than its budget: the 4.5 GB cap (plus the Wine lane's measured allowance) or the previous release's size plus recorded additions. | record a measured, justified addition in docker/image-budget.json or remove content _(fix: `none`)_ | - |

## Layer Export (10 rules)

| Rule ID | Layer | Cause | Fix | CWE |
| :--- | :--- | :--- | :--- | :--- |
| `T-EXPORT-ASM` | `Export` | The exported C calls an assembly function that has no version for the lane. | Add the assembly file for the lane's machine to the slice, or export for a lane that has one (--lane). _(fix: `none`)_ | - |
| `T-EXPORT-DEPS` | `Export` | Cannot export slice: one or more dependencies failed resolution or lock verification. | Lock and verify every dependency slice before exporting the parent. _(fix: `none`)_ | - |
| `T-EXPORT-INLINE` | `Export` | A /* @tartarus-inline */ marker is unbound or its definition cannot be emitted. | Put /* @tartarus-inline */ directly above an external function definition (other marker comments may sit between), and keep inline functions free of call cycles. _(fix: `none`)_ | - |
| `T-EXPORT-IO` | `Export` | I/O failure reading slice sources or writing exported artifacts. | Verify source files exist and --out directory is writable. _(fix: `none`)_ | - |
| `T-EXPORT-LANE` | `Export` | tartarus export --lane named no registry lane, or the lane's types header could not be generated. | Pass a lane from tartarus doctor (for example --lane x86_64-gcc or --lane dos16), or omit --lane for the host lane. _(fix: `none`)_ | - |
| `T-EXPORT-LOCK` | `Export` | Cannot export slice: .tartarus-lock.json is missing or has contract drift. | Run 'tartarus check <dir> --phase contract && tartarus check <dir> --phase verify' first. _(fix: `none`)_ | - |
| `T-EXPORT-MANIFEST` | `Export` | Cannot export slice: tartarus.json is missing or invalid. | Fix tartarus.json before running 'tartarus export'. _(fix: `none`)_ | - |
| `T-EXPORT-NO-COMPILER` | `Export` | No compiler on the host knows the standard of the exported files, so they cannot be checked. | Install gcc or clang on the host, or a newer one; '--no-verify' writes the files unchecked and says so. _(fix: `none`)_ | - |
| `T-EXPORT-STD` | `Export` | tartarus export --std got a value or mode it does not support. | Leave --std out, or use --std c89 or --std c99 on an amalgamated export of a C slice. --no-verify writes the files unchecked and says so. _(fix: `none`)_ | - |
| `T-EXPORT-VERIFY` | `Export` | The exported files failed a check: strict C89 or C++17 compile, Layer 1, or the slice's own tests built from them. | Read the findings under this one: each names the slice, the file and the rule. Fix the slice, not the exported copy. _(fix: `none`)_ | - |

## Layer Fix (1 rules)

| Rule ID | Layer | Cause | Fix | CWE |
| :--- | :--- | :--- | :--- | :--- |
| `T-FIX-LOCKED` | `Fix` | tartarus fix refused a mechanical fix because its file is locked by the L0 contract. | Apply the change by hand through an explicit contract amendment (tartarus amend), or fix the finding in an unlocked source file. _(fix: `none`)_ | - |

## Layer Ratchet (9 rules)

| Rule ID | Layer | Cause | Fix | CWE |
| :--- | :--- | :--- | :--- | :--- |
| `T-RATCHET-ALREADY-EXISTS` | `Ratchet` | .tartarus-ratchet.json already exists; re-initializing is forbidden. | Run 'tartarus ratchet status <dir>' or fix remaining L1 debt. _(fix: `none`)_ | - |
| `T-RATCHET-GREENFIELD-FORBIDDEN` | `Ratchet` | Ratchet commands apply only to brownfield slices. | Fix all Layer 1 diagnostics directly in greenfield mode. _(fix: `none`)_ | - |
| `T-RATCHET-HARD-FLOOR` | `Ratchet` | A hard-floor gate (compiler, sanitizer, DOS, SPARC, diff, coverage, or CBMC) failed. | Fix the non-ratchetable failure immediately. _(fix: `none`)_ | - |
| `T-RATCHET-INFLATE-FORBIDDEN` | `Ratchet` | Ratchet baseline debt exceeds the monotonic floor in .tartarus-state.json. | Fix excess L1 debt below the historical floor before continuing. _(fix: `none`)_ | - |
| `T-RATCHET-INVALID` | `Ratchet` | .tartarus-ratchet.json is malformed or unreadable. | Restore .tartarus-ratchet.json or re-initialize after fixing debt below the recorded floor. _(fix: `none`)_ | - |
| `T-RATCHET-MISSING` | `Ratchet` | .tartarus-ratchet.json does not exist yet. | Initialize the ratchet baseline with 'tartarus ratchet init <dir>'. _(fix: `none`)_ | - |
| `T-RATCHET-REGRESSION` | `Ratchet` | Layer 1 debt increased above the recorded shrink-only ratchet baseline. | Fix the newly introduced L1 diagnostic. _(fix: `none`)_ | - |
| `T-RATCHET-UNSAFE-BASELINE` | `Ratchet` | Non-ratchetable compiler, sanitizer, DOS, SPARC, diff, or CBMC failure cannot be baselined. | Fix all compiler, sanitizer, and hardware/formal failures before initializing a ratchet. _(fix: `none`)_ | - |
| `T-RATCHET-WRITE` | `Ratchet` | Failed to write .tartarus-ratchet.json. | Check directory permissions. _(fix: `none`)_ | - |
<!-- END GENERATED: rule-reference -->

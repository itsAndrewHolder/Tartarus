---
name: tartarus
description: Enforce strict C89 verification with the Tartarus harness before accepting C code. Covers Layer 0 contract creation and locking, strict C89/MISRA C:2025/JPL/JSF-AV/Zig coding discipline, batched Layer 1 static analysis, Layer 2 DOS (16/32-bit Open Watcom + FreeDOS), Layer 3 32-bit SPARC (LEON3 / glibc), Layer 4 Linux sanitizers/musl/Windows LLP64/Diff-Exec, Layer 5 CBMC formal verification, brownfield triage/oracle/ratchet adoption, and retry circuit-breakers.
---

# Tartarus C89 Verification Playbook

Use **Tartarus** (`tartarus`) whenever writing, extracting, migrating, or verifying C89 slices so bugs are caught mechanically across static AST rules, MISRA C:2025/JPL/JSF-AV checks, strict C89 compilers, hostile architectures, runtime sanitizers, and CBMC formal proofs.

## 0. Sandbox Sanity Check & Host Safety

**Host computer safety is paramount:** Always run verification through `tartarus` (never bare ad-hoc `docker run` probes). Every `tartarus` sandbox enforces `--init`, CPU and memory limits from the host's budget (at most 8 CPUs and 8 GiB), `--pids-limit=256`, a watchdog of `180s` (longer with a longer `TARTARUS_FORMAL_TIMEOUT`), and `SIGINT`/`SIGTERM` `docker rm -f` cleanup.

Once per session or image update, confirm the sandbox, toolchains, emulators, `tartarus-core` (and `tartarus-cscan` compat shim), and CBMC work, and verify zero orphaned containers remain:
```bash
tartarus doctor --json
tartarus cleanup --json
```
Require `"status": "pass"` before trusting verification runs.

**Rebuild before trusting a verify.** After changing `cmd/tartarus-runner`, `internal/contract` or anything else the image embeds, run `make image` first: an old `tartarus:dev` can pass a slice whose bug is still there.

### Built-In Teacher Trio (`guide`, `explain`, `hint`)
- Print the condensed Tartarus C89 rulebook & workflow playbook: `tartarus guide [--json]`
- Look up any rule's cause, fix hint, and C89 example: `tartarus explain <RULE_ID> [--json]` (or `tartarus explain --list`, generated human index in `docs/rules.md`)
- Guideline Compliance Summary of a slice (every C90 MISRA guideline: compliant, disapplied-by-GRP, finding, unenforced or evidence-missing, with owner; no deviated status): `tartarus audit <dir> --gcs [--json] [--strict]`
- Contract-lock report of every slice under a path (lock valid or drift with the rule `check` would report, dependency locks, review attestation fresh/stale/missing/absent, deviations always 0, suppression count): `tartarus audit <path> --locks [--json]`; exit 1 when any lock drifts or an attestation is stale or missing. A stale attestation means its covered sources changed: re-record it with `tartarus review` and re-lock.
- Every failing diagnostic in `--json` and text output also includes an actionable `hint` automatically.
- Full CLI command and flag summary: see [§7. CLI Command Reference](#7-cli-command-reference) below (generated from `tartarus help --json`).

## 1. Layer 0 Contract First (Greenfield Slices)

1. Scaffold or author `tartarus.json` (`env`, `concurrency`, `memory`, `header`, `sources`, `tests`, `unverified_boundary`, `tartarus_version`).
   ```bash
   tartarus init ./my_slice --name my_slice --env freestanding --concurrency pure --memory no_alloc
   ```
2. Write the **C89 header** (`/* @tartarus-file ... */` provenance header on line 1, one whole-file `#ifndef` include guard, using `tartarus.h` and `tartarus_types.h`). A Tier 0 header carries **no** `#ifdef __cplusplus` / `extern "C"` block (CP 5.11, `T-L0-HEADER-POLYGLOT` / `T-L1-HEADER-POLYGLOT`: "Tier 0 headers carry no extern "C"; use the generated .hpp"): C++ consumers include the `<slice>.hpp` that `tartarus export` generates, which owns the C linkage. Include the `.hpp` before anything that includes the corresponding `.h`. `L0-polyglot-header` compiles the header as C89 and, through that generated `.hpp`, as C++17. Brownfield (legacy/quarantine) headers and tiers above Tier 0 may keep their guards.
3. Write **real failing tests** covering normal, boundary, and invalid-input cases against a **trivial stub** `.c` implementation.
4. Lock the contract and verify the red phase:
   ```bash
   tartarus check ./my_slice --phase contract --json
   ```
   - `L0-red-phase` fails if the test suite passes against a stub (`T-L0-RED-PHASE-FAIL`).
   - On pass, `.tartarus-lock.json` freezes `tartarus.json`, `header`, `tests`, any `formal_harnesses`, and any `negative_probes` (v2: deliberately faulty programs a named L4 gate must reject with a given `fault_class`; see docs/manifest.md). Never silently mutate locked contract files during implementation retries (`T-L0-CONTRACT-DRIFT`).

**Probe before you lock.** Run the DOS lane and CBMC on a scratch copy before the contract lock. After the lock every fix to a test or harness costs an amendment (default budget 3). Local `./bin/tartarus` built via `make build` defaults to `tartarus:dev`; if using another binary against a locally rebuilt image, pass `TARTARUS_IMAGE=tartarus:dev` or `--image tartarus:dev` so it does not select an older published digest.

## 2. Brownfield Incremental Hardening (Legacy C / GNU / C++ Repos)

1. **Triage the legacy codebase first:**
   ```bash
   tartarus triage ./legacy_repo --json
   ```
   Powered by our dogfooded C89 scanner (`core/t_cscan/` -> `/usr/local/bin/tartarus-cscan`), `triage` classifies files bite-by-bite:
   - **Tier 0 (`tartarus_core`)**: Clean C89 ready to harden first.
   - **Tier 1A (`extract_core`)**: Modern C99–C23 (`//`, `<stdint.h>`, designated initializers, `_Static_assert`, C11 threads/atomics). Emits an explicit **C99–C23 Rewrite Checklist**.
   - **Tier 1B (`extract_core`)**: GNU extensions (`__attribute__`, `__builtin_*`, `typeof`, `#pragma once`, `__asm__`).
   - **Tier 1C (`extract_core`)**: Mixed algorithmic code + OS/POSIX/Win32/`<iconv.h>` glue (>150 LOC or GNU+OS). Split pure logic into `extract_core` and leave thin OS shims in Tier 2.
   - **Tier 2 (`foreign_quarantine`)**: Minimal OS/locale/iconv adapters behind a strict polyglot C89 `.h` boundary (`unverified_boundary` explicitly named). Available for C++ as an explicit opt-in, not the default.
   - **C++ Tiers (`cxx17_strict` / `cxx20_strict` / `cxx23_strict`, `gnu++17_linux` / `gnu++20_linux` / `gnu++23_linux`)**: `triage` proposes `cxx17_strict` for C++ input. C++ slices get full Tartarus QC (with `claim: none (MISRA C:2025 does not cover C++)`; `explain --tiers` shows all six C++ columns and skip reasons). Tier 0 portable C89 is the gold path offered, never forced; moving C++ behind a C API (consumed through the generated `.hpp`) is a recommendation for mixed projects, not a requirement. Collapse the pieces, not the codebase: keep your C++ where it is; move hot or critical kernels into Tier 0 C89 slices, which link into every C++ standard from C++98 to C++26 through the generated `.hpp` (measured 2026-12-05) — see `tartarus migrate --extract`.
2. **Legacy Characterization Oracle (`mode: "brownfield"`):**
   - For rewrite/extract slices, specify `"legacy_oracle": { "dialect": "gnu11", "sources": ["legacy/old.c"], "cflags": [...] }` in `tartarus.json`.
   - Write locked C89 characterization tests using `t_emit_u32` / `t_emit_i32`, then run `tartarus check ./slice --phase contract --json`. Tartarus compiles & runs the legacy oracle (`L0-brownfield-oracle`), requires exit `0`, and freezes its `T_DIFF:` trace inside `.tartarus-lock.json`. During `verify`, `L4-diff-exec` rejects any divergence (`T-L4-DIFF-DIVERGENCE`) across legacy oracle, Linux, DOS, and SPARC.
   - For in-place brownfield hardening without `legacy_oracle`, `L0-brownfield-baseline-tests` verifies existing tests pass before locking.
3. **Mechanically Verified `foreign_quarantine` Thin Shells:**
   - Expose a strict C89 header. Quarantine headers may retain their own C++ linkage guards.
   - Verified by `L1-quarantine-shell`: `t_cscan_buffer` MUST detect a genuine non-C89/OS/GNU/C++ dependency (`T-L1-QUARANTINE-UNJUSTIFIED` if pure C89!) and enforces thin-shell AST/size caps (default `150` logical LOC, `40` lines/fn, complexity `8`; hard ceilings `200 / 60 / 10`).
   - Skips DOS/SPARC/CBMC/Windows/Diff-Exec while strictly verifying 64-bit Linux GCC & Clang (`-Wall -Wextra -Werror`) + `ASan+UBSan+LSan` (+ `TSan` if `concurrent`).
4. **Shrink-Only Ratchet Baseline (`tartarus ratchet`):**
   - When adopting Tartarus incrementally on a `brownfield` slice:
     ```bash
     tartarus ratchet init ./my_slice --json
     tartarus check ./my_slice --phase verify --json
     tartarus ratchet status ./my_slice --json
     ```
   - **Hard Safety Floor:** Only `L1-tartarus-lint`, `L1-cppcheck-misra`, and `L1-clang-tidy` style/MISRA/AST debt may be baselined. Compiler errors, runtime sanitizers, DOS, SPARC, Diff-Exec, and CBMC are NEVER ratchetable (`T-RATCHET-UNSAFE-BASELINE` / `T-RATCHET-HARD-FLOOR`).
   - **Shrink-Only & Anti-Gaming:** Any new or increased L1 debt fails (`T-RATCHET-REGRESSION`). Fixing debt automatically shrinks `.tartarus-ratchet.json` and lowers the monotonic floor in `.tartarus-state.json` (blocking delete-and-reinit inflation via `T-RATCHET-INFLATE-FORBIDDEN`). Strictly forbidden on `greenfield` slices.

## 3. Tartarus C89 Coding Rules (Avoid Common Pitfalls)

- **Authoritative Compliance Target (`MISRA C:2025`):** Tartarus enforces **MISRA C:2025** (including Rules `8.18`, `8.19`, `11.11`, `19.3`, `11.4` Required, and `15.5` disapplied—expressed in original clean-room engineering terms with zero copyrighted MISRA prose). Open-source Cppcheck's `misra-c2012-*` IDs are only a partial legacy static baseline—never infer or write "MISRA C:2012" as Tartarus's target standard.
- **Provenance, Contract Quality & Code Hygiene (Mandatory in v0.3.0 / `rulebook_rev: 3`):**
  - Line 1 of every non-quarantine `.h` and `.c` file MUST be `/* @tartarus-file version=0.3.0 schema=1 env=<env> mem=<mem> */` for a `schema_version: 1` manifest (`T-L1-PROVENANCE-STAMP`). A `schema_version: 2` manifest needs the Stamp v2 form (CP 3.8): `... schema=2 env=<env> mem=<mem> compliance=portable */`, or `... compliance=non_portable profile=<compliance> reason=<why> */` for a non-portable tier; a stamp that disagrees with the manifest, or a non-portable stamp with no reason, is `T-STAMP-TIER-MISMATCH`, and a `schema=1` stamp there is `T-L1-PROVENANCE-STAMP` (run `tartarus upgrade`). `tartarus fix --apply` writes a missing stamp from the manifest. A non-portable stamp must be earned (CP 3.9): a file with none of its profile's minimum evidence (scanned by `t_cscan`; `tartarus explain T-STAMP-UNJUSTIFIED` lists it per profile) fails `T-STAMP-UNJUSTIFIED`; stamp the file portable instead.
  - Keep every line `<= 100` columns (`T-L1-LINE-LEN`).
  - Keep freestanding per-function local stack allocations `<= 2048` bytes, even in test files; place larger test arrays in `static` storage (`T-L1-STACK-FRAME`).
  - Add a `/* SAFETY: ... */` comment on the same line or within 2 lines above any explicit pointer cast (other than `NULL` or `const`-addition) or raw pointer arithmetic (`T-L1-SAFETY-COMMENT`).
  - Document every exported `.h` function prototype and `typedef struct`/`enum` with a `/* ... */` contract comment immediately above it (`T-L1-PUBLIC-DOC`).
  - In `greenfield` slices, prefix every exported `.h` function with `<slice_name>_` and enum constants with `<SLICE_NAME>_` (`T-L1-API-PREFIX`; `brownfield` exempt).
  - Exercise every exported `.h` function in `tests/*.c` (`T-L1-API-TESTED`), achieving `100%` function coverage (`T-L4-COVERAGE-FN`) and `>= 85%` line coverage (`T-L4-COVERAGE-LINE`) in `L4-coverage`.
  - Entry `t_assert(...)` defensive preconditions are smart-exempted from benign Cppcheck `knownConditionTrueFalse`/`nullPointerRedundantCheck`, while deref-before-check warnings, tautological `t_assert(T_TRUE)`, and `T-MISRA-10.3`/`10.4` remain strictly fatal.
- **Pure C89 syntax:** `/* ... */` comments only; declare all local variables at the top of each block before statements; zero VLAs; explicit `(void)` in empty parameter lists.
- **Portable widths:** Use `t_u8`, `t_i8`, `t_u16`, `t_i16`, `t_u32`, `t_i32`, `t_bool` (`T_TRUE` / `T_FALSE`), and `size_t` from `tartarus.h`. Avoid `long long` and OS `#ifdef`s inside core slices.
- **Preprocessor & typed constants (Tier 0):** Assertions are plain function calls: `t_assert(cond)` (every build) and `t_hot_assert(cond)` (hot paths), exactly one `t_bool` argument and never a site id. The build gives each call a hidden site id, and `T-L1-NO-FN-MACRO` rejects every function-like macro with an empty allow-list (CP 5.10). Use manifest `static_checks` for compile-time checks (never define macros, `#undef`, `#`, or `##`). For a per-lane implementation (e.g. the `t_u64` native/pair backends, CP 6.5), list one source per backend and give each a manifest `source_when` lane predicate (`{"t_u64_native.c": {"u64_backend": "native"}}`): each lane compiles only its match, L5-cbmc and cppcheck check every backend, and nothing uses `#if`. By end of v0.4.0 M5 (CP 5.9–5.12a), Tier 0 becomes strictly preprocessor-free — keeping **only `#include` and one whole-file valueless include guard per header**, with zero function-like macros, zero conditional directives, and zero user object-like `#define` constants: use anonymous `enum` for counts/sizes/discriminants and signed sentinels fitting 16-bit `int` (`-32768..32767`), composed 16-bit-safe anonymous `enum` expressions for ICEs `> 32767`, `extern const` in `.h` + `.c` def + per-lane literal folding for header-exported wide/unsigned values (avoiding header `static const` MISRA Rule 8.9 findings), and block/file `static const` for `.c`-private wide values. Since CP 5.12a this is enforced: int-range constants are enums (`T-L1-OBJ-MACRO-ENUM`); 5 exemptions (`_POSIX_C_SOURCE` and the four LEON3 MMIO macros `APBUART0_BASE`, `APBUART_DATA`, `APBUART_STATUS`, `APBUART_CTRL`, retiring at CP 12.15). A `t_u32` constant takes a `U` suffix, never `UL`; cast an enum constant `(t_u32)` at an unsigned use site, never inside the enumerator. Floats and tables come from `tartarus gen const` and `tartarus gen table` (dense tags + name array + `static_checks`; `--from-xmacro` imports an X-macro file); exported enum constants still carry the `<SLICE_NAME>_` prefix (`T-L1-API-PREFIX`).
- **Control flow:** Early-return guard clauses and **forward-only `goto cleanup;`** teardown are allowed; backward `goto` and `switch` fallthrough are forbidden. Every `if`/`else`/`for`/`while` body requires `{ }` braces (`if ... else if` needs trailing `else`).
- **Bounded & iterative:** Zero direct or mutual recursion (`T-L1-NO-RECURSION`). Every loop needs an explicit bounded progress condition modifying the loop variable directly (`T-L1-BOUNDED-LOOP`).
- **Assertions & limits:** Functions `> 10` logical lines need at least one `t_assert(...)`; max `120` logical lines, `<= 6` parameters, cyclomatic complexity `<= 20` (flat `switch` dispatch excepted), pointer depth `<= 2`, `const` function pointers only. Never mutate function parameters directly (`T-MISRA-17.8`).
- **Arithmetic & wrapping safety:** Unsigned arithmetic must never wrap (`-fsanitize=unsigned-integer-overflow` is fatal in Layer 4). When modular 32-bit wraparound or bit rotation is *intentionally* required (hashes, crypto, PRNGs), call the audited pure-C89 primitives in `tartarus.h`: `t_wrap_add_u32`, `t_wrap_sub_u32`, `t_wrap_mul_u32`, `t_rotl_u32`, `t_rotr_u32`.
- **Asserts and sanitizers:** assert run-time values only. A `t_assert` on a compile-time constant becomes a dead site-ID branch, and Open Watcom fails L2-dos with `W201 Unreachable code`. Keep test state that is a struct containing an array as a local in `main`, passed by pointer: clang 20 TypeSanitizer reports every access to such a static global (L4-tysan) although nothing aliases.
- **Memory & DOS/LLP64 hygiene:** Never call `memcmp` on structs; cast `<ctype.h>` inputs to `(unsigned char)`; avoid banned libc functions (`strcpy`, `sprintf`, `atoi`, `rand`, etc.). Keep integer literals within 16-bit DOS ranges (`U` max `65535`; `(t_u32)` with a `U` literal for 32-bit constants, not `UL`, which narrows into `t_u32` on LP64), keep string literals `<= 509` characters (`-Woverlength-strings` in strict ISO C89), and never cast pointers to `long` (`Windows LLP64` has `sizeof(long) == 4`).
- **Slice composition (`"deps"`):** Slices may declare `"deps": ["../dep_a", "../dep_b"]` in `tartarus.json`. Every dependency must have a valid `.tartarus-lock.json` (pinned in the parent's `dep_locks`); deps mount read-only at `/deps/<name>`. Layer 1 stays parent-only (`-I/deps/<name>`), while Layers 0 and 2–5 compile and link dependencies alongside the parent. Tier firewall (CP 3.10): a slice may depend only on slices of its own compliance tier or a more portable one (`portable` < `c89_lp64` < strict C99-C23 < GNU C < strict C++ < GNU C++), and only a `foreign_quarantine` shell may depend on quarantine code; otherwise `T-L0-TIER-CONTAGION` before any gate runs (no override: raise the dependent's tier honestly or put the code behind a portable interface).
- **Cross-arch & Differential Execution:** Use `t_emit_u32(tag, val)` / `t_emit_i32(tag, val)` in tests to cross-check deterministic execution across legacy oracles, 16/32-bit DOS, big-endian SPARC (bare-metal LEON3, `qemu-sparc32plus`, or 64-bit `qemu-sparc64` for hosted slices: `L3-sparc64-user`, the one lane that is LP64 and big-endian at once), and 64-bit Linux (`L4-diff-exec`). Avoid endian-dependent casts and unaligned word accesses (trapped on LEON3).
- **Real kernels for OS-calling slices (`L3-kernel`):** a slice whose build links OS code (a source, test or tree source with `source_when` `os_backend: posix`, its own or a dependency's) also runs its test programs on real Linux kernels built into the image: a sparc64 kernel running the 32-bit SPARC programs (`sparc-kernel`) and, natively, the 64-bit ones (`sparc64-kernel`), and a native i386 kernel, all under QEMU system emulation with no network. Other slices skip the gate with the reason. In the guest a test program runs as a child of the harness's init, as root, in an empty `/tmp`, with only `/dev/null` and `/dev/console` to open: write tests that need no other file. A status other than `test_exit` is `T-TEST-EXIT`; a signal, an assert or a hang is `T-L3-KERNEL-RUNTIME` or `T-L3-KERNEL-TIMEOUT`; a failure only on these rows and not on `L3-sparc-user`, `L3-sparc64-user` or `L4-*` points at an OS-call thunk or at kernel behaviour the user-mode emulator models differently.
- **Formal harnesses (Layer 5 CBMC):** Add optional `"formal_harnesses": ["formal_*.c"]` in `tartarus.json` using `t_nondet_u32()` / `t_nondet_u8()` when validating invariants symbolically under CBMC:
  - Keep loop-driving lengths concrete (symbolic `len` in streaming loops unrolls `cbmc_unwind` copies of inner functions before SAT starts, causing `T-L5-CBMC-TIMEOUT`).
  - Avoid 3-level nested loops or 32×32 symbolic multiply equivalence miters in a single CBMC query.
  - Keep data concrete and control symbolic. Symbolic message bytes pushed through a hash or cipher round function exhaust memory (over 2 GB, killed); prove bounds and overflow with concrete data and symbolic split points, capacities and indexes, and leave digest values to unit vectors.
  - `cbmc_unwind` bounds every loop CBMC reaches, including loops inside called functions: a `t_secure_zero` over a 112-byte struct fails at unwind 65, so wipe member by member (each at most 64 bytes).
  - CBMC keeps a constant array over 64 elements field-sensitive only when it is `static const`; a plain `const` table at file scope is one monolithic object.
  - Slices that depend on yours prove your code at **their** `cbmc_unwind` (default 16), so keep every loop in a shared slice under 16 iterations: small retry counts, and copy fixed-size arrays by struct assignment rather than a loop. A proof that fails only for more loop steps is asked once more with 70 by itself (the report has a note); do not raise `cbmc_unwind` for the whole slice because of one harness.
  - A call with no body (an OS or console routine) fails as `no body for callee`. Calls that never return get a body that ends the path (`__CPROVER_assume(0)` in the verify runtime). CBMC's own libc models expect descriptors from its own `pipe()`, so posix I/O proves against Tartarus's nondeterministic OS model (`include/tartarus_cbmc_os.c`).
  - On `VERIFICATION FAILED` the report may not name the property; rerun `--only L5-cbmc`, then one bounded probe (rule below) and grep for `FAILURE`.
  - For composed multi-dep slices (`"deps"`), write **compositional** formal harnesses proving the parent's own invariants and boundary checks without re-unrolling already-verified heavy deps (e.g., `t_sha256` or `t_json_parse`) 66× inside one query.
  - **Strict Container Orphan & Hardware Safety Rule:** NEVER run bare ad-hoc `docker run ... cbmc` probes. Always prefer `tartarus check`. If an ad-hoc `docker run` probe is ever strictly necessary, it MUST include `--rm --init --cpus=2 --memory=2g --memory-swap=2g --label tartarus.ephemeral=true --name tartarus-probe-$$`, wrap the inner command with `timeout 30s ...`, and remove the container in a shell `trap 'docker rm -f tartarus-probe-$$ >/dev/null 2>&1 || true' EXIT` so cancelled commands can NEVER orphan containers burning host CPU/RAM.
- **Concurrency (`pure` vs `concurrent`):**
  - `pure`: zero mutable globals or mutable local `static` state.
  - `concurrent`: wrap shared state access with `t_mutex_lock` / `t_mutex_unlock` from `tartarus_sync.h`, unlock on every exit path, and keep lock ordering consistent.

### Top 5 Layer 1 Gotchas (Zero-Retry Checklist)
For the full generated rule index, see `docs/rules.md` or run `tartarus explain --list` / `tartarus explain <RULE_ID>`.
1. **`variableScope`:** Always declare loop counters and temporaries in the tightest inner `{ }` block where they are used.
2. **`T-MISRA-10.3`:** Use `(t_u32)0U` (not `0UL`) when initializing or assigning `t_u32` variables (`unsigned int` on 64-bit).
3. **`T-MISRA-10.8`:** Compute composite `t_u32` arithmetic into a typed `t_u32` local variable *before* casting to `t_i32`.
4. **`T-MISRA-15.4`:** Avoid multiple `break` exits inside a loop; fold stop conditions into the loop condition or a single `status` variable.
5. **`T-MISRA-15.7`:** End every `if ... else if` chain with an explicit trailing `else { ... }` branch.

### Lane budgets and fast code under the rules

- **DOS lane time:** `L2-dos` has a fixed 15 s timeout, FreeDOS boot included. 16-bit code hashes about 10 KiB/s (16 KiB took 4 s, 64 KiB 9 s, 256 KiB timed out). Keep a locked unit test under about 64 KiB of work; run MiB-scale vectors in a host parity script instead.
- **Wrapping adds:** CBMC `--unsigned-overflow-check` and UBSan reject `a + b` that wraps. Hash code needs mod-2^32 adds. This form passes both and GCC folds it to a single `add` at -O2 and -O3 (other spellings kept a branch and ran about 2x slower):

  ```c
  s = a;
  if (b > ((t_u32)0xFFFFFFFFUL - a)) { s -= ((t_u32)0xFFFFFFFFUL - b) + 1U; }
  else { s += b; }
  ```

- **-O3 loop distribution** can split an inlined round loop and lose the speed; peel the first rounds in source so the loop body stays whole.
- **Single-use tables:** MISRA 8.9 wants a table used by one function declared inside it as `static const`.
- **Bound asserts and cppcheck:** cppcheck assumes `t_assert_fail` returns, so `t_assert(t < 64U)` before `k[t]` can raise a redundant-condition or out-of-bounds warning; assert a property such as `(t % 8U) == 0U` instead.
- **Index arithmetic:** clang-tidy flags implicit widening in `&p[i * 4U]`; keep a running offset (`at += 4U`).
- **Instruction-bound code (CP 4.0c, `t_json` at IPC ~5.5):** wins come from fewer instructions per byte. Keep a hot helper at one call site so it inlines; work on a local copy of parser state and write it back once; follow a stored link to the open container instead of searching; run the DFA beside the scan loop so the loop exit depends only on the byte class. Word-at-a-time string scanning was slower than a byte loop.

## 4. Fast Pre-Flight & Batched Verify

1. **Fast Layer 1 pre-flight (~1.5s, does NOT consume retry budget):**
   ```bash
   tartarus check ./my_slice --phase verify --fast --json
   ```
   Iterate with `--fast` until all Layer 1 AST, MISRA, provenance, line-width, stack-frame, and `SAFETY:` checks pass.
2. **Mandatory full verification (required before sign-off):**
   ```bash
   tartarus check ./my_slice --phase verify --json
   ```
   Includes `L0-core-lock-verify` (self-hosted C89 `tartarus-core lock-verify`) and `L4-coverage` (`100%` function coverage, `>= 85%` line coverage via `llvm-cov-20`). Read **all** diagnostics across all gates together, fix every root cause cleanly in the `.c` implementation, and re-run `tartarus check --phase verify --json`.
3. **Standalone Library Export (`tartarus export`):**
   ```bash
   tartarus export ./my_slice --out ./dist/my_slice
   ```
   Generates a self-contained SQLite-style amalgamation (`<slice>.h` + `<slice>.c` with `static` internal runtime and deps, so several exported slices link into one program; assembly is not `static`: when two exports carry the same `<name>_asm.S`, compile it once; only the statics the slice references are emitted, no unused-attribute switch) plus `<slice>.hpp`, the C++ consumer header that owns `extern "C"`, and checks what it wrote: a standalone compile in the slice's own C standard and of the `.hpp` as C++17, Layer 1 on every slice in the export (not for a `--std c99` build or adopted code), and the slice's tests built from the exported files, or, for a lane the host cannot build for, a compile with that lane's own compiler. Two files that were separate may not share a file-scope name in the joined `.c`, and a header may not be included under a condition or after a macro it depends on: rename, reorder or use `--modular`. Assembly comes along (`asm/<name>.<machine>.S`): compile each `<name>_asm.S` beside the C files, it picks the file for the machine; a lane without one is refused (`T-EXPORT-ASM`). By default the export is held to the standard of the slice's tier (C89 for Tier 0, `gnu11` for `gnu11_linux`), with prototypes in the `.h` and definitions in the `.c`; `--std c89` holds a slice of a higher tier to C89; `--std c99` writes every function marked `/* @tartarus-inline */` in source as a `static inline` definition in the `.h` (callees first) and drops it from the `.c`. The `.hpp` always carries those inline bodies, so C++ consumers get the inlined code either way. Never hand-edit an emitted header or hand-write a `.hpp`. A C++ slice exports its own `.hpp` unchanged. Pass `--modular` to keep separate headers/sources (not with `--std c99`). Kernel C (`gnu11_kernel`) is refused, since the host's compiler cannot build it. `--no-verify` writes the files unchecked and says so (`not_checked` in the JSON report).
   - **Inline without a macro (CP 5.11):** to give C99/C++ consumers an inlined helper, keep the Tier 0 source a plain C89 external function and put `/* @tartarus-inline */` directly above its definition (other marker comments such as `@tartarus-hot` may sit between). Never write `static inline`, an `#if __STDC_VERSION__` switch or a `NO_INLINE` knob in Tier 0 source; the export does it from the clang AST.

## 4b. Agent Interface (v0.4.0 M1)

- **Report schema 2:** every diagnostic has a 16-hex `fingerprint` and an `occurrences` count (identical findings are grouped); `--max-diagnostics N` caps the shown list while `summary` keeps true totals. Fix by fingerprint, not by message text. A slice whose `tartarus_version` (major.minor) differs from the CLI fails `T-L0-VERSION-SKEW` before the sandbox: run `tartarus upgrade <dir> --to <version>` (dry run, then `--apply`; mechanical, locked files change only by the stamp line, no amendment spent). Every `check` and `amend` report also carries `compliance_report` (CP 3.11): tier, claim state, `portable_ratio` (portable-stamped `.c`/`.h` sources over all, tests excluded), non-portable files and the gates the tier skips. A slice that is not fully portable prints a `⚠ NON-PORTABLE COMPLIANT` banner first (never behind a flag; the exit code is unchanged), and `tartarus export` prefixes every exported file plus a dist `README.md` with a banner; portable exports are byte-identical.
- **Repeat breaker:** a failed attempt whose fingerprints repeat the previous failure is flagged (`repeat_of_attempt`); repeated identical failures trip the circuit breaker early. If a retry reproduces the same fingerprints, change approach instead of re-submitting.
- **Rerun one gate without spending a retry:** every failed verify gate carries a `repro` command. Run it, or `tartarus check ./my_slice --phase verify --only <gate> --json`. `--only` never counts an attempt, never consults the breaker, never touches the ratchet; an unknown gate exits 2 and lists valid names.
- **Edit loop without L5:** `tartarus check ./my_slice --no-formal --json` runs every gate but L5-cbmc, which reports `skipped` with `deferred (--no-formal): not a pass`; the report is never a pass (exit 1), counts no attempt, and is never cached. It refuses `--phase contract`, `--fast` and `--only`. Run a full check before commit: a checkpoint never closes on `--no-formal`.
- **What the proofs cover (CP 9.13l, 9.13m):** L5-cbmc calls each exported function of a C slice that takes only values (small structs too), nothing, or one pointer to an object that it fills, in a program of its own: any argument, NULL included, and any state of the slice's static objects; one call, in one thread. No harness is needed for that, and it replaces none. The report's `functions:` line counts the exported functions in three groups that add up. **Every input:** the prover finds nothing that fails, for any argument, on every backend. **The tests' values only:** an input of a passing proof gets into the function, but only with what a harness or a test gives it; or every argument holds, but the proof took for granted what the reason names (the state that the program starts with, an object that another thread or a device can change, the C model of assembly, `errno`, another object than the one whose address the slice gives away). **Not at all:** no input of a passing proof gets into it; a proof without an answer in the formal timeout counts here. `--json` names the last two groups with the reason (`functions.gaps`). An input that fails is `T-L5-EVERY-INPUT` with the line and the values.
  - Two kinds of failure are no finding: they stand in the reason of a function that then counts as not proved, so read `functions.gaps`. One comes after a call of which the prover knows nothing (a function without a C body, `thrd_*`, `tss_*`, `call_once`, `cnd_wait`, `cnd_timedwait`; the other calls on a `mtx_t` or a `cnd_t` are taken to succeed). The other is in a function that also reads the object it fills. A part counts as written when every path to the read writes it: all cases of a `switch` with a `default`, both branches, or one whose other side returns; a loop that may not run does not count.
  - A `t_assert` or `t_hot_assert` at the start of a function, before it does anything else, that speaks only of its own parameters is a **duty of the caller**: the report lists it, the proof goes on under it, and nothing there says that a caller keeps it. Put a precondition first; an assertion after the work, or about a local variable, is a claim of the function and is proved.
  - NULL is handled (`if (p == NULL) { return ...; }`), never only asserted: clang-tidy goes on after an assertion and reports the access.
  - A function that works only after another call (`init` first) asks its own state and answers with a status; an assertion about the state is a claim, and fails.
  - "Every input" is said in the prover's model: 64-bit addresses and `long`, 32-bit `int`, the constants of the analysis lane. It does not ask about an object that is read before it is set, an address that is not aligned, a write to a constant, the order in which the parts of an expression run, or what another lane compiles instead (`#if`, a 16-bit `int`). There the tests on the lanes, the sanitizers and Layer 1 look.
  - **In Tier 0 every exported function needs a proof that reaches it.** One without fails with `T-L5-UNREACHED`, and the hint is the smallest harness for it: fill it in, call the function where it does its work (never only with arguments that it refuses), and assert what its header promises. Only for assembly, the operating system or other threads does the manifest key `proof_gaps` name what covers it instead (`docs/manifest.md`); an entry for anything else is refused.
  - **A proof has to get somewhere.** One that no input brings to the end of its `main` with 0 as its result, that enters no exported function, or that checks nothing of the slice fails with `T-L5-EMPTY-PROOF`: an assumption that no value meets, two that contradict each other, a loop or an exit before the end, a value that only assembly writes (the harness defines that function itself then). Clamp (`v & 7U`) instead of assuming.
  - "The tests' values" says that an input gets into the function, not that the harness checks its answer, nor that every assertion in it is reached.
- **L5 speed knobs (CP 7.12a, no assurance change):** L5 runs its harness x backend programs in parallel, at most `TARTARUS_L5_JOBS` at once (default min(programs, CPUs/2, memory/2g); `1` is the serial path), inside a check container of `TARTARUS_SANDBOX_CPUS`/`TARTARUS_SANDBOX_MEMORY` (default one third of the host budget: 4 CPUs and 4 GiB at least where the host has them, 8 CPUs and 8g at most; `doctor` shows the resolved size as `doc-sandbox-resources`). A harness whose program reaches no backend-dependent function is proved on the first backend only; any parse doubt runs it on every backend, and `TARTARUS_L5_SKIP_UNREACHED=0` turns the skip off. A CBMC program killed for memory is `T-L5-OOM` (infrastructure): lower `TARTARUS_L5_JOBS` or raise the memory.
- **L5 proof cache (CP 7.17a, no assurance change):** a CBMC program that passed is stored in `~/.cache/tartarus/proofs` (`TARTARUS_PROOF_DIR`; refused under `/tmp`; never inside `TARTARUS_CACHE_DIR`) and replayed when its staged sources and headers, dependencies, flags, unwind, formal timeout, image ID and prover version all match exactly; the replay re-runs the classification, so verdicts, summaries and hot-assert records equal a cold run. Failures, timeouts and `--no-cache`/`--only`/`--no-formal` runs never reuse or store; `TARTARUS_PROOF_CACHE=off` turns it off, `TARTARUS_PROOF_LOG=1` prints `proof cache: <slice>: N record(s) sent, N reused, N stored`. Swept after 14 idle days or past 2 GiB by `check` and `tartarus cleanup`.
- **Mechanical fixes:** `tartarus fix ./my_slice [--json]` shows a diff; `--apply` writes it and re-runs `--fast`. It refuses any fix touching a locked contract file (`T-FIX-LOCKED`). Rules declare `fix_kind` (`machine`/`suggested`/`none`) in `tartarus explain <RULE>`. A `machine` fix is applied only when its edit is unambiguous; otherwise the occurrence is listed under `no_mechanical_fix` (human: `no mechanical fix:`) for you to edit, e.g. two Rule 10.3 assignments on one line an unbraced `if` whose body is another `if` (Rule 15.6), or an over-long line of code (`T-L1-LINE-LEN` wraps comment lines only). A `suggested` fix (Rule 15.7's empty final `else`) is only shown: write that branch yourself.
- **SARIF:** `--format sarif` (also `text|json`) emits SARIF 2.1.0 with the gate's repro in `properties.repro`, for code-scanning UIs.
- **MCP:** `tartarus mcp` serves `audit`, `check`, `fix`, `explain`, `guide`, `triage`, `doctor`, `cleanup` over stdio; `tartarus mcp --print-config claude|gemini|cursor|codex` prints the client entry to paste.
- **One sandbox job at a time:** run verify, dogfood and e2e serially to stay within the host budget. Cleanup uses the owner PID and start time to keep live containers and remove orphans.

## 5. Zero-Clobber Contract Amendments & Circuit Breaker

- If a legitimate spec bug forces updating `tartarus.json`, `header`, or `tests`, run:
  ```bash
  tartarus amend ./my_slice --reason "Specific justification for contract change" --json
  ```
  `amend` verifies compilation, polyglot headers, and non-vacuous test checks (`L0-amend-nonvacuous`) without clobbering your existing `.c` implementation.
- Respect circuit-breaker limits (`max_retries = 10`, `max_amendments = 3`). If Tartarus returns `"status": "abort_and_escalate"`, stop retrying and escalate to the user/planner with the last diagnostic report.

## 6. Clean-Room Reimplementation Protocol

**Rules (Andrew, 2026-12-06; mechanically enforced in Tartarus and Andrew's Tier 0 repos since CP 4.0a / Rev 8.2, see `docs/cleanroom.md`):**
- **Chunked callers cut on UTF-8 boundaries.** A caller that feeds text in chunks (`tartarus-cscan`, `tartarus-core`, the lint bridge) must cut on sequence boundaries: the clean-room escaper refuses a split sequence, so a bad cut shows up as `\ufffd` or an error.
- **Route first (2026-12-10):** a public specification that defines the behaviour (standard, RFC, vendor manual) means a spec build: the implementer never reads another implementation. Matching one implementation, or replacing code derived from it, means the clean room below. A private reference is run, never read, and fits either route. Rule text: `docs/cleanroom.md` "Choosing the route".
- **Clean-room is for Tartarus and Andrew's Tier 0 repos.** Tier 0 code does not have to be clean-room in itself. The Tartarus repo and Andrew's Tier 0 repos take only clean-room code, whatever the upstream licence (MIT and public domain included), because the licence must cover every line. Foreign code is never ported or ratcheted into them; a user's Tier 0 slice may be ported or ratcheted, and the clean-room tooling is offered to users, never required. Upstream programs stay oracles.
- **Visibility boundary (`~/Reference/`):** Upstream reference checkouts (`~/Reference/<json-ref>/`, `~/Reference/<verifier-ref>/`, `~/Reference/<sha256-ref>/`, etc.) live outside `~/Work` in `~/Reference/`, never mounted into the implementer's subagent jail. Verify with `scripts/check-cleanroom-visibility.sh` (also checked by `tartarus doctor` as `doc-cleanroom-visibility` and `tartarus audit --clean-room`).
- **A redo of an existing fork** is specified from the original upstream project (e.g. the reference JSON tokenizer for `t_json`, FIPS 180-4 for `t_sha256`), never from our derived code; the implementer sees neither. Existing tests survive only as behavioural vectors after spec-role review.
- **Beat what you replace (`>= 1.00x`).** Acceptance needs capability tests (upstream's behavioural corpus re-expressed, plus cases upstream fails) and performance benchmarks with upstream as the reference, at `1.00x` or better.
- **No claim without locked evidence.** During clean-room verification, declare `clean_room: {spec, upstream: {name, url, commit, license}, evidence_log}` in `tartarus.json` (schema v2; `clean_room_spec_hash` pinned in `.tartarus-lock.json`) and pass `tartarus audit <dir> --clean-room [--upstream <path>] [--json]` (`L0-cleanroom-spec` / `T-L0-CLEANROOM-SPEC`, dual-metric `L0-cleanroom-similarity` / `T-L0-CLEANROOM-SIMILARITY`, and versioned JSON evidence log / `T-L0-CLEANROOM-EVIDENCE`).
- **Private archives & self-focused public READMEs (all existing and future repos, Andrew 2026-12-06):** Never disclose clean-room provenance ("clean-roomed from X", upstream provenance notes, `docs/cleanroom/*.json`, clean-room `docs/specs/*.md`, or `clean_room` manifest stanzas) in public repositories. Once Team C's audit passes, archive `<slice>.spec.md` and `<slice>.evidence.json` privately under `~/.local/share/agent-brain/archives/cleanroom/<slice>/`, remove the temporary `clean_room` stanza and provenance files from the public repo, re-lock (`tartarus amend` / `--phase contract`) and pass `--phase verify`. Keep `BENCH.md` public (without clean-room redo framing). Across all existing and future repos, main `README.md` files focus strictly on what our software brings to the table (capabilities, API, verification guarantees, own absolute performance numbers) and never mention competitors.

When reimplementing an open-source reference C library cleanly under Tartarus (`MIT OR Apache-2.0`):
1. **Team A (Spec Extractor):** Extracts abstract behavioral specifications and black-box test requirements *without* copying upstream code or verbatim upstream test strings/issue names.
2. **Team B (Clean-Room Implementer):** Never sees the upstream source or any code derived from it: isolation is by visibility (the upstream checkout is not readable from the implementer's workspace or subagent jail), not by promise. Passes `--phase contract`, `--fast`, and the full `--phase verify`.
3. **Team C (Parity, Benchmark & Upgrade Auditor):** Runs an isolated `/tmp` differential parity harness comparing upstream reference behavior against the clean-room slice under ASan/UBSan + polyglot C++ linkage + clean-room overlap audit, **plus** verifies the **Immediate, Unmistakable Upgrade Axiom**: exports standalone 2-file `tartarus export` artifacts and runs a head-to-head `-O2` throughput/binary-size benchmark against upstream (zero performance-cliff regressions accepted; every shipped fork must be an immediate upgrade in capability, safety, API hygiene, or performance).

## 7. CLI Command Reference

<!-- BEGIN GENERATED: skill-commands (source: tartarus help --json; generator: scripts/gen-skill-commands.sh; do not edit) -->
<!-- source-sha256: fa1c05e91d13ea2e90ba415c5ab47131cd22fedf20eba123aec5f87079d96b14 -->

Generated from `tartarus help --json` (26 commands). Run `tartarus help <command>` for detailed usage or `scripts/gen-skill-commands.sh` after changing CLI commands or flags.

| Command | Summary | Usage |
| :--- | :--- | :--- |
| `doctor` | Verify all toolchains, emulators, sanitizers, CBMC, and t_cscan | `tartarus doctor [--image tartarus:dev] [--max-diagnostics 50] [--format text\|json\|sarif] [--json] [--image-report [--budget-file docker/image-budget.json]] [--impl-profile [--write-docs docs/impl]]` |
| `image-size` | Report sandbox image layer sizes against docker/image-budget.json | `tartarus image-size [--image tartarus:dev] [--budget-file docker/image-budget.json] [--max-diagnostics 50] [--format text\|json\|sarif] [--json]` |
| `init` | Scaffold a greenfield Tartarus C89 slice with polyglot header & stub | `tartarus init <dir> [--name <name>] [--env freestanding\|hosted] [--concurrency pure\|concurrent] [--memory no_alloc\|static\|paged]` |
| `check` | Run Layer 0 contract lock/red-phase or batched Layer 1-5 verification | `tartarus check <dir> [--phase contract\|verify] [--fast \| --only <gate> \| --no-formal] [--lane-profile <dir>] [--no-cache] [--max-diagnostics 50] [--format text\|json\|sarif] [--image tartarus:dev] [--json]`<br>`tartarus check <dir> <dir>... [same flags]   (several slices side by side: TARTARUS_CHECK_JOBS, default 3; output per slice, in order)` |
| `diff` | Compare a slice's test traces across native, DOS and SPARC (L4-diff-exec) | `tartarus diff <dir> [--no-cache] [--image tartarus:dev] [--json]` |
| `bench` | Build and time locked slice benchmarks on one CPU | `tartarus bench <dir> [--image tartarus:dev] [--lint-only] [--aa] [--no-cache] [--json]` |
| `amend` | Record a justified Layer 0 contract update against amendment budget | `tartarus amend <dir> --reason "<why>" [--image tartarus:dev] [--json]` |
| `fix` | Show or apply mechanical fixes for unlocked slice files (dry-run by default) | `tartarus fix <dir> [--apply] [--image tartarus:dev] [--json]` |
| `triage` | Classify a brownfield repo (Tier 0/1A/1B/1C/2) with C99-C23 checklist | `tartarus triage <dir> [--max-diagnostics 50] [--format text\|json\|sarif] [--image tartarus:dev] [--json]`<br>`tartarus triage --compdb <compile_commands.json> [--write] [--json] [<dir>]` |
| `adopt` | Verify an existing project as-is in sandbox (oracle, ASan/UBSan/LSan, C++ split) | `tartarus adopt <dir> [--fuzz <harness>] [--max-diagnostics 50] [--format text\|json\|sarif] [--image tartarus:dev] [--json]`<br>_note: --format sarif emits findings only; use --json for full units/fuzz/baseline output_ |
| `ratchet` | Initialize or inspect a shrink-only L1 baseline on a brownfield slice | `tartarus ratchet <init\|status> <dir> [--max-diagnostics 50] [--format text\|json\|sarif] [--image tartarus:dev] [--json]` |
| `export` | Export a verified slice as a standalone 2-file or --modular bundle in its own C standard | `tartarus export <slice_dir> --out <out_dir> [--modular] [--std c89\|c99 [--restrict]] [--release-hotpath [--preconditions <file>]] [--lane <id>] [--no-verify] [--image tartarus:dev] [--json]` |
| `explain` | Show rationale, C89 example, and fix for any Tartarus rule ID | `tartarus explain <RULE_ID> [--misra-texts <file>] [--json]`<br>`tartarus explain --list [--json]`<br>`tartarus explain --tiers [--json]`<br>`tartarus explain --misra <guideline id> [--misra-texts <file>] [--json]`<br>`tartarus explain --misra --list [--json]` |
| `audit` | Guideline Compliance Summary (--gcs, the default; <dir> defaults to . and a project root gives the repository summary), contract-lock report (--locks), clean-room audit (--clean-room), or UB ledger (--ub); every report states Tartarus's limitations | `tartarus audit [<dir>] [--gcs] [--report <file>] [--strict] [--image tartarus:dev] [--json]`<br>`tartarus audit <dir> --clean-room [--upstream <path>] [--json]`<br>`tartarus audit <path> --locks [--json]`<br>`tartarus audit --ub [--json]` |
| `review` | Record a review attestation for a non-mechanical directive | `tartarus review <dir> --directive <id> --evidence "<text>" [--reviewer <name>] [--json]` |
| `upgrade` | Migrate a slice to a newer release (dry run unless --apply) | `tartarus upgrade <dir> --to 0.4.0 [--apply] [--renames] [--json]` |
| `repin` | Re-lock a slice on its dependencies' amended locks (own contract unchanged; no budget spent) | `tartarus repin <dir> --deps --reason "<why>" [--json]`<br>_Refuses unless the slice's own contract matches its lock byte for byte, every dependency matches its own lock, and each moved pin follows that dependency's logged amendment chain. Re-pin bottom-up._ |
| `migrate` | Migrate a slice toward a stricter tier with shrink-only TierRatchet | `tartarus migrate --to <tier> <dir> [--dry-run] [--extract] [--image tartarus:dev] [--format text\|json] [--json]` |
| `build` | Compile a slice for a target lane (native\|dos\|sparc) with BUILD.json provenance | `tartarus build <dir> [--target native\|dos\|sparc] [--out <dir>] [--image tartarus:dev] [--format text\|json] [--json]` |
| `gen` | Generate plain C89 files from registered templates and verify with gen check | `tartarus gen container --kind <kind> --type <elem_type> [--type-header <file.h>] [--key bytes\|u32] --name <name> --resident-cap <N> [--handle packed\|wide] [--shared] [--codec <encode,decode\|none>] [--out <dir>] [--slice <dir>] [--force] [--json]`<br>`tartarus gen check <slice> [--json]`<br>`tartarus gen check --all [--json]`<br>`tartarus gen lanetypes [--force] [--json]`<br>`tartarus gen table --spec <file.json> [--out <dir>] [--slice <dir>] [--force] [--json]`<br>`tartarus gen table --from-xmacro <file> --spec <file.json> [--force] [--json]`<br>`tartarus gen const --rows <file.json> [--std c89\|c99] [--u64] [--json]`<br>_--handle is for --kind pool and list. packed (the default) is one t_u32, and a slot ends after 4,095 uses; wide is a structure of two t_u32, and a slot ends after 4,294,967,295. docs/handles.md says when to choose which._ |
| `guide` | Print the compact built-in Tartarus C89 & workflow playbook | `tartarus guide [--persona <name>\|list] [--json]` |
| `mcp` | Run the stdio MCP server or print client config for a coding harness | `tartarus mcp [--print-config claude\|gemini\|cursor\|codex]` |
| `cleanup` | Remove any orphaned ephemeral Tartarus sandbox containers | `tartarus cleanup [--job <job>] [--json]` |
| `setup-msvc` | Opt-in download of Windows SDK/UCRT via xwin into local user cache | `tartarus setup-msvc --accept-ms-eula [--image tartarus:dev] [--dir <path>]` |
| `version` | Print CLI version | `tartarus version` |
| `help` | Show help for a command (or --json for machine-readable command catalogue) | `tartarus help [<command>] [--json]` |
<!-- END GENERATED: skill-commands -->

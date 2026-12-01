---
name: tartarus
description: Enforce strict C89 verification with the Tartarus harness before accepting C code. Covers Layer 0 contract creation and locking, strict C89/MISRA/JPL/JSF-AV/Zig coding discipline, batched Layer 1 static analysis, Layer 2 DOS (16/32-bit Open Watcom + FreeDOS), Layer 3 32-bit SPARC (LEON3 / glibc), Layer 4 Linux sanitizers/musl/Windows LLP64/Diff-Exec, Layer 5 CBMC formal verification, brownfield triage/oracle/ratchet adoption, and retry circuit-breakers.
---

# Tartarus C89 Verification Playbook

Use **Tartarus** (`tartarus`) whenever writing, extracting, migrating, or verifying C89 slices so bugs are caught mechanically across static AST rules, MISRA/JPL/JSF-AV checks, strict C89 compilers, hostile architectures, runtime sanitizers, and CBMC formal proofs.

## 0. Sandbox Sanity Check

Once per session or image update, confirm the sandbox, toolchains, emulators, `tartarus-cscan`, and CBMC work:
```bash
tartarus doctor --json
```
Require `"status": "pass"` before trusting verification runs.

## 1. Layer 0 Contract First (Greenfield Slices)

1. Scaffold or author `tartarus.json` (`env`, `concurrency`, `memory`, `header`, `sources`, `tests`, `unverified_boundary`).
   ```bash
   tartarus init ./my_slice --name my_slice --env freestanding --concurrency pure --memory no_alloc
   ```
2. Write the **polyglot C89 header** (`#ifndef` include guard, `#ifdef __cplusplus extern "C" { #endif`, using `tartarus.h` and `tartarus_types.h`).
3. Write **real failing tests** covering normal, boundary, and invalid-input cases against a **trivial stub** `.c` implementation.
4. Lock the contract and verify the red phase:
   ```bash
   tartarus check ./my_slice --phase contract --json
   ```
   - `L0-red-phase` fails if the test suite passes against a stub (`T-L0-RED-PHASE-FAIL`).
   - On pass, `.tartarus-lock.json` freezes `tartarus.json`, `header`, `tests`, and any `formal_harnesses`. Never silently mutate locked contract files during implementation retries (`T-L0-CONTRACT-DRIFT`).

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
   - **Tier 2 (`foreign_quarantine`)**: Minimal OS/locale/iconv/C++ adapters behind a strict polyglot C89 `.h` boundary (`unverified_boundary` explicitly named).
2. **Legacy Characterization Oracle (`mode: "brownfield"`):**
   - For rewrite/extract slices, specify `"legacy_oracle": { "dialect": "gnu11", "sources": ["legacy/old.c"], "cflags": [...] }` in `tartarus.json`.
   - Write locked C89 characterization tests using `t_emit_u32` / `t_emit_i32`, then run `tartarus check ./slice --phase contract --json`. Tartarus compiles & runs the legacy oracle (`L0-brownfield-oracle`), requires exit `0`, and freezes its `T_DIFF:` trace inside `.tartarus-lock.json`. During `verify`, `L4-diff-exec` rejects any divergence (`T-L4-DIFF-DIVERGENCE`) across legacy oracle, Linux, DOS, and SPARC.
   - For in-place brownfield hardening without `legacy_oracle`, `L0-brownfield-baseline-tests` verifies existing tests pass before locking.
3. **Mechanically Verified `foreign_quarantine` Thin Shells:**
   - Must still expose a strict polyglot C89 header (`L0-polyglot-header`).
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

- **Pure C89 syntax:** `/* ... */` comments only; declare all local variables at the top of each block before statements; zero VLAs; explicit `(void)` in empty parameter lists.
- **Portable widths:** Use `t_u8`, `t_i8`, `t_u16`, `t_i16`, `t_u32`, `t_i32`, `t_bool` (`T_TRUE` / `T_FALSE`), and `size_t` from `tartarus.h`. Avoid `long long` and OS `#ifdef`s inside core slices.
- **Only 2 function-like macros allowed:** `T_ASSERT(cond)` and `T_STATIC_ASSERT(cond, tag)`. Never define user function-like macros (`#define FOO(x)`), `#undef`, `#`, or `##`.
- **Control flow:** Early-return guard clauses and **forward-only `goto cleanup;`** teardown are allowed; backward `goto` and `switch` fallthrough are forbidden. Every `if`/`else`/`for`/`while` body requires `{ }` braces (`if ... else if` needs trailing `else`).
- **Bounded & iterative:** Zero direct or mutual recursion (`T-L1-NO-RECURSION`). Every loop needs an explicit bounded progress condition modifying the loop variable directly (`T-L1-BOUNDED-LOOP`).
- **Assertions & limits:** Functions `> 10` logical lines need at least one `T_ASSERT(...)`; max `120` logical lines, `<= 6` parameters, cyclomatic complexity `<= 20` (flat `switch` dispatch excepted), pointer depth `<= 2`, `const` function pointers only. Never mutate function parameters directly (`T-MISRA-17.8`).
- **Arithmetic & memory safety:** Unsigned arithmetic must never wrap (`-fsanitize=unsigned-integer-overflow` is fatal in Layer 4). Never call `memcmp` on structs; cast `<ctype.h>` inputs to `(unsigned char)`; avoid banned libc functions (`strcpy`, `sprintf`, `atoi`, `rand`, etc.). Keep integer literals within 16-bit DOS ranges (`U` max `65535`; use `UL` / `(t_u32)` for 32-bit constants) and never cast pointers to `long` (`Windows LLP64` has `sizeof(long) == 4`).
- **Cross-arch & Differential Execution:** Use `t_emit_u32(tag, val)` / `t_emit_i32(tag, val)` in tests to cross-check deterministic execution across legacy oracles, 16/32-bit DOS, big-endian SPARC (bare-metal LEON3 or `qemu-sparc32plus`), and 64-bit Linux (`L4-diff-exec`). Avoid endian-dependent casts and unaligned word accesses (trapped on LEON3).
- **Formal harnesses (Layer 5 CBMC):** Add optional `"formal_harnesses": ["formal_*.c"]` in `tartarus.json` using `t_nondet_u32()` / `t_nondet_u8()` when validating large-domain invariants symbolically under CBMC.
- **Concurrency (`pure` vs `concurrent`):**
  - `pure`: zero mutable globals or mutable local `static` state.
  - `concurrent`: wrap shared state access with `t_mutex_lock` / `t_mutex_unlock` from `tartarus_sync.h`, unlock on every exit path, and keep lock ordering consistent.

## 4. Batched Verify & Remediate

Run full Layer 1–5 verification in one command:
```bash
tartarus check ./my_slice --phase verify --json
```
Read **all** diagnostics across all gates together, fix every root cause cleanly in the `.c` implementation, and re-run `tartarus check --phase verify --json`.

## 5. Contract Amendments & Circuit Breaker

- If a legitimate spec bug forces updating `tartarus.json`, `header`, or `tests`, run:
  ```bash
  tartarus amend ./my_slice --reason "Specific justification for contract change" --json
  ```
- Respect circuit-breaker limits (`max_retries = 10`, `max_amendments = 3`). If Tartarus returns `"status": "abort_and_escalate"`, stop retrying and escalate to the user/planner with the last diagnostic report.

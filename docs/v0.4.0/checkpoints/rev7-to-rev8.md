# Rev 7 → Rev 8 checkpoint map

Every one of the 173 Rev 7 checkpoints (`history/rev7/plan.md` §5) maps to one or more Rev 8 checkpoints (`checkpoints/index.md`). Nothing is silently dropped.

**Dispositions.** *kept*: same id, same scope. *renumbered*: same scope, new id. *modified*: scope changed by a locked decision (the note names it). *split*: the Rev 7 row bundled unrelated work and is now several atomic checkpoints (Rev 8 ids listed in order). *replaced*: the Rev 7 deliverable no longer exists in that form; the Rev 8 checkpoint delivers the decision's replacement.

Decision ids refer to `questions_decisions.md`. The Rev 7 deliverable column is a short label, not the full text.


| Rev 7 | Rev 7 deliverable | Rev 8 | Disposition | Note |
| :- | :- | :- | :- | :- |
| 0.1 | Version single source | 0.1 | kept |  |
| 0.2 | Reproducible inputs | 0.2 | kept |  |
| 0.3 | CI, PR job | 0.3 | kept |  |
| 0.4 | CI, nightly image job | 0.4, 0.6 | split + modified | GHCR publishing ("per Q36") split out into 0.6 |
| 0.5 | Image report and budget | 0.5 | modified | 4.5 GB cap + per-release ratchet; Wine raises it only by its measured size (Q12, Q42) |
| 0.6 | Fix confirmed defects | 0.10, 0.11 | split | two unrelated defects, one fixture each (`65_`, `66_`) |
| 0.7 | Name-collision fix | 0.12 | renumbered | renumbered after the new install checkpoints |
| 0.8 | Runtime MISRA defects (found in Rev 7) | 0.13 | modified + renumbered | 21.6/21.8 findings now retired by the `.S` assert (3.5), not `DP-VERIFY-RT` (Q39); full Tier 0 for the runtimes in 13.20 |
| 1.1 | Diagnostic v2 schema | 1.1 | kept |  |
| 1.2 | Budgets | 1.2 | kept |  |
| 1.3 | Thrash signal | 1.3 | kept |  |
| 1.4 | SARIF 2.1.0 | 1.4 | kept |  |
| 1.5 | `tartarus fix` engine | 1.5 | kept |  |
| 1.6 | `TestEveryRuleIsAgentNative` | 1.6 | kept |  |
| 1.7 | `repro` | 1.7 | kept |  |
| 1.8 | `tartarus mcp` | 1.8 | kept |  |
| 2.1 | Sanitizer symbolization | 2.1 | kept |  |
| 2.2 | Structured guest asserts | 2.2 | kept |  |
| 2.3 | Guest traps | 2.3 | kept |  |
| 2.4 | DOS map path | 2.4 | kept |  |
| 2.5 | MISRA facts table | 2.5, 2.6 | split | licence-holder text hook split out to 2.6 (Q4: `setup-msvc` pattern, `doctor` reports presence) |
| 2.6 | Coverage table | 2.7 | renumbered | severity column now reads the GRP from 2.9 |
| 2.7 | Remove the 2012 label at its source | 2.8 | renumbered |  |
| 2.8 | Compliance framework | 2.9, 2.11, 2.12, 2.13 | split | split: GEP + GRP (2.9: every C90 Required → Mandatory, Advisory → Required, 19.2 Disapplied, since there are no permits) · suppression gate + Tier 0 zero deviations (2.11) · own-findings baseline (2.12) · `audit --gcs` (2.13); GRP-vs-permit test becomes the zero-deviation gate (Q39 amends Q5) |
| 2.9 | Deviation-permit catalogue (Q39) | 2.14 | replaced + renumbered | permit catalogue → compliant-mechanism catalogue (Q39); the per-permit scopes are listed below the table |
| 2.10 | Implementation-defined profile per lane (Dir 1.1) | 2.10 | kept | kept at the same id; adds the 31-char case-sensitive declaration (Q40) and, from 6.5, the `t_u64` representation (Q15) |
| 2.11 | UB ledger (Rule 1.3) | 2.15 | renumbered |  |
| 2.12 | Compiler-evidence sweep | 2.16 | renumbered |  |
| 2.13 | Directive closure (all 19 C90 directives get an owner) | 2.17, 2.18, 8.12, 8.13, 8.14, 8.15 | split | split: review attestation (2.17) · directive closure (2.18) · Dir 4.5/4.6/4.8/4.9 lint rules (8.12–8.15, Axiom 7); Dir 4.3 → isolated `.S` evidence, Dir 4.12 → no dynamic allocation by construction (Q39) |
| 3.1 | Manifest schema v2 | 3.1 | modified | Tier 0 `defines` reject feature-test and reserved macros (Q39b); the `CurrentRulebookRev = 4` bump moves to 10.1 |
| 3.2 | Tier × gate matrix | 3.2 | kept |  |
| 3.3 | Lane registry | 3.3 | kept |  |
| 3.4 | Fault taxonomy | 3.6, 3.7 | split | split: `fault_class` + signal decoding (3.6) · contract-locked `negative_probes` (3.7) |
| 3.5 | Provenance Stamp v2 | 3.8 | renumbered |  |
| 3.6 | `T-STAMP-UNJUSTIFIED` | 3.9 | renumbered |  |
| 3.7 | `T-L0-TIER-CONTAGION` | 3.10 | renumbered |  |
| 3.8 | Loud reporting | 3.11 | renumbered |  |
| 3.9 | `tartarus upgrade --to 0.4.0` | 3.12 | renumbered |  |
| 4.1 | Tier 1 `c89_lp64` | 4.1 | modified | header kept only for operator syntax in `c89_lp64`+; Tier 0 uses opaque `t_u64` (Q15) |
| 4.2 | Tier 2 std plumbing | 4.2 | kept |  |
| 4.3 | Tier 2 MISRA floor | 4.3 | kept |  |
| 4.4 | `c23_strict` carve-out (confirmed) | 4.4 | kept |  |
| 4.5 | Tier 3 `gnu99/gnu11/gnu17_linux` | 4.5 | kept |  |
| 4.6 | Kernel profile `gnu11_kernel` / `env: kernel` | 4.6 | kept |  |
| 4.7 | Generated sources (Q7) | 4.7 | kept | same rules for generated code; the reference verifier's parser fixed at ingestion in v0.5.0 (Q7); bison/flex get a ledger entry and measured image delta |
| 4.8 | `triage --compdb` | 4.8 | kept |  |
| 4.9 | Adopted mode (Q8) | 4.9 | modified | C++ TUs of mixed projects compiled and run as passengers: no findings, tiers or MISRA claim (Q3) |
| 4.10 | Adopted ratchet (Q9) | 4.10 | kept |  |
| 4.11 | `exec_oracle` | 4.11 | kept |  |
| 4.12 | `tartarus migrate --to <tier>` | 4.12 | kept |  |
| 4.13 | `tartarus build` | 4.13 | kept |  |
| 4.14 | Persona guides | 4.14 | kept |  |
| 5.1 | Bench harness | 5.1, 5.2 | split | split: `.S` cycle counter (5.1, after Tier 0 `.S` support 3.4) · bench harness (5.2); no `DP-VERIFY-RT`, no move behind `t_host` (Q39) |
| 5.2 | `L4-size` | 5.3 | renumbered |  |
| 5.3 | `L4-asm-check` | 5.4 | renumbered |  |
| 5.4 | `L4-bench` | 5.5 | renumbered |  |
| 5.5 | Gate-result cache | 5.6 | renumbered |  |
| 6.1 | Rule 8.19 fix | 6.1 | kept |  |
| 6.2 | Wire primitives | 6.2 | kept |  |
| 6.3 | Bit primitives | 6.3 | kept |  |
| 6.4 | `t_u64_pair_t` | 6.4, 6.5, 6.6 | split + replaced | `t_u64_pair_t` replaced by opaque `t_u64` ops with a per-lane backend (Q15): API + pair backend · native LP64 backend · representation-dependence rule |
| 6.5 | Hot-path tools | 6.7, 6.8 | split | two unrelated pieces: `T_RESTRICT` (Q14) · `t_assert`/`t_hot_assert` site-ID policy with an unproven-assert negative fixture (Q13; Q43 in Rev 8.1: zero function-like macros) |
| 6.6 | Numerics | 6.9, 6.10 | split | split: secure zero · float determinism (`t_emit_f64_bits`, `-ffp-contract=off`) |
| 6.7 | Compensated summation | 6.11 | renumbered |  |
| 6.8 | Fixed point (Q17) | 6.12 | renumbered |  |
| 7.1 | Memory policy | 7.1 | modified | no `DP-ALLOC`; storage is static, caller-supplied or paged (Q39) |
| 7.2 | `core/t_arena` | 7.2 | modified | caller-supplied/static storage, typed access with no `void *`→object conversion (Q39 reinterprets Q20) |
| 7.3 | Arena chaining | 7.3 | kept |  |
| 7.4 | `core/t_pool` | 7.5 | modified + renumbered | now built on the paged-storage core (Rev 8 7.4); Q19 handle kept |
| 7.5 | `core/t_vec` (Q21) | 7.6 | modified + renumbered | typed static-capacity, paged behind the handle API (Q39b) |
| 7.6 | `core/t_map` (Q21) | 7.8 | modified + renumbered | typed static-capacity, paged (Q39b) |
| 7.7 | `core/t_str` | 7.9, 7.10 | split | split: views + cursor reader · number parsing (now on `t_u64`, Q15) |
| 7.8 | `core/t_fmt` | 7.11 | modified + renumbered | `t_sb` on a static `char` buffer or paged storage, not arena-growable (Q39) |
| 7.9 | Replacement invariant | 7.27 | renumbered | moved to the end of M7 so every named replacement exists first |
| 7.10 | `t_host` (Q23) | 7.20 | modified + renumbered | `t_host` over `t_os` (POSIX/UART in M7, Win32 under Wine in 12.9), no `<stdio.h>`/`<time.h>`, no permit (Q39 reinterprets Q23) |
| 7.11 | `core/t_opt` | 7.21 | renumbered |  |
| 7.12 | `core/t_topo` | 7.22 | renumbered |  |
| 7.13 | `core/t_ring` | 7.23 | renumbered |  |
| 7.14 | `core/t_list` | 7.24 | renumbered |  |
| 7.15 | `core/t_sort` | 7.25 | renumbered |  |
| 7.16 | `core/t_prng` | 7.26 | modified + renumbered | `t_prng` on opaque `t_u64` (Q15) |
| 8.1 | `checks_misra25.cpp` scaffold + per-rule positive/negative test harnes | 8.1 | kept |  |
| 8.2 | Rules 8.18 + 8.19: `T-L1-NO-TENTATIVE-DEF` already covers 8.18 and the | 8.2 | kept |  |
| 8.3 | Rule 11.11 (**Required**, not Advisory as LDRA reported) (implicit poi | 8.3 | kept |  |
| 8.4 | Rule 17.7 (discarded return) + fix-it `(void)` | 8.4 | kept |  |
| 8.5 | Rule 19.3 (reading a union member that was never set) + the tagged-uni | 8.5, 8.6 | split | split: Rule 19.3 checker · stricter Tartarus tagged-union rule replacing 19.2 (Disapplied, Q39) |
| 8.6 | Rule 11.4 (Required since 2025; now covers *all* arithmetic types and  | 8.7 | modified + renumbered | no `DP-MMIO` scope: any pointer↔arithmetic conversion fails in Tier 0 (Q39) |
| 8.7 | Rules 18.2/18.3 (relational pointers) + 18.6 (stack address escape) | 8.8, 8.9 | split | Axiom 7: two detectors |
| 8.8 | Dir 4.15 float boundary guards | 8.10 | renumbered |  |
| 8.9 | Dir 4.14 taint at `t_host` boundaries (labelled partial in the table) | 8.11 | modified + renumbered | boundary moves to `t_os`/`t_host` (Q39) |
| 8.10 | `misra_map` expansion for the remaining Cppcheck-mapped rules (88 of t | 8.16, 8.17 | split | split: legacy map expansion · Addendum 5 CWE tags |
| 8.11 | Clang fix-its wired to `tartarus fix`: 10.3 `U` suffix/casts, 15.7 tra | 8.18, 8.40, 8.41 | split | split for atomicity: producer registry + 10.3 producer (8.18) · brace-structure producers 15.6/15.7 (8.40) · line-wrap producer (8.41) |
| 8.12 | `tartarus audit`: MISRA C:2025 GCS + contract-lock + tier report with  | 8.19, 8.42, 8.43 | split + modified | split for atomicity: lock report `--locks` (8.19) · tier and contagion report `--tiers` (8.42) · AI-provenance report `--ai-trace` (8.43); reports zero deviations (Q39); agent output is manual code (Q7) |
| 8.13 | Banned-library completion | 8.20 | modified + renumbered | replacements now include `t_os` clocks and signal flags (Q39b) |
| 8.14 | `t_host` confinement rule | 8.21 | modified + renumbered | confinement moves from `t_host` to `t_os`; `<stdio.h>`/`<time.h>` banned in all Tier 0 (Q39) |
| 8.15 | Essential-type gaps | 8.22 | renumbered |  |
| 8.16 | Conversion gaps | 8.23, 8.24, 8.25 | split | Axiom 7: cast/decay family · 17.13 · 21.15 |
| 8.17 | Preprocessor gaps | 8.26, 8.27, 8.28, 8.44 | split | Axiom 7: preprocessor family · reserved names and macros in source (Q39b) · 31-char identifiers (Q40) · feature-test macros in manifests and build flags, `T-L0-FEATURE-MACRO` (8.44, split from 8.27) |
| 8.18 | Unused and lexical gaps | 8.29, 8.30, 8.31, 8.32 | split | Axiom 7: unused · 4.1 · 6.3 · 13.2 |
| 8.19 | Mandatory closure | 8.39 | modified + renumbered | now a verification-only coverage gate. Owners of the 14 C90 Mandatory rules: 17.3, 17.4 compiler (2.16); 9.1, 21.13, 21.17 legacy map + sanitizers (2.8, 8.16); 12.5 (8.33), 19.1 (8.34), 21.18 (8.35), 21.19/21.20 (8.36), 22.2 (8.37), 22.4–22.6 (8.38); in Tier 0 the 22.x rules also hold by construction (8.21) |
| 9.1 | Concurrency core: canonical `Decl*` mutex identity, two-pass inter-pro | 9.1 | kept |  |
| 9.2 | Cross-TU lock-order graph (Dir 5.2, ABBA) | 9.2 | kept |  |
| 9.3 | *(9.3–9.6 are C11-only guidelines, so they're n/a to Tier 0 C89 and se | 9.3 | modified | Q41 = B: kept; Rev 7's deferral note removed |
| 9.4 | Rules 22.16–22.20 (unlock ownership, recursion, condvar binding, TSS) | 9.4 | kept |  |
| 9.5 | `t_atomic_u32` | 9.5, 9.6, 9.7 | split | split: `t_atomic_u32` (9.5) · static ordering rules + weak-memory limitation, no GenMC (9.6, Q26) · C11 Rules 12.6/11.10 (9.7, Q41) |
| 9.6 | Dir 5.3 thread-creation policy per profile (Q25) | 9.13 | modified + renumbered | Dir 5.3 checked against the `t_threads` start-up pool; runtime creation only in adopted/quarantine code (Q25) |
| 9.7 | Freestanding sync | 9.8 | renumbered |  |
| 9.8 | `T-L1-STACK-CALLGRAPH` cumulative stack (Q27) | 9.10 | renumbered |  |
| 9.9 | `T-L1-UNICODE-BIDI` (Trojan Source) in `t_pcheck` (C89) | 9.15 | renumbered |  |
| 9.10 | `T-L1-RESOURCE-LEAK` (pair symmetry on every exit path) | 9.16 | renumbered |  |
| 9.11 | `T-L1-PADDING-LEAK` | 9.17 | renumbered |  |
| 9.12 | `T-L1-NONREENTRANT` (replacements per 7.9) | 9.18 | renumbered |  |
| 9.13 | `T-L1-DIV-INT-MIN` + `T-L1-NULL-ARITH` + `T-L1-SECRET-WIPE` | 9.19, 9.20, 9.21 | split | Axiom 7: three detectors |
| 9.14 | `T-L1-ISR-SHARED-STATE` (Q18) | 9.22 | renumbered |  |
| 9.15 | `T-L1-ISR-REACHABLE` (Q18) | 9.23 | renumbered |  |
| 10.1 | `T-L1-API-STATUS-ENUM` (Q29) + the sanctioned *result* convention (sta | 10.1 | modified | now also carries the `rulebook_rev: 4` bump and its migration fixtures (moved from Rev 7 3.1) |
| 10.2 | `T-L1-API-PTR-LEN` + `t_bytes_t` + `opt_diag` convention (Q30) | 10.2 | kept |  |
| 10.3 | API const-correctness, type/macro prefix, `INVARIANT` comments, header | 10.3, 10.4, 10.5, 10.6 | split | Axiom 7: four detectors |
| 10.4 | `T-L1-MODULE-COHESION` caps (Q31) | 10.7 | modified + renumbered | hard caps 24/8/6/2500 + advisory KPI 16/4/6/1500 (Q31) |
| 10.5 | Extend the existing `L4-coverage` (`layer4.go:729`) with branch covera | 10.8 | renumbered |  |
| 10.6 | `T-L4-DIFF-NONEMPTY` | 10.9 | renumbered |  |
| 10.7 | `L4-fuzz` / `audit --fuzz` (bounded libFuzzer seeded from tests) (Q28) | 10.10, 10.11 | split | split: full fuzz at audit · incremental fuzz on every verify (Q28) |
| 10.8 | `audit --mutate` (mutation lite, kill-score floor; mutants that `fix`  | 10.12, 10.13 | split | split: full mutation at audit · incremental mutation on every verify + verify-time KPI (Q28) |
| 11.1 | `tartarus.workspace.json` + `W0-dag-acyclic` + `W0-layer-boundary` | 11.1, 11.2 | split | split: manifest + DAG rule · layer-boundary rule |
| 11.2 | `W0-fanout-cap`, `W0-no-orphan-files` (D8), `W0-lock-sync` | 11.3, 11.4, 11.5 | split | Axiom 7: three rules |
| 11.3 | Workspace scheduler: topological, uses the 5.5 cache, **at most 2 conc | 11.6 | renumbered |  |
| 11.4 | Workspace-wide stack and lock-order aggregation; workspace `portable_r | 11.7, 11.8 | split | split: analysis aggregation · `portable_ratio` report |
| 11.5 | `kind: executable / kernel_image` export: amalgamated + `--modular` +  | 11.9 | renumbered |  |
| 12.1 | `L4-wasm32` (pinned WASI SDK + Wasmtime, `--stack-first`) + `doc-wasm3 | 12.1, 12.2 | split | split: lane (Clang wasm32 + wasi-libc preferred, Q12) · noise guards (Q35); Wasmtime ledgered (Q26) |
| 12.2 | `export --wasm` (Q35) | 12.3 | renumbered |  |
| 12.3 | `arch/common`: freestanding `memcpy/memset/memmove` shared by every ru | 12.4 | renumbered |  |
| 12.4 | `L3-xarch-user/aarch64` (Clang `-nostdlib` + crt0, existing qemu-user) | 12.5 | renumbered |  |
| 12.5 | `L3-xarch-user/armv7-thumb2` (verify that `_start` is Thumb) | 12.6 | renumbered |  |
| 12.6 | `L3-xarch-user/riscv64` | 12.7 | renumbered |  |
| 12.7 | `L4-diff-exec` 8-way; re-baseline 6.4 vectors | 12.22 | modified + renumbered | moved after the last execution lane; depends on every lane, the Win32 fixture and the wasm/Wine noise-guard classification; re-baselines `t_u64` vectors (Q15) |
| 12.8 | HAL quarantine slices | 12.14 | modified + renumbered | `.S` acceptance moved to 3.4; HAL slices are Tier 0 now that MMIO needs no permit (Q39) |
| 12.9 | `tartarus_mmio.h` | 12.15, 12.16, 12.21 | split | split: linker-placed register structs + barriers (12.15) · sync hook wiring (12.16) · fixmap windows (12.21) (Q39) |
| 12.10 | `T-L0-CORE-DEPENDS-ON-HAL` | 12.17 | renumbered |  |
| 12.11 | `T-L1-MMIO-OUTSIDE-HAL` | 12.18 | modified + renumbered | register structs declared only in HAL slices (Q39) |
| 12.12 | `L3-armv6m` | 12.19 | renumbered |  |
| 12.13 | `L3-riscv64-virt` | 12.20 | renumbered |  |
| 12.14 | `hpc_accel` triage + `scalar_ref` + `L4-accel-diff` (x86 SIMD, OpenMP  | 12.23 | modified + renumbered | intrinsics/OpenMP only; hand-written `.S` kernels become Tier 0 in 12.24 (D10 amended) |
| 12.15 | NEON `hpc_accel` under `qemu-aarch64` | 12.25 | renumbered |  |
| 12.16 | `tartarus cc` | 12.37 | renumbered |  |
| 13.1 | `examples/hpc_fir_filter`: scalar + AVX2 + NEON, bench | 13.1 | modified | SIMD kernels as Tier 0 `.S`, plus `t_threads` (D10, Q25) |
| 13.2 | `examples/embedded_m0`: Cortex-M0 UART + timer ISR, memory-region budg | 13.2 | modified | UART/timer registers linker-placed (Q39) |
| 13.3 | `examples/kernel_frames`: page-frame allocator on `t_pool` + page-tabl | 13.3 | modified | UART registers linker-placed; fixmap window (Q39) |
| 13.4 | `examples/workspace_pipeline`: multi-slice CLI on `t_host` + `t_opt`,  | 13.4 | modified | also runs under `L4-win-exec` with the Win32 backend (Q42) |
| 13.5 | Self-audit driver | 13.6 | renumbered |  |
| 13.6 | `t_rtmath` → v0.4.0 | 13.7 | renumbered |  |
| 13.7 | `t_json` API: status enum, fixing the `T_JSON_NONE == T_JSON_ERR_NOMEM | 13.8 | renumbered |  |
| 13.8 | `t_json_escape_str` reports required capacity (today it returns `t_boo | 13.9 | renumbered |  |
| 13.9 | `t_json` explicit nesting-depth limit + `T_JSON_ERR_DEPTH` | 13.10 | renumbered |  |
| 13.10 | `t_json` table-driven scanning | 13.11 | renumbered |  |
| 13.11 | `t_sha256` wipe hoisted out of `sha256_compress` (no longer shaped by  | 13.12 | renumbered |  |
| 13.12 | `t_sha256` direct full-block path (no byte copy when `buf_len == 0`) | 13.13 | renumbered |  |
| 13.13 | `t_sha256` named constants, a distinct "already finalized" status, `to | 13.14 | renumbered |  |
| 13.14 | Split the 78-line `sha256_compress` | 13.15 | renumbered |  |
| 13.15 | `t_cscan` → v0.4.0 (status enum, invariants, bench + fuzz harness) | 13.16 | modified + renumbered | CLI drops `malloc`/stdio for `t_host` (Q39) |
| 13.16 | `t_diff` → v0.4.0 (status enum, invariants, init-first already in 0.6) | 13.17 | renumbered |  |
| 13.17 | `t_pcheck` → v0.4.0 (status/kind enums, single-pass provenance) | 13.18 | renumbered |  |
| 13.18 | `t_lock` → v0.4.0 (status enum, re-pin deps) | 13.19 | renumbered |  |
| 13.19 | `tartarus-core` as `kind: executable` on `t_host` + `t_opt`, Stamp v2, | 13.21 | modified + renumbered | no `DP-HOSTIO` (Q39) |
| 13.20 | Root `tartarus.workspace.json` over every core + tool; Go/C++ hygiene  | 13.22, 13.23, 13.24 | split | split: root workspace + nightly `check-all` with full fuzz and mutation (Q28) · Go hygiene gate · C++ hygiene gate |
| 14.1 | Fork template | 14.2 | renumbered | renumbered after `attest` (14.1), which the evidence bundle needs (Axiom 9) |
| 14.2 | `tartarus-json` → v0.4.0 on the template + the reference JSON tokenizer head-to-head (5 payloa | 14.3 | renumbered |  |
| 14.3 | `tartarus-sha256` → v0.4.0 on the template + the reference SHA-256 head-to-head | 14.4 | renumbered |  |
| 14.4 | `tartarus attest` (Q37) | 14.1 | renumbered | moved first (Axiom 9) |
| 14.5 | TartarusBench v0 (Q38) | 14.5 | kept |  |
| 14.6 | Reference-verifier readiness (E4) | 14.6 | modified | gap list covers Tartarus building blocks and must be empty; the reference verifier's own missing features (loop and recursive-function verification) listed separately, owner v0.5.0; axiom-dependent reference-verifier results never remove a `T_HOT_ASSERT` (Q24, Q13) |
| 14.7 | Docs: SKILL.md, README, persona guides, rule index; CI link and format | 14.8 | modified + renumbered | README documents the two-command install and TartarusBench results (Q36, Q38) |
| 14.8 | EverOS milestone sync + release walkthrough | 14.10 | renumbered |  |
| 14.9 | Release: `v0.4.0` tag and push after your go-ahead | 14.11 | modified + renumbered | now depends on and re-runs the full `check-all` (13.22, Q28) |

**Disposition totals (173 Rev 7 checkpoints):** kept 43 · modified 13 · modified + renumbered 23 · renumbered 65 · replaced + renumbered 1 · split 26 · split + modified 1 · split + replaced 1. Nothing is dropped: every Rev 7 id maps to at least one Rev 8 id.

## New Rev 8 and Rev 8.1 checkpoints (55)

| Rev 8 | Title | Created by |
| :- | :- | :- |
| 0.0 | Install the Rev 8 plan pack into the Tartarus repo at `docs/v0.4.0/` (plan.md, RESUME.md, STATE.md, checkpoints/); needs Andrew's go-ahead | Post-session requirement (resume from inside the repo); D1 go-ahead |
| 0.7 | Auto-pull the pinned image from the CLI | Q36 (CLI auto-pulls the digest-pinned image) |
| 0.8 | Ship release binaries with `install.sh` and `go install` | Q36 (release binaries + install.sh / go install) |
| 0.9 | Commit the foreign-dependency ledger with a shrink-only CI check | Q26 (shrink-only foreign-dependency ledger) |
| 3.4 | Accept isolated `.S` files in Tier 0 slices | Q39 (isolated `.S` = Dir 4.2/4.3 evidence) + D10 amended |
| 3.5 | Replace the runtime assert with `write` + trap in isolated `.S` | Q39 (assert = write + trap in `.S`; replaces `DP-VERIFY-RT`) |
| 4.15 | Add the `tartarus gen` code-generator framework with `gen check` | Q7 + Q39 (typed containers emitted by a generator, command recorded in the manifest; no function-like macros) |
| 5.7 | Record the macro baseline, add hidden-site-ID `t_assert` with production open-coding, and pass the zero-penalty gate | Q43 (baseline recorded first; ≥ 1.00×, no assert call in any production image, size ≤ baseline; a regression stops the work, never a macro) (Rev 8.1) |
| 5.8 | Add deterministic site ids, the per-build site table, per-site CBMC properties over every input, guest decoding and `T-L1-ASSERT-FORM` | Q43, Q13 (no ids in source, no checked-in table) (Rev 8.1) |
| 5.9 | Replace `T_STATIC_ASSERT` with manifest `static_checks` probed per selected lane and delete it | Q43, Q44 (no negative-array typedef in source, Rule 2.3) (Rev 8.1) |
| 5.10 | Migrate every `T_ASSERT` to `t_assert`, delete the macro and enforce `T-L1-NO-FN-MACRO` on all Tartarus-owned C with an empty allow-list | Q43, Q13, D17 (Rev 8.1) |
| 5.11 | Replace the `extern "C"` blocks and the dual-mode inline switch with export-generated `.hpp` wrappers and per-target headers | Q44, Q3 (C++ consumer-only), Q14 (`T_RESTRICT` becomes export-generated) (Rev 8.1) |
| 5.12 | Remove the remaining conditional directives and enforce `T-L1-PP-ALLOWLIST` with its `explain`/`guide` teaching | Q44, Q39b (no feature-test macros), Q15 (lane types generated) (Rev 8.1) |
| 7.4 | Build the resident paged-storage core | Q39b (paged-storage core) |
| 7.7 | Enforce the Rule 17.2 recursion ban in Tiers 1–3 with a `t_vec` worklist fix hint | Q22 (recursion banned in Tiers 0–3; Tiers 1–3 enforcement had no owner) |
| 7.12 | Add the `t_os` core adapter for I/O and exit status (POSIX and UART backends) | Q39b (`t_os` adapter family: I/O; per-lane qualification probes; no `-D` feature macros; no self-declared `_exit`) |
| 7.14 | Add `t_os` clocks and wait/notify | Q39b (`t_os`: clocks, wait/notify) |
| 7.15 | Add `t_os` signal flags | Q39b (`t_os`: signal flags) |
| 7.16 | Add `t_os` floating-point environment control | Q39b (`t_os`: FP environment) |
| 7.17 | Add `t_os` sockets and event polling | Q39b (`t_os`: sockets/event polling) |
| 7.18 | Add the spill adapter and the lane paging policy | Q39b (spill adapter + lane policy; secrets never spill; subsumes `t_extmem`) |
| 7.19 | Add the `L4-spill` fault-injection lane (lane record: `doctor` probe, Dir 1.1 profile; no new tool, image delta 0) | Q39b (`L4-spill` fault-injection lane) |
| 8.33 | Check `sizeof` on array parameters (Mandatory 12.5) | Q6 + Q39 (C90 Mandatory 12.5 had no detector owner) |
| 8.34 | Check overlapping copies and assignments (Mandatory 19.1) with CBMC evidence | Q6 + Q39 (C90 Mandatory 19.1 had no detector owner) |
| 8.35 | Check `<string.h>` size arguments (Mandatory 21.18) with ASan/CBMC evidence | Q6 + Q39 (C90 Mandatory 21.18 had no detector owner) |
| 8.36 | Check library-returned pointers (Mandatory 21.19, 21.20) | Q6 + Q39 (C90 Mandatory 21.19/21.20 had no detector owner) |
| 8.37 | Check that only allocated memory is freed (Mandatory 22.2) | Q6 + Q39 (C90 Mandatory 22.2 had no detector owner) |
| 8.38 | Check stream lifecycle (Mandatory 22.4–22.6) | Q6 + Q39 (C90 Mandatory 22.4–22.6 had no detector owner) |
| 9.9 | Guard paging-container handles and pins with `t_spinlock` across threads (cross-thread spill, invalidation; TSan + CBMC) | Q39b (`t_spinlock` guards paging containers shared across threads) |
| 9.11 | Add `t_os` affinity and NUMA placement | Q39b (`t_os`: affinity/NUMA) |
| 9.12 | Build the `t_threads` parked pool | Q25 + note (`t_threads` parked pool in v0.4.0) |
| 9.14 | Build `t_ctx` context switch and coroutines | Q39b (`t_ctx`) |
| 12.8 | Add the `L4-win-exec` Wine lane (lane record) | Q42 (`L4-win-exec` under Wine; cap raised by measured size per Q12) |
| 12.9 | Accept the Win32 `t_os`/`t_host` backend under `L4-win-exec` | Q42 + Q39 (Win32 `t_host` accepted only once Wine exists, Axiom 9) |
| 12.10 | Add the `--allow-paid-runners` cost guard | Q42 (`--allow-paid-runners` cost guard; Axiom 13) |
| 12.11 | Generate forge CI with `tartarus ci init --forge` | Q42 (`tartarus ci init --forge`) + Q36 (CI for users) |
| 12.12 | Classify Wine-only failures and confirm them with `tartarus remote windows --ssh` | Q42 (Wine-only failure classification + `tartarus remote windows --ssh`) |
| 12.13 | Run Tartarus's own CI on the free real-Windows runner | Q42 (Tartarus's own CI on the free real-Windows runner) |
| 12.24 | Accept hand-written SIMD `.S` kernels as Tier 0 | D10 amended (SIMD `.S` kernels are Tier 0) |
| 12.26 | Add the `t_os` MPI adapter (lane record) | Q39b (`t_os`: MPI) |
| 7.13 | Add the generated `.S` OS-call thunk fallback for lanes whose headers lack strict-C89 declarations | Q39 leftover 2 (libc where declared, generated `.S` thunk only where not) + Q26 |
| 12.27 | Define the GPU kernel subset (`kt_step`) and generate its OpenCL C variant with `tartarus gen kernel` | GPU (plain C89 kernel core; Q43 in Rev 8.1: generator instead of `KT_*` macros) |
| 12.28 | Add the `L1-kt-opencl` OpenCL C validity check for map-tier kernels | GPU + Q26 (split from 12.27 for atomicity: the subset rule stays in 12.27, the OpenCL C compile check is its own gate) |
| 12.29 | Emit SPIR-V with the pinned Clang and validate it with `spirv-val` (lane record) | GPU (SPIR-V via the existing Clang + `spirv-val`) + Q26 |
| 12.30 | Execute GPU kernels in CI (SwiftShader-Subzero or a real-GPU runner; lane record) | GPU (SwiftShader-Subzero probe or scheduled real-GPU runner; no PoCL/lavapipe) + Q42 cost guard |
| 12.31 | Add the OpenCL wrapper in `hpc_accel` (ledger entry, scalar-reference diff) | GPU (thin OpenCL wrapper in `hpc_accel`) |
| 12.32 | Add the CUDA/NVRTC wrapper in `hpc_accel` (ledger entry, scalar-reference diff) | GPU (thin CUDA/NVRTC wrapper in `hpc_accel`) |
| 12.33 | Generate the call-gate and thunk family | Q39b (generated call-gate/thunk family) |
| 12.34 | Add call-plan dispatch for runtime-known signatures | FFI (call-plan dispatch, +1) |
| 12.35 | Support Docker Desktop on macOS and Windows | Q36 (Docker Desktop on macOS/Windows) |
| 12.36 | Guide `check` on a plain folder to init, triage or adopt | Q36 (friendly `check` on a plain folder) |
| 13.5 | Build `examples/gpu_map` | GPU + exit criterion E3 (GPU reference build) |
| 13.20 | Bring every runtime (`arch/dos`, `arch/leon3`, `include/tartarus_runtime.c`, new lane runtimes) to Tier 0 with zero deviations | Q39 + exit criterion E6 (runtimes are Tartarus-owned C) |
| 14.7 | Add `tartarus agent install <harness>` | Q36 (`tartarus agent install <harness>`) |
| 14.9 | Run the README commands verbatim in CI | Q36 (README-as-CI-test; exit criterion E10) |

**Arithmetic:** 224 Rev 8 checkpoints descend from Rev 7 rows (including 5 more M8 splits: 8.40-8.44) + 55 new = **279**.

## Removed by decisions without a checkpoint of their own

These Rev 7 items were not checkpoints, so they need no row above, but they are recorded so nothing disappears silently:

- **Deviation permits** `DP-ALLOC`, `DP-HOSTIO`, `DP-MMIO`, `DP-ASM`, `DP-VERIFY-RT` and the tagged-union permit (Rev 7 §1, Axiom 11, 2.9): removed by Q39. Each scope is now a compliant mechanism: `DP-ALLOC` → 7.1–7.11 (typed static-capacity, paged storage); `DP-HOSTIO` → 7.12 + 7.20 (`t_host` on `t_os`); `DP-MMIO` → 12.15 + 12.21 (linker-placed registers, fixmap windows); `DP-ASM` → 3.4 (isolated `.S` as Dir 4.2/4.3 evidence); `DP-VERIFY-RT` → 3.5 (assert) + 5.1 (cycle counter); tagged-union permit → 8.6 (19.2 Disapplied in the GRP, stricter Tartarus rule).
- **Provider/consumer split** of `DP-ALLOC` (Rev 7 Axiom 11): removed by Q39.
- **GenMC** (Rev 7 §7 and §8, mentioned in 9.5): removed by Q26. Weak memory in v0.4.0 = static ordering rules + a stated limitation (9.6).
- **The Q41 = A contingency** (Rev 7 9.3 note, "170 if Q41 = A"): removed by Q41 = B; 9.3, 9.4, 9.7 and 9.13 build the C11 checkers.
- **`DP-RECURSION-BOUNDED`**: never a checkpoint; made moot by Q22.

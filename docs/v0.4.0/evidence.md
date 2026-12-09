# Evidence

> All audits ran on 2026-12-03 against `Tartarus@b86a70b`, `tartarus-json@56cf64e`, `tartarus-sha256@9edd996` and the verifier reference checkout `~/Reference/<verifier-ref>/` at the pinned commit (shallow clone, read-only).
> **Method:** cheap DeepSeek subagents produced each audit, and I (Opus) re-checked at least one claim per finding category by hand. ✔ means re-checked, ✘ means refuted, and unmarked items are the subagent's claim.

## 1. The reference verifier as a v0.5.0 ingestion target

| Fact | Value | |
| :- | :- | :- |
| Size | 20,733 lines of `.c`/`.h` in `src/`, plus `lex.l` (397) and `gram.y` (974); 22,221 including the `libx` input models | ✔ |
| Build | `-std=gnu11 -pedantic -Wall -Werror` (`scripts/tmpl.mk:5-8`); bash `configure` generates the Makefile; flex + bison outputs are compiled as ordinary translation units | |
| Allocation | 154 `malloc`/`calloc`/`realloc` call sites, ~180 `free`; no arena; leaks are hunted with valgrind make targets | ✔ (154) |
| Dynamic strings | `strbuilder` (`src/include/util.h:91-112`); 200+ call sites in 30+ files; built on `open_memstream` (`src/util/util.c:160`) | ✔ |
| Containers | `string_arr`, `int_arr`, `map`, macro-generated result types (`DECLARE_RESULT_TYPE` via `##`, `util.h:218-330`) | |
| POSIX-only calls | `popen` of a shell command built from include dirs and input path (`src/main.c:174-183`); `getopt` (`main.c:70`); `fmemopen` (`src/ast/command.c:151`); `open_memstream` (`util.c:160`) | ✔ (all four) |
| Non-C89 syntax | ~165 `for (int …)`; ~21 compound literals; ~10 designated initializers; 7 `//` comments; `<stdbool.h>` in 20 files; one `__VA_ARGS__` macro | |
| Recursion | Recursive AST destroy (`expr.c:933`), with expression/statement verify and print families that are probably recursive | partial |
| Latent bug | `sortconfig_create` has no `return` after `default: assert(false)` (`main.c:123-143`) | |
| Tests | 160 `.x` cases, 74 `EXPECTED` files, `tests/run` + `tests/0db/run` drivers | ✔ |
| Largest files | `expr.c` 1,669 · `expr/verify.c` 1,319 · `value.c` 1,166 · `stack.c` 1,044 · `gram.y` 974 | ✔ |

**What v0.4.0 must provide for this (→ plan):**
- arena, vec, map (string keys), string views with a cursor reader, and a growable string builder (7.2–7.8);
- hosted I/O with `getenv` and file write (7.10);
- `t_opt` for `getopt` (7.11) and `t_topo` for the topological ordering in `src/ast/topological.c` (7.12);
- an executable-level oracle (4.11) and adopted mode to baseline it as-is (4.9);
- generated-code policy with pinned bison/flex (4.7);
- a recursion strategy (Q22) and a preprocessor strategy (Q24).

## 2. The forks

**Shared verdict:** the C sources are the same size as the in-tree `core/t_json` and `core/t_sha256` (572/16,323 B and 390 lines), with identical APIs. The flaws are in **packaging and evidence**, not logic.

| Flaw | tartarus-json | tartarus-sha256 | |
| :- | :- | :- | :- |
| Builds standalone? | **No.** `t_json.h:5` includes `tartarus.h`, which isn't in the repo | **No.** `t_sha256.h:5`, same | ✔ |
| Version | Lock `v0.2.0` / `rulebook_rev: 2`; in-tree is 0.3.0 / 3 | same | |
| Manifest drift | `max_amendments: 3`, vs 2 in-tree | — | |
| `dist/`, Makefile/CMake, CI, CHANGELOG | none | none | |
| Benchmark vs upstream | none (the reference JSON tokenizer) | none (the reference SHA-256) | |
| README claims without artifacts | gate results, lock non-vacuity proof, Layer 1–5 list | 18/18 gates, CBMC proofs, **206/206 vectors** (no vectors or script in the repo) | |
| Code items | `T_JSON_NONE == T_JSON_ERR_NOMEM == -1`; `t_json_escape_str` returns `t_bool` and can't report required capacity; no explicit nesting-depth limit | `sha256_compress` is 78 lines; 4×64 B wipe shaped by the CBMC unwind (`:153-157`); magic `0x20000000UL`/`56U`/`60U`; no distinct "already finalized" status; `to_hex` can't report needed capacity | |
| Refuted claim | — | "`t_secure_zero` is not volatile": **false**, it writes through `volatile unsigned char *` (`tartarus_runtime.c:19-31`) | ✘ |

## 3. Tartarus v0.3.0 capability gaps

| Area | Finding | |
| :- | :- | :- |
| Language modes | Every core gate is C89. Non-C89 only for foreign/oracle dialects `c99 c11 gnu11 c++17` (`manifest.go:206`, `:236`); no C17/C23; no per-slice tier/std field | |
| Project shape | Explicit file lists; no compdb/Make/CMake; no generated sources; no workspace file | |
| Foreign code | `foreign_quarantine` capped at 150 LOC (`manifest.go:18`); `legacy_oracle` is function-level only | ✔ |
| Low level | No `t_u64`; no atomics/`stdatomic`; no SIMD; no MMIO helpers. `leon3.ld` is hard-wired in `layer3.go:61,67`; slices can't supply their own `.ld`/`.S` (the subagent's "no Go code references `.ld`" was **wrong**, and GLM caught it) | ✘/✔ |
| Memory | `memory` is `no_alloc` or `explicit_allocator` only (`manifest.go:197`) | ✔ |
| Agent interface | JSON + text only; `Diagnostic` = gate/tool/rule/severity/file/line/col/message/hint (`diag.go:38-48`); no fixes; no SARIF; no MCP (README roadmap only) | |
| Gates | 29 distinct gate names across L0–L5 + 8 doctor probes; ~151 registered rules; 30 negative fixtures | ✔ |
| Defects | `cmd_diff` reads `res` uninitialized: `t_diff_compare_traces` returns `T_DIFF_ERR_ARG` before `diff_init_result` (`core/t_diff/t_diff.c:177-183`), and `tartarus-core/main.c:234` never initializes `res`. Also ignored `fwrite`/`putchar` returns (`main.c:72,80,85`) | ✔ |
| MISRA map | 91 `"c2012-*"` keys emitting `T-MISRA-*`; 5 suppressed (`15.5 15.1 8.7 1.1 1.2`) | ✔ |
| Name collision | `t_cscan.h` defines `T_TIER_0_CORE … T_TIER_2_QUARANTINE` (triage), which clashes with compliance Tiers 0–4 | ✔ |

## 4. MISRA C:2025 facts (licensed copy, Rev 7)

> **Licence note:** your copy is licensed to you for business use and personal study, with no reproduction, retrieval-system storage or transmission without MISRA's consent. I read it to the terminal only. Nothing below is MISRA text: it's numbers, categories, attributes, and my own one-line paraphrase. Counts were computed from the summary and attributes appendices, which agree with each other (223 = 223).

### 4.1 Totals

| | All editions | Applies to C90 |
| :- | :- | :- |
| Directives | 22 (14 R, 8 A) | 19 (11 R, 8 A) |
| Rules | 201 (22 M, 140 R, 38 A, 1 D) | 154 (14 M, 109 R, 30 A, 1 D) |
| **Total** | **223** (22 M, 154 R, 46 A, 1 D) | **173** (14 M, 120 R, 38 A, 1 D) |

The C90 rules split 118 decidable / 36 undecidable, and 104 single-TU / 50 whole-system. **Rule 8.1** (implicit int) is the only C90-only guideline. The 50 that don't apply to C90 are C99/C11 features (designated initializers, VLAs, `restrict`, `_Noreturn`, `_Generic`, alignment, threads and atomics).

### 4.2 Earlier claims re-checked

| Claim | Public sources (Rev 6) | Licensed copy |
| :- | :- | :- |
| New rules 8.18, 8.19, 11.11, 19.3 | Confirmed | **Confirmed** (marked "New Rule" in the change log) |
| 8.19 category | LDRA: Advisory | **Advisory** |
| 11.11 category | LDRA: Advisory | **Required** (LDRA wrong) |
| 15.5 | Disapplied | **Disapplied**, with a revised rationale |
| Renumbered | unnamed | **1.2 → Dir 1.2; 21.1 → 20.15; 21.2 → 5.10** |
| Deleted | unnamed | **11.7 → merged into 11.4; 17.6 → merged into 17.5** |
| 11.4 upgraded | not mentioned | **Required**, widened to all arithmetic types; new `uintptr_t` exception (C99+) |
| 11.5 | — | gains an exception, but only for *standard-library* allocator results |
| 21.8 | — | clarified: `assert` without `NDEBUG` reaches `abort`, so it counts |
| C23 | not stated | **Not covered.** Editions are C90, C99, C11 (C18 = C11) |
| Active count | Perforce: 225 | **223** |

### 4.3 Capability-relevant guidelines (paraphrase)

| Guideline | Cat. | What it forbids, in my words | Tartarus answer |
| :- | :- | :- | :- |
| Dir 4.12 | R | any dynamic allocation, by any package | typed static-capacity containers with deterministic paging, no dynamic allocation (Rev 8 removed the permit); `no_alloc` slices need nothing |
| 21.3 | R | the `<stdlib.h>` allocators | never used in Tier 0 (promoted to M under Q5 A) |
| 11.5 | A | converting `void *` to an object pointer (exception: stdlib allocator results only) | not needed: typed containers with index+generation handles, no `void *` casts |
| 21.6 | R | every `<stdio.h>`/wide I/O function | `t_host` over `t_os` adapters only |
| 21.8 | R | `abort`/`exit`/`_Exit`/`quick_exit` (and live `assert`) | `t_host` returns status from `main`; asserts trap through a `.S` stub (Q43) |
| 21.10 | R | time and date functions | bench clock inside `t_host` |
| 11.4 | R | pointer ↔ arithmetic conversions (MMIO acknowledged as a legitimate need) | linker-placed `extern volatile` register structs; no pointer/integer casts |
| Dir 4.2/4.3 | A/R | undocumented or non-isolated assembly | isolated HAL `.S` files behind C prototypes (compliance evidence) |
| 17.1 | R | `<stdarg.h>` | `t_fmt` is varargs-free |
| 17.2 | R | recursion | worklists on `t_vec` |
| 21.9 | R | `qsort`/`bsearch` | `t_sort` (7.15) |
| 21.24 | R | `rand`/`srand` | `t_prng` (7.16) |
| 21.7 | R | `atoi` family | `t_str_parse_*` |
| 19.2 | A | `union` | Disapplied in the re-categorization plan and replaced by a stricter Tartarus tagged-union rule; 19.3 enforced |
| 5.1 | R | external names not distinct within the implementation's limit | declare 31 characters, case-sensitive (Q40) |

## 4b. Tartarus vs. the C90 guideline set (Rev 7 audits)

Two DeepSeek audits (≈ $0.02), with Opus spot-checks marked ✔.

| Finding | |
| :- | :- |
| Legacy Cppcheck map (`misra_map.go`) has 91 keys: **88** hit C90-applicable 2025 rules, 2 (`9.4`, `18.8`) are C99-only, and 1 (`1.2`) is now Dir 1.2 | ✔ |
| Of the 66 unmapped C90 rules, about 20 are covered by other gates: C89 compile flags (`layer1.go:62`), `T-L1-NO-TENTATIVE-DEF` (8.18 and the function half of 8.19, `checks_ast.cpp:517,643`), the banned-function list (21.21, 21.24, `checks_ast.cpp:55-59`), and CBMC bounds/pointer checks (`layer5.go:64-70`) | ✔ (all four) |
| **46 C90 rules have no enforcement**, 8 of them Mandatory (19.1, 21.18–21.20, 22.2, 22.4–22.6). Most directives have none either | |
| `core/t_*` libraries: no stdio, heap, `goto`, `union`, varargs, `setjmp`/`signal`/`time`/`rand`, or pointer↔int casts | |
| Runtimes: `com1_putc` and `uart_putc` recurse (17.2) | ✔ `tartarus_dos_runtime.c:53`, `leon3_runtime.c:36` |
| `t_assert_fail` prints with `fprintf` and ends in `abort()` | ✔ `tartarus_runtime.c:13-16` |
| LEON3 UART registers are integer→pointer casts (11.4) | ✔ `leon3_runtime.c:9-11` |
| Both CLIs (`cscan_main.c`, `tools/tartarus-core/main.c`) use stdio and `malloc`/`free` | |
| `t_bool` is `typedef int` (`tartarus_types.h:45`), so it must be configured as the essentially-Boolean type | |
| Longest external identifier is 22 characters; no collisions at 31 | |

## 5. Adversarial review

GLM-5.3 reviewed the first Rev 6 draft against the code and the reference implementation. It made 37 findings: 31 adopted, 3 refuted by a spot-check, 2 recorded as out of scope, and 1 moot. The full disposition table is in plan §9.2.

## 6. Cost of these passes

Three DeepSeek-V4.1-Flash audits (≈ $0.035) and one GLM-5.3 adversarial review (≈ $0.12), about **$0.16 of OpenCode Go allowance** for Rev 6, plus about $0.02 for the Rev 7 audits. I did the frontier work myself: synthesis, spot-checks, writing, and the MISRA web check, which ran on a Claude web-fetch subagent.

---

## 5. Grill-me research (Rev 8, 2026-12-03)

Research run during the grill-me session to answer Andrew's questions. Subagent outputs were spot-checked; MISRA facts were checked against the licensed copy (terminal only) and appear here only as numbers and paraphrase.

| Topic | Method | Finding that shaped a decision |
| :- | :- | :- |
| Windows execution today | Code read (`internal/gates/layer4.go:307`) | `L4-win-llp64` only compiles (mingw-w64 + clang-cl); tests never run on Windows → Q42 Wine lane |
| MSVC opt-in | Code read (`cmd/tartarus/main.go:328`, `internal/docker/runner.go:259`) | `setup-msvc --accept-ms-eula` already caches the SDK locally → pattern reused for the optional MISRA text hook (Q4) |
| Reference implementation size and deps | `configure`, `du`, SLOC count | ~690 KB C, no external libs (bison/flex only); ast ~6.7K SLOC/18 files, state ~3.2K, value ~1.6K, verifier ~1K → Q12, Q31 |
| Tartarus core sizes | SLOC/export count | every core ≤ ~890 SLOC, ≤ 4 files, ≤ 6 exports → Q31 caps |
| LLVM footprint | Dockerfile, CMake | `tartarus-lint` links libclang-20/LLVM-20 → Q26 "oracle only + ledger" |
| Dir 5.3 scope | Licensed copy (paraphrase) | threads only in a defined start-up phase → Q25 parked pool, zero deviations |
| Dir 4.12, Rules 21.6/21.8/21.10 scope | Licensed copy (paraphrase) | 21.6 covers only `<stdio.h>`/`<wchar.h>` functions; 21.8 only abort/exit/_Exit/quick_exit; 21.10 bans `<time.h>` entirely; Dir 4.12 covers every allocation package → Q39 zero-deviation mechanisms |
| POSIX under strict C89 | Local compile (`gcc -std=c89 -pedantic-errors -Werror`, glibc) | `open/read/write/close/_exit` declared with no feature macro → no Rule 20.15 breach on glibc; other lanes need probes |
| WebAssembly reliability | Web research (Sonnet agent; Wasmtime advisories, fuzzing, LLVM bugs, WASI docs) | Wasmtime miscompiles are rare and mostly SIMD/aarch64; wasm-only false failures come from features MISRA already bans → Q35 with noise guards |
| Permit elimination | Kimi K3.1 (GLM-5.3 timed out) | linker-placed MMIO, isolated asm, OS-call I/O, trap asserts and typed static containers are genuinely compliant; libffi-style or `MAP_FIXED` tricks are not → Q39 |
| Unbounded memory / Windows commit | Kimi K3.1 + local test | static ceilings that never rely on overcommit + automatic deterministic paging to disk; Windows uses modest ceilings → Q39b |
| Automatic paging critique | Kimi K3.1 + GLM-5.3-flash (prior art: SQLite/PostgreSQL buffer pools, LMDB, STXXL) | pins must be checked, eviction deterministic, statuses explicit, lane policy explicit, secrets never spill → Q39b design |
| OS capability audit | Kimi K3.1 | boot, paging, DMA, ELF load, modules, SMP: all covered with named patterns; no inherent gaps |
| HPC capability audit | GLM-5.3-flash | SIMD, FP env, timing, NUMA, sockets, MPI, signals, coroutines, JIT, plugins: covered via isolated `.S` adapters → `t_os`, `t_ctx`, call gates; D10 amended |
| GPU in C89 | Kimi K3.1 | a C89 kernel core that is also OpenCL C, SPIR-V from the existing Clang; PoCL/lavapipe are LLVM-based (Q26 conflict) → GPU map lane |
| Runtime-signature calls | GLM-5.3-flash | call-plan dispatch (canonical adapters + finite `.S` plans + IPC fallback); libffi only as a test oracle → FFI decision |
| First-time install friction | DeepSeek V4.1 Flash inventory, spot-checked | 8-stage local image build, no CI/releases/published image, Linux-only assumptions, no MCP, `check` needs `tartarus.json` → Q36 two-command install |
| GitHub Actions cost | Web search (secondary sources) + repo visibility check | standard Windows runners free for public repos; ~$0.010/min private; Tartarus repo is public → Q42 cost guard |

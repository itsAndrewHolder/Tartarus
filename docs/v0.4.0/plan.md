# Tartarus v0.4.0 "Foundry": Plan of Attack, Rev 8.3 (Rev 8.2 plus the grill-me on the plan of attack)

> **Status:** final plan, signed off by Andrew (Rev 8.2 signed off 2026-12-06; Rev 8.3 signed off 2026-12-12; `STATE.md` tracks live progress). Rev 8 applies every decision locked in the grill-me session of 2026-12-03 (`questions_decisions.md`, authoritative). Older revisions (`history/rev6/`, `history/rev7/`) and build validators (`.work/`) are kept outside the shipped repo pack; `checkpoints/rev7-to-rev8.md` proves no Rev 7 checkpoint was silently dropped. **Rev 8.1 (2026-12-04)** applies Q43, Q44, and GM obj-constants Q1–Q8 (CP 5.12a): Tier 0 has zero function-like macros, zero conditional directives, and zero user object-like `#define` constants — keeping **only** `#include` and one whole-file include guard per header (hidden-site-ID asserts, `T_STATIC_ASSERT` deleted, generated target variants, typed `enum`/`extern const` + per-lane literal folding, GPU map lane); see §9.4. **Rev 8.2 (2026-12-06)** applies the enforced clean-room grill-me (`rev82_cleanroom_grill_me_questions_decisions.md`, `R82-Q1`–`R82-Q9`, distinct from main `Q1`–`Q9`): mechanical clean-room enforcement at M4 start (CP 4.0a), unconditional clean-room redos of `core/t_sha256` from FIPS 180-4 (CP 4.0b) and `core/t_json` from RFC 8259 (CP 4.0c), raising the `bench_oracle` / Q16 throughput floor to `>= 1.00×` everywhere, and folding M13's `t_json`/`t_sha256` cards (`13.9–13.11` into `13.8`; `13.13–13.15` into `13.12`); see §9.5. **Rev 8.3 (2026-12-12)** applies the grill-me on the plan of attack (`research/plan-of-attack-2026-12-12.md`; decision rows Q1–Q20 in `STATE.md`, "Rev 8.3 decisions"): the speed cards, the E2E transcript runner and the checkpoint scripts land in M7 before CP 7.20 (7.19b–7.19l); 18 breadth cards (WASM 12.1–12.3, the user-mode lanes 12.5–12.7, HPC and GPU 12.23–12.32, examples 13.1 and 13.5) move to wave 2 after v0.6.0, which narrows E3 (a mission change by Andrew, Q2); 8.42 and 8.43 move past v0.6.0 (Q6); 12.22, 13.22 and 13.23 are re-cut; E5 is worded as the timing code enforces it (Q17). Moved cards keep their rows (status `moved`) and a row in `docs/v0.6.1/draft.md`. The v0.5.1 freeze is additive (Q1).
>
> **How to work this plan:** read `RESUME.md`. Each session does **one checkpoint**: read `STATE.md`, read that checkpoint's card in `checkpoints/M<n>.md`, do it, verify it, update `STATE.md`, stop. Cards are self-contained, so a clean context window (Claude, Gemini or any other model) is enough.
>
> **Licence handling:** this pack contains no MISRA text: only guideline numbers, categories, applicability and analysis attributes, plus Tartarus's own paraphrase.
>
> **Scope:** v0.4.0 builds every building block, gate, tier, lane and agent interface. **Horkos is ingested in v0.5.0** as Tartarus's own Tier 0 C89 slices behind a Tartarus-owned front end (internal findings, 2026-12-05); v0.4.0 ends with a read-only reference-verifier readiness check.
>
> **Shape:** 15 milestones (M0–M14) and **361 checkpoint rows (328 active, 13 superseded, 20 moved)**, as counted in `checkpoints/index.md`; the cards added since Rev 8.3 are listed in the plan-revision row of `STATE.md`. Rev 8.3 itself had 313 rows (279 in Rev 8, plus 2.10a, 2.15a, 5.12a, 4.6a–4.6d, and Rev 8.2's 4.0a–4.0c, plus the cards added after the Rev 8.2 sign-off: the Rev 8.2 amendment's 6.10a–6.10c and Andrew's 6.12a (2026-12-09), 7.12a, 7.13a and 7.13b (2026-12-10), 7.13c–7.13e (2026-12-11, CP 7.13 risk review), 7.15a and 7.17a (2026-12-11), 7.19a (2026-12-12) and Rev 8.3's 7.19b–7.19l; CP 13.9–13.11 are superseded by 4.0c and CP 13.13–13.15 by 4.0b; Rev 8.3 moved 12.1–12.3, 12.5–12.7, 12.23–12.32, 13.1, 13.5, 8.42 and 8.43 out of v0.4.0), each with a self-contained card. Rev 7 had 173: 224 Rev 8 checkpoints descend from them (some split for atomicity) and 55 are new, from the grill-me decisions, the Rev 8 cross-examinations and the Rev 8.1 amendment (5.7–5.12) (`checkpoints/rev7-to-rev8.md`). None was dropped.

---

## 1. What v0.4.0 has to be

Tartarus v0.3.0 is a world-class verifier for small, nearly perfect C89 libraries. v0.4.0 has to be an **agentic C compiler** (the mission adopted in Q1: any C-family code in, verified to the strictest honest tier; pure Tartarus Tier 0 is the source of truth; compliance never costs capability). That needs five things v0.3.0 doesn't have:

1. **A front door for all C.** Any dialect and project shape comes in as-is (adopted mode, compdb import, `build`, `cc`) and is verified to its tier, C++ included: `cxx17/20/23_strict` slices get every gate that can run on C++, with no MISRA claim (U3–U6, reopening Q3). Every C user is met where they are (C99–C23, GNU, kernel; U7–U8); Tier 0 is shown as the gold path, never forced. C++ and GNU C++ users keep their code where it is and collapse pieces, not the codebase, into Tier 0 through the generated `.hpp` (U9–U12).
2. **An agent interface.** Diagnostics an agent can act on: fixes, fingerprints, budgets, SARIF, `tartarus mcp`, `tartarus agent install <harness>`, symbolized faults.
3. **A Tier 0 standard library for everything Tartarus bans.** Typed static containers with automatic deterministic paging, strings, formatting, wire and bit primitives, options, `t_host`, `t_threads`, `t_os` adapters, `t_ctx`, call gates and call-plan FFI.
4. **Domain lanes and proofs.** Embedded (Cortex-M0, ISR rules, fixed point), OS (RISC-V bare metal), Windows execution (Wine, msvcrt only), each proven by a reference build. HPC (SIMD `.S` kernels, NEON, the GPU map lane) and WebAssembly moved to wave 2 after v0.6.0 (Rev 8.3 Q2); `t_threads` stays in v0.4.0 (M9).
5. **A two-command install.** A GitHub visitor installs Tartarus and runs `tartarus check` from the README in one or two commands (Q36).

**Tier 0 is formally MISRA C:2025 compliant with zero deviations** (Q39). Every capability the guidelines seem to forbid is delivered by a compliant mechanism instead of a permit:

| Need | Compliant mechanism (no deviation) |
| :- | :- |
| Memory that grows with input | Typed static-capacity containers (`t_vec`, `t_map`, `t_pool`, `t_sb`) with index+generation handles; automatic deterministic paging to a secure temp file on hosted lanes; `RESIDENT_ONLY` on embedded/kernel; secrets never spill |
| Hosted I/O, time, exit | `t_host` over OS interfaces (POSIX, Win32, UART) via `t_os` adapters; never `<stdio.h>`/`<time.h>`; exit status returned from `main` |
| Hardware registers | Linker-placed `extern volatile` register structs; fixmap-style linker-placed windows for runtime-discovered devices |
| Assembly, SIMD, context switch, signals, FP environment | Isolated `.S` files behind C prototypes (Dir 4.2/4.3 compliance evidence) |
| Assertions | `t_assert(cond)` / `t_hot_assert(cond)` plain functions, never function-like macros (Q43). Site ids are **hidden**: no id in source and no checked-in table; each id is the truncated SHA-256 of (repo-relative file, enclosing function, ordinal, normalized condition), collision-checked per image. Every production build open-codes the site as `if (!(e)) { t_assert_fail(0x…UL); }`, so no assert is ever a call; a per-build `assert_sites.json` maps id → `file:line` for guest diagnostics; one CBMC property per site; failure writes `site=<hex>` via `write`, then a trap in `.S`; zero cost proven by the 5.7 gate; proof-gated hot removal |
| Compile-time checks, GPU kernel variants | Manifest `static_checks` probed per **selected** lane by a throwaway probe translation unit, never shipped or linted (no `T_STATIC_ASSERT`); `tartarus gen kernel` emits OpenCL/CUDA variants from one plain C89 `kt_step` (no `KT_*` macros); only the generated `kt_entry` stub carries device qualifiers |
| Target variants & constants (C89/C99/C++, lanes, CBMC) | Generated per target by `tartarus export --std c89\|c99` (incl. `.hpp` wrappers; `restrict` only via the opt-in, non-Tier-0 `--restrict`, Rule 8.14), `gen lanetypes`, `gen table`, `t_const`, and `gen kernel`; registry-selected backend sources; a toolchain-injected verification header for CBMC; typed anonymous `enum`, `extern const` + per-lane AST literal folding, and composed 16-bit-safe `enum` ICEs (Q44 + GM obj-constants Q1–Q8, CP 5.12a): **only `#include` and one whole-file include guard per header remain in Tier 0 C** |
| Threads | `t_threads` parked pool: every thread created at start-up (Dir 5.3), tasks woken on demand |
| Tagged variants | Rule 19.2 Disapplied in the re-categorization plan and replaced by a stricter Tartarus tagged-union rule; 19.3 enforced |
| Plugins, JIT, modules, runtime-signature calls | Generated `.S` call gates and call-plan dispatch; IPC fallback |

## 2. Exit criteria: v0.4.0 ships when all of these hold

| # | Criterion | Measured by |
| :- | :- | :- |
| E1 | Every checkpoint merged with CI green; `make check-all` green in the nightly job | CI history, `STATE.md` |
| E2 | Every Tier 0 building block exists and passes every Tier 0 gate: paging containers (`t_vec t_map t_pool t_sb`), `t_arena` (static/caller-supplied), `t_str t_fmt t_opt t_topo t_ring t_list t_sort t_prng`, wire/bit/`t_u64`/fixed-point primitives, `t_atomic_u32 t_spinlock`, `t_threads`, `t_host`, `t_os`, `t_ctx`, call gates and call plans | `tartarus workspace check` at the repo root |
| E3 | One reference build per domain passes: hosted CLI, embedded (Cortex-M0), OS (RISC-V virt), Windows (Wine execution, msvcrt only). *Rev 8.3 Q2 (Andrew, 2026-12-12, a mission change):* the HPC (SIMD `.S` + NEON + `t_threads`), GPU map lane and WASM builds moved to wave 2 after v0.6.0, as lane-table rows written once in C (`docs/v0.6.1/draft.md`) | `examples/*` in CI |
| E4 | **Reference-verifier readiness:** the reference implementation adopted as-is at the pinned commit (build, 160-case oracle baseline, leak baseline, `migrate --dry-run` blueprint); the blueprint's building-block gap list is empty and the reference's own gaps are recorded as the full measured inventory, not only loop/recursion (internal findings, 2026-12-05) (preprocessing via `clang -E`, Q24) | `docs/ref-verifier-readiness.md` (created by CP 14.6) + adopted-mode report |
| E5 | Both forks build standalone, beat or match upstream (≥ 1.00× under the paired rule of `internal/timing/timing.go`: old/new ≥ 1 − the larger A/A spread, spread at most 5%; Q16 amended by Rev 8.2 `R82-Q6`, wording by Rev 8.3 Q17), and ship evidence for every README claim | fork CI + evidence bundles |
| E6 | All Tartarus-owned C is Tier 0: existing cores + new cores + `tartarus-core` + runtimes + examples; core `portable_ratio` = 100% | root workspace report |
| E7 | Agent interface complete: Diagnostic v2, `fix`, SARIF, `tartarus mcp`, `agent install`, `repro`; `TestEveryRuleIsAgentNative` green | CI |
| E8 | **Zero-deviation MISRA C:2025 claim:** every Tartarus-owned Tier 0 slice has a Guideline Compliance Summary in which each of the 173 of 223 C90-applicable guidelines is *compliant* or *disapplied*: 15.5 by MISRA C:2025 itself, 19.2 and the public-header scope of 8.7 by the GRP (Q5). Zero deviations, zero *unenforced* Mandatory or Required entries; every undecidable rule names its dynamic, formal or review evidence. *(Andrew, 2026-12-22:)* v0.4.0 covers MISRA C:2025 fully: all 223 guidelines are proven by a failing example or named evidence, the 50 beyond C90 on the C99 and C11 slices they apply to (CP 10.1 and 13.6a–13.6e) | `tartarus audit --gcs` over the root workspace |
| E9 | Host safety: 0 orphaned containers after the full suite; image within the v0.4.0 cap (4.5 GB, raised only by Wine's measured size, Q12) | nightly job |
| E10 | **Two-command install:** the README's install and first-check commands run verbatim in a clean container in CI and succeed (Q36; first live `install.sh` against the tagged release runs at v0.4.0 tag, see `STATE.md` deferred row 0.8) | `readme-smoke` CI job |
| E11 | Foreign-dependency ledger committed; every entry marked *replace by vX* or *keep as oracle* with a reason; no new LLVM-based tool added (Q26) | `docs/foreign-deps.md` + CI check |

## 3. Axioms

1. **Tier 0** = portable ISO C89 + **MISRA C:2025 compliance with zero deviations** (enforcement plan + re-categorization plan + per-slice compliance summary) + every gate. Omitting `compliance` means Tier 0. Cppcheck `misra-c2012-*` is a legacy input only, never the label.
2. **Licence-clean MISRA:** no MISRA text anywhere Tartarus writes or ships. Rule facts come only from the committed facts table `c2025-table.json` (2.5). A licence holder may point an optional, git-ignored local text file at `explain` (Q4, the `setup-msvc` pattern); Tartarus never ships one.
3. Non-portability is loud and can't leak (4-lock system, D2).
4. Every fork is an immediate, unmistakable upgrade, proven by benchmarks and backed by committed evidence.
5. Agent-native by construction: every rule has an ID, a fingerprint, a location, and a fix or an explicit `no_mechanical_fix` reason.
6. A new lane must earn its place (it fails real C89 that every other lane passes, and a live `doctor` probe proves it) and ships its Dir 1.1 implementation-defined profile (2.10), including the 31-character case-sensitive identifier declaration (Q40).
7. A rule lands with its registry entry, explain/hint, negative fixture and fingerprint in the same checkpoint: one rule or one rule family per checkpoint.
8. Every Docker image delta records its measured size against the cap; image size is shrink-only between releases except for measured, justified additions (Q12).
9. A checkpoint's acceptance uses only gates and tools that already exist at that point in the order.
10. Total self-audit before release; Tartarus is built with Tartarus.
11. **Capability through compliant mechanisms, never through deviations or suppression.** Tier 0 has no permits. A construct a guideline forbids is replaced by a mechanism from §1's table. Suppressing a MISRA finding is a gate failure.
12. **No new LLVM-based tools.** Clang is a pinned compiler and oracle; the foreign-dependency ledger only shrinks (Q26).
13. **Nothing costs the user money silently.** Any feature that can incur a charge is off by default and needs `--allow-paid-runners` plus a loud warning (Q42).
14. **Tier 0 is preprocessor-free (only `#include` and one whole-file include guard per header).** Tier 0 C contains zero function-like macros, zero conditional directives, and zero user object-like `#define` constants (Q43, Q44 amended by GM obj-constants Q1–Q8, CP 5.12a; the 4 temporary LEON3 MMIO macros retire at CP 12.15 → 0); every target variant is generated or registry-selected, and every constant is typed C (`enum`, `extern const` + per-lane literal folding, block/file `static const`, `gen table`, `t_const`).
15. **Clean-room is the standard for Tartarus and Andrew's Tier 0 repos, enforced mechanically (Rev 8.2; scope restated 2026-12-06, CP 4.0c).** Tier 0 code does not have to be clean-room in itself. Clean-room is Andrew's standard for his own repos, for licence hygiene: the Tartarus project and his Tier 0 repos (`tartarus-json`, `tartarus-sha256`, ...) take only clean-room code, whatever the upstream licence, because the licence he chooses must cover every line. A user's Tier 0 slice may be ported or ratcheted; the clean-room tooling is offered to users, never required. Upstream clones live outside `~/Work` (`~/Reference/`, never mounted into the implementer jail); specs are code-free (`L0-cleanroom-spec`); `clean_room` is locked in manifest v2 + `.tartarus-lock.json`; `T-L0-CLEANROOM-SIMILARITY` gates both token structure and non-generic identifiers; evidence lives in a validated JSON log (`tartarus audit --clean-room`); acceptance beats upstream on capability and performance (`>= 1.00×`, amending Q16).

## 4. How a checkpoint works

- One checkpoint is one commit (or a short series) that passes `go test ./...`, CI, `tartarus cleanup --json` = 0, and the gates it touches.
- Every checkpoint has a card (`checkpoints/_TEMPLATE.md`) with: goal, cold-start context, steps, files, *done when*, verify commands, guardrails, and the next checkpoint.
- Progress lives in `STATE.md`; the procedure for a fresh session lives in `RESUME.md`.
- Git writes need Andrew's go-ahead: one per milestone for its checkpoint commits (D1); tags and pushes confirmed separately.
- Each milestone ends with a pre-release tag `v0.4.0-mN` (Q2), a walkthrough, and an EverOS milestone note.

## 5. Milestones

| Milestone | Name | Checkpoints | Range | Purpose |
| :- | :- | -: | :- | :- |
| [M0](checkpoints/M0.md) | Trust baseline, distribution and repo hygiene | 14 | 0.0 … 0.13 | Make the repo resumable from inside itself, give it CI, reproducible inputs, a measured image budget, a shrink-only foreign-dependency ledger and a two-command install path. |
| [M1](checkpoints/M1.md) | Agent interface | 8 | 1.1 … 1.8 | Turn diagnostics into something an agent can act on: a v2 schema with fingerprints and fixes, budgets, SARIF, `fix`, `repro` and an MCP server. |
| [M2](checkpoints/M2.md) | Fault localization and the MISRA compliance framework | 20 | 2.1 … 2.18 + 2.10a, 2.15a | Point every crash, assert and trap at a `file:line`, and build the framework MISRA C:2025 requires before any compliance claim: facts table, coverage, enforcement and re-categorization plans, the zero-deviation gate, `audit --gcs` and the compliant-mechanism catalogue. |
| [M3](checkpoints/M3.md) | Compliance tiers, provenance and upgrade | 12 | 3.1 … 3.12 | Give every slice a declared compliance tier with gates, stamps and a contagion firewall, so non-portability is loud and cannot leak into Tier 0. |
| [M4](checkpoints/M4.md) | The front door (any C in) | 22 | 4.0a–4.0c, 4.1 … 4.15 + 4.6a–d | Enforce the clean-room process (4.0a) and wipe the clean-room slate with redos of `core/t_sha256` (4.0b) and `core/t_json` (4.0c), then let any C dialect and project shape in as-is: Tiers 1–3, the kernel profile, the C++ tiers (`cxx17/20/23_strict` and GNU C++ `gnu++17/20/23_linux`, every gate that can run on C++, `claim: none`; U3–U6, U10), generated sources, compdb import, adopted mode with a ratchet, and an executable-level oracle. |
| [M5](checkpoints/M5.md) | Performance proof, scale and the preprocessor-free Tier 0 | 13 | 5.1 … 5.12 + 5.12a | Build the deterministic performance gates (size, asm-call cliffs, bench against an oracle) on a compliant `.S` cycle counter and the gate-result cache. Then make Tier 0 preprocessor-free (Q43, Q44, GM obj-constants Q1–Q8): hidden-site-ID `t_assert`, proven zero-penalty by those gates before any migration; no function-like macros; no conditional directives; zero user object-like `#define` constants (CP 5.12a) — only `#include` and one whole-file include guard per header remain (plus 4 temporary LEON3 MMIO macros until CP 12.15). |
| [M6](checkpoints/M6.md) | Runtime primitives (zero penalty) | 16 | 6.1 … 6.12 + 6.10a–c, 6.12a | Provide the Tier 0 primitives that cost nothing at run time: wire and bit helpers, opaque `t_u64` with a per-lane backend, hot-path tools (entry non-overlap assert with an opt-in, non-Tier-0 `restrict` export, proof-removable `t_hot_assert`), numerics and fixed point. |
| [M7](checkpoints/M7.md) | Static memory, OS adapters and the Tartarus standard library | 47 | 7.1 … 7.27 + 7.12a, 7.13a–7.13e, 7.15a, 7.17a, 7.19a–7.19l | Give Tier 0 a replacement for everything MISRA bans, with zero deviations: typed static-capacity containers with automatic deterministic paging, strings, formatting, the `t_os` adapter family, `t_host`, options, graphs, rings, lists, sort and PRNG. |
| [M8](checkpoints/M8.md) | Native MISRA C:2025 engine | 65 (63 active) | 8.1 … 8.44 and the lettered cards in `checkpoints/index.md` (8.42, 8.43 moved) | Close the C90 coverage gaps with Tartarus's own licence-clean checkers, one rule family per checkpoint with registry entry, explain text, negative fixture and fingerprint (Axiom 7). |
| [M9](checkpoints/M9.md) | Concurrency, threads, embedded safety and bug-class closure | 44 | 9.1 … 9.29 + 9.13a–9.13m, 9.14a, 9.19a | Deliver Tier 0 concurrency with zero deviations (`t_atomic_u32`, `t_spinlock`, thread-safe paging containers, the `t_threads` start-up pool, `t_ctx`) plus the lock, C11 thread and atomic checkers (Q41 = B). |
| [M10](checkpoints/M10.md) | Design rules and test rigor | 13 (12 active) | 10.1 … 10.13 | Enforce the API conventions (status enums, pointer + length, const, prefixes, invariants, header hygiene, cohesion caps) and raise test rigor with coverage floors, fuzzing and mutation. |
| [M11](checkpoints/M11.md) | Workspaces and packaging | 9 (5 active) | 11.1 … 11.9 | Verify many slices as one workspace with DAG, layer, fan-out, orphan and lock-sync rules, a bounded scheduler and workspace-wide aggregation. |
| [M12](checkpoints/M12.md) | Platforms, domains and Windows | 38 (21 active) | 12.1 … 12.37 + 12.13a (16 moved) | Add the lanes v0.4.0 keeps (Wine with the Win32 backend, Cortex-M0, RISC-V bare metal), the HAL with linker-placed registers, call gates and call-plan FFI; wasm32, the user-mode lanes, HPC, the GPU map lane and MPI moved to wave 2 (Rev 8.3 Q2), and the user-mode lanes from there to v0.4.1 (2026-12-23). |
| [M13](checkpoints/M13.md) | Reference domains and self-audit | 29 (20 active) | 13.1 … 13.24 + 13.6a–13.6e | Prove the building blocks compose with one reference build per domain v0.4.0 keeps (embedded, OS, hosted workspace) and bring every core/runtime to v0.4.0 (`13.9–13.11` superseded by `4.0c`; `13.13–13.15` superseded by `4.0b`; the HPC and GPU examples `13.1`, `13.5` moved to wave 2 by Rev 8.3 Q2). |
| [M14](checkpoints/M14.md) | Forks, reference-verifier readiness and release | 11 | 14.1 … 14.11 | Ship the two clean-room forks as standalone, evidence-backed upgrades (`>= 1.00×`), publish TartarusBench, prove reference-verifier readiness read-only, and finish the docs and two-command install. |
| | **Total** | **361 (328 active; 13 superseded, 20 moved)** | | |

Each milestone's entry and exit conditions are in `checkpoints/milestones.md`; every checkpoint's dependencies and decisions are in `checkpoints/index.md`; the full card for each checkpoint is in `checkpoints/M<n>.md`. Every Rev 7 checkpoint is accounted for in `checkpoints/rev7-to-rev8.md`.

## 6. Why this order

1. **M0–M2 before any new rule.** About 70 rules land in M8–M10. Born with fingerprints, fixes and fixtures, they cost less than if retrofitted, and CI must exist before 361 (328 active) checkpoints try to stay green.
2. **M3 `upgrade` and M1 `fix` before the self-audit.** The self-audit is their acceptance test.
3. **M4 (front door) before M7 (stdlib).** Adopted mode, `exec_oracle` and compdb import baseline the reference implementation and the reference verifier early, so the stdlib is shaped by real code.
4. **M5 (performance gates) before M6 (primitives).** Primitives are accepted by `L4-asm-check` and `L4-bench` (Axiom 9).
5. **M7 before M8–M10.** A ban without a replacement is friction; the compliant mechanisms must exist before the rules that require them.
6. **The gate-result cache before M11 workspaces.** A 15-slice workspace × 25+ gates is where speed stops being free.
7. **Sync primitives against a hook contract first; the real HAL later (M12).**
8. **Reference domains before forks and readiness.** They prove the blocks compose before anything outside is promised.

## 7. Risks and mitigations

| Risk | Mitigation |
| :- | :- |
| Scope: 361 (328 active) checkpoints is large | Milestone tags make every stop releasable; M8–M10 rule checkpoints are independent and can be reordered |
| MISRA facts wrong | Facts only from the 2.5 table built from the licensed copy; CI pins the totals (223 guidelines, 173 C90-applicable) |
| MISRA licence breach | No text anywhere; subagents get numbers and paraphrase only; the optional text hook is local and git-ignored |
| Zero-deviation claim challenged by an assessor | Each mechanism's compliance reasoning is recorded in the compliance-mechanism catalogue; loophole patterns (`MAP_FIXED` over static arrays, `-D` feature macros, self-declared reserved names, embedded libffi) are explicitly banned |
| Paging changes behaviour | Deterministic eviction; `L4-spill` lane forces minimum caches and diff-checks results against all-resident runs; fault injection |
| `.S` adapters escape C-level checks | Kept tiny, generated where possible, run on every lane, diff-checked; listed in the GCS as review-attested |
| Image bloat (Wine, WASI sysroot, qemu-system-arm/misc, SwiftShader) | Axiom 8; measured, CI-enforced cap |
| QEMU leniency hides alignment traps | Lanes gated on live `doctor` probes; otherwise `skipped (emulator-lenient)` |
| Weak memory unobservable under QEMU on x86 | Static ordering rules + explicit audit limitation; no GenMC (Q26) |
| Wine or wasm toolchain false failures | Lane-only failures classified and re-checked (other `-O` level, second interpreter, real Windows when available) before failing |
| Users surprised by CI charges | Axiom 13 cost guard; forge templates self-skip on private repos |
| `cc` warm-container orphaning | Hard lifetime, labels, `cleanup` reaper, 0-orphan check after every E2E |
| Adopted mode becomes an escape hatch | Shrink-only per-rule ratchet (Q9); adopted code never a Tier 0–3 dependency (Q10) |

## 8. Not in v0.4.0 (scope fence — canonical post-v0.4.0 schedule is `docs/roadmap.md`)

- **Horkos** (v0.5.0): Tartarus's own implementation in Tier 0 C89 slices behind a Tartarus-owned front end, carrying no reference code, and no existing parser or its bison/flex grammar is made compliant or extended (internal findings, 2026-12-05, refining Q7). v0.4.0 only adopts the reference read-only.
- **Horkos for C++ and every C user, and Horkos alongside CBMC** (v0.5.0), kept — via `t_lower` lowering and abstract-to-contract projection (internal findings, 2026-12-05): see `docs/v0.5.0/vision.md`.
- Horkos as an accepted prover for `t_hot_assert` removal (v0.5.0, non-axiomatic proofs only, Q13; internal findings, 2026-12-05).
- A verified C preprocessor `t_cpp` (unscheduled post-v0.4.0 candidate, Q24).
- Go host retirement prep (`v0.5.1`) and pure Tier 0 C89 collapse + replacing libclang in `tartarus-lint` with the Tartarus-owned front end (`v0.6.0`, Q26; see `docs/roadmap.md`); weak-memory checking via DRF-SC, `t_threads` confinement, CBMC `goto-instrument --mm` and litmus lanes, herd7 only by explicit oracle decision (internal findings, 2026-12-05).
- LoongArch64, Loongson MIPS64, big-endian ARM lanes (D12); `L3-x86_64-kernel`; ARMv4/v5 Thumb-1 lane (Q33).
- GPU work-group memory, barriers, atomics, subgroups and doubles (later semantic tiers); Tartarus's own SPIR-V backend.
- Concurrent (internally locked) paging containers; v0.4.0 uses `t_spinlock` for cross-thread sharing.
- Distro packaging (apt, pacman, …): stretch goal after v0.4.0 (Q36).
- LSP server; proprietary toolchains; hardware or cycle-accurate lanes. (C++ verification tiers moved into v0.4.0 on 2026-12-05: U3–U6.)

## 9. Review history

- Rev 3–6 review logs: `history/rev6/plan.md` §9–10.
- Rev 7 licensed-MISRA cross-examination and GLM review: `history/rev7/plan.md` §9.3–9.4.
- Rev 8: grill-me decisions (`questions_decisions.md`), grill-me research (`evidence.md` §5), and the Rev 8 cross-examination below.

### 9.1 Rev 8 cross-examination of the checkpoint index (Kimi K3.1, adopted in full)

The master index was built from the decision log with an independent DeepSeek V4.1 Flash cross-check (it agreed on every decision row; three placement differences were resolved in favour of dependency order). An adversarial pass by Kimi K3.1 then found 14 issues, all adopted:

| # | Finding | Resolution |
| :- | :- | :- |
| 1 | `.S` runtime assert needed Tier 0 `.S` support that landed later | Assert moved to 3.5, right after 3.4; 5.1 depends on 3.4/3.5 |
| 2 | M7 required Win32 `t_host` before the Wine lane existed | Win32 acceptance moved to 12.9, after the Wine lane |
| 3 | All-lane diff-exec ran before the ARM, RISC-V and wasm lanes | Moved to 12.22, depending on every execution lane and the noise guards |
| 4 | No checkpoint joined paging containers with `t_spinlock` | New 9.9: cross-thread protocol, spill/invalidation, TSan + CBMC |
| 5 | Runtimes never brought to full Tier 0 | New 13.20; the self-audit depends on it |
| 6 | Reference-verifier readiness gap list mixed Tartarus blocks with the reference's own missing features | Building-block gaps must be empty; the reference's own gaps are listed separately for v0.5.0 (internal findings, 2026-12-05: the full measured inventory with ids, not only loop/recursion) |
| 7 | Recursion ban in Tiers 1–3 had no owner | New 7.7 |
| 8 | `t_hot_assert` (then `T_HOT_ASSERT`) acceptance allowed unproven removal | 6.8 retitled with proof-gated removal and a negative fixture |
| 9 | Full fuzz/mutation at `check-all`/release had no owner | 13.22 runs them (10 s/slice, ≥ 80% kill); release 14.11 depends on it |
| 10 | Ledger and image budget not enforced per lane | 0.9 adds a shrink-only CI check; every lane checkpoint carries the lane record (probe, Dir 1.1 profile, ledger entry, measured image delta) |
| 11 | "Close every Mandatory rule" was a catch-all | Six detector checkpoints 8.33–8.38; 8.39 is a verification-only coverage gate |
| 12 | `rulebook_rev: 4` bump had no owner | 10.1 |
| 13 | OpenCL and CUDA wrappers bundled | Split into two cards (now 12.31 and 12.32 after later renumbering) |
| 14 | Go/C++ hygiene sweep unbounded | Split into bounded gates 13.23 (Go) and 13.24 (C++) |

GRP resolution applied at the same time: with zero permits, Q5's promotion rule makes every C90 Required guideline Mandatory in Tier 0; Advisory becomes Required; 19.2 is Disapplied for a stricter Tartarus rule (2.9).

### 9.2 Rev 8 card cross-examination (OpenCode Go reviewers, adopted)

Every milestone file was cross-examined adversarially against the locked decisions, the index and the cold-start rules. Each finding was spot-checked against the decision log, the licensed MISRA text (stdout only) or the Tartarus repo before it was applied.

| Pass | Reviewer | Scope | Findings applied (summary) |
| :- | :- | :- | :- |
| 1 | Kimi K3.1 | M0–M3 | Version-skew source, `Repin` stamp migration, global suppression list removed (zero permits), MISRA floor stays `required` in Tiers 1–3, bounded Docker helper (`scripts/docker-bounded.sh`), exact `-run` subtest filters, docs paths under `docs/v0.4.0/` |
| 2 | GLM 5.3 | M4–M7 | Lanes named per checkpoint instead of "every lane", Watcom has no `-ffp-contract`, concrete DOS cycle counter, OS-call thunk generator split out and moved before its users (now 7.13), concrete fixture names and sizes |
| 3 | Kimi K3.1 | M8 | MISRA rules active in Tiers 0–3 (GRP raises severity in Tier 0 only), setjmp gap rows kept until `t_ctx`, Tier 0 bans for `getenv`/`setlocale`/`strerror`, `jq -e` coverage gate, three bundled cards split (8.40–8.44) |
| 4 | GLM 5.3 | M9–M11 | Verify proves every Done-when box, `t_ring` publication moved into 9.5, OS thread create/join owned by 9.11, dependency fixes, M11 anchors and close loop |
| 5 | Kimi K3.1 | M12 | Job-level private-repo gate for paid Windows runners, wasm32 skips `c89_lp64` (ILP32), padded 0x1000 virtio slots, privileged IRQ bodies only on bare-metal lanes, RISC-V `mstatus` save/restore, hardware-FP RISC-V and probed ARMv6-M float runtime, OpenCL-1.2 SPIR-V validation, opaque `t_addr`, externally launched IPC helper, `L1-kt-opencl` split out (12.28) |
| 6 | GLM 5.3 | M13–M14 | Scripts created by Do steps, must-fail probes, objective doc and dry-run checks, E7 checks in `check-all` |
| 7 | Kimi K3.1 | Decision coverage (all 67 rows) | 55/67 fully covered before fixes. Then fixed: LLD removed (GNU binutils links RISC-V), core coverage floors cannot be baselined, quarantine is a whole-slice tier change, `v0.4.0-m14` restored (Q2), real GPU execution required for E3, E8 lists 15.5 (disapplied by MISRA C:2025 itself) and scoped 8.7 (Q5), the Wine-only cap increase, the `clang -E` `.i` handoff and the 160-case reference-verifier oracle (E4), recursion banned in quarantine, the D19 limits pinned, the C++17 bundle and adopted fuzzing (Q3, Q8), and Horkos preconditions from hot asserts (Q13) |
| 8 | GLM 5.3 | Cold-start simulation (8 cards) | `RESUME.md` gained the sign-off check, the earlier-artifact rule, the undecided-detail rule and the scope guard; card-level blockers fixed in 0.0, 7.13, 12.30 and 13.22 |

Mechanical checks (`.work/validate_cards.py`, `.work/normalize_chain.py`): 279 cards in index order, every required section present, Previous/Next and On-completion lines generated from the index, card dependencies identical to the index, no forbidden mechanisms, no negative-fixture number used twice.

### 9.3 Items for Andrew's review (decided in the cards, flagged because they refine a locked decision)

1. **GPU execution route (GPU row, E3).** The locked plan said "SwiftShader-Subzero if it supports compute, else a real-GPU runner". SwiftShader is Vulkan-only and cannot run OpenCL-flavoured SPIR-V, so 12.30 records that probe as "not applicable". Execution goes through the OpenCL ICD loader on an opt-in GPU runner (self-hosted or `tartarus remote gpu`), never paid silently. Release (14.11) therefore needs one recorded real GPU run (`evidence/gpu-exec.json`). **You need a machine with a GPU and an OpenCL driver for E3.**
2. **CUDA ledger exception (Q26, 0.9 / 12.32).** The CUDA/NVRTC toolchain is LLVM-based. It is recorded as `scope: "user_supplied"`: opt-in, installed by the user, never shipped in the image, excluded from the shrink-only count.
3. **ARMv6-M float runtime (12.19).** A probe picks either Clang's shipped compiler-runtime builtins or GNU `arm-none-eabi` libgcc. Both are runtime libraries, not new tools, and are ledgered and measured.
4. **RISC-V linking (12.20).** GNU binutils `riscv64-linux-gnu-ld` links; Clang still compiles (Q34). LLD is never added (Q26).
5. **Rule 15.5.** MISRA C:2025 itself re-categorizes 15.5 as Disapplied, so the Tier 0 GCS shows three disapplied entries: 15.5 (by the standard), 19.2 and the public-header scope of 8.7 (both by the GRP, Q5).
6. **Preprocessor-free Tier 0 (Q43, Q44, Rev 8.1).** You chose the site-ID design. Your rule "zero impact on performance or capability" is written into 5.7 as a hard gate measured *before* any migration: bench ≥ 1.00× the recorded macro baseline within A/A noise, no call to `t_assert`/`t_hot_assert` anywhere in a production image, text size ≤ baseline. If it fails, the worker stops and reports to you; a macro is never brought back and the gate is never relaxed. Zero cost comes from three mechanisms, none of them a function-like macro: Tartarus deriving each site's id as the truncated SHA-256 of (repo-relative file, enclosing function, ordinal, normalized condition) and open-coding the site as `if (!(e)) { t_assert_fail(0x1A2B3C4DUL); }` in **every** production build (build, cc, bench, asm-check, size, export, release, freestanding, DOS 16/32, LEON3; AST-aware, gates re-run on it), and proof-gated `t_hot_assert` removal. You write `t_assert(cond)`: no id ever appears in source, there is no checked-in table and no `fix` step numbers anything; the per-build `assert_sites.json` is an artifact. Forked code keeps its `assert()` until a slice ratchets to Tier 0, where a fix producer converts it mechanically, and `tartarus explain`/`guide` teach the scheme. The rest of the preprocessor goes too (Q44): only `#include`, include guards and object-like constants remain; `extern "C"`, the inline switch, `T_RESTRICT`, `__CPROVER__`, lane type selection and sync switches are replaced by generated or registry-selected variants (5.11, 5.12). The GPU code is now called the **GPU map lane**. Binaries get smaller (no file, line or condition strings), which helps embedded and kernels.


7. **`restrict` and Rule 8.14 (Q14, 6.7). Approved by Andrew, 2026-12-04, on condition that Tier 0 stays uncompromised.** Rule 8.14 (Required) forbids `restrict`, so the speed promise of Q14 is delivered by an opt-in consumer variant: `export --std c99 --restrict` adds the qualifier only to `@tartarus-restrict` parameters, and its evidence says it is not a Tier 0 artifact (like the C++ `.hpp`). Tier 0 source and the default export never carry it; dropping the flag is the ratchet back to Tier 0. The entry non-overlap assert keeps the promise checked in every build.

### 9.4 Rev 8.1 rework and cross-examination (2026-12-04)

Rev 8.1 applies Q43 and Q44. It was reworked in two passes and cross-examined before and after.

1. **Cross-examination of Rev 8 against the new rulings.** Kimi K3.1 reviewed the first (explicit-id) amendment and raised 12 findings. All are adopted in the current cards:
   - The dual-mode inline definition conflicted with Rule 8.8 linkage, so the inline switch is deleted (5.11) and every production build open-codes asserts (5.7).
   - Only `t_hot_assert` must be side-effect free; `t_assert` evaluates once (5.8).
   - `static_checks` are probed only on the selected lanes, with `when` scoping (5.9).
   - A `t_hot_assert` proof is keyed by site id plus digests of source, dependencies, harness, CBMC options and unwind settings, and is re-run fresh on the export input (6.8).
   - Removal is refused when it would leave anything unused under Rules 2.2, 2.3, 2.6 or 2.7 (6.8).
   - The GPU kernel keeps `kt_step.c` as plain Tier 0; only the generated `kt_entry` stub is qualified (12.27–12.29).
   - The lint uses an owned-root predicate at both filter points (5.10, 5.12).
   - Dependencies and the Q43 typo are fixed.
   - The DeepSeek mechanical sweeps also caught a missed M5 row, a missing 6.5 dependency and a `TestSiteAssertGate/all_cores` env gate. These are fixed.
   - Three findings were refuted: `catalogue.go`/`tiermatrix.go` (3.2), `internal/gen/` (4.15) and `scripts/lint-runtimes.sh` (0.13) are created by earlier cards.
2. **Andrew's follow-up rulings.** Site ids are hidden: nothing is written in source and nothing is checked in. Ids are derived deterministically per build, so they work on forked code and are taught by `tartarus explain`/`guide`, not tribal knowledge. The GPU code is renamed "map lane". Every preprocessor use other than `#include`, include guards and object-like constants is removed with zero performance or capability cost.
3. **Rework.** Cards 5.7–5.12 were redrafted by OpenCode Go (DeepSeek V4.1 Flash) from the brief (`.work/AMEND-fnmacro-brief.md`, kept out of the published pack) and edited by the orchestrator. Cards 5.9, 5.10, 6.1, 6.7 and 6.8 were rewritten for hidden ids, `when`-scoped static checks, the injected verification header and export-generated `restrict`. The other milestones were swept for stale references (M2, M3, M4, M6, M10, M12, M13, plan, questions).
4. **Cross-examination of the new artifact.**
   - **Kimi K3.1 design review: 15 findings, all adopted.**
     - The C99 export emits `static inline` definitions instead of prototypes, and its `.c` omits them; the `.hpp` always carries the inline bodies, so the default C++ path keeps today's code shape (5.11).
     - `restrict` is an opt-in non-Tier-0 consumer variant (Rule 8.14, §9.3 item 7).
     - A hot-assert proof needs at least one instantiation and an API-boundary harness with nondeterministic arguments; otherwise the site is `not_checked`.
     - Fixed export pipeline order: proof, delete, open-code, emit, re-gate (6.8).
     - Per-lane generated `t_mutex_t` storage with probed size and alignment; the native view exists only in the OS adapter; ABI and threading tests on every pthreads lane (5.12).
     - `export --lane` and `gen check --all` (5.12).
     - `t_nondet_u64` moves to 6.4; `t_same_object` is added (6.1).
     - Site-scoped `site_salts` change only the salted id (5.8).
     - Raw-build `t_assert` bodies exist in every runtime, and the baseline covers every core (5.7).
     - Default-deny preprocessor dispatcher, including `#line` (5.12).
     - Typedef and label refusal tests, and a non-contradictory `restrict` grep (6.7, 6.8).
   - **DeepSeek mechanical sweep: four fixes.** The "map-tier" leftovers in 12.28 and the fixture-ownership wording; everything else was consistent.
   - **DeepSeek cold-start check: ten fixes.**
     - Bench workloads for the three cores are added in 5.7.
     - The open-coding tool contract is written out.
     - The missing test files are listed.
     - The second lint filter point is named consistently (`MacroDefined`).
     - `testdata/negative/` is excluded from the assert migration.
     - The `guide.go` edit is owned by 5.10.
     - Line references are marked "as of plan time; locate by symbol".
     - The compiler is taken from the lane registry.
     - The `T_ASSERT` count check is fixed.
     - The sync line range is fixed.
   - **Not adopted:**
     - "STATE awaits sign-off" is by design: Andrew signs off before CP 0.0.
     - The `tartarus_u64opt.h` directive concern does not apply: that header is Tier 1 and 4.1 already selects the lane without `#if`.

### 9.5 Rev 8.2 enforced clean-room amendment (2026-12-06)

Rev 8.2 applies the nine decisions locked in `rev82_cleanroom_grill_me_questions_decisions.md` (`R82-Q1`–`R82-Q9`, prefixed to avoid collision with main `questions_decisions.md` `Q1`–`Q9`) after the M3 fork audit found `core/t_json` derived from the reference implementation:

1. **Visibility boundary (`R82-Q1`):** Upstream reference checkouts live outside `~/Work` in `~/Reference/`, which is never mounted into the implementer's subagent jail; a pre-check fails if any declared upstream path lives inside `~/Work`.
2. **Code-free spec gate (`R82-Q2`):** Clean-room specs use structured Markdown (`Purpose`, `Public Contract & Invariants`, `Edge Cases & Error Semantics`, `Black-Box Test Vectors`, `Out-of-Scope / Upstream Gaps`) checked by pure-Go `L0-cleanroom-spec` (`T-L0-CLEANROOM-SPEC`), rejecting C/C++ code blocks, C/preprocessor syntax, and non-generic upstream internal identifiers.
3. **Locked `clean_room` manifest field (`R82-Q3`):** Optional manifest v2 object `clean_room: {spec, upstream: {name, url, commit, license}, evidence_log}`, locked via `clean_room_spec_hash` beside the lock digest (plus manifest fields in `manifest_hash`); required whenever a slice or its docs claim clean-room; rejected in schema v1.
4. **Dual-metric similarity gate (`R82-Q4`):** Pure-Go `L0-cleanroom-similarity` (`T-L0-CLEANROOM-SIMILARITY`) combines winnowed normalized C token n-grams (k=5, w=4) and non-generic identifier overlap, empirically calibrated so pre-redo `core/t_json` vs the reference implementation fails and independent/FIPS-discounted C passes (zero new foreign dependencies, Q26).
5. **Validated JSON evidence log (`R82-Q5`):** Versioned JSON log at `clean_room.evidence_log` (`docs/cleanroom/<slice>.json`) recording `spec_sha256`, spec/implementer session metadata, `upstream_outside_workspace: true`, similarity verdict, and parity/bench summary; validated by `L0-cleanroom-spec` and `tartarus audit --clean-room`.
6. **Beat-upstream acceptance `>= 1.00×` (`R82-Q6`):** Amends Q16, CP 5.5 (`L4-bench` default `min_throughput_ratio: 1.00`), and M13 (`t_json` and `t_sha256` `>= 1.00×`), plus explicit upstream-failing capability tests.
7. **Placement before CP 4.1 (`R82-Q7`–`R82-Q9`):** Inserts **CP 4.0a** (clean-room enforcement), **CP 4.0b** (unconditional clean-room redo of `core/t_sha256` from FIPS 180-4 with v0.4.0 improvements built in), and **CP 4.0c** (unconditional clean-room redo of both parser and `t_json_escape_str` in `core/t_json` from RFC 8259 with v0.4.0 improvements built in, deleting `THIRD-PARTY-NOTICES.md`). Folds `13.9–13.11` into `13.8` (superseded by `4.0c`) and `13.13–13.15` into `13.12` (superseded by `4.0b`), preserving all checkpoint IDs.

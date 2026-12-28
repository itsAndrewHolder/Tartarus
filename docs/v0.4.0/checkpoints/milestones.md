# v0.4.0 milestones (Rev 8.2)

Fifteen milestones, M0–M14 (Q2). Each ends with a pre-release tag `v0.4.0-m<n>`, a short walkthrough, and an EverOS milestone note. The milestone close is not a checkpoint: it runs after the last checkpoint of the milestone. Git writes need Andrew's go-ahead, once per milestone for its checkpoint commits (D1); tags and pushes are confirmed separately. Ids and dependencies: `checkpoints/index.md`.

**Total: 361 checkpoint rows (328 active, 13 superseded, 20 moved)**, as counted in `checkpoints/index.md`. After the Rev 8.2 sign-off there were 299 (279 in Rev 8, plus `2.10a`, `2.15a`, `4.0a`–`4.0c`, `4.6a`–`4.6d`, and `5.12a`; plus the cards added after the Rev 8.2 sign-off: Rev 8.3's `6.10a`–`6.10c` and Andrew's `6.12a` (2026-12-09), `7.12a`, `7.13a` and `7.13b` (2026-12-10), `7.13c`–`7.13e` (2026-12-11, CP 7.13 risk review); `13.9–13.11` superseded by `4.0c`, `13.13–13.15` by `4.0b`). Card writers copy each block below to the top of `checkpoints/M<n>.md`.

Every exit condition also includes these: all of the milestone's checkpoints are `done` in `STATE.md`; `go test ./...` and CI are green; `tartarus cleanup --json` reports 0 orphaned containers; the image is within the cap enforced by 0.5; the foreign-dependency ledger (0.9) has not grown without a recorded entry.

---

## M0: Trust baseline, distribution and repo hygiene

**Purpose.** Make the repo resumable from inside itself, give it CI, reproducible inputs, a measured image budget, a shrink-only foreign-dependency ledger and a two-command install path. Fix the known defects in Tartarus's own C before any new rule exists.
**Entry condition.** Andrew has signed off Rev 8.1 and given the go-ahead for 0.0 (installing the plan pack into `docs/v0.4.0/`).
**Exit condition.** `docs/v0.4.0/` is in the repo; the PR and nightly CI jobs are green; the image is published to GHCR by digest with an SBOM, and the CLI pulls it automatically; release binaries and `install.sh` work; the 4.5 GB cap and the shrink-only ledger check run in CI; fixtures `65_`/`66_` pass and the runtimes pass L1 except the two recorded findings.
**Checkpoints.** 0.0 … 0.13 (14)

## M1: Agent interface

**Purpose.** Turn diagnostics into something an agent can act on: a v2 schema with fingerprints and fixes, budgets, SARIF, `fix`, `repro` and an MCP server. Every later rule is born agent-native instead of being retrofitted.
**Entry condition.** `v0.4.0-m0` tagged; CI from 0.3 runs on every PR.
**Exit condition.** Reports validate against `schemas/report.v2.json`; `TestEveryRuleIsAgentNative` is a green CI gate over every existing rule; `tartarus fix`, `repro`, `--format sarif` and `tartarus mcp` (with `--print-config claude`) work end to end.
**Checkpoints.** 1.1 … 1.8 (8)

## M2: Fault localization and the MISRA compliance framework

**Purpose.** Point every crash, assert and trap at a `file:line`, and build the framework MISRA C:2025 requires before any compliance claim: facts table, coverage, enforcement and re-categorization plans, the zero-deviation gate, `audit --gcs` and the compliant-mechanism catalogue. With no permits, the Tier 0 GRP promotes every C90 Required guideline to Mandatory and every Advisory one to Required, except 19.2 (Disapplied).
**Entry condition.** `v0.4.0-m1` tagged; Diagnostic v2 (1.1) carries `file`/`line`/`related[]`.
**Exit condition.** Sanitizer, DOS and LEON3 fault fixtures are located; the facts table test pins 223/173; the GRP passes its legality check; `tartarus audit --gcs` lists every C90 guideline and directive with an owner and evidence kind; a Tier 0 deviation or an unrecorded suppression fails the gate; every own finding (including the runtime's 21.6/21.8 findings) is in the shrink-only baseline with an owning checkpoint.
**Checkpoints.** 2.1 … 2.18, plus 2.10a and 2.15a (20)

## M3: Compliance tiers, provenance and upgrade

**Purpose.** Give every slice a declared compliance tier with gates, stamps and a contagion firewall, so non-portability is loud and cannot leak into Tier 0. Allow isolated `.S` in Tier 0 slices, move the runtime assert onto it, and migrate v0.3.0 projects with `upgrade`.
**Entry condition.** `v0.4.0-m2` tagged; the GRP (2.9), the own-findings baseline (2.12) and review attestations (2.17) exist.
**Exit condition.** Manifest schema v2 and the lock pin compliance (`rulebook_rev` still 3); `explain --tiers` shows a fully classified tier × gate matrix; every gate result carries lane provenance and `fault_class`; Stamp v2, `T-STAMP-UNJUSTIFIED` and `T-L0-TIER-CONTAGION` fixtures pass; a Tier 0 slice with a documented `.S` file passes; the runtime assert is `write` + trap in `.S` on every lane and its two baseline findings are retired; `tartarus upgrade --to 0.4.0` upgrades `examples/ringbuf`.
**Checkpoints.** 3.1 … 3.12 (12)

## M4: The front door (any C in)

**Purpose.** Enforce the clean-room process (CP 4.0a) and wipe the clean-room slate with redos of `core/t_sha256` (CP 4.0b) and `core/t_json` (CP 4.0c), then let any C dialect and project shape in as-is: Tiers 1–3, the kernel profile, the C++ tiers (`cxx17/20/23_strict` and GNU C++ `gnu++17/20/23_linux`, every gate that can run on C++, `claim: none`; U3–U6, U10), generated sources, compdb import, adopted mode with a ratchet, and an executable-level oracle. Real code (the reference implementation and the reference verifier) is baselined early so the standard library is shaped by what it needs.
**Entry condition.** `v0.4.0-m3` tagged; the tier × gate matrix (3.2) and Stamp v2 (3.8) exist; Rev 8.2 signed off.
**Exit condition.** Clean-room gates (`L0-cleanroom-spec`, `L0-cleanroom-similarity`, `audit --clean-room`) pass with upstream clones outside `~/Work` (`~/Reference/`); `core/t_sha256` (4.0b) and `core/t_json` (4.0c) are clean-room redos beating upstream (`>= 1.00×`) with `THIRD-PARTY-NOTICES.md` removed; one E2E fixture per dialect tier passes, including the `c23_strict` no-claim banner and the kernel float fixture; bison/flex have a ledger entry and measured image delta; the reference project is adopted green with its C++ TUs as sibling `cxx*_strict` slices (only pre-C++17 TUs stay passengers); a `cxx*_strict` E2E fixture passes; the adopted ratchet fails a new leak; `exec_oracle`, `migrate`, `build` and the persona guides pass their tests; `tartarus gen check` regenerates generated files and diffs clean.
**Checkpoints.** 4.0a–4.0c, 4.1 … 4.15, plus 4.6a–4.6d for the C++ tiers (22)

## M5: Performance proof, scale and the preprocessor-free Tier 0

**Purpose.** Build the deterministic performance gates (size, asm-call cliffs, bench against an oracle) on a compliant `.S` cycle counter and the gate-result cache. Then make Tier 0 preprocessor-free (Q43, Q44, GM obj-constants Q1–Q8): hidden-site-ID `t_assert`, proven zero-penalty by those gates before any migration; no function-like macros; no conditional directives; zero user object-like `#define` constants (CP 5.12a) — only `#include` and one whole-file include guard per header remain (plus 4 temporary LEON3 MMIO macros until CP 12.15).
**Entry condition.** `v0.4.0-m4` tagged; the lane registry (3.3), Tier 0 `.S` support (3.4) and the `.S` runtime assert (3.5) exist.
**Exit condition.** Bench repeats stay within ±3%; `T-L4-SIZE-BUDGET`, `T-L4-ASM-CALL-CLIFF` and `T-L4-BENCH-REGRESSION` fixtures fail as expected; an unchanged slice re-verifies from the cache in under 1 s and a failure is never cached as a pass; every core runs at ≥ 1.00× the recorded macro baseline with no assert call in any production image and no size growth; Tartarus-owned Tier 0 C contains no function-like macro, no directive outside `#include` and one whole-file include guard per header, and zero user object-like `#define` constants (`T-L1-NO-FN-MACRO`, `T-L1-PP-ALLOWLIST`, and `T-L1-OBJ-MACRO-ENUM` clean; negative fixtures use `<next>` free slots `93+` since `67`–`92` are taken); C++ and C99 consumers work through export-generated wrappers.
**Checkpoints.** 5.1 … 5.12, plus 5.12a (13)

## M6: Runtime primitives (zero penalty)

**Purpose.** Provide the Tier 0 primitives that cost nothing at run time: wire and bit helpers, opaque `t_u64` with a per-lane backend, hot-path tools (the entry non-overlap assert with an opt-in, non-Tier-0 `restrict` export, proof-removable `t_hot_assert`), numerics and fixed point. Each is accepted by the M5 gates and by CBMC.
**Entry condition.** `v0.4.0-m5` tagged; `L4-asm-check` (5.4) and `L4-bench` (5.5) exist.
**Exit condition.** Wire primitives make zero out-of-line calls; bit, `t_u64` (pair vs native equivalence) and fixed-point CBMC proofs pass; `t_u64` representation dependence fails a fixture; `restrict`/no-qualifier byte-identity parity passes and `t_hot_assert` parity passes, and an unproven `t_hot_assert` is never removed by `export --release-hotpath`; float trace diff-exec and Kahan parity pass.
**Checkpoints.** 6.1 … 6.12, plus 6.10a–6.10c and 6.12a (16)

## M7: Static memory, OS adapters and the Tartarus standard library

**Purpose.** Give Tier 0 a replacement for everything MISRA bans, with zero deviations: typed static-capacity containers with automatic deterministic paging, strings, formatting, the `t_os` adapter family, `t_host`, options, graphs, rings, lists, sort and PRNG. A ban without a replacement is friction, so this milestone comes before the rule engine.
**Entry condition.** `v0.4.0-m6` tagged; isolated `.S` slices (3.4), the compliant-mechanism catalogue (2.14) and `t_u64` (6.4) exist.
**Exit condition.** Every M7 core is Tier 0 with CBMC, bench and fuzz harness (D20); the recursion ban fails a fixture in each of Tiers 1–3 and its hint names the `t_vec` worklist; `L4-spill` passes with forced minimum caches and injected spill faults, matching all-resident runs; `t_host` runs a hosted fixture on the POSIX backend (and its UART backend on a guest lane) with no `<stdio.h>` or `<time.h>`; the replacement invariant test passes; the Rev 8.3 speed cards (7.19b–7.19g) record their paired before and after, and the checkpoint scripts (7.19h–7.19l) pass their own tests. (The Win32 backend is accepted in M12, under Wine.)
**Checkpoints.** 7.1 … 7.27, plus 7.12a, 7.13a, 7.13b, 7.13c–7.13e, 7.15a, 7.17a, 7.19a and Rev 8.3's 7.19b–7.19l (47)

## M8: Native MISRA C:2025 engine

**Purpose.** Close the C90 coverage gaps with Tartarus's own licence-clean checkers, one rule family per checkpoint with registry entry, explain text, negative fixture and fingerprint (Axiom 7). It ends with a verification-only gate proving every C90 Mandatory rule has an enforcing owner.
**Entry condition.** `v0.4.0-m7` tagged; every replacement named by a ban exists (7.27); `t_host` and `t_os` exist for the confinement rule.
**Exit condition.** Every M8 rule's negative fixture fails and its positive fixture passes; `tartarus-core` is clean under 17.7; the directive owners from 2.18 are all `enforced` or review-attested; the coverage gate (8.39) shows each of the 14 C90 Mandatory rules (9.1, 12.5, 17.3, 17.4, 19.1, 21.13, 21.17–21.20, 22.2, 22.4–22.6) with an enforcing owner, and `audit --gcs` shows 0 unenforced Mandatory rules and 0 deviations.
**Checkpoints.** 8.1 … 8.44 plus 8.11a–8.11d, 8.21a, 8.21b, 8.21c, 8.21d, 8.21e, 8.21f, 8.21g, 8.21h, 8.21i, 8.21j, 8.21k, 8.21l, 8.27a, 8.27b, 8.28a, 8.28b and 8.33a (65 rows; 63 active, with 8.42 and 8.43 moved past v0.6.0 by Rev 8.3 Q6; 8.11a and 8.11b added by Andrew 2026-12-14, 8.11c and 8.11d by Andrew 2026-12-14 after the 8.11a close, 8.21a by Andrew 2026-12-15 after the CP 8.13 bug-class audit, 8.21b by Andrew 2026-12-15 during CP 8.21, 8.21c split from 8.21b by Andrew 2026-12-15, 8.21d to 8.21g added by Andrew 2026-12-16 during CP 8.21b, 8.21h by Andrew 2026-12-16 in the Go-until-Ambrosia grill-me, 8.21i by Andrew 2026-12-16 after CP 8.21e, 8.21j by Andrew 2026-12-16 during CP 8.21f's close, 8.21k by Andrew 2026-12-17 in the CP 8.21g decision pack, 8.21l by Andrew 2026-12-17 after CP 8.21k, 8.27a by Andrew 2026-12-18 during CP 8.27, 8.27b by Andrew 2026-12-18 after CP 8.27a, 8.28a by Andrew 2026-12-18 after CP 8.28, 8.28b by Andrew 2026-12-18 after CP 8.28a, 8.33a by Andrew 2026-12-19 after CP 8.33)

## M9: Concurrency, threads, embedded safety and bug-class closure

**Purpose.** Deliver Tier 0 concurrency with zero deviations (`t_atomic_u32`, `t_spinlock`, thread-safe paging containers, the `t_threads` start-up pool, `t_ctx`) plus the lock, C11 thread and atomic checkers (Q41 = B). Close the remaining bug classes: stack depth, resource and padding leaks, Trojan Source, ISR rules.
**Entry condition.** `v0.4.0-m8` tagged; the M8 rule harness (8.1), the `L4-spill` lane (7.19) and `t_os` clocks and wait/notify (7.14) exist.
**Exit condition.** ABBA and indirect self-deadlock fixtures fail; C11 checkers pass their fixtures on `c11_strict`; paging containers shared under `t_spinlock` pass cross-thread spill and invalidation tests under TSan and CBMC; `t_threads` passes CBMC slot bookkeeping and a TSan run, and returns `T_THREADS_FULL` instead of queuing; the 6 × 1.8 KB stack chain fails; every bug-class and ISR fixture fails as expected; `audit` prints the weak-memory limitation.
**Checkpoints.** 9.1 … 9.29, plus 9.13a–9.13m, 9.14a and 9.19a (44; 9.13a added by Andrew 2026-12-21 after CP 9.13, 9.13b–9.13e the same day after CP 9.13a, 9.13f and 9.13g on 2026-12-22 during CP 9.13c, 9.13h–9.13m the same day after CP 9.13e, 9.14a on 2026-12-25 after CP 9.13m, 9.24–9.27 on 2026-12-27 during CP 9.18, 9.28 the same day during CP 9.19, 9.19a and 9.29 on 2026-12-28 during CP 9.19)

## M10: Design rules and test rigor

**Purpose.** Enforce the API conventions (status enums, pointer + length, const, prefixes, invariants, header hygiene, cohesion caps) and raise test rigor with coverage floors, fuzzing and mutation. The rulebook moves to `rulebook_rev: 4` in 10.1, and fuzz and mutation run incrementally on every verify and in full at audit (Q28).
**Entry condition.** `v0.4.0-m9` tagged; the gate-result cache (5.6) and `upgrade` (3.12) exist.
**Exit condition.** `rulebook_rev: 4` is current and its migration fixtures pass through `upgrade`; the M10 rules pass their fixtures; a low-branch fixture fails the 100/90/80 floors; a seeded parser crash is found in under 2 s; a weak-assert fixture fails the mutation floor; per-slice verify time is recorded as a shrink-only KPI.
**Checkpoints.** 10.1 … 10.13 (13 rows; 12 active; 10.11 closes with 10.10)

## M11: Workspaces and packaging

**Purpose.** Verify many slices as one workspace with DAG, layer, fan-out, orphan and lock-sync rules, a bounded scheduler and workspace-wide aggregation. Export executables and kernel images that build with a plain `cc`.
**Entry condition.** `v0.4.0-m10` tagged; the gate-result cache (5.6) and stack call graph (9.10) exist.
**Exit condition.** Every W0 rule fixture fails as expected; a 10-slice workspace never exceeds the job limit; workspace stack, lock-order and `portable_ratio` reports are produced; an exported CLI builds with plain `cc`.
**Checkpoints.** 11.1 … 11.9 (9 rows; 5 active; 11.2–11.5 close with 11.1)

## M12: Platforms, domains and Windows

**Purpose.** Add the lanes v0.4.0 keeps (Wine with the Win32 backend, Cortex-M0, RISC-V bare metal), the HAL with linker-placed registers, call gates and call-plan FFI. Rev 8.3 Q2 (2026-12-12) moved wasm32, the ARM and RISC-V user-mode lanes, HPC acceleration, the GPU map lane and MPI (12.1–12.3, 12.5–12.7, 12.23–12.32) to wave 2 after v0.6.0, as lane-table rows written once in C. The AArch64, Thumb-2 and RISC-V 64 lanes (12.5–12.7) came back to v0.4.1 on 2026-12-23. Finish the user-facing platform story: forge CI templates with a cost guard, remote Windows, Docker Desktop, plain-folder onboarding and `tartarus cc`.
**Entry condition.** `v0.4.0-m11` tagged; `export` (11.9), `t_os` (7.12), `t_host` (7.20) and the sync hook contract (9.8) exist.
**Exit condition.** Each lane-adding checkpoint has recorded its live `doctor` probe, Dir 1.1 profile, ledger entry and measured image delta; the Win32 `t_host` fixture passes under `L4-win-exec`; the final all-lane diff-exec (12.22, re-cut by Rev 8.3 Q2 to the lanes v0.4.0 keeps) passes after Wine noise-guard classification; MMIO fixtures pass on LEON3 and RISC-V with no integer→pointer conversion; nothing billable runs without `--allow-paid-runners`; `CC="tartarus cc" make` builds the reference project with 0 orphans.
**Checkpoints.** 12.1 … 12.37, plus 12.13a (38 rows; 21 active, 16 moved to wave 2 by Rev 8.3 Q2, three of them (12.5–12.7) to v0.4.1 since; 12.11 closes with 12.10; 12.13a added by Andrew 2026-12-22 during CP 9.13d)

## M13: Reference domains and self-audit

**Purpose.** Prove the building blocks compose with one reference build per domain v0.4.0 keeps (embedded, OS, hosted workspace with Windows; Rev 8.3 Q2 moved the HPC and GPU examples to wave 2). Then bring every Tartarus-owned C core, runtime and tool to v0.4.0 Tier 0 with Tartarus itself, and gate the Go and C++ code too.
**Entry condition.** `v0.4.0-m12` tagged; every lane the examples use is live.
**Exit condition.** The three remaining `examples/*` (13.2–13.4) pass their gates in CI, with `workspace_pipeline` also run under `L4-win-exec` (E3 as amended by Rev 8.3 Q2: the HPC, GPU and WASM builds moved to wave 2); `make self-audit` produces a residue report; every core, every runtime and `tartarus-core` is Tier 0 with zero deviations; the root workspace reports `portable_ratio` = 100% (E6); `make check-all`, with full fuzz (10 s/slice) and full mutation (≥ 80% kill), is green in nightly CI; the Go and C++ hygiene gates are green.
**Checkpoints.** 13.1 … 13.24, plus 13.6a–13.6e (29 rows; 20 active; 13.6e closes with 13.6d; 13.6a–13.6e added by Andrew 2026-12-22 during CP 9.13d: 13.9–13.11 superseded by 4.0c, 13.13–13.15 superseded by 4.0b, 13.1 and 13.5 moved to wave 2 by Rev 8.3 Q2)

## M14: Forks, reference-verifier readiness and release

**Purpose.** Ship the two forks as standalone, evidence-backed upgrades, publish TartarusBench, prove reference-verifier readiness read-only, and finish the docs and two-command install. Then release v0.4.0.
**Entry condition.** `v0.4.0-m13` tagged; `make check-all` green; the self-audit residue report is reviewed.
**Exit condition.** Exit criteria E1–E11 hold: forks build standalone and match or beat upstream at ≥ 1.00×; `docs/ref-verifier-readiness.md` shows an empty gap list of Tartarus building blocks, and lists the reference verifier's own missing features (the full measured inventory with ids, not only loop and recursion; internal findings, 2026-12-05) separately with owner v0.5.0; no `t_hot_assert` is removed on the strength of an axiom-dependent reference-verifier result; the README commands pass verbatim in CI; the release checkpoint has re-run the full `check-all`; Andrew has reviewed the walkthrough and given the go-ahead; `v0.4.0` is tagged and the nightly job is green on the tag. `STATE.md` Next then names the follow-up pass of the v0.4.1 grill-me and the v0.4.1 plan pack, which come before any v0.5.0 planning (`docs/v0.4.1/grill_me_questions.md` §2 and §6).
**Checkpoints.** 14.1 … 14.11 (11)

# v0.4.0 checkpoint index (Rev 8.3, 2026-12-12)

This is the master list of every v0.4.0 checkpoint. Each row becomes exactly one card in `checkpoints/M<n>.md` (format: `checkpoints/_TEMPLATE.md`). `STATE.md` points at the current row; this file only changes when the plan changes.

**Totals:** **361 checkpoint rows (328 active, 13 superseded, 20 moved)** in 15 milestones: M0 14 · M1 8 · M2 20 · M3 12 · M4 22 · M5 13 · M6 16 · M7 47 · M8 65 (63 active, 2 moved) · M9 44 · M10 13 (12 active, 1 superseded) · M11 9 (5 active, 4 superseded) · M12 38 (21 active; 1 superseded, 16 moved) · M13 29 (20 active; 7 superseded, 2 moved) · M14 11. Rev 8.3 (grill-me on the plan of attack, 2026-12-12; decision rows Q1–Q20 in `STATE.md`, plan in `research/plan-of-attack-2026-12-12.md`) added 7.19b–7.19l and moved 20 cards out of v0.4.0: 18 breadth cards to wave 2 (Q2) and 8.42, 8.43 past v0.6.0 (Q6). A moved card keeps its id, row and card here and a row in `docs/v0.6.1/draft.md`; it is never silently dropped.

**How ids work.**
- An id is `<milestone>.<k>`, numbered from 1 within each milestone with no gaps. `0.0` is the only exception: it installs this plan pack into the repo, so a fresh session can resume from inside the Tartarus repo.
- Ids are final for Rev 8. Letter suffixes (`7.5a`) are used only for cards added after Rev 8 was frozen (`2.10a`, `2.15a`, `4.0a`–`4.0c`, `4.6a`–`4.6d`, `5.12a`, `6.10a`–`6.10c`, `6.12a`, `7.12a`, `7.13a`, `7.13b`, `7.13c`–`7.13e`, `7.15a`, `7.17a`, `7.19a`, and Rev 8.3's `7.19b`–`7.19l`). If a card turns out not to be atomic, the plan is revised and the index renumbered; `rev7-to-rev8.md` shows how the Rev 7 ids moved.
- The milestone close (full verification, walkthrough, tag `v0.4.0-m<n>`, EverOS note) is implicit after the last row of each milestone. It is not a checkpoint.

**Columns.**
- **Depends on:** checkpoints that must be done first. Only the listed ids are dependencies. Every one points backwards in the order (Axiom 9), so working the rows top to bottom always satisfies them; rows in M8–M10 with the same dependencies may be reordered among themselves.
- **Decisions:** the locked grill-me outcomes (`questions_decisions.md`) the card must restate (`U1`–`U8` are the 2026-12-05 decisions in `research/c23-header-defines_decisions.md` and `research/cxx-tier-and-c-users_decisions.md`, separate from the plan's D1–D20), with a short note where the outcome shapes the card. `Q39b` = the zero-deviation capability design, `GPU` = the GPU map lane, `FFI` = call-plan dispatch, `note` = the "`t_threads` is a v0.4.0 Tier 0 building block" ruling, `D10` = the amended HPC default. **`LR` (lane record)** = the checkpoint adds a lane or an external tool and must record its live `doctor` probe, its Dir 1.1 implementation-defined profile (2.10), its foreign-dependency ledger entry (0.9) and its measured image delta against the cap (0.5) (Axioms 6, 8, 12).
- **Rev 7 source:** where the work came from: `x.y` (kept, same id), `(renumbered)`, `(modified)`, `(split, part i/n)`, `(replaced)`, `new in Rev 8`, or `new in Rev 8.1` (the Q43 amendment).
- **Status:** `todo` or `done` (flipped at each checkpoint close; `STATE.md` stays the single progress pointer per `RESUME.md`), `superseded` (the work was absorbed by another card), or `moved` (a plan revision moved the card to a later release; the Decisions cell names the decision and the draft that holds its row). Superseded and moved rows are closed-out: they count in the row total, not as work left.

**Rules the list obeys.**
- Atomic: one card is one reviewable change that leaves CI green. Rev 7 rows that bundled unrelated work are split (see `rev7-to-rev8.md`). Four closes take several cards at once (Andrew 2026-12-22 (after CP 9.13e)): 10.10 with 10.11, 11.1 with 11.2–11.5, 12.10 with 12.11, 13.6d with 13.6e. The absorbed card is `superseded`, and every step and check of it stands in the card that closes it, as a part with its own commit.
- Axiom 7: one rule, or one rule family sharing a single detector, per checkpoint, wherever a rule lands (mostly M8–M11). One exception, by Andrew's ruling: the five workspace rules close together in 11.1; each has its own failing example and commit.
- Zero deviations in Tier 0 (Q39): no checkpoint creates or uses a deviation permit. Capabilities come from the compliant mechanisms in 2.14. With no permits, Q5's rule makes the Tier 0 GRP (2.9) promote **every** C90 Required guideline to Mandatory (Advisory → Required; 19.2 Disapplied; 8.7 Disapplied for public-header exports); the zero-deviation gate (2.11) enforces it.

**Placement decisions taken in this index.**
- Isolated `.S` support for Tier 0 slices lands early (3.4), and everything written in `.S` comes after it: the runtime assert (3.5), the cycle counter (5.1), `t_os`, `t_atomic_u32`, `t_ctx`, call gates and SIMD kernels. Per-slice linker scripts stay in M12 (12.14).
- `t_threads` (Q25 + note) lands in **M9 as 9.12**, after `t_atomic_u32` (9.5), `t_spinlock` (9.8), the cross-thread paging protocol (9.9), the stack call graph (9.10, which routes its stack-size classes) and `t_os` affinity (9.11); its wait/notify comes from `t_os` (7.14).
- **External memory (`t_extmem`) is not a separate module.** It is subsumed by the paged-storage core `core/t_page` (7.4: resident cache, pins, handles), its spill adapter (7.18: secure temp-file backing and the `RESIDENT_ONLY` / `SPILL_ALLOWED` / `DEGRADED_RESIDENT_ONLY` lane policy), the `L4-spill` lane (7.19) and the cross-thread protocol (9.9).
- The `t_os` adapter family (Q39b) is split by capability: core I/O and exit (7.12), clocks and wait/notify (7.14), signal flags (7.15), FP environment (7.16), sockets and event polling (7.17), affinity/NUMA (9.11), MPI (12.26). M7 accepts the POSIX and UART backends; the Win32 backend is accepted under Wine in 12.9.
- Recursion: the Rule 17.2 ban in Tiers 1–3 (7.7) lands right after `t_vec` (7.6), because its fix hint names the `t_vec` worklist.
- M8 closes the C90 Mandatory rules with one detector family per gap (8.33–8.38); 8.39 is a verification-only coverage gate.
- Diff-exec across every execution lane (12.22) comes after the last lane v0.4.0 keeps (Wine + Win32, ARMv6-M, RISC-V bare metal) and the Wine noise-guard classification (12.12). Rev 8.3 Q2 moved the wasm, AArch64, Thumb-2 and RISC-V user lanes and the wasm guard (12.1–12.3, 12.5–12.7) to wave 2 (12.5–12.7 are in v0.4.1 since 2026-12-23), so 12.22 is re-cut to 6.5, 12.8, 12.9, 12.12, 12.19 and 12.20. `L4-accel-diff` and the GPU scalar-reference diffs are separate accelerator-vs-scalar checks.
- The four Dir 4.5/4.6/4.8/4.9 lint rules move from Rev 7's 2.13 into M8 (8.12–8.15) to obey Axiom 7; 2.18 records them as the owners.
- The `rulebook_rev: 4` bump and its migration fixtures land with 10.1, not with manifest schema v2 (3.1).
- The runtimes reach full Tier 0 in 13.20; the final self-audit (13.22, full fuzz and mutation per Q28) depends on it, and the release (14.11) re-runs it.
- `tartarus attest` (14.1) now precedes the fork template (14.2), whose evidence bundle includes attestations (Axiom 9).


## M0: Trust baseline, distribution and repo hygiene (14)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 0.0 | Install the Rev 8.1 plan pack into the Tartarus repo at `docs/v0.4.0/` (plan.md, RESUME.md, STATE.md, checkpoints/); needs Andrew's go-ahead | none | D1 | new in Rev 8 | done |
| 0.1 | Generate the version from one `VERSION` file | 0.0 | — | 0.1 | done |
| 0.2 | Pin base images by digest and checksum toolchain downloads | 0.0 | — | 0.2 | done |
| 0.3 | Add the CI pull-request job | 0.1 | Q36 | 0.3 | done |
| 0.4 | Add the nightly image CI job | 0.2, 0.3 | Q36 | 0.4 (modified) | done |
| 0.5 | Report image layer sizes and enforce the 4.5 GB cap with a per-release ratchet | 0.4 | Q12, Q42 | 0.5 (modified) | done |
| 0.6 | Publish the digest-pinned GHCR image with an SBOM | 0.5 | Q36 | 0.4 (split, part 2/2) | done |
| 0.7 | Auto-pull the pinned image from the CLI | 0.6 | Q36 | new in Rev 8 | done |
| 0.8 | Ship release binaries with `install.sh` and `go install` | 0.1, 0.3 | Q36 | new in Rev 8 | done |
| 0.9 | Commit the foreign-dependency ledger with a shrink-only CI check | 0.2, 0.3 | Q26 | new in Rev 8 | done |
| 0.10 | Fix the uninitialized `res` read in `cmd_diff` | 0.3 | — | 0.6 (split, part 1/2) | done |
| 0.11 | Check the ignored `fwrite`/`putchar` returns in `tartarus-core` | 0.3 | — | 0.6 (split, part 2/2) | done |
| 0.12 | Rename `t_cscan`'s `T_TIER_*` constants to triage classes | 0.3 | — | 0.7 (renumbered) | done |
| 0.13 | Make the runtime UART output iterative and put the runtimes under L1 | 0.3 | Q22, Q39 | 0.8 (modified) | done |

## M1: Agent interface (8)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 1.1 | Define Diagnostic v2 and report schema 2 | 0.3 | D18 | 1.1 | done |
| 1.2 | Add diagnostic budgets and fingerprint grouping | 1.1 | D3 | 1.2 | done |
| 1.3 | Feed repeated fingerprints into the circuit breaker | 1.1 | — | 1.3 | done |
| 1.4 | Emit SARIF 2.1.0 | 1.1 | — | 1.4 | done |
| 1.5 | Add the `tartarus fix` engine | 1.1 | D14 | 1.5 | done |
| 1.6 | Gate every rule on `TestEveryRuleIsAgentNative` | 1.1, 1.5 | — | 1.6 | done |
| 1.7 | Attach a `repro` command to every failing gate | 1.1 | — | 1.7 | done |
| 1.8 | Serve `tartarus mcp` over stdio with `--print-config` | 1.1, 1.5 | D16, Q36 | 1.8 | done |

## M2: Fault localization and the MISRA compliance framework (20)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 2.1 | Symbolize sanitizer traces to `file:line:col` | 1.1 | D4 | 2.1 | done |
| 2.2 | Parse guest assert markers into `file`/`line` fields | 1.1 | D4 | 2.2 | done |
| 2.3 | Locate LEON3 traps with addr2line and an objdump excerpt | 1.1 | D4 | 2.3 | done |
| 2.4 | Locate DOS crashes through the Watcom map file | 1.1 | D4 | 2.4 | done |
| 2.5 | Commit the facts-only MISRA C:2025 table | 0.3 | Q4 | 2.5 (split, part 1/2) | done |
| 2.6 | Add the opt-in licence-holder text hook | 2.5 | Q4 | 2.5 (split, part 2/2) | done |
| 2.7 | Build the guideline coverage table and `explain --misra` | 2.5 | Q5 | 2.6 (renumbered) | done |
| 2.8 | Re-key the legacy Cppcheck map to 2025 numbering | 2.5 | — | 2.7 (renumbered) | done |
| 2.9 | Write the enforcement plan and the Tier 0 GRP: every C90 Required → Mandatory, Advisory → Required, 19.2 Disapplied | 2.7 | Q5, Q39 (zero permits, so Q5 promotes every Required; 8.7 Disapplied for public-header exports) | 2.8 (split, part 1/4) | done |
| 2.10 | Generate the Dir 1.1 implementation-defined profile per lane | 2.5 | Q40, Q15 | 2.10 | done |
| 2.10a | Ship Watcom's own 16-bit math libraries so `L2-dos` really runs in 16-bit mode | 2.10 | grill `dos16_float_decisions.md` Q1–Q3 | none (added 2026-12-04) | done |
| 2.11 | Fail unrecorded suppressions and enforce zero deviations in Tier 0 | 2.9 | Q39 | 2.8 (split, part 2/4) | done |
| 2.12 | Baseline Tartarus's own pre-existing findings (shrink-only) | 2.11, 0.13 | Q39 | 2.8 (split, part 3/4) | done |
| 2.13 | Add `tartarus audit --gcs` | 2.7, 2.9, 2.12 | Q39 | 2.8 (split, part 4/4) | done |
| 2.14 | Publish the compliant-mechanism catalogue | 2.13 | Q39, Q39b, D10 | 2.9 (replaced) | done |
| 2.15 | Build the C90 undefined-behaviour ledger | 2.7 | — | 2.11 (renumbered) | done |
| 2.15a | Add the `L1-c23-forward` gate | 2.15 | Andrew 2026-12-04: Tier 0 must stay forward-compatible with C23 | none (found by the 2026-12-04 Tier 0 audit) | done |
| 2.16 | Record compiler-enforced guidelines with fixtures | 2.7 | — | 2.12 (renumbered) | done |
| 2.17 | Add locked per-slice review attestations | 2.13 | Q39 | 2.13 (split, part 1/6) | done |
| 2.18 | Give every C90 directive an owner and an evidence kind | 2.10, 2.14, 2.16, 2.17 | Q39, D10 | 2.13 (split, part 2/6) | done |

## M3: Compliance tiers, provenance and upgrade (12)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 3.1 | Introduce manifest schema v2 | 0.1 | D5, Q39b (no feature-test macros in Tier 0 `defines`); `rulebook_rev` stays 3 until the 10.1 bump | 3.1 (modified) | done |
| 3.2 | Define the tier × gate matrix | 3.1 | Q6 | 3.2 | done |
| 3.3 | Add the lane registry with toolchain provenance | 3.1 | D18 | 3.3 | done |
| 3.4 | Accept isolated `.S` files in Tier 0 slices | 3.1, 3.3, 2.17 | Q39, D10 | new in Rev 8 | done |
| 3.5 | Replace the runtime assert with `write` + trap in isolated `.S` | 2.2, 2.12, 2.14, 3.4 | Q39 | new in Rev 8 | done |
| 3.6 | Add `fault_class` with signal-status decoding | 1.1, 3.3 | D18 | 3.4 (split, part 1/2) | done |
| 3.7 | Contract-lock `negative_probes` | 3.6 | D18 | 3.4 (split, part 2/2) | done |
| 3.8 | Ship Provenance Stamp v2 | 3.1 | D2 | 3.5 (renumbered) | done |
| 3.9 | Add `T-STAMP-UNJUSTIFIED` | 3.8 | D2 | 3.6 (renumbered) | done |
| 3.10 | Add the `T-L0-TIER-CONTAGION` firewall | 3.1 | D2, Q10 | 3.7 (renumbered) | done |
| 3.11 | Report non-portable code loudly | 3.2, 3.8 | D2 | 3.8 (renumbered) | done |
| 3.12 | Add `tartarus upgrade --to 0.4.0` | 3.1, 3.8 | D15 | 3.9 (renumbered) | done |

## M4: The front door (any C in) (22)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 4.0a | Enforce the clean-room process (visibility boundary, `L0-cleanroom-spec`, locked `clean_room`, `T-L0-CLEANROOM-SIMILARITY`, JSON evidence log & `audit --clean-room`) | 2.13, 3.1, 3.2 | Rev 8.2 Q1–Q5, Q26 | new (Rev 8.2) | done |
| 4.0b | Clean-room redo of `core/t_sha256` from FIPS 180-4 | 4.0a | Rev 8.2 Q1–Q6, Q9, Q29, Q31, Q39 | new (Rev 8.2) | done |
| 4.0c | Clean-room redo of `core/t_json` (parser + escaper) as Tartarus's own, per RFC 8259 | 4.0a, 4.0b | Rev 8.2 Q1–Q8, Q22, Q29, Q39 | new (Rev 8.2) | done |
| 4.1 | Add Tier 1 `c89_lp64` with the `tartarus_u64opt.h` operator header | 2.10, 3.2, 3.3, 3.8 | Q15 | 4.1 (modified) | done |
| 4.2 | Parameterize the gates by `c99`/`c11`/`c17` | 3.2 | D5, Q6 | 4.2 | done |
| 4.3 | Apply the per-dialect MISRA floor | 4.2, 2.5 | Q6 | 4.3 | done |
| 4.4 | Carve out `c23_strict` with no MISRA claim | 4.2 | Q6, D5 | 4.4 | done |
| 4.5 | Add the `gnu*_linux` Tier 3 with `-fanalyzer` and GNU inventory | 4.2 | Q6, D5 | 4.5 | done |
| 4.6 | Add the `gnu11_kernel` profile | 4.5 | D6 | 4.6 | done |
| 4.6a | Add the C++ tiers `cxx17_strict`, `cxx20_strict`, `cxx23_strict` and the GNU C++ tiers `gnu++17_linux`, `gnu++20_linux`, `gnu++23_linux` to the contract | 3.1, 3.2, 3.10 | U3, U4, U5, U9, U10 | none (Andrew 2026-12-05 reopened Q3) | done |
| 4.6b | Compile and check C++ slices with C++ drivers | 4.2, 4.6a | U3, U5, U8 | none (Andrew 2026-12-05 reopened Q3) | done |
| 4.6c | CBMC best effort for C++ and GNU, with honest skips | 4.6b | U6, U7 | none (Andrew 2026-12-05 reopened Q3) | done |
| 4.6d | A C++ reference slice, C++-aware triage and teaching text | 4.6a, 4.6b, 4.6c | U3, U4, U8 | none (Andrew 2026-12-05 reopened Q3) | done |
| 4.7 | Verify generated sources at their declared tier (pinned bison/flex: ledger entry + measured image delta) | 3.1, 0.5, 0.9 | Q7, Q12, Q26 | 4.7 | done |
| 4.8 | Import `compile_commands.json` in `triage --compdb` | 3.1 | Q11 | 4.8 | done |
| 4.9 | Add adopted mode, with C++ TUs as `cxx*_strict` slices (pre-C++17 TUs as passengers) | 4.8 | Q8, Q3, U3 | 4.9 (modified) | done |
| 4.10 | Add the per-rule, per-leak adopted ratchet | 4.9 | Q9 | 4.10 | done |
| 4.11 | Add `exec_oracle` | 4.9 | Q8 | 4.11 | done |
| 4.12 | Add `tartarus migrate` with the shrink-only `TierRatchet` | 3.8, 4.2 | D13 | 4.12 | done |
| 4.13 | Add `tartarus build` | 3.3 | Q11 | 4.13 | done |
| 4.14 | Add persona guides | 4.6, 4.9, 4.6d | Q22 | 4.14 | done |
| 4.15 | Add the `tartarus gen` code-generator framework with `gen check` | 4.7 | Q7, Q39 (generator command recorded in the manifest; typed containers via generator, no function-like macros) | new in Rev 8 | done |

## M5: Performance proof, scale and the preprocessor-free Tier 0 (13)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 5.1 | Read a cycle counter from isolated `.S` per lane | 3.5, 3.3, 3.4 | Q39 | 5.1 (split, part 1/2) | done |
| 5.2 | Add the C89 bench harness and `tartarus bench` | 5.1 | Q39 | 5.1 (split, part 2/2) | done |
| 5.3 | Add `L4-size` budgets | 3.3 | — | 5.2 (renumbered) | done |
| 5.4 | Add `L4-asm-check` | 3.3 | D7 | 5.3 (renumbered) | done |
| 5.5 | Add `L4-bench` against `bench_oracle` | 5.2 | Q16, D7 | 5.4 (renumbered) | done |
| 5.6 | Add the content-addressed gate-result cache | 0.4, 3.3 | Q28 | 5.5 (renumbered) | done |
| 5.7 | Record the macro baseline, add hidden-site-ID `t_assert` with production open-coding, and pass the zero-penalty gate | 5.3, 5.4, 5.5, 3.5 | Q43 (baseline recorded first; ≥ 1.00×, no assert call in any production image, size ≤ baseline; a regression stops the work, never a macro) | new in Rev 8.1 | done |
| 5.8 | Add deterministic site ids, the per-build site table, per-site CBMC properties over every input, guest decoding and `T-L1-ASSERT-FORM` | 5.7, 1.5, 4.15 | Q43, Q13 (no ids in source, no checked-in table) | new in Rev 8.1 | done |
| 5.9 | Replace `T_STATIC_ASSERT` with manifest `static_checks` probed per selected lane and delete it | 5.8, 2.10, 3.3 | Q43, Q44 (no negative-array typedef in source, Rule 2.3) | new in Rev 8.1 | done |
| 5.10 | Migrate every `T_ASSERT` to `t_assert`, delete the macro and enforce `T-L1-NO-FN-MACRO` on all Tartarus-owned C with an empty allow-list | 5.9 | Q43, Q13, D17 | new in Rev 8.1 | done |
| 5.11 | Replace the `extern "C"` blocks and the dual-mode inline switch with export-generated `.hpp` wrappers and per-target headers | 5.10, 4.15 | Q44, Q3 (C++ consumer-only), Q14 (`T_RESTRICT` becomes export-generated) | new in Rev 8.1 | done |
| 5.12 | Remove the remaining conditional directives and enforce `T-L1-PP-ALLOWLIST` with its `explain`/`guide` teaching | 5.11, 2.10, 3.3, 4.15 | Q44, Q39b (no feature-test macros), Q15 (lane types generated) | new in Rev 8.1 | | done |
| 5.12a | Convert the Tier 0 object-like constants to typed `enum`/`const`, `gen table` output and `t_const`, and enforce `T-L1-OBJ-MACRO-ENUM` | 5.12, 5.7, 5.4, 5.3, 5.2, 4.15, 3.3, 2.10, 2.12, 2.14 | GM obj-constants Q1-Q8 | new (GM obj-constants, 2026-12-04) | done |

## M6: Runtime primitives (zero penalty) (16)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 6.1 | Add the CBMC nondet helpers to the toolchain-injected verification header | 5.12 | Q44 | 6.1 (modified in Rev 8.1) | done |
| 6.2 | Add the wire primitives | 5.4 | — | 6.2 | done |
| 6.3 | Add the bit primitives | 5.4 | — | 6.3 | done |
| 6.4 | Add the opaque `t_u64` API with the 32-bit pair backend | 5.4 | Q15 | 6.4 (replaced, part 1/3) | done |
| 6.5 | Add the native LP64 `t_u64` backend, selected per lane | 6.4, 2.10, 3.3, 5.9 | Q15 | 6.4 (split, part 2/3) | done |
| 6.6 | Forbid dependence on the `t_u64` representation | 6.5 | Q15 | 6.4 (split, part 3/3) | done |
| 6.7 | Add the non-aliasing promise: entry non-overlap assert plus opt-in export `restrict` | 5.4, 5.10, 5.11 | Q14, Q44 (no `T_RESTRICT` macro; opt-in `export --std c99 --restrict` inserts `restrict` on `@tartarus-restrict` parameters, labelled a non-Tier-0 consumer build, Rule 8.14) | 6.5 (split, part 1/2; modified in Rev 8.1) | done |
| 6.8 | Add `t_hot_assert`, removed only by `export --release-hotpath` after a fresh per-site CBMC proof | 5.4, 5.10 | Q13, Q43 (hidden site ids; proof keyed by site id + source/dependency/harness/option digests) | 6.5 (split, part 2/2; modified in Rev 8.1) | done |
| 6.9 | Add word-wise `t_secure_zero_u32` | 5.4 | — | 6.6 (split, part 1/2) | done |
| 6.10 | Add `t_emit_f64_bits` and the `-ffp-contract=off` policy | 5.4 | D10, Q35 | 6.6 (split, part 2/2) | done |
| 6.10a | Add the `t_f64` reference multiply and its lane twins | 6.10, 6.4 | D10 | new (Rev 8.2 amendment, 2026-12-09; first labelled Rev 8.3) | done |
| 6.10b | Add the `t_f64` reference divide and route Tier 0 multiply and divide through `t_f64` | 6.10a | D10 | new (Rev 8.2 amendment, 2026-12-09; first labelled Rev 8.3) | done |
| 6.10c | Shrink runtime assembly to the minimal port kit | 3.4, 3.5, 5.1 | Q39 | new (Rev 8.2 amendment, 2026-12-09; first labelled Rev 8.3) | done |
| 6.11 | Add compensated summation `t_f64_sum` | 6.10 | D10 | 6.7 (renumbered) | done |
| 6.12 | Add saturating `t_q15`/`t_q31` fixed point | 5.4 | Q17 | 6.8 (renumbered) | done |
| 6.12a | Run slice tests on 32-bit DOS too | 6.12, 2.10a | Andrew 2026-12-09 | none (found during CP 6.12) | done |

## M7: Static memory, OS adapters and the Tartarus standard library (47)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 7.1 | Declare the storage policy without allocation | 3.1, 3.8, 2.14 | Q39, Q20, Q21 | 7.1 (modified) | done |
| 7.2 | Build `t_arena` over caller-supplied storage | 7.1 | Q20, Q39 | 7.2 (modified) | done |
| 7.3 | Add `t_arena_add_chunk` | 7.2 | Q20 | 7.3 | done |
| 7.4 | Build the resident paged-storage core | 7.1, 6.3, 4.15 | Q39b, Q19 | new in Rev 8 | done |
| 7.5 | Build `t_pool` on paged storage with packed handles | 7.4 | Q19, Q39 | 7.4 (modified) | done |
| 7.6 | Build `t_vec`, the sanctioned worklist | 7.4 | Q21, Q22, Q39b | 7.5 (modified) | done |
| 7.7 | Enforce the Rule 17.2 recursion ban in Tiers 1–3 with a `t_vec` worklist fix hint | 4.3, 7.6 | Q22 (banned in Tiers 0–3, allowed only in adopted code; one fixture per tier) | new in Rev 8 | done |
| 7.8 | Build `t_map` with byte-string and `u32` keys | 7.6 | Q21, Q39b | 7.6 (modified) | done |
| 7.9 | Add `t_str` views and the cursor reader | 7.1 | Q30 | 7.7 (split, part 1/2) | done |
| 7.10 | Add `t_str` number parsing | 7.9, 6.4 | Q15 | 7.7 (split, part 2/2) | done |
| 7.11 | Build the `t_sb` string builder on static or paged storage | 7.4, 7.9 | Q21, Q39 | 7.8 (modified) | done |
| 7.12 | Add the `t_os` core adapter for I/O and exit status (POSIX and UART backends) | 3.4, 2.10 | Q39, Q39b (Win32 backend accepted under Wine in M12) | new in Rev 8 | done |
| 7.12a | Cut L5-cbmc wall time with no loss of assurance | 7.12, 7.10, 6.12a | Andrew 2026-12-10 | none (found during CP 7.12) | done |
| 7.13a | Fold per-lane implementation selection into one selection model | 7.12, 6.5, 3.4 | Andrew 2026-12-10 | none (found while starting CP 7.13) | done |
| 7.13b | Make each test its own program, selected per lane, with an expected exit status | 7.13a, 7.12a, 6.5 | Andrew 2026-12-10 | none (found while doing CP 7.13) | done |
| 7.13 | Add the generated `.S` OS-call thunk fallback for lanes whose headers lack strict-C89 declarations | 7.13b, 7.13a, 7.12, 3.4 | Q39 leftover 2, Q26 | new in Rev 8 | done |
| 7.13c | Make the sanitizers see the memory a thunk's system call reads and writes | 7.13, 7.13b | Andrew 2026-12-11 | none (found during CP 7.13) | done |
| 7.13d | Run OS-calling slices on real Linux kernels: SPARC (sun4u) and native i386 | 7.13c, 7.13, 7.13b | Andrew 2026-12-11 | none (found during CP 7.13) | done |
| 7.13e | Add the sparc64 (LP64 big-endian) lane, its thunks and its kernel row | 7.13d, 7.13c, 7.13 | Andrew 2026-12-11 | none (found during the CP 7.13 risk review) | done |
| 7.14 | Add `t_os` clocks and wait/notify | 7.12, 7.13, 7.13c, 7.13d, 7.13e | Q39b | new in Rev 8 | done |
| 7.15 | Add `t_os` signal flags | 7.12, 7.13 | Q39b | new in Rev 8 | done |
| 7.15a | Faster iteration with zero capability or accuracy loss | 7.15, 7.12a | Andrew 2026-12-11 | none (inserted during CP 7.15) | done |
| 7.16 | Add `t_os` floating-point environment control | 7.12, 7.13 | Q39b | new in Rev 8 | done |
| 7.17 | Add `t_os` sockets and event polling | 7.12, 7.13 | Q39b | new in Rev 8 | done |
| 7.17a | Faster `make dogfood` and `make test-e2e` with zero capability or accuracy loss | 7.17, 7.15a, 7.12a | Andrew 2026-12-11 (grill-me Q1–Q7) | none (inserted after CP 7.17) | done |
| 7.18 | Add the spill adapter and the lane paging policy | 7.4, 7.12 | Q39b | new in Rev 8 | done |
| 7.19 | Add the `L4-spill` fault-injection lane (lane record: `doctor` probe, Dir 1.1 profile; no new tool, image delta 0) | 7.5, 7.6, 7.8, 7.11, 7.18, 2.10, 0.5, 0.9 | Q39b, Axioms 6/8/12 | new in Rev 8 | done |
| 7.19a | Page `t_map` and `t_sb` through the spill store and pass `L4-spill` on them | 7.19, 7.18, 7.6, 7.8 | Andrew 2026-12-12, Q39b | none (inserted during CP 7.19) | done |
| 7.19b | Run the E2E suite in parallel, build each fixture once, and select affected tests per checkpoint | 7.17a, 7.15a | Rev 8.3 Q4 (speed card S.3) | none (Rev 8.3) | done |
| 7.19c | Write new E2E tests as transcripts replayed by a small runner | 7.19b | Rev 8.3 Q13, Q14+ | none (Rev 8.3) | done |
| 7.19d | Mount the runner from the host and settle the gate key design | 7.17a, 7.15a | Rev 8.3 Q4 (speed card S.1) | none (Rev 8.3) | done |
| 7.19e | Key each gate on its own code closure | 7.19d | Rev 8.3 Q4 (speed card S.2) | none (Rev 8.3) | done |
| 7.19f | Give every L5 harness its own time budget and name slow harnesses | 7.17a, 7.19a | Rev 8.3 Q4 (speed card S.4) | none (Rev 8.3) | done |
| 7.19g | Choose the L5 assert form per program by measurement | 7.19f, 7.19a | Rev 8.3 Q5 (speed card S.4b) | none (Rev 8.3) | done |
| 7.19h | Add `scripts/checkpoint-close.sh` | 7.15a | Rev 8.3 Q16 | none (Rev 8.3) | done |
| 7.19i | Generate the skill command list and the rule docs | 7.19h | Rev 8.3 Q17 | none (Rev 8.3) | done |
| 7.19j | Add `scripts/drift-check.sh` for every remaining sync edge | 7.19h, 7.19i | Rev 8.3 Q16, Q17 | none (Rev 8.3) | done |
| 7.19k | Add `scripts/card-verify.sh` | 7.19h | Rev 8.3 Q16 | none (Rev 8.3) | done |
| 7.19l | Print report figures and the next `/goal` block by script | 7.19h, 7.19k | Rev 8.3 Q15 | none (Rev 8.3) | done |
| 7.20 | Build `t_host` on `t_os` (POSIX and UART; the Win32 fixture lands in M12) | 7.9, 7.12 | Q23, Q39 | 7.10 (modified) | done |
| 7.21 | Add `t_opt` over `t_host` argv | 7.20 | Q23 | 7.11 (renumbered) | done |
| 7.22 | Add `t_topo` | 7.6, 7.8 | — | 7.12 (renumbered) | done |
| 7.23 | Promote `examples/ringbuf` to `core/t_ring` | 7.1 | — | 7.13 (renumbered) | done |
| 7.24 | Add `t_list` over `t_pool` | 7.5 | — | 7.14 (renumbered) | done |
| 7.25 | Add `t_sort` | 7.1 | — | 7.15 (renumbered) | done |
| 7.26 | Add `t_prng` on `t_u64` | 6.4 | Q15 | 7.16 (modified) | done |
| 7.27 | Enforce the replacement invariant | 7.14, 7.15, 7.20, 7.25, 7.26 | — | 7.9 (renumbered) | done |

## M8: Native MISRA C:2025 engine (65)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 8.1 | Scaffold `checks_misra25.cpp` and the rule test harness | 1.6, 2.7 | D17 | 8.1 | done |
| 8.2 | Extend the tentative-definition check to Rules 8.18 and 8.19 | 8.1 | D17 | 8.2 | done |
| 8.3 | Check Rule 11.11 with a `!= NULL` fix-it | 8.1 | D17 | 8.3 | done |
| 8.4 | Check Rule 17.7 with a `(void)` fix-it | 8.1 | D17 | 8.4 | done |
| 8.5 | Check Rule 19.3 | 8.1 | Q39 | 8.5 (split, part 1/2) | done |
| 8.6 | Add the Tartarus tagged-union rule that replaces Rule 19.2 | 8.5, 2.9 | Q39, Q5 | 8.5 (split, part 2/2) | done |
| 8.7 | Check Rule 11.4 everywhere in Tier 0 | 8.1 | Q39 | 8.6 (modified) | done |
| 8.8 | Check Rules 18.2 and 18.3 | 8.1 | D17 | 8.7 (split, part 1/2) | done |
| 8.9 | Check Rule 18.6 | 8.1 | D17 | 8.7 (split, part 2/2) | done |
| 8.10 | Guard float boundaries (Dir 4.15) | 8.1 | D17 | 8.8 (renumbered) | done |
| 8.11 | Track taint at `t_os` and `t_host` boundaries (Dir 4.14) | 8.1, 7.20 | Q39 | 8.9 (modified) | done |
| 8.11a | Guard against loosening: strictness ratchet with Andrew-signed ledger | 8.11, 7.19h | Andrew 2026-12-14: option B, SSH-signed ledger | new (Andrew 2026-12-14) | done |
| 8.11b | Replace the `t_f64` Dir 4.15 exemptions with a detected mechanism | 8.10, 8.11, 8.11a | Andrew 2026-12-14: option A, detected by construction | new (Andrew 2026-12-14) | done |
| 8.11c | `L4-win-llp64` drops only the diagnostics located in mingw headers | 8.11a | Andrew 2026-12-14: fix card for L-010, run before 8.11b | new (Andrew 2026-12-14) | done |
| 8.11d | A Tier 0 slice that CBMC cannot read fails `L5-cbmc` | 8.11a | Andrew 2026-12-14: Tier 0 front-end failure fails, other tiers keep the skip; run before 8.11b | new (Andrew 2026-12-14) | done |
| 8.12 | Check typographically ambiguous identifiers (Dir 4.5) | 8.1, 2.18 | D17 | 2.13 (split, part 3/6) | done |
| 8.13 | Require sized numeric typedefs (Dir 4.6) | 8.1, 2.18 | D17 | 2.13 (split, part 4/6) | done |
| 8.14 | Check struct hiding (Dir 4.8) | 8.1, 2.18 | D17 | 2.13 (split, part 5/6) | done |
| 8.15 | Register Dir 4.9 on the function-like-macro check | 8.1, 2.18 | D17 | 2.13 (split, part 6/6) | done |
| 8.16 | Expand the legacy `misra_map` to the remaining rules | 8.1, 2.8 | D17 | 8.10 (split, part 1/2) | done |
| 8.17 | Tag guidelines with Addendum 5 CWE ids | 2.7 | D17 | 8.10 (split, part 2/2) | done |
| 8.18 | Wire the fix-producer registry into `tartarus fix` with the 10.3 producer | 1.5, 8.1 | D14 | 8.11 (renumbered) | done |
| 8.19 | Extend `tartarus audit` with the contract-lock report (`--locks`) | 2.13, 3.11 | Q39, Q7 | 8.12 (modified) | done |
| 8.20 | Complete the banned-library table | 8.1, 7.27 | Q39 | 8.13 (modified) | done |
| 8.21 | Confine OS interfaces to `t_os` and ban `<stdio.h>`/`<time.h>` in Tier 0 | 8.20, 7.20 | Q39, Q39b | 8.14 (modified) | done |
| 8.21b | One system-call stub per CPU: shrink the hand-written assembly | 8.21, 7.16, 7.13c | Andrew 2026-12-15 | new in Rev 8.3 (2026-12-15) | done |
| 8.21d | Verify fast: one fresh run feeds the rest, a five-minute preflight, a guarded amend | 8.21b | Andrew 2026-12-16 | new in Rev 8.3 (2026-12-16) | done |
| 8.21e | Hecatoncheires: verify faster with binary-keyed results and slices side by side on the island | 8.21d, 7.15a, 7.19e | Andrew 2026-12-16 | new in Rev 8.3 (2026-12-16) | done |
| 8.21h | The strictness guard sees names held in constants | 8.21e, 8.11a | Andrew 2026-12-16 (Go until Ambrosia Q7) | new in Rev 8.3 (2026-12-16) | done |
| 8.21i | Slice tests out of `internal/gates`: a gate edit re-tests only gate code | 8.21e | Andrew 2026-12-16 (after CP 8.21e) | new in Rev 8.3 (2026-12-16) | done |
| 8.21f | Near-assembly speed experiment: three routines, four ways | 8.21i, 8.21h, 8.21e, 5.7 | Andrew 2026-12-16 | new in Rev 8.3 (2026-12-16) | done |
| 8.21j | Close on a fast check; the full fresh run trails one card behind | 8.21f, 8.21e, 8.21d | Andrew 2026-12-16 (after CP 8.21f) | new in Rev 8.3 (2026-12-16) | done |
| 8.21g | Plan coherence: every bug class caught in v0.4.1, every item in one place | 8.21j | Andrew 2026-12-16 | new in Rev 8.3 (2026-12-16) | done |
| 8.21c | DOS without assembly, and a smaller LEON3 crt0 | 8.21g, 2.10a, 3.3 | Andrew 2026-12-15 | new in Rev 8.3 (2026-12-15) | done |
| 8.21k | Timing you can trust: rounds in fresh processes and a quiet host | 8.21c, 8.21j, 8.21f | Andrew 2026-12-17 (CP 8.21g P8) | new in Rev 8.3 (2026-12-17) | done |
| 8.21l | Timing follow-ups: quiet mode everywhere, one paired rule, interrupts off the bench CPUs | 8.21k | Andrew 2026-12-17 (after CP 8.21k) | new in Rev 8.3 (2026-12-17) | done |
| 8.21a | Resource balance: handle-leak gate and Dir 4.13 | 8.21b, 8.21, 8.1, 7.16 | Andrew 2026-12-15, Q39b | new in Rev 8.3 (2026-12-15) | done |
| 8.22 | Close the essential-type gaps (10.2, 10.5, 14.1) | 8.1 | D17 | 8.15 (renumbered) | done |
| 8.23 | Check pointer conversions and decays (11.1, 11.2, 17.12, 18.9) | 8.7 | D17 | 8.16 (split, part 1/3) | done |
| 8.24 | Check Rule 17.13 | 8.1 | D17 | 8.16 (split, part 2/3) | done |
| 8.25 | Check Rule 21.15 | 8.1 | D17 | 8.16 (split, part 3/3) | done |
| 8.26 | Close the preprocessor gaps (20.1, 20.2, 20.6, 20.8) | 8.1 | D17 | 8.17 (split, part 1/3) | done |
| 8.27 | Check reserved names and macros (20.15, 5.10) in source | 8.26, 3.1 | Q39b | 8.17 (split, part 2/3) | done |
| 8.27a | Faster card close: slices side by side in the preflight, Go tests once | 8.27, 8.21e, 8.21j | Andrew 2026-12-18 (during CP 8.27) | new in Rev 8.3 (2026-12-18) | done |
| 8.27b | Faster card close, part 2: the preflight test in its own package, the E2E suite without its long tail | 8.27a, 8.21e, 8.21j | Andrew 2026-12-18 (after CP 8.27a) | new in Rev 8.3 (2026-12-18) | done |
| 8.28 | Cap external identifiers at 31 significant characters (Rule 5.1) | 8.1, 2.10 | Q40 | 8.17 (split, part 3/3) | done |
| 8.28a | Recognize live trailing verification across PID namespaces | 8.21j, 8.21k, 8.27b, 8.28 | Andrew 2026-12-18 (after CP 8.28) | new in Rev 8.3 (2026-12-18) | done |
| 8.28b | Raise this repo's own proof time limit to 210 s | 8.17, 8.28, 8.28a | Andrew 2026-12-18 (after CP 8.28a) | new in Rev 8.3 (2026-12-18) | done |
| 8.29 | Check unused labels and objects (2.6, 2.8) | 8.1 | D17 | 8.18 (split, part 1/4) | done |
| 8.30 | Check escape-sequence termination (4.1) | 8.1 | D17 | 8.18 (split, part 2/4) | done |
| 8.31 | Forbid bit-fields in unions (6.3) | 8.1 | D17 | 8.18 (split, part 3/4) | done |
| 8.32 | Check evaluation order (13.2) with dynamic evidence | 8.1 | D17 | 8.18 (split, part 4/4) | done |
| 8.33 | Check `sizeof` on array parameters (Mandatory 12.5) | 8.1 | Q6, D17 | new in Rev 8 | done |
| 8.33a | Warm the bench CPU until its clock is up | 8.24, 8.33 | Andrew 2026-12-19 (after CP 8.33) | new in Rev 8.3 (2026-12-19) | done |
| 8.34 | Check overlapping copies and assignments (Mandatory 19.1) with CBMC evidence | 8.1 | Q6, D17 | new in Rev 8 | done |
| 8.35 | Check `<string.h>` size arguments (Mandatory 21.18) with ASan/CBMC evidence | 8.1 | Q6, D17 | new in Rev 8 | done |
| 8.36 | Check library-returned pointers (Mandatory 21.19, 21.20) | 8.1 | Q6, D17 | new in Rev 8 | done |
| 8.37 | Check that only allocated memory is freed (Mandatory 22.2) | 8.1 | Q6, D17 (Tier 0 holds by construction: no allocation) | new in Rev 8 | done |
| 8.38 | Check stream lifecycle (Mandatory 22.4–22.6) | 8.1 | Q6, D17 (Tier 0 holds by construction: no `<stdio.h>`, 8.21) | new in Rev 8 | done |
| 8.39 | Gate C90 Mandatory coverage: every Mandatory rule has an enforcing owner (verification only, no new detector) | 2.16, 8.16, 8.19, 8.21, 8.33, 8.34, 8.35, 8.36, 8.37, 8.38 | Q39, Q6 | 8.19 (modified) | done |
| 8.40 | Add the brace-structure fix producers (15.6, 15.7) | 1.5, 8.1, 8.18 | D14 | split from 8.18 | done |
| 8.41 | Add the line-wrap fix producer (`T-L1-LINE-LEN` comments) | 1.5, 8.1, 8.18 | D14 | split from 8.18 | done |
| 8.42 | Extend `tartarus audit` with the tier and contagion report (`--tiers`) | 2.13, 3.11, 8.19 | Q39; Rev 8.3 Q6: moved past v0.6.0, written in C (`docs/v0.6.1/draft.md`) | split from 8.19 | moved |
| 8.43 | Extend `tartarus audit` with the AI-provenance report (`--ai-trace`) | 2.13, 3.11, 8.19 | Q7; Rev 8.3 Q6: moved past v0.6.0, written in C (`docs/v0.6.1/draft.md`) | split from 8.19 | moved |
| 8.44 | Reject feature-test macros in manifests and build flags (`T-L0-FEATURE-MACRO`) | 8.27, 3.1 | Q39b | split from 8.27 | done |

## M9: Concurrency, threads, embedded safety and bug-class closure (44)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 9.1 | Track mutex identity inter-procedurally | 8.1 | — | 9.1 | done |
| 9.2 | Build the cross-TU lock-order graph (Dir 5.2) | 9.1 | — | 9.2 | done |
| 9.3 | Check Rules 22.11–22.15 | 9.1, 4.3 | Q41 | 9.3 (modified) | done |
| 9.4 | Check Rules 22.16–22.20 | 9.3 | Q41 | 9.4 | done |
| 9.5 | Build `t_atomic_u32` on isolated `.S` and publish `t_ring` with acquire/release | 3.4, 5.4, 7.23 | Q25, Q39 | 9.5 (split, part 1/3) | done |
| 9.6 | Add static atomic-ordering rules and the weak-memory limitation | 9.5, 8.19 | Q26 | 9.5 (split, part 2/3) | done |
| 9.7 | Check the C11 atomics Rules 12.6 and 11.10 | 8.1, 4.3 | Q41 | 9.5 (split, part 3/3) | done |
| 9.8 | Build `t_spinlock` and `t_irq_save/restore` against a hook contract | 9.5 | Q25 | 9.7 (renumbered) | done |
| 9.9 | Guard paging-container handles and pins with `t_spinlock` across threads (cross-thread spill, invalidation; TSan + CBMC) | 7.19, 9.8 | Q39b | new in Rev 8 | done |
| 9.10 | Add the cumulative stack call graph | 8.1 | Q27, Q18 | 9.8 (renumbered) | done |
| 9.11 | Add `t_os` thread primitives: create/join, affinity and NUMA placement | 7.12 | Q39b | new in Rev 8 | done |
| 9.12 | Build the `t_threads` parked pool | 7.14, 7.23, 9.5, 9.8, 9.9, 9.10, 9.11 | Q25, note | new in Rev 8 | done |
| 9.13 | Check Dir 5.3 thread creation against `t_threads` | 9.2, 9.3, 9.10, 9.12 | Q25, Q41 | 9.6 (modified) | done |
| 9.13a | Keep each slice's amendment count in its committed lock | 8.13, 9.13 | Andrew 2026-12-21 (after CP 9.13) | new in Rev 8.3 (2026-12-21) | done |
| 9.13b | Stop repeating work inside one checkpoint | 9.13a | Andrew 2026-12-21: speedups and spot checks before 9.14 | new in Rev 8.3 (2026-12-21) | done |
| 9.13c | Check every finished card against today's code | 9.13b | Andrew 2026-12-21: spot-check the earlier work | new in Rev 8.3 (2026-12-21) | done |
| 9.13d | Tie every card to the path to Ambrosia and OlympOS | 9.13c | Andrew 2026-12-21: plan coherence is the path to Ambrosia and OlympOS; retire both mirror repos | new in Rev 8.3 (2026-12-21) | done |
| 9.13e | Reuse results across checkpoints when only one tool changed | 9.13b, 9.13c | Andrew 2026-12-21: speedups before 9.14 | new in Rev 8.3 (2026-12-21) | done |
| 9.13f | Refuse headers outside C89 in Tier 0, and lint what export writes | 9.13c, 9.13e | Andrew 2026-12-22 (CP 9.13c) | new in Rev 8.3 (2026-12-22) | done |
| 9.13g | Record the size of every core on every lane | 9.13c | Andrew 2026-12-22 (CP 9.13c) | new in Rev 8.3 (2026-12-22) | done |
| 9.13h | Fix the known checks that pass when they saw nothing | 9.13e, 9.13f | Andrew 2026-12-22 (after CP 9.13e), 2026-12-23 | new in Rev 8.3 (2026-12-22) | done |
| 9.13i | Make every gate, lane, proof and script show what it looked at | 9.13h | Andrew 2026-12-22 (after CP 9.13e), 2026-12-23 | new in Rev 8.3 (2026-12-22) | done |
| 9.13j | Repair the 13 cores whose code and header disagree | 9.13g, 9.13i | Andrew 2026-12-22 (after CP 9.13e) | new in Rev 8.3 (2026-12-22) | done |
| 9.13k | Add 64-bit handles to `t_pool` and `t_list` | 9.13j | Andrew 2026-12-22 (after CP 9.13e) | new in Rev 8.3 (2026-12-22) | done |
| 9.13l | Prove by itself every function a harness can be generated for | 9.13i, 9.13k | Andrew 2026-12-22 (after CP 9.13e) | new in Rev 8.3 (2026-12-22) | done |
| 9.13m | Fail an exported function that no proof reaches | 9.13l | Andrew 2026-12-22 (after CP 9.13e) | new in Rev 8.3 (2026-12-22) | done |
| 9.14 | Build `t_ctx` context switch and coroutines | 3.4, 7.27, 9.10, 9.13m | Q39b; Andrew 2026-12-22 (after CP 9.13e), 2026-12-23 | new in Rev 8 | done |
| 9.14a | Say in the proofs what each assembly function may write | 9.13m, 9.14 | Andrew 2026-12-25 (after CP 9.13m) | new in Rev 8.3 (2026-12-25) | done |
| 9.15 | Add `T-L1-UNICODE-BIDI` | 1.6 | — | 9.9 (renumbered) | done |
| 9.16 | Find every resource that is not given back, with one check | 8.1, 8.21a, 9.8, 9.9, 9.12 | Andrew 2026-12-22 (CP 9.13d) | 9.10 (renumbered; re-scoped 2026-12-22) | done |
| 9.17 | Add `T-L1-PADDING-LEAK` | 8.1 | — | 9.11 (renumbered) | done |
| 9.18 | Add `T-L1-NONREENTRANT` | 8.1, 7.27 | — | 9.12 (renumbered) | done |
| 9.19 | Add `T-L1-DIV-INT-MIN` | 8.1 | — | 9.13 (split, part 1/3) | done |
| 9.19a | Close five holes in the scripts that close a card | 9.19 | Andrew 2026-12-28 (during CP 9.19) | new in Rev 8.3 (2026-12-28) | todo |
| 9.20 | Add `T-L1-NULL-ARITH` | 8.1 | — | 9.13 (split, part 2/3) | todo |
| 9.21 | Add `T-L1-SECRET-WIPE` | 8.1, 6.9 | — | 9.13 (split, part 3/3) | todo |
| 9.22 | Add `T-L1-ISR-SHARED-STATE` | 8.1, 9.5 | Q18 | 9.14 (renumbered) | todo |
| 9.23 | Add `T-L1-ISR-REACHABLE` | 9.10, 9.18, 9.22 | Q18, Q27 | 9.15 (renumbered) | todo |
| 9.24 | Read a folder without hidden state (`core/t_dir`) | 9.14, 9.18 | Andrew 2026-12-27 (during CP 9.18) | new in Rev 8.3 (2026-12-27) | todo |
| 9.25 | Look up users and groups without hidden state (`core/t_user`) | 9.14, 9.18 | Andrew 2026-12-27 (during CP 9.18) | new in Rev 8.3 (2026-12-27) | todo |
| 9.26 | Write and read network addresses as text (`core/t_addr`) | 9.18 | Andrew 2026-12-27 (during CP 9.18) | new in Rev 8.3 (2026-12-27) | todo |
| 9.27 | Close what two attacks found in the checks of resources and old bytes | 9.16, 9.17, 9.18 | Andrew 2026-12-27 (during CP 9.18) | new in Rev 8.3 (2026-12-27) | todo |
| 9.28 | Fix three known faults in the cores | 9.18 | Andrew 2026-12-27 (during CP 9.19) | new in Rev 8.3 (2026-12-27) | todo |
| 9.29 | Report a cast that can cut a number off (`T-L1-CAST-CUT`) | 9.19 | Andrew 2026-12-28 (during CP 9.19) | new in Rev 8.3 (2026-12-28) | todo |

## M10: Design rules and test rigor (13)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 10.1 | Add `T-L1-API-STATUS-ENUM` and the result convention; bump `rulebook_rev` to 4 with migration fixtures | 8.1, 3.12 | Q29 | 10.1 (modified) | todo |
| 10.2 | Add `T-L1-API-PTR-LEN` with views and `opt_diag` | 8.1, 7.9 | Q30 | 10.2 | todo |
| 10.3 | Check API const-correctness | 8.1 | D19 | 10.3 (split, part 1/4) | todo |
| 10.4 | Extend the type and macro prefix check | 8.1 | — | 10.3 (split, part 2/4) | todo |
| 10.5 | Require `INVARIANT` comments | 8.1 | — | 10.3 (split, part 3/4) | todo |
| 10.6 | Check header hygiene | 8.1 | — | 10.3 (split, part 4/4) | todo |
| 10.7 | Add module cohesion caps with the advisory KPI | 3.1 | Q31 | 10.4 (modified) | todo |
| 10.8 | Add branch coverage and the coverage floors | 3.2 | Q32 | 10.5 (renumbered) | todo |
| 10.9 | Add `T-L4-DIFF-NONEMPTY` | 3.2 | — | 10.6 (renumbered) | todo |
| 10.10 | Add `L4-fuzz`, the full `audit --fuzz`, and a corpus replay and short fuzz pass on every verify | 5.6 | Q28; Andrew 2026-12-22 (after CP 9.13e) | 10.7 (split, both parts) | todo |
| 10.11 | Replay the corpus and fuzz changed slices on every verify | — | Andrew 2026-12-22 (after CP 9.13e) | superseded by 10.10 | superseded |
| 10.12 | Add the full `audit --mutate` | 1.5, 10.8 | Q28 | 10.8 (split, part 1/2) | todo |
| 10.13 | Mutate changed functions on every verify and track verify time | 10.10, 10.12 | Q28 | 10.8 (split, part 2/2) | todo |

## M11: Workspaces and packaging (9)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 11.1 | Add `tartarus.workspace.json` with the five workspace rules | 3.1 | Q31, D8; Andrew 2026-12-22 (after CP 9.13e) | 11.1 and 11.2 (split, all parts) | todo |
| 11.2 | Add `W0-layer-boundary` | — | Andrew 2026-12-22 (after CP 9.13e) | superseded by 11.1 | superseded |
| 11.3 | Add `W0-fanout-cap` | — | Andrew 2026-12-22 (after CP 9.13e) | superseded by 11.1 | superseded |
| 11.4 | Add `W0-no-orphan-files` | — | Andrew 2026-12-22 (after CP 9.13e) | superseded by 11.1 | superseded |
| 11.5 | Add `W0-lock-sync` | — | Andrew 2026-12-22 (after CP 9.13e) | superseded by 11.1 | superseded |
| 11.6 | Schedule workspace slices with a 2-job default | 11.1, 5.6 | — | 11.3 (renumbered) | todo |
| 11.7 | Aggregate stack and lock order across the workspace | 9.2, 9.10, 9.23, 11.6 | Q27 | 11.4 (split, part 1/2) | todo |
| 11.8 | Report the workspace `portable_ratio` | 3.11, 11.6 | D2, D13 | 11.4 (split, part 2/2) | todo |
| 11.9 | Export executables and kernel images | 3.1, 11.1 | D9 | 11.5 (renumbered) | todo |

## M12: Platforms, domains and Windows (38)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 12.1 | Add the `L4-wasm32` lane (lane record) | 0.5, 0.9, 2.10, 3.3 | Q35, Q12, Q26, LR; Rev 8.3 Q2: moved to wave 2 (v0.6.x, `docs/v0.6.1/draft.md`) | 12.1 (split, part 1/2) | moved |
| 12.2 | Guard against wasm-only false failures (second interpreter: lane record) | 12.1, 0.5, 0.9 | Q35, Q26, LR; Rev 8.3 Q2: moved to wave 2 (v0.6.x, `docs/v0.6.1/draft.md`) | 12.1 (split, part 2/2) | moved |
| 12.3 | Add `export --wasm` | 11.9, 12.1 | Q35; Rev 8.3 Q2: moved to wave 2 (v0.6.x, `docs/v0.6.1/draft.md`) | 12.2 (renumbered) | moved |
| 12.4 | Share freestanding `memcpy`/`memset`/`memmove` across runtimes | 0.13 | — | 12.3 (renumbered) | todo |
| 12.5 | Add the AArch64 user-mode lane (lane record) | 0.5, 0.9, 2.10, 3.3, 12.4 | Q33, LR; Andrew 2026-12-23: moved to v0.4.1 (m9, `docs/v0.4.1/draft.md`), before that by Rev 8.3 Q2 to wave 2 | 12.4 (renumbered) | moved |
| 12.6 | Add the Thumb-2 user-mode lane (lane record) | 0.5, 0.9, 2.10, 12.5 | Q33, LR; Andrew 2026-12-23: moved to v0.4.1 (m9, `docs/v0.4.1/draft.md`), before that by Rev 8.3 Q2 to wave 2 | 12.5 (renumbered) | moved |
| 12.7 | Add the RISC-V 64 user-mode lane (lane record) | 0.5, 0.9, 2.10, 12.5 | Q33, LR; Andrew 2026-12-23: moved to v0.4.1 (m9, `docs/v0.4.1/draft.md`), before that by Rev 8.3 Q2 to wave 2 | 12.6 (renumbered) | moved |
| 12.8 | Add the `L4-win-exec` Wine lane (lane record) | 0.5, 0.9, 2.10, 3.3, 9.14 | Q42, Q12, Q26, LR; Andrew 2026-12-23 | new in Rev 8 | todo |
| 12.9 | Accept the Win32 `t_os`/`t_host` backend under `L4-win-exec` | 7.20, 12.8 | Q42, Q39 | new in Rev 8 | todo |
| 12.10 | Add the `--allow-paid-runners` cost guard and `tartarus ci init --forge` | 0.3, 0.6 | Q42, Q36; Andrew 2026-12-22 (after CP 9.13e) | new in Rev 8 | todo |
| 12.11 | Generate forge CI with `tartarus ci init --forge` | — | Andrew 2026-12-22 (after CP 9.13e) | superseded by 12.10 | superseded |
| 12.12 | Classify Wine-only failures and confirm them with `tartarus remote windows --ssh` | 12.8, 12.10 | Q42 | new in Rev 8 | todo |
| 12.13 | Run Tartarus's own CI on the free real-Windows runner | 12.8, 12.9, 12.10 | Q42 | new in Rev 8 | todo |
| 12.13a | Compare one build on six real Windows versions | 12.8, 12.9, 12.13 | Andrew 2026-12-13, 2026-12-22 (CP 9.13d) | new in Rev 8.3 (2026-12-22) | todo |
| 12.14 | Accept per-slice linker scripts in HAL slices | 3.4 | Q39 | 12.8 (modified) | todo |
| 12.15 | Map registers with linker-placed `extern volatile` structs | 2.12, 12.14 | Q39 | 12.9 (split, part 1/3) | todo |
| 12.16 | Wire the sync hook contract to the real HALs | 9.8, 12.15 | — | 12.9 (split, part 2/3) | todo |
| 12.17 | Add `T-L0-CORE-DEPENDS-ON-HAL` | 12.14 | — | 12.10 (renumbered) | todo |
| 12.18 | Add `T-L1-MMIO-OUTSIDE-HAL` | 12.15 | Q39 | 12.11 (modified) | todo |
| 12.19 | Add the `L3-armv6m` strict-alignment lane (lane record) | 0.5, 0.9, 2.10, 3.3, 9.14, 12.4, 12.14, 12.15, 12.16 | Q33, LR | 12.12 (renumbered) | todo |
| 12.20 | Add the `L3-riscv64-virt` bare-metal lane (lane record) | 0.5, 0.9, 2.10, 9.14, 12.14, 12.15, 12.16 | Q34, LR | 12.13 (renumbered) | todo |
| 12.21 | Add fixmap windows for runtime-discovered devices | 12.15, 12.20 | Q39 | 12.9 (split, part 3/3) | todo |
| 12.22 | Run diff-exec across every execution lane v0.4.0 keeps and re-baseline `t_u64` (final lane differential) | 6.5, 12.8, 12.9, 12.12, 12.19, 12.20 | Q33, Q15, Q35, Q42; Rev 8.3 Q2: re-cut to the lanes v0.4.0 keeps | 12.7 (modified) | todo |
| 12.23 | Add `hpc_accel` triage, `scalar_ref` and `L4-accel-diff` | 3.2, 6.11 | D10; Rev 8.3 Q2: moved to wave 2 (v0.6.x, `docs/v0.6.1/draft.md`) | 12.14 (modified) | moved |
| 12.24 | Accept hand-written SIMD `.S` kernels as Tier 0 | 3.4, 12.23 | D10; Rev 8.3 Q2: moved to wave 2 (v0.6.x, `docs/v0.6.1/draft.md`) | new in Rev 8 | moved |
| 12.25 | Add NEON `hpc_accel` under `qemu-aarch64` (lane record) | 12.5, 12.23, 0.5, 0.9 | D10, LR; Rev 8.3 Q2: moved to wave 2 (v0.6.x, `docs/v0.6.1/draft.md`) | 12.15 (renumbered) | moved |
| 12.26 | Add the `t_os` MPI adapter (lane record) | 7.12, 7.17, 0.5, 0.9, 2.10 | Q39b, Q26, LR; Rev 8.3 Q2: moved to wave 2 (v0.6.x, `docs/v0.6.1/draft.md`) | new in Rev 8 | moved |
| 12.27 | Define the GPU kernel subset (`kt_step`) and generate its OpenCL C variant with `tartarus gen kernel` | 12.23, 4.15 | GPU, Q43 (no `KT_*` macros, no `#ifdef __OPENCL_VERSION__`); Rev 8.3 Q2: moved to wave 2 (v0.6.x, `docs/v0.6.1/draft.md`) | new in Rev 8 | moved |
| 12.28 | Add the `L1-kt-opencl` OpenCL C validity check for map-lane kernels | 12.27 | GPU, Q26; Rev 8.3 Q2: moved to wave 2 (v0.6.x, `docs/v0.6.1/draft.md`) | split from 12.27 | moved |
| 12.29 | Emit SPIR-V with the pinned Clang and validate it with `spirv-val` (lane record) | 0.5, 0.9, 4.15, 12.27, 12.28 | GPU, Q26, LR; Rev 8.3 Q2: moved to wave 2 (v0.6.x, `docs/v0.6.1/draft.md`) | new in Rev 8 | moved |
| 12.30 | Execute GPU kernels through the OpenCL ICD on an opt-in GPU runner (SwiftShader probe recorded; lane record) | 12.10, 12.29, 2.10, 4.15 | GPU, Q42, LR; Rev 8.3 Q2: moved to wave 2 (v0.6.x, `docs/v0.6.1/draft.md`) | new in Rev 8 | moved |
| 12.31 | Add the OpenCL wrapper in `hpc_accel` (ledger entry, scalar-reference diff) | 12.23, 12.27, 12.30, 0.9 | GPU, D10; Rev 8.3 Q2: moved to wave 2 (v0.6.x, `docs/v0.6.1/draft.md`) | new in Rev 8 | moved |
| 12.32 | Add the CUDA/NVRTC wrapper in `hpc_accel` (ledger entry, scalar-reference diff) | 12.23, 12.27, 12.30, 0.9 | GPU, D10; Rev 8.3 Q2: moved to wave 2 (v0.6.x, `docs/v0.6.1/draft.md`) | new in Rev 8 | moved |
| 12.33 | Generate the call-gate and thunk family | 3.4, 7.12, 12.22 | Q39b | new in Rev 8 | todo |
| 12.34 | Add call-plan dispatch for runtime-known signatures | 12.33 | FFI | new in Rev 8 | todo |
| 12.35 | Support Docker Desktop on macOS and Windows | 0.7, 0.8 | Q36 | new in Rev 8 | todo |
| 12.36 | Guide `check` on a plain folder to init, triage or adopt | 4.8, 4.9 | Q36 | new in Rev 8 | todo |
| 12.37 | Add the `tartarus cc` driver | 4.8, 4.13, 12.35 | Q11 | 12.16 (renumbered) | todo |

## M13: Reference domains and self-audit (29)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 13.1 | Build `examples/hpc_fir_filter` (scalar, SIMD `.S`, NEON, `t_threads`) | 5.5, 9.12, 12.24, 12.25 | D10, Q25; Rev 8.3 Q2: moved to wave 2 (v0.6.x, `docs/v0.6.1/draft.md`) | 13.1 (modified) | moved |
| 13.2 | Build `examples/embedded_m0` | 5.3, 6.12, 9.22, 9.23, 12.15, 12.19 | Q18, Q39 | 13.2 (modified) | todo |
| 13.3 | Build `examples/kernel_frames` on `L3-riscv64-virt` | 6.3, 7.5, 12.20, 12.21 | Q34, Q39 | 13.3 (modified) | todo |
| 13.4 | Build `examples/workspace_pipeline` | 7.21, 11.8, 11.9, 12.9 | Q23, Q42 | 13.4 (modified) | todo |
| 13.5 | Build `examples/gpu_map` | 12.30, 12.31, 12.32 | GPU; Rev 8.3 Q2: moved to wave 2 (v0.6.x, `docs/v0.6.1/draft.md`) | new in Rev 8 | moved |
| 13.6 | Add the `make self-audit` driver | 1.5, 3.12 | — | 13.5 (renumbered) | todo |
| 13.6a | Prove the 56 MISRA rules that only the Cppcheck addon reports | 8.16, 13.6 | Andrew 2026-12-22 (CP 9.13d) | new in Rev 8.3 (2026-12-22) | todo |
| 13.6b | Prove the 27 MISRA rules that a compiler or one of our own checks reports | 2.16, 8.16, 13.6a | Andrew 2026-12-22 (CP 9.13d) | new in Rev 8.3 (2026-12-22) | todo |
| 13.6c | Name the evidence for the 20 MISRA guidelines no single check decides | 2.17, 2.18, 10.1, 13.6b | Andrew 2026-12-22 (CP 9.13d) | new in Rev 8.3 (2026-12-22) | todo |
| 13.6d | Cover the 35 MISRA guidelines for C99 and C11 code that have no coverage row | 4.1, 9.13, 13.6c | Andrew 2026-12-22 (CP 9.13d and after CP 9.13e) | new in Rev 8.3 (2026-12-22) | todo |
| 13.6e | Cover the 18 MISRA guidelines for C11 code that have no coverage row | — | Andrew 2026-12-22 (after CP 9.13e) | superseded by 13.6d | superseded |
| 13.7 | Bring `t_rtmath` to v0.4.0 | 13.6, 13.6c | — | 13.6 (renumbered) | todo |
| 13.8 | Wire `core/t_json` into `L4-bench` (>= 1.00x the reference tokenizer) and v0.4.0 rulebook/coverage | 4.0c, 5.5, 10.1, 13.6 | Rev 8.2 Q6–Q8, Q16 | 13.7–13.10 (consolidated Rev 8.2) | todo |
| 13.9 | Report required capacity from `t_json_escape_str` | — | Rev 8.2 Q7–Q8 | superseded by 4.0c | superseded |
| 13.10 | Limit `t_json` nesting depth | — | Rev 8.2 Q7 | superseded by 4.0c | superseded |
| 13.11 | Make `t_json` scanning table-driven | — | Rev 8.2 Q6–Q7 | superseded by 4.0c / 13.8 | superseded |
| 13.12 | Wire `core/t_sha256` into `L4-bench` (>= 1.00x the reference SHA-256) and v0.4.0 rulebook/coverage | 4.0b, 5.5, 10.1, 13.6, 13.8 | Rev 8.2 Q6, Q9, Q16 | 13.11–13.14 (consolidated Rev 8.2) | todo |
| 13.13 | Add the `t_sha256` full-block fast path | — | Rev 8.2 Q6, Q9 | superseded by 4.0b / 13.12 | superseded |
| 13.14 | Add `t_sha256` named constants and statuses | — | Rev 8.2 Q9 | superseded by 4.0b | superseded |
| 13.15 | Split `sha256_compress` | — | Rev 8.2 Q9 | superseded by 4.0b / 13.12 | superseded |
| 13.16 | Bring `t_cscan` and its CLI to v0.4.0 | 7.20, 13.6 | Q39 | 13.15 (modified) | todo |
| 13.17 | Bring `t_diff` to v0.4.0 | 13.6 | — | 13.16 (renumbered) | todo |
| 13.18 | Bring `t_pcheck` to v0.4.0 | 13.6 | — | 13.17 (renumbered) | todo |
| 13.19 | Bring `t_lock` to v0.4.0 | 13.6 | — | 13.18 (renumbered) | todo |
| 13.20 | Bring every runtime (`arch/dos`, `arch/leon3`, `include/tartarus_runtime.c`, new lane runtimes) to Tier 0 with zero deviations | 3.5, 5.1, 5.12, 12.4, 12.15, 12.16, 12.19, 12.20, 13.6 | Q39 | new in Rev 8 | todo |
| 13.21 | Rebuild `tartarus-core` as a `kind: executable` on `t_host` | 7.20, 7.21, 13.17 | Q23, Q39 | 13.19 (modified) | todo |
| 13.22 | Add the root workspace and `make check-all` with full fuzz (10 s/slice) and mutation (≥ 80% kill) in nightly CI | 11.9, 10.10, 10.12, 13.2, 13.3, 13.4, 13.7, 13.8, 13.12, 13.16, 13.18, 13.19, 13.20, 13.21 | Q28; Rev 8.3 Q2: re-cut to the examples v0.4.0 keeps | 13.20 (split, part 1/3) | todo |
| 13.23 | Add the Go hygiene gate (gofmt, vet, staticcheck-class checks; fixed fixture) | 13.22 | Q26; Rev 8.3 Q6: re-cut to the `lint-go` checks (`gofmt -s`, `go vet`), no staticcheck | 13.20 (split, part 2/3) | todo |
| 13.24 | Add the C++ hygiene gate for `tartarus-lint` (fixed warning set) | 13.22 | Q26 | 13.20 (split, part 3/3) | todo |

## M14: Forks, reference-verifier readiness and release (11)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 14.1 | Add `tartarus attest` | 3.1 | Q37 | 14.4 (renumbered) | todo |
| 14.2 | Build the standalone fork template | 11.9, 14.1 | D11, Q37 | 14.1 (renumbered) | todo |
| 14.3 | Release `tartarus-json` on the template | 4.0c, 13.8, 14.2 | Q16 (Rev 8.2) | 14.2 (renumbered) | todo |
| 14.4 | Release `tartarus-sha256` on the template | 4.0b, 13.12, 14.2 | Q16 (Rev 8.2) | 14.3 (renumbered) | todo |
| 14.5 | Publish TartarusBench v0 | 1.8 | Q38 | 14.5 | todo |
| 14.6 | Adopt the reference verifier read-only: the Tartarus building-block gap list must be empty | 4.9, 4.11, 4.12 | Q24, Q8, Q13 (the reference verifier's own gaps = the full inventory in internal findings (2026-12-05) — loop, recursion, `switch`, `while`/`do`, `goto`, brace initialisers, variadics, float/long/unsigned/enum, casts, `*`/`/`/`%`, `sizeof`, failed-alloc, partial bounds, no SMT, no concurrency — listed separately with owner v0.5.0; axiom-dependent reference-verifier results never remove a `t_hot_assert`) | 14.6 (modified) | todo |
| 14.7 | Add `tartarus agent install <harness>` | 1.8 | Q36, D16 | new in Rev 8 | todo |
| 14.8 | Update SKILL.md, README, persona guides and the rule index | 14.7 | Q36, Q38 | 14.7 (modified) | todo |
| 14.9 | Run the README commands verbatim in CI | 0.7, 0.8, 12.36, 14.8 | Q36 | new in Rev 8 | todo |
| 14.10 | Sync EverOS and run the release walkthrough | 14.9 | Q1 | 14.8 (renumbered) | todo |
| 14.11 | Re-run the full `check-all`, then tag and push `v0.4.0` after the go-ahead | 13.22, 14.10 | Q2, D1, Q28 | 14.9 (modified) | todo |

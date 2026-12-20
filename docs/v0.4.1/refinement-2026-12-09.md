# v0.4.1 plan refinement input (2026-12-09)

> A dated snapshot. Its `STATE.md` line numbers no longer match (the file has grown), and three of its facts have moved: `t_rtmath` is at 7 of 7 amendments (CP 6.11), the harness-concurrency work landed in v0.4.0 as CP 7.12a, and the findings of CP 6.8 to CP 7.13 came later (`details.md`, "Proposals from the CP 6.5–7.13 findings"). Its questions in §4 are carried in `grill_me_questions.md`, which governs where the two differ.

> DeepSeek review (job e59f96688a), spot-checked by the frontier: the stale 16->32 item (draft:20 vs roadmap:69), the stale t_rtmath budget and the missing CP 6.5-6.7 leftovers hold. Not locked: input for the v0.4.1 grill-me.

<!-- job e59f96688a status=completed model=deepseek-v4.1-flash seconds=127 -->
I've gathered enough. Below is the review-only proposed revision; I did not (and cannot) edit the workspace.

Note on the live file: `docs/v0.4.0/STATE.md` grew from 364 → 373 lines between my first and second read (CP 6.7 landed). All STATE.md line numbers below are from the **current** 373-line version.

---

## 1. Coverage table — every STATE/checkpoint candidate vs. draft.md

Verdict key: **yes** = covered (draft items 69–114 / 82–91 / 97–114), **missing**, **contradicts**.

| # | Candidate (source file:line) | In draft.md? | draft.md:line |
|---|---|---|---|
| 1 | CP 6.3 leftovers (a) bit primitives exported out-of-line (`STATE.md:277`) | yes | 85 |
| 2 | CP 6.3 (b) unproven out-of-range field-helper branch (`STATE.md:277`) | yes | 88 |
| 3 | CP 6.3 (c) `bits_test.go`/`wire_test.go` gcc unbounded (`STATE.md:277`) | yes (incomplete — omits `overlap_test`) | 87 |
| 4 | CP 6.3 (d) shared-runtime growth repeats (`STATE.md:277`) | yes | 69 |
| 5 | CP 6.2 wire primitives in other slices' exports (`STATE.md:275`) | yes | 70, 75 |
| 6 | CP 6.2/t_rtmath amendment budget 3→7 (`STATE.md:276`) | yes | 72, 89 |
| 7 | CP 6.2 never run `make image` beside another docker job (`STATE.md:278`) | yes | 90 |
| 8 | CP 6.2 clang-analyzer `noreturn` (`STATE.md:279`) | yes | 74 |
| 9 | CP 6.2 leftover: wire golden check, 8 symbols (`STATE.md:280`) | yes | 75 |
| 10 | CP 6.2 leftover: `stripSourceIncludes` quoted-only (`STATE.md:280`) | yes | 86 |
| 11 | CP 6.2 leftover: no modular-export inventory test (`STATE.md:280`) | yes | 86 |
| 12 | CP 6.1 undeclared harness header → silent `skipped` (`STATE.md:288`) | yes | 82 |
| 13 | CP 6.4 CBMC multiplier budget / pair-vs-native (`STATE.md:266`) | yes | 83 |
| 14 | CP 6.4 `t_nondet_u64` homeless in `tartarus_cprover.h` (`STATE.md:267`) | **missing** | — |
| 15 | CP 6.4 `t_u64` in neither macro-era baseline (`STATE.md:268`) | yes | 84 |
| 16 | CP 6.5 `sym64` built with ops under proof (`STATE.md:254`) | **missing** | — |
| 17 | CP 6.5 unproven assert paths `n>=64`, `d==0` (`STATE.md:255`) | **missing** | — |
| 18 | CP 6.5 native `cmp` assert only zero-iff-equal (`STATE.md:256`) | **missing** | — |
| 19 | CP 6.5 native assumes 32-bit `t_u32` (`STATE.md:257`) | **missing** | — |
| 20 | CP 6.5 `L5-cbmc` merges backend variants by site id (`STATE.md:258`) | **missing** | — |
| 21 | CP 6.5 `SourcesForLane` unknown lane silently partial (`STATE.md:259`) | **missing** | — |
| 22 | CP 6.5 `asm_ops` informational, "v0.4.1 candidate" (`STATE.md:260`) | **missing** | — |
| 23 | CP 6.5 `TARTARUS_IMAGE=tartarus:dev` doc gap (`STATE.md:261`) | **missing** (operational, arguably not scope) | — |
| 24 | CP 6.6 `T-L1-U64-OPAQUE` matches by name (`STATE.md:247`) | **missing** | — |
| 25 | CP 6.6 rule gaps: `void*` copies, union punning, `sizeof` (`STATE.md:248`) | **missing** | — |
| 26 | CP 6.6 no constant `t_u64` initialiser (`STATE.md:249`) | **missing** | — |
| 27 | CP 6.6 `testdata/u64_repr_ok` pins `t_u64` lock (`STATE.md:250`) | **missing** | — |
| 28 | CP 6.7(a) `t_ranges_disjoint` no amalgamated-export copy (`STATE.md:241`) | **missing** | — |
| 29 | CP 6.7(b) `restrict` placement lexical; AST fix (`STATE.md:240`) | **missing** | — |
| 30 | CP 6.7(c) +256 B/core from `t_rtmath_vec_add_u32` (`STATE.md:242`) | yes, generically | 69, 71, 76 |
| 31 | CP 6.7(d) host-gcc tests hard-code `x86_64-gcc` include dir (`STATE.md:243`) | **missing** | — |
| 32 | CP 6.7 t_rtmath budget 6 of 7 (`STATE.md:239`) | **contradicts** — draft:89 says "5 of 7" | 89 |
| 33 | CP 3.8 leftovers (a) one normalisation helper (`STATE.md:338`) | yes | 37 |
| 34 | CP 3.8 (b) trailing blank in stamp reason (`STATE.md:338`) | **missing** | — |
| 35 | CP 3.8 (c) exported `t_rtmath.c` still `schema=1` stamp (`STATE.md:338`) | yes (as "restamped for v2") | 38 |
| 36 | CP 3.8 (d) lint Stamp v2 only with `--compliance` (`STATE.md:338`) | **missing** | — |
| 37 | CP 3.9 (a) `T_FEAT_C23_ONLY` bit (`STATE.md:337`) | yes | 36 |
| 38 | CP 3.9 (b) unlisted `.h` in a slice unchecked (`STATE.md:337`) | **missing** | — |
| 39 | CP 3.9 (c) `reason` vs `compliance_reason` still uncompared (`STATE.md:337`) | yes (partial, via 37) | 37 |
| 40 | CP 3.10 (a) contagion fixtures (`STATE.md:336`) | **missing** | — |
| 41 | CP 3.10 (b) `verifyLockDiagnostic` ordering (`STATE.md:336`) | **missing** | — |
| 42 | M4 close polish: `check --fast` tier matrix (`STATE.md:324`) | yes | 32 |
| 43 | M4 polish: `compliance.claim` ↔ `L1-gnu-inventory` (`STATE.md:324`) | yes | 33 |
| 44 | M4 polish: `t_sha256` CBMC needs timeout 120 (`STATE.md:324`) | **missing** | — |
| 45 | M4 polish: MCP `triage` takes `compdb` (`STATE.md:326`) | yes | 34 |
| 46 | CP 4.0b: `L5-cbmc` failing property + line (`STATE.md` Done log; `roadmap.md:66`) | yes | 27 |
| 47 | CP 4.0b: `FileSHA256` path guard (`roadmap.md:66`) | yes | 28 |
| 48 | CP 4.0b: `t_wrap_add_u32` folds to one `add` (`roadmap.md:66`) | yes | 29 |
| 49 | CP 4.0b: DOS 15 s budget documented (`roadmap.md:66`) | yes | 30 |
| 50 | CP 5.10 (1) noise band for head-to-heads (`roadmap.md:68`) | yes | 19 |
| 51 | CP 5.10 (2) `L4-asm-check` 16→32 fallback — **fixed in CP 5.10** (`roadmap.md:69`) | **contradicts** — draft:20 still lists it as open | 20 |
| 52 | CP 5.10 (3) `33_size_budget` derived from a measured run (`roadmap.md:70`) | yes | 21 |
| 53 | CP 5.10 (4) 60-min E2E bound — **done early** (`roadmap.md:71`) | yes, correctly marked done | 22 |
| 54 | CP 5.10 (5) full suite at every milestone close (`roadmap.md:72`) | yes | 23 |
| 55 | CP 5.10 (6) one image/spec source for bench scripts (`roadmap.md:73`) | yes | 24 |
| 56 | CP 5.10 (7) card Verify regexes tested on live tree (`roadmap.md:74`) | yes | 25 |
| 57 | Sharding + job-scoped cleanup (`roadmap.md:71,220`) | yes | 73 |
| 58 | SQLite: Team A originates oracles/fixtures (`roadmap.md:76`) | yes | 40 |
| 59 | SQLite: ~20-item release checklist (`roadmap.md:76,233`) | yes | 41 |
| 60 | Ladder memo: bench-verdict tool, scripted baselines, rung table (`roadmap.md:75`) | yes | 43–45 |
| 61 | Axiom 8e escalation report as product (`roadmap.md:21`) | yes | 46 |
| 62 | `TartarusBench/RESULTS.md` does not exist yet (`draft.md:54`) | yes (self-declared gap) | 54 |
| 63 | CP 5.x: shrink-only ratchet vs move keys — **resolved** (`STATE.md:299-300`) | n/a (closed) | — |

Bullet budget note: 63 rows above; the remaining sections are trimmed to stay near the cap.

---

## 2. Proposed grouping into ordered v0.4.1 milestones/cards

M8.0 — Gate truth (no new gates; removes lies)
- **C1 "skipped is not a pass"** — 3-valued verdict + `settled_by` + CP 6.1 fixture. *Done when* `go test ./internal/gates -run 'TestThreeValuedVerdicts|TestL5SkipFails'` passes and fixture `testdata/negative/36_formal_undeclared_header` fails `L5-cbmc` with a rule id naming the header (`TestNegativeFixturesE2E/36_formal_undeclared_header`).
- **C2 "no unbounded subprocess"** — context timeouts on `bits_test`, `wire_test`, `overlap_test`. *Done when* `grep -L 'context.WithTimeout' internal/**/{bits,wire,overlap}_test.go` is empty **and** `go test -timeout 60s -run 'TestBitsHostCompile|TestWireHostCompile|TestOverlapHostCompile' ./...` passes.
- **C3 "lane-agnostic host tests"** (CP 6.7d) — resolve include dir via `lanes` registry, not a literal. *Done when* `grep -rn 'x86_64-gcc' internal/ --include='*_test.go'` returns only registry-sourced lines and the three tests pass with `TARTARUS_HOST_LANE=linux-x86_64-clang`.
- **C4 "one verdict tool"** — shared bench-verdict (A/A band, ratio, verdict). *Done when* `make bench-verdict` exists and both head-to-head scripts call it; `TestBenchVerdict` covers slower/equal/reference-moved.
- **C5 "measured budgets"** — `33_size_budget` + `docs/bench/*.json` regenerated by script. *Done when* `TestNegativeFixturesE2E/33_size_budget` passes after `make bench-baselines` on a clean tree, with no hand edit in the diff.
- **C6 "reaper is job-scoped"** — `TARTARUS_JOB_ID` labels + foreign-job cleanup fixture. *Done when* `TestCleanupForeignJobID` passes and `scripts/docker-bounded.sh` exits through a label-scoped trap (`grep -c 'tartarus.job' scripts/docker-bounded.sh` ≥ 2).

M8.1 — Runtime split and export truth (the size fix, at the root)
- **C7 "split `t_rtmath` → `t_rtmath`/`t_wire`/`t_bits`, one function per TU"** — *Done when* `make dogfood` verifies three slices each with its own lock, and `tartarus audit --size --lane dos16` shows no core above its pre-split `L4-size` baseline.
- **C8 "generated export runtime section"** — delete `strings.Contains` detector and literal bodies in `buildRuntimeSection`, emit from the `@tartarus-inline` AST scan; **includes `t_ranges_disjoint` (CP 6.7a) and the eight wire symbols**. *Done when* `TestExportRuntimeSectionGolden` asserts exactly one definition per reachable `@tartarus-inline` symbol (incl. `t_ranges_disjoint`) across a non-`t_rtmath` slice export, and `internal/export/runtime_assets.go` has no function body (`grep -c '^{$' internal/export/runtime_assets.go` matches only data).
- **C9 "AST-placed `restrict`" (CP 6.7b)** — place the marker via `InlineFunc.RestrictParams` instead of lexically after `*`. *Done when* `TestRestrictASTPlacement` fails on a multiplication and a function-pointer fixture without relying on the C99 compile check, and `TestExportRestrict` still passes with `--no-verify`.
- **C10 "export completeness"** — angle-include stripping + modular export file inventory. *Done when* `TestStripAngleIncludes` and `TestExportFileInventory` pass; removing one file from the manifest fails the inventory test by name.
- **C11 "amendment formula"** — `3 + 1 per extra source file`, cap 8, mechanical raise naming the file. *Done when* `TestAmendmentBudgetFormula` passes: adding a file raises `max_amendments` and names the file; an unchanged file list without a reason fails.

M8.2 — Measurement (RSI baseline, no blocking rows)
- **C12 "size attribution"** — per-symbol `.text` per lane + unused-linked-bytes row in `tartarus audit`. *Done when* `tartarus audit --size --json` lists every runtime symbol per lane and reports `unused_bytes` per core; `TestAuditSizeAttribution` covers a symbol gain.
- **C13 "per-harness unwind + L5 baseline"** — *Done when* `core/t_u64/tartarus.json` carries four per-harness `cbmc_unwind` values and `make l5-baseline` writes `docs/bench/l5-baseline.json` with one row per harness per core.
- **C14 "proof budget ledger"** — per-harness recorded wall time, `max(floor, k×recorded)`. *Done when* `TestProofBudget` fails a deliberately slowed harness with a named rule id and every harness has a ledger entry.
- **C15 "multiplier frontier re-measured"** — 32×k, k=1..8, recorded protocol. *Done when* `docs/bench/l5-multiplier-curve.json` exists and `TestL5MultiplierCurveSchema` passes.
- **C16 "TartarusBench v1 baseline"** — pinned mediocre agent, 12 tasks. *Done when* `tartarusbench/RESULTS.md` records model, version, pass rate, retries, loop streaks, breaker trips, escalations, and the run is reproducible by one pinned command.
- **C17 "rule guidance coverage table"** — *Done when* `tartarus guide --coverage` emits one row per rule id and `TestRuleGuidanceCoverage` asserts 100% have a fix or hint+example.

M8.3 — Polish (cut first if the release runs long)
- **C18 "analyzer `noreturn` model"** (manifest-declared, analyzer-only). *Done when* the `t_assert(p != NULL)`+deref fixture is clean on every lane and `TestNoAttributeInTier0` passes.
- **C19 "escalation report is a product"** — `blocked_reason` + `options[]`; fixture trips the breaker and each option passes a dry-run `check`.
- **C20 "CP 3.x / M4 / CP 5.x polish"** — `T_FEAT_C23_ONLY`, one normalisation helper, `check --fast` tier matrix, `L1-gnu-inventory` claim, MCP `triage compdb`, `FileSHA256` guard, `t_wrap_add_u32`, DOS 15 s budget, Team A oracle rule, `docs/release-checklist.md`, rung table in `docs/manifest.md`. *Done when* each named item has its one-line Verify; `make lint-go && go test ./...` green.
- **C21 "v0.4.1 exit gate"** — full suite at the release commit, every CP 5.10 defect closed with a regression fixture, 0 fixtures failing since an earlier release.

---

## 3. Contradictions / ambiguities

1. **`t_rtmath` amendment budget: draft:89 says "5 of 7"; STATE.md:239 says "6 of 7 spent" after CP 6.7.** Draft is one CP stale — CP 6.7 landed and spent the sixth. Fix draft:89 to "6 of 7; CP 6.11 needs the last one; anything else needs Andrew's yes".
2. **Draft:20 lists `L4-asm-check` 16→32 fallback as an open CP 5.10 defect; `roadmap.md:69` strikes it as fixed in CP 5.10.** Roadmap governs here (it is the canonical direction per draft:3). Remove it from candidate item 1 or mark it done.
3. **Draft:69 cites `Makefile:75-80` for the runtime split; roadmap:219 and draft:73 cite `Makefile:54` for the e2e timeout. Unverified in this pass** — the split's real anchor is `core/t_rtmath/t_rtmath.c` and `core/t_rtmath/tartarus.json`; a `Makefile` line citation for a source split is a wrong-file citation and should be replaced.
4. **`roadmap.md:221,222,241` cite `docs/v0.4.0/STATE.md:235` / `:234`** for the reaper finding and the `t_rtmath` budget. In the current 373-line file, `:235` is `## Notes for later` and the budget line is **:276** (the CP 6.2 section). Every roadmap→STATE line citation is stale after CP 6.6/6.7 insertions; they should be cited by section heading, not line.
5. **Draft:54 says `tartarusbench/` "does not exist yet" while STATE.md:9-10 shows CP 6.7 done and CP 6.8 next in M6** — the v0.4.0 M14 directory does not exist at all in this snapshot (no `tartarusbench/` in the tree). This is consistent, but the exit criterion at draft:54 depends on a directory that v0.4.0 has not yet produced: make it conditional or move it to C16's own scope.
6. **Draft:69's split description says "one function per translation unit" but names only three slices** — `t_rtmath` holds 18 functions per draft:70. So "one function per TU" means 18 TUs across 3 slices; roadmap:231/233 confirms this reading. Draft:69 and roadmap:218/219 should use identical wording or the grill-me will re-litigate granularity (roadmap open question 1).
7. **Draft:87 bounds only `bits_test.go` and `wire_test.go`; STATE.md:243 adds `overlap_test` and says all three hard-code the `x86_64-gcc` include dir.** These are two different defects (unbounded gcc vs lane hard-coding) merged into one bullet. Split them (C2 and C3).
8. **Draft:71 claims the size-attribution report will show "unused linked bytes above 0 as a failing row", while draft:119 says until v0.6.1 scoreboard rows only report.** A failing `audit` row is a gate. Decide: report-only in v0.4.1 (recommended, consistent with 119) or a soft row that prints.
9. **Draft:50 "Out of scope: anything assembly or libc… New gates and lanes are not banned"** vs draft:118 "the axiom-8 items above are in scope on their merits". The two paragraphs do not contradict in substance but read as opposite permissions; merge into one statement.
10. **STATE.md:260 `asm_ops` is labelled "v0.4.1 candidate" but appears nowhere in draft.md.** Either fold it into C20 or delete the label in STATE (recommended: defer to v0.5.0, where Zeus's cost ladder consumes op counts).
11. **STATE.md:266 says the multiplier limit is owned by "v0.4.1 … or a nightly-only budget" while draft:83 offers "equivalence against the native LP64 backend of CP 6.5 (one harness, two backends)".** CP 6.5 has landed, so the first option is now available and cheaper than a nightly budget; the draft should say which one v0.4.1 takes.
12. **Draft:100 proposes tightening Tier 0 caps below the `foreign_quarantine` shell's 40/60** while `roadmap.md:20` (axiom 8d) asks for *small* failure surfaces, not smaller functions. Possible conflict with existing cores' largest functions; draft:100 already requires a before/after table, so it is a measurement gate, not a cap — say so.

---

## 4. Questions only Andrew can decide (v0.4.1 grill-me), with recommended answers

1. **Does the runtime split land as 3 slices × 18 TUs (recommended), or one slice with 18 TUs?** Recommend 3 slices × one-function TUs, exactly as `roadmap.md:231`: slices give per-feature locks and amendment budgets; TUs give object-granular linking where DOS16 and LEON3 have no section GC.
2. **Is the scoreboard blocking anywhere in v0.4.1?** Recommend no row blocks except "handholding no worse than v0.4.1" from v0.5.0 (draft:119); in v0.4.1 every row reports, and the size-attribution `unused_bytes` row is a printed number, not a failing gate.
3. **Which mediocre agent and version is pinned for TartarusBench v1, and is it frozen for all of v0.4.x?** Recommend freeze one model + version for the whole v0.4.1–v0.6.0 line, recorded in `tartarusbench/RESULTS.md`, with a re-baseline only on a recorded reason.
4. **Multiplier equivalence: pair-vs-native harness (CP 6.5 backend) or a nightly-only CBMC budget?** Recommend the pair-vs-native harness now that CP 6.5 landed: one harness, two backends, diff-exec plus a bounded CBMC scope, with the full-width residue written down as a declared gap so no nightly budget is invented.
5. **Amendment budget: mechanical formula (`3 + 1/file`, cap 8) or per-slice human raises?** Recommend the formula (`roadmap.md:232`), with `t_rtmath`'s current 6/7 honoured as-is and any further raise requiring a recorded reason naming the file.
6. **Does `restrict` placement move to the AST scan in v0.4.1, or stay lexical with the C99 compile check as the only net?** Recommend AST placement in v0.4.1 (C9): `InlineFunc.RestrictParams` already exists, the compile check is skipped under `--no-verify`, and the current evidence misnames the function for a function-pointer parameter (STATE.md:240).
7. **Which of the ~40 draft items are cut to v0.5.0 at plan lock?** Recommend cutting draft:100 tier caps, draft:102 prose budget, draft:98 same-structure rule and draft:99 exploratory-proof split (the draft's own "Could" row), and adding the four CP 6.7 items (C8's `t_ranges_disjoint`, C9, C3, C1's `overlap_test` half) in their place. Net size stays flat.
8. **Do the CP 6.5/6.6 leftovers (seven items, all missing from the draft) get a home in v0.4.1 or an explicit "deferred to v0.5.0" line?** Recommend: `t_nondet_u64`, `sym64` hardening, the `sizeof(t_u32)==4U` check and the native `cmp` assert go into a single "next `t_u64` amendment" card in v0.4.1 (they are one-file, low-risk); the `T-L1-U64-OPAQUE` name-matching gaps and the `L5-cbmc` backend-variant merge move to v0.5.0 with a recorded reason, because both change a gate's identity, not its verdict.

---

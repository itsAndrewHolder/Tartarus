# v0.5.0-v0.7.0 plan refinement input (2026-12-09)

> A dated snapshot; line numbers in its citations have drifted. Its decisions for Andrew in §5 and its sequencing proposals in §4 are carried in `docs/v0.4.1/grill_me_questions.md` (Parts C and D), which governs where the two differ.

> DeepSeek cross-examination (job 9fcf0f17e8), spot-checked by the frontier: no `docs/bench/l5-baseline.json` yet, no riscv lane in `arch/lanes.json`. Not locked: input for the v0.4.1 grill-me and later plan revisions.

<!-- job 9fcf0f17e8 status=completed model=deepseek-v4.1-flash seconds=469 -->
## 1. Dependency check (per release)

**v0.5.0 — depends on artifacts that are only proposals or that don't exist**

- `docs/v0.5.0/draft.md:41`, `:96`, `:113`, `:138` measure the speed exit against `docs/bench/l5-baseline.json`. That file does not exist (`docs/bench/` holds only `assert-baseline.json`, `inline-baseline.json`, `obj-constants-baseline.json`), and it is a v0.4.1 **proposal** at `docs/v0.4.1/draft.md:108`, listed "Must" only pending the v0.4.1 grill-me (`:124`). → v0.5.0 has no baseline to compare against unless v0.4.1 locks that card.
- `docs/v0.5.0/draft.md:40` (exit) requires `t_hot_assert` removal on "a named core", but no core has a site — the only occurrences are `arch/dos/tartarus_dos_runtime.c:167` and `arch/leon3/leon3_runtime.c:150` — and the introducing checkpoint is still unstarted: `docs/v0.4.0/STATE.md:10` ("Next: CP 6.8").
- `docs/v0.5.0/draft.md:61`, `:123`, `:129` consume `settled_by`, three-valued verdicts and a declared-gap ledger; all three are v0.4.1 "Should" items (`docs/v0.4.1/draft.md:101`, trimmed to "Should" at `:125`), i.e. not guaranteed earlier.
- `docs/v0.5.0/draft.md:91` (Z1 exit) rests on "the reference's 160 cases", whose readiness artifact `docs/ref-verifier-readiness.md` (cited `docs/v0.4.0/checkpoints/M14.md:5`) is absent from the tree and M14 is unscheduled (v0.4.0 is at M6).
- `docs/v0.5.0/draft.md:107`, `:111` (abstract carrier) depend on the v0.4.1 dry-run card `docs/v0.4.1/draft.md:111`, also "Should" (`:125`).
- `docs/v0.5.0/draft.md:60` (twin projection acceptance on the `t_u64` pair) depends on the CP 6.5 native backend (present: `core/t_u64/t_u64_native.c`) plus the same-structure rule, which is "Could, else v0.5.0" (`docs/v0.4.1/draft.md:126`, `:98`).
- `docs/v0.5.0/draft.md:18`/`:28` ("ledger loses bison/flex") depends on the front end, but the ledger row is an image-level entry (`docs/foreign-deps.md:14`); no draft names the build step that still invokes them, so the exit has no identifiable consumer to delete.
- `docs/v0.5.0/draft.md:34` (`t_lower` for C99–C23/GNU/kernel C/C++) depends on a front end far larger than stage 1, which is scoped to "Tartarus's own cores" (`:28`). The roadmap resolves scope only, not sequencing (`docs/roadmap.md:239`).
- `docs/v0.5.0/draft.md:94` Z4 "checked against the lane's stack class" depends on a lane stack-class artifact that no draft or `docs/impl/*` file defines (see §2).

**v0.5.1**

- `docs/v0.5.1/draft.md:39`–`:41` depend on Zeus loops landing in v0.5.0 (Q2 recommendation `docs/v0.5.0/draft.md:135`) and on the 40 % target (`:79`), which itself needs v0.4.1 per-harness unwind (`docs/v0.4.1/draft.md:109`).
- `docs/v0.5.1/draft.md:37` ("no gap without a planned Tier 0 mechanism") is contradicted by its own open question `:46`–`:48`: regexp, JSON-schema and Docker control have no Tier 0 mechanism and no slice is scheduled in any release draft — yet v0.6.0's `gates` port (`docs/v0.6.0/draft.md:22`) needs them.
- `docs/v0.5.1/draft.md:18`, `:29`, `:36` (dual-run harness) and `docs/v0.6.0/draft.md:31` ("matches the last Go release") both require the last Go binary + image to remain buildable and pinned; no draft schedules retaining them.
- `docs/v0.5.1/draft.md:72` ("v0.5.1 adds grains, never fields") is invalidated if the v0.4.1 per-harness L5 cache grain is declined — it then moves *into* v0.5.1 (`docs/v0.4.1/draft.md:112`), i.e. a new key shape after the shape was declared fixed.
- `docs/v0.5.1/draft.md:35` and `docs/roadmap.md:211` both gate on the same 60 s measurement on "CPUs 14–15" with "the pinned image digest" — an artifact of one workstation; no draft records the host fingerprint or a fallback.

**v0.6.0**

- `docs/v0.6.0/draft.md:15` requires C2/C3 to be bit-identical here, but `L0-reproducible` only becomes a gate in v0.6.1 (`docs/v0.6.1/draft.md:13`, `:24`). The bootstrap fixed point is proved before the gate that would catch its failure exists — an ordering inversion.
- `docs/v0.6.0/draft.md:24` (front end replaces libclang, lint output identical) depends on C++/GNU-C parsing coverage that no milestone schedules; only stage 1 over Tartarus's own cores exists (`docs/v0.5.0/draft.md:28`), acknowledged only as an open question (`docs/v0.6.0/draft.md:40`).
- `docs/v0.6.0/draft.md:26` (microkernel PoC on riscv64-virt) depends on `t_threads` (M9) and `t_pool` (M7/M9) — `docs/v0.4.0/plan.md:95`, `:93` — and on a riscv64-virt lane that does not exist: `grep riscv|virt arch/lanes.json` returns nothing.
- `docs/v0.6.0/draft.md:27` depends on litmus lanes plus an Andrew confirmation and a herd7 oracle decision (`docs/roadmap.md:119`); none is scheduled.
- `docs/v0.6.0/draft.md:46` blocks Go deletion on the byte-identical selector from the v0.5.0 front end (`docs/roadmap.md:233`) — so a `t_lower` spill at `docs/v0.5.0/draft.md:34` also silently slips v0.6.0 milestone 4.
- `docs/v0.6.0/draft.md:59` says "whatever rungs exist at v0.5.1 close" are ported, but the lemma rung is scheduled *with Z6 inside v0.5.0* (`docs/v0.5.0/draft.md:139`), not at v0.5.1 close — the port boundary is undefined.

**v0.6.1**

- `docs/v0.6.1/draft.md:12` sweeps `t_spill`/`t_arena`/`t_os`/`t_threads`: none exists. `core/` holds eight slices (`Makefile:75`), `core/t_spill` is recorded as absent (`docs/research/data-formats-json-yaml-msgpack.md:146`), `t_os` is M7 and `t_threads` M9 (`docs/v0.4.0/plan.md:93`, `:95`).
- `docs/v0.6.1/draft.md:19` (self-upgrade drill 0.6.0 → 0.6.1) is a *patch* release, but patch-release scope on the chain is still an open question (`docs/v0.5.0/tier0-upgrade-path.md:102`, Q6). The same gap already bites v0.5.1.
- `docs/v0.6.1/draft.md:47` (amendment-budget row) depends on the budget formula from v0.4.1 (`docs/v0.4.1/draft.md:72`), a "Should" item.

**v0.7.0**

- `docs/v0.7.0/draft.md:11` classifies by "hidden assertion site ids", but site ids are computed and deliberately not checkable in ("no id in source and no checked-in table", `docs/v0.4.0/plan.md:33`). No draft schedules the tool that regenerates an id→site map for a report.
- `docs/v0.7.0/draft.md:14` (10-config `{gcc,clang}×{O0,O2,O3,Os,lto}` objequiv) multiplies cost across every lane; nothing in v0.5.1's loop-latency work (`docs/v0.5.1/draft.md:27`) or the image budget covers it.
- `docs/v0.7.0/draft.md:41` vs `docs/roadmap.md:59`: C-mastery criterion 5 is "the Crucible gates (v0.7.0) are green", yet v0.7.0 only *assesses* mastery. Combined with "two consecutive releases" (`docs/roadmap.md:54`), Tier -1 can start no earlier than v0.8.x — a schedule fact no document states.

## 2. Unmeasurable or vague acceptance criteria → concrete replacement

- `docs/v0.5.0/draft.md:123` "share of obligations `proved` (floor set in the grill-me)". → `tartarus report --json | jq '[.zeus.obligations[]|select(.verdict=="proved")]|length / (.|length)'` ≥ 0.95 per dogfood slice; test `TestZeusProvedShareFloor` in `internal/gates/zeus_test.go` over the eight slices at `Makefile:75`.
- `docs/v0.5.0/draft.md:123`/`:129` "`not_checked` count must not exceed the declared-gap ledger". → new `docs/zeus/declared-gaps.json`; test `TestDeclaredGapLedgerShrinkOnly` fails on a new row without a recorded reason and on any `not_checked` whose rule id is not in the file.
- `docs/v0.5.0/draft.md:40` "the grill-me names the core". → name it now: `core/t_json` (largest slice; only one with a raised formal budget, `docs/roadmap.md:97`); gate `TestHotAssertRemovalProof` requires `export --release-hotpath core/t_json` plus a per-site artifact keyed as in `docs/v0.4.0/plan.md:213`.
- `docs/v0.5.0/draft.md:91` "zero unexplained disagreements … no more than 16 explained" is prose. → machine artifact `zeus/z1-parity.json` rows `{case, ref_verdict, zeus_verdict, rule_id}`; `TestZ1ParityBudget` asserts `unexplained==0 && len(explained)<=16` and every `rule_id` exists in `internal/diag/rules.go`.
- `docs/v0.5.0/draft.md:93` residue caps "at most 10 % … 5 % of the cores' loops" — denominator undefined. → freeze the loop count at v0.5.0 start: `tartarus audit core --loops --json | jq '.loops|length'` recorded in `docs/zeus/loop-baseline.json`; `TestZeusLoopResidueCap` asserts ratios 0.10 / 0.05.
- `docs/v0.5.0/draft.md:94` "checked against the lane's stack class" — no such artifact. → add `"stack_budget_bytes"` to `docs/impl/profile.json` per lane; Zeus emits `stack_bound_bytes`; `TestStackDepthObligation` fails when the bound exceeds the budget, otherwise `not_checked(stack_depth)`.
- `docs/v0.5.0/draft.md:41` "drops by more than the A/A band of two pinned runs" is too few samples — the recorded A/A minimum is 0.877 (`docs/research/ladder-descent-and-mechanical-precision.md:159`). → 20-round band via `scripts/bench-verdict.sh --baseline docs/bench/l5-baseline.json --runs 20 --band aa`, exit 0 required; `TestL5RungVerdict` runs the same tool on a fixture baseline.
- `docs/v0.5.1/draft.md:67` "within the inner-loop target" — target unnamed. → per-function p50 ≤ 250 ms, p99 ≤ 2 s, and one full mid-size package ≤ 60 s, measured by `scripts/zeus-bench.sh --package internal/gates --layer L1`.
- `docs/v0.5.1/draft.md:72` "a key test proves each field invalidates" — no name or field count. → `TestCacheKeyFieldInvalidation` in `internal/gates/cache_test.go`, table of the nine key fields (sources, callee abstracts, harness, engine/gate version, options, toolchain, image, used-symbol set, lemma digest), each mutation must change the key.
- `docs/v0.5.1/draft.md:36`/`:59` "report-identical" and "byte-identical reports" → define the comparator output: `tartarus dualrun --go-bin … --c-bin … --json` returns `{"status":"identical","diffs":[]}`; fixture `dualrun_001` asserts a one-byte diagnostics difference is caught.
- `docs/v0.6.0/draft.md:33` "no libc symbols in the link map". → `nm -u build/riscv64virt/kernel.elf` empty and `scripts/check-linkmap.sh --forbid 'memcpy|memmove|malloc|printf'` exits 0; test `TestMicrokernelLinkMap`.
- `docs/v0.6.0/draft.md:31`/`:34` "matches the last Go release", "≥ 1.00×" → pin the artifact: `bootstrap/go-v0.5.1.linux-amd64` with a SHA-256 lock next to `docker/image.digest`; `TestHostSpeedCompass` compares p50/p95 over the dual-run corpus.
- `docs/v0.6.1/draft.md:31` "zero unhandled failure points" and `:33` "the target is faster" (target undefined). → fault plan per slice `faultsweep/plans/t_os.json` covering every allocation/file/process call site; gate passes only when `tartarus faultsweep --plan … --json | jq '.uncovered == []'`. Speed: dual-run ratio ≥ 1.00× outside the band, with 1.10× as the stated "faster" target on three aggregate metrics.
- `docs/v0.7.0/draft.md:39` "all four Crucible gates are green" while MC/DC floors are open (`:49`). → floors: 90 % MC/DC per TU on host code, 100 % on Tier 0 kernels > 200 logical lines, report-only for user slices; `TestMCDCFloor` names the failing TU.
- `docs/v0.7.0/draft.md:41` "C mastery criteria are assessed and reported". → `docs/scoreboard/c-mastery.json` with five booleans, each mapping to a named test id (`TestBootstrapFixedPoint`, `TestSelfUpgradeDrill`, `TestScoreboardNoRegression`, `TestTartarusBenchHandholding`, `TestCrucibleGreen`).

## 3. Risks the drafts do not address (mitigation cards)

- **Card: Zeus mutation self-audit** — Goal: prove Zeus is *refuted by* a seeded defect, not merely unable to find one. Done when: `TestZeusMutationCorpus` seeds one defect per obligation kind (use-after-free, double free, leak, null deref, uninitialised read, bad extent, signed overflow, div-by-zero, broken recursive `setup`) and every case yields `refuted` with the expected rule id, plus a clean control that yields `proved`.
- **Card: Bootstrap relic, pinned and replayable** — Goal: keep the Go deletion reversible and its oracle reproducible. Done when: `bootstrap/` holds the v0.5.1 Linux binary, its SHA-256 and the image digest; `make bootstrap-verify` re-runs the C1 check in a clean container on a host with no Go toolchain; CI runs it nightly until v0.7.0.
- **Card: Dual-host window** — Goal: avoid a one-commit point of no return at v0.6.0. Done when: v0.6.0 ships both binaries, the full E2E suite runs against each, and the Go binary is removed only after the C2/C3 fixed point plus one green release, with the removal recorded as its own commit.
- **Card: Verification cost ceiling** — Goal: stop CI/verify growth from becoming the new prison. Done when: `docs/bench/cost-baseline.json` records full-verify wall time and CI minutes per job; a release fails when full `check` exceeds `max(floor, 1.2 × recorded)`, nightly e2e is sharded (`TARTARUS_SHARD=i/n`) and fits a pinned budget.
- **Card: Image byte attribution** — Goal: make every ledger row and every new tool pay for its bytes. Done when: `tartarus doctor --image-report` lists bytes per ledger entry, the 4 500 000 000-byte cap (`docs/v0.4.0/STATE.md:24`) is enforced, and any per-entry growth over the A/A spread needs a recorded reason.
- **Card: Baseline migration across the image change** — Goal: keep the zero-penalty gates meaningful when the image digest moves at v0.6.0. Baselines are keyed by lane/compiler/image (`docs/research/ladder-descent-and-mechanical-precision.md:160`), so the host port invalidates all of them. Done when: the first v0.6.0 commit carries a re-baseline diff with every moved baseline explained, and the zero-penalty gates are green on the new keys.
- **Card: Zeus share measured before v0.6.0 plans on it** — Goal: test the 10–25 % estimate (`docs/v0.5.0/draft.md:112`) instead of inheriting it. Done when: `docs/bench/l5-baseline.json` carries `settled_by` counts per rung, and v0.6.0's self-verification budget is a recorded number derived from them.
- **Card: Zeus fixture provenance** — Goal: keep agent-written Zeus tests from being tautological (hook at `docs/roadmap.md:76`). Done when: every Z1–Z5 negative fixture has an entry in `fixtures/zeus/ORIGIN.md` naming Team A and the spec section it came from, committed before the implementation commit, and a checker fails a fixture without one.
- **Card: Named cut line for v0.5.0** — Goal: stop four release-sized efforts (upgrade path, front end, engine, `t_lower`) from landing half-done. Done when: the v0.5.0 exit is a list of named fixtures/tests (Z1 parity, Z2 two `setup` fixtures, Z3a residue cap, one hot-assert removal, upgrade-dogfood) and every other item is explicitly assigned to a named v0.5.x release.

## 4. Sequencing proposal

- **Lock `docs/bench/l5-baseline.json` as a v0.4.1 *gate*, not a "Must if it fits"** (`docs/v0.4.1/draft.md:108`, `:124`): four v0.5.0 exit criteria cannot be evaluated without it, and per-harness unwind (`:109`) must land first.
- **Promote to v0.4.1 "Must": three-valued verdicts + `settled_by` (`docs/v0.4.1/draft.md:101`) and the declared-gap ledger.**
  Reason: `docs/v0.5.0/draft.md:61`, `:123`, `:129` and `docs/v0.7.0/draft.md:63` all read them as if they exist.
- **Promote the per-harness L5 cache grain to v0.4.1 ("Should" → Must, `docs/v0.4.1/draft.md:112`)**, so the "add grains, never fields" invariant (`docs/v0.5.1/draft.md:72`) is not broken in its own first release.
- **Move patch-release chain support from v0.6.1 into v0.5.0** (Q6, `docs/v0.5.0/tier0-upgrade-path.md:102`). v0.5.1 is the first patch release the path must carry; discovering the gap there blocks the release whose mandate is speed.
- **Move `L0-reproducible` earlier (from `docs/v0.6.1/draft.md:24` into v0.5.x)**, because v0.6.0's bootstrap fixed point (`docs/v0.6.0/draft.md:15`) is otherwise asserted before any gate enforces it.
- **Split the microkernel PoC:** land it on an existing lane (LEON3, `arch/leon3/`) in v0.6.0 and move the riscv64-virt variant to v0.6.x with `arch/lanes.json` updated first — the PoC currently depends on a lane and on `t_threads` that do not exist.
- **Move the regexp / JSON-schema / Docker-control Tier 0 mechanisms into v0.5.1 milestone 3 as named slices**, not merely "a plan" (`docs/v0.5.1/draft.md:37`, `:46`): v0.6.0's `gates` port (`docs/v0.6.0/draft.md:22`) depends on all three.
- **Keep `t_lower` beyond Tier 0 out of v0.5.0** and give it a named v0.5.x release with its own fixture set; v0.5.0's exit stays "Tier 0 cores + adopted C89 fixtures" (`docs/v0.5.0/draft.md:126`).
- **Move the site-id→site map tool into v0.6.x**, not v0.7.0: v0.7.0 item 1 (`docs/v0.7.0/draft.md:11`) needs it, and ids are unrecorded by design (`docs/v0.4.0/plan.md:33`), so the tool must be written while the host rewrite is fresh.

## 5. Decisions only Andrew can make (with recommendation)

1. **Zeus scope vs v0.5.0 exit:** is Z3 (loops) an exit or a spill (`docs/v0.5.0/draft.md:135`)? → **Recommend: Z3a only (nullness + extents) as the v0.5.0 exit, Z3b in v0.5.x** — v0.6.0 self-verification (`docs/v0.6.0/draft.md:55`) still needs loops, so Z3 must not slip past v0.5.x.
2. **`t_lower` cut line** (`docs/v0.5.0/draft.md:34`, `:126`): → **Recommend: v0.5.0 covers Tier 0 + adopted C89; C99–C23/GNU/kernel C in v0.5.2; C++ in v0.5.3**, each with a named fixture corpus, since the front end that makes them real does not exist yet.
3. **Who wins a Zeus/CBMC disagreement** (`docs/v0.5.0/draft.md:128` settles the ledger side, not authority): → **Recommend: a CBMC refutation with a property trace blocks unconditionally; Zeus `proved` never overrides it; a bounded CBMC pass against Zeus `proved` is a report row.** Record both verdicts per property.
4. **Go deletion: same release as the fixed point, or a dual-host window** [**Moot (Andrew, 2026-12-16, Go until Ambrosia Q5):** Go retires at Ascension after the asymmetric dual-run.] (`docs/v0.6.0/draft.md:39` Q2): → **Recommend: dual-host for one release**, because the Go binary is also the parity oracle for `docs/v0.6.0/draft.md:31` and the fallback if the C89 host regresses.
5. **Does a mediocre agent's TartarusBench row block before v0.6.1** (`docs/v0.4.1/draft.md:119` makes handholding the one early-blocking row): → **Recommend: report at v0.4.1 and v0.5.1, block from v0.6.0**, since Zeus diagnostics are the product being sold in v0.5.x.
6. **C-mastery criterion 5 circularity** (`docs/roadmap.md:59` vs `docs/v0.7.0/draft.md:41`): → **Recommend: mastery = criteria 1–4 green for two consecutive releases, with Crucible green reported but not required**, so Tier -1 and libc can start at v0.8.0 rather than slipping indefinitely.
7. **MC/DC floor values** (`docs/v0.7.0/draft.md:49`): → **Recommend: 90 % per TU on host code, 100 % on Tier 0 kernels over 200 logical lines, report-only for user slices in v0.7.0**, escalating to blocking in v0.7.1.
8. **CI shape for `L4-objequiv` and the nightly volume** (`docs/v0.7.0/draft.md:14`, `:50`): → **Recommend: the 10-config matrix runs nightly and at release gates only, never per PR, with `lto` included from the start** so the ladder of configs does not silently grow later.

*(Terminology note for any public text derived from this: say "the reference" / "the reference verifier", never an upstream project name — consistent with `docs/roadmap.md:223`.)*

---

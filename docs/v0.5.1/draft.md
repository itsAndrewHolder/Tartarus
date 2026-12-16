# v0.5.1 rough draft — the freeze and a fast verify loop

> **Go until Ambrosia (Andrew, 2026-12-16; `docs/research/go-until-ambrosia_decisions.md`):** there is no C89 host port. v0.5.1 keeps the additive freeze (now the base for `tplibc`, the owned compiler and the Ambrosia seed) and the speed work. The Go-vs-C89 host dual-run harness and the port handholding below are dropped (Q3); the A/B comparator survives only as the reference/target twin comparator, and a dual-run returns at the Ambrosia handoff, asymmetric (Q5). Text below that names the rewrite or the port is the 2026-12-08 draft, kept as history.

> Preliminary rough draft (2026-12-08). It is not a plan and not locked. Canonical direction: `docs/roadmap.md` → v0.5.1, including "RSI scoreboard".

## Rev 8.3 changes (Andrew, 2026-12-12; grill-me on the plan of attack)

Decision rows Q1–Q20 in `docs/v0.4.0/STATE.md` ("Rev 8.3 decisions").

- **The freeze is two-stage and additive (Q1).** This release freezes the core slice APIs and the Standard Library as the base the v0.6.0 port builds on. New slices and functions may land in any later release; a frozen signature or semantic breaks only with a recorded deprecation that lasts one X.Y.1. A strict no-break promise to users starts when Tartarus accepts users, a point Andrew names. The port capabilities (process plane, JSON writer, Tier 0 test harness; Q13) and the regex automaton core (Q14), built in v0.4.1 Part E, freeze here with the library.
- **v0.5.x after Z6 (Q11):** Zeus stage Z4 (recursion and adopted code, with its recursion fixture) and `t_hot_assert` removal by non-axiomatic proof, whose exit needs a named core with sites first. Not a v0.6.0 blocker: recursion is not on the port path.
- **Open question 1 below is answered for regex (Q14):** a Tier 0 automaton core with a build-time scanner generator, differential-tested against Go's `regexp` before v0.6.0 deletes Go. JSON-schema validation and Docker control stay open.
- **Speed levers already placed:** the speed cards S.1–S.4b and the transcript E2E runner land in v0.4.0 (CP 7.19b–7.19g, Q4, Q13), so this release builds on them; E2E tests written since CP 7.19c are transcripts the C harness replays.

## Theme

v0.6.0 rewrites the Go host as Tier 0 C89. As of 2026-12-08 the host is about 42.7K non-test lines in `cmd/` and `internal/`, 18.3K of them in `internal/gates`, plus about 23K test lines. v0.5.1 makes that rewrite fast, safe and checkable, and it does not attempt the rewrite itself.

## RSI thread

- **Speed is the RSI multiplier.** The rewrite runs the verify loop many thousands of times, so loop latency dominates its cost; milestone 2 measures the split before anything is cut. The work:
  - verification profiles (`verify --profile t0..t4` from the tier matrix);
  - content-digest verdict caches, keyed by slice, deps, toolchain and image;
  - gate parallelism;
  - cheaper image rebuilds;
  - incremental re-verify in under 60 s;
  - on-the-spot micro-benchmarks: bench verdicts in the same cache, changed hot symbols timed in seconds (`docs/research/ladder-descent-and-mechanical-precision.md` §5).
- **Tartarus is the oracle for its own replacement.** A dual-run harness runs the Go host and a candidate C89 host on the same inputs and requires byte-identical JSON reports (status, gates, diagnostics, fingerprints).
- **Handholding the port.** The rewrite is done by agents, so Tartarus guides it:
  - a port order (leaves first);
  - per-package equivalence fixtures;
  - a documented mapping of Go idioms (maps, slices, `encoding/json`, `os/exec`, goroutines) to Tartarus mechanisms (`t_vec`/`t_map`, `t_json`, `t_os`, `t_threads`).

## Rough milestones

1. Verdict cache and profiles, with the cache format designed to carry over unchanged into the C89 host.
2. Loop latency: measure (end-to-end check per core, image rebuild), then cut.
3. Port inventory: every package with its size, dependencies and the Tier 0 building block it maps to, plus the gaps (process control, Docker API, filesystem walk, regexp, JSON-schema validation).
4. The dual-run harness and its fixture corpus, built from the existing E2E and negative fixtures.
5. Port pilots: one leaf package each from `diag`, `contract` and `fix`, ported and proven report-identical. Proof of method, not the migration.
6. Replay the v0.5.0 runtime pilot on the pinned inputs. Fix each failure and the gap that let it escape. Check other callers and targets for the same defect. Feed the results into the API freeze, diagnostic guidance, lint rules, proof obligations, budgets and migration plan.
7. The `go-toolchain` replace target added to the ledger.

## Exit criteria (draft)

- Incremental re-verify of an unchanged slice takes under 60 s, on one named reference measurement: `core/t_json`, x86_64 lane, warm cache, CPUs 14–15, the pinned image digest, one job at a time. The roadmap's freestanding 16-bit lane entry is gated on this same measurement.
- The dual-run harness passes on the pilot packages across the full corpus.
- The port inventory has no gap without a planned Tier 0 mechanism.
- Scoreboard: verify wall time is down against v0.5.0 by more than the A/A band of two pinned runs (reports; blocks from v0.6.1), and handholding does not regress.
- Zeus verifies every pilot package with no axiomatic annotation, and the per-function cache hit is shown in the inner loop.
- Zeus's measured run over one full mid-size package is within the inner-loop target (gates v0.6.0 self-verification).
- Total L5 wall time of all cores is down against the frozen v0.4.1 baseline. **Decided (Andrew, 2026-12-10, grill-me C5):** superseded by grill-me C5. The target is set from the measured share of each remaining lever against the v0.4.1 frozen baseline, not carried over as 40%, and the opt-in lanes are outside it.
- Reconcile opened, repaired, reopened and outstanding pilot findings. Every repair has a failing prior case, a passing replay and a valid control. For a lint miss, verify the rule, location and any rewrite, then rerun the checker. For a false alarm, prove the valid case passes and a real violation still fails. Resolve all defects affecting safety, evidence validity or a frozen contract before freezing it. Any remaining action stays open with a named owner, regression test and explicit future plan item until independently verified.
- Loop latency is recorded per lane, including the 16-bit DOS lane's boot-versus-work split (today one 15 s budget hides it), so a later freestanding 16-bit lane (roadmap, "Later or undecided") starts from measured numbers.

## Open questions

1. *[Regex answered by Rev 8.3 Q14; see above.]* Regexp, JSON schema and Docker control have no Tier 0 equivalent yet: a new slice each, or a call-plan FFI boundary for one release?
2. Does the C89 host shell out to `docker`, or speak the API over a socket through `t_os`?
3. Can goroutine-based gate parallelism map onto the `t_threads` parked pool with zero deviations?

## Proposals from the CP 6.2 side quest (2026-12-08; not locked, for the grill-me)

Drafted by DeepSeek from the CP 6.2 findings (shared-runtime size tax, hand-written export helpers, amendment budgets, e2e timeout and cleanup reaping, the analyzer and `t_assert`); citations spot-checked by the frontier. Open questions: `## Open questions` in `docs/roadmap.md`.

- [new] Shard the e2e suite deterministically for the fast loop: a generated shard list from the suite registry, `TARTARUS_SHARD=i/n`, one job label per shard, and a nightly run at full width.  (why: the suite already exceeds Go's default timeout and only grows with the port work; v0.5.1 is the release whose mandate is loop speed and gate parallelism; source: finding (d), `docs/v0.5.1/draft.md:14`)
- [amend] The content-digest verdict cache key includes the resolved used-symbol/TU set, so a selector change or a runtime split invalidates the affected verdicts.  (why: a cache keyed only by slice, deps, toolchain and image would return PASS across a link-set change, which is exactly the class of defect finding (a) introduces; source: finding (a), `docs/v0.5.1/draft.md:13`, `docs/v0.5.1/draft.md:26`)
- [new] The dual-run harness compares size reports and export symbol sets byte-identically, not only the JSON reports.  (why: the host port is the worked example of the link design, and byte-identical `.text` per symbol is the cheapest proof that the selector behaves the same on both sides; source: finding (a), finding (b), `docs/v0.5.1/draft.md:18`)
- [new] Add an incremental size check to the inner loop (target: under 60 s on an unchanged slice, using the per-symbol baselines, measured on the same reference slice and lane as the re-verify target but as its own number), measured before it is promised.  (why: the split multiplies the number of TUs, and a per-symbol size regression must be visible in seconds or agents will batch it into the milestone close; source: finding (a), `docs/v0.5.1/draft.md:35`)
- [amend] The port inventory records link granularity per package: which Go package becomes which TU, which TU becomes which slice, and whether the slice belongs to the shared runtime.  (why: the inventory's gap list decides the C89 host's footprint, and a package that quietly maps into a shared runtime would recreate finding (a) in the host; source: finding (a), `docs/v0.5.1/draft.md:28`)
- [new] The dual-run harness and the reference/target twin comparator are one tool: both run two implementations of one API on the same inputs and require identical reports. Build the comparator once so the host port and every lane twin share it.  (why: the twin rule in `docs/roadmap.md` needs an A/B comparison that diff-exec does not do today, and the port already owes a byte-identical comparison; source: `docs/roadmap.md` "Reference and target twins, automatic", `docs/v0.5.1/draft.md` dual-run harness; acceptance: one comparator driven by two fixture corpora (the host port and one slice's twin pair), no forked copy)

## Proposals from the Zeus and verification-cost research (2026-12-08; not locked, for the grill-me)

Drafted by the frontier. Zeus (v0.5.0) is a core feature for all C; v0.5.1 is the release that makes the rewrite loop fast, and Zeus's modularity is the biggest available speed lever.

- [amend] **Function-granular verdicts, produced in v0.5.0, used here.** v0.5.0 produces Zeus's per-function verdicts and fixes their key; v0.5.1 keys more gates by that grain and adds no fields. The unit: a function's verdict is keyed by its abstract, its body and its callees' abstracts, so an edit that keeps an abstract re-checks one function and no caller. Slice-level keys stay for the non-modular gates.  (why: this is where the reference's core idea pays for speed — interfaces stop change propagation; acceptance: editing one body in a core re-runs Zeus on exactly one function, shown in the report)
- [new] **The port is written abstracts-first.** The Go→C89 port guidance makes every ported function start from its abstract (derivation-first), so C1 is Zeus-verified from its first commit instead of annotated afterwards. The Go idiom map gains an abstract per mapped mechanism (`t_vec`, `t_map`, `t_json`, `t_os`, `t_threads`).  (why: annotating ~60–90K lines after the fact repeats the post-hoc proof cost this research rejects; acceptance: every pilot package ports with abstracts and zero unverified functions)
- [new] **Zeus scales before the host depends on it.** Measure Zeus on the pilot packages: wall time per function and per package, and the fraction settled without user invariants. Set the v0.6.0 self-verification budget from these numbers.  (acceptance: a recorded per-function median and worst case on the pilots, plus a measured Zeus run over one full mid-size package — `internal/gates` layer L1 as ported — within the inner-loop target; v0.6.0's self-verification exit is gated on that measurement, not on a projection)
- [amend] Exit criteria: add "Zeus verifies every pilot package with no axiomatic annotation" and "the per-function cache hit is shown in the inner loop".

### Reconciliation after the adversarial review (2026-12-08)

- [amend] **One cache key, defined once.** The two key proposals above (used-symbol/TU set; function-granular Zeus verdicts) and the per-harness L5 key (v0.4.1) are one shape: content digests of everything the verdict reads (sources reached, abstracts of callees, harness), plus engine and gate version, options (unwind, profile), toolchain, image, used-symbol set and lemma-library digest. The shape is fixed in v0.5.0 when per-function verdicts first exist; v0.5.1 adds grains, never fields, so the format the C89 host inherits does not change under it. A stale verdict is a false pass, so a key test proves each field invalidates.
- [new] **The harness-structure wins, scheduled.** The research estimate puts harness structure and caching (30–50% of L5 wall time) ahead of the engine (10–25%). v0.4.1 lands per-harness unwind; v0.5.1 adds concrete-prefix splitting of wide symbolic inputs. Harness concurrency on the bounded runner landed early, in v0.4.0 as CP 7.12a (Andrew's ruling, 2026-12-10): the L5 sum over the cores fell from 924 s to 467 s. Each lands with its before/after row in `docs/bench/l5-baseline.json`.
- [amend] **The port inventory includes the prover path.** Zeus and the front end are already Tier 0 C89 (v0.5.0) and need no port; the inventory states it, and lists what does: the L5 driver that launches `cbmc`, `goto-cc` and `goto-instrument`, solver timeouts, and the container control it needs. Open question 2 (shell out to `docker` or speak the socket API) gets a milestone here, because v0.6.0 self-verification depends on it.
- [new] **Measure Zeus's share.** Report the L5 wall-time drop per rung against the v0.4.1 baseline [**Decided (Andrew, 2026-12-10, grill-me C4):** this release decides CBMC's retirement from the automatic nightly audit record. Until then CBMC leaves the gate per property class as Zeus covers it and keeps auditing nightly; a disagreement between the engines opens a blocking finding], so the 10–25% estimate is confirmed or corrected before v0.6.0 plans on it.
- [amend] Exit criteria: "verify wall time is down against v0.5.0" becomes "down by more than the A/A band of two pinned runs"; it reports rather than blocks until v0.6.1 (roadmap, RSI scoreboard). **Decided (Andrew, 2026-12-10, grill-me C6):** the noise band comes from the bench-verdict tool built in v0.4.1. The round count is a recorded parameter, starting at the 20 proposed, and every gate that says two runs reads the tool's verdict.
- Note: the abstracts-first port is a method, not a new gate, so it does not conflict with holding claim and derivation gates until after v0.6.0.
- [amend] The CP 6.2 proposals above gain acceptance checks: shards — `TARTARUS_SHARD=i/n` partitions the suite exactly (every test in one shard) and full width runs nightly; cache key includes the used-symbol set — a selector change invalidates the affected verdicts in a key test; dual-run compares size reports and symbol sets byte for byte on the pilots; incremental size check — under 60 s on the reference measurement; port inventory — every package row names its TU, slice and runtime membership.
- [amend] **The 40% speed target lands here.** After harness concurrency and prefix splitting, total L5 wall time of all cores is at least 40% below `docs/bench/l5-baseline.json` (proposed; the grill-me confirms), outside the A/A band, with each rung's share reported. *Note 2026-12-10:* the concurrency half of this was spent in v0.4.0 (CP 7.12a, about 49% off the L5 sum), before the baseline is frozen in v0.4.1. A further 40% below that baseline is a harder target than the one proposed here, so the grill-me restates it (`docs/v0.4.1/grill_me_questions.md`, Part C).

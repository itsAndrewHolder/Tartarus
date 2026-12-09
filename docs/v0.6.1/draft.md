# v0.6.1 rough draft — harden the self-hosted Tartarus and close the RSI loop's measurement

> Preliminary rough draft (2026-12-08). It is not a plan and not locked. Canonical direction: `docs/roadmap.md` ("Post-v0.6.0 direction" v0.6.x, "RSI scoreboard", "C mastery before the unknown").

## Theme

v0.6.0 proves Tartarus can be Tier 0. v0.6.1 makes the self-hosted Tartarus robust, fast and fault-tested, and it automates the RSI scoreboard so improvement across releases is measured, not claimed. No assembly and no libc work (Andrew, 2026-12-08): mastery of RSI in bare C comes first.

## RSI thread

- **Tartarus fault-tests itself.**
  - N-th-failure fault sweeps (`L4-faultsweep` over `t_spill`/`t_arena`/`t_os`/`t_threads`, with a shared fault-plan schema) run on the Tartarus host first, so every allocation, file and process failure point is exercised.
  - `L0-reproducible` becomes a dedicated attestation gate, and Tartarus attests its own release with it.
- **Speed after the port.** Profile the C89 host and apply zero-penalty discipline to Tartarus's own hot paths: count instructions first (the CP 5.7–5.10 lesson).
- **The scoreboard runs itself.** Every release candidate automatically produces the scoreboard rows and compares them with the previous release. A regression in any row is a release blocker unless Andrew accepts it with a recorded reason.
- **Mechanical-precision rows** (`docs/research/ladder-descent-and-mechanical-precision.md`):
  - Performance reports per-symbol ratios with their A/A bands;
  - Upgrade reports slices upgraded with zero hand edits and the Class B residue count.
- **Self-upgrade drill.** Run the upgrade path on Tartarus's own source from v0.6.0 to v0.6.1, as the release-blocking dogfood.

## Rough milestones

1. Host hardening: fault sweeps over the host, fix what they find, and turn every finding into a negative fixture.
2. `L0-reproducible` gate and self-attestation.
3. Host performance pass.
4. Automated scoreboard and release comparison.
5. Self-upgrade drill, v0.6.0 → v0.6.1.

## Exit criteria (draft)

- The fault sweep runs on the host with zero unhandled failure points, and every finding has a fixture.
- `L0-reproducible` is green, and the release is attested.
- The host is no slower than v0.6.0, and the target is faster.
- The scoreboard is generated automatically, with no regression against v0.6.0.
- The self-upgrade drill is green.

## Open questions

1. Should faultsweep be a gate for users in v0.6.1, or host-only first?
2. Which scoreboard rows block a release and which only report?

## Proposals from the CP 6.2 side quest (2026-12-08; not locked, for the grill-me)

Drafted by DeepSeek from the CP 6.2 findings (shared-runtime size tax, hand-written export helpers, amendment budgets, e2e timeout and cleanup reaping, the analyzer and `t_assert`); citations spot-checked by the frontier. Open questions: `## Open questions` in `docs/roadmap.md`.

- [new] Scoreboard Footprint row: unused runtime `.text` per slice, target 0, computed from the selector's used set versus the linked set.  (why: the automated scoreboard is where a shared-runtime tax becomes visible without a human reading link maps; source: finding (a), `docs/v0.6.1/draft.md:15-18`)
- [amend] Add an amendment-budget row: amendments spent per slice and per release, with every spend naming its reason; a budget raised outside the formula is a release blocker unless Andrew accepts it.  (why: the automated scoreboard is the only place the breaker's health can be watched across releases; source: finding (c), `docs/v0.6.1/draft.md:15`)
- [new] Feed the analyzer `noreturn` contract from the slice manifests so the self-hosted lint gate inherits the same model, and add the null-deref-after-`t_assert` fixture to the host's negative corpus.  (why: the fix must not stay a Go-only suppression; the model is data, so the ported lint keeps it for free; source: finding (e), `docs/v0.6.1/draft.md:23`)
- [new] Run the fault sweeps at shard granularity, so a full sweep fits the job budget and a shard's failure names one allocation/file/process family.  (why: v0.6.1 raises the volume of failure-point tests, which is the same timeout pressure that hit nightly e2e; source: finding (d), `docs/v0.6.1/draft.md:12`)

## Spot check against the Zeus plan (2026-12-08; not locked)

- [new] **Two verification rows on the automated scoreboard:** properties settled per rung of the cost ladder (the SAT share should fall release over release), and declared-gap ledger rows (shrink-only).  (acceptance: both rows generated from `settled_by` and the ledger, compared against v0.6.0)
- [new] **The fault sweep covers Zeus.** Zeus runs inside the host, so its allocation and file failure points are swept like any other host code; a Zeus crash under fault is a refusal (`not_checked`), never a pass.  (acceptance: a fault-injected Zeus run yields `not_checked` with the fault named, never `proved`)

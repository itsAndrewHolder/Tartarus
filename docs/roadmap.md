# Tartarus roadmap after v0.4.0 (Andrew's vision)

This is the single place that records Andrew's direction for releases after v0.4.0, gathered from conversations since 2026-12-04. It is a pointer document, not a plan. Each release gets its own plan when it starts, and the plan's grill-me session (a question-and-answer session with Andrew) can change anything here. Sources are linked so nothing depends on chat history. The order of work after the release, and where the first of those sessions is prepared, is in "After v0.4.0 ships" below.

A citation of the form `file:line` was right on the date of its section. The files have grown since, so find the text by its section name or its quoted words.

## Standing axioms (apply to every release)

1. **Compliance never costs capability**, and that includes performance (mission, `docs/v0.4.0/mission.md`).
2. **Meet C and C++ users where they are.** Users who don't share the Tier 0 C89 view still get real value: C99–C23, GNU C ("the silly extensions" included), kernel C, ISO C++ and GNU C++. Tier 0 portable C89 is the gold path, shown and never forced (U1–U12, `docs/v0.4.0/research/c23-header-defines_decisions.md` and `cxx-tier-and-c-users_decisions.md`).
3. **The zealotry ladder** (U9), most to least strict: Tier 0 < `c89_lp64` < ISO C by year (c99–c23) < GNU C < ISO C++ by standard < GNU C++. A slice may depend only on equally or more strict slices.
   **The ladder is also the layering, and the ratchet descends it** (raised by Andrew, 2026-12-08; a proposal, not locked; memo `docs/research/ladder-descent-and-mechanical-precision.md`). Behaviour lives at rung 0, each higher rung is a thin shell over it, and C++ stays on top as a consumer of the generated `.hpp`. Code moves down one landed rung at a time. Each landing is proved by diff-exec parity, a ≥ 1.00× bench compass inside its A/A band, and shrink-only findings, and only then does the tier ratchet tighten. A clean-room descent re-specifies each rung from behaviour and never ports.
   **Tier -1 is assembly** (Andrew, 2026-12-08). It sits one rung below Tier 0 and is planned for after v0.4.0 (see "Research inputs" below). Tier 0 is C89 by design. Every Tier -1 slice has a Tier 0 C89 twin that serves as its spec and fallback, so Tier -1 widens the ladder downward and never replaces Tier 0. How Tier -1 fits the dependency rule (may Tier 0 code link a Tier -1 lane implementation behind its twin's header?) is an open question for the Tier -1 grill-me.
4. **C++ story: "collapse the pieces, not the codebase"** (U12). C++ users keep their code at their standard; hot or critical kernels move into Tier 0 C89, which links into every C++ standard from C++98 to C++26 (measured 2026-12-05). "Collapse to the first C++ version" was rejected as meaningless for C++.
5. **Recursive self-improvement rule** (2026-12-04): every release upgrade raises all C code Tartarus relies on to that release's quality bar.
6. **Shrink-only foreign-dependency ledger** (Q26, `docs/foreign-deps.json`): no new LLVM-based tools; Clang is an oracle only.
7. **Preprocessor-free Tier 0** (Q43, Q44 amended by GM obj-constants Q1–Q8, CP 5.12a & 2026-12-06 empirical audit): from v0.4.0 M5 onward, Tier 0 C keeps **only `#include` and one whole-file valueless include guard per header** — zero function-like macros, zero conditional directives, and zero user object-like `#define` constants (replaced by anonymous `enum`, `extern const` + per-lane AST literal folding, block/file `static const`, composed 16-bit-safe `enum` ICEs, `tartarus gen table`, `t_const`, and linker-placed `extern volatile` MMIO structs at CP 12.15). Every future Tier 0 slice (v0.5.0 Zeus, v0.6.0 host rewrite, microkernel) inherits this bar from day one.
8. **Handhold harder: rule quality is the binding constraint** (Andrew, 2026-12-08). A mediocre agent should reach good code through the gates, never loop inside them. Tartarus already gives it located diagnostics, mechanical fixes, a `--only` repro, a locked contract it cannot weaken, a retry and amendment circuit breaker, and repeat-fingerprint detection. A gate that is wrong, noisy or stale turns that into a prison, because no code change can satisfy it. Every release therefore owes:
   - (a) **Every rule says what to do next:** a mechanical fix, or a concrete hint plus a minimal example, never a bare "fail".
   - (b) **Noise-aware verdicts:** every timing or ratio gate uses an A/A band or confidence interval, like the zero-penalty gate, and the verdict separates "slower" from "the reference moved".
   - (c) **Healthy gates:** the full suite (unit, E2E, every negative fixture) runs often enough that a stale fixture or gate never reaches an agent.
   - (d) **Small failure surfaces:** small slices and one rule per checkpoint, so each failure is narrow enough for a mediocre agent to understand.
   - (e) **Escalation is a product:** when the circuit breaker trips, the report hands the human a ready decision (what failed, why no code change can fix it, the options).
   - (f) **Mechanical precision over inference** (raised by Andrew, 2026-12-08; a proposal, not locked; memo `docs/research/ladder-descent-and-mechanical-precision.md`). Upgrading every slice to a new release, or one rung down the ladder, is done by deterministic AST codemods with golden fixtures, a fixed-point proof and parity/bench evidence. Inference is spent only on the named Class B residue. Micro-benchmarks run on the spot for changed hot symbols, beside behaviour tests.
   - (g) **The ultimate test is a mediocre agent writing C rapidly** (Andrew, 2026-12-09; proposed for the v0.4.1 grill-me, not locked). If the frontier agent building Tartarus struggles to produce passing C, a DeepSeek-class agent will struggle more, so frontier friction is the leading signal and is logged in every STATE "Found during" section. Axiom 8(a) covers rules; it must also cover everything an agent meets before a rule fires: the red-phase stub-lock procedure, the pinned image's header vintage, an environment-gated suite that skips instead of failing, a silently empty test selection, and lock-time rule misfires that spend amendments. Each either works unattended (`tartarus new`, an L1 preview before the lock) or says the next action in its own error text, with a fixture asserting that text. Measured by a write-loop benchmark (below), not asserted.
   Tier -1 (assembly) inherits this bar.
9. **A Tier 0 byte is at least 8 bits** (Andrew, 2026-12-10). Tier 0 promises to work wherever `CHAR_BIT >= 8`, not only where it is exactly 8: byte values are masked (`& 0xFFU`) wherever an 8-bit wrap is meant, and no code assumes `sizeof` values that only hold for 8-bit bytes. Enforcement (an audit of every core slice, a byte-width lint rule, and a CBMC or lane check with a 16-bit `char`) is v0.4.1 grill-me work; until it lands, this is the promise, not yet a gate. **Byte widths supported (Andrew, 2026-12-10):** `CHAR_BIT` 8, 16 (TI C2000) and 32 (ADI SHARC); 24 and 9 are left out. Whether the Tier 0 integer types are exact-width or minimum-width is open, and the grill-me decides it before any 16- or 32-bit-byte work (`docs/v0.4.1/grill_me_questions.md`).
10. **Own the compiler too, and keep two target domains apart** (Andrew, 2026-12-10). On a long enough timeframe Tartarus owns its C89 compiler as well as its libc, and both are portable to every place C89 exists today. The targets the verification gates run on (lanes: emulators and simulators we can run in CI) and the targets the libc and compiler reach are two different domains: reach is not limited to what can be emulated, and a lane is never required before a reach target is supported. The compiler builds on the Tartarus-owned front end that replaces libclang (v0.6.0) and comes after the C mastery gate, like `tplibc`. 16-bit-byte parts such as TI's C2000 are reach targets first; their verification path is chosen separately (research `~/Work/.research/arch-lanes/07-mcu-16bit-pointer-lanes.md`, "C2000 brainstorm"). **Proprietary toolchains are a liability** (Andrew, 2026-12-10): MSVC (the opt-in Windows SDK / clang-cl lane) and the planned TI compiler (`cl2000`) are foreign proprietary dependencies, and each is eventually replaced by a clean-roomed Tartarus equivalent. That needs mastery of both C and assembly, so it comes after the C mastery gate and Tier -1 (assembly), on an extreme timeframe; until then they stay opt-in (compile-only where possible) and are listed in `docs/foreign-deps.json` with a replace-by target.

## After v0.4.0 ships: the order of work

1. **v0.4.0 is tagged** (CP 14.11 and the M14 close in `docs/v0.4.0/checkpoints/M14.md`). Until then v0.4.0 stays the course (Andrew, 2026-12-08): ideas and findings go into the release drafts and the question list, never into v0.4.0 cards. The one exception is a missing foundation that would otherwise have to be undone later; it is fixed at once, after asking Andrew (CP 7.13a is the precedent, 2026-12-10).
2. **The v0.4.1 grill-me: one big question-and-answer session with Andrew** (Andrew, 2026-12-08). It was planned for after the v0.4.0 release; Andrew called it early on 2026-12-10, so it is held while v0.4.0 is still being built, and a short follow-up pass at the M14 close asks only what v0.4.0's remaining checkpoints have added. No v0.4.1 work starts before v0.4.0 is tagged. It decides v0.4.1's scope, and the questions about later releases that v0.4.1 work depends on. The question list, its inputs, and how the session is prepared and held: `docs/v0.4.1/grill_me_questions.md`. Every answer is logged in `docs/v0.4.1/grill_me_questions_decisions.md` as it is given.
3. **The v0.4.1 plan pack** is written from the locked answers, in the same shape as v0.4.0's (`plan.md`, `STATE.md`, `RESUME.md`, `checkpoints/`), with its own review page. Andrew signs it off before the first checkpoint starts. Milestone branches are named `0.4.1-m<N>`.
4. **v0.4.1 is built and released.**
5. **Each later release repeats steps 2 to 4 from its own draft:** v0.5.0, v0.5.1, v0.6.0, v0.6.1, v0.7.0, v0.7.1, then v0.8.0 and v1.0 ("Post-v0.6.0 direction" below). A release's grill-me can change anything this roadmap says about it.
6. **Behind the C mastery gate** (below): Tier -1 (assembly), the owned libc and the owned compiler. **After those:** Ambrosia and OlympOS ("Later or undecided").

When each release may start, as the drafts state it today (proposed unless a date is given):

| Release | Starts when | Source |
| :- | :- | :- |
| v0.4.1 | v0.4.0 is tagged, the grill-me and its follow-up pass are held and the plan pack is signed off | Andrew, 2026-12-05 and 2026-12-08 |
| v0.5.0 | v0.4.1 is released, so its baselines exist (`docs/bench/l5-baseline.json`, the agent benchmark numbers); v0.5.0's own grill-me is held | `docs/v0.4.1/draft.md`, `docs/v0.5.0/draft.md` |
| v0.5.1 | v0.5.0 is released | Andrew, 2026-12-06 |
| v0.6.0 | v0.5.1 is released: re-verify of an unchanged slice under 60 s, the dual-run harness green on the pilot packages, Zeus measured on one full package | `docs/v0.5.1/draft.md`, exit criteria |
| v0.6.1 | v0.6.0 is released: no Go code is left and the bootstrap fixed point holds | `docs/v0.6.0/draft.md`, exit criteria |
| v0.7.0 | v0.6.1 is released | `docs/v0.7.0/draft.md`, entry condition |
| v0.7.1 | v0.7.0 is released | the release pattern below |
| Tier -1, `tplibc`, the owned compiler | the C mastery gate has held for two consecutive releases | Andrew, 2026-12-08; the criteria are proposed |
| Ambrosia, OlympOS | C and assembly are mastered and the compiler and libc are owned | Andrew, 2026-12-10 |

## Release drafts and the RSI loop (2026-12-08)

The overarching goal of every release is **recursive self-improvement (RSI)**: each release makes Tartarus better at making itself, and the agents using it, better. Rough drafts, which are not locked and feed each release's grill-me:
- `docs/v0.4.1/draft.md`: trustworthy gates and the first RSI baseline.
- `docs/v0.5.0/draft.md`: the upgrade path, then a Tartarus-owned proof engine.
- `docs/v0.5.1/draft.md`: a fast rewrite loop and an exact Go→C89 oracle.
- `docs/v0.6.0/draft.md`: Tartarus becomes Tier 0, with a bootstrap fixed point.
- `docs/v0.6.1/draft.md`: hardened self-hosting and an automated scoreboard.
- `docs/v0.7.0/draft.md`: Crucible, as-deployed verification on Tartarus first.

The drafts hold the candidate items. The decisions they need from Andrew are collected in one place, `docs/v0.4.1/grill_me_questions.md`, which is the list the session uses.

**Release pattern** (Andrew, 2026-12-08): every X.Y.0 is followed by an X.Y.1 that hardens and measures it (v0.4.1, v0.5.1, v0.6.1, v0.7.1, …).

### RSI scoreboard (proposed)

Every release candidate reports these rows against the previous release. From v0.6.1 the scoreboard is generated automatically, and a regressed row blocks the release unless Andrew accepts it with a recorded reason.

| Row | Measures |
| :- | :- |
| Handholding | TartarusBench with a pinned mediocre agent: pass rate, retries per task, loops (repeat-fingerprint streaks), circuit-breaker trips, and escalations that hand the human a ready decision |
| Rule guidance | Share of rule ids with a mechanical fix, or a hint plus a minimal example (target 100%) |
| Gate health | Full suite green at release; flake rate; fixtures failing since an earlier release (target 0) |
| Self-hosting | Share of Tartarus's own code that is Tier 0 (100% from v0.6.0); bootstrap fixed point; self-upgrade drill |
| Verification cost | Full and incremental verify wall time; CBMC time per core |
| Performance | Core ratios against their baselines with noise bands; host speed against the previous release |
| Upgrade | Tier 0 slices upgraded mechanically N → N+1 with no hand edits |
| Footprint | Foreign-dependency ledger entries and image bytes (shrink-only) |

### C mastery before the unknown (Andrew, 2026-12-08)

Owning our own libc is an extreme goal, and assembly is the unknown. Tartarus first becomes a master of recursive self-improvement in bare C. **Tier -1 (assembly) and the `tplibc`/`tglibc` libraries start only after a "C mastery" gate holds.** Proposed criteria, all to be locked in a grill-me, holding for two consecutive releases:
1. The self-hosted bootstrap fixed point and the self-upgrade drill are green.
2. No scoreboard row regresses, and the handholding row improves.
3. The mediocre agent's TartarusBench pass rate meets a set target, with a near-zero loop rate, and every escalation is a ready decision.
4. No gate defect or stale fixture reaches an agent.
5. The Crucible gates (v0.7.0) are green on Tartarus's own release.

Two things about these criteria are open and are on the question list: criterion 5 makes the gate wait for v0.7.0 and then for two more releases, and v0.7.0's draft only "assesses and reports" the criteria.

The libc architecture recorded on 2026-12-07 (`tplibc-core`, `tplibc-hosted`, `tglibc`; no combined libc) and the Tier -1 design below stay valid; only their schedule moves behind this gate. They are no longer v0.7.0–v0.8.0 work.

## v0.4.1 — cleanup release

- **A cleanup release between v0.4.0 and v0.5.0** (Andrew, 2026-12-05). Scope is yet to be decided; it gets its own plan and review page before work starts. The scope is decided in the grill-me ("After v0.4.0 ships", step 2; called early by Andrew on 2026-12-10); the candidates below and in `docs/v0.4.1/draft.md` are its inputs.
- Candidates from the architecture lane plan (2026-12-09, below): the lane-tier rule (`tier: inner|full`; `check --fast` and the profiles use inner lanes only) and, if the M6-close spike costs about one checkpoint, `L2-x86-bare32` at full tier. The lemma rung for multiplies is in `docs/v0.4.1/draft.md`.
- Candidates from CP 4.0b (2026-12-06): `L5-cbmc` reports carry the failing property and line (today only `VERIFICATION FAILED`); `FileSHA256` gets a path guard and `docs/cleanroom.md` documents that the spec-hash pin is checked on the host only; `t_wrap_add_u32` moves to the form GCC folds to one `add` at -O2 and -O3 (`s = a; if (b > MAX - a) { s -= (MAX - b) + 1; } else { s += b; }`; the current `(b - rem) - 1` form left branches in `t_sha256`, about 2x slower); the generated `docs/impl/l2-dos16.md` states the lane's 15 s budget.
- Candidates from CP 5.10 (2026-12-08, axiom 8 "handhold harder"), all gate defects a weak agent could only loop on:
  - (1) **Noise band for the head-to-heads.** *Rule adopted in CP 5.10 (Andrew, 2026-12-08):* every cell ≥ 1.00× in two pinned runs, and no cell below the previous kernel, measured in the same session, by more than the A/A spread of the two runs. Remaining for v0.4.1: script it into both head-to-head scripts (pre-kernel build, two runs, verdict) instead of the hand procedure in the CP 5.10 done-log row.
  - (2) ~~`L4-asm-check` follows the L2 16→32 fallback.~~ Fixed in CP 5.10: the dos16 compile error that triggers the CP 2.10a fallback is skipped when dos32 is selected, and the dos32 lane inspects the code.
  - (3) **Fixture `33_size_budget` re-tuned automatically.** Its budget (measured − 1) went stale when CP 5.7/5.8 grew the LEON3 runtime; CP 5.10 reset it by hand to 12,695. Derive it from a measured run instead of a hand-set constant.
  - (4) **Full E2E bounded at 60 minutes in `make test-e2e`.** Go's 10-minute default kills the suite midway. *Done early:* `-timeout 55m` merged to `main` by the M5 hotfix (PR #13, 8014447, 2026-12-08); what stays open is sharding and job-scoped cleanup (proposals below).
  - (5) **The full suite runs at every milestone close, not only at the gate**, so pre-existing failures surface early.
  - (6) **Bench and head-to-head scripts take the image from one place.** The pinned image lacks `opencode`; the JSON script needs the archived spec path.
  - (7) **Card Verify regexes are tested against the live tree when a card is written.** CP 5.10's "no id in source" regex matched about 60 ordinary calls.
- Candidates from the ladder-descent and mechanical-precision memo (2026-12-08, proposed, `docs/research/ladder-descent-and-mechanical-precision.md` §7), tools and docs only: one scripted bench-verdict tool, which grows candidate (1) into the descent compass and the on-the-spot tier's verdict; budgets and baselines derived from measured runs, extending candidate (3) to the `docs/bench/*.json` baselines; a "what sits on each rung" table beside the ladder in `docs/manifest.md`.
- Candidates from the agent-handholding audit (2026-12-09, proposed, not locked; private research `agent-handholding/01-plan-audit.md`, CP 6.8 findings in `docs/v0.4.0/STATE.md`). The plans carry axiom 8 for gate truth and rule-hint presence, but not for the write -> lock -> verify -> export loop, and TartarusBench measures bug detection, not slice authoring. P0 for v0.4.1: (1) **write-loop benchmark**: a fixed set of about 8 slice-authoring tasks (scaffold, lock, implement, fix, export) run by a pinned DeepSeek-class model, reporting tasks passed within N retries, gate failures, amendments spent and clean exports per task; reported in v0.4.1, a blocking scoreboard row from v0.5.0; (2) **first-hour errors state the next action** (red-phase stub lock, stale image, e2e skip), golden-text fixtures; (3) **`tartarus new`** writes manifest, header, stub, failing tests and stamps and performs a correct first lock with zero amendments; (4) **L1 preview before the lock**, so assert-density, API-prefix and line-length misfires never cost an amendment. P1/P2: an idiom cookbook generated from rule examples; a hint-actionability test (bad/good fixture pair per rule); image/header skew as a named error; a suite that runs nothing fails; a vacuity gate (never-reached obligations are `not_checked`); lint the export; amendment rollback that refunds a failed attempt.
- Candidates from SQLite design triage (2026-12-06, doc and process hooks; kept light by choice, not by a rule against gates): (1) extend Team A+ pre-spec probe hygiene so oracle assertions and negative fixtures originate from Team A rather than solely from Team B post-implementation (guarding `v0.5.0` Zeus against tautological agent tests); (2) add a lean ~20-item manual human release checklist (`docs/release-checklist.md`) ahead of `v0.4.1`/`v0.5.0`/`v0.6.0`.

## v0.5.0 — "Rubicon": Zeus

- **First, before Zeus ingestion: a repeatable Tier 0 upgrade path** (Andrew, 2026-12-05). Every release step (0.5.0 → 0.5.1 → 0.6.0 → …) brings every Tier 0 slice in the project, and from v0.6.0 Tartarus itself, up to exactly the new release's standard through chained N → N+1 migrations, with a release-blocking upgrade dogfood: the recursive self-improvement rule (5) made mechanical. Preliminary plan and grill-me questions: `docs/v0.5.0/tier0-upgrade-path.md`.
- **Codemods on the upgrade path, on both axes** (proposed, 2026-12-08, `docs/research/ladder-descent-and-mechanical-precision.md` §6–7):
  - each Class A migration entry becomes an AST codemod record (match, rewrite, before/after fixture, fixed-point and parity proof);
  - the same registry keyed by rung pair drives the ladder descent;
  - `migrate` lands one rung per step (a skip needs a recorded reason) and reports a bench-compass row beside `portable_ratio`;
  - the `--extract` re-parent leaves the C++ slice's tier ratchet untouched;
  - `tartarus bench` generates per-symbol harnesses from `@tartarus-hot`.
- **Ingest Zeus** (internal findings, 2026-12-05): Zeus's design (abstracts, `setup`, `.clump`, propagation) is built as Tartarus's own, carrying no reference code, in Tier 0 C89 slices behind a Tartarus-owned front end; the reference's 160 test cases are behavioural reference data only (Andrew, 2026-12-05). The features the reference never finished get built by us. No existing parser is extended; there is no `tartarus-zeus` binary built from reference sources. The reference is near-abandonware and parses only a C89 subset: internal findings (2026-12-05). The v0.4.0 M14 readiness check is the starting point.
- **Zeus plan of attack** (2026-12-08, proposed): stages Z1–Z6, the reference's unfinished features and what Zeus does about each, the loop and recursion rules, the abstract carrier, the cost ladder and honest speed estimates live in `docs/v0.5.0/draft.md` "Zeus plan of attack"; v0.4.1 prepares it (baseline ledger, `settled_by`, claim schema), v0.5.1 caches it per function and ports abstracts-first, and v0.6.0 makes it verify the host.
- **Zeus is a core Tartarus feature, not a Tier 0 feature** (Andrew, 2026-12-08). "Built in Tier 0 C89 slices" above describes Zeus's own implementation, not its scope: Tartarus is the front door for all C, so Zeus verifies every C that comes in: Tiers 0–3 and adopted brownfield code, unbounded loops included, and recursion where it can occur (Q22 bans it in Tiers 0–3, so only adopted code has it). Zeus completes the reference's core idea (per-function safety abstracts, discharge-or-restate propagation, p = 1 per function) and goes past it by checking `setup` preconditions rather than assuming them.
- **Zeus for C++** (2026-12-05): kept, not dropped (internal findings, 2026-12-05). C++ gets Zeus-style verification through `t_lower` lowering into the new front end; the v0.4.0 C++ tiers (`cxx17/20/23_strict`, `gnu++17/20/23_linux`) are its groundwork.
- **Zeus for every C user** (2026-12-05): also kept (internal findings, 2026-12-05). C99–C23, GNU C and kernel C reach Zeus-style verification through `t_lower` and the Tartarus-owned front end, since the reference parser is not extended.
- **Zeus and CBMC** (2026-12-05): make CBMC lighter and less costly. Direction (internal findings, 2026-12-05): Zeus-style abstracts are projected to CBMC contracts, so a callee is proved once and its calls are replaced by the contract. Still to research:
  - Should Zeus take over checks CBMC does today?
  - Should Zeus fill CBMC's gaps when a check times out, crashes or can't model a construct?
  - Known CBMC 6.6 gaps (probed 2026-12-05): STL containers crash the frontend; C++ only up to `--cpp11`; GNU range designators are mis-modelled into false failures. The pre-screen list for these was deferred here from CP 4.6c (U11).
- The Zeus engine as an accepted prover for `t_hot_assert` removal (non-axiomatic proofs only, Q13) — it must first gain `while`/`do` and sound `*`/`/`/`%`, which the reference lacks (internal findings, 2026-12-05).
- The `t_json` CBMC proof needs `TARTARUS_FORMAL_TIMEOUT=120` today; Andrew's low-priority call stands, but Zeus ingestion will not shrink this proof soon (internal findings, 2026-12-05): only abstract-to-contract projection can, so the timeout stays as is.
- Cppcheck replace target is v0.5.0 in the ledger. Andrew also marked Cppcheck a fork/ingestion candidate "in the distant future".
- Verified C preprocessor `t_cpp`: v0.5.0 or v0.6.0 candidate (Q24).

## v0.5.1 — Go host retirement preparation

- Dedicated prep release between v0.5.0 (Zeus) and v0.6.0 (Ascension) making final preparations to eliminate all Go host code (`cmd/`, `internal/`), so Tartarus collapses cleanly into pure Tier 0 C89 in v0.6.0 (Andrew, 2026-12-06).
- **High-value iteration speed & latency improvements (Andrew, 2026-12-06):** because v0.6.0 converts a large volume of Go host code into verified Tier 0 C89, v0.5.1 must invest aggressively in making the build/verify/rewrite loop dramatically faster — whatever it takes (cutting end-to-end latency, container/image rebuild overhead, gate parallelism, incremental/cached runs, and fast inner-loop feedback) so turning Go code into Tier 0 C89 runs at high velocity.
- **Test stratification & content-digest verdict caching (SQLite lesson 4, 2026-12-06):** declare verification profiles (`verify --profile t0..t4` driven from the tier matrix) plus content-digest-keyed gate verdict caches (`slice + deps + toolchain + image`) so the `v0.6.0` Go→C89 rewrite runs fast and the cache format carries straight into the pure-C89 host.
- **Lane tiers in the profiles** (architecture lane plan, 2026-12-09): the inner profile walks inner-tier lanes only and the verdict key never includes a full-tier lane, so new lanes cannot push re-verify past 60 s; per-lane latency, including DOS boot versus work, is measured here and decides which lanes may be promoted.
- **On-the-spot micro-benchmarks** (proposed, 2026-12-08, `docs/research/ladder-descent-and-mechanical-precision.md` §5):
  - bench and per-rung verdicts join the content-digest cache, so changed hot symbols are timed in seconds (one lane, interleaved pairs, ratio against a per-symbol baseline) and unchanged code is a cache hit;
  - the full A/A band and baseline rewrite stay at milestone close;
  - the dual-run harness reports per-kernel banded ratios for the port.

## v0.6.0 — "Ascension": proof by building, and Tartarus becomes Tier 0

- **Delete the Go host code (`cmd/`, `internal/`) and rewrite Tartarus itself as true Tier 0 C89** (Andrew, 2026-12-04; confirmed for v0.6.0 on 2026-12-05). The retirement no longer waits on a Zeus-derived front end (internal findings, 2026-12-05): the Tartarus-owned front end is the libclang replacement. The 2026-12-04 note allowed "v0.6.0 or the release after". When that release is planned, the ledger gains a `go-toolchain` replace target. This is the recursive self-improvement path: the tool that enforces Tier 0 is itself Tier 0.
- **The host rewrite is the ladder descent's worked example** (proposed, 2026-12-08, `docs/research/ladder-descent-and-mechanical-precision.md` §7):
  - compass, diff-exec and codemod-hit-rate rows for each ported package;
  - codemods move onto the Tartarus-owned front end so none of them are throwaway Go.
- Replace libclang in `tartarus-lint` with the **Tartarus-owned front end** (ledger target stays v0.6.0, Q26); it is Tartarus's own front end, not an extension of the reference parser (internal findings, 2026-12-05).
- Build and verify a microkernel proof of concept from the v0.4.0 building blocks plus the Zeus engine (mission release arc; internal findings, 2026-12-05).
- Weak-memory proofs, proposed direction (internal findings, 2026-12-05; needs Andrew's confirmation): GenMC stays dropped (Q26), and the lanes would be DRF-SC plus `t_threads` confinement plus CBMC `goto-instrument --mm` and litmus lanes; herd7 is used only by explicit oracle decision. The mission arc's GenMC sentence is superseded here, not silently rewritten.

## Research directions for the Zeus implementation

Verdicts on the four 2026-12-05 ideas (abstracts→CBMC contracts, `t_lower`, C++ boundary models, weak memory designed out), the capability table and the novel ideas live in internal findings (2026-12-05) §7–§10. They are proposals until a v0.5.0 grill-me locks them.

## Post-v0.6.0 direction (SQLite lessons, 2026-12-06)

Held off intentionally until after `v0.6.0` Go retirement so new gates are written once in Tier 0 C89 (never as throwaway Go) and land after `v0.5.0` Zeus and `v0.5.1` verdict caching. This is a pragmatic schedule, not a ban (Andrew, 2026-12-08): a gate that earns its Go cost, or is a goal in its own right (the freestanding 16-bit real-mode lane, for one), may land earlier:

- **v0.6.x:** generalized N-th-failure fault sweeps (`L4-faultsweep` across `t_spill`/`t_arena`/`t_os`/`t_threads` over a shared fault-plan schema) and a dedicated `L0-reproducible` attestation gate building on CP 4.13.
- **v0.7.0 ("Crucible" — as-deployed verification):** (1) proof-backed defensive-site classification keyed by hidden `T_ASSERT`/`T_HOT_ASSERT` site IDs (no macros, zero deviations; strict prerequisite for MC/DC floors); (2) as-deployed amalgamation MC/DC (`L4-mcdc` + `L0-export-parity`); (3) spill/VFS crash-consistency snapshot testing (`L4-crash` + secret-page-never-in-snapshot invariant); (4) compiler/optimization binary equivalence (`L4-objequiv` over `{gcc, clang} × {O0, O2, O3, Os, lto}`).
- **v0.8.0 ("Firewall" — agent-era trust):** test provenance (`L0-test-provenance`), tautological-test detection (`T-L4-TAUTOLOGY`), independent-spec-oracle requirement for agent behavior changes, mandatory negative fixture via `repro`, and `review --adjudicate` for axiom/lock/catalogue changes.
- **v1.0:** structured JSON-attested human release checklist (~120–200 items with a meta-check rejecting no-op `auto` items) and running Tartarus's own pure-C89 corpus through the full pipeline.
- **Descent and bench gates, held until after Go retirement** (proposed, 2026-12-08, `docs/research/ladder-descent-and-mechanical-precision.md` §7):
  - a shrink-only ladder-position ratchet (the rung last landed), written once in Tier 0 C89;
  - a blocking on-the-spot bench gate;
  - v0.7.0 Crucible reusing the per-symbol bench lane for as-deployed runs;
  - v0.8.0 "Firewall" hosting the clean-room descent's "spec from behaviour, never ported" check.

## Research inputs, proposed and not scheduled (Andrew, 2026-12-08)

Recorded for the next plan revision. Each item is a proposal until a grill-me locks it, and none is scheduled inside v0.4.0.

### Real-mode debugging and a bare 16-bit lane

QEMU's gdbstub misreports x86 real mode: it reports the guest as `i386` and sends offsets where GDB expects linear addresses. A community patch (Theldus gist, QEMU 8.2) only partly fixes this, and its text contains inaccuracies. **Direction:** never depend on a patched QEMU. Use an own real-mode fault handler that prints CS:IP, plus the Watcom map, as LEON3 already does. Study a bare 16-bit freestanding lane (no FreeDOS) beside the DOS lane. Design memo: `docs/research/bare-16bit-lane.md`. It recommends `L2-x86-bare` for `env=freestanding`, keeps `L2-dos` as the hosted lane, and proposes five cards B1–B5. Its biggest risk is that the CP 2.10a 16→32 fallback has no bare equivalent. Full gist findings and the list of inaccuracies: `docs/v0.4.0/STATE.md`, Notes for later.

### Tier -1: assembly (Andrew, 2026-12-08)

**Axiom:** assembly is **Tier -1**, one rung below Tier 0. Tier 0 stays C89 by design. The isolated `.S` files inside Tier 0 today (runtime thunks, cycle counters, SIMD kernels per D10) remain Tier 0 mechanisms; Tier -1 is a tier whose product *is* assembly. Future plans only: it starts after the "C mastery" gate above, never before.

**Vision: the same handholding, one rung down (Andrew, 2026-12-08, speculative).** Tartarus's mission is handholding agents into excellent C. Agents need the same handholding to write excellent assembly. The bootstrap repeats one level down:
- Today Go (the host) builds the tooling that verifies C.
- From v0.6.0, Tier 0 C89 replaces Go as the host.
- Later, Tier 0 C89 tooling builds and verifies Tier -1 assembly.

That means Tier 0 C89 programs serve as the assembly lint, the generators (`tartarus gen`), the equivalence checker against the twin, and the benchmark and size gates. They give an agent writing assembly the same contract, gates, diagnostics, fixes and circuit breaker that an agent writing C gets today. Each rung is written in the verified language of the rung above it.

**Builds on the locked libc direction (2026-12-07).** There are three separate libraries: `tplibc-core` (Tier 0), `tplibc-hosted` and `tglibc` (Tier 3). The assembly horizon was already set: first a verification harness (CBMC-proved C reference, an ABI lint, equivalence checks), then correct-by-construction `.S` generated by `tartarus gen`. Tier -1 is where that horizon lands. A "zero-C libc" becomes Tier -1 lane implementations of `tplibc-core` functions, each with its `tplibc-core` C89 function as twin. It is never a fourth library that mixes tiers.

**Input: the "zero-C, maximum-assembly libc" brief (external DeepSeek chat).** It proposes shipping code as per-architecture assembly with no C. Algorithms would come from formal specs extracted to assembly, assembler-macro DSLs, build-time generators and `.rodata` dispatch tables; its examples are SPARC and CHERI. Read as a Tier -1 design, it is a useful starting point. Its strategies, mapped onto Tartarus:

1. **Shared specification, per-lane assembly → the Tier 0 twin is the spec.** Every Tier -1 slice has a Tier 0 C89 twin with the same header and contract. The twin is already proven (CBMC now, Zeus from v0.5.0) and serves as the behavioural oracle: diff-exec on every lane, plus binary-level equivalence once `L4-objequiv` exists (v0.7.0). This replaces the brief's Lean 4 extraction without adding a foreign tool. Lean 4 or another proof assistant goes through the shrink-only foreign-dependency ledger like anything else; propose it only if twin-equivalence proves too weak. "Reference and target twins, automatic" below generalises this twin relation to lane-targeted C.
2. **Per-architecture specialization is inherent, and optional per lane.** A Tier -1 slice declares the lanes it implements. Every other lane links the Tier 0 twin, so about eight lanes never means eight mandatory copies.
3. **Build-time generation (strong fit).** Tables (size classes, dispatch indices, coefficients, reciprocal-multiply constants) and repetitive assembly come from `tartarus gen` generators, which are Tier 0 C89 programs. The generator is verified, the output is pinned (`generated[]` and the lock), and only the output ships.
4. **Table-driven dispatch (fit).** Tables hold indices and constants, never pointers, which also keeps CHERI tags out of them.
5. **Assembler macros (open question for a Tier -1 grill-me).** Q43 bans function-like macros in Tier 0 C; whether Tier -1 bans `.macro`/`.rept`/`.irp` too is undecided. The default that matches Q43's spirit: no assembler macros in shipped source, and repetition expanded by a generator (item 3) instead, so what is reviewed is what is assembled.
6. **Capability and alignment safety per lane.** SPARC: an alignment-trap lane already exists (fixture `18_sparc_unaligned`). CHERI: a candidate new lane (CHERI-RISC-V or Morello under QEMU, measured against the image budget) where tag preservation is a gate.

**Corrections to the brief (do not carry these into Tartarus docs):**
- (a) CHERI's ordinary capability load is `CLC`. `CLLC` is load-linked (atomic) and is wrong for memcpy. "CHERI" is also several ISAs, not one.
- (b) "No hardware divide on SPARC" is false for SPARC V8 (`udiv`/`sdiv`), which LEON3 and Tartarus's `-mcpu=v8` lane use.
- (c) SPARC `ld`/`st` are 4-byte word accesses; 8-byte copies use `ldd`/`std`, which need 8-byte alignment and an even register pair.
- (d) Compiling every literal `printf` format at build time means rewriting the caller's code. That is a compiler pass over user code, not a libc feature.
- (e) The share table does not add up: 55–65 + 15–20 + 10–15 + 5–10 = 85–110%, against the stated "~90% asm + ~10% data".
- (f) The NoCompiler precedent and "capability preservation is a theorem" are unverified claims.
- (g) "Maximum performance" does not follow from writing everything in assembly; the companion brief below shows why.

### Performance ceiling of maximum assembly (external DeepSeek chat)

Claims: function-level gains of 2–3× for strlen/memchr and small memmove, +26–80% for large memcpy/memcmp, and up to 70% on tiny sorts. Application-level gain is about 2–8% when those functions are 10–20% of runtime, and near zero for I/O-, syscall- or algorithm-bound code. Out-of-line assembly regresses the small-size calls that dominate real traffic, because the compiler can no longer inline them. Most of the gain comes from shipping several implementations and picking one at runtime. Source attributions (ClickHouse/AOR, Trusted Firmware-A, AlphaDev, glibc maintainers) are second-hand and unverified. **Inaccuracies:** its Amdahl examples are miscomputed. Memcpy at 10% of runtime and 1.3× faster gives about 2.4%, not ~2.9%. Strlen at 3% and 2.9× gives about 2.0%, not ~1.8%. Its own inputs (f = 10–20%, S = 1.26–3×) span about 2–15%, not 2–8%. **Consequence: these become the Tier -1 admission rules.**
1. **Zero penalty against the twin.** A Tier -1 lane implementation ships only where it reaches ≥ 1.00× against its Tier 0 twin on that lane, measured with the M5 bench harness. Otherwise the lane links the twin.
2. **Small sizes are measured.** The benchmark sweeps sizes, including the 0–320 B range where out-of-line assembly loses to compiler-inlined C, so a big-buffer win cannot hide a small-call regression.
3. **Amdahl justification.** A Tier -1 proposal states the function's measured share of a real workload and the expected whole-program gain.
4. **Per-lane selection at build or link time.** Variants are chosen by manifest lane selection and generated thunks, never with GNU `ifunc`. Runtime CPU dispatch, if ever wanted, is itself a Tier -1 component with its own twin.
5. **Count instructions first.** CP 5.7–5.10 showed portable C89 beating the reference C by 1.05–1.23× (`t_sha256`) and 1.01–8× (`t_json`). Tier -1 is for what remains after that.

### Reference and target twins, automatic (Andrew, 2026-12-08)

Every function may have a **reference** implementation and optional **target** implementations. The reference is Tier 0 C89, zero UB, total over all inputs, with no hardware assumption: it is the spec. A target belongs to one lane, may rely on that lane's recorded implementation-defined facts (`docs/impl/profile.json`) but never on UB, and must produce identical observable results. This generalises the Tier -1 twin rule above to lane-targeted C as well as assembly: `tplibc-core` holds the references, and a lane that ships no target links the reference. Bad hardware never weakens the spec.

**Selection is per lane, through the registry, never a branch inside a body.** One file per implementation, chosen by the lane registry; CP 6.5 is the first instance (`t_u64_pair.c` or the native LP64 backend), so there is no `#ifdef` and no runtime lane test.

**Equivalence is proved mechanically, and admission needs a bench win:**
1. a generated harness feeds both implementations the same `t_nondet_*` inputs under `t_assume` and asserts equal outputs under CBMC (the CP 6.1 helpers);
2. diff-exec compares the two on every lane that can run both;
3. a target ships only at ≥ 1.00× against its reference on that lane; otherwise the lane links the reference.

**Friendly and ideally automatic** (Andrew). Tartarus generates the equivalence harness, records which lane takes which implementation and falls back to the reference without user work. This is part of the ecosystem moat, not a per-project chore.

**Limits to plan for:**
- CBMC equivalence holds within unwind bounds, so every proof states its bound, and multiplier-heavy equivalence does not fit the formal budget (CP 6.4 found the limit near 4 symbolic bits per operand; v0.4.1 re-measures it). Twin equivalence therefore goes down the cost ladder: same-structure references, lemmas proven once, and projected contracts (v0.5.0), with any full-width residue a row in the declared-gap ledger. Whether full-width equivalence is a goal at all is a grill-me question.
- Timing, stack and size are deliberately not behaviour: a target can be behaviourally equal and still be rejected by the bench rule.
- Symbolic inputs for opaque types need a convention: `include/tartarus_cprover.h` cannot name a slice's struct, so a `t_u64` input is built from two `t_nondet_u32` today.
- An A/B comparison is more than diff-exec does today (it holds every lane to one frozen `T_DIFF:` trace), so a second implementation needs a new comparison mode.

## Later or undecided

- MISRA C++:2023 (TC1:2026) covers C++17 only. Buying it would allow a claim only for `cxx17_strict` and would need a new checker, so it's not planned and could be revisited after Zeus-for-C++ (2026-12-05).
- Distro packaging: a v0.4.0 stretch goal.
- **A freestanding 16-bit real-mode lane** (Andrew, 2026-12-08; design in `docs/research/bare-16bit-lane.md`): the program boots and runs on the bare CPU in real mode with no OS services, with Tartarus's own real-mode fault handler printing CS:IP plus the map, and no patched emulator. Today's DOS lane stays as the hosted 16-bit lane. A distant goal:
  - **Gated on iteration speed, measured** (the measurement is owned by the exit criteria of `docs/v0.5.1/draft.md`; every other mention of "60 s re-verify" refers to it)**:** it starts only once incremental re-verify of an unchanged slice is under 60 s on the v0.5.1 reference measurement (`core/t_json`, x86_64, warm cache, CPUs 14–15, pinned image digest) and a full `check` of the runtime slices (`core/t_rtmath`, plus `core/t_wire` and `core/t_bits` if the v0.4.1 split lands) over every lane fits a wall-time budget set in the grill-me. A lane that owns its boot, crt0 and interrupt table is debugged by iteration, not by inspection.
  - **Whether it also waits for "C mastery" is open.** Its boot stub, crt0 and fault table are assembly. If they are port-kit files (lane plumbing, the `arch/leon3/crt0.S` precedent, recommended), only the iteration-speed gate applies. If they are Tier -1 slices, the lane also waits for the C mastery gate. The question is asked once, in "Architecture lane plan" below, and is on the question list. The lane is scheduled as `L2-x86-bare16` in wave 2 of that plan. The 16→32 fallback is kept by a ladder (Andrew, 2026-12-09): bare16 falls back to **bare32**, a 32-bit Multiboot ELF that stock `qemu-system-i386 -kernel` starts already in flat protected mode (no real-mode trampoline), with the same CP 2.10a rule; the DOS lanes stay for hosted programs. bare32 comes first; its proof-of-life spike ran at the v0.4.0 M6 close (2026-12-09; research, not a gate): a GCC Multiboot ELF boots under stock `qemu-system-i386 -kernel` and exits in 80 ms, against 2.2 to 2.5 s for a FreeDOS run; the Watcom ELF needs its load address set by hand (`docs/research/bare-16bit-lane.md` §6). Research: `~/Work/.research/fs16/`.

- **Freestanding lanes across architectures:** planned in "Architecture lane plan" below (2026-12-09).
- **Ambrosia and OlympOS** (Andrew, 2026-12-10; a confirmed direction on an extreme timeframe, nothing scheduled). Ambrosia is a programming language and OlympOS an operating system whose main language is Ambrosia. Both are built on Tartarus after it has mastered C and assembly and owns its compiler and libc (axiom 10). A small C test module, an operating-system proof of concept, first shows that Tartarus's C domain can do what they need. What feeds their design is the lessons that repeat across milestones and releases, distilled at each milestone close and revised when a later milestone overturns them; single checkpoint findings do not feed in one by one. Research notes are private.

## Architecture lane plan (Andrew asked 2026-12-09; speed first, not locked)

Research: `~/Work/.research/arch-lanes/` (families, MIPS, blindspots, placement) and `~/Work/.research/fs16/` (bare x86). Bias: rapid iteration before total perfection. A lane earns its place by a bug class no other lane exposes, and no lane may slow the edit loop (today `check --fast` runs Layer 1 only, so no lane is in it; the tier rule keeps it that way as profiles grow). **Open, and on the v0.4.1 question list because wave 1 depends on it:** whether a lane's crt0, trap table and linker script are port-kit `.S` files (the `arch/leon3/crt0.S` precedent, recommended: they are lane plumbing, not slice code) or Tier -1 slices behind the C mastery gate. Waves 1 and 2 assume the port-kit answer; if Tier -1 is chosen, every bare lane below moves behind the C mastery gate.

1. **Lane tiers first (v0.4.1).** Every lane gets `tier: inner|full` in the registry (`internal/lanes/lanes.go` `Lane`). `check --fast`, the v0.5.1 inner profile and the content-digest verdict keys use inner-tier lanes only; full-tier lanes run at milestone close, nightly and release. A new lane always lands full-tier, so adding lanes can never slow re-verify or invalidate cached verdicts; promotion to inner needs its measured per-lane latency (v0.5.1).
2. **Lanes are table rows, not code.** The LEON3 runner (`internal/gates/layer3.go`) generalises to one bare-metal runner fed by a row: QEMU machine, compiler and flags, crt0 and linker script, UART, exit mechanism, trap marker. The v0.6.0 port writes L2/L3 as that one table-driven runner, so after v0.6.0 a stock-QEMU lane costs a registry row, a crt0, a doctor probe and its lane record, about one checkpoint. Before v0.6.0 only already-decided lanes are written in Go (they would be written twice).
3. **Waves.**
   - **Wave 0, v0.4.0 (decided by Andrew, 2026-12-09, plus the M12 cards):** CP 6.12a runs every slice's tests on 32-bit DOS; the bare32 spike at the M6 close; M12's `L3-armv6m` (CP 12.19) and `L3-riscv64-virt` (CP 12.20). After M12, the `leon3-bare` lane (gate `L3-sparc-leon3`) is no longer the only freestanding lane.
   - **Wave 1, v0.4.1 (proposed for the v0.4.1 grill-me; Andrew decided only the spike):** the lane-tier rule, and, if the spike costs about one checkpoint, `L2-x86-bare32`: a 32-bit Multiboot ELF that stock `qemu-system-i386 -kernel` starts in flat protected mode (no real-mode trampoline), full tier. It would be the "goal in its own right" exception of the post-v0.6.0 gate rule above, as the escape hatch the bare 16-bit lane needs.
   - **Wave 2, v0.6.x (stock QEMU and packaged or Clang compilers, all full tier, on the table-driven runner):**
     - `L2-x86-bare16`, falling back to bare32 by the CP 2.10a rule (DOS lanes kept for hosted programs), after v0.5.1 measures the DOS boot-versus-work split and its 60 s re-verify holds.
     - `L3-riscv32-bare` (RV32I, `qemu-system-riscv32 -M virt`; RV32E only if the pinned QEMU emulates it, else compile-only): software multiply and divide, soft float, 16 registers on RV32E; adapts the CP 12.20 riscv64 crt0 to 32 bits.
     - `L3-aarch64be-bare` (`qemu-system-aarch64 -M virt`, Clang `aarch64_be`; a big-endian guest on `virt` is to be probed first): the cheapest fill of the empty big-endian 64-bit cell, with weak ordering and unsigned `char`. It reopens D12's "big-endian ARM lanes" fence (`docs/v0.4.0/plan.md`) for v0.6.x, to confirm in a grill-me.
     - `L3-avr` (`qemu-system-avr -M arduino-mega`, `gcc-avr`): 16-bit `int` and 16-bit pointers (dos16's pointers are 32-bit), `double` of 32 bits, constants in flash (Harvard). The strongest portability check for an owned libc, and cheap: mainline QEMU has an AVR target (check that the pinned image's package includes `qemu-system-avr`).
     - `L3-armv8m` (Cortex-M33, `qemu-system-arm -M mps2-an505`): TrustZone-M secure and non-secure states and an optional divider, the pair to `L3-armv6m`.
   - **Wave 3, after the C mastery gate (the same time `tplibc` may start, but not tied to it):** `L3-xtensa` (mainline `-M lx60`: register windows and flash-versus-RAM code placement; no packaged cross GCC, so a toolchain build and a ledger entry; the ESP32 machine itself needs a forked QEMU, so not that); eBPF (Clang `bpfel`/`bpfeb`: no floating point, 512-byte stack, a path-sensitive verifier as a third oracle); one of ppc64 big-endian or MIPS64 n64, only if `aarch64be` leaves a gap.
   - **Rulings on MCU lanes (Andrew, 2026-12-10).** (a) Stock QEMU is a preference, not a rule: a lane on a packaged simulator (MSP430, Z80) is admissible on its merits, and so is a QEMU port of a missing target if the lanes ever centralise on QEMU. AVR needs neither, because mainline QEMU already has it. (b) Harvard constants are a problem to solve, not a blocker. Without a `PROGMEM`-style macro the candidates are: leave constants in RAM (the toolchain's default copy-at-startup, which costs SRAM only), GCC's `__flash` named address space (an extension keyword, not a macro), or an AVR part whose flash is mapped into the data space so that a plain `const` works. Chosen (Andrew, 2026-12-10): constants in RAM, the cheapest, because it needs no source change at all. Constant tables then compete for the part's SRAM (8 KB on the ATmega2560 behind `-M arduino-mega`), so a slice that does not fit is skipped with a recorded reason, like the 64 KB rule. The zero-macro Tier 0 rule stays. (c) MSP430 is dropped as a lane (Andrew, 2026-12-10): AVR covers its 16-bit `int` and pointers, and what it adds (20-bit MSP430X pointers, the misaligned word read) does not justify a simulator lane. (d) MCU lanes that give true 16-bit pointers are valued as verification gates; whether `L3-avr` moves earlier is a v0.4.1 grill-me question (research: `~/Work/.research/arch-lanes/07-mcu-16bit-pointer-lanes.md`).
   - **Not planned, with the reason:** 32-bit MIPS, m68k, OpenRISC and SH-4 repeat `leon3-bare`; LoongArch64 repeats riscv64 (LA32 is spec-only); C-SKY and Nios II are dead ends; s390x and Hexagon have no bare-metal QEMU; TriCore and Cortex-R lack a free compiler or machine; 8051 and PIC need non-C89 dialects; GPUs need a managed runtime; wasm64 is LP64 like x86_64 (M12's wasm32 covers WebAssembly); RV128 has no ratified spec. There is no 16-bit SPARC and no 16-bit-data MIPS: MIPS16e, microMIPS and Thumb are 16-bit instruction encodings over 32-bit data. D12 (`docs/v0.4.0/plan.md`) separately keeps LoongArch64, Loongson MIPS64 and big-endian ARM lanes out of v0.4.0.
4. **Registry work, landed with the first lane that needs it:** an `I16P16` data model (AVR), a `binary32` double and a soft-float `FloatEval` (AVR, RV32I without F, Cortex-M0), a weak-ordering `SyncBackend` (aarch64be, riscv).
5. **Lanes and the owned libc grow side by side.** Neither is a prerequisite of the other: lanes give every Tier 0 reference coverage now; `tplibc-core` fills in function by function after the C mastery gate. AVR is the one lane `tplibc` treats as a design input from its first function (pointer width, `size_t`, `double` width, flash constants).

## Proposals from the CP 6.2 side quest (2026-12-08; not locked, for the grill-me)

Drafted by DeepSeek from the CP 6.2 findings (shared-runtime size tax, hand-written export helpers, amendment budgets, e2e timeout and cleanup reaping, the analyzer and `t_assert`); citations spot-checked by the frontier. Open questions and contradictions: the two subsections at the end of this section.

- [new] Add to axiom 1 (compliance never costs capability, performance included) a link-granularity clause: every shared runtime helper compiles from its own translation unit, the slice's link set is chosen by a used-symbol scan, and no build or export may assume `-ffunction-sections`/`-gc-sections`.  (why: 8 wire primitives in `core/t_rtmath/t_rtmath.c` grew every slice's `.text` by 64–315 B even when unused, dos16 worst, and M6 adds bit primitives plus f64 sum on the same TU; Open Watcom DOS16 and LEON3 give no section GC, so object granularity is the only control that works on both; source: finding (a), `core/t_rtmath/t_rtmath.c:1-123`, `core/t_rtmath/tartarus.json:12-14`)
- [amend] Roadmap v0.4.1 candidate list: replace candidate-scope item 4's "exported `t_rtmath` restamped for v2" in `docs/v0.4.1/draft.md` with the concrete card in the v0.4.1 section of this memo (split into `t_rtmath`/`t_wire`/`t_bits`, one function per TU, selector from the `@tartarus-inline` scan).  (why: the restamp is already implied by the upgrade path; the split is the item that removes a real per-slice cost; source: finding (a), finding (b))
- *(applied 2026-12-08)* [amend] Candidate (4) ("Full E2E bounded at 60 minutes in `make test-e2e`") is stale: `Makefile:54` already runs `-timeout 55m`. Reword the remaining item to the real gap — the nightly job's own bound plus deterministic sharding, and the job-scoped cleanup below.  (why: leaving a satisfied candidate in the roadmap makes the gate look broken and invites a no-op change; source: `Makefile:54`, finding (d))
- [new] Standing resource-isolation rule for local and CI Docker work: every job id labels its containers (`tartarus.job=<id>`) and every reaper — `tartarus cleanup`, the `docker-bounded.sh` exit trap, e2e — removes only containers carrying its own job label.  (why: `scripts/docker-bounded.sh:74-86` ends in `tartarus cleanup --json`, which today removes every container with `tartarus.ephemeral=true` (`internal/docker/runner.go:21,56-92`), so one job silently killed a concurrent e2e run; source: finding (d), `docs/v0.4.0/STATE.md` "Found during CP 6.2")
- [new] Amendment-budget policy as a contract rule, not a per-slice favour: `max_amendments = 3 + 1 per source file beyond the first`, hard cap 8, and the raise happens mechanically when a slice gains a file (with the file named in the state entry). A budget raise by hand needs a recorded reason, the way a ledger slip does.  (why: `t_rtmath` needed a human raise 3→7 (`core/t_rtmath/tartarus.json`, `docs/v0.4.0/STATE.md` "Found during CP 6.2"; the budget was fully spent, 7 of 7, by CP 6.11) purely because new primitives keep landing in one file; budgets that grow with code size stop detecting runaway amendment loops; source: finding (c))
- *(wording fixed 2026-12-08)* [amend] Hygiene rule for these docs: name "the reference implementation", never an upstream project, and never describe provenance in release files.  (why: the two files once disagreed about what may be named; both now say "the reference")
- [new] The RSI Scoreboard "Footprint" row gains two columns: runtime `.text` attributable to the slice's own resolved call set (target 0 unused bytes), and the symbol diff between the amalgamated export and the used-symbol scan.  (why: a shared-runtime tax currently appears as a budget raise or a fixture re-tune (v0.4.1 candidate (3) from CP 5.10) instead of a scoreboard row, so it is invisible until it blocks; source: finding (a), finding (b), the "RSI scoreboard" Footprint row)


Acceptance checks for the proposals above live with their copies in the release drafts (`docs/v0.4.1/draft.md` … `docs/v0.6.1/draft.md`); where the two differ, the draft governs.

### Open questions (for the v0.4.1 grill-me; each with the recommended answer)

These five are carried in `docs/v0.4.1/grill_me_questions.md` with every other open question; that file is the list the session uses.

1. **Slice or TU granularity for the runtime split?** Recommended: three slices (`t_rtmath`, `t_wire`, `t_bits`) with one function per TU — the slices give per-feature locks and budgets, and the TUs give object-granular linking on DOS16/LEON3; a single slice with 18 TUs (one per runtime function) still shares one amendment budget and one lock.
2. **Amendment budget: formula or milestone allocation?** Recommended: the formula (`3 + 1 per extra source file`, cap 8) because it is automatic and cannot go stale; a per-milestone allocation needs a human to re-derive it every release, which is the failure mode this finding is about.
3. **Where does the used-symbol scan live once Go is gone?** Recommended: build it once in Go for v0.4.1 (shared by export and the size report), then re-specify it over the Tartarus-owned front end in v0.5.0 milestone 2, with v0.6.0 milestone 4 (Go deletion) blocked until the Tier 0 version produces byte-identical selection on the whole fixture corpus.
4. **How is the assert-fail `noreturn` contract expressed?** Recommended: manifest-declared (`"noreturn": [...]`) as the single source of truth, checked mechanically by the lint tool and expanded into an analyzer model header carrying `__attribute__((analyzer_noreturn))` for the analyzer pass only — Tier 0 source stays attribute-free, and the same declaration feeds the ported lint in v0.6.0.
5. **What gates the e2e shard count and cleanup?** Recommended: shards are deterministic and generated (never hand-listed), the count is an env var with a fast-loop default of 4 and full width nightly, and every job passes a `TARTARUS_JOB_ID` that both its containers and its cleanup use, with one negative fixture (cleanup with a foreign job id removes nothing) as the release-blocking proof.

### Contradictions found between the drafts (2026-12-08)

- *Half resolved 2026-12-08 (Andrew: Zeus serves all C, scope fixed; only sequencing is open):* the roadmap's "Zeus for C++" and "Zeus for every C user" bullets (both v0.5.0 work) vs `docs/v0.5.0/draft.md` milestone 5 (`t_lower` beyond Tier 0 may spill into v0.5.x). The grill-me decides the cut line, not the scope.
- *Resolved 2026-12-08 (both now say done early, PR #13):* the roadmap's CP 5.10 candidate (4) and `docs/v0.4.1/draft.md` candidate-scope item 1 (E2E bound is an open candidate) vs `Makefile:54` (already `-timeout 55m`). What stays open is sharding and job-scoped cleanup.
- *Resolved 2026-12-08 (draft now says "the reference's"):* `docs/v0.5.0/draft.md` milestone 3 ("upstream's 160 cases") vs the roadmap's "Ingest Zeus" bullet ("the reference's 160 test cases") — same fact, one of the two violates the wording rule.
- *Resolved 2026-12-08 (STATE now says "4 spent of a ceiling of 7"):* `docs/v0.4.0/STATE.md` ("Found during CP 6.2") records the `t_rtmath` budget as "4/7 after CP 6.2" while `core/t_rtmath/tartarus.json:24` carries `max_amendments: 7` — consistent only if 4 is the spend and 7 the ceiling; worth stating as `spent/ceiling` in both places so the next CP does not read 7 as remaining. (Later state: 7 of 7 spent after CP 6.11.)

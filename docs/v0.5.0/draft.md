# v0.5.0 "Rubicon" rough draft — the upgrade path, then a Tartarus-owned proof engine

> Preliminary rough draft (2026-12-08). It is not a plan and not locked. It consolidates `docs/v0.5.0/vision.md`, `tier0-upgrade-path.md` and the internal findings (2026-12-05) into one release outline for the grill-me. Canonical direction: `docs/roadmap.md`, including "RSI scoreboard".

## Rev 8.3 changes (Andrew, 2026-12-12; grill-me on the plan of attack)

Decision rows Q1–Q20 in `docs/v0.4.0/STATE.md` ("Rev 8.3 decisions"); plan `docs/v0.4.0/research/plan-of-attack-2026-12-12.md` §5. Where this section and an older line below differ, this section wins; superseded lines carry a Rev 8.3 marker.

- **The Horkos speed core first (Q10).** Order: front end stage 1 (milestone 2) [**Moved (Andrew, 2026-12-17, CP 8.21g P1):** front end stage 1 is built in v0.4.1 as Kampe's base, so milestone 2 starts from it] → the abstract carrier → Z1 parity → Z2 checked preconditions → Z3a loops, nullness and extents → one function per translation unit as the proof unit → **Z6 projection**, the only stage whose exit is L5 wall time, measured against `docs/bench/l5-baseline.json`, which v0.4.1 m4 freezes before Z6 starts. Then Z3b and Z5 (C2 keeps them in v0.5.0), the per-function verdict cache and the "Horkos verifies the host" prerequisites (`docs/v0.6.0/draft.md`). Same total work; the L5 payoff comes first.
- **Speculative features leave v0.5.0, their annotation slots kept (Q11).** Z4 recursion and adopted code, and `t_hot_assert` removal (with its exit criterion below), move to v0.5.x after Z6 (`docs/v0.5.1/draft.md`). `t_lower` for C99–C23, GNU and kernel C, and C++ through lowering (milestone 5, decision C3); checking code under other byte widths (B2 amended); the constant-time property (B15's v0.4.1 gate stays) move after v0.6.0 (`docs/v0.6.1/draft.md`). Reference and target twins as a second projection customer go with `tplibc`. **Kept here:** the abstract grammar's slots for byte widths, secrets and recursion measures (about 1 card); their checkers wait, and a lint counts unchecked annotations at every release. Recursion stays in Horkos's scope (all of C).
- **A symbolic machine model (CP 8.21g P1; a requirement, Andrew 2026-12-17).** Byte width, integer widths and integer representation are parameters of Horkos's abstract carrier from day one, not fixed values. Range and overflow proofs (Z1, Z2) hold at C89's minimum widths for every `CHAR_BIT` of 8 or more. Evaluation-order independence reuses CP 8.32's analysis. Horkos and Kampe check each other: a disagreement is a finding in one of them.
- **Proof latency and its four cliffs (CP 8.21g P11; Andrew 2026-12-17).** Z6's exit also records per-function figures on Tier 0 slices (cache hit, one-function re-proof, cold; p50 and p95), set beside Zeus's budget of 100 ms / 500 ms / 2 s; they are recorded, not gated. Each cliff has an owner here and a fixture proving it cannot happen:
  - a module-wide alias summary inside a function key → the per-function verdict cache (its key: "What a per-function verdict is keyed on" below);
  - contract digests over raw text → Z2's canonical form;
  - solver-encoding instability → the proof certificates;
  - global settings (image ID, timeout) inside a per-function key → the per-function cache, with settings moved to a per-run key.
- **Proof certificates (Q20b; a requirement, Andrew 2026-12-16; smallest scope by Rev 9).** Horkos's abstract carrier carries proof certificates that a small kernel checks, so acceptance rests on a checker a person can read in an afternoon instead of the whole verifier. They cover what the per-function rungs settle at Z6, as a per-function verdict record plus a digest chain (lemma library, callee abstracts, cache key). The checker is a small Tier 0 C89 program, so Go never enters the proof trust root; it re-checks obligations and recomputes digests, and never re-proves. CBMC-settled residue gets `not_checked` certificates and stays in the declared-gap ledger. A wrong accept blocks Z6, and a fault-injected checker must yield `not_checked` (the fixture moves here from v0.6.1). Budget: at most one milestone; it never delays Z6's speed exit. Kept only for released artefacts and trusted components, deduplicated by content (Andrew's scoping, `docs/v0.4.0/STATE.md` "Found during CP 8.21f").
- **Cppcheck (Q12).** Its ledger row re-targets from v0.5.0 to v0.6.0, reason "Horkos speed core first"; replace, fork or keep is decided with the v0.6.0 front end (`docs/foreign-deps.json`).
- **Hermetic generation (Q20a, Q14).** Horkos and the front end are built by generators that are total and deterministic, with no input beyond the declared ones (no network, no clock); the front end's lexer comes from the v0.4.1 regex automaton core's build-time scanner generator, which replaces flex.

## Decided inputs from the v0.4.1 grill-me (2026-12-10)

Settled on 2026-12-10 and taken as inputs here, not as questions (C1).

- **A16:** abstracts live as structured comments on the prototype in the slice header, under the contract lock. The sidecar-file option is rejected, and the comment grammar is part of the private Horkos behavioural spec.
- **B2 (amended):** *[Moved after v0.6.0 by Rev 8.3 Q11; the annotation slot stays here.]* checking code under other byte widths is a Horkos feature in this release, where it sets Horkos apart; the v0.4.1 byte-width lint rule and the core-slice audit stay in v0.4.1.
- [new] *[Rev 8.3 Q8: only the C3x lane runs in v0.4.1; the C28x and SHARC lanes moved to wave 2.]* **Executed oracles for byte-width checking (2026-12-10):** v0.4.1's DSP lanes run real 16-bit (C28x) and 32-bit (C3x, SHARC gen 1) bytes on our own simulator, so Horkos's byte-width findings can be checked against executed behaviour on those lanes.
- **B15:** *[Moved after v0.6.0 by Rev 8.3 Q11; the secret marker's slot stays here.]* the constant-time property takes over the v0.4.1 gate here. Secrets are marked with the same marker the abstract grammar reserves, so Horkos inherits the markings unchanged.

- **E13 (Andrew, 2026-12-23):** a **Planting round** in each release from this one on, for criterion 6 of the C mastery gate (`docs/roadmap.md`). A model that did not write the gates and has not seen them plants a fixed number of faults for each bug class in copies of finished cores; the gates run; every fault that gets through becomes a class or a fixture. The msvcrt.dll test writes what it finds into the fault log of v0.4.1. This release's grill-me sets the number for each class.

## Theme

Two rungs of recursive self-improvement in C:
1. **Every release lifts all Tier 0 code to its own bar, mechanically.** This is the upgrade path.
2. **Tartarus gains a prover it owns:** a Tartarus-owned proof engine in Tier 0 C89 that proves things about Tartarus's own cores first.

## RSI thread

- **The upgrade path is RSI made mechanical.** Chained N → N+1 migrations, plus a release-blocking `upgrade-dogfood`, bring every Tier 0 slice (and from v0.6.0 Tartarus itself) to the new release's exact standard (`tier0-upgrade-path.md`).
- **The prover verifies its makers first.**
  - Targets are Tartarus's own cores: `t_hot_assert` removal by non-axiomatic proof (Q13).
  - Abstracts are projected to CBMC contracts so CBMC gets lighter (the `t_json` proof needs 120 s today).
- **Handholding.** Abstracts give an agent a spec language to write before the code. Engine diagnostics name the failing path, never just "unproved" (axiom 8a).
- **Ledger shrinks.** bison/flex is a v0.5.0 replace target; Cppcheck's moved to v0.6.0 (Rev 8.3 Q12).

## Rough milestones (order matters)

1. **Upgrade path first:**
   - the release-scoped migration unit;
   - the locked-contract re-baseline;
   - `upgrade-dogfood` in CI;
   - first run: 0.4.x → 0.5.0;
   - Class A entries as AST codemod records with fixtures and a fixed-point proof, and the same registry keyed by rung pair for the ladder descent (`docs/research/ladder-descent-and-mechanical-precision.md`).
2. **Tartarus-owned front end, stage 1.** A Tartarus-owned C89 parser in Tier 0 C89 that covers Tartarus's own cores and replaces bison/flex for the engine.
3. **Engine core:**
   - abstracts, `setup`, `.clump` and propagation;
   - the reference's 160 cases as behavioural reference data only;
   - `while`/`do` and sound `*`/`/`/`%`.
4. **Proofs on Tartarus's own cores.** `t_hot_assert` removal and abstract → CBMC contract projection, measured as the CBMC wall-time drop per core.
5. *[Moved after v0.6.0 by Rev 8.3 Q11.]* **`t_lower` beyond Tier 0** (C99–C23, GNU and kernel C, C++ through lowering). This may spill into v0.5.x; the grill-me sets the cut. Scope is fixed (Andrew, 2026-12-08): Horkos serves all C through the front door; the grill-me decides only sequencing, never whether non-Tier-0 C gets Horkos.
6. *[Moved to v0.6.0 by Rev 8.3 Q12.]* **Cppcheck.** Replace it, fork it, or keep it as an oracle, decided with evidence.

## Exit criteria (draft)

- `upgrade-dogfood` is green and release-blocking. Every Tier 0 slice upgraded 0.4.x → 0.5.0 with no hand edits outside recorded amendments.
- *[Moved to v0.5.x after Z6 by Rev 8.3 Q11.]* The engine proves `t_hot_assert` removal on at least one named Tartarus core, with no axiom and no `not_checked` in the proof, and the zero-penalty gate holds. No core has a `t_hot_assert` site today; v0.4.0 CP 6.8 introduces them, and the grill-me names the core from those sites and the Z-stages it needs.
- The L5 wall time of the core proofs drops by more than the A/A band of two pinned runs against `docs/bench/l5-baseline.json`, with each rung's share reported; the numeric target belongs to v0.5.1.
- The ledger loses bison/flex, or Andrew accepts a recorded reason. Cppcheck's ledger row is resolved in v0.6.0 instead (Rev 8.3 Q12).
- Scoreboard: handholding numbers no worse than the v0.4.1 baseline. **Decided (Andrew, 2026-12-10, grill-me A5):** this row blocks from v0.5.0 on being no worse than v0.4.1; every other row reports until v0.6.1. *Proposed 2026-12-09 (grill-me):* the handholding row is measured by the write-loop benchmark (tasks passed within N retries, gate failures, amendments and clean exports per task, model and version frozen from v0.4.1), not by the 12 detection tasks.

## Risks and open questions

The questions for Andrew in this draft are indexed in `docs/v0.4.1/grill_me_questions.md`: those v0.4.1 work depends on are asked at the v0.4.1 session (Part C), the rest at v0.5.0's own grill-me (Part D).

- The front end, the engine and `t_lower` are each release-sized. The upgrade path must not be squeezed by them.
- Process load: separate sessions per role.
- Open: `tier0-upgrade-path.md` §7, vision.md item 4 (Horkos vs CBMC roles), and the cut line for `t_lower` and C++.

## Proposals from the CP 6.2 side quest (2026-12-08; not locked, for the grill-me)

Drafted by DeepSeek from the CP 6.2 findings (shared-runtime size tax, hand-written export helpers, amendment budgets, e2e timeout and cleanup reaping, the analyzer and `t_assert`); citations spot-checked by the frontier. Open questions: `## Open questions` in `docs/roadmap.md`.

- [amend] Milestone 2 (Tartarus-owned front end, stage 1) also owns the used-symbol scan and the TU/slice selection map, so link selection survives the deletion of the Go export generator.  (why: if the selector stays in `internal/export`, v0.6.0 deletes it along with the rest of `internal/`; the front end is the only place it can live afterwards; source: finding (a), finding (b), `docs/v0.5.0/draft.md` milestone 2, `docs/roadmap.md` v0.4.1 open question 3)
- [new] Make one-function-per-translation-unit the Horkos proof unit: a callee is proved once as its own TU, and its contract replaces the body at call sites.  (why: Horkos abstracts projected to CBMC contracts need a per-function boundary to be cheap; the runtime split already supplies that boundary, so lighter CBMC and the zero-size rule are the same change; source: finding (a), `docs/v0.5.0/draft.md` milestone 4, `docs/roadmap.md` link-granularity proposals)
- [amend] Codemod records gain a "new file" rewrite kind (hoist a function out of a shared `.c` into its own TU/slice, with a before/after fixture and a fixed point), and a "growth-by-new-file" amendment counts as budget-free mechanical.  (why: the split is itself a codemod and must be reusable on user slices; it also stops v0.5.0's own conversions from spending budget on pure moves; source: finding (a), finding (c), `docs/research/ladder-descent-and-mechanical-precision.md:164-182`)
- *Done 2026-12-08 (draft already reads "the reference's"):* [amend] Fix the provenance wording at draft:31: "the reference implementation's 160 cases, as behavioural reference data only".  (why: release drafts are public repo files and must not name an upstream project; the roadmap's "Ingest Horkos" bullet already has the correct form; source: milestone 3 above)
- *Half resolved 2026-12-08 (Andrew: scope fixed, Horkos serves all C; only the cut line is open — see "Horkos plan of attack"):* [amend] Resolve a contradiction before the grill-me: the roadmap's "Horkos for C++" and "Horkos for every C user" lines keep Horkos-for-C++ and Horkos-for-every-C inside v0.5.0, while milestone 5 above lets `t_lower` beyond Tier 0 spill into v0.5.x. Record which document governs, or move the roadmap line to v0.5.x.  (why: an exit criterion that can be met by spilling is not an exit criterion, and the two files currently disagree; source: the roadmap's "Horkos for C++" and "Horkos for every C user" bullets vs milestone 5 above)
- [new] *[Moved to `tplibc`, behind the mastery gate, by Rev 8.3 Q11.]* Reference/target twins are the second customer of abstract → CBMC contract projection: a target's contract is proved once against its reference's contract, so a lane backend pair costs one projected contract instead of a whole-program proof.  (why: the twin rule in `docs/roadmap.md` ("Reference and target twins, automatic") applies first to the `t_u64` pair and native backends (CP 6.4/6.5), whose multiply equivalence does not fit a direct CBMC proof; source: `docs/v0.5.0/draft.md` item 4, `docs/v0.4.1/draft.md` CP 6.4 item; acceptance: the `t_u64` pair-versus-native equivalence is proved through projected contracts and its CBMC wall time is recorded)
- [new] **A verification cost ladder: the cheapest sound method that settles a property runs first.** Order: language restriction → derivation obligations → exhaustive small domains → decidable arithmetic fragments → per-function abstracts (the engine) → instantiation of lemmas proven once (limb arithmetic first) → structural translation validation → bit-precise SAT last, only for residual value properties. The report states which rung settled each property.  (why: CP 6.4 showed bit-precise SAT cannot close multiplier equivalence at any affordable budget, and the research estimate is that per-function abstracts alone remove only part of L5 wall time, while harness structure, per-harness unwind and caching remove more; acceptance: one core's L5 wall time measured before and after, with every property tagged by its settling rung)
- [new] **Derivation-first slice template and per-function claims.** Per-function preconditions and postconditions locked with the header, plus loop invariants or variants only where Horkos cannot infer them (Z3) or termination needs one (Z4), and a report-only `derive` step that lists obligations a body leaves undischarged and assumptions nothing uses.  (why: Dijkstra's method — obligations shape the text instead of auditing it afterwards; acceptance: a new slice written from the template verifies with no exploratory proof attempts recorded in its ledger)

- [amend] The CP 6.2 proposals above gain acceptance checks: selector in the front end — the front-end selector matches the Go one byte for byte on the fixture corpus; one function per TU as the proof unit — a callee's contract replaces its body in the caller's proof, shown in the L5 report; "new file" codemod kind — a hoist fixture reaches a fixed point and spends no amendment.

## Horkos plan of attack (2026-12-08; not locked, for the grill-me)

Drafted by the frontier from the 2026-12-08 research (deductive weakest-precondition provers, abstract interpretation, bounded model checking, Dijkstra's method; private notes), then cross-examined by two DeepSeek gap inventories whose findings were checked against the source. Andrew's scope decision (2026-12-08): **Horkos is a core Tartarus feature, not a Tier 0 feature.** It verifies all C that comes through the front door; only Horkos's own code is Tier 0 C89.

### The core idea Horkos finishes

- **Interface informality is the root of unsafety.** Whether `f` calling `g(p); free(p);` double-frees depends on `g`'s body, then on its callees. Horkos makes each function's memory effect part of its interface, so every function is checked alone against its callees' interfaces, never their bodies.
- **p = 1 per function.** A per-line error rate compounds over size; certainty per small unit does not. Horkos's unit of work is one function.
- **Bookkeeping, not cleverness.** The programmer makes the code safe; Horkos checks every obligation the code incurs and names the exact one that is not met.
- **Written in C, erased to C.** Abstracts use C's own expression syntax and never reach the compiler. There is no separate logic language, and no user-written loop invariant is required for the safety domains Horkos infers (Z3); a property outside them is `not_checked`, never assumed.

### What the reference left unfinished, and what Horkos does about it

| The reference today | Horkos |
| :--- | :--- |
| A C89 subset only | All C the front door accepts: Tier 0 natively, C99–C23, GNU and kernel C through `t_lower` (the scope is fixed; the cut line of what lands in v0.5.0 versus v0.5.x is the grill-me's) |
| Loops bridged by axiomatic annotations | One loop rule, one verdict per loop: (1) infer the safety invariant by abstract interpretation over small domains (allocation state, initialised, null/non-null, extent intervals); (2) else accept a user invariant, recorded as one and checked; (3) else `not_checked(loop)`, and the loop goes to bounded CBMC with a declared unwind, shown in the report |
| Recursion bridged by axiomatic annotations | Recursion is banned in Tiers 0–3 (Q22), so this serves adopted code. The function's own abstract is the induction hypothesis at the recursive call; termination needs a user-stated decreasing variant, which Horkos checks but does not synthesise, else `not_checked(termination)` |
| `setup:` preconditions assumed, not propagated | Checked: Horkos computes the weakest precondition the body needs (Dijkstra's calculus) and reports "setup too weak" or "setup asks more than the body needs" |
| No bounds checking | `.clump` extents plus interval tracking discharge index and pointer-arithmetic obligations |
| No arithmetic definedness | Overflow, division by zero and shift range checked over intervals; a residual property goes down the cost ladder to bit-precise SAT, never silently passed |
| Allocation failure and error paths implicit | `NULL` from an allocator is a first-class post-state; error-return paths are part of the abstract; `calloc` and `realloc` modelled, not only `malloc`/`free` |

### Engine stages (each a checkpoint group with its own exit fixture)

*Proposed 2026-12-22 ([what Horkos must do to be fast](speed-2026-12-22.md), nothing decided): a stage **Z0** before Z1, the small proof core that every later stage calls. Reads and arithmetic are names, a loop is one turn, bits come last. One loop that today's prover did not settle in 110 s takes 0.16 s that way, for any size.*

1. **Z1 parity.** Abstracts, `setup`, `.clump`, discharge-or-restate propagation on loop-free, recursion-free code, plus the binding check that replaces a compile-and-compare erasure test (comments cannot change object code, so that test could never fail): (a) a mutated abstract changes a verdict (negative fixture), (b) the digest of the abstract text Horkos read equals the digest in the locked and in the exported header, and (c) an export that drops or alters an abstract fails that digest check. Exit: the reference's 160 cases, used as behavioural reference data only, agree verdict for verdict with zero unexplained disagreements; the count of explained ones is published as a number, shrink-only, starting at no more than 16 (10% of the cases), each explanation naming a rule id; a Z1 fixture asserts the published number matches the run.
2. **Z2 checked preconditions.** The region memory model (see "Research risks"), then weakest-precondition computation per function; `setup` checked against it. Exit: fixtures for a too-weak and an over-strong `setup`, each with a named rule, and the aliased-pointer fixture, where Horkos must not assume disjointness.
3. **Z3 loops, in two steps.** Z3a infers nullness and extent intervals only; Z3b adds allocation state and initialisation. Exit for each: every loop in Tartarus's own cores is `proved` in that step's domain, or `not_checked(loop)` within a residue cap counted by `tartarus audit` (proposed: at most 10% of the cores' loops after Z3a, at most 5% after Z3b; the grill-me confirms).
4. *[Moved to v0.5.x after Z6 by Rev 8.3 Q11.]* **Z4 recursion and adopted code.** Self-abstract induction plus termination obligations. The body of a recursive function is checked like any other: a use-after-free, double free, leak, NULL dereference, uninitialised read or bad extent inside it is found, and so is a recursive call whose arguments break the function's own `setup` (for example passing a pointer the body already freed). **Stack depth is a separate obligation:** termination does not bound the stack, so a recursive function either states a depth bound (its variant's range times its frame size, checked against the lane's stack class) or reports `not_checked(stack_depth)`, a declared-gap row. Exit: a recursive fixture in adopted code verifies; seeded fixtures for a double free inside the recursion and a freed pointer passed to the recursive call each fail with the obligation and the line; a non-terminating one reports `not_checked(termination)`; an unbounded-depth one reports `not_checked(stack_depth)`.
5. **Z5 extents and arithmetic definedness.** Exit: an off-by-one write and a signed overflow fixture each fail with the obligation and the line. A residual arithmetic property Horkos cannot settle becomes a declared-gap row; it is not assumed that bit-precise SAT will close it (CP 6.4).
6. **Z6 projection.** Abstracts projected to CBMC contracts, so CBMC proves only residual value properties with callees replaced by contracts. Exit: per-core L5 wall time against `docs/bench/l5-baseline.json`, plus the per-function proof-latency figures (CP 8.21g P11).

### Research risks, stated plainly

Three stages are research problems, not only engineering, and are planned as such (each with a sound-but-incomplete first step and `not_checked` for the rest):
- **Z2 needs a memory model first.** Weakest preconditions over pointer writes, `free` and `realloc` are only tractable with an aliasing discipline. Proposal: every pointer refers to one `.clump` region, may-alias sets are tracked per region, and a write through one pointer invalidates facts about every region it may alias. Fixture: two aliased pointers, where Horkos must not assume they are disjoint.
- **Z3 invariant inference** over interacting domains is a shape analysis in general; the two-step domain split and the residue cap keep it bounded.
- **Z4 termination** is undecidable in general; Horkos checks a stated variant and never synthesises one.

### Ways to a false "proved" (review 2026-12-22; inputs for the grill-me, nothing decided)

An adversarial review assumed that the engine says `proved` for something false and asked how. Each row names what would catch it. Rows 1 to 4 change what a milestone must show; they are the ones to decide first.

| # | How it happens | What would catch it |
| :- | :- | :- |
| 1 | The generator forgets an obligation (a branch, an overflow check) and hashes the rest correctly. The certificate is then valid for a weaker theorem | The checker works out the list of obligations from the source itself. The fault injection of Q20b breaks the **generator** too (a missing branch, a turned inequality, a forgotten overflow check), not only the checker |
| 2 | Z6 replaces a call by the callee's contract although its `setup` can never be met, its results contradict each other, or its write set is too short | Before a contract is used: `setup` can be met, a returning state exists, every place the callee may write gets an unknown value, and no contract proves itself except by induction |
| 3 | Z6 comes before Z3b and Z5, so a projected fact may rest on initialisation or arithmetic that nothing has checked yet | A fact is projected only when each step it needs is discharged; the rest stays with CBMC on the whole body |
| 4 | "Minimum widths" (P1) are taken as the whole machine. Promotions decide the type a sum is done in: `t_u16 * t_u16` is signed where `int` has 32 bits and unsigned where it has 16 | Each expression carries its promoted type per profile. A profile that no lane header matches is `not_checked`, never `proved` |
| 5 | One region per pointer hides overlap: a character pointer into a struct, an output parameter inside the object it describes, an inner pointer that leaves its array but not the allocation, a pointer one past the end | Track the allocation, its lifetime, the inner object, offset, alignment and which bytes were written, each on its own; one fixture for each |
| 6 | A solver answer is misread: a timeout, half an answer, or success on another formula | Expected properties are listed before the run and compared after it; anything else is `not_checked` |
| 7 | A lemma was proved for small values and is used for all | A lemma carries its range, and its use checks it. (`core/t_u64/formal_t_u64_mul.c` proves some products only for small operands) |
| 8 | Ghost state makes a step look done: reserve, commit without writing, read | A ghost step needs the real step; the unwritten slot fails as uninitialised |

**Residue counts can be bent.** "At most 10% of the cores' loops" needs the list of loops frozen before the milestone, or splitting an easy loop improves the number.

**The first thing to build, so that we could be wrong early:** one function, `t_pool_gen_next` (`core/t_pool/t_pool.c`), from source to checked certificate. Claim: it returns `gen + 1` for 1 to 4094 and 0 (the slot retires, CP 9.13j) for every other input, with no undefined arithmetic. Planted faults: `<` becomes `<=`; the generator leaves out input 4095 and all digests are made again. Stop and think again if either survives, or if the checker must believe the generator's list.

**How small the checker can be (read on 2026-12-22).** A checker of about 550 lines of C exists for one kind of proof only: proofs over plain true-or-false variables that name every step (LRAT). Every checker found for proofs about machine words is far larger, and none covers the step from the C program to the formula. So "a person can read it in an afternoon" holds if our certificates end in LRAT, and if turning words into bits is done, or checked, by code of ours that is counted in the same size. Asking for proofs also costs: in one trial with 21,125 word-level problems, a third fewer were solved within the time limit once proofs were written. The proofs of large problems reach gigabytes; keep each obligation small.

**A contract that says too little is the likelier fault.** In published trials with agents that write code and contract together, 90 to 95% of the programs one verifier accepted carried no postcondition at all, and 11 to 15% of those that passed a check for one still failed hidden tests. Three cheap checks follow: a function with a result and no postcondition is reported; every postcondition is refuted by at least one wrong body; and a changed abstract is shown to the reader before any proof result.

### Where abstracts live (question for the grill-me)

Tier 0 allows no syntax beyond C89 and no preprocessor beyond `#include` and the include guard, so the reference's `~ [ ... ]` cannot appear in a Tier 0 source. Recommendation: abstracts are structured comments on the prototype in the slice header (beside the existing `@tartarus-*` markers), so the contract lock covers them and they are written before the body (derivation-first, the v0.5.0 "derivation-first slice template" proposal above). Adopted code may carry no abstracts at first: Horkos infers bottom-up summaries, shows them as proposed abstracts, and a shrink-only ratchet counts functions not yet verified.

### Speed, honestly

*Measured since (2026-12-22, [note](speed-2026-12-22.md)): the time is in the solver, not in the inlined callees. So Z6 must hand over reads as terms and arithmetic without a definition, or it gains little.*

- Per-function verdicts are cached: a body edit that keeps the abstract re-checks one function, and no caller. The key is in the next section. This is the modular cache v0.5.1 generalises.
- Expected effect on today's L5 wall time (research estimate, to be measured): Horkos alone removes about 10–25%, because most of today's CBMC time is bit-precise value proofs Horkos does not attempt; harness structure, per-harness unwind and caching remove about 30–50% more. Horkos does not help arithmetic equivalence (the CP 6.4 multiplier); the lemma rung and same-structure references do.
- Therefore the v0.5.0 speed exit is stated per rung, against `docs/bench/l5-baseline.json`, not as one headline number.

### What a per-function verdict is keyed on

[amend 2026-12-22, review during CP 9.13e] The first form of this key was the abstract, the body and the callees' abstracts. That is too little: a changed `typedef`, constant, macro, target width or lemma would have left an old verdict in use. The rule is the one the gate cache and the proof cache follow today (`docs/gate-keys.md`): **a verdict is keyed on everything the proof read.**

- **From the code:** the function's abstract and its preprocessed body; every type, constant, macro value, string literal and file-scope object they reach, with its declaration; the abstract of every callee, and of every function an indirect call may reach.
- **From the question:** the list of obligations and the target profile (byte width, integer widths, representation).
- **From the engine:** its version, the lemma library, and each option that can change an answer.
- **Not in the key:** the image, time limits and the number of processors. That needs two things: nothing but `proved` and `refuted` is stored (never a timeout, `not_checked` or an interrupted run), and the engine reads nothing from its surroundings that the record below does not show. The sampled audit re-proves a share of the hits to test the second.
- **One way to read.** The engine reads its input through one interface that records what was asked. The key is made from that record, and a read that bypasses it fails the run. A list written by hand would be wrong sooner or later.

**What the per-function verdicts do not say.** Each one assumes its callees' abstracts. So every run, cached or not, puts them together again: every callee is `proved`; a declared gap below a function makes its result an assumption that the report names, never `proved`; every cycle in the call graph has a measure that gets smaller; no `setup` is impossible to meet; and all verdicts have the same target profile and the same set of linked files. This step is cheap and is never cached.

**Exit for the cache:** one fixture for each kind of input above, where a change to that input alone changes the key; a read outside the interface fails; the sampled audit of today's caches (`TARTARUS_CACHE_AUDIT`) covers these entries too.

**Question for the grill-me:** the order above puts this cache after Z6, but Z6's exit records the time of a cache hit. Either the key and the store land before Z6 (recommended: it is the recording interface that is hard to add later), or that figure leaves Z6's exit.

### Methods borrowed, products not

- From deductive weakest-precondition provers: per-function contracts and the weakest-precondition calculus; a write-set clause is the same idea as a side-effect abstract.
- From abstract interpretation: automatic, sound invariants over small domains.
- Rejected: a separate mathematical specification language, mandatory user loop invariants, and after-the-fact whole-program search as the default.

### Additional exit criteria (proposed)

- Every function in every Tartarus core carries an abstract, with zero axiomatic annotations. Two machine-counted numbers from the report: the share of obligations `proved` (floor set in the grill-me) and the `not_checked` count, which must not exceed the declared-gap ledger.
- Horkos reports a three-valued verdict per obligation (`proved`, `refuted`, `not_checked(reason)`), and no `t_hot_assert` removal rests on `not_checked` or an axiom (Q13). **Rev 9 (Andrew, 2026-12-16):** the three-valued verdict is kept and is the verdict shape the Ambrosia Stage 1 checker inherits (Omphalos, the seed's proof core, and Zeus, Ambrosia's own verifier, after it: `docs/research/path-to-ambrosia_decisions.md` R4).
- At least one adopted-tier fixture with an unbounded loop verifies end to end (the recursion fixture moves with Z4 to v0.5.x, Rev 8.3 Q11).
- **Windows C runtime pilot after the Horkos speed core.** Stress the complete workflow on a scoped runtime workload. Require the [six Windows guests](../roadmap.md) with verified media and nine results per common probe. Missing evidence keeps the comparison open. Pin inputs, contracts, builds and targets. Record every failure or unexpected success when it occurs, before retries or workarounds. Include lint misses and false alarms, bad fixes, contract ambiguity, proof and cache errors, performance cliffs, resource leaks and manual intervention. For each, preserve a minimal independent reproducer, expected and observed results, affected configurations, the check that missed it and a repair task with an owner, destination release and regression criterion. Reconcile every run with these tasks at handoff. Keep private evidence separate from reusable C fixtures. The pilot runs with every v0.4.1 catcher in place (Andrew, 2026-12-16): CHERIoT and Morello as UB oracles beside the Windows guests, Kampe over every runtime slice, the contortion gates and the hostile OS seam; the register records each one's catches, misses and disagreements, which measures whether it earns its keep. **Rev 9 (Andrew, 2026-12-16):** every speed loss in the register carries a cause tag: our deferral (flags, SIMD, ISA kernels) goes to the Tier -1/Ambrosia list; a true C89 gap gets a lane primitive; a design fault becomes a v0.6.0 lesson.
- **What v0.5.0's exit covers for non-Tier-0 C:** the Tier 0 cores, plus adopted-code fixtures through the C89 front end. **Decided (Andrew, 2026-12-10, grill-me C3; superseded by Rev 8.3 Q11, 2026-12-12: the dialects and C++ move after v0.6.0):** `t_lower` covers every dialect in v0.5.0, Tier 0 and adopted C89, C99 to C23, GNU and kernel C, and C++. There is no v0.5.2 or v0.5.3 split, and each dialect keeps its own fixture set. C99–C23, GNU and kernel C through `t_lower` are in Horkos's scope (fixed) with their own milestone; the grill-me sets whether that milestone is a v0.5.0 exit or v0.5.x, and the chosen line is written here.
- Horkos's claim over the reference holds: `setup` is checked on every Tartarus core (Z2), with the too-weak and over-strong fixtures green.
- **Projected contracts are assumptions until proved.** Every abstract or lemma projected into a CBMC run enters the axiom ledger as assumed unless Horkos proved it in the same run, so a Q13 hot-assert removal can never rest on an unproved projection. When Horkos and CBMC both judge a property, a genuine CBMC counterexample (a property trace, not an unwinding-assertion failure) against a Horkos `proved` fails the gate hard [**Decided (Andrew, 2026-12-10, grill-me C4):** once Horkos covers a property class, CBMC leaves the gate for that class (edit loop, checkpoint and milestone closes) and keeps running on it in the automatic nightly as an auditor. A disagreement opens a blocking finding, and at v0.5.1 the nightly record decides whether CBMC is retired for good]; a bounded CBMC pass or an unwinding-limited result against Horkos `proved` is a report row, because a bounded run is not a disagreement with an unbounded proof.
- **Declared-gap ledger.** Every property that ends `not_checked` is a shrink-only row counted by `tartarus audit` (CP 6.4's full-width multiplier equivalence is its first row, moved out of harness comments), so a refusal is never silent.
- **Proof boundaries are machine-checked.** An exhaustive small-domain run writes the domain it proved into the manifest, so `unverified_boundary` stops being prose.

### Open questions (proposed)

1. Abstract carrier: header comments (recommended) or a sidecar file per slice? Either way the Z1 binding check must hold.
2. Is Z3 (loops) a v0.5.0 exit or allowed to spill to v0.5.x? **Answered (Andrew, 2026-12-10, grill-me C2):** it is an exit criterion. All of stage Z3, Z3a nullness and extents and Z3b allocation state and initialisation, is an exit criterion, and v0.5.0 has no spill route for loops. Recommendation: v0.5.0 exit, because v0.6.0 self-verification of a ~60–90K-line loop-heavy host is meaningless without it (see the v0.6.0 draft).
3. Does the Horkos behavioural spec get written in v0.4.1 (kept private, docs only, off the critical path) so v0.5.0 opens with implementation? Recommendation: yes.
4. Ownership first or arithmetic first? The first `t_hot_assert` customer needs `while`/`do` and sound `*`/`/`/`%` (Z3, Z5) before any ownership win, while the reference's strength is ownership (Z1, Z2). Recommendation: Z1–Z2 first, because checked `setup` is what every later stage builds on, with Z5 arithmetic pulled forward only for the first hot-assert core.
5. Speed target. Recommendation: v0.5.0's exit is a drop beyond the A/A band of two pinned runs against `docs/bench/l5-baseline.json`, with each rung's share (Horkos's included) reported, so the estimate is tested, not assumed. A numeric target (proposed: at least 40% total) belongs to v0.5.1, after the harness-structure wins it depends on have landed.
6. The lemma rung needs a consumer: a lemma proven once is only useful where projection (Z6) replaces a body by a contract. Schedule lemmas with Z6, not before. *Overtaken in part (Andrew, 2026-12-09, rulings on the CP 6.12 report):* the first lemma, the limb-multiply identity, is pulled ahead into v0.4.1, where it closes the declared gap of the `t_u64` and `t_fixed` multiplies directly (`docs/v0.4.1/draft.md`). This point still stands for later lemmas.

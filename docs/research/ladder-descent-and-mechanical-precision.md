# The zealotry ladder, the descent ratchet, and mechanical precision — research memo (draft, 2026-12-08)

> Proposed, not scheduled. Two research drafts by DeepSeek delegates (jobs fb120e4d5c and cf72d2f5bf), merged and spot-checked by the orchestrator against `internal/contract/tiers.go`, `internal/contract/tierratchet.go`, `internal/gates/migrate.go:536-556`, `internal/contract/repin.go:98-110`, `internal/gates/bench.go` and `docs/v0.5.0/tier0-upgrade-path.md:40-52`. File:line references are as of `0.4.0-m5` during CP 5.11. Decisions belong to Andrew at each release's grill-me (`docs/roadmap.md` points here).

Andrew's asks (2026-12-08):
1. How the zealotry ladder relates to the ratchet, and how to ratchet code down to Tier 0 C89 efficiently, under both normal and clean-room conditions. How things should be organized from Tier 0 up to GNU C++.
2. Micro-benchmarks and automated benchmarking run on the spot, beside automated behaviour testing. Upgrading all code to a new Tartarus version mechanically, because doing it by inference does not scale. Mechanical precision keeps the inference bill small.

The two asks have one answer: **deterministic rewrite rules, each proved by behaviour parity and a noise-banded benchmark, applied along two axes.**
- The **release axis**: release N → N+1, the Tier 0 upgrade path.
- The **ladder axis**: rung r → r−1, the descent toward Tier 0.

Inference is spent only on the named residue that no rule can decide.

## 1. What exists today

**The ladder.** It has six ranks, lower meaning stricter:

| Rank | Tier names |
| :- | :- |
| 0 | `portable` |
| 1 | `c89_lp64` |
| 2 | `c99` through `c23_strict` (peers) |
| 3 | GNU C, including `gnu11_kernel` |
| 4 | `cxx17` through `cxx23_strict` |
| 5 | `gnu++17` through `gnu++23_linux` |

- **Source:** `internal/contract/tiers.go:13-39`.
- **The dependency firewall:** a slice may depend only on equally strict or stricter slices, checked on every edge of the resolved graph (`T-L0-TIER-CONTAGION`, `tiers.go:108-154`).
- **Who may buy adopted or quarantine code:** only adopted mode and `foreign_quarantine` shells (`tiers.go:121-147`).

**The ratchets.** Three exist, and none of them is a *descent* ratchet.
- **Tier ratchet** (`.tartarus-tier.json`):
  - shrink-only per slice;
  - records the strictest tier the slice has honestly reached;
  - a weaker declaration fails `T-TIER-REGRESSION`;
  - adopting or quarantining a slice that has a record forfeits its tier;
  - source: `tierratchet.go:12-54, 366-448`.
- **Brownfield debt ratchet:**
  - only lint, cppcheck-misra and clang-tidy debt can be baselined;
  - sanitizers, DOS, SPARC, diff-exec and CBMC never can;
  - greenfield slices may not use it.
- **Legacy oracle:**
  - `legacy_oracle` freezes a `T_DIFF:` trace in the lock;
  - `L4-diff-exec` holds every lane to it.

  This is the behaviour anchor a descent needs.

**The mechanical tools.**

- `tartarus migrate --to <tier>`:
  - refuses a weaker target against the tier ratchet (`migrate.go:536-556`);
  - plans line-level fixes (`migrate-line-comment`, `migrate-hoist-decl`);
  - `--extract` draws a read-only blueprint that moves C++/GNU kernels into a sibling `portable` slice.
- `tartarus upgrade`:
  - a dry-run plan, then `--apply`;
  - idempotent;
  - rewrites the stamp line and the manifest keys only;
  - its `--renames` table is empty.
- `contract.Repin` writes the budget-free mechanical amendment.
- `tartarus fix` applies machine-applicable diagnostic fixes. It refuses any locked file.
- CP 5.11's export generates C99 `static inline` code and the C++ `.hpp` from the clang AST. This is the first AST-driven rewrite.

**The bench machinery.**
- `tartarus bench`:
  - pinned with `taskset`;
  - calibrated TSC ticks;
  - a 20-round A/A band;
  - interleaved head-to-heads against a `bench_oracle`.
- The zero-penalty tests hold recorded baselines in `docs/bench/*.json` (`siteassert_test.go`, `inline_test.go`).
- `@tartarus-hot` is already parsed into a symbol list (`asmhot.go:52-67`).
- The gate verdict cache is keyed by tree, image, drivers, flags and deps (`cache.go:22-44`).

**Already planned, to be extended rather than duplicated:**
- the v0.5.0 upgrade path: migrations as data, Class A (mechanical) and Class B (judgment), `upgrade-dogfood` (`docs/v0.5.0/tier0-upgrade-path.md`);
- v0.5.1 `verify --profile t0..t4` and the content-digest verdict cache;
- axiom 8(b) noise-aware verdicts;
- the RSI scoreboard rows Performance and Upgrade;
- the cross-tier bench compass (STATE.md, 2026-12-06).

## 2. How things are organized, Tier 0 up to GNU C++

Dependencies point only downward: stricter code never calls laxer code. So the ladder is also the layering of a project:

| Rung | What lives there |
| :- | :- |
| −1 (future) | Assembly lane implementations. Each sits behind its Tier 0 C89 twin (the rule generalised to lane-targeted C in `docs/roadmap.md`, "Reference and target twins, automatic"), after the C-mastery gate. |
| 0 `portable` | Every kernel: algorithms, parsers, codecs, data structures, the runtime. Behaviour lives here. Its headers are C89 only, and C++ reaches it through the generated `.hpp` (CP 5.11). |
| 1 `c89_lp64` | Kernels that truly need LP64 (64-bit pointers or sizes), and nothing else. |
| 2 ISO C99–C23 | Code that needs a newer standard library or language feature and has not yet been lowered. |
| 3 GNU C / kernel C | Platform glue: OS, kernel and compiler-extension adapters. These are thin shells over Tier 0 kernels. |
| 4–5 ISO C++ / GNU C++ | The user's product: templates, RAII wrappers, the application. It consumes Tier 0 through the `.hpp`. It is a consumer and passenger and never descends (U12, "collapse the pieces, not the codebase"). |
| outside | `foreign_quarantine` shells (thin, capped and tierless) and `mode=adopted` projects. They sit beside the ladder, not on it. |

The target shape is a **thick bottom and a thin top**:
- most code and all behaviour at rung 0;
- every higher rung is a shell whose size the descent ratchet shrinks.

The C++ that stays at the top keeps its standard. Its only move is a *re-parent*: its kernels move to rung 0, and it includes the generated `.hpp`.

## 3. Normal descent (port and ratchet)

The goal is to move behaviour down without changing it, at the lowest inference cost.

1. **Peel, don't port wholesale.** `migrate --extract` splits a slice:
   - the kernels become a sibling at the target rung;
   - the remainder stays a shell at its old rung.

   The shell shrinks every step. Inference is never spent on code that can stay where it is.
2. **Order the work leaves first and hottest first:**
   - leaves of the call graph first, because nothing below them has to move;
   - within leaves, `@tartarus-hot` and bench-covered kernels first, because they carry the axiom-1 payoff.
3. **One rung per landed step.** A GNU C++ → `portable` jump stays possible in one session as a chain of rungs, each landed and proved. This matches the release axis's N → N+1 chaining.
4. **Each step is mechanical where a rule exists.** Every rung pair has a codemod set:
   - C99 → C89: hoisting declarations and converting comments, both in `migrate` today; `for`-scope hoisting, designated-initializer expansion, `//` comments, VLA rejection;
   - GNU C → ISO C: the `L1-gnu-inventory` items with a mechanical spelling;
   - ISO C → Tier 0: the preprocessor-free rewrites of CP 5.9–5.12a: `enum` and `extern const` constants, assertions as calls, and `@tartarus-inline` in place of inline switches.

   What no rule can decide is listed as named Class B items. Inference is spent only on those.
5. **Three proofs per step, all required:**
   - (a) **Behaviour:** `L4-diff-exec` against an immutable oracle. That is the frozen legacy trace, or, with no legacy source, the rung above as the oracle.
   - (b) **Speed:** the bench compass, at least 1.00× per workload inside the A/A band. It is mandatory for Tartarus's own cores and Themis, and advisory for users, because it may never block a correctness or portability step.
   - (c) **Findings:** they only shrink at the target rung.
6. **The ratchet records landings, not attempts.** An accepted step tightens the tier ratchet, and the landing is irreversible. A failed step leaves every record untouched.

## 4. Clean-room descent

Clean-room applies to Andrew's and Tartarus's own repos. It is licence hygiene and optional for users.

The rung above is a **specification source, never a code source**. Team A writes the five-section behavioural spec from what the higher-rung code observably does. Team B implements at the target rung without ever seeing that code, enforced by visibility rather than promise. Team C proves the result, on top of the normal step's three proofs:
- parity;
- the same ≥ 1.00× compass;
- the dual-metric similarity gate.

Each landed rung keeps its own spec and evidence log, archived privately. Later rungs are re-derived from behaviour, so the chain never contains a ported line.

Codemods are **not** used in a clean-room descent, because a mechanical rewrite is a port. The efficiency lever there is different:
- Team A's spec and negative fixtures are reused across rungs;
- the rung-0 implementation is usually written once from the top rung's behaviour, since clean-room has no reason to stop at intermediate rungs.

## 5. Mechanical precision: on-the-spot micro-benchmarks

Feasible with the machinery that exists. Nothing here is a new pass/fail gate until the post-v0.6.0 hold lifts.

- **Generated harnesses.** From the `@tartarus-hot` list, generate one bench adapter per symbol:
  - a fixed-seed input vector;
  - results consumed through the runtime writer, so the timed loop cannot be dead-code eliminated;
  - `-O2`, the same as `bench.go`;
  - pinned as generated files through the existing `benches[]`/`gen` machinery.

  The markers are sparse today (one real site), so the fallback set is every public function of the slice header.
- **Two speeds:**
  - **on the spot** (seconds): only symbols whose transitive sources changed, keyed by the verdict-cache digest; one native lane; three interleaved pairs; a ratio against the recorded per-symbol baseline;
  - **at milestone close or nightly** (minutes): the full 20-round A/A band, and the baselines are rewritten by the script, never by hand.
- **Verdict rule (CP 5.10, adopted):** a symbol is "slower" only when it falls below its previous kernel by more than the A/A spread. Instruction counts (`perf stat`) are an optional second signal, never the pass/fail axis. Emulator lanes (LEON3, DOS) ratchet only against their own history.
- **Risks:**
  - flaky benches turning into a prison (axiom 8);
  - benches eliminated as dead code;
  - thermal and neighbour noise, as with t_sha256's A/A minimum of 0.877;
  - a faster-but-different kernel reading as a regression against its own old baseline. Baselines are keyed by lane, compiler, image and `-O` level, so a moved image invalidates a baseline instead of regressing it.

## 6. Mechanical precision: upgrades by codemod, not by inference

- **One registry, two axes.** `upgrade/migrations/<from>-to-<to>.json` is already the v0.5.0 design. Each Class A entry grows into a codemod record:

  ```
  rule_id, match, rewrite, fixture_before, fixture_after,
  proof { relock: mechanical, parity: diff-exec | bench_oracle }
  ```

  Rung-descent codemods (§3.4) live in the same registry, keyed by rung pair instead of release pair.
- **AST, not text.** The only codemod shape shipped today is the word-boundary text rename. It cannot tell a struct field, a string or a same-named local from the target. The clang AST already drives the CP 5.11 export and `tartarus-lint`. Codemods must be expressible over the Tartarus-owned front end by v0.6.0, or they become throwaway Go.
- **Determinism:**
  - dry-run plan, then `--apply`;
  - run to a fixed point;
  - a second pass must report `NoChanges`;
  - golden before/after fixtures committed beside each rule.
- **Proof:**
  - the slice's gates are green after apply;
  - parity through `L4-diff-exec`, and `bench_oracle` where there is one;
  - a stamp or manifest re-pin stays a budget-free mechanical amendment.

  Implementation sources are not locked; the gates verify them. So a source codemod is proved by gates and parity, not by the lock.
- **What stays with a human or model:**
  - genuine semantic choices: enum or `extern const`, a status-type surface, public API renames, splitting an over-long function, algorithm changes.

  The dry-run plan names each one with its location and a hint (axiom 8a). The scoreboard's Upgrade row counts them, aiming at zero.
- **Evidence for the need.** CP 5.10's 1,048-site `T_ASSERT` → `t_assert`/`t_hot_assert` sweep and CP 5.11's 51 fixture headers stripped by script were codemods done by hand. Each release's rule changes multiply that cost across every user slice.

## 7. Proposed placement (each item marked proposed in `docs/roadmap.md`)

| Version | Item | Why there |
| :- | :- | :- |
| v0.4.1 | Script the CP 5.10 noise band into one bench verdict tool, reused by the descent compass and the on-the-spot tier. Derive budgets and baselines from measured runs. Document where each rung's code sits (§2) beside the ladder table in `docs/manifest.md`. | Cleanup theme; tools and docs only, no new gates. |
| v0.5.0 | Codemod records in the upgrade-path registry (release axis), with fixtures and a fixed-point proof. The same registry keyed by rung pair (ladder axis). `migrate` lands one rung per step, a skip needs a recorded reason, and a bench-compass row sits beside `portable_ratio`. The `--extract` re-parent leaves the C++ slice's ratchet untouched. A header-driven bench harness generator from `@tartarus-hot`. | The upgrade path is v0.5.0's first milestone, and `upgrade-dogfood` is its exit criterion. |
| v0.5.1 | Bench verdicts and per-rung verdicts join the content-digest cache, so the on-the-spot tier is a cache hit on unchanged code. The dual-run harness reports per-kernel A/A-banded ratios for the Go → C89 port. | The speed and cache release. |
| v0.6.0 | The Go → Tier 0 host rewrite is the descent's worked example: rows for the compass, diff-exec and the codemod hit rate. Codemods move onto the Tartarus-owned front end. | Ascension; libclang is retired. |
| v0.6.1 | The scoreboard's Performance row reports per-symbol ratios with bands. Its Upgrade row reports slices upgraded with zero hand edits and the count of Class B residue. | The scoreboard is automated there. |
| post-v0.6.0 | Blocking gates: a ladder-position ratchet (the rung last landed, shrink-only, written in Tier 0 C89); an on-the-spot bench gate; v0.7.0 Crucible reusing the per-symbol bench lane for as-deployed runs; v0.8.0 "Firewall" hosting the "spec from behaviour, never ported" check for clean-room descents. | The hold on new gates until Go retirement (STATE.md 2026-12-06). |

## 8. Open questions for the grill-mes

1. Should the descent compass be advisory for users forever, or blocking behind an opt-in manifest flag?
2. When there is no legacy source, is the rung above an acceptable oracle, or must Team A write the `T_DIFF:` expectations independently? (Tautology risk: the v0.4.1 Team A+ hook.)
3. Should the generated per-symbol benches be pinned in the slice lock or kept in a cache outside it?
4. Should a codemod that changes a locked test be allowed at all, or always be Class B?

## Proposals from the CP 6.2 side quest (2026-12-08; not locked, for the grill-me)

Drafted by DeepSeek from the CP 6.2 findings (shared-runtime size tax, hand-written export helpers, amendment budgets, e2e timeout and cleanup reaping, the analyzer and `t_assert`); citations spot-checked by the frontier. Open questions: `## Open questions` in `docs/roadmap.md`.

- [new] Add a rung-pair codemod to §3.4: "hoist a function into its own translation unit and slice" (match: any function reachable from one call site or marked `@tartarus-inline`; rewrite: new `.c` + manifest entry; proof: fixed point + byte-identical reports + the bench compass).  (why: the descent produces more small kernels that link into many slices, which is exactly the shape that pays the shared-runtime tax; the rename and comment codemods are the only rung codemods today; source: finding (a), `docs/research/ladder-descent-and-mechanical-precision.md:114-119`)
- [amend] §7's v0.4.1 row: extend "derive budgets and baselines from measured runs" with the amendment-budget formula and the runtime split/selector card, all tools and docs only.  (why: the row already owns budget derivation, and the amendment budget is the same class of hand-set constant that goes stale; source: finding (a), finding (c), `docs/research/ladder-descent-and-mechanical-precision.md:194`)
- [new] §7's post-v0.6.0 row: the ladder-position ratchet records link granularity per landed rung (how many symbols a rung's slice links that it does not call), shrink-only.  (why: a ratchet that only counts rung position lets a landing reintroduce a fat runtime link without any record changing; source: finding (a), `docs/research/ladder-descent-and-mechanical-precision.md:199`)
- [amend] §5's on-the-spot bench tier: state that harnesses key by symbol *and* TU, so a function that moves to its own file keeps its baseline instead of reading as a new symbol.  (why: the split changes where code lives without changing its speed, and the bench machinery must not report that as a regression or a gap; source: finding (a), `docs/research/ladder-descent-and-mechanical-precision.md:151-155`)

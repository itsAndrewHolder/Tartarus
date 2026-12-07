# Tartarus roadmap after v0.4.0 (Andrew's vision)

This is the single place that records Andrew's direction for releases after v0.4.0, gathered from conversations on 2026-12-04 and 2026-12-05. It is a pointer document, not a plan. Each release gets its own plan when it starts, and the plan's grill-me session can change anything here. Sources are linked so nothing depends on chat history.

## Standing axioms (apply to every release)

1. **Compliance never costs capability**, and that includes performance (mission, `docs/v0.4.0/mission.md`).
2. **Meet C and C++ users where they are.** Users who don't share the Tier 0 C89 view still get real value: C99–C23, GNU C ("the silly extensions" included), kernel C, ISO C++ and GNU C++. Tier 0 portable C89 is the gold path, shown and never forced (U1–U12, `docs/v0.4.0/research/c23-header-defines_decisions.md` and `cxx-tier-and-c-users_decisions.md`).
3. **The zealotry ladder** (U9), most to least strict: Tier 0 < `c89_lp64` < ISO C by year (c99–c23) < GNU C < ISO C++ by standard < GNU C++. A slice may depend only on equally or more strict slices.
4. **C++ story: "collapse the pieces, not the codebase"** (U12). C++ users keep their code at their standard; hot or critical kernels move into Tier 0 C89, which links into every C++ standard from C++98 to C++26 (measured 2026-12-05). "Collapse to the first C++ version" was rejected as meaningless for C++.
5. **Recursive self-improvement rule** (2026-12-04): every release upgrade raises all C code Tartarus relies on to that release's quality bar.
6. **Shrink-only foreign-dependency ledger** (Q26, `docs/foreign-deps.json`): no new LLVM-based tools; Clang is an oracle only.
7. **Preprocessor-free Tier 0** (Q43, Q44 amended by GM obj-constants Q1–Q8, CP 5.12a & 2026-12-06 empirical audit): from v0.4.0 M5 onward, Tier 0 C keeps **only `#include` and one whole-file valueless include guard per header** — zero function-like macros, zero conditional directives, and zero user object-like `#define` constants (replaced by anonymous `enum`, `extern const` + per-lane AST literal folding, block/file `static const`, composed 16-bit-safe `enum` ICEs, `tartarus gen table`, `t_const`, and linker-placed `extern volatile` MMIO structs at CP 12.15). Every future Tier 0 slice (v0.5.0 xr0, v0.6.0 host rewrite, microkernel) inherits this bar from day one.

## v0.4.1 — cleanup release

- **A cleanup release between v0.4.0 and v0.5.0** (Andrew, 2026-12-05). Scope is yet to be decided; it gets its own plan and review page before work starts.
- Candidates from CP 4.0b (2026-12-06): `L5-cbmc` reports carry the failing property and line (today only `VERIFICATION FAILED`); `FileSHA256` gets a path guard and `docs/cleanroom.md` documents that the spec-hash pin is checked on the host only; `t_wrap_add_u32` moves to the form GCC folds to one `add` at -O2 and -O3 (`s = a; if (b > MAX - a) { s -= (MAX - b) + 1; } else { s += b; }`; the current `(b - rem) - 1` form left branches in `t_sha256`, about 2x slower); the generated `docs/impl/l2-dos16.md` states the lane's 15 s budget.
- Candidates from SQLite design triage (2026-12-06, lightweight doc/process hooks only — no new Go gates): (1) extend Team A+ pre-spec probe hygiene so oracle assertions and negative fixtures originate from Team A rather than solely from Team B post-implementation (guarding `v0.5.0` clean-room xr0 against tautological agent tests); (2) add a lean ~20-item manual human release checklist (`docs/release-checklist.md`) ahead of `v0.4.1`/`v0.5.0`/`v0.6.0`.

## v0.5.0 — "Rubicon": xr0

- **First, before xr0 ingestion: a repeatable Tier 0 upgrade path** (Andrew, 2026-12-05). Every release step (0.5.0 → 0.5.1 → 0.6.0 → …) brings every Tier 0 slice in the project, and from v0.6.0 Tartarus itself, up to exactly the new release's standard through chained N → N+1 migrations, with a release-blocking upgrade dogfood: the recursive self-improvement rule (5) made mechanical. Preliminary plan and grill-me questions: `docs/v0.5.0/tier0-upgrade-path.md`.
- **Ingest xr0 by clean-room reimplementation** (xr0 findings, 2026-12-05): xr0's published design (abstracts, `setup`, `.clump`, propagation) is reimplemented clean-room, carrying no upstream code, in Tier 0 C89 slices behind a Tartarus-owned front end; upstream's 160 test cases are behavioural reference data only (Andrew, 2026-12-05). The features upstream never finished get built by us. xr0's own parser is not extended; there is no `tartarus-xr0` binary built from upstream sources. Upstream is near-abandonware (last blog Aug 2024, last substantive commit Apr 2025, master `cd306c2`, Apache-2.0) and parses only a C89 subset: `docs/v0.5.0/xr0-findings.md`. The v0.4.0 M14 readiness check is the starting point.
- **xr0 for C++** (2026-12-05): kept, not dropped (xr0 findings, 2026-12-05). C++ gets xr0-style verification through `t_lower` lowering into the new front end; the v0.4.0 C++ tiers (`cxx17/20/23_strict`, `gnu++17/20/23_linux`) are its groundwork.
- **xr0 for every C user** (2026-12-05): also kept (xr0 findings, 2026-12-05). C99–C23, GNU C and kernel C reach xr0-style verification through `t_lower` and the Tartarus-owned front end, since upstream xr0's parser is not extended.
- **xr0 and CBMC** (2026-12-05): make CBMC lighter and less costly. Direction (xr0 findings, 2026-12-05): xr0-style abstracts are projected to CBMC contracts, so a callee is proved once and its calls are replaced by the contract. Still to research:
  - Should xr0 take over checks CBMC does today?
  - Should xr0 fill CBMC's gaps when a check times out, crashes or can't model a construct?
  - Known CBMC 6.6 gaps (probed 2026-12-05): STL containers crash the frontend; C++ only up to `--cpp11`; GNU range designators are mis-modelled into false failures. The pre-screen list for these was deferred here from CP 4.6c (U11).
- The clean-room xr0-style engine as an accepted prover for `t_hot_assert` removal (non-axiomatic proofs only, Q13) — it must first gain `while`/`do` and sound `*`/`/`/`%`, which upstream lacks (xr0 findings, 2026-12-05).
- The `t_json` CBMC proof needs `TARTARUS_FORMAL_TIMEOUT=120` today; Andrew's low-priority call stands, but xr0 ingestion will not shrink this proof soon (xr0 findings, 2026-12-05): only abstract-to-contract projection can, so the timeout stays as is.
- Cppcheck replace target is v0.5.0 in the ledger. Andrew also marked Cppcheck a fork/ingestion candidate "in the distant future".
- Verified C preprocessor `t_cpp`: v0.5.0 or v0.6.0 candidate (Q24).

## v0.5.1 — Go host retirement preparation

- Dedicated prep release between v0.5.0 (xr0) and v0.6.0 (Ascension) making final preparations to eliminate all Go host code (`cmd/`, `internal/`), so Tartarus collapses cleanly into pure Tier 0 C89 in v0.6.0 (Andrew, 2026-12-06).
- **High-value iteration speed & latency improvements (Andrew, 2026-12-06):** because v0.6.0 converts a large volume of Go host code into verified Tier 0 C89, v0.5.1 must invest aggressively in making the build/verify/rewrite loop dramatically faster — whatever it takes (cutting end-to-end latency, container/image rebuild overhead, gate parallelism, incremental/cached runs, and fast inner-loop feedback) so turning Go code into Tier 0 C89 runs at high velocity.
- **Test stratification & content-digest verdict caching (SQLite lesson 4, 2026-12-06):** declare verification profiles (`verify --profile t0..t4` driven from the tier matrix) plus content-digest-keyed gate verdict caches (`slice + deps + toolchain + image`) so the `v0.6.0` Go→C89 rewrite runs fast and the cache format carries straight into the pure-C89 host.

## v0.6.0 — "Ascension": proof by building, and Tartarus becomes Tier 0

- **Delete the Go host code (`cmd/`, `internal/`) and rewrite Tartarus itself as true Tier 0 C89** (Andrew, 2026-12-04; confirmed for v0.6.0 on 2026-12-05). The retirement no longer waits on an xr0-derived front end (xr0 findings, 2026-12-05): the Tartarus-owned front end is the libclang replacement. The 2026-12-04 note allowed "v0.6.0 or the release after". When that release is planned, the ledger gains a `go-toolchain` replace target. This is the recursive self-improvement path: the tool that enforces Tier 0 is itself Tier 0.
- Replace libclang in `tartarus-lint` with the **Tartarus-owned front end** (ledger target stays v0.6.0, Q26); it is clean-room from xr0's design, not an extension of xr0's parser (xr0 findings, 2026-12-05).
- Build and verify a microkernel proof of concept from the v0.4.0 building blocks plus the clean-room xr0-style engine (mission release arc; xr0 findings, 2026-12-05).
- Weak-memory proofs, proposed direction (xr0 findings, 2026-12-05; needs Andrew's confirmation): GenMC stays dropped (Q26), and the lanes would be DRF-SC plus `t_threads` confinement plus CBMC `goto-instrument --mm` and litmus lanes; herd7 is used only by explicit oracle decision. The mission arc's GenMC sentence is superseded here, not silently rewritten.

## Research directions for the xr0 reimplementation

Verdicts on the four 2026-12-05 ideas (abstracts→CBMC contracts, `t_lower`, C++ boundary models, weak memory designed out), the capability table and the novel ideas live in `docs/v0.5.0/xr0-findings.md` §7–§10. They are proposals until a v0.5.0 grill-me locks them.

## Post-v0.6.0 direction (SQLite lessons, 2026-12-06)

Held off intentionally until after `v0.6.0` Go retirement so new gates are written once in Tier 0 C89 (never as throwaway Go) and land after `v0.5.0` xr0 and `v0.5.1` verdict caching:

- **v0.6.x:** generalized N-th-failure fault sweeps (`L4-faultsweep` across `t_spill`/`t_arena`/`t_os`/`t_threads` over a shared fault-plan schema) and a dedicated `L0-reproducible` attestation gate building on CP 4.13.
- **v0.7.0 ("Crucible" — as-deployed verification):** (1) proof-backed defensive-site classification keyed by hidden `T_ASSERT`/`T_HOT_ASSERT` site IDs (no macros, zero deviations; strict prerequisite for MC/DC floors); (2) as-deployed amalgamation MC/DC (`L4-mcdc` + `L0-export-parity`); (3) spill/VFS crash-consistency snapshot testing (`L4-crash` + secret-page-never-in-snapshot invariant); (4) compiler/optimization binary equivalence (`L4-objequiv` over `{gcc, clang} × {O0, O2, O3, Os, lto}`).
- **v0.8.0 ("Firewall" — agent-era trust):** test provenance (`L0-test-provenance`), tautological-test detection (`T-L4-TAUTOLOGY`), independent-spec-oracle requirement for agent behavior changes, mandatory negative fixture via `repro`, and `review --adjudicate` for axiom/lock/catalogue changes.
- **v1.0:** structured JSON-attested human release checklist (~120–200 items with a meta-check rejecting no-op `auto` items) and running Tartarus's own pure-C89 corpus through the full pipeline.

## Later or undecided

- MISRA C++:2023 (TC1:2026) covers C++17 only. Buying it would allow a claim only for `cxx17_strict` and would need a new checker, so it's not planned and could be revisited after xr0-for-C++ (2026-12-05).
- Distro packaging: a v0.4.0 stretch goal.

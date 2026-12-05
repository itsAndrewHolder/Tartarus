# Tartarus roadmap after v0.4.0 (Andrew's vision)

This is the single place that records Andrew's direction for releases after v0.4.0, gathered from conversations on 2026-12-04 and 2026-12-05. It is a pointer document, not a plan. Each release gets its own plan when it starts, and the plan's grill-me session can change anything here. Sources are linked so nothing depends on chat history.

## Standing axioms (apply to every release)

1. **Compliance never costs capability**, and that includes performance (mission, `docs/v0.4.0/mission.md`).
2. **Meet C and C++ users where they are.** Users who don't share the Tier 0 C89 view still get real value: C99–C23, GNU C ("the silly extensions" included), kernel C, ISO C++ and GNU C++. Tier 0 portable C89 is the gold path, shown and never forced (U1–U12, `docs/v0.4.0/research/c23-header-defines_decisions.md` and `cxx-tier-and-c-users_decisions.md`).
3. **The zealotry ladder** (U9), most to least strict: Tier 0 < `c89_lp64` < ISO C by year (c99–c23) < GNU C < ISO C++ by standard < GNU C++. A slice may depend only on equally or more strict slices.
4. **C++ story: "collapse the pieces, not the codebase"** (U12). C++ users keep their code at their standard; hot or critical kernels move into Tier 0 C89, which links into every C++ standard from C++98 to C++26 (measured 2026-12-05). "Collapse to the first C++ version" was rejected as meaningless for C++.
5. **Recursive self-improvement rule** (2026-12-04): every release upgrade raises all C code Tartarus relies on to that release's quality bar.
6. **Shrink-only foreign-dependency ledger** (Q26, `docs/foreign-deps.json`): no new LLVM-based tools; Clang is an oracle only.

## v0.5.0 — "Rubicon": xr0

- **Ingest xr0** as `tartarus-xr0`, a Tier 0 port that is faster and leak-free, and finish its features following xr0's own vision and roadmap (xr0.dev: vision-roadmap, learn, theses). The v0.4.0 M14 readiness check is the starting point.
- **xr0 for C++** (2026-12-05): extend xr0 to C++. The v0.4.0 C++ tiers (`cxx17/20/23_strict`, `gnu++17/20/23_linux`) are its groundwork.
- **xr0 for every C user** (2026-12-05): C99–C23, GNU C and kernel C benefit from the scope expansion too, not only Tier 0.
- **xr0 and CBMC** (2026-12-05): make CBMC lighter and less costly. Open questions to research before deciding, since Andrew isn't sure of xr0's exact role:
  - Should xr0 take over checks CBMC does today?
  - Should xr0 fill CBMC's gaps when a check times out, crashes or can't model a construct?
  - Known CBMC 6.6 gaps (probed 2026-12-05): STL containers crash the frontend; C++ only up to `--cpp11`; GNU range designators are mis-modelled into false failures. The pre-screen list for these was deferred here from CP 4.6c (U11).
- xr0 as an accepted prover for `t_hot_assert` removal (non-axiomatic proofs only, Q13).
- The `t_json` CBMC proof needs `TARTARUS_FORMAL_TIMEOUT=120` today; Andrew expects xr0 to shrink CBMC's scope, so this isn't reworked before then.
- Cppcheck replace target is v0.5.0 in the ledger. Andrew also marked Cppcheck a fork/ingestion candidate "in the distant future".
- Verified C preprocessor `t_cpp`: v0.5.0 or v0.6.0 candidate (Q24).

## v0.6.0 — "Ascension": proof by building, and Tartarus becomes Tier 0

- **Delete the Go host code (`cmd/`, `internal/`) and rewrite Tartarus itself as true Tier 0 C89** (Andrew, 2026-12-04; confirmed for v0.6.0 on 2026-12-05). The 2026-12-04 note allowed "v0.6.0 or the release after". When that release is planned, the ledger gains a `go-toolchain` replace target. This is the recursive self-improvement path: the tool that enforces Tier 0 is itself Tier 0.
- Replace libclang in `tartarus-lint` with an xr0-derived front end (ledger target v0.6.0, Q26).
- Build and verify a microkernel proof of concept from the v0.4.0 building blocks plus the xr0 engine (mission release arc).
- Weak-memory proofs. **Open conflict:** the mission arc says GenMC, but locked Q26 dropped GenMC (LLVM-based) and `plan.md` says weak memory goes through CBMC tooling or litmus tests later. Settle this when v0.6.0 is planned.

## Later or undecided

- MISRA C++:2023 (TC1:2026) covers C++17 only. Buying it would allow a claim only for `cxx17_strict` and would need a new checker, so it's not planned and could be revisited after xr0-for-C++ (2026-12-05).
- Distro packaging: a v0.4.0 stretch goal.

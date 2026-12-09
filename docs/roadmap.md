# Tartarus roadmap after v0.4.0 (Andrew's vision)

This is the single place that records Andrew's direction for releases after v0.4.0, gathered from conversations on 2026-12-04 and 2026-12-05. It is a pointer document, not a plan. Each release gets its own plan when it starts, and the plan's grill-me session can change anything here. Sources are linked so nothing depends on chat history.

## Standing axioms (apply to every release)

1. **Compliance never costs capability**, and that includes performance (mission, `docs/v0.4.0/mission.md`).
2. **Meet C and C++ users where they are.** Users who don't share the Tier 0 C89 view still get real value: C99–C23, GNU C ("the silly extensions" included), kernel C, ISO C++ and GNU C++. Tier 0 portable C89 is the gold path, shown and never forced (U1–U12, `docs/v0.4.0/research/c23-header-defines_decisions.md` and `cxx-tier-and-c-users_decisions.md`).
3. **The zealotry ladder** (U9), most to least strict: Tier 0 < `c89_lp64` < ISO C by year (c99–c23) < GNU C < ISO C++ by standard < GNU C++. A slice may depend only on equally or more strict slices.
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
   Tier -1 (assembly) inherits this bar.

## Release drafts and the RSI loop (2026-12-08)

The overarching goal of every release is **recursive self-improvement (RSI)**: each release makes Tartarus better at making itself, and the agents using it, better. Rough drafts, which are not locked and feed each release's grill-me:
- `docs/v0.4.1/draft.md`: trustworthy gates and the first RSI baseline.
- `docs/v0.5.0/draft.md`: the upgrade path, then a Tartarus-owned proof engine.
- `docs/v0.5.1/draft.md`: a fast rewrite loop and an exact Go→C89 oracle.
- `docs/v0.6.0/draft.md`: Tartarus becomes Tier 0, with a bootstrap fixed point.
- `docs/v0.6.1/draft.md`: hardened self-hosting and an automated scoreboard.
- `docs/v0.7.0/draft.md`: Crucible, as-deployed verification on Tartarus first.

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

The libc architecture recorded on 2026-12-07 (`tplibc-core`, `tplibc-hosted`, `tglibc`; no combined libc) and the Tier -1 design below stay valid; only their schedule moves behind this gate. They are no longer v0.7.0–v0.8.0 work.

## v0.4.1 — cleanup release

- **A cleanup release between v0.4.0 and v0.5.0** (Andrew, 2026-12-05). Scope is yet to be decided; it gets its own plan and review page before work starts.
- Candidates from CP 4.0b (2026-12-06): `L5-cbmc` reports carry the failing property and line (today only `VERIFICATION FAILED`); `FileSHA256` gets a path guard and `docs/cleanroom.md` documents that the spec-hash pin is checked on the host only; `t_wrap_add_u32` moves to the form GCC folds to one `add` at -O2 and -O3 (`s = a; if (b > MAX - a) { s -= (MAX - b) + 1; } else { s += b; }`; the current `(b - rem) - 1` form left branches in `t_sha256`, about 2x slower); the generated `docs/impl/l2-dos16.md` states the lane's 15 s budget.
- Candidates from CP 5.10 (2026-12-08, axiom 8 "handhold harder"), all gate defects a weak agent could only loop on:
  - (1) **Noise band for the head-to-heads.** *Rule adopted in CP 5.10 (Andrew, 2026-12-08):* every cell ≥ 1.00× in two pinned runs, and no cell below the previous kernel, measured in the same session, by more than the A/A spread of the two runs. Remaining for v0.4.1: script it into both head-to-head scripts (pre-kernel build, two runs, verdict) instead of the hand procedure in the CP 5.10 done-log row.
  - (2) ~~`L4-asm-check` follows the L2 16→32 fallback.~~ Fixed in CP 5.10: the dos16 compile error that triggers the CP 2.10a fallback is skipped when dos32 is selected, and the dos32 lane inspects the code.
  - (3) **Fixture `33_size_budget` re-tuned automatically.** Its budget (measured − 1) went stale when CP 5.7/5.8 grew the LEON3 runtime; CP 5.10 reset it by hand to 12,695. Derive it from a measured run instead of a hand-set constant.
  - (4) **Full E2E bounded at 60 minutes in `make test-e2e`.** Go's 10-minute default kills the suite midway.
  - (5) **The full suite runs at every milestone close, not only at the gate**, so pre-existing failures surface early.
  - (6) **Bench and head-to-head scripts take the image from one place.** The pinned image lacks `opencode`; the JSON script needs the archived spec path.
  - (7) **Card Verify regexes are tested against the live tree when a card is written.** CP 5.10's "no id in source" regex matched about 60 ordinary calls.
- Candidates from SQLite design triage (2026-12-06, lightweight doc/process hooks only — no new Go gates): (1) extend Team A+ pre-spec probe hygiene so oracle assertions and negative fixtures originate from Team A rather than solely from Team B post-implementation (guarding `v0.5.0` Zeus against tautological agent tests); (2) add a lean ~20-item manual human release checklist (`docs/release-checklist.md`) ahead of `v0.4.1`/`v0.5.0`/`v0.6.0`.

## v0.5.0 — "Rubicon": Zeus

- **First, before Zeus ingestion: a repeatable Tier 0 upgrade path** (Andrew, 2026-12-05). Every release step (0.5.0 → 0.5.1 → 0.6.0 → …) brings every Tier 0 slice in the project, and from v0.6.0 Tartarus itself, up to exactly the new release's standard through chained N → N+1 migrations, with a release-blocking upgrade dogfood: the recursive self-improvement rule (5) made mechanical. Preliminary plan and grill-me questions: `docs/v0.5.0/tier0-upgrade-path.md`.
- **Ingest Zeus** (internal findings, 2026-12-05): Zeus's design (abstracts, `setup`, `.clump`, propagation) is built as Tartarus's own, carrying no reference code, in Tier 0 C89 slices behind a Tartarus-owned front end; the reference's 160 test cases are behavioural reference data only (Andrew, 2026-12-05). The features the reference never finished get built by us. No existing parser is extended; there is no `tartarus-zeus` binary built from reference sources. The reference is near-abandonware (last blog Aug 2024, last substantive commit Apr 2025, master `cd306c2`, Apache-2.0) and parses only a C89 subset: internal findings (2026-12-05). The v0.4.0 M14 readiness check is the starting point.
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

## v0.6.0 — "Ascension": proof by building, and Tartarus becomes Tier 0

- **Delete the Go host code (`cmd/`, `internal/`) and rewrite Tartarus itself as true Tier 0 C89** (Andrew, 2026-12-04; confirmed for v0.6.0 on 2026-12-05). The retirement no longer waits on a Zeus-derived front end (internal findings, 2026-12-05): the Tartarus-owned front end is the libclang replacement. The 2026-12-04 note allowed "v0.6.0 or the release after". When that release is planned, the ledger gains a `go-toolchain` replace target. This is the recursive self-improvement path: the tool that enforces Tier 0 is itself Tier 0.
- Replace libclang in `tartarus-lint` with the **Tartarus-owned front end** (ledger target stays v0.6.0, Q26); it is Tartarus's own front end, not an extension of the reference parser (internal findings, 2026-12-05).
- Build and verify a microkernel proof of concept from the v0.4.0 building blocks plus the Zeus engine (mission release arc; internal findings, 2026-12-05).
- Weak-memory proofs, proposed direction (internal findings, 2026-12-05; needs Andrew's confirmation): GenMC stays dropped (Q26), and the lanes would be DRF-SC plus `t_threads` confinement plus CBMC `goto-instrument --mm` and litmus lanes; herd7 is used only by explicit oracle decision. The mission arc's GenMC sentence is superseded here, not silently rewritten.

## Research directions for the Zeus implementation

Verdicts on the four 2026-12-05 ideas (abstracts→CBMC contracts, `t_lower`, C++ boundary models, weak memory designed out), the capability table and the novel ideas live in internal findings (2026-12-05) §7–§10. They are proposals until a v0.5.0 grill-me locks them.

## Post-v0.6.0 direction (SQLite lessons, 2026-12-06)

Held off intentionally until after `v0.6.0` Go retirement so new gates are written once in Tier 0 C89 (never as throwaway Go) and land after `v0.5.0` Zeus and `v0.5.1` verdict caching:

- **v0.6.x:** generalized N-th-failure fault sweeps (`L4-faultsweep` across `t_spill`/`t_arena`/`t_os`/`t_threads` over a shared fault-plan schema) and a dedicated `L0-reproducible` attestation gate building on CP 4.13.
- **v0.7.0 ("Crucible" — as-deployed verification):** (1) proof-backed defensive-site classification keyed by hidden `T_ASSERT`/`T_HOT_ASSERT` site IDs (no macros, zero deviations; strict prerequisite for MC/DC floors); (2) as-deployed amalgamation MC/DC (`L4-mcdc` + `L0-export-parity`); (3) spill/VFS crash-consistency snapshot testing (`L4-crash` + secret-page-never-in-snapshot invariant); (4) compiler/optimization binary equivalence (`L4-objequiv` over `{gcc, clang} × {O0, O2, O3, Os, lto}`).
- **v0.8.0 ("Firewall" — agent-era trust):** test provenance (`L0-test-provenance`), tautological-test detection (`T-L4-TAUTOLOGY`), independent-spec-oracle requirement for agent behavior changes, mandatory negative fixture via `repro`, and `review --adjudicate` for axiom/lock/catalogue changes.
- **v1.0:** structured JSON-attested human release checklist (~120–200 items with a meta-check rejecting no-op `auto` items) and running Tartarus's own pure-C89 corpus through the full pipeline.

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

1. **Shared specification, per-lane assembly → the Tier 0 twin is the spec.** Every Tier -1 slice has a Tier 0 C89 twin with the same header and contract. The twin is already proven (CBMC now, Zeus from v0.5.0) and serves as the behavioural oracle: diff-exec on every lane, plus binary-level equivalence once `L4-objequiv` exists (v0.7.0). This replaces the brief's Lean 4 extraction without adding a foreign tool. Lean 4 or another proof assistant goes through the shrink-only foreign-dependency ledger like anything else; propose it only if twin-equivalence proves too weak.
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
5. **Count instructions first.** CP 5.7–5.10 showed portable C89 beating upstream C by 1.05–1.23× (`t_sha256`) and 1.01–8× (`t_json`). Tier -1 is for what remains after that.

## Later or undecided

- MISRA C++:2023 (TC1:2026) covers C++17 only. Buying it would allow a claim only for `cxx17_strict` and would need a new checker, so it's not planned and could be revisited after Zeus-for-C++ (2026-12-05).
- Distro packaging: a v0.4.0 stretch goal.

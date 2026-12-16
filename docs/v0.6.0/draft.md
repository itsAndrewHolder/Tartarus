# v0.6.0 "Tempering" rough draft — the stress test's lessons, and libclang out

> **Go until Ambrosia (Andrew, 2026-12-16; `docs/research/go-until-ambrosia_decisions.md`):** "We're keeping Golang until we ascend to Ambrosia." v0.6.0 is now the msvcrt.dll stress test's lessons patched into the Go host and the C slices, plus milestone 3 below (front end stage 2 replaces libclang, Cppcheck's fate decided beside it; Q4). Milestones 1, 2 and 4 (the port and the host's bootstrap fixed point) are dropped; diverse double-compiling moves to the owned C89 compiler and the Ambrosia Stage-0 seed (Q5). Milestones 5 and 6 (microkernel PoC, weak memory) move to v0.6.x (`docs/v0.6.1/draft.md`). The name "Ascension" moves to the Ambrosia handoff (Q10). The rest of this draft is the 2026-12-08 to 2026-12-12 plan, kept as history; the C89-host parts apply to nothing until a later grill-me re-scopes them.

> Preliminary rough draft (2026-12-08). It is not a plan and not locked. Canonical direction: `docs/roadmap.md` → v0.6.0, including "RSI scoreboard".

## Rev 8.3 changes (Andrew, 2026-12-12; grill-me on the plan of attack)

Decision rows Q1–Q20 in `docs/v0.4.0/STATE.md` ("Rev 8.3 decisions").

- **Diverse double-compiling at the fixed point (Q20b, 1–2 cards).** Milestone 4's bootstrap fixed point also builds C1 from the same source with at least two independent C89 compilers, one an archived pre-project binary release pinned by hash (a binary released before the project began, not old source rebuilt today; a cross compiler of our own is not an independent partner), and requires the resulting hosts to agree. This card must name its partner compilers, and it is where the trust-role column for `docs/foreign-deps.json` (not adopted in Rev 8.3, because today's chain is small and the ledger already lists every foreign tool) is revisited. Not a language feature: the defence against "Reflections on Trusting Trust" is the build chain, and bloat is a trust bug.
- **M8's C++ checks (Q7).** The v0.4.0 MISRA checks are C++ on libclang with encoding-independent specifications and fixtures; milestone 3 rewrites them over the owned front end with identical lint output, or libclang stays one release with a recorded reason (open question 3).
- **Cppcheck (Q12).** Its ledger row now targets this release: replace, fork or keep is decided with the front end, with evidence.
- **Size, measured (2026-12-12):** 63,605 non-test Go lines plus 39,599 test lines (`internal/gates` alone 24,772), and 3,607 lines of C++ in `tartarus-lint` before M8 adds to it; open question 1's "about 43K" is superseded. The port order comes from the import graph by script (`go list -deps`), never by hand.
- **Breadth after this release:** wave 2 (v0.6.x) and the items moved past v0.6.0 are listed in `docs/v0.6.1/draft.md`, "Moved past v0.6.0 by Rev 8.3".

## Theme

The tool that enforces Tier 0 becomes Tier 0. The Go host is deleted and rewritten in Tier 0 C89. The Tartarus-owned front end replaces libclang in `tartarus-lint`, and a microkernel proof of concept shows the building blocks compose. This is the first full turn of the C RSI loop: Tartarus verifies the code that verifies code.

## RSI thread

- **Bootstrap, compiler-style.**
  1. The last Go binary verifies the first C89 host, C1.
  2. C1 verifies itself and rebuilds as C2.
  3. C2 verifies itself and rebuilds as C3.
  4. The release requires C2 and C3 to be bit-identical (CP 4.13 reproducibility) with matching reports. The fixed point proves self-verification is stable.
- **Self-upgrade.** From v0.6.0 the v0.5.0 upgrade path applies to Tartarus's own source, so each later release lifts Tartarus to its new bar automatically.
- **Zero penalty applied to Tartarus itself.** The C89 host must be at least as fast as the Go host on the dual-run corpus (≥ 1.00× under the paired rule of `internal/timing/timing.go`: old/new ≥ 1 − the larger A/A spread, spread at most 5%; axiom 8b; Rev 8.3 Q17 wording). A gap is a stop-and-report item, exactly as for slices; blocking starts in v0.6.1 with the automated scoreboard.
- **Ledger.** `go-toolchain` and `libclang-frontend` leave it.

## Rough milestones

1. Port the leaves (diag, contract, fix, export, gen), each report-identical through the dual-run harness.
2. Port `gates` (18.3K Go lines) layer group by layer group (L0, L1, L2/L3 lanes, L4, L5). L2/L3 are ported as one table-driven bare-metal runner (QEMU machine or our own simulator for the DSP lanes, which is C89 already and needs no port, compiler, crt0, linker script, UART, exit, trap marker per row), so the architecture lane plan's later lanes are rows, not code [**Decided (Andrew, 2026-12-10, grill-me B2a to B12):** the lanes added in v0.4.1 are ported as table rows: `L2-x86-bare32`, `L3-avr`, the C28x and C3x machines, and CHERI-RISC-V. The row shape gains a compile-only kind for the opt-in `cl2000` lane, which runs no code and stays outside CI] (`docs/roadmap.md`, "Architecture lane plan").
3. Front end, stage 2: it replaces libclang in `tartarus-lint`, and lint output stays identical on the fixture corpus.
4. Bootstrap fixed point, then delete the Go code, as its own commit after the fixed point holds.
5. Microkernel PoC from the v0.4.0 blocks (`t_threads`, `t_pool`, linker-placed MMIO, riscv64-virt), verified by Zeus on the host. Zeus verifies the kernel; it is not linked into it, so the freestanding link-map criterion applies to the kernel only.
6. Weak memory: DRF-SC plus `t_threads` confinement plus `goto-instrument --mm` and litmus lanes. GenMC stays dropped. Needs Andrew's confirmation; exit: either the litmus lanes are green on the PoC, or the slip to v0.6.x is recorded with a reason.

## Exit criteria (draft)

- No Go code is left. The C89 host passes its own full suite, the fixed point holds, and every E2E fixture's report matches the last Go release.
- Carry every runtime pilot regression into the replacement component's acceptance suite. Replay the corrected reference and the C implementation against the expected result before retiring the old path. Check lint findings, fix ranges, valid controls and runtime behaviour. A shared mistake fails both implementations. Reconcile outstanding repairs with the next release plan.
- `tartarus-lint` builds without libclang.
- The strictness guard (`scripts/strictness-check.sh`, CP 8.11a) gets C-source detectors for the Go-source ones (kinds g and i) as the Go host goes, and its name-keyed check sees a slice, file or path name held in a constant, not only a literal at the comparison (Andrew 2026-12-14: no fix in the Go-era guard; the rewrite closes it, STATE.md "Found during CP 8.11c").
- The microkernel PoC boots on riscv64-virt with no libc symbols in the link map.
- Scoreboard: Tartarus is 100% Tier 0 and handholding does not regress. Host speed against Go is reported (stop-and-report on a gap outside the A/A band); it blocks from v0.6.1.

## Risks and open questions

1. **Size.** About 43K Go lines likely becomes 60–90K C89 lines (a guess; measure it on the v0.5.1 pilots). The port lands in v0.6.0 and hardening in v0.6.1.
2. Does the bootstrapped host or the last Go binary run the first upgrade? This is upgrade-path question 5.
3. Is the front end required in v0.6.0, or can libclang stay one more release if the port runs late? Slipping a ledger target needs a recorded reason. (This is the C++ libclang dependency, not Go: "no Go code is left" does not slip.)

## Proposals from the owned-compiler ruling (2026-12-10; not locked, for the grill-me)

Roadmap axiom 10 (Andrew, 2026-12-10): on a long enough timeframe Tartarus owns its C89 compiler as well as its libc, portable to every place C89 exists. The compiler itself comes after the C mastery gate, but v0.6.0's front end is its seed, so cheap choices now avoid a rewrite later.
- [new] **The front end ends at a target-neutral boundary.** It produces a typed AST, or an IR, that a code generator could consume later; `tartarus-lint` is its first client, not its only one.  (acceptance: the front end's output types name no host or lint concept, and one fixture dumps that output)
- [new] **The data model is a parameter, never a constant.** Type widths, `CHAR_BIT` (at least 8, axiom 9), signedness and byte order come from a target row, the same registry the lanes use [**Decided (Andrew, 2026-12-10, grill-me B2a):** the row also carries a char-width fact, which v0.4.1 already sets for its lanes, so the front end reads it and never a constant], so a 16-bit-byte reach target such as TI C2000 is one row.  (acceptance: a test runs the front end's constant folding and `sizeof` under `CHAR_BIT = 16` and under 8)

## Proposals from the CP 6.2 side quest (2026-12-08; not locked, for the grill-me)

Drafted by DeepSeek from the CP 6.2 findings (shared-runtime size tax, hand-written export helpers, amendment budgets, e2e timeout and cleanup reaping, the analyzer and `t_assert`); citations spot-checked by the frontier. Open questions: `## Open questions` in `docs/roadmap.md`.

- [new] Make the export/selector port a gated prerequisite of milestone 4 (delete the Go code). Reconciled with the roadmap's open-question answer 3: the scan is re-specified over the front end in v0.5.0 milestone 2, and milestone 4 here stays blocked until the Tier 0 version produces byte-identical selection on the whole fixture corpus.  (why: both live in Go today (`internal/export`), so "no Go code is left" cannot hold unless they have been re-specified earlier in the milestone order; source: finding (a), finding (b), `docs/v0.6.0/draft.md:25`)
- [amend] Bootstrap fixed point: C2 and C3 must be bit-identical *and* produce identical size reports and identical export symbol sets, so link selection is inside the fixed point rather than beside it.  (why: a self-hosting compiler-style bootstrap that only compares bytes proves the code, not the link set that decides what ships; source: finding (a), `docs/v0.6.0/draft.md:12-15`)
- [new] The C89 host organises its own runtime one function per TU from C1, and the DOS/LEON3 rule is stated in the host's build: no section GC, selection by object.  (why: the host inherits the slices' link model; adopting it at C1 is free, adopting it after the port is another 43K-line sweep; source: finding (a), finding (c), `docs/v0.6.0/draft.md:38`)
- [new] Port the container reaper with label scoping (`t_os` exec plus the job label), and add the fixture that a cleanup with a foreign job id removes nothing.  (why: the Go reaper's behaviour is the one finding (d) defect that would follow the port into the host, where it would be harder to patch; source: finding (d), `internal/docker/runner.go:56-92`)

## Proposals from the Zeus and verification-cost research (2026-12-08; not locked, for the grill-me)

Drafted by the frontier. Zeus is part of Tartarus, so the self-hosted Tartarus verifies itself with it.

- [amend] **"Tartarus verifies itself" means Zeus verifies the host.** CBMC cannot prove a 60–90K-line host; Zeus's per-function check can. Exit: every C89 host function, Zeus included, carries an abstract and verifies with no axiomatic annotation; CBMC proves only the leaf arithmetic slices.  (why: without it the self-verification claim is lint and tests only; sequencing: needs Zeus loops (v0.5.0 Z3) and the v0.5.1 measured full-package run — the host is loop-heavy and Tiers 0–3 ban recursion, so recursion support is not on this path; acceptance: the report shows every host function with an abstract, `proved` share at or above the v0.5.0 floor, and zero axioms)
- [amend] **Zeus verdicts join the bootstrap fixed point.** C2 and C3 must also produce identical Zeus verdict sets, so the prover that verifies the host is itself inside the fixed point.  (acceptance: the fixed-point check diffs the verdict sets and fails on any difference)
- [new] **CBMC stays, on the last rung, with a recorded ledger reason.** After Go retirement CBMC remains the bit-precise prover for residual value properties (equivalence, arithmetic correctness); its ledger entry records why no Tier 0 replacement is planned yet, and the report shows the share of properties it settles (target: falling release over release).  (acceptance: the ledger row carries a reason, and `settled_by` counts are in the report)
- [new] **The microkernel PoC is Zeus-verified, not only CBMC-verified.** The PoC's ownership and lifetime properties (pool handles, MMIO windows, thread stacks) are exactly Zeus's domain.  (acceptance: the PoC's functions all carry abstracts and verify)
- [new] **The cost ladder ports as it stands.** Whatever rungs exist at v0.5.1 close (language restriction, exhaustive small domains, Zeus, projection, lemmas, per-harness SAT) are ported with `settled_by` and the cache key unchanged, so adding a rung later never means re-porting L5.
- [new] **The declared-gap ledger survives the port.** The `not_checked` rows and their reasons carry over byte-identically through the dual-run harness; deleting the Go host must not delete the record of what is unproven.
- [amend] The CP 6.2 proposals above gain acceptance checks: selector port — byte-identical selection on the whole fixture corpus; bootstrap size and symbol sets — the fixed-point check diffs both; one function per TU in the host — the host build lists one object per function; label-scoped reaper — a foreign-id cleanup fixture removes nothing.

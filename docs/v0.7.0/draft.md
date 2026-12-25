# v0.7.0 "Crucible" rough draft — as-deployed verification, on Tartarus first

> Preliminary rough draft (2026-12-08). It is not a plan and not locked. Canonical direction: `docs/roadmap.md` ("Post-v0.6.0 direction" v0.7.0, "RSI scoreboard", "C mastery before the unknown").
>
> **Entry condition:** v0.6.1 is released. Its automated scoreboard, self-upgrade drill and host fault sweeps are the baseline v0.7.0 is measured against. [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** the baseline is the scoreboard, the self-upgrade drill and the fault sweeps over the C slices and Horkos; the Go host is excluded.] **Release pattern:** every X.Y.0 is followed by an X.Y.1 that hardens and measures it, so v0.7.0 is followed by v0.7.1.

## Theme

Verify what actually ships, not only the source. The four Crucible items from the SQLite lessons each apply to the self-hosted Tartarus first, then to users: [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** each applies to the C slices and the seed path first, then to user slices; the Go host is excluded.]

1. **Proof-backed defensive-site classification.** Keyed by the hidden assertion site ids from CP 5.8, with no macros and zero deviations. It is the strict prerequisite for MC/DC floors.
2. **As-deployed MC/DC.** `L4-mcdc` measured on the exported amalgamation, plus `L0-export-parity`: the exported drop-in behaves exactly like the verified slice.
3. **Crash-consistency snapshot testing.** `L4-crash` over spill and VFS state (question, review 2026-12-22: no release builds a VFS, so what is the subject besides the spill state?), plus the invariant that a secret page never appears in a snapshot.
4. **Binary equivalence across compilers and optimisation levels.** `L4-objequiv` over `{gcc, clang} × {O0, O2, O3, Os, lto}`.

## RSI thread

- **Tartarus's own release is the first Crucible subject.** [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** the first Crucible subject is the C slices and the seed path, then user slices; the Go host is excluded.]
  - The C slices and the seed path reach the MC/DC floor on their own exported builds. [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** the MC/DC floor subject is the C slices and the seed path; the Go host is excluded.]
  - What must pass crash-consistency tests is the spill and VFS state of the C slices and the seed path. [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** the Go host's own state files (`.tartarus-state.json`, locks, the verdict cache) are excluded from the subject.]
  - The builds of the C slices and the seed path are equivalent across compilers and optimisation levels. [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** the Go host's binary is excluded from `L4-objequiv`; the subject is the C slices and the seed path.]
- **What Crucible finds feeds axiom 8.** Every new gate ships with a fix or a hint plus an example, and its own negative fixtures. TartarusBench grows tasks for the new defect classes, and its numbers must not regress against v0.6.1.

## Explicitly not in v0.7.0 (Andrew, 2026-12-08)

- **No owned libc.** The 2026-12-07 `tplibc-core`/`tplibc-hosted`/`tglibc` architecture stays recorded; when `tplibc` starts (behind the "C mastery" gate in `docs/roadmap.md`), its functions carry a Tier 0 reference plus optional per-lane targets ("Reference and target twins, automatic"). Architecture lanes keep growing without it (roadmap "Architecture lane plan", waves 2 and 3).
- **No Tier -1 (assembly).** It is the next rung, also behind the "C mastery" gate.
- **No owned compiler.** Roadmap axiom 10 (Andrew, 2026-12-10) makes an owned C89 compiler a long-term goal beside `tplibc`, behind the same mastery gate. Its reach targets (every place C89 exists, including 16-bit-byte parts such as TI C2000) are a separate domain from the verification lanes.

## Rough milestones

1. Defensive-site classification (prerequisite).
2. `L4-objequiv`, which has the widest reuse. (2026-12-22: a published checker compares GCC's last internal form with the riscv64 machine code function by function. It unrolls loops 16 times at most, leaves out functions that store a local's address, and has no 32-bit SPARC or 16-bit x86. "No difference found" is evidence, not proof. Worth one trial on the small cores before we write our own.)
3. `L4-mcdc` and `L0-export-parity`.
4. `L4-crash`.
5. Crucible on the C slices and the seed path, then on user slices. [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** the Go host release is excluded.]

## Exit criteria (draft)

- All four Crucible gates are green on the C slices and the seed path. [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** the Go host release is excluded; C mastery criterion 5 is not narrowed.]
- Every new rule has a fix or a hint plus an example, and its own negative fixtures.
- Scoreboard: no regression against v0.6.1. The "C mastery" criteria are assessed and reported, even if not yet met. **Decided (Andrew, 2026-12-10, grill-me C7):** superseded by grill-me C7. The C mastery gate is all its criteria (six since 2026-12-23, `docs/roadmap.md`), the four Crucible gates here included as criterion 5, so this release gates on them instead of only assessing them. The order is accepted as intended, not fixed.

## Handed to v0.7.1

Hardening and measurement of the Crucible gates: false-positive rate, run cost and flake history, and the agent experience on TartarusBench's new tasks. Also any Crucible item that slips.

## Open questions

1. MC/DC floor values per tier.
2. Is `lto` in the objequiv matrix from the start, or added later?
3. Which crash model applies: power loss at every write, or at sampled points?

## Proposals from the CP 6.2 side quest (2026-12-08; not locked, for the grill-me)

Drafted by DeepSeek from the CP 6.2 findings (shared-runtime size tax, hand-written export helpers, amendment budgets, e2e timeout and cleanup reaping, the analyzer and `t_assert`); citations spot-checked by the frontier. Open questions: `## Open questions` in `docs/roadmap.md`.

- [amend] `L0-export-parity` also compares the exported symbol set with the used-symbol scan, so a missing runtime helper is a parity failure rather than a user's link error.  (why: v0.7.0's Crucible gates measure what ships; this turns the v0.4.1 generator fix into a permanent gate once the post-v0.6.0 new-gate hold has lifted [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q2):** the hold is lifted, so the gate lands when the generator fix does]; source: finding (b), `docs/v0.7.0/draft.md:12`)
- [amend] `L4-objequiv` and `L4-size` report per symbol with the split slices as the unit, so the comparator names the diverging TU across `{gcc, clang} × {O0, O2, O3, Os, lto}`.  (why: per-slice totals hide a single-function difference, and the split gives a natural attribution unit; source: finding (a), `docs/v0.7.0/draft.md:14`)
- [amend] MC/DC floors are measured per TU (one function per TU), so a floor breach names a function and not a slice.  (why: attributable floors are what makes a mediocre agent able to act on the verdict; source: finding (a), `docs/v0.7.0/draft.md:11`)

## Spot check against the Horkos plan (2026-12-08; not locked)

- [amend] **Item 1 consumes Horkos verdicts.** Proof-backed defensive-site classification reads the per-site verdicts Horkos and the cost ladder record (`settled_by`); a site counts as proved-unreachable only on `proved`, never on `not_checked`.
- [amend] **Item 4 is judged behaviourally.** `L4-objequiv` compares binaries by differential execution and the shared test corpus, not by full-width SAT equivalence, which CP 6.4 showed out of reach for multiplier-heavy code; any property it cannot settle is a declared-gap row.

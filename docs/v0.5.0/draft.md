# v0.5.0 "Rubicon" rough draft — the upgrade path, then a Tartarus-owned proof engine

> Preliminary rough draft (2026-12-08). It is not a plan and not locked. It consolidates `docs/v0.5.0/vision.md`, `tier0-upgrade-path.md` and the internal findings (2026-12-05) into one release outline for the grill-me. Canonical direction: `docs/roadmap.md`, including "RSI scoreboard".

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
- **Ledger shrinks.** bison/flex and Cppcheck are v0.5.0 replace targets.

## Rough milestones (order matters)

1. **Upgrade path first:**
   - the release-scoped migration unit;
   - the locked-contract re-baseline;
   - `upgrade-dogfood` in CI;
   - first run: 0.4.x → 0.5.0.
2. **Tartarus-owned front end, stage 1.** A Tartarus-owned C89 parser in Tier 0 C89 that covers Tartarus's own cores and replaces bison/flex for the engine.
3. **Engine core:**
   - abstracts, `setup`, `.clump` and propagation;
   - upstream's 160 cases as behavioural reference only;
   - `while`/`do` and sound `*`/`/`/`%`.
4. **Proofs on Tartarus's own cores.** `t_hot_assert` removal and abstract → CBMC contract projection, measured as the CBMC wall-time drop per core.
5. **`t_lower` beyond Tier 0** (C99–C23, GNU and kernel C, C++ through lowering). This may spill into v0.5.x; the grill-me sets the cut.
6. **Cppcheck.** Replace it, fork it, or keep it as an oracle, decided with evidence.

## Exit criteria (draft)

- `upgrade-dogfood` is green and release-blocking. Every Tier 0 slice upgraded 0.4.x → 0.5.0 with no hand edits outside recorded amendments.
- The engine proves `t_hot_assert` removal on at least one Tartarus core, and the zero-penalty gate holds.
- The CBMC wall time of the core proofs drops measurably (the target is set in the grill-me).
- The ledger loses bison/flex, or records why not.
- Scoreboard: handholding numbers no worse than the v0.4.1 baseline.

## Risks and open questions

- The front end, the engine and `t_lower` are each release-sized. The upgrade path must not be squeezed by them.
- Process load: separate sessions per role.
- Open: `tier0-upgrade-path.md` §7, vision.md item 4 (Zeus vs CBMC roles), and the cut line for `t_lower` and C++.

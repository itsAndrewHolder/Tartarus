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

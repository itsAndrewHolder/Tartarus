# v0.6.0 "Ascension" rough draft — Tartarus becomes Tier 0 and verifies itself

> Preliminary rough draft (2026-12-08). It is not a plan and not locked. Canonical direction: `docs/roadmap.md` → v0.6.0, including "RSI scoreboard".

## Theme

The tool that enforces Tier 0 becomes Tier 0. The Go host is deleted and rewritten in Tier 0 C89. The Tartarus-owned front end replaces libclang in `tartarus-lint`, and a microkernel proof of concept shows the building blocks compose. This is the first full turn of the C RSI loop: Tartarus verifies the code that verifies code.

## RSI thread

- **Bootstrap, compiler-style.**
  1. The last Go binary verifies the first C89 host, C1.
  2. C1 verifies itself and rebuilds as C2.
  3. C2 verifies itself and rebuilds as C3.
  4. The release requires C2 and C3 to be bit-identical (CP 4.13 reproducibility) with matching reports. The fixed point proves self-verification is stable.
- **Self-upgrade.** From v0.6.0 the v0.5.0 upgrade path applies to Tartarus's own source, so each later release lifts Tartarus to its new bar automatically.
- **Zero penalty applied to Tartarus itself.** The C89 host must be at least as fast as the Go host on the dual-run corpus (≥ 1.00×). A gap is a stop-and-report item, exactly as for slices.
- **Ledger.** `go-toolchain` and `libclang-frontend` leave it.

## Rough milestones

1. Port the leaves (diag, contract, fix, export, gen), each report-identical through the dual-run harness.
2. Port `gates` (18.3K Go lines) layer group by layer group (L0, L1, L2/L3 lanes, L4, L5).
3. Front end, stage 2: it replaces libclang in `tartarus-lint`, and lint output stays identical on the fixture corpus.
4. Bootstrap fixed point, then delete the Go code, as its own commit after the fixed point holds.
5. Microkernel PoC from the v0.4.0 blocks (`t_threads`, `t_pool`, linker-placed MMIO, riscv64-virt) plus the Tartarus-owned proof engine.
6. Weak memory: DRF-SC plus `t_threads` confinement plus `goto-instrument --mm` and litmus lanes. GenMC stays dropped. Needs Andrew's confirmation.

## Exit criteria (draft)

- No Go code is left. The C89 host passes its own full suite, the fixed point holds, and every E2E fixture's report matches the last Go release.
- `tartarus-lint` builds without libclang.
- The microkernel PoC boots on riscv64-virt with no libc symbols in the link map.
- Scoreboard: Tartarus is 100% Tier 0, the host is no slower than Go, and handholding does not regress.

## Risks and open questions

1. **Size.** About 43K Go lines likely becomes 60–90K C89 lines (a guess; measure it on the v0.5.1 pilots). The port lands in v0.6.0 and hardening in v0.6.1.
2. Does the bootstrapped host or the last Go binary run the first upgrade? This is upgrade-path question 5.
3. Is the front end required in v0.6.0, or can libclang stay one more release if the port runs late? Slipping a ledger target needs a recorded reason.

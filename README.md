<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/tartarus-wordmark-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/tartarus-wordmark-light.svg">
    <img alt="Tartarus" src="docs/tartarus-wordmark-dark.svg" width="480">
  </picture>
</p>

<p align="center">
  <strong>Agent-agnostic, Docker-sandboxed C89 verification harness for high-assurance, ultra-portable C.</strong>
</p>

<p align="center">
  <img src="docs/tartarus-hero.jpg" alt="Tartarus — Chained robotic figures in a shadowed underworld cavern" width="100%">
</p>

**Tartarus** forces AI coding agents—and human engineers—to ship high-assurance, ultra-portable C code. Instead of relying on unit tests alone, every slice passes through a locked Layer 0 behavioral contract, multi-engine static/AST/MISRA enforcement, hostile 16-bit DOS and 32-bit big-endian SPARC execution, 64-bit Linux sanitizers, Windows LLP64 ABI checks, cross-architecture differential execution, and bounded symbolic model checking (CBMC).

## Why Tartarus?

Coding agents naturally take shortcuts when verification is weak: weakening assertions, mutating tests to match broken implementations, hiding business logic in OS wrappers, or relying on x86_64 Linux assumptions. **Tartarus closes those escape hatches mechanically:**

- **Anti-gaming contract locks:** SHA-256 lockfiles freeze `tartarus.json`, polyglot headers, characterization tests, and formal harnesses before implementation starts, backed by retry/amendment circuit-breakers.
- **Carryforward rigor from hostile architectures:** 16-bit real-mode DOS (`int == 16-bit`) and bare-metal 32-bit big-endian SPARC LEON3 (`-nostdlib`, hardware unaligned-access traps) expose assumptions that 64-bit x86_64 Linux silently masks, while audited modular primitives (`t_wrap_*_u32`, `t_rotl_u32`, `t_rotr_u32`) support intentional wraparound without disabling UBSan checks.
- **Brownfield incremental adoption:** `tartarus triage`, locked `legacy_oracle` characterization (`T_DIFF:` equivalence), mechanically verified `foreign_quarantine` thin shells, and a shrink-only `ratchet` let you harden existing C99–C23 / GNU / C++ codebases bite-by-bite without breaking working behavior.
- **Dual dogfooded cores (RSI):** Tartarus's own source scanner ([`core/t_cscan/`](core/t_cscan)) and clean-room RFC 8259 JSON engine ([`core/t_json/`](core/t_json), from [`itsAndrewHolder/tartarus-json`](https://github.com/itsAndrewHolder/tartarus-json)) are written in freestanding `no_alloc` C89, verified across all 18 Tartarus gates including CBMC, and linked back into `tartarus-lint` (`t_cscan_c89` + `t_json_c89`) and `/usr/local/bin/tartarus-cscan`.

## Verification Architecture

```mermaid
flowchart LR
    Code["C89 Slice / Legacy Repo"] --> L0["Layer 0: SHA-256 Contract Lock\nRed-Phase or Legacy Oracle"]
    L0 --> Box["Ephemeral Docker Sandbox (--network=none --read-only)"]
    subgraph Box
        direction TB
        L1["Layer 1: GCC -fanalyzer | Clang 20 | Clang-Tidy | Cppcheck MISRA | tartarus-lint AST"]
        L2["Layer 2: Open Watcom 16-bit DOS (32-bit DOS32A fallback) + FreeDOS QEMU + JPL Canaries"]
        L3["Layer 3: Dual 32-bit Big-Endian SPARC (Bare-metal LEON3 Trap Table | Hosted glibc)"]
        L4["Layer 4: 64-bit Linux GCC/Clang O0/O2 | ASan/LSan/UBSan/MSan/TySan/TSan | musl | Win LLP64"]
        L5["Layer 5: Formal Verification (CBMC 6.6.0 bounded model checking)"]
        Diff["L4-diff-exec: Trace & Exit Code Equivalence (Oracle / DOS / SPARC / Linux)"]
        L2 & L3 & L4 --> Diff
    end
    Box --> Report["Unified JSON / Terminal Diagnostics + Shrink-Only Ratchet"]
```

## Verification Gate Matrix

| Layer | Gates | Toolchain / Target | Bug Classes Caught |
| :--- | :--- | :--- | :--- |
| **L0** | `L0-contract-compile`, `L0-polyglot-header`, `L0-red-phase`, `L0-amend-nonvacuous`, `L0-brownfield-oracle`, `L0-contract-lock`, `L0-circuit-breaker` | Host Go CLI + Clang C89/C++17 | Missing contracts, non-polyglot headers, vacuous tests, zero-clobber contract amendments, silent test tampering, infinite retry loops |
| **L1** | `L1-gcc`, `L1-clang`, `L1-clang-tidy`, `L1-cppcheck-misra`, `L1-tartarus-lint`, `L1-quarantine-shell` | GCC 14.2 `-fanalyzer`, Clang 20, Clang-Tidy, Cppcheck 2.17.1 MISRA, C++ LibTooling + `t_cscan_c89` + `t_json_c89` | Recursion, unbounded loops, missing `T_ASSERT`, user fn-macros, deep pointers, backward `goto`, unsync shared state, `<=100`-col / provenance / `2 KB` stack / `SAFETY:` hygiene, MISRA/JSF-AV violations, fake quarantines |
| **L2** | `L2-dos` | Open Watcom v2 (`wcc -ml -za`, 8 KB stack, mechanical `wcc386` DOS32A fallback) + headless FreeDOS 1.4 QEMU | 16-bit integer truncation, `>64KB` segment limits, COM1/stack/canary memory corruption |
| **L3** | `L3-sparc-leon3`, `L3-sparc-user` | Bare-metal LEON3 QEMU (custom V8 trap table) & `qemu-sparc32plus` 32-bit glibc | Big-endian layout bugs, unaligned word traps (`v=07`), `-nostdlib` libc leaks, 32-bit pthread races |
| **L4** | `L4-gcc-O0/O2`, `L4-clang-O0/O2`, `L4-asan-ubsan`, `L4-msan`, `L4-tysan`, `L4-tsan`, `L4-musl`, `L4-win-llp64`, `L4-diff-exec` | GCC 14.2, Clang 20 Sanitizers, musl, `mingw-w64` + `clang-msvc` (or `clang-cl` + UCRT) | UAF/OOB/leaks, unsigned overflow, uninitialized reads, strict-aliasing TBAA faults, data races, LLP64 `sizeof(long)==4` bugs, cross-arch trace divergence |
| **L5** | `L5-cbmc` | Pluggable `FormalVerifier` backed by CBMC 6.6.0 | Symbolic edge cases (`T_ASSERT`, bounds, pointers, signed/unsigned overflow) missed by concrete tests |

## Quick Start

### 1. Build the Sandbox Image & Host CLI

```bash
make image
make build          # or `make build-docker` if Go is not installed on the host
./bin/tartarus doctor
```

### 2. Greenfield Slice Workflow

```bash
# Scaffold a greenfield C89 slice with a polyglot header and failing stub
./bin/tartarus init ./my_slice --name my_slice --env freestanding --concurrency pure --memory no_alloc

# Lock the Layer 0 contract and verify the red phase (stub tests must fail)
./bin/tartarus check ./my_slice --phase contract --json

# Implement my_slice/my_slice.c and iterate quickly on Layer 1 rules (~1.5s, zero retry burn)
./bin/tartarus check ./my_slice --phase verify --fast --json

# Run all 18 batched verification gates for full sign-off
./bin/tartarus check ./my_slice --phase verify --json
```

### 3. Brownfield Triage, Oracle & Shrink-Only Ratchet

```bash
# Scan an existing C / GNU / C++ directory into Tier 0/1A/1B/1C/2 with a C99-C23 rewrite checklist
./bin/tartarus triage ./my_legacy_repo

# Lock a brownfield slice (runs legacy_oracle if configured and freezes T_DIFF traces)
./bin/tartarus check ./examples/brownfield_legacy_crc --phase contract --json

# Optional: initialize a shrink-only L1 style/MISRA/AST baseline (compiler/sanitizer/arch/CBMC errors cannot be ratcheted)
./bin/tartarus ratchet init ./my_brownfield_slice --json
./bin/tartarus ratchet status ./my_brownfield_slice --json
```

### 4. Optional Host MSVC UCRT Setup & RSI Self-Check

```bash
# Opt-in: fetch Microsoft CRT + Windows SDK headers locally into ~/.cache/tartarus/msvc-sdk
# (Requires explicit license acceptance; never redistributed inside git or Docker images)
./bin/tartarus setup-msvc --accept-ms-eula

# Run Tartarus's own 18-gate self-verification against core/t_cscan/ and core/t_json/
make dogfood

# Run formatting/vet checks, unit tests, doctor, dual dogfood, and full 30-fixture E2E suite
make check-all
```

## Agent Integration

Every rule, contract rule-of-thumb, brownfield triage workflow, and diagnostic remediation pattern is documented for coding agents in [`skills/tartarus/SKILL.md`](skills/tartarus/SKILL.md). Slicing tools invoke `./bin/tartarus ... --json` directly and consume the unified `gates` + `diagnostics` report.

## Licensing & Hygiene

- **Dual-licensed under MIT OR Apache-2.0** — at your option, see [`LICENSE-MIT`](LICENSE-MIT) and [`LICENSE-APACHE`](LICENSE-APACHE). Unless you explicitly state otherwise, any contribution intentionally submitted for inclusion in this work by you, as defined in the Apache-2.0 license, shall be dual licensed as above, without any additional terms or conditions.
- **Zero copyrighted MISRA prose:** Cppcheck MISRA findings are mapped in [`internal/diag/misra_map.go`](internal/diag/misra_map.go) to original Tartarus diagnostic IDs and engineering hints.
- **No redistributed proprietary SDKs:** `tartarus setup-msvc --accept-ms-eula` downloads Windows SDK / UCRT headers strictly into the host user's local `~/.cache/tartarus/msvc-sdk` directory, mounted read-only when present.

## Roadmap (Phase 2+)

- Thin MCP server wrapper over the verified Go verification core
- Bounded lifetime/static verifier experiments (Xr0 fork / GenMC for weak-memory concurrency)
- Exploring a 32-bit SPARC `musl` port for freestanding-to-hosted parity

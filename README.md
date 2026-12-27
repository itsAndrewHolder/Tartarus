<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/tartarus-wordmark-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/tartarus-wordmark-light.svg">
    <img alt="Tartarus" src="docs/tartarus-wordmark-dark.svg" width="480">
  </picture>
</p>

<p align="center">
  <strong>Agent-agnostic, Docker-sandboxed verification harness for high-assurance C and C++ — with zero-deviation MISRA C:2025 Tier 0 C89 as the gold path.</strong>
</p>

<p align="center">
  <img src="docs/tartarus-hero.jpg" alt="Tartarus — Chained robotic figures in a shadowed underworld cavern" width="100%">
</p>

**Tartarus** verifies C and C++ slices across **16 compliance tiers** — from **Tier 0 `portable` C89** (MISRA C:2025 compliant with zero deviations; with a preprocessor-free surface that keeps only `#include` and one whole-file include guard per header) through `c89_lp64`, strict `c99`/`c11`/`c17`/`c23`, GNU C (`gnu99`/`11`/`17_linux`, `gnu11_kernel`), and full C++ (`cxx17`/`20`/`23_strict`, `gnu++17`/`20`/`23_linux`). Every slice passes through a locked Layer 0 behavioral contract, multi-engine static/AST/MISRA enforcement, hostile 16-bit DOS and 32-bit big-endian SPARC execution (where applicable), 64-bit Linux sanitizers, Windows LLP64 ABI checks, cross-architecture differential execution, and bounded symbolic model checking (CBMC).

## Why Tartarus?

Coding agents naturally take shortcuts when verification is weak: weakening assertions, mutating tests to match broken implementations, hiding business logic in OS wrappers, or relying on x86_64 Linux assumptions. **Tartarus closes those escape hatches mechanically:**

- **Anti-gaming contract locks:** SHA-256 lockfiles freeze `tartarus.json`, Tier 0 headers, characterization tests, formal harnesses, and pinned `"deps"` digests before implementation starts, backed by retry/amendment circuit-breakers.
- **Carryforward rigor from hostile architectures:** 16-bit real-mode DOS (`int == 16-bit`) and bare-metal 32-bit big-endian SPARC LEON3 (`-nostdlib`, hardware unaligned-access traps) expose assumptions that 64-bit x86_64 Linux silently masks, while audited modular primitives (`t_wrap_*_u32`, `t_rotl_u32`, `t_rotr_u32` via `core/t_rtmath/`) support intentional wraparound without disabling UBSan checks.
- **Brownfield incremental adoption & C++ slices:** `tartarus triage`, locked `legacy_oracle` characterization (`T_DIFF:` equivalence), C++ tiers (`cxx17_strict`/`cxx20_strict`/`cxx23_strict`, `gnu++17/20/23_linux` — full Tartarus QC with `claim: none (MISRA C:2025 does not cover C++)`), explicit opt-in `foreign_quarantine` thin shells, and a shrink-only `ratchet` let you harden existing C99–C23 / GNU / C++ codebases bite-by-bite. Tier 0 portable C89 is the gold path offered, never forced: collapse the pieces, not the codebase — keep your C++ where it is, and move hot or critical kernels into Tier 0 C89 slices that link into every C++ standard from C++98 to C++26 through the generated `.hpp` (measured 2026-12-05; see `tartarus migrate --extract`).
- **32 Self-Verified Dogfooded Cores (RSI):** Tartarus's own freestanding `no_alloc` Tier 0 C89 core libraries (all in [`core/`](core); among them [`core/t_rtmath/`](core/t_rtmath), [`core/t_cscan/`](core/t_cscan), [`core/t_json/`](core/t_json), [`core/t_sha256/`](core/t_sha256), [`core/t_diff/`](core/t_diff), [`core/t_lock/`](core/t_lock), [`core/t_pcheck/`](core/t_pcheck), [`core/t_u64/`](core/t_u64), and [`core/t_f64/`](core/t_f64), correctly rounded binary64 on every lane) verify across all Tartarus gates including CBMC, power `tartarus-lint` + `/usr/local/bin/tartarus-core` (`cscan`, `diff`, `lock-verify`, `sha256`), and compose via first-class `"deps"`.
- **Agent-Native Interface & Host Safety:** Every sandbox enforces `--init`, bounded `--cpus`/`--memory` (default a third of the host budget, 4 CPUs and 4 GiB at least where the host has them, 8 CPUs and 8g at most; set with `TARTARUS_SANDBOX_CPUS`/`TARTARUS_SANDBOX_MEMORY` and always clamped to the host), `--pids-limit=256`, `--ulimit core=1:1`, a `300s` watchdog, and `tartarus cleanup`; reports emit Diagnostic v2 JSON (`fingerprint`, `repro`, `--max-diagnostics`), `--format sarif`, mechanical `tartarus fix`, single-gate `--only <gate>`, `tartarus mcp` over stdio, `tartarus guide`, `tartarus explain [--tiers|--misra]`, and standalone `tartarus export`.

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
| **L0** | `L0-contract-compile`, `L0-polyglot-header`, `L0-red-phase`, `L0-amend-nonvacuous`, `L0-brownfield-oracle`, `L0-contract-lock`, `L0-core-lock-verify`, `L0-circuit-breaker`, `L0-cleanroom-spec`, `L0-cleanroom-similarity` | Host Go CLI + Clang C/C++ + `tartarus-core lock-verify` | Missing contracts, non-polyglot headers, vacuous tests, zero-clobber amendments, silent test/dep tampering, tier contagion, clean-room spec/similarity violations, infinite retry loops |
| **L1** | `L1-gcc`, `L1-clang`, `L1-clang-tidy`, `L1-cppcheck-misra`, `L1-tartarus-lint`, `L1-no-suppress`, `L1-c23-forward`, `L1-gnu-inventory`, `L1-stamp-justified`, `L1-quarantine-shell` | GCC 14.2 `-fanalyzer`, Clang 20, Clang-Tidy, Cppcheck 2.17.1 MISRA (re-keyed to MISRA C:2025), C++ LibTooling + `t_cscan` + `t_json` + `t_pcheck` | Recursion, unbounded loops, missing assertions, user fn-macros, deep pointers, backward `goto`, unsync shared state, `<=100`-col / Stamp v2 / `2 KB` stack / `SAFETY:` / `T-L1-PUBLIC-DOC` / `T-L1-API-PREFIX` / `T-L1-API-TESTED`, MISRA C:2025 violations, suppression markers (`T-L1-SUPPRESSION`), characters that hide or reorder text (`T-L1-UNICODE-BIDI`), text that is no UTF-8 (`T-L1-TEXT-UTF8`), look-alike letters in names (`T-L1-TEXT-ASCII`), files, locks and records that are not given back on some path ([`T-M25-D4-13`](docs/resources.md)), unjustified non-portable stamps, GNU extension inventory, fake quarantines |
| **L2** | `L2-dos` | Open Watcom v2 (`wcc -ml -za`, 8 KB stack, narrowed 16-bit→32-bit fallback) + headless FreeDOS 1.4 QEMU | 16-bit integer truncation, `>64KB` segment limits, located 16-bit INT 0 faults, COM1/stack/canary memory corruption |
| **L3** | `L3-sparc-leon3`, `L3-sparc-user`, `L3-sparc64-user`, `L3-kernel` | Bare-metal LEON3 QEMU (custom V8 trap table, symbolized traps), `qemu-sparc32plus` 32-bit glibc, `qemu-sparc64` 64-bit glibc (LP64 and big-endian at once) & real Linux kernels built from pinned source (sparc64 on sun4u running 32-bit and 64-bit SPARC programs, native i386) for slices that call the OS | Big-endian layout bugs, unaligned word traps (`v=07`), `-nostdlib` libc leaks, 32-bit pthread races, 64-bit big-endian width and byte-order assumptions, system-call entry and error-return bugs a user-mode emulator hides |
| **L4** | `L4-gcc-O0/O2`, `L4-clang-O0/O2`, `L4-gcc-analyzer`, `L4-asan-ubsan`, `L4-msan`, `L4-tysan`, `L4-tsan`, `L4-musl`, `L4-win-llp64`, `L4-coverage`, `L4-diff-exec` | GCC 14.2, Clang 20 Sanitizers (symbolized frames) + `llvm-cov-20`, musl, `mingw-w64` + `clang-msvc` (or `clang-cl` + UCRT) | UAF/OOB/leaks, unsigned overflow, uninitialized reads, strict-aliasing TBAA faults, data races, LLP64 `sizeof(long)==4` bugs, `<100%` fn / `<85%` line coverage, cross-arch trace divergence |
| **L5** | `L5-cbmc` | Pluggable `FormalVerifier` backed by CBMC 6.6.0 (C + best-effort C++ `--cpp11` / GNU `--gcc` with honest frontend-crash skips) | Symbolic edge cases (assertions, bounds, pointers, signed/unsigned overflow) missed by concrete tests |

## Quick Start

### 1. Build the Sandbox Image & Host CLI

```bash
make image
make build          # or `make build-docker` if Go is not installed on the host
./bin/tartarus doctor
```

### 2. Greenfield Slice Workflow

```bash
# Scaffold a greenfield C89 slice with a Tier 0 header and failing stub
./bin/tartarus init ./my_slice --name my_slice --env freestanding --concurrency pure --memory no_alloc

# Lock the Layer 0 contract and verify the red phase (stub tests must fail)
./bin/tartarus check ./my_slice --phase contract --json

# Implement my_slice/my_slice.c and iterate quickly on Layer 1 rules (~1.5s, zero retry burn)
./bin/tartarus check ./my_slice --phase verify --fast --json

# Run all batched verification gates for full sign-off
./bin/tartarus check ./my_slice --phase verify --json

# Export a standalone SQLite-style 2-file library (or --modular) in the slice's own C standard (C89 for Tier 0): Layer 1 runs on the exported files, and a plain cc builds the tests from them
./bin/tartarus export ./my_slice --out ./dist/my_slice
# C++ consumers include the generated dist/my_slice/my_slice.hpp; --std c99 inlines @tartarus-inline helpers
./bin/tartarus export ./my_slice --out ./dist/my_slice_c99 --std c99

# Built-in playbook, tier matrix, rule explainer, MISRA GCS audit, and orphan cleanup
./bin/tartarus guide
./bin/tartarus explain --tiers
./bin/tartarus explain T-L1-PUBLIC-DOC
./bin/tartarus check ./examples/cxx_ringbuf --json   # C++17 strict reference slice (full QC, claim: none)
./bin/tartarus audit examples/ringbuf --gcs          # Guideline Compliance Summary (add --strict to fail on gaps)
./bin/tartarus cleanup --json   # orphaned containers, stale temp dirs, gate-cache entries unused for 14 days
```

### 3. Brownfield Triage, Oracle & Shrink-Only Ratchet

```bash
# Scan an existing C / GNU / C++ directory (proposes cxx17_strict for C++, or Tier 0/1A/1B/1C/2 for C)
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

# Run Tartarus's own full verification on every core/* slice
make dogfood

# Run formatting/vet checks, unit tests, doctor, 32-core dogfood, and full E2E suite
make check-all
```

## Agent Integration

Every rule, contract rule-of-thumb, brownfield triage workflow, and diagnostic remediation pattern is documented for coding agents in [`skills/tartarus/SKILL.md`](skills/tartarus/SKILL.md), with the generated rule reference in [`docs/rules.md`](docs/rules.md) (`tartarus explain --list`). Agents can connect over stdio via `./bin/tartarus mcp` (generate client config with `./bin/tartarus mcp --print-config claude|gemini|cursor|codex`), emit SARIF 2.1.0 with `--format sarif`, rerun a single failed gate with `--only <gate>`, or apply mechanical fixes with `./bin/tartarus fix <dir> --apply`.

## Licensing & Hygiene

- **Dual-licensed under MIT OR Apache-2.0** — at your option, see [`LICENSE-MIT`](LICENSE-MIT) and [`LICENSE-APACHE`](LICENSE-APACHE). Unless you explicitly state otherwise, any contribution intentionally submitted for inclusion in this work by you, as defined in the Apache-2.0 license, shall be dual licensed as above, without any additional terms or conditions.
- **Zero copyrighted MISRA prose:** MISRA C:2025 facts come only from [`docs/misra/c2025-table.json`](docs/misra/c2025-table.json) with original Tartarus diagnostic IDs and engineering hints (optional local licence-holder notes via `TARTARUS_MISRA_TEXTS`, never shipped).
- **No redistributed proprietary SDKs:** `tartarus setup-msvc --accept-ms-eula` downloads Windows SDK / UCRT headers strictly into the host user's local `~/.cache/tartarus/msvc-sdk` directory, mounted read-only when present.

## Roadmap (v0.4.0 → v0.6.0)

Full post-v0.4.0 direction lives in [`docs/roadmap.md`](docs/roadmap.md):
- **v0.4.0 "Foundry" (in progress, M9 of M0–M14):** 16 compliance tiers (including C++17/20/23), performance proof gates, preprocessor-free Tier 0 (`#include` + one whole-file include guard per header only; zero function-like macros and zero user object-like `#define` constants, enforced since M5), Tier 0 standard library, native MISRA C:2025 engine, workspaces, embedded/OS/HPC/GPU/WASM/Wine lanes.
- **v0.4.1:** Cleanup release: trustworthy gates and the first measured baselines, before v0.5.0 builds on them.
- **v0.5.0 "Rubicon":** Repeatable chained Tier 0 upgrade path + Tartarus-owned unbounded static analysis and verification engine in Tier 0 C89 slices behind a Tartarus-owned front end (covering C and C++ via `t_lower`; see [`docs/v0.5.0/vision.md`](docs/v0.5.0/vision.md)).
- **v0.6.0 "Tempering":** An owned C89 front end replaces `libclang`. The Go host (`cmd/`, `internal/`) stays until Ascension, when Tartarus itself becomes pure Tier 0 C89.

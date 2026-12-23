# v0.6.1 rough draft — harden v0.6.0 and close the RSI loop's measurement

> **Go until Ambrosia (Andrew, 2026-12-16; `docs/research/go-until-ambrosia_decisions.md`):** there is no self-hosted C89 Tartarus. v0.6.1 hardens v0.6.0 (the stress test's lessons and the owned front end) and automates the scoreboard; text below about the self-hosted host is history.

> Preliminary rough draft (2026-12-08). It is not a plan and not locked. Canonical direction: `docs/roadmap.md` ("Post-v0.6.0 direction" v0.6.x, "RSI scoreboard", "C mastery before the unknown").

## Theme

v0.6.0 proves Tartarus can be Tier 0. v0.6.1 makes the self-hosted Tartarus robust, fast and fault-tested, and it automates the RSI scoreboard so improvement across releases is measured, not claimed. [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** there is no Tier 0 C89 Tartarus host; the subject is the C slices, Horkos and the seed path, and the Go host is excluded. v0.6.1 hardens the C slices and the seed path, and automates the RSI scoreboard.] No assembly and no libc work (Andrew, 2026-12-08): mastery of RSI in bare C comes first.

## RSI thread

- **Tartarus fault-tests itself.**
  - N-th-failure fault sweeps (`L4-faultsweep` over `t_spill`/`t_arena`/`t_os`/`t_threads`, with a shared fault-plan schema) run on the Tartarus host first, so every allocation, file and process failure point is exercised. [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** the sweeps cover the C slices and Horkos; the Go host is excluded (Rev 9: "Fault sweeps cover the C slices and Horkos").]
  - `L0-reproducible` becomes a dedicated attestation gate, and Tartarus attests its own release with it. [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** `L0-reproducible` and attestation cover the C slices and the seed path; the Go host is excluded, and no reproducible-build check applies to it (GUA Q5).]
- **Speed after the port.** Profile the C89 host and apply zero-penalty discipline to Tartarus's own hot paths: count instructions first (the CP 5.7–5.10 lesson). [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** there is no C89 host to profile; the performance pass covers the C slices, Horkos and the seed path, count instructions first; the Go host is excluded, and the host-speed rule moves to the Ambrosia host at the handoff (GUA Q5).]
- **The scoreboard runs itself.** Every release candidate automatically produces the scoreboard rows and compares them with the previous release. A regression in any row is a release blocker unless Andrew accepts it with a recorded reason.
- **Mechanical-precision rows** (`docs/research/ladder-descent-and-mechanical-precision.md`):
  - Performance reports per-symbol ratios with their A/A bands;
  - Upgrade reports slices upgraded with zero hand edits and the Class B residue count.
- **Self-upgrade drill.** Run the upgrade path on Tartarus's own source from v0.6.0 to v0.6.1, as the release-blocking dogfood. [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** the v0.5.0 upgrade path applies to Tartarus's C components (the C slices, Horkos and the seed path) from v0.6.0, and to the Ambrosia host after the handoff; the Go host is excluded.]

## Rough milestones

1. Host hardening: fault sweeps over the host, fix what they find, and turn every finding into a negative fixture. [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** fault sweeps over the C slices and Horkos, not over the Go host.]
2. `L0-reproducible` gate and self-attestation. [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** the gate and attestation cover the C slices and the seed path; the Go host is excluded.]
3. Host performance pass. [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** performance pass over the C slices, Horkos and the seed path; the Go host is excluded.]
4. Automated scoreboard and release comparison.
5. Self-upgrade drill, v0.6.0 → v0.6.1. [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** the drill runs on the C slices, Horkos and the seed path; the Go host is excluded.]

## Exit criteria (draft)

- Replay the runtime pilot corpus on the self-hosted toolchain and review reopened or outstanding findings. [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** on the C slices and the seed path; there is no self-hosted C89 toolchain, and the Go host is excluded.] Each unresolved repair retains its owner and regression case in the next plan. A workaround alone cannot close it.
- The fault sweep runs on the host with zero unhandled failure points, and every finding has a fixture. [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** the fault sweep runs over the C slices and Horkos with zero unhandled failure points; the Go host is excluded.]
- `L0-reproducible` is green, and the release is attested. [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** green and attested for the C slices and the seed path; the Go host is excluded.]
- The host is no slower than v0.6.0, and the target is faster. [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** the C slices, Horkos and the seed path are no slower than v0.6.0, and the target is faster; the Go host is excluded.]
- The scoreboard is generated automatically, with no regression against v0.6.0.
- The self-upgrade drill is green. [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** the drill is green on the C slices, Horkos and the seed path; the Go host is excluded.]

## Open questions

1. Should faultsweep be a gate for users in v0.6.1, or host-only first?
2. Which scoreboard rows block a release and which only report?

## Proposals from the CP 6.2 side quest (2026-12-08; not locked, for the grill-me)

Drafted by DeepSeek from the CP 6.2 findings (shared-runtime size tax, hand-written export helpers, amendment budgets, e2e timeout and cleanup reaping, the analyzer and `t_assert`); citations spot-checked by the frontier. Open questions: `## Open questions` in `docs/roadmap.md`.

- [new] Scoreboard Footprint row: unused runtime `.text` per slice, target 0, computed from the selector's used set versus the linked set.  (why: the automated scoreboard is where a shared-runtime tax becomes visible without a human reading link maps; source: finding (a), `docs/v0.6.1/draft.md:15-18`)
- [amend] Add an amendment-budget row: amendments spent per slice and per release, with every spend naming its reason; a budget raised outside the formula is a release blocker unless Andrew accepts it.  (why: the automated scoreboard is the only place the breaker's health can be watched across releases; source: finding (c), `docs/v0.6.1/draft.md:15`)
- [new] Feed the analyzer `noreturn` contract from the slice manifests so the self-hosted lint gate inherits the same model, and add the null-deref-after-`t_assert` fixture to the host's negative corpus. [**Changed (Andrew, 2026-12-16, Go until Ambrosia Q5; Rev 9):** there is no self-hosted C89 host port (GUA Q9); the model goes to the owned front end used by the C slices and the seed path, and the Go host's lint keeps its own copy.]  (why: the fix must not stay a Go-only suppression; the model is data, so the ported lint keeps it for free; source: finding (e), `docs/v0.6.1/draft.md:23`)
- [new] Run the fault sweeps at shard granularity, so a full sweep fits the job budget and a shard's failure names one allocation/file/process family.  (why: v0.6.1 raises the volume of failure-point tests, which is the same timeout pressure that hit nightly e2e; source: finding (d), `docs/v0.6.1/draft.md:12`)

## Spot check against the Horkos plan (2026-12-08; not locked)

- [new] **Two verification rows on the automated scoreboard:** properties settled per rung of the cost ladder (the SAT share should fall release over release), and declared-gap ledger rows (shrink-only).  (acceptance: both rows generated from `settled_by` and the ledger, compared against v0.6.0)
- [new] **The fault sweep covers Horkos.** Horkos runs inside the host, so its allocation and file failure points are swept like any other host code; a Horkos crash under fault is a refusal (`not_checked`), never a pass.  (acceptance: a fault-injected Horkos run yields `not_checked` with the fault named, never `proved`)

## Moved past v0.6.0 by Rev 8.3 (Andrew, 2026-12-12; rows, not yet placed in a release)

Plan revision Rev 8.3 (the grill-me on the plan of attack, decision rows Q1–Q20 in `docs/v0.4.0/STATE.md`; plan `docs/v0.4.0/research/plan-of-attack-2026-12-12.md`) moved these items out of v0.4.0, v0.4.1 and v0.5.0. Each keeps a row here so nothing is dropped silently; the grill-me of the release that takes them (wave 2 is v0.6.x, `docs/roadmap.md` "Architecture lane plan") places them. All are admissible because the v0.5.1 freeze is additive (Q1): they join the library and the lane table after the freeze instead of shaping it. Lanes land as rows of the table-driven runner, written once in C. A bug-class-to-lane table is reviewed at each release (Q8), so a class whose lane moved here is never left without evidence unnoticed.

**From v0.6.0 by Go until Ambrosia (Q4, Andrew 2026-12-16):** the microkernel proof of concept (v0.6.0 milestone 5) and the weak-memory gate `L5-weak-mm` (milestone 6) are v0.6.x rows; their specifications stay in `docs/v0.6.0/draft.md` and `docs/roadmap.md` v0.6.0.

**Before the microkernel proof of concept (Andrew, 2026-12-22, CP 9.13d ruling 6; ruled as its entry condition in `docs/research/path-to-ambrosia_decisions.md`, "OlympOS"):**

| Item | What it gives | Note |
| :- | :- | :- |
| The OlympOS grill-me | OlympOS's own axiom set, locked with Andrew | One session. Nothing about OlympOS is decided before it; the open questions are in `docs/path.md`, options and published costs in `docs/research/olympos-poc-inputs.md` |
| The abstract specification of the kernel objects and revocation | What a kernel object is, who may use it, and what taking it back means, before any kernel code | After the grill-me; Horkos proves the kernel's functions against it |

**Wave 2 lanes and domains, from v0.4.0 (Q2; the v0.4.0 cards stay in `docs/v0.4.0/checkpoints/` as the specification, status `moved`):**

| v0.4.0 card | What | Note |
| :- | :- | :- |
| 12.1 | `L4-wasm32` lane | E3 WASM build and Foundry's WASM domain move with it (a mission change by Andrew) |
| 12.2 | wasm-only false-failure guard (second interpreter) | |
| 12.3 | `export --wasm` | |
| 12.5 | AArch64 user-mode lane | **Returned to v0.4.1 (Andrew, 2026-12-23)**; this row stays as the record |
| 12.6 | Thumb-2 user-mode lane | **Returned to v0.4.1 (Andrew, 2026-12-23)**; this row stays as the record |
| 12.7 | RISC-V 64 user-mode lane | **Returned to v0.4.1 (Andrew, 2026-12-23)**; this row stays as the record |
| 12.23 | `hpc_accel` triage, `scalar_ref`, `L4-accel-diff` | E3 HPC build and Foundry's HPC domain move with the chain |
| 12.24 | Hand-written SIMD `.S` kernels as Tier 0 | not Tier -1 (`docs/roadmap.md`, Tier -1) |
| 12.25 | NEON `hpc_accel` under `qemu-aarch64` | needs 12.5, which v0.4.1 builds |
| 12.26 | `t_os` MPI adapter | had no consumer in v0.4.0 |
| 12.27 | GPU kernel subset (`kt_step`) and `tartarus gen kernel` | E3 GPU map lane moves with the chain |
| 12.28 | `L1-kt-opencl` validity check | |
| 12.29 | SPIR-V emit and `spirv-val` | |
| 12.30 | GPU execution through the OpenCL ICD (opt-in GPU runner) | needs a real GPU machine |
| 12.31 | OpenCL wrapper in `hpc_accel` | |
| 12.32 | CUDA/NVRTC wrapper in `hpc_accel` | |
| 13.1 | `examples/hpc_fir_filter` | |
| 13.5 | `examples/gpu_map` | |

When these land, 12.22's all-lane differential and 13.22's root workspace extend to them (both were re-cut in v0.4.0).

*[**Returned to v0.4.1 (Andrew, 2026-12-17, CP 8.21g P3):** every lane in this paragraph; this row stays as the record.]* **Wave 2 lanes, from v0.4.1 (Q8; reverses A1 and A3 (reordered) for these items, and B2a, B2b, B3, B4, B9 (SHARC), B12):** `L2-x86-bare32` (B4); the executed `L3-avr` lane with its `I16P16` execution (B3; the `I16P16` row stays in v0.4.1 as an audit target); the C2000 spike and the opt-in `cl2000` compile lane (B2a); the executed C28x on our own simulator (B2b); the `g21k` compiler spike and the SHARC gen-1 lane with our own clean-room assembler and linker (B9 SHARC); the capability-hardware lane, CHERIoT first (B12). The C3x lane stays in v0.4.1, executed before the freeze. *[CHERI returned to v0.4.1 by Andrew 2026-12-16 as two full-tier lanes, CHERIoT and Morello: `docs/v0.4.1/details.md`, "CHERI lanes".]*

**Tools and reports past v0.6.0, written in C:**

| Item | From | Decision |
| :- | :- | :- |
| `tartarus audit --tiers` (tier and contagion report) | v0.4.0 card 8.42 | Q6 |
| `tartarus audit --ai-trace` (AI-provenance report) | v0.4.0 card 8.43 | Q6 |
| `tartarus new`, the L1 preview before the lock, `tartarus relock`, `tartarus mutate`, `gen pool`/`gen container --type-header` | v0.4.1 A7 (m6) | Q9; the handholding part (next-action errors, the `gen container` name check, the amend guards) stays in v0.4.1 |

**Horkos features past v0.6.0 (Q11; their annotation slots land in v0.5.0, and a lint counts unchecked annotations at every release):** `t_lower` for C99 to C23, GNU and kernel C, and C++ through lowering (reverses C3); checking code under other byte widths (B2 amended; the v0.4.1 lint and audit stay); the constant-time property (B15's v0.4.1 gate stays); reference and target twins as a second projection customer go with `tplibc`, behind the mastery gate. Z4 recursion and `t_hot_assert` removal are v0.5.x after Z6 (`docs/v0.5.1/draft.md`).

**Trust-chain candidates from the Rev 8.3 re-check against the private Ambrosia notes (not decided; for this release's grill-me):** count the trusted base (lines in the bootstrap chain and the generators the build trusts) as a scoreboard row, since a small trusted base is what keeps independent rebuilds and an auditable seed possible; signed history and independent rebuilders for the source supply chain, which the compiler-side defence does not cover; a formal semantics of Tier 0 C89 as the specification a second, independent implementation is written from, which diverse double-compiling needs over the long run.

**Windows compatibility floor & ABI-frozen `tglibc` follow-ups (Andrew, 2026-12-13; rows, not yet placed; behind the C mastery gate where they belong to `tplibc`/`tglibc`):**

| Item | Basis | Note |
| :- | :- | :- |
| `kernel32.dll`-only startup CRT + `__chkstk` slice | M12 carry-forward (Andrew, 2026-12-13) | Owns `mainCRTStartup`, `___chkstk_ms`/`__chkstk`/`_chkstk`, and `memcpy`/`memmove`/`memset`/`memcmp` under `-nostdlib -lkernel32`, replacing MinGW's msvcrt-dependent CRT. |
| `tplibc-win32-host` (C89 over `kernel32.dll`, zero `msvcrt.dll`) | `docs/roadmap.md` libc direction | Clean-room C89 standard library (`stdio`, `stdlib`, `string`, `time`, `errno`, `signal`, `"C"` `locale`, `math`) directly on `kernel32.dll` (+ `ws2_32.dll`), zero `msvcrt.dll` / UCRT, no fork; verified on Wine and real Windows VM oracle. |
| 32-bit `i386` / WOW64 Windows lane (reuses Windows-stage VM oracle) | Andrew, 2026-12-13 | Re-runs `tplibc-win32-host` (`kernel32.dll`-only) across the 32-bit Windows execution suite (`wine32`/WOW64 + the six mandatory Windows guests from the [roadmap](../roadmap.md)), verifying `wow64.dll` non-import, `SysWOW64`/registry non-assumptions, ILP32 layout, 4 KiB `__chkstk` guard pages, and i386 64-bit arithmetic helpers. |
| Retro 32-bit Windows mastery floor | Andrew, 2026-12-13 | Reuse the M12 and pilot matrix for `tplibc-win32-host`. Run the same x86 binary on Windows NT 4.0 SP6a x86, Windows 98 SE x86, Windows 2000 SP4 x86, XP Professional x64 SP2, Windows 7 SP1 x64 and Windows 10 Enterprise LTSC 2021 x64. Record actual loaded DLL versions for reference runs. Test Windows 11 WOW64 separately before claiming coverage. Retain the Win9x comparison on every shared case. |
| Win16 structural stepping stone (non-committed, stretch) | existing `L2-dos16` Open Watcom 16-bit lane | If Win16 is ever explored it lands as a structural exercise on the existing `L2-dos16` lane (16-bit `int`/`short`/`long`, near/far and segment growth are already covered by the DOS slices), never as a new support floor. |
| Dual `msvcrt.dll`-vs-UCRT real-Windows verification | M12 CP 12.13 carry-forward | Confirms PE import allow-list (`dumpbin /imports`) and C89 conformance probes on both legacy `msvcrt.dll` and modern UCRT real-Windows runners. |
| ABI-frozen `tglibc` Linux parting gift (static + dynamic, + shared `tplibc` flourishes) | Andrew, 2026-12-13 (`docs/roadmap.md`) | Clean-room GNU/POSIX C runtime directly over Linux's stable syscall ABI with permanently frozen ABI/struct layouts, shipping both a statically frozen `libtglibc.a` and a dynamically frozen `libtglibc.so.1` (frozen soname, zero symbol-version churn), and direct `/etc/hosts` + resolver sockets (zero glibc NSS `dlopen` traps); useful flourishes carried into `tplibc`. |

Retro 32-bit floor scope: VM bring-up and initial `i386` `msvcrt.dll` floor probing happen during the Windows VM stage (M12 / pilot) alongside the x64 VMs so VM setup is not repeated; `kernel32.dll`-only `tplibc-win32-host` stays behind the mastery gate and reuses the same VM oracle.

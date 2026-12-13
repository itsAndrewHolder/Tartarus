# M7 walkthrough (static memory, OS adapters and the Tartarus standard library)

Captured live on 2026-12-13 on local branch `0.4.0-m7` (`TARTARUS_IMAGE=tartarus:dev`, `TARTARUS_FORMAL_TIMEOUT=120`, cold L5 proofs with `TARTARUS_PROOF_CACHE=off`). Every run was bounded on the host CPU island (CPUs 0–11; CPUs 12–15 reserved for desktop), and `./bin/tartarus cleanup --json` reported `removed 0 orphaned ephemeral container(s)` after every phase.

## 1. Universal exit conditions

- **All 47 M7 checkpoints done:** `7.1`–`7.27`, `7.12a`, `7.13a`–`7.13e`, `7.15a`, `7.17a`, `7.19a`, and Rev 8.3 `7.19b`–`7.19l` are all `done` in `docs/v0.4.0/STATE.md` and `docs/v0.4.0/checkpoints/index.md` (152 done, 135 todo; 313 rows / 287 active; 6 superseded, 20 moved). `scripts/drift-check.sh --image tartarus:dev` reports **8/8 `OK`**.
- **Unit, lint, docs, SARIF, profile and ledger suites green:**
  - `scripts/host-bounded.sh go test -count=1 ./...` (run alone): **27/27 test packages PASS** in 3m44s (`internal/gates` 220.0s, `internal/export` 60.0s, `internal/diag` 42.3s, `internal/e2e` 7.7s, `internal/osgen` 2.9s, `internal/ledger` 0.01s).
  - `make lint-go`: `gofmt -s` and `go vet ./...` clean.
  - `make lint-docs`: `skills/tartarus/SKILL.md` and `docs/rules.md` in sync.
  - `make lint-runtimes IMAGE=tartarus:dev`: **PASS** — 104 findings, 104 recorded, no stale entries; `arch/` passes `T-L1-ASM-*` isolation checks.
  - `scripts/check-shrink-only.sh docs/misra/own-findings.json`: **PASS** (111 entries, base `origin/main` had 111).
  - `make doctor IMAGE=tartarus:dev`: **PASS** (35/35 probes, including `doc-os-decls`, `doc-os-syscalls`, `doc-os-hooks`, `doc-spill`, `doc-kernel-*`, `doc-sparc64-user`).
  - `make impl-profile-check IMAGE=tartarus:dev`: **PASS** (live re-probe matches committed `docs/impl/`).
  - `make sarif-validate IMAGE=tartarus:dev`: **PASS** (`ok -- validation done`).
  - `go test -v ./internal/ledger/...`: **PASS** (23 foreign-dependency entries validated, Dockerfile coverage both ways, no new LLVM, `docs/foreign-deps.md` in sync).
- **Image budget:** `tartarus:dev` (`1edf0f6f82a6`, unchanged since CP 7.20; `tartarus-runner` left the image at CP 7.19d, saving 9,575,627 B):
  - `./bin/tartarus doctor --image tartarus:dev --image-report --json` → `status: "pass"`, `total_bytes = 3,677,329,128` (3,507.0 MiB) `<= allowed_bytes = 3,686,904,755` (`+9,575,627` B headroom) and well under `cap_bytes = 4,500,000,000` (`wine_allowance_bytes = 0`).
- **Orphans:** `./bin/tartarus cleanup --json` → `status: "pass"`, `removed 0 orphaned ephemeral container(s)`.

## 2. Cold `make verify-run` (all 28 dogfood slices + full E2E + timing) and `examples/host_cat`

Cold `make verify-run` (`TARTARUS_PROOF_CACHE=off`, `TARTARUS_FORMAL_TIMEOUT=120`) completed in **27m56s** with **0 failures** and **0 orphans**:

- **Dogfood:** 2 red-phase contract rehearsals (`t_cscan`, `t_json`) + **28 Tier 0 cores** (711 gate passes / 0 fail / 102 expected skips), including all 18 M7 cores:

| Slice | Status (pass/skip/fail) | Cold L5-cbmc | L4-coverage | L4-spill |
| :- | :- | :- | :- | :- |
| `core/t_arena` | PASS (25/4/0) | 53.6s (unwind=26) | 18/18 fn (100.0%), 236/245 lines (96.3%) | skipped (`static`) |
| `core/t_page` | PASS (25/4/0) | 11.9s (unwind=10) | 21/21 fn (100.0%), 304/310 lines (98.1%) | skipped (policy core) |
| `core/t_os` | PASS (26/3/0) | 16.0s (1x5 backends, unwind=34) | 111/111 fn (100.0%), 1318/1445 lines (91.2%) | skipped (`static`) |
| `core/t_host` | PASS (26/3/0) | 5.0s (1x5 backends, unwind=16) | 18/18 fn (100.0%), 197/228 lines (86.4%) | skipped (`static`) |
| `core/t_page_policy` | PASS (27/3/0) | 2.4s (1x5 backends, unwind=10) | 10/10 fn (100.0%), 100/108 lines (92.6%) | skipped (policy slice) |
| `core/t_spill` | PASS (26/3/0) | 1.5s (1x5 backends, unwind=10) | 9/9 fn (100.0%), 117/127 lines (92.1%) | skipped (store slice) |
| `core/t_pool` | PASS (26/3/0) | 21.2s (unwind=6) | 27/27 fn (100.0%), 310/321 lines (96.6%) | **PASS**: 11 runs, 473 `T_DIFF` lines, 359 evictions |
| `core/t_vec` | PASS (26/3/0) | 3.1s (unwind=6) | 20/20 fn (100.0%), 248/250 lines (99.2%) | **PASS**: 11 runs, 462 `T_DIFF` lines, 263 evictions |
| `core/t_map` | PASS (26/3/0) | 20.8s (6 harnesses, unwind=4) | 102/102 fn (100.0%), 1237/1299 lines (95.2%) | **PASS**: 11 runs, 177 `T_DIFF` lines, 937 evictions |
| `core/t_str` | PASS (25/4/0) | 59.1s (5x2 backends, 4 skipped unreached, unwind=8) | 41/41 fn (100.0%), 575/579 lines (99.3%) | skipped (`static`) |
| `core/t_fmt` | PASS (25/4/0) | 26.1s (1x2 backends, unwind=11) | 11/11 fn (100.0%), 160/176 lines (90.9%) | skipped (`static`) |
| `core/t_sb` | PASS (26/3/0) | 80.2s (2x2 backends, 1 skipped unreached, unwind=11) | 29/29 fn (100.0%), 302/310 lines (97.4%) | **PASS**: 11 runs, 21 `T_DIFF` lines, 26 evictions |
| `core/t_opt` | PASS (26/3/0) | 5.5s (1x5 backends, unwind=8) | 8/8 fn (100.0%), 133/141 lines (94.3%) | skipped (`static`) |
| `core/t_topo` | PASS (25/4/0) | 36.6s (3 harnesses, unwind=10) | 17/17 fn (100.0%), 371/383 lines (96.9%) | skipped (`static`) |
| `core/t_ring` | PASS (25/4/0) | 28.8s (3 harnesses, unwind=12) | 17/17 fn (100.0%), 235/237 lines (99.2%) | skipped (`static`) |
| `core/t_list` | PASS (26/3/0) | 92.1s (4 harnesses, unwind=6) | 43/43 fn (100.0%), 723/788 lines (91.8%) | **PASS**: 11 runs, 171 `T_DIFF` lines, 246 evictions |
| `core/t_sort` | PASS (25/4/0) | 49.9s (2x2 backends, unwind=8) | 18/18 fn (100.0%), 258/264 lines (97.7%) | skipped (`static`) |
| `core/t_prng` | PASS (25/4/0) | 5.1s (1x2 backends, unwind=10) | 7/7 fn (100.0%), 80/80 lines (100.0%) | skipped (`no_alloc`) |

Notes on harness inventory: `core/t_fmt` and `core/t_sb` were split in CP 7.11 and share `core/t_sb/fuzz_t_sb.c` (recorded deviation in `STATE.md`, CP 7.11 done log); `core/t_os` has tests and CBMC harness per CP 7.12. All other M7 data-structure cores carry `.h`/`.c`, `test_*.c`, `formal_*.c`, `bench_*.c`, and `fuzz_*.c`.

- **Cold `examples/host_cat`:** `./bin/tartarus check examples/host_cat --phase verify --image tartarus:dev --no-cache --json` → **PASS** (27 pass / 2 skipped / 0 fail): `L2-dos` (16-bit + 32-bit), `L3-kernel` (sparc-kernel 5.7s, i386-kernel 2.1s, sparc64-kernel 4.1s), `L3-sparc-user`, `L3-sparc64-user`, `L4-diff-exec` across 9 arch targets, `L4-coverage` 100.0% fn / 91.7% lines, `L5-cbmc` 5.3s across 5 backends.
- **Full E2E + timing:** 292 PASS / 0 FAIL / 1 SKIP (`TestObjConstZeroCostE2E/bench` skipped in parallel run, then **PASS** alone in `test-timing-e2e` in 83.0s: `ringbuf` 1.0000x, `t_json` 0.9998x, `t_lock` 1.0274x, `t_sha256` 1.0044x, all within the 5% A/A ceiling).
- **Generated containers (`tartarus gen check`):**
  - `core/t_pool`: 6 files match across 3 entries
  - `core/t_vec`: 6 files match across 3 entries
  - `core/t_map`: 8 files match across 4 entries
  - `core/t_sb`: 6 files match across 3 entries
  - `core/t_list`: 6 files match across 3 entries

## 3. Containers and automatic deterministic paging

- **Three lane paging states (`core/t_page_policy`, `report.v2.json` `paging_state`):**
  - `RESIDENT_ONLY`: bare-metal/UART/none lanes (`L2-dos`, `L3-sparc-leon3`, `t_os_none`) and secret containers (`t_page_secret_init`, never spill, wiped with `t_secure_zero_u32` on `t_page_release`).
  - `SPILL_ALLOWED`: hosted POSIX lanes after a live one-byte write/seek/read probe on an anonymous unlinked `/tmp` file (`O_TMPFILE|O_EXCL|O_CLOEXEC`). Proven end-to-end in `TestPagingStateE2E`: `check core/t_spill --phase verify --json` reports `"paging_state": "SPILL_ALLOWED"`.
  - `DEGRADED_RESIDENT_ONLY`: entered when a spill probe or permanent backing-store fault occurs; visible in reports (`T_PAGING:state=DEGRADED_RESIDENT_ONLY`) and through `t_page_policy_state()`. Proven on every permanent fault run inside `L4-spill`.
- **`L4-spill` fault-injection lane:** all 5 paged container slices (`t_pool`, `t_vec`, `t_map`, `t_sb`, `t_list`) pass 11 runs each (all-resident, forced 1-frame minimum cache, and 5 fault kinds `open-fail`, `read-fail`, `write-fail`, `short-write`, `disk-full` × transient and permanent) both in dogfood and in `TestRunSpillHost`. Transient runs match the all-resident trace identically; permanent runs preserve the pre-fault prefix, return `fault=5`/`check=1`, and report `DEGRADED_RESIDENT_ONLY`.
- **Divergence negative fixture:** `testdata/negative/40_spill_divergence` fails `L4-spill` with `T-L4-SPILL-DIVERGENCE` (`TestNegativeFixturesE2E/40_spill_divergence` and `TestRunSpillHost/40_spill_divergence` PASS).

## 4. Recursion ban across Tiers 0–3, C23, quarantine and adopted

- `T-L1-NO-RECURSION` fails with a fix hint naming the `t_vec` worklist across every non-adopted tier and quarantine:
  - `TestNegativeFixturesE2E/03_recursion`, `36_recursion_tier0`, `37_recursion_tier1`, `38_recursion_tier2`, `100_recursion_c23`, `39_recursion_tier3`, `43_recursion_quarantine` — all **PASS**.
- Adopted code remains the sole exemption: `TestTranscripts/recursion_adopted` — **PASS**.

## 5. `t_os` adapter family, `.S` attestation list and Win32 scope

- **`core/t_os`** provides core I/O, anonymous temp files, clocks, futex wait/notify, signal flags, floating-point environment control, and sockets/event polling across POSIX, UART, and none backends (`L3-kernel` runs all 3 test programs on `sparc-kernel`, `i386-kernel`, and `sparc64-kernel`; `L4-diff-exec` matches across 8 targets for `test_t_os.c` and 5 POSIX targets for `test_t_os_trace.c` and `test_t_os_fp.c`).
- **Strict-C89 qualification & thunks:** `TestRegenerationIsClean`, `TestNoThunkForQualifiedFunctions`, `TestThunkTraceEqualsLibcTrace`, `TestOsThunksSparcE2E`, and `TestThunkSanitizerE2E` (16 OS-call thunks wrapped in compiler-rt hooks under ASan/UBSan, MSan, TSan; fixture `103_thunk_read_overflow` caught) all **PASS**.
- **`.S` attestation list (`core/t_os/.tartarus-review.json`, Directive 4.2):** attests all **136** generated `arch/linux/t_os_sys_*.S` files (34 OS-call/signal/FP thunks × 4 CPU ABIs: `x86_64`, `i386`, `sparc`, `sparc64`). The remaining 8 `arch/linux/*.S` files are the 4 POSIX startup environment accessors (`t_os_env.*.S`, CP 7.20, linked by hosted runtimes for `t_host`) and the 4 runtime port-kit files (`t_rt_asm.*.S`); all 144 files pass `T-L1-ASM-*` isolation checks in `make lint-runtimes`.
- **Win32 backend:** accepted in **M12 (CP 12.9)** under Wine (`L4-win-exec`, msvcrt-only per Andrew's ruling).

## 6. `t_host` on POSIX and UART

- `core/t_host` provides audited executable hosting (`argv`, bounded `getenv`, bounded whole-file read, file write, stdout/stderr, monotonic clock, and `main` return status) with no `<stdio.h>` or `<time.h>`. Pure cores cannot depend on it (`TestHostRequiresExecutableKind` PASS).
- `examples/host_cat` runs on POSIX (`x86_64`, `i386`, `sparc`, `sparc64` user and real Linux kernels) and UART (`dos16`, `dos32`, `leon3` via `t_host_bare.c` + `t_os_uart.c`); `TestHostCatByteForByte` and cold `check examples/host_cat` PASS.

## 7. Replacement invariant and shrink-only gap list (`CP 7.27`)

- `internal/diag/replacements.go` maps 35 banned libc functions and headers to 9 verified `core/` slices (`t_arena`, `t_host`, `t_os`, `t_pool`, `t_prng`, `t_sb`, `t_sort`, `t_str`, `t_vec`); `TestReplacementInvariant`, `TestReplacementGapsShrinkOnly`, and `TestEveryRuleIsAgentNative` PASS, with zero `strtol`, `explicit_allocator`, or `DP-` tokens in hints.
- **Shrink-only gap list (`internal/diag/replacement_gaps.json`, 5 rows):**
  1. `atof` — no decimal-float parser in v0.4.0 (`post-v0.4.0`)
  2. `longjmp` — replacement is `core/t_ctx` (owner `9.14`)
  3. `popen` — process spawning is adopted/quarantine only (`adopted-only`)
  4. `setjmp` — replacement is `core/t_ctx` (owner `9.14`)
  5. `system` — process spawning is adopted/quarantine only (`adopted-only`)

## 8. Rev 8.3 speed cards (`7.19b`–`7.19g`) and checkpoint scripts (`7.19h`–`7.19l`)

- **Recorded paired before/after speedups (from `STATE.md` done log):**
  - `7.19b` (parallel E2E + shared fixtures + affected-only): full E2E **1239 s → 752 s (-39%)** at cap 2 (identical verdicts).
  - `7.19c` (E2E transcript runner): 4 tests converted, full E2E **739 s**, 0 FAIL.
  - `7.19d` (runner mounted from host + container-start slots): template edit to verified check **≥ 38.8 s → 12.0 s** (L5 replayed in 47 ms); E2E slots process vs container **682 s → 664 s**; image shrunk **-9,575,627 B**.
  - `7.19e` (per-gate declaration closure keys): warm dogfood after host edit **204.9 s (0 replayed) → 78.0 s (243 replayed)**; layer2-only edit **157.8 s (214 replayed)**.
  - `7.19f` (per-program L5 timing & timeout naming): `l5timing` JSONL + timeout naming verified (`core/t_u64` 6 budget notes at 5% share, `TestL5Budget` + `TestRunInSandboxTimeoutNamesHarness` PASS).
  - `7.19g` (measured per-program L5 assert form): 63 programs measured (39 `bare`, 24 `halting`), paired program sum **954.6 s → 810.2 s (-15.1%)**, cold dogfood L5 **506.6 s → 452.9 s (-10.6%)**.
- **Checkpoint script self-tests (all PASS):** `scripts/test-checkpoint-close.sh`, `scripts/test-drift-check.sh`, `scripts/test-card-verify.sh`, `scripts/test-report-scripts.sh`, plus `scripts/drift-check.sh --image tartarus:dev` (8/8 `OK`).

## 9. Release-archive carry-forward closed (`STATE.md:316`)

- Updated `.github/workflows/release.yml` (adds single `runner` job building `linux/amd64` `tartarus-runner` via `internal/docker/installrunner`, pins `internal/docker.runnerDigest` in all 6 CLI builds, archives `tartarus-runner` alongside the CLI, and filters `download-artifact` to `archive-*`).
- Updated `install.sh` (atomic temp-file staging, installs `tartarus-runner` before `tartarus`, rejects archives missing `tartarus-runner`) and `scripts/test-install.sh` (verifies installation, tamper cleanup, and missing-runner refusal).
- Verified locally: `sh scripts/test-install.sh` (`PASS`), `shellcheck -s sh install.sh scripts/test-install.sh` (`PASS`), and out-of-tree release-archive simulation (`HOME=$TMPHOME` with empty cache: `tartarus doctor --image tartarus:dev --json` installed `tartarus-runner` from beside the executable by digest and passed all 35 probes with 0 orphans).

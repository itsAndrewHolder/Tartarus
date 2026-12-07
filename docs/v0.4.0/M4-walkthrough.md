# M4 walkthrough (the front door: any C in)

Captured live on 2026-12-06 on local branch `0.4.0-m4` (`d4aa487`), with `tartarus:dev` rebuilt and `TARTARUS_IMAGE=tartarus:dev`. Every run was bounded, and `./bin/tartarus cleanup --json` reported `removed 0 orphaned ephemeral container(s)`.

## 1. Universal exit conditions

- **All 22 M4 checkpoints done:** `4.0a`–`4.0c`, `4.1`–`4.15`, `4.6a`–`4.6d` are all `done` in `docs/v0.4.0/STATE.md` and `docs/v0.4.0/checkpoints/index.md`.
- **Unit, lint, and ledger suites green:** `go test -count=1 ./...` (all packages PASS), `make lint-go` (`go vet ./...` + `gofmt` clean), `go test -count=1 ./internal/ledger/...` (5/5 PASS: `TestLedgerCoversDockerfile`, `TestDockerfileCoversParser`, `TestLedgerEntriesValid`, `TestNoNewLLVMInImage`, `TestForeignDepsMarkdownInSync`).
- **Doctor (26/26 probes):** `./bin/tartarus doctor --image tartarus:dev --json` → `status: "pass"`, including `doc-cleanroom-visibility` (`0 upstream reference clones inside /home/dred/Work`).
- **Image budget:** `./bin/tartarus doctor --image tartarus:dev --image-report --json` → `status: "pass"`, `total_bytes = 3,524,745,848` (`<= allowed_bytes 3,524,745,848` and well under `cap_bytes 4,500,000,000`). Includes the measured `bison-flex` delta (`3,224,948` bytes, ledger entry `bison-flex`) and the `4.8-4.15` Go runner code growth addition (`618,113` bytes; no new component).
- **Orphans:** `./bin/tartarus cleanup --json` → `status: "pass"`, `removed 0 orphaned ephemeral container(s)`.

## 2. Clean-room verification & Tier 0 cores (`make dogfood`)

- `THIRD-PARTY-NOTICES.md` is removed from the repository.
- `./bin/tartarus audit testdata/cleanroom_ok --clean-room --json` → `status: "pass"` (`L0-cleanroom-spec` pass: `"clean-room spec and evidence valid"`).
- `make dogfood` (with `TARTARUS_FORMAL_TIMEOUT=120`, matching `.github/workflows/nightly.yml`) passes all 7 Tier 0 cores across every gate including CBMC, DOS 16-bit, LEON3, sanitizers, and coverage:
  - `core/t_rtmath`: PASS (100.0% fn, 94.9% line, CBMC unwind=40 in 5.9s)
  - `core/t_cscan`: PASS (100.0% fn, 87.0% line, CBMC unwind=5 in 17.8s)
  - `core/t_json`: PASS (100.0% fn, 99.8% line, CBMC unwind=70 in 12.9s; `BENCH.md` min ratio `1.013×` to `8.209×`)
  - `core/t_sha256`: PASS (100.0% fn, 100.0% line, CBMC unwind=65 in 31.3s; `BENCH.md` min ratio `1.036×` to `1.212×`)
  - `core/t_diff`: PASS (100.0% fn, 89.1% line, CBMC unwind=10 in 3.2s)
  - `core/t_pcheck`: PASS (100.0% fn, 94.8% line, CBMC unwind=12 in 8.0s)
  - `core/t_lock`: PASS (100.0% fn, 85.7% line, CBMC unwind=66 in 7.8s)

## 3. One passing fixture per dialect & compliance tier

| Fixture | Tier | Status | Gates (pass / skip) | Claim |
| :- | :- | :- | :- | :- |
| `testdata/gen_container` | `portable` (Tier 0) | PASS | 23 / 1 | MISRA C:2025 (zero deviations) |
| `testdata/tier1_lp64_ok` | `c89_lp64` (Tier 1) | PASS | 21 / 3 | MISRA C:2025 |
| `testdata/dialect_c99` | `c99_strict` (Tier 2) | PASS | 21 / 3 | MISRA C:2025 |
| `testdata/dialect_c11` | `c11_strict` (Tier 2) | PASS | 21 / 3 | MISRA C:2025 |
| `testdata/dialect_c17` | `c17_strict` (Tier 2) | PASS | 21 / 3 | MISRA C:2025 |
| `testdata/dialect_c23` | `c23_strict` (Tier 2) | PASS | 19 / 5 | `none (C23 is outside MISRA C:2025 scope)` |
| `testdata/dialect_gnu11` | `gnu11_linux` (Tier 3) | PASS | 22 / 4 | conditional (U7) |
| `testdata/kernel_ok` | `gnu11_kernel` (Tier 3) | PASS | 20 / 6 | conditional (U7) |
| `testdata/dialect_cxx17` | `cxx17_strict` (Tier 4) | PASS | 17 / 8 | `none (MISRA C:2025 does not cover C++)` |
| `testdata/cbmc_cxx_ok` | `cxx17_strict` (Tier 4) | PASS | 17 / 8 | `none (MISRA C:2025 does not cover C++)` |
| `testdata/dialect_gnuxx17` | `gnu++17_linux` (Tier 5) | PASS | 19 / 8 | `none (MISRA C:2025 does not cover C++)` |

## 4. C23 no-claim banner (`testdata/dialect_c23`)

```text
⚠ NON-PORTABLE COMPLIANT: d23 is tier c23_strict (C23 strict dialect fixture exercising nullptr, constexpr, attributes, digit separators, binary literals, and bool (CP 4.4)); portable_ratio=0%
  claim: none (C23 is outside MISRA C:2025 scope)
Tartarus [verify] status=PASS slice=d23 attempt=0/10 amendments=0/3
  - L1-c23-forward       skipped (0ms)  skipped for c23_strict: Tier 0/1 forward-compatibility promise
  - L1-cppcheck-misra    skipped (0ms)  skipped for c23_strict: MISRA C:2025 makes no claim for C23...
```

## 5. Negative fixtures (`31_tier0_u64opt`, `32_kernel_float_fail`, `adopted_newleak`)

- `testdata/negative/31_tier0_u64opt`: **FAIL** — `T-GCC`: `tartarus_u64opt.h: No such file or directory` (Tier 0 cannot access the Tier 1 LP64 operator header).
- `testdata/negative/32_kernel_float_fail`: **FAIL** — `T-L1-KERNEL-NO-FLOAT` (floating-point operations forbidden in `gnu11_kernel`).
- `testdata/adopted_newleak`: **FAIL** — `T-ADOPT-RATCHET-REGRESSION` + `T-ADOPT-LSAN`: `Adopted ratchet regression for leak_count: 0 -> 1 at test_jsmn.c:33.`

## 6. Generated sources & `bison`/`flex` ledger delta (CP 4.7)

- `docs/foreign-deps.json` entry `bison-flex`: `bison=2:3.8.2+dfsg-1+b2, flex=2.6.4-8.2+b4`, `disposition: "replace"`, `target_version: "v0.5.0"`, `llvm_based: false`, measured `image_bytes: 3224948`.
- `go test ./internal/ledger/...` confirms Dockerfile coverage both ways and `docs/foreign-deps.md` in sync.

## 7. Adopted mode (`adopted_jsmn` & `adopted_mixed`, CP 4.8–4.10)

- `tartarus adopt testdata/adopted_jsmn --json` → **PASS**: `adopt-build` (2 TUs from `compile_commands.json`), `adopt-oracle` (exit 0), `adopt-sanitizers` (ASan/UBSan/LSan `leak_count=0`), `adopt-gcc-analyzer` (0 findings), `adopt-ratchet` (`leak_count=0, total_rules=0`).
- `tartarus adopt testdata/adopted_mixed --json` → **PASS**: `adopt-build` (4 TUs, C++ TUs routed as `cxx*_strict` slices, pre-C++17 as passengers), `adopt-oracle` (exit 0), `adopt-sanitizers` (`leak_count=0`), `adopt-gcc-analyzer` (2 C TUs, 0 findings), `adopt-ratchet` (`leak_count=0, total_rules=2`).

## 8. `exec_oracle`, `migrate`, `build`, `guide`, and `gen check` (CP 4.11–4.15)

- **`exec_oracle` (CP 4.11):**
  - `testdata/exec_oracle/pass` → **PASS** (`L0-exec-oracle`: `2 corpus cases match the reference (stdout, stderr, exit status; normalize=strip_ansi,mask_paths)`).
  - `testdata/exec_oracle/diff` → **FAIL** (`T-L4-EXEC-ORACLE-DIFF`: `exec_oracle case "case_file" stdout: first differing line 3 (reference "beta", candidate "BETA_MISMATCH")`).
- **`tartarus migrate` (CP 4.12):** `migrate --to portable testdata/migrate_c99 --dry-run --json` → **PASS** (`from_tier: c99_strict`, `to_tier: portable`, shrink-only `TierRatchet` dry-run plan emitted without mutating disk).
- **`tartarus build` (CP 4.13):** `build testdata/gen_container --target native --out <tmp> --json` → **PASS** with `BUILD.json` provenance written.
- **`tartarus guide` (CP 4.14):** `guide --persona list` lists all 10 personas (`portable`, `embedded`, `driver`, `kernel`, `hpc`, `linux-gnu`, `wasm`, `adopt`, `cxx`, `gnu-kernel`).
- **`tartarus gen check` (CP 4.15):** `./bin/tartarus gen check testdata/gen_container` → `gen check OK: gen_container (2 files match across 1 entries)` and `./bin/tartarus check testdata/gen_container --json` → `status: "pass"` (23/23 active gates).

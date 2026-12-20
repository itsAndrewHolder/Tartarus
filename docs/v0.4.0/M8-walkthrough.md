# M8 walkthrough (Native MISRA C:2025 engine)

Captured live on 2026-12-20 on local branch `0.4.0-m8` (`TARTARUS_IMAGE=tartarus:dev`, `TARTARUS_FORMAL_TIMEOUT=210`, `TARTARUS_L5_BUDGET_SHARE=28`, cold L5 proofs with `TARTARUS_PROOF_CACHE=off`). Every run was bounded on the host CPU island (CPUs 0–11; CPUs 12–15 reserved for desktop; host power profile `power-saver` on AC), and `./bin/tartarus cleanup --json` reported `removed 0 orphaned ephemeral container(s)` after every phase.

## 1. Universal exit conditions

- **All 63 active M8 checkpoints done:** `8.1`–`8.44` plus inserted cards `8.11a`–`8.11d`, `8.21a`–`8.21l`, `8.27a`–`8.27b`, `8.28a`–`8.28b`, and `8.33a` are all `done` in `docs/v0.4.0/STATE.md` and `docs/v0.4.0/checkpoints/index.md` (`8.42` and `8.43` are `moved` past v0.6.0 by Rev 8.3 Q6, `docs/v0.6.1/draft.md:96-97`; totals: 215 done, 93 todo; 334 rows / 308 active; 6 superseded, 20 moved). `scripts/drift-check.sh --image tartarus:dev` reports **12/12 `OK`**.
- **Unit, lint, docs, strictness, SARIF, profile, and ledger suites green:**
  - `scripts/host-bounded.sh go test -count=1 ./...` (run alone): **32/32 test packages PASS** in 120 s (`internal/slicetest` 117.7 s, `internal/cardpreflight` 96.7 s, `internal/gates` 84.7 s, `cmd/tartarus` 63.0 s, `internal/diag` 15.6 s, `internal/e2e` 11.0 s, `internal/docker` 6.6 s, `internal/osgen` 4.7 s, `internal/cleanroom` 3.7 s, `internal/audit` 1.6 s, `internal/misra` 0.40 s, `internal/fix` 0.21 s, `internal/ledger` 0.006 s).
  - Targeted M8 packages (`go test -count=1 ./internal/ledger/... ./internal/misra/... ./internal/diag/... ./internal/fix/... ./internal/audit/...`): **5/5 PASS**.
  - `make lint-go`: `gofmt -s` and `go vet ./...` clean.
  - `make lint-docs`: `skills/tartarus/SKILL.md` and `docs/rules.md` in sync.
  - `make lint-runtimes IMAGE=tartarus:dev`: **PASS** — 50 findings, 50 recorded tool entries, no stale entries; `arch/` passes `T-L1-ASM-*` isolation checks.
  - `scripts/check-shrink-only.sh docs/misra/own-findings.json`: **PASS** — 56 entries (down from 111 at `origin/main` / M7 close, and 156 at CP 2.12). `tools/tartarus-core/main.c` has **0** Rule 17.7 findings.
  - `scripts/strictness-check.sh`: **PASS** — `OK: no unsigned loosening (115 covered by 30 signed entries; base 6d9d58684f, signer SHA256:zuhOFXIusC8HHuPATbwH0AiO1tjALVBOMX586tEAb9A from tree)`. `docs/loosening-ledger.json` holds 73 signed entries (`L-000`–`L-074`, with `L-002` and `L-010` retired as tightenings) and **0 expired** entries.
  - `make doctor IMAGE=tartarus:dev`: **PASS** (36/36 probes).
  - `make impl-profile-check IMAGE=tartarus:dev`: **PASS** (live re-probe matches committed `docs/impl/`).
  - `make sarif-validate IMAGE=tartarus:dev`: **PASS** (`ok -- validation done`).
  - Uncached `--fast` across all 28 `core/*/` slices (`check <slice> --fast --no-cache --image tartarus:dev`): **28/28 PASS** (clean under Rule 17.7 and every M8 rule).
- **Image budget:** `tartarus:dev` (`28507c583448`, built at CP 8.44):
  - `./bin/tartarus doctor --image tartarus:dev --image-report --json` → `status: "pass"`, `total_bytes = 3,682,156,419` (3,511.6 MiB) `<= allowed_bytes = 3,692,395,515` (`+10,239,096` B headroom) and well under `cap_bytes = 4,500,000,000` (`wine_allowance_bytes = 0`).
- **Standalone mirrors:** `~/Work/tartarus-json` and `~/Work/tartarus-sha256` are clean on `main...origin/main` and all 18 mirrored files are hash-identical (`OK standalone-mirrors`).
- **Orphans:** `./bin/tartarus cleanup --json` → `status: "pass"`, `removed 0 orphaned ephemeral container(s)`.

## 2. Cold `make verify-run` (all 28 dogfood slices + full E2E + timing)

Cold `make verify-run` (`TARTARUS_PROOF_CACHE=off`, `TARTARUS_FORMAL_TIMEOUT=210`, `TARTARUS_L5_BUDGET_SHARE=28`) completed in **25m31s** (1,531 s) with **0 failures** and **0 orphans**:

- **Dogfood:** 2 red-phase contract rehearsals (`t_cscan`, `t_json`) + **28/28 Tier 0 cores PASS** (711 gate passes / 0 fail / 102 expected skips). Slowest 5 cold `L5-cbmc` slices (all within the 210 s limit):
  - `core/t_u64`: 112.5 s (4 formal harnesses × 2 backends, unwind=66)
  - `core/t_sb`: 108.6 s (2 formal harnesses × 2 backends, 1 skipped unreachable, unwind=11)
  - `core/t_str`: 95.0 s (5 formal harnesses × 2 backends, 4 skipped unreachable, unwind=8)
  - `core/t_sort`: 88.3 s (2 formal harnesses × 2 backends, unwind=8)
  - `core/t_rtmath`: 87.0 s (3 formal harnesses, unwind=40)
- **Full E2E + isolated timing:** **605 PASS / 0 FAIL / 1 SKIP** (`TestObjConstZeroCostE2E/bench` skipped in the parallel run, then **PASS** alone in `test-timing-e2e` in 143.0 s: `ringbuf` 1.0006× / 0.19% A/A spread, `t_json` 0.9991× / 0.41%, `t_lock` 1.0281× / 1.08%, `t_sha256` 1.0008× / 0.35%, all well within the 5% ceiling).
- **M8 fixture & fix replay (inside the full E2E run):**
  - `TestMisra25/*`: **248 PASS / 0 FAIL / 0 SKIP** (covers all 184 `testdata/misra25/expect.json` rows — 113 `neg` + 71 `pos` across 36 slugs — plus C17/C23/C++ parse and probe subtests).
  - `TestMisra25Mandatory/*`: **29 PASS / 0 FAIL / 0 SKIP** (14 negative + 14 positive controls + C23 no-claim case).
  - `TestFix/*`: **12 PASS / 0 FAIL / 0 SKIP** (all 8 `testdata/fix/` rule directories plus ambiguous/no-edit controls).

## 3. M8 exit condition check (`checkpoints/milestones.md` M8)

- **Native rule coverage (`docs/misra/coverage.json`, 173 C90 guidelines):** **68 `enforced`**, **98 `partial`**, **1 `disapplied`** (Rule 19.2, replaced by `T-L1-TAGGED-UNION`), **6 `unenforced`** (4 review-attested directives `Dir 3.1`, `4.2`, `4.4`, `4.11`; `Dir 1.1` live-verified by `make impl-profile-check`; and `Rule 15.5`, disapplied by MISRA C:2025 itself and the GRP). **Zero active C90 rules remain unenforced.** `internal/diag/rules.go` registers **45** native `T-M25-*` rules alongside Tartarus-own rules (`T-L1-TAGGED-UNION`, `T-L0-FEATURE-MACRO`, etc.).
- **`tartarus-core` clean under Rule 17.7:** confirmed (`0` Rule 17.7 entries in `docs/misra/own-findings.json`; `make lint-runtimes` passes with 50/50 recorded findings).
- **Directive owners from CP 2.18 (`docs/misra/directives.json` + `docs/misra/coverage.json`):**
  - **M8-owned directives (all 7 enforced or partial with named evidence):** `Dir 4.5` (`enforced`, `T-M25-D4-5`, CP 8.12), `Dir 4.6` (`enforced`, `T-M25-D4-6`, CP 8.13), `Dir 4.8` (`enforced`, `T-M25-D4-8`, CP 8.14), `Dir 4.9` (`enforced`, `T-L1-NO-FN-MACRO`, CP 8.15), `Dir 4.13` (`enforced`, `T-M25-D4-13` + `T-L4-HANDLE-LEAK` + `T-L5-HANDLE-LEAK`, CP 8.21a), `Dir 4.14` (`partial`, `T-M25-D4-14` + complementary review, CP 8.11), `Dir 4.15` (`partial`, `T-M25-D4-15` + `L4-asan-ubsan` + `mech-ieee-detected`, CP 8.10 / 8.11b).
  - **Other C90 directives:** `Dir 4.3` (`enforced`, `L1-asm-isolation`), `Dir 1.2`, `2.1`, `4.7`, `4.10` (`partial` with named compiler/lint rules), `Dir 3.1`, `4.1`, `4.2`, `4.4`, `4.11` (review-attested via `internal/contract/review.go`, CP 2.17). Note: `Dir 1.1` (live-checked by `make impl-profile-check` across 8 lanes) and `Dir 4.12` (`partial` in `coverage.json` via `T-L1-NO-MALLOC`, banned by construction in Tier 0) still carry CP 2.18's original `unenforced` status strings in `docs/misra/directives.json` (unchanged here so locked tables stay untouched).
- **14 C90 Mandatory owners (`audit . --gcs --json` + `TestMandatoryCoverage` + `TestMisra25Mandatory`):**

`./bin/tartarus audit . --gcs --json`:
```json
{"summary":{"mandatory":14,"unenforced_mandatory":0,"deviations":0,"slices":34}}
```

| Rule | Owner CP | Coverage status | Evidence kinds | Enforcing rules / gates | Negative fixture |
| :- | :- | :- | :- | :- | :- |
| Rule 9.1 | 8.16 | enforced | compiler, static-decidable, dynamic | `T-CLANG-*`, `T-MISRA-9.1`, `T-L4-MSAN` | `testdata/misra25/legacy/neg_9_1` |
| Rule 12.5 | 8.33 | enforced | static-decidable | `T-M25-R12-5` | `testdata/misra25/r12_5/neg_sizeof_param` |
| Rule 17.3 | 2.16 | enforced | compiler | `T-GCC-*`, `T-MISRA-17.3` | `testdata/compiler_evidence/rule_17.3` |
| Rule 17.4 | 2.16 | enforced | compiler | `T-CLANG-*` | `testdata/compiler_evidence/rule_17.4` |
| Rule 19.1 | 8.34 | partial | static-decidable, dynamic, formal | `T-M25-R19-1`, `T-L4-ASAN-UBSAN`, `T-L5-CBMC` | `testdata/misra25/r19_1/neg_memcpy_shift` |
| Rule 21.13 | 8.16 | enforced | static-decidable, review | `T-L1-CTYPE-CAST` | `testdata/misra25/legacy/neg_21_13` |
| Rule 21.17 | 8.16 | enforced | dynamic | `T-L4-ASAN-UBSAN` | `testdata/misra25/legacy/neg_21_17` |
| Rule 21.18 | 8.35 | partial | static-decidable, dynamic, formal | `T-M25-R21-18`, `T-L4-ASAN-UBSAN`, `T-L5-CBMC` | `testdata/misra25/r21_18/neg_const_overrun` |
| Rule 21.19 | 8.36 | partial | static-decidable, review | `T-M25-R21-19`, `T-MISRA-21.19` | `testdata/misra25/r21_19_20/neg_getenv_write_tier1` |
| Rule 21.20 | 8.36 | partial | static-decidable, review | `T-M25-R21-20`, `T-MISRA-21.20` | `testdata/misra25/r21_19_20/neg_strerror_stale_tier1` |
| Rule 22.2 | 8.37 | enforced | static-decidable, dynamic | `T-M25-R22-2`, `T-L4-ASAN-UBSAN`, `T-L1-NO-MALLOC` | `testdata/misra25/r22_2/neg_double_free_tier1` |
| Rule 22.4 | 8.38 | enforced | static-decidable, review | `T-M25-R22-4`, `T-L1-BANNED-HEADER`, `T-M25-OS-CONFINE` | `testdata/misra25/r22_4_6/neg_write_readonly_tier1` |
| Rule 22.5 | 8.38 | enforced | static-decidable, review | `T-M25-R22-5`, `T-MISRA-22.5`, `T-L1-BANNED-HEADER`, `T-M25-OS-CONFINE` | `testdata/misra25/r22_4_6/neg_deref_file_tier1` |
| Rule 22.6 | 8.38 | enforced | static-decidable, review | `T-M25-R22-6`, `T-L1-BANNED-HEADER`, `T-M25-OS-CONFINE` | `testdata/misra25/r22_4_6/neg_use_after_close_tier1` |

## 4. Live walkthrough demonstrations

### (a) MMIO-style cast failing Rule 11.4 with its register-struct hint

Fixture `testdata/misra25/r11_4/neg_mmio_style/r11_4.c:7` (`return *(volatile t_u32 *)0x40000000 & mask;`), locked in a throwaway copy and verified with `check --phase verify --fast --no-cache`:

```json
{
  "rule_id": "T-M25-R11-4",
  "file": "r11_4.c",
  "line": 7,
  "message": "Conversion between a pointer and an arithmetic value.",
  "hint": "Use a linker-placed register struct for MMIO, a fixmap window for discovered devices, a handle or index for identity, or a t_bytes_t view for hashing or printing."
}
```

### (b) Bare union failing `T-L1-TAGGED-UNION` and `explain --misra 19.2`

Fixture `testdata/misra25/tagged_union/neg_bare_union/tu.c:4` (`union tu_bare { ... };`) and `:11` (`union tu_bare u;`):

```json
[
  {
    "rule_id": "T-L1-TAGGED-UNION",
    "file": "tu.c",
    "line": 4,
    "message": "Untagged or standalone union 'tu_bare' is forbidden in Tier 0; use a tagged-variant struct.",
    "hint": "Wrap the union as the second field of a struct immediately after an enum or t_u8/t_u16 tag, with no bit-fields, and never pass or store a bare union."
  },
  {
    "rule_id": "T-L1-TAGGED-UNION",
    "file": "tu.c",
    "line": 11,
    "message": "Standalone union object or parameter 'u' is forbidden in Tier 0; use a tagged-variant struct.",
    "hint": "Wrap the union as the second field of a struct immediately after an enum or t_u8/t_u16 tag, with no bit-fields, and never pass or store a bare union."
  }
]
```

`./bin/tartarus explain --misra 19.2`:

```text
Rule 19.2 (MISRA C:2025)

  Avoid unions.

  Category:     advisory (original)
  Tier 0:       disapplied; replaced by T-L1-TAGGED-UNION
  Severity:     disapplied
  Status:       disapplied
  Evidence:     static-decidable
  Enforced by:  T-L1-TAGGED-UNION
  Fixture:      testdata/misra25/tagged_union
  Note:         Disapplied by Tier 0 GRP; replaced by T-L1-TAGGED-UNION.
  CWE (MISRA C:2025 Addendum 5): CWE-188
  Mechanism:    mech-tagged-variants (built by CP 8.6; docs/misra/mechanisms.md#mech-tagged-variants)
```

### (c) `tartarus fix --apply` rewriting an implicit pointer test to `!= NULL`

Locked throwaway copy of `testdata/fix/T-M25-R11-11/before/` (`r11_11.c:8` `if (p) {`):

```diff
--- a/r11_11.c
+++ b/r11_11.c
@@ -5,7 +5,7 @@
 {
     t_u32 value = fallback;
     t_assert(fallback <= 1000U);
-    if (p) {
+    if (p != NULL) {
         value = *p;
     }
     return value;
```

- Dry run (`tartarus fix <dir>`): `fix: 1 fix(es) planned (dry run; use --apply to write)`
- Apply (`tartarus fix <dir> --apply`): `fix: applied 1 fix(es); re-verify (check --fast): pass`

### (d) `<stdio.h>` failing Tier 0 OS confinement

Locked throwaway copy of `testdata/misra25/os_confine/neg_stdio/confine.c` (`#include <stdio.h>` at line 2, `EOF` at line 7):

```json
[
  {
    "rule_id": "T-L1-BANNED-HEADER",
    "file": "confine.c",
    "line": 2,
    "message": "Including <stdio.h> is forbidden (MISRA C:2025 Rule 21.6)."
  },
  {
    "rule_id": "T-M25-OS-CONFINE",
    "file": "confine.c",
    "line": 7,
    "message": "'EOF' from <stdio.h> is forbidden in Tier 0 (no stdio or time, core/t_os included).",
    "hint": "Write through core/t_host (t_host_out, t_host_write_file, t_host_read_file) or call core/t_os (t_os_*) over t_bytes_t buffers and t_os status codes; only core/t_os includes OS headers or reads errno, and no Tier 0 file uses <stdio.h> or <time.h>."
  }
]
```

### (e) Audit reports (`--locks`, `--ub`, and Rev 8.3 Q6 note on `--tiers` / `--ai-trace`)

- `./bin/tartarus audit core --locks --json`: `status: "pass"` — 28/28 slices `lock_valid: 28`, `lock_invalid: 0`, `attestations: {fresh: 1, absent: 27, missing: 0, stale: 0}` (`core/t_os` fresh), `deviations: 0`, `suppressions: 0`. (Running `audit . --locks` across the whole repository also walks `testdata/` negative/unlocked fixtures and the 3 unlocked demo examples, as expected.)
- `./bin/tartarus audit examples/ringbuf --ub --json`: 67 covered, 30 residual (97 C90 UB ledger items).
- **`--tiers` (CP 8.42) and `--ai-trace` (CP 8.43):** moved past v0.6.0 (written in C) by Rev 8.3 Q6 (Andrew, 2026-12-12; `docs/v0.4.0/STATE.md`, `docs/v0.4.0/checkpoints/index.md:295-296`, `docs/v0.6.1/draft.md:96-97`). Accordingly, `tartarus audit` ships `--gcs`, `--locks`, `--ub`, and `--clean-room` in M8, and the frozen `M8.md` close lines naming `--tiers` and `--ai-trace` do not apply to v0.4.0.

## 5. Deferred workflow updates applied in this close

- `.github/workflows/ci.yml`: added `fetch-depth: 0` on checkout and the `No unsigned loosening (CP 8.11a)` step on `pull_request` (runs `main:scripts/strictness-check.sh --root "$PWD" --base "$BASE"`, bootstrapping with the PR copy on the M8 PR before `main` carries the script; locally tested by extracting `HEAD:scripts/strictness-check.sh` to a temp dir and running against `merge-base HEAD main`). CP 8.39's `mandatory-coverage` step was already added in `ci.yml`.
- `.github/workflows/nightly.yml`: updated `TARTARUS_FORMAL_TIMEOUT` from `"120"` to `"210"` on the Dogfood and E2E steps (CP 8.28b, signed `L-071`). Because `nightly.yml` changes, opening the M8 PR will trigger both `ci` and `nightly` before merge.

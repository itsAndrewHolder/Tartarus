# M2 walkthrough (MISRA foundation)

Captured live on 2026-12-04 at `9b24759` with `tartarus:dev` rebuilt at that commit. Every run was bounded, and `cleanup` reported `removed 0` orphaned containers after each one.

## 1. Located faults (sanitizer, LEON3, DOS)

```
TARTARUS_E2E=1 TARTARUS_BIN=$PWD/bin/tartarus TARTARUS_IMAGE=tartarus:dev \
  go test ./internal/e2e/ -run 'TestNegativeFixturesE2E/(61_asan_located|62_leon3_trap_located|67_guest_assert_located|68_dos_div_located)$' -v
--- PASS: TestNegativeFixturesE2E/61_asan_located       ASan report mapped to located.c:8 with related frames
--- PASS: TestNegativeFixturesE2E/67_guest_assert_located  DOS guest assert, T-L2-DOS-ASSERT
--- PASS: TestNegativeFixturesE2E/62_leon3_trap_located  LEON3 trap mapped to trapload.c:8 with a source excerpt
--- PASS: TestNegativeFixturesE2E/68_dos_div_located      DOS divide fault located
```

These fixtures go through `lockFixture`, because `check --phase contract` rejects negative fixtures on purpose.

## 2. `explain --misra 19.2`

```
Rule 19.2 (MISRA C:2025)
  Category:     advisory (original)
  Tier 0:       disapplied; replaced by Tartarus tagged-union rule (CP 8.6)
  Status:       unenforced     Owner: CP 8.6
  Mechanism:    mech-tagged-variants (built by CP 8.6)
```

## 3. GRP resolved counts

`TestTableTotals` pins 223 active guidelines, 173 of them in C90. `TestGRPLegality` checks that every move is one the GRP allows, and `TestGRPCounts` pins the Tier 0 result for the 173 C90 guidelines: 134 Mandatory, 36 Required and 3 Disapplied (Rules 8.7, 15.5 and 19.2). Required becomes Mandatory and Advisory becomes Required, with zero deviations.

## 4. GCS summary (`audit examples/ringbuf --gcs`)

```
{"compliant":13,"disapplied-by-GRP":3,"evidence-missing":9,"finding":20,"unenforced":128}
```

All 19 C90 directives are listed with an owner (CP 2.18). Only Dir 4.9 is compliant by a gate. The six review directives become compliant only for a slice with a fresh `tartarus review` attestation (CP 2.17).

## 5. Suppression and deviation fail

```
--- PASS: TestSuppressionFixtures/75_suppress_cppcheck_comment   # cppcheck-suppress -> T-L1-NO-SUPPRESS
--- PASS: TestSuppressionFixtures/76_suppress_gcc_pragma
--- PASS: TestDeviationFixture                                   a Tier 0 deviation record fails
```

## 6. Shrink-only baseline refuses growth

Duplicating one entry in `docs/misra/own-findings.json` and running the check:

```
$ scripts/check-shrink-only.sh docs/misra/own-findings.json
check-shrink-only: FAIL: docs/misra/own-findings.json may only shrink against HEAD   (exit 1)
```

After restoring the file: `check-shrink-only: PASS (156 entries, base HEAD had 156)`.

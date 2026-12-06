# M3 walkthrough (compliance tiers, provenance and upgrade)

Captured live on 2026-12-06 on branch `m3`, with `tartarus:dev` rebuilt at the close. Every run was bounded, and `cleanup` reported `removed 0` orphaned containers afterwards.

## 1. A v2 manifest and its lock drift

`TestComplianceDrift` locks a `schema_version 2` slice at `compliance: c99_strict`, then changes the tier to `gnu11_linux` without amending. `VerifyLock` fails with `c99_strict -> gnu11_linux`: the lock pins the tier, and `rulebook_rev` stays 3 (`TestProvenanceFieldsAndV010Compat`).

```
--- PASS: TestComplianceDrift (0.00s)
```

## 2. The tier x gate matrix (`explain --tiers`)

```
Tier x gate matrix (schema 1): 48 gates, 10 compliance tiers
Legend: R = required, A = advisory, S = skip (each skip reason is listed below)
gate                          P   C89 C99 C11 C17 C23 G99 G11 G17 GK
L0-version                    R   R   R   R   R   R   R   R   R   R
L1-asm-isolation              R   R   R   R   R   R   R   R   R   R
L1-clang                      R   R   S   S   S   S   S   S   S   S
L1-cppcheck-misra             R   R   R   R   R   S   R   R   R   R
...
```

`TestEveryGateIsClassified` fails if any gate has a missing cell, and every `S` has its reason printed below the matrix.

## 3. Provenance on a gate result

From the verify report of the upgraded `examples/ringbuf`:

```
{"name":"L2-dos","provenance":[
  {"lane":"dos16","toolchain":"wcc","toolchain_version":"Open Watcom C x86 16-bit Optimizing Compiler","toolchain_source":"pinned_image","emulator":"qemu-system-i386","emulator_version":"QEMU emulator version 10.0.13 ..."},
  {"lane":"dos32","toolchain":"wcc386", ...}]}
{"name":"L4-asan-ubsan","provenance":[{"lane":"x86_64-clang","toolchain":"clang-20", ...,"toolchain_source":"pinned_image"}]}
```

Every diagnostic also carries a `fault_class` (`TestRegistryFaultClasses`; the schema requires it).

## 4. Isolated assembly in a Tier 0 slice

```
--- PASS: TestAsmFixtures/asm_ok              documented .S assembled and linked on every lane
--- PASS: TestAsmFixtures/82_asm_inline       inline asm rejected
--- PASS: TestAsmFixtures/83_asm_undocumented .S without its annotation rejected
--- PASS: TestAsmFixtures/84_asm_undeclared   .S not listed in the manifest rejected
```

## 5. The runtime assert through `.S` on every lane

One `t_assert_fail` (`include/tartarus_rt_assert.c`) writes through `t_rt_write` and stops with `t_rt_trap`, both in each lane's isolated assembly: `arch/linux/t_rt_asm.x86_64.S` (syscall, `ud2`), `arch/linux/t_rt_asm.sparc.S` (`ta 0x10`), `arch/leon3/t_rt_asm.sparc.S` (APBUART0) and `arch/dos/t_rt_asm.asm` (COM1).

```
--- PASS: TestGuestAssertLocatedE2E (6.89s)         DOS 16 and 32-bit, LEON3, sparc-user, gcc -O2, musl, ASan
--- PASS: TestNegativeFixturesE2E/67_guest_assert_located
```

The close also found that `doctor` did not link the new assembly into its DOS and LEON3 smoke builds. It is fixed, and `doctor` now passes on every probe.

## 6. A lazy stamp and a contagion failure

```
--- PASS: TestStampLazyE2E                                         a non-portable stamp with no real reason -> T-STAMP-UNJUSTIFIED
--- PASS: TestContagionFixtures/86_tier_contagion_portable_on_c99  T-L0-TIER-CONTAGION
--- PASS: TestContagionFixtures/87_tier_contagion_lp64_on_gnu
--- PASS: TestContagionFixtures/88_tier_contagion_quarantine
--- PASS: TestContagionFixtures/89_tier_contagion_c23_on_gnu
--- PASS: TestContagionUpwardAllowed                                a stricter dependency is always allowed
```

## 7. Non-portability is loud

A portable slice prints one quiet line (`portable_ratio=100%`). A non-portable slice (`testdata/nonportable_c99`) prints the `⚠ NON-PORTABLE COMPLIANT` banner first: its tier, reason, MISRA claim, non-portable files and skipped gates (`TestBannerForNonPortable`). `tartarus export` puts the banner into every exported `.c`/`.h` file (`TestExportBanner`).

## 8. `upgrade`: version skew, dry run, then apply

A v0.3 slice on a 0.4.0 CLI stops before the sandbox:

```
Tartarus [verify] status=FAIL slice=ringbuf
  - L0-version           fail    (0ms)  slice ringbuf targets Tartarus 0.3.0, older than this CLI (0.4.0)
  [L0-version] T-L0-VERSION-SKEW (error) tartarus.json: ...
      hint: Run 'tartarus upgrade <dir> --to 0.4.0' (dry run first, then --apply).
```

The dry run writes nothing:

```
tartarus upgrade (dry run, nothing written): .../ringbuf from 0.3.0 to 0.4.0
  - manifest tartarus.json
      before: schema_version 1, tartarus_version "0.3.0", compliance ""
      after:  schema_version 2, tartarus_version "0.4.0", compliance "portable"
  - stamp    ringbuf.h
      before: /* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
      after:  /* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
  ...
  - lock     .tartarus-lock.json
      after:  re-pinned by a mechanical amendment (does not count against max_amendments)
```

`--apply` migrates, a second `--apply` reports `already at 0.4.0: no changes.`, and the verify passes with `amendments=0/3` and `portable_ratio=1`.

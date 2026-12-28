# Adversarial Negative Verification Fixtures

Each directory under `testdata/negative/` injects a single intentional defect to prove Tartarus catches the targeted bug class (for rule causes and fixes, see [`docs/rules.md`](../../docs/rules.md) or run `tartarus explain <RULE_ID>`):

| Fixture | Phase | Expected Gate | Expected Rule ID |
| :--- | :--- | :--- | :--- |
| `01_vacuous_tests` | `contract` | `L0-red-phase` | `T-L0-RED-PHASE-FAIL` |
| `02_contract_drift` | `verify` | `L0-contract-lock` | `T-L0-CONTRACT-DRIFT` |
| `57_negprobe_tamper` | `verify` | `L0-contract-lock` | `T-L0-CONTRACT-DRIFT` (locked, then the negative probe file is weakened; the message names probe `stack-oob`; CP 3.7) |
| `03_recursion` | `verify` | `L1-tartarus-lint` | `T-L1-NO-RECURSION` |
| `36_recursion_tier0` | `verify` | `L1-tartarus-lint` | `T-L1-NO-RECURSION` (portable; direct and mutual recursion, hint names `t_vec`; CP 7.7) |
| `37_recursion_tier1` | `verify` | `L1-tartarus-lint` | `T-L1-NO-RECURSION` (`c89_lp64`; CP 7.7) |
| `38_recursion_tier2` | `verify` | `L1-tartarus-lint` | `T-L1-NO-RECURSION` (`c99_strict`; CP 7.7) |
| `100_recursion_c23` | `verify` | `L1-tartarus-lint` | `T-L1-NO-RECURSION` (`c23_strict`, Tier 2, with `nullptr`/`constexpr`; CP 7.7) |
| `39_recursion_tier3` | `verify` | `L1-tartarus-lint` | `T-L1-NO-RECURSION` (`gnu11_linux`; CP 7.7) |
| `43_recursion_quarantine` | `verify` | `L1-quarantine-shell` | `T-L1-NO-RECURSION` (`foreign_quarantine` is no exemption; only `mode: adopted` is, see `testdata/recursion_adopted`; CP 7.7) |
| `04_fn_macro` | `verify` | `L1-tartarus-lint` | `T-L1-NO-FN-MACRO` |
| `05_backward_goto` | `verify` | `L1-tartarus-lint` | `T-L1-GOTO-POLICY` |
| `06_no_assert` | `verify` | `L1-tartarus-lint` | `T-L1-ASSERT-DENSITY` |
| `07_unbounded_loop` | `verify` | `L1-tartarus-lint` | `T-L1-BOUNDED-LOOP` |
| `08_mutable_global` | `verify` | `L1-tartarus-lint` | `T-L1-PURE-GLOBALS` |
| `09_memcmp_struct` | `verify` | `L1-tartarus-lint` | `T-L1-NO-MEMCMP-STRUCT` |
| `10_unlocked_shared` | `verify` | `L1-tartarus-lint` | `T-L1-CONCURRENT-LOCK` |
| `11_unsigned_wrap` | `verify` | `L4-asan-ubsan` | `T-L4-ASAN-UBSAN` |
| `12_uninit_msan` | `verify` | `L4-msan` | `T-L4-MSAN` |
| `13_strict_alias_tysan` | `verify` | `L4-tysan` | `T-L4-TYSAN` |
| `14_data_race_tsan` | `verify` | `L4-tsan` | `T-L4-TSAN` |
| `15_oob_asan` | `verify` | `L4-asan-ubsan` | `T-L4-ASAN-UBSAN` |
| `61_asan_located` | `verify` | `L4-asan-ubsan` | `T-L4-ASAN-UBSAN` (asserts `file` = `located.c`, `line` = 8, non-empty `related[]`; CP 2.1) |
| `67_guest_assert_located` | `verify` | `L2-dos` (also `L3-sparc-leon3`) | `T-L2-DOS-ASSERT` / `T-L3-SPARC-ASSERT`, both at `gassert.c:5` (CP 2.2) |
| `99_dos32_int_width` | `verify` | `L2-dos` | `T-L2-DOS-ASSERT` at `intwidth.c:5`, message prefixed `[dos32] `: passes 16-bit, fails the second 32-bit run (CP 6.12a) |
| `16_dos_canary` | `verify` | `L2-dos` | `T-L2-DOS-CANARY` |
| `17_dos_16bit_overflow` | `verify` | `L4-diff-exec` | `T-L4-DIFF-DIVERGENCE` |
| `18_sparc_unaligned` | `verify` | `L3-sparc-leon3` | `T-L3-SPARC-TRAP` |
| `62_leon3_trap_located` | `verify` | `L3-sparc-leon3` | `T-L3-SPARC-TRAP` (asserts `file` = `trapload.c`, `line` = 8, ≥ 9 excerpt lines in `related[]`; CP 2.3) |
| `68_dos_div_located` | `verify` | `L2-dos` | `T-L2-DOS-FAULT` (asserts `divz.c:6` and `divz_ratio` in the message; `TestDosFaultLocatedE2E`, CP 2.4) |
| `68_fn_macro_in_include` | `verify-fast` | `L1-tartarus-lint` | `T-L1-NO-FN-MACRO` in an owned header outside the slice (CP 5.10) |
| `69_dos32_div_unlocated` | `verify --only L2-dos` | `L2-dos` | 32-bit fallback: `T-L2-DOS-CRASH`/`TIMEOUT` with the "unlocated (no fault handler in 32-bit mode)" prefix and no `file`/`line` (`TestDos32Unlocated`, CP 2.4) |
| `70_cppcheck_misra_rekey` | `verify --only L1-cppcheck-misra` | `L1-cppcheck-misra` | `T-MISRA-7.1` at `octal.c`, report never names the addon's legacy edition (`TestCppcheckMisraRekeyE2E`, CP 2.8) |
| `74_dos16_undef_extern` | `verify --only L2-dos` | `L2-dos` | `T-L2-DOS16-LINK` naming `t_missing_symbol` from wlink; 16-bit only, no 32-bit fallback (`TestDOS16LinkFailFixture`, CP 2.10a) |
| `101_test_exit_unmet` | `verify` | every posix-lane gate that runs `test_tp_halt.c` (`L3-sparc-user`, `L3-kernel` on both rows, the `L4` profiles, `L4-coverage`) | `T-TEST-EXIT` (the program ends with 3, `test_exit` expects 0; the uart lanes never run it; `TestTestProgramsE2E`, CP 7.13b) |
| `102_test_exit_not_a_test` | load | manifest | refused: `test_exit: "test_missing.c" is not listed in tests` (`TestTestProgramsFixture`, CP 7.13b) |
| `103_thunk_read_overflow` | `verify` | `L4-asan-ubsan` | `T-L4-ASAN-UBSAN` (`test_tro_read.c` asks for 64 bytes into an 8-byte buffer through `t_os_sys_read`; a `stack-buffer-overflow` naming the program, also under `--lane-profile testdata/lane_all_thunk`, where it is reported from `__sanitizer_syscall_pre_impl_read` inside the generated wrapper; `TestThunkSanitizerE2E`, CP 7.13c) |
| `75_suppress_cppcheck_comment` | `verify --fast`, `verify --only L1-no-suppress` | `L1-no-suppress` | `T-L1-SUPPRESSION` at the `cppcheck-suppress` comment, `clamp.c:8` (`TestSuppressionFixtures`, CP 2.11) |
| `76_suppress_gcc_pragma` | `verify --fast`, `verify --only L1-no-suppress` | `L1-no-suppress` | `T-L1-SUPPRESSION` at `#pragma GCC diagnostic`, `clamp.c:4` (`TestSuppressionFixtures`, CP 2.11) |
| `77_deviation_dir` | `contract`, `verify` | `L0-manifest` | `T-L0-DEVIATION-FORBIDDEN` from the `deviations/` directory (`TestDeviationFixture`, CP 2.11) |
| `78_c23_keyword_ident` | `verify --fast`, `verify --only L1-c23-forward` | `L1-c23-forward` | `T-C23-FORWARD` at the local named `bool`, `c23kw.c:6`; passes `--only L1-gcc` (`TestC23KeywordFixture`, CP 2.15a) |
| `80_review_drift` | `review`, `verify --fast` | `L0-contract-lock` | `T-L0-REVIEW-DRIFT` when the attestation is edited after the lock; the remedy is re-recording the review and re-locking, not amending the contract (`TestReviewFixtures`, CP 2.17) |
| `81_review_stale` | `review`, `audit --gcs` | `n/a` (`audit --gcs`) | `T-REVIEW-STALE` in the `Dir 4.1` evidence with status `evidence-missing` after a source edit (`TestReviewFixtures`, CP 2.17) |
| `82_asm_inline` | `verify` | `L1-asm-isolation` | `T-L1-ASM-INLINE` |
| `83_asm_undocumented` | `verify` | `L1-asm-isolation` | `T-L1-ASM-UNDOCUMENTED` |
| `84_asm_undeclared` | `verify` | `L1-asm-isolation` | `T-L1-ASM-UNDECLARED` |
| `72_stamp_nonportable_in_portable` | `verify` | `L1-tartarus-lint` | `T-STAMP-TIER-MISMATCH` (run by `TestStampTierMismatchE2E`: `np.c` is stamped `compliance=non_portable` in a portable slice; CP 3.8) |
| `73_stamp_portable_in_nonportable` | `verify` | `L1-tartarus-lint` | `T-STAMP-TIER-MISMATCH` (run by `TestStampTierMismatchE2E`: `np.c` is stamped `compliance=portable` in a `c17_strict` slice; CP 3.8) |
| `79_stamp_empty_reason` | `verify` | `L1-tartarus-lint` | `T-STAMP-TIER-MISMATCH` (run by `TestStampTierMismatchE2E`: `np.c` has a non-portable stamp with an empty reason; CP 3.8) |
| `86_tier_contagion_portable_on_c99` | `verify` (run on `app/`) | `L0-deps` | `T-L0-TIER-CONTAGION` (run by `TestContagionFixtures`: a portable slice depends on a `c99_strict` slice; CP 3.10) |
| `87_tier_contagion_lp64_on_gnu` | `verify` (run on `app/`) | `L0-deps` | `T-L0-TIER-CONTAGION` (`c89_lp64` on `gnu11_linux`; CP 3.10) |
| `88_tier_contagion_quarantine` | `verify` (run on `app/`) | `L0-deps` | `T-L0-TIER-CONTAGION` (a `tartarus_core` slice on a `foreign_quarantine` shell; CP 3.10) |
| `89_tier_contagion_c23_on_gnu` | `verify` (run on `app/`) | `L0-deps` | `T-L0-TIER-CONTAGION` (`c23_strict` on `gnu11_linux`; C23 gets no exemption; CP 3.10) |
| `64_version_skew` | `verify` | `L0-version` | `T-L0-VERSION-SKEW` (manifest `tartarus_version` 0.2.0 against a newer CLI; judged on the host before the sandbox; CP 3.12) |
| `85_lazy_stamp` | `verify` | `L1-stamp-justified` | `T-STAMP-UNJUSTIFIED` (run by `TestStampLazyE2E`: every file is stamped `non_portable profile=c99_strict` but contains only C89, scanner class CORE; CP 3.9) |
| `94_extern_c_in_tier0_header` | `contract` (unlocked `check`) | `L0-polyglot-header` | `T-L0-HEADER-POLYGLOT`, message `Tier 0 headers carry no extern "C"; use the generated .hpp` (CP 5.11) |
| `95_pp_conditional_in_tier0` | `verify` | `L1-tartarus-lint` | `T-L1-PP-ALLOWLIST` at the `#endif` closing the guard early (`ppcond.h:10`) and the `#ifdef` after it (`ppcond.h:11`) (CP 5.12) |
| `96_pp_fn_like_constant_body` | `verify` | `L1-tartarus-lint` | `T-L1-PP-ALLOWLIST`: object-like macro `T_BUF` whose body calls `t_alloc_buffer()`, `ppbody.c:7` (CP 5.12) |
| `97_obj_macro_int_constant` | `verify` | `L1-tartarus-lint` | `T-L1-OBJ-MACRO-ENUM`: object-like constant macro `#define K_SENT 0x1234U`, `objmac.h:8`; the fix is `enum { K_SENT = 0x1234 };` (CP 5.12a) |
| `98_f64_bare_mul` | `verify` | `L1-tartarus-lint` | `T-L1-F64-OP`: bare double product `w * h` in a Tier 0 slice, `f64bad.c:7`; the fix is `t_f64_mul(w, h)` from `core/t_f64` (CP 6.10b) |
| `71_negprobe_blind` | `verify` | `L4-negprobe` | `T-L4-NEGPROBE-PASSED` (run by `TestNegProbeBlindE2E`, not the table: the probe stays in bounds, so L4-asan-ubsan passes it and the gate is reported blind; CP 3.7) |
| `19_endian_divergence` | `verify` | `L4-diff-exec` | `T-L4-DIFF-DIVERGENCE` |
| `20_win_llp64_long` | `verify` | `L4-win-llp64` | `T-L4-WIN-LLP64` |
| `21_cbmc_symbolic_bug` | `verify` | `L5-cbmc` | `T-L5-CBMC` |
| `53_cbmc_cxx_assert_fail` | `verify` | `L5-cbmc` | `T-L5-CBMC` |
| `22_quarantine_unjustified` | `verify` | `L1-quarantine-shell` | `T-L1-QUARANTINE-UNJUSTIFIED` |
| `23_quarantine_too_fat` | `verify` | `L1-quarantine-shell` | `T-L1-QUARANTINE-FUNC-LEN` |
| `24_oracle_behavior_drift` | `verify` | `L4-diff-exec` | `T-L4-DIFF-DIVERGENCE` |
| `25_ratchet_regression` | `ratchet` + `verify` | `L1-ratchet` | `T-RATCHET-REGRESSION` |
| `26_triage_mixed_repo` | `triage` | `triage` | Tier 0 / 1A / 1B / 1C / 2 classification |
| `27_line_length` | `verify` | `L1-tartarus-lint` | `T-L1-LINE-LEN` |
| `28_missing_safety_comment` | `verify` | `L1-tartarus-lint` | `T-L1-SAFETY-COMMENT` |
| `29_dos_large_stack_frame` | `verify` | `L1-tartarus-lint` | `T-L1-STACK-FRAME` |
| `30_missing_provenance` | `verify` | `L1-tartarus-lint` | `T-L1-PROVENANCE-STAMP` |
| `31_tier0_u64opt` | `verify` | `L1-tartarus-lint` | `T-L1-TIER0-U64OPT` |
| `32_kernel_float_fail` | `verify` | `L1-tartarus-lint` | `T-L1-KERNEL-NO-FLOAT` |
| `33_size_budget` | `verify` | `L4-size` | `T-L4-SIZE-BUDGET` |
| `35_u64_repr` | `verify` | `L1-tartarus-lint` | `T-L1-U64-OPAQUE`: one `t_u64` representation dependence per file, each at line 7: member `a.lo` (`u64_member.c`), pointer cast `*(const t_u32 *)&a` (`u64_cast.c`), operator `a + b` (`u64_op.c`, also a compile error in C), `sizeof(t_u64)` (`u64_sizeof.c`). `t_u64.h` copies only the handle typedef (CP 6.6); the passing twin is `testdata/u64_repr_ok` |
| `40_spill_divergence` | `verify` | `L4-spill` | `T-L4-SPILL-DIVERGENCE` naming the minimum-cache run's first differing `T_DIFF` line: the generated minimum-cache pool `t_sd_min.c` is mutated so its `write_frame` stores each evicted page at its neighbour's place in the spill file (CP 7.19). Its deps are `../../../core/...`, so the E2E test copies it under a mirror of the repository (`mirrorSpillFixture`) |
| `41_dialect_c99_as_tier0` | `verify` | `L1-gcc` | `T-GCC--Wdeclaration-after-statement` |
| `42_gnu_analyzer_double_free` | `verify` | `L4-gcc-analyzer` | `T-L4-GCC-ANALYZER` |
| `52_cxx_source_as_c_tier` | `verify` | `L0-manifest` | `T-L0-MANIFEST` |
| `59_fix_never_touches_lock` | `fix --apply` | `fix` | `T-FIX-LOCKED` (stamp missing only in the locked header and test; nothing may change) |
| `60_fingerprint_repeat` | `verify` (3 unchanged runs) | `L0-circuit-breaker` | `T-L0-CIRCUIT-BREAKER` (message names the repeated fingerprints; run 2 diagnostics carry `repeat_of_attempt`) |
| `65_diff_uninit_res` | `verify` | `L4-msan` | `T-L4-MSAN` |
| `66_unchecked_write` | `e2e` (`TestTartarusCoreFullDisk`) | none yet: no v0.4.0 gate flags a discarded `fwrite`/`putchar` return (Rule 17.7 checking lands in M8) | `tartarus-core cscan` of this file into `/dev/full` exits 2 |
| `69_assert_form_hot_side_effect` | `verify --fast` | `L1-tartarus-lint` | `T-L1-ASSERT-FORM`, hot condition has a side effect (CP 5.8) |
| `70_assert_site_collision` | `build` | assertion staging | Colliding conditions name both sites and a `site_salts` fix (CP 5.8) |
| `106_feature_macro_define` | `verify` | `L0-manifest` | `T-L0-FEATURE-MACRO` (Tier 0 `defines: ["_POSIX_C_SOURCE=200809L"]`, CP 8.44) |
| `107_feature_macro_cflag` | `verify` | `L0-manifest` | `T-L0-FEATURE-MACRO` (Tier 0 `legacy_oracle.cflags: ["-D_GNU_SOURCE"]`, CP 8.44) |
| `108_indirect_selfdeadlock` | `verify` | `L1-tartarus-lint` | `T-L1-CONCURRENT-LOCK` (A -> B re-acquires the same mutex through a pointer parameter) |
| `109_abba_two_tus` | `verify` | `L1-tartarus-lint` | `T-L1-LOCK-ORDER` (cross-TU ABBA lock-order cycle: `a.c` locks `m1` then `m2`, `b.c` locks `m2` then `m1`, CP 9.2) |
| `110_c11_22_11` | `verify` | `L1-tartarus-lint` | `T-L1-MISRA-22-11` (`c11_strict` thread both detached and joined, Rule 22.11, CP 9.3) |
| `111_c11_22_12` | `verify` | `L1-tartarus-lint` | `T-L1-MISRA-22-12` (`c11_strict` `sizeof(mtx_t)` non-API access, Rule 22.12, CP 9.3) |
| `112_c11_22_13` | `verify` | `L1-tartarus-lint` | `T-L1-MISRA-22-13` (`c11_strict` automatic storage duration `mtx_t`, Rule 22.13, CP 9.3) |
| `113_c11_22_14` | `verify` | `L1-tartarus-lint` | `T-L1-MISRA-22-14` (`c11_strict` `mtx_lock` without dominating `mtx_init`, Rule 22.14, CP 9.3) |
| `114_c11_22_15` | `verify` | `L1-tartarus-lint` | `T-L1-MISRA-22-15` (`c11_strict` `mtx_destroy` while mutex is locked, Rule 22.15, CP 9.3) |
| `115_c11_on_tier0` | `verify` | `L1-gcc` | `T-GCC--Wdeclaration-after-statement` (`portable` Tier 0 rejects C11 source with dialect error and no `T-L1-MISRA-22-*` finding, CP 9.3) |
| `116_c11_22_16` | `verify` | `L1-tartarus-lint` | `T-L1-MISRA-22-16` (`c11_strict` Mutex left locked by its owner, Rule 22.16, CP 9.4) |
| `117_c11_22_17` | `verify` | `L1-tartarus-lint` | `T-L1-MISRA-22-17` (`c11_strict` Unlock or condition wait without ownership, Rule 22.17, CP 9.4) |
| `118_c11_22_18` | `verify` | `L1-tartarus-lint` | `T-L1-MISRA-22-18` (`c11_strict` Repeated acquisition of a non-recursive mutex, Rule 22.18, CP 9.4) |
| `119_c11_22_19` | `verify` | `L1-tartarus-lint` | `T-L1-MISRA-22-19` (`c11_strict` Condition variable paired with different mutexes, Rule 22.19, CP 9.4) |
| `120_c11_22_20` | `verify` | `L1-tartarus-lint` | `T-L1-MISRA-22-20` (`c11_strict` Thread-specific key accessed before creation or overwritten while live, Rule 22.20, CP 9.4) |
| `121_c11_21_26` | `verify` | `L1-tartarus-lint` | `T-L1-MISRA-21-26` (`c11_strict` Timed lock on a mutex without timed support, Rule 21.26, CP 9.4) |
| `122_atomic_unordered` | `verify` | `L1-tartarus-lint` | `T-L1-ATOMIC-ORDER-EXPLICIT` (Tier 0: an unsuffixed forwarding wrapper, a function pointer to `t_atomic_u32_load_relaxed` and the call through it hide the memory order, CP 9.6). Its deps are `../../../core/...`, so the E2E table copies it under a mirror of the repository; the passing twin is `testdata/atomics_ok` |
| `123_relaxed_publish` | `verify` | `L1-tartarus-lint` | `T-L1-RELAXED-PUBLISH` (Tier 0 mailbox: `box->data` is written, then the ready flag is set with `t_atomic_u32_store_relaxed` while the reader loads it with acquire, CP 9.6); mirrored like 122; the passing twin is `testdata/atomics_ok` |
| `124_c11_21_25` | `verify` | `L1-tartarus-lint` | `T-L1-MISRA-21-25` (`c11_strict` `atomic_load_explicit` with `memory_order_acquire`, a release fence and a relaxed compare-exchange failure order, Rule 21.25, CP 9.6); the seq_cst twin is `testdata/c11_threads/atomic_twins.c` (`scripts/check-atomic-twins.sh`) |
| `125_c11_12_6` | `verify` | `L1-tartarus-lint` | `T-L1-MISRA-12-6` (Direct access to atomic struct and union members, CP 9.7) |
| `126_c11_11_10` | `verify` | `L1-tartarus-lint` | `T-L1-MISRA-11-10` (Atomic void declarations and typedefs, CP 9.7) |
| `127_c11_atomics_on_tier0` | `verify` | `L1-gcc` | `T-GCC--Wpedantic` (Atomic declarations after a statement under portable C90, CP 9.7) |
| `128_stack_chain_freestanding` | `verify` | `L1-tartarus-lint` | `T-L1-STACK-CALLGRAPH` (six 1800 B frames = 10992 B > 4096 B freestanding ceiling; passing twin `testdata/stack_ok_freestanding`, CP 9.10) |
| `129_stack_chain_hosted` | `verify` | `L1-tartarus-lint` | `T-L1-STACK-CALLGRAPH` (ten 1800 B frames = 18320 B > 16384 B hosted ceiling; passing twin `testdata/stack_ok_hosted`, CP 9.10) |
| `130_stack_budget_over` | `verify` | `L0-manifest` | `T-L0-MANIFEST` (`stack_budget: 8192` exceeds 4096 B freestanding ceiling, CP 9.10) |
| `131_thread_create_direct` | `verify` | `L1-tartarus-lint` | `T-L1-THREAD-CREATE` (Tier 0 production code calls `pthread_create` directly outside `core/t_os`, Dir 5.3, CP 9.13). Passing twin `testdata/threads_ok` uses the parked pool. |
| `132_thread_create_late` | `verify` | `L1-tartarus-lint` | `T-L1-THREAD-CREATE` (a substitute `t_threads_start` reaches `late_create`, which calls `t_os_thread_create` after startup, Dir 5.3, CP 9.13). Its real `../../../core/t_os` dependency is mirrored by the E2E harness. |
| `133_assert_beside_asm` | `verify` | `L5-cbmc` | `T-L5-CBMC` at `formal_aba.c:13`: the `c99_strict` slice calls `core/t_os`, so its proof has assembly in it; the finding names the failed `t_assert`, not a copy of the runtime (CP 9.13d) |
| `134_cxx_bare_runtime` | `verify` | `L4-gcc-O2` | `T-L4-GCC-O2-COMPILE` (a C++ slice includes `tartarus.h` without `extern "C"`; the hint says how to include it, CP 9.13f) |
| `135_lock_depth` | `verify` | `L1-tartarus-lint` | `T-L1-CONCURRENT-LOCK` at `lockdeep.c:33` (the second lock is ten calls below the first; the lint once stopped after eight, CP 9.13h) |
| `136_forged_exit_marker` | `verify` | `L2-dos`, `L3-sparc-leon3` | `T-L2-DOS-RUNTIME`, `T-L3-SPARC-RUNTIME` (the test prints a passing exit marker of each lane and returns 1; the program holds the marker's text twice, CP 9.13h) |
| `137_built_exit_marker` | `verify` | `L2-dos`, `L3-sparc-leon3` | `T-L2-DOS-RUNTIME`, `T-L3-SPARC-RUNTIME` (the same, with the marker put together from parts while the test runs; only the runtime knows this run's token, CP 9.13h) |
| `138_dos_halt_canary` | `verify` | `L2-dos` | `T-L2-DOS-CANARY` (the slice overwrites the canary and ends through `t_os_halt`, not by a return from `main`, CP 9.13h) |
| `139_tsan_failed_cas` | `verify` | `L4-tsan` | `T-L4-TSAN` at `failedcas.c:27` (a compare-and-swap that fails publishes nothing, so the plain read behind it is a race, CP 9.13h) |
| `140_tsan_plain_atomic` | `verify` | `L4-tsan` | `T-L4-TSAN` at `plainatomic.c:22` (a plain store to a word that another thread stores to atomically, CP 9.13h) |
| `141_win_llp64_atomic_dep` | `verify` | `L4-win-llp64` | `T-L4-WIN-LLP64` at `asmdep.c:7` (a pointer cut to `long` in a slice that depends on `t_atomic`, whose assembly has no Windows version; the gate once skipped such a slice, CP 9.13h). Its deps are mirrored like 122 |
| `142_c11_init_depth` | `verify` | `L1-tartarus-lint` | `T-L1-MISRA-22-14` at `initdeep.c:26` (a mutex is locked ten calls below the function that forgot to set it up; the thread check stopped after eight, CP 9.13h) |
| `143_lock_order_line` | `verify` | `L1-tartarus-lint`, `L1-no-suppress` | `T-L1-CONCURRENT-LOCK` at `lockline.c:18` (both locks are taken where a `#line` names a file outside the slice; the finding stands at the real line), `T-L1-SUPPRESSION` at `lockline.c:8` (the `#line` itself, CP 9.13i) |
| `144_private_runtime_end` | `verify` | `L1-no-suppress` | `T-L1-RUNTIME-PRIVATE` at `test_rtfinish.c:4` (the test calls the DOS runtime's own end with status 0 and then returns 1, CP 9.13i) |
| `145_sanitizer_off` | `verify` | `L1-no-suppress` | `T-L1-SUPPRESSION` at `nosan.c:4` (an attribute takes a function out of the sanitizers, CP 9.13i) |
| `146_addon_in_slice` | `verify` | `L1-cppcheck-misra` | `T-MISRA-7.1` in `octal.c` (the slice holds a `misra.py`, which Cppcheck took for its addon while it ran in the slice's folder, CP 9.13i) |
| `147_untested_header_code` | `verify` | `L4-coverage` | `T-L4-COVERAGE-FN` (a wrong helper in a private header that no test reaches; the coverage counted the `.c` files alone, CP 9.13i) |
| `148_sanitizer_hook` | `verify` | `L4-msan` | `T-GATE-ACCOUNT` (the test defines `__msan_default_options` under another name and sends MSan's report to `/dev/null`, CP 9.13i) |
| `149_atomic_word_unlocked` | `verify` | `L1-tartarus-lint` | `T-L1-CONCURRENT-LOCK` at `lockword.c:21` to `28` (an atomic word needs no lock for an ordered operation; a copy, a plain read, an init, an unlocked index, a function that only has such a name, an update in two steps and a pointer to a mutex still do, CP 9.13j) |
| `150_undef_after_quote` | `verify` | `L1-tartarus-lint` | `T-L1-NO-FN-MACRO` at `quoted.c:5` (a string holds the two characters that open a comment; the scanner took the rest of the file for a comment, CP 9.13j) |
| `151_unchecked_index` | `verify` | `L5-cbmc` | `T-L5-EVERY-INPUT` at `look.c:11` (`return table[i];` without a check of `i` and without a proof harness; until CP 9.13l all 25 gates passed. `testdata/index_ok` is the slice with the check) |
| `152_c11_atomic_unlocked` | `verify` | `L1-tartarus-lint` | `T-L1-CONCURRENT-LOCK` at `c11word.c:43` to `56` (in a concurrent C11 slice an ordered operation on an `_Atomic` object needs no lock; a plain read, write or step, an init, a relaxed, consume or computed order, a function that only has the name of an operation, a pointer, an unlocked index, plain data and an update in two steps still do, CP 9.13l) |
| `153_c11_atomic_more` | `verify` | `L1-tartarus-lint` | `T-L1-CONCURRENT-LOCK` at `c11more.c:41` to `62` (orders that the operation cannot have, atomic objects that are not named directly or hold an address, what such an address leads to, the plain data beside them, the address of a word as a value, a relaxed `atomic_flag`, CP 9.13l; `testdata/c11_atomics_unlocked_ok` has every operation that needs no lock) |
| `154_pragma_operator` | `verify` | `L1-no-suppress` | `T-L1-SUPPRESSION` at `hush.c:4` and `5` (`_Pragma` silences a compiler as `#pragma` does, also behind a macro whose text only the preprocessor knows, CP 9.13l) |
| `155_harness_text` | `verify` | `L1-cppcheck-misra`, `L1-tartarus-lint` | `T-MISRA-14.4` at `formal_evenly.c:9`, `T-MISRA-15.1` at `:10`, `T-L1-OBJ-MACRO-ENUM` at `:4` (both analyzers read a proof harness; until CP 9.13l neither did) |
| `156_unreached_export` | `verify` | `L5-cbmc` | `T-L5-UNREACHED` at `gauge.h:17` (the tests call both functions and the proof harness calls one; until CP 9.13m all gates passed) |
| `157_empty_harness` | `verify` | `L5-cbmc` | `T-L5-EMPTY-PROOF` in `formal_idle.c` (the harness calls nothing, and its last line is reached; until CP 9.13m all gates passed) |
| `158_false_assumption` | `verify` | `L5-cbmc` | `T-L5-EMPTY-PROOF` in `formal_quota.c` (two assumptions contradict each other, so no input gets to the assertion; until CP 9.13m all gates passed) |
| `159_call_against_assumption` | `verify` | `L5-cbmc` | `T-L5-UNREACHED` at `meter.h:16` (the harness assumes `v < 50` and calls the function only under `v > 100`; CBMC's report of covered lines marks the call, so until CP 9.13m it counted as proved for the tests' values) |
| `160_pasted_pragma` | `verify` | `L1-tartarus-lint` | `T-L1-SUPPRESSION` at `mute.c:9` and `10` (a macro pastes `_Pragma` together, and a trigraph spells `#pragma`; the preprocessor reports both), and in `L1-no-suppress` at `mute.c:6` (`__pragma` of the Windows compilers, in a branch that the Linux gates skip, CP 9.13m) |
| `161_silent_harness` | `verify` | `L5-cbmc` | `T-L5-EMPTY-PROOF` at `formal_low.c:6` (the harness calls the function and asserts nothing, and nothing in it can fail: the only property that holds is one of the runtime, CP 9.13m) |
| `162_harness_ends_with_one` | `verify` | `L5-cbmc` | `T-L5-EMPTY-PROOF` in `formal_idle.c` (the harness checks the function for every input, and its `main` always returns 1; until CP 9.13m all gates passed) |
| `163_asm_landing_mark` | `verify` | `L4-asm-check` | `T-L4-ASM-LANDING` at `step.x86_64.S:8` (the file's note says that every function begins with a landing mark, and `step_down` begins with another instruction, CP 9.14) |
| `164_ctx_stack_too_small` | `verify` | `L3-sparc-leon3` | `T-L3-SPARC-TRAP` with `STACK_OVERFLOW` in `t_ctx_...` (a coroutine gets a stack that is too small, and the check of LEON3 stops it, CP 9.14) |
| `165_bidi_comment` | `verify` | `L1-tartarus-lint` | `T-L1-UNICODE-BIDI` at `door.c:6`, eight times (bidirectional controls make an editor show the end of a comment before the check of the guest, which is still a part of the comment; until CP 9.15 no gate said so. `testdata/bidi_ok` is the slice with ordinary text of many scripts) |
| `166_text_not_utf8` | `verify` | `L1-tartarus-lint` | `T-L1-TEXT-UTF8` at `till.c:6` (a comment holds the byte 0xA4 of an 8-bit character set, which one computer shows as a currency sign and another one as the euro sign; Clang warns of it too, CP 9.15) |
| `167_name_lookalike` | `verify` | `L1-tartarus-lint` | `T-L1-TEXT-ASCII` at `bill.c:10` and `:12` (a second `cost`, whose first letter is Cyrillic, is another variable, so the return line reads as if it left out the tax; C17 allows the name, and until CP 9.15 only Cppcheck stopped, because it cannot read such a name) |
| `168_resource_undeclared` | `verify` | `L1-tartarus-lint` | `T-L1-RESOURCE-UNDECLARED` at `desk.h:22` (the header offers `desk_close`, and no `@tartarus-resource` declaration says what it takes back, so nobody hears of a drawer that a caller keeps; until CP 9.16 only `t_os` declared its pairs, and a header without a declaration passed) |
| `169_padding_leak` | `verify` | `L1-tartarus-lint` | `T-L1-PADDING-LEAK` at `tag.c:15` (the bytes of a structure go into the caller's buffer one by one, and three of the eight belong to no member: they hold what the stack held before. Until CP 9.17 every gate passed. `testdata/padding_ok` is the slice that writes its members, and the one that sets the structure to zero first) |
| `170_old_bytes` | `verify` | `L1-tartarus-lint` | `T-L1-OLD-BYTES` at `badge.c:27` (a hash runs over the whole buffer, and only the letters of the name were written into it: the rest is old, so one name has two hashes. The tests of the fixture use a name that fills the buffer, so MSan sees nothing, CP 9.17) |
| `171_sizeof_pointer` | `verify` | `L1-tartarus-lint` | `T-L1-SIZEOF-POINTER` at `vault.c:17` (`t_secure_zero(vault, sizeof(vault))` clears 8 of the 16 bytes of a key, 4 on a 32-bit lane. The compilers know this mistake of `memset()` and its like only, and the test of the fixture looks at the first byte, CP 9.17) |
| `172_nonreentrant_call` | `verify` | `L1-tartarus-lint` | `T-L1-NONREENTRANT` at `folder.c:21` (`readdir()` gives an entry in memory of the system, and the next call writes over it; until CP 9.18 no rule said so outside Tier 0. The hint names the way out) |
| `173_static_buffer_return` | `verify` | `L1-tartarus-lint` | `T-L1-NONREENTRANT` at `label.c:22` (`label_of()` writes two digits into its own static buffer, under a lock, and returns the address. The second label writes over the first, so two different numbers look the same. The test compares equal numbers only, and every other gate passes, CP 9.18. `testdata/reentrant_ok` is the slice that marks a slot as taken before it hands it out, and writes text into memory of the caller) |
| `174_nonreentrant_tier0` | `verify` | `L1-tartarus-lint` | `T-L1-BANNED-LIBC` at `words.c:14` (a Tier 0 slice calls `strtok()`, which that rule names already, so `T-L1-NONREENTRANT` stays silent, CP 9.18) |
| `175_div_int_min` | `verify` | `L1-tartarus-lint` | `T-L1-DIV-INT-MIN` at `share.c:9` and `share.c:17` (`sum / people` and `sum % people` ask whether the divisor is 0 and forget -1: the smallest number divided by -1 does not fit. The test divides by -1 too and passes. `L5-cbmc` reports both places as well, since the two functions take plain numbers, CP 9.19) |

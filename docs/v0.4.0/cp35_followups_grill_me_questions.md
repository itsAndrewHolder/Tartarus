# Grill-me: CP 3.5 follow-ups (2026-12-05)

Plan of attack: `STATE.md` (3.5 done-log row) and the cards it touches: CP 13.20 (runtimes to Tier 0), CP 5.12 (`__CPROVER__` out of Tier 0), the M12 lane cards.
Decision log: `cp35_followups_grill_me_questions_decisions.md`.
Weighing: adherence to the values (zero permits, no filler asserts, honest evidence, Tier 0 C89 + MISRA C:2025) and capability kept (HPC speed, portability, OS development, every lane).

Facts found before asking:
- CP 3.5 left two `T-L1-ASSERT-DENSITY` rows that the 2026-12-04 Q1 lock said "wait for 3.5": `verify_canaries` (12 logical lines) and DOS `main` (21). Neither has an honest invariant, so 3.5 re-routed them to 13.20 with notes unchanged. 13.20 step 7 already rewrites the canary state as linker-placed objects (Q2), which reshapes `verify_canaries`.
- The shared assert printer (`include/tartarus_rt_assert.c`) is covered by a byte-exact golden test but by no CBMC proof: in slice proofs `T_ASSERT` is `__CPROVER_assert`, so the printer is never reached.
- Every lane that links the hosted runtime now needs `arch/<lane>/t_rt_asm.<arch>.S`. The M12 lane cards (12.7 RISC-V 64 user, 12.20 `L3-riscv64-virt`, armv6m, the xarch user lanes, 12.25 NEON) do not list it.
- No decision needed: CP 5.12 step 1 moves every `__CPROVER__` body into `include/tartarus_runtime_verify.c`; the CBMC-only `t_assert_fail` stub 3.5 added joins that list (plan note).

- Q1. `verify_canaries` and DOS `main` assert-density rows: ratify 13.20 as owner, restructure now, or another route?
- Q2. CBMC evidence for the shared assert printer: add a dedicated proof, and where?
- Q3. Runtime assembly for the M12 lanes: each lane card ships its own `t_rt_asm.<arch>.S`, or hosted lanes use a POSIX `write` adapter?

# Decisions: CP 3.5 follow-ups (2026-12-05)

Questions: `cp35_followups_grill_me_questions.md`.

| Q# | Decision | Option | Notes / conditions |
| :- | :- | :- | :- |
| Q1 | Ratify CP 13.20 as owner of the `verify_canaries` and DOS `main` assert-density rows | A (recommended) | Amends the 2026-12-04 runtime-findings Q1 ("wait for 3.5"): 3.5 had no honest invariant to add, and 13.20 step 7 rewrites the canary state as linker-placed objects, which reshapes both functions. Fix honestly there; no filler asserts, no splitting just to pass the line counter. Rows stay recorded until then. |
| Q2 | CBMC harness for the shared assert printer, added at CP 13.20 and run once in `make dogfood` | A (recommended) | Nondet file/expr strings and line value; `t_rt_write` havocked (3.4 havoc bodies); `t_rt_trap` assumed unreachable. Proves no out-of-bounds write for every input. No per-slice proof cost, so no speed loss. |
| Q3 | Each new lane that links the runtime ships its own `t_rt_asm.<arch>.S` | A (recommended) | Patch each M12 lane card: `arch/<lane>/t_rt_asm.<arch>.S` (write syscall + trap on user lanes, UART + halt on bare-metal) plus a lane row in `TestGuestAssertLocatedE2E`. One mechanism everywhere, no libc on the assert path, bare-metal and OS development kept. |

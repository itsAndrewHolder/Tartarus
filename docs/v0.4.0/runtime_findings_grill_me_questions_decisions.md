# Decisions: runtime findings grill-me (2026-12-04)

| Q# | Decision | Option | Notes / conditions |
| :- | :- | :- | :- |
| Q1 | Assert only where a real precondition exists | A (recommended) | `t_secure_zero` x3 and LEON3 `memcmp` get `T_ASSERT((ptr != NULL) \|\| (len == 0U))`-style preconditions (behavior change: NULL with nonzero length now traps). Retires 4 rows as a small M1 side step. `verify_canaries` and DOS `main` have no honest invariant: they stay with 3.5. No filler asserts. Fix the doc's "all ten would recurse" rationale (only the 4 output-path helpers + `t_assert_fail` recurse; the trap handler stays with 3.5). |
| Q3 | Baseline at 2.12, retire at 3.5 | A (recommended) | Andrew asked to confirm compliance and capability. Confirmed: 3.5's `write` + trap in isolated `.S`/`.asm` behind C prototypes removes 21.6/21.8 with no permit (assembly isolation per Dir 4.3, documented by 3.4); works on every lane including freestanding; only visible change is SIGILL/SIGTRAP instead of SIGABRT on Linux (Tartarus classifies by marker). |
| Q4 | Keep exact file + line + rule matching | A (recommended) | Any edit to a runtime forces a review of the recorded list. |
| Q2 | Linker-placed runtime state at 13.20 | A (recommended, after Andrew asked which path best serves v0.4.0 by its end) | Amend CP 13.20: canary arena/scratch and the DOS UART-ready flag become linker-placed objects declared in each lane's linker script / `.S` (same mechanism as locked linker-placed MMIO, reusing 12.15); `T-L1-PURE-GLOBALS` accepts declared placement, no permit. A struct-now or pass-down redesign was rejected (still a global / breaks pre-`main` asserts and the `t_canary_scratch(void)` API). |
| Q5 | Tag `v0.4.0-m0` with the findings open | A (recommended) | M0 exit only needs them recorded with an owner. This review closes the STATE item "Review CP 0.13 deviations". |

Scope changes: added side step **RT-1** (M1, before CP 1.3): precondition asserts in `t_secure_zero` x3 and LEON3 `memcmp`, retiring 4 rows. CP 13.20 gains a Do item for linker-placed runtime state. Nothing removed.

> Amended 2026-12-05: Q1's "verify_canaries and DOS main wait for 3.5" is superseded by `cp35_followups_grill_me_questions_decisions.md` Q1 (owner CP 13.20; CP 3.5 found no honest invariant).

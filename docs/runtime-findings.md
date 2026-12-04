# Recorded runtime findings (CP 0.13)

`scripts/lint-runtimes.sh` (`make lint-runtimes`) runs the image's `tartarus-lint`
(`--mode=pure --env=freestanding --memory=no_alloc`, `-std=c89`) over the three
runtime sources that slice-level L1 never sees:
`include/tartarus_runtime.c`, `arch/dos/tartarus_dos_runtime.c` and
`arch/leon3/leon3_runtime.c`. It reports only findings in the linted file (the
shared `include/` headers are linted with every slice). It fails on any finding
that has no row below.

These rows **record** findings; they are not permits or deviations (Q39: zero
deviations). Each one is retired by its owning checkpoint, and the row is deleted
then. Line numbers are exact: if an edit moves a line, the script fails until the
row is updated, so every change to a runtime is reviewed against this list.

Fixed in CP 0.13 rather than recorded:
- Rule 17.2 recursion in `com1_putc` and `uart_putc` (now iterative through `com1_raw`/`uart_raw`).
- Missing provenance stamps, missing `SAFETY` comments on pointer casts.
- The three `extern` function declarations in `.c` files (`t_dos_user_main`; LEON3 `main` and `_leon3_halt`), moved to the private headers `arch/dos/t_dos_runtime.h` and `arch/leon3/t_leon3_runtime.h`.

## Seen by `tartarus-lint`

| File | Line | Rule | Finding | Owner |
| :--- | ---: | :--- | :--- | :--- |
| `include/tartarus_runtime.c` | 8 | `T-L1-PURE-GLOBALS` | `g_linux_scratch`: canary scratch buffer returned by `t_canary_scratch` | 13.20 (linker-placed state) |
| `include/tartarus_runtime.c` | 20 | `T-L1-ASSERT-DENSITY` | `t_secure_zero` has no `T_ASSERT` | RT-1 (M1: NULL-with-length precondition) |
| `arch/dos/tartarus_dos_runtime.c` | 28 | `T-L1-PURE-GLOBALS` | `g_canary_arena`: guard words checked after the slice returns | 13.20 (linker-placed state) |
| `arch/dos/tartarus_dos_runtime.c` | 29 | `T-L1-PURE-GLOBALS` | `g_com_ready`: COM1 initialised once, also before `main` on an early assert | 13.20 (linker-placed state) |
| `arch/dos/tartarus_dos_runtime.c` | 33 | `T-L1-ASSERT-DENSITY` | `com1_init` (on `t_assert_fail`'s output path) | 3.5 |
| `arch/dos/tartarus_dos_runtime.c` | 82 | `T-L1-ASSERT-DENSITY` | `com1_put_u32` (on `t_assert_fail`'s output path) | 3.5 |
| `arch/dos/tartarus_dos_runtime.c` | 131 | `T-L1-ASSERT-DENSITY` | `verify_canaries` | 3.5 |
| `arch/dos/tartarus_dos_runtime.c` | 162 | `T-L1-ASSERT-DENSITY` | `t_secure_zero` | RT-1 (M1: NULL-with-length precondition) |
| `arch/dos/tartarus_dos_runtime.c` | 236 | `T-L1-ASSERT-DENSITY` | `main` (runtime entry, wraps `t_dos_user_main`) | 3.5 |
| `arch/leon3/leon3_runtime.c` | 17 | `T-L1-PURE-GLOBALS` | `g_leon3_scratch`: canary scratch buffer | 13.20 (linker-placed state) |
| `arch/leon3/leon3_runtime.c` | 64 | `T-L1-ASSERT-DENSITY` | `uart_put_u32` (on `t_assert_fail`'s output path) | 3.5 |
| `arch/leon3/leon3_runtime.c` | 105 | `T-L1-ASSERT-DENSITY` | `t_leon3_report_trap` (trap handler) | 3.5 |
| `arch/leon3/leon3_runtime.c` | 136 | `T-L1-ASSERT-DENSITY` | `t_assert_fail` itself: a `T_ASSERT` here would call itself | 3.5 |
| `arch/leon3/leon3_runtime.c` | 149 | `T-L1-ASSERT-DENSITY` | `t_secure_zero` | RT-1 (M1: NULL-with-length precondition) |
| `arch/leon3/leon3_runtime.c` | 252 | `T-L1-ASSERT-DENSITY` | `memcmp` (freestanding libc shim) | RT-1 (M1: NULL-with-length precondition) |

Why these are recorded and not fixed now:
- **`T-L1-ASSERT-DENSITY`, output path (`com1_init`, `com1_put_u32`,
  `uart_put_u32`, `t_assert_fail`) and the LEON3 trap handler:** a `T_ASSERT` here calls
  the runtime's own `t_assert_fail`, which prints through these helpers: a call cycle
  (the Rule 17.2 recursion this checkpoint removed). The `.S` assert (3.5) gives runtimes
  an assert path that does not re-enter them.
- **`T-L1-ASSERT-DENSITY`, off the output path:** `t_secure_zero` (all three) and LEON3
  `memcmp` get a real precondition (a NULL pointer only with zero length) in RT-1.
  `verify_canaries` and DOS `main` have no honest invariant to assert; filler asserts
  are not added, so they stay with 3.5.
- **`T-L1-PURE-GLOBALS`:** the runtimes are lint-checked as `pure`, but they own state a
  bare-metal runtime cannot do without (canary arenas, scratch buffers, the UART ready
  flag, which an assert before `main` also needs). 13.20 makes it linker-placed objects
  declared in each lane's linker script / `.S`, the same mechanism as linker-placed
  MMIO; the check accepts declared placement, with no permit.

Decisions: `docs/v0.4.0/runtime_findings_grill_me_questions_decisions.md` (grill-me, 2026-12-04).

## Not seen by `tartarus-lint` (cppcheck MISRA addon only)

| File | Line | Rule | Finding | Owner |
| :--- | ---: | :--- | :--- | :--- |
| `include/tartarus_runtime.c` | 14 | `MISRA C:2025 Rule 21.6` | `t_assert_fail` writes with `fprintf`/`fflush` (standard I/O) | 2.12 baselines, 3.5 retires |
| `include/tartarus_runtime.c` | 17 | `MISRA C:2025 Rule 21.8` | `t_assert_fail` calls `abort` | 2.12 baselines, 3.5 retires |

`tartarus-lint` has no rule for these two, so the script never matches them; they
are listed here so that 2.12 can baseline them when the runtimes join the cppcheck pass.

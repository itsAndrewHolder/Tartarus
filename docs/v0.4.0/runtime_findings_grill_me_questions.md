# Grill-me: recorded runtime findings (CP 0.13, M0 close)

Plan of attack: `docs/runtime-findings.md` (+ STATE.md "M0 close: open items", row "Review CP 0.13 deviations").
Decision log: `runtime_findings_grill_me_questions_decisions.md`.

Fact found before asking: of the 10 `T-L1-ASSERT-DENSITY` rows, only the assert-output path
(`com1_init`, `com1_put_u32`, `uart_put_u32`, `t_assert_fail`) would recurse with a `T_ASSERT`;
`t_leon3_report_trap` is a trap handler. The other 6 (`t_secure_zero` x3, LEON3 `memcmp`,
`verify_canaries`, DOS `main`) are off that path, so the doc's "all ten wait for 3.5" overstates it.

- Q1. The 6 off-path ASSERT-DENSITY rows: fix now with real preconditions, keep until 3.5, or assert all 6 now?
- Q2. The 3 PURE-GLOBALS rows (harness state in runtimes): keep until 13.20, restructure now, or exempt runtimes?
- Q3. Rules 21.6/21.8 in the Linux `t_assert_fail` (`fprintf`/`abort`): baseline at 2.12 and retire at 3.5, move to `t_host` now, or accept as hosted-only?
- Q4. Recorded-row matching: exact line (fails on any line move), or file + function + rule?
- Q5. Does the M0 tag wait for any of this?

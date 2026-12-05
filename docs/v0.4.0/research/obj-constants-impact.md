# Object-like constants: impact on done and future cards

Flash draft (deepseek-v4.1-flash, 2026-12-04), spot-checked; guideline numbers only. Input to the grill-me session in `obj-constants-grill-me.md`.

## A) DONE work impacted

- `include/tartarus_types.h:47-48` — `T_FALSE`/`T_TRUE` are *not* on the 6-macro keep list, but every slice, formal harness, runtime and `checks_pp.cpp:133` (`IsHeader ? T_TRUE : T_FALSE`, C++ TU) consumes them — convert to an enum; verify the C++ linter still links against the C `t_pcheck` API.
- `include/tartarus.h:52` (`TARTARUS_RTMATH_INLINE`), `include/tartarus_sync.h:5` (`_POSIX_C_SOURCE`) — already exempt; do not touch (M5 5.11 / 5.12 own them).
- `internal/export/runtime_assets.go:52-53` and `:101-102` — hand-copied `T_FALSE`/`T_TRUE` inside `TartarusTypesH` *and* `TartarusTypesBody`; `:134` and `:222` hold the two exempt macros — edit both literals in one commit and assert parity in `export_test.go` to stop drift.
- `internal/contract/lock.go:29,236,285` — `header_hash` is byte-exact; any header edit fails `L0-contract-lock` with "locked header … modified after contract lock" — re-lock with `tartarus amend <dir>` (precedent: `STATE.md:29` CP 0.10, `STATE.md:31` CP 0.12).
- `core/t_cscan/, core/t_json/, core/t_lock/, core/t_sha256/, core/t_pcheck/` `.tartarus-lock.json` — 5 of 7 locks go stale (`t_diff.h`/`t_rtmath.h` carry only a guard) — amend all five in one ordered pass, one commit per slice.
- `core/t_{cscan,diff,json,sha256}/.tartarus-state.json` — `last_fingerprints`/`repeat_streak` are file+line keyed; line shifts fabricate `repeat_of_attempt` — clear the state (or accept one full re-baseline run) before the next `verify`.
- `core/t_cscan/t_cscan.h:12-50` — 31 of the 73 constants (`T_TRIAGE_CLASS_*` 0–4, 22 `T_FEAT_*`, 4 `T_FEAT_MASK_*`); all ≤ `0x0F000000`, so int-representable and no exemption needed — enum + `(t_u32)` per Rule 10.3.
- `core/t_json/t_json.h:12-24` — 8 constants *already* carry `((t_u32)…)`/`((t_i32)(-1))` casts, which are dropped in an enumerator (initializer must be an int constant expression) — move the cast to use sites; `T_JSON_MAX_LIMIT ((t_u32)0x7FFFFFFFUL)` is the boundary case.
- `core/t_lock/t_lock.h:14,16`, `core/t_sha256/t_sha256.h:12-16`, `core/t_pcheck/t_pcheck.h:12` — 6 plain size constants, trivially convertible — but they feed `t_u32` arithmetic, so casts are needed at use sites, not in the initializer.
- `core/t_cscan/t_cscan_lex.c:4-5` (`CSCAN_TOK_CAP`, `CSCAN_CAP_COUNT 0x7FFFFFFFUL`) and `core/t_cscan/cli/cscan_main.c:7` — file-local object-like constants outside the `include/` inventory that the new rule *will* flag — decide scope before the rule ships as `error`.
- `arch/leon3/leon3_runtime.c:14-15` (`UART_SR_THE`, `UART_CTRL_TE`) convert; `:9-12` (`APBUART0_BASE` + 3 lvalue MMIO macros) stay — the three `APBUART_DATA/STATUS/CTRL` are lvalues, so they cannot be enums at all.
- `arch/dos/tartarus_dos_runtime.c:13-20` — `CANARY_SENTINEL 0xA55A` = 42330 > 32767, illegal as an enumerator under 16-bit `int` — keep as macro (or `static const t_u16`); `COM1_*`/`QEMU_EXIT_PORT 0xF4` fit.
- `examples/concurrent_counter/counter.h:11-14`, `examples/ringbuf/ringbuf.h:11-14` — negative status codes; enum changes the type of `COUNTER_ERR_*` in comparisons against `t_i32` returns (Rule 10.4 sign) — cast or keep and exempt; `ringbuf` is the canonical positive example (`STATE.md:32`).
- `docs/misra/coverage.json:152-164` (Dir 4.9) — stays bound to `T-L1-NO-FN-MACRO` (function-like only); wire the new id into the Rule 20.x family instead, not here.
- `docs/misra/coverage.json:311-322` (2.4), `:324-335` (2.5), `:454-465` (5.4) — all "partial / Cppcheck addon only / no negative fixture"; conversion deletes most of the macro population those rows describe — rewrite the notes and treat 2.5 as near-vacuous.
- `docs/misra/coverage.json:890-903` (10.3) and `:905-918` (10.4) — this is exactly where the `(t_u32)` decision lands; every mask/size without a use-site cast surfaces as `T-GCC-*` `-Wconversion`/`-Wsign-conversion`.
- `docs/misra/coverage.json:1736-1862` (Rules 20.5–20.15 rows) — need the new rule as an `enforcing_rule_ids` entry plus a fixture.
- `docs/misra/own-findings.json:23-263` (`arch/dos`, 30+ rows) and `:271+` (`arch/leon3`) — entries are location-keyed and the shrink-only ratchet (CP 2.12) rejects invented rows — re-baseline in the *same* commit as the arch edits, never after.
- `docs/misra/mechanisms.json` / `mechanisms.md` — 8 mechanism rows, none for "constant"; add an enum-constant row and regenerate via `scripts/gen-mechanisms.sh` (`TestMechanismsMDInSync`).
- `tools/tartarus-lint/src/checks_pp.cpp:40-73` — `MacroDefined` only rejects function-like macros and `#`/`##`; `T-L1-OBJ-MACRO-ENUM` + the 6-macro allowlist belongs here; `:179-183` currently files `#undef` under `T-L1-NO-FN-MACRO`.
- `internal/diag/rules.go:379-384` — `T-L1-NO-FN-MACRO` entry shape (summary/hint/example/`NoMechanicalFix`); the new rule needs its own entry, `FixKind` and reason or `TestEveryRuleIsAgentNative` (CP 1.6) fails.
- `internal/diag/guide.go` — no `#define` text at all today (only `rules.go` has any), and `M5.md:638` records the stale "Only 2 function-like macros" line at `:46` — the guide gains nothing to teach agents about constants without this change.
- `skills/tartarus/SKILL.md:86` — "Only 2 function-like macros allowed" tells agents nothing about object-like constants — add "int-range constants are enums (`T-L1-OBJ-MACRO-ENUM`); 6 exemptions".
- CBMC/diff-exec — `core/*/formal_*.c` include the slice header; L5 injects a private `tartarus_cprover.h` copy (`M5.md:641`), so no proof content changes — rerun `L5-cbmc` on all cores and confirm the recorded traces (`core/*/.tartarus-state.json`) are re-baselined.

## B) FUTURE cards (status todo)

- M5 **5.12** — `M5.md:638` — context still describes only "three switch families" and an allowlist grammar of "literals, other constants, casts, parentheses", with no notion of enums — amend: "int-range object-like constants are enums (`T-L1-OBJ-MACRO-ENUM`); only the 6 listed macros remain."
- M5 **5.12** — `M5.md:644` (step 4, `T-L1-PP-ALLOWLIST`) — default-deny dispatcher allows *any* allowed-body object-like macro — amend: "allow exactly the six exempt macros; an int-range constant reports `T-L1-OBJ-MACRO-ENUM`."
- M5 **5.12** — `M5.md:645` — the banned-construct→replacement table has no row for constants — amend: add "object-like constant → enum constant (+ `(t_u32)` where MISRA 10.3/10.4 needs it)".
- M5 **5.12** — `M5.md:646` — fixtures 72/73 and `TestPPAllowlist/repo_clean` assume macro-shaped violations and a clean repo — amend: add fixture `74_obj_macro_enum`, and make `repo_clean` assert the 6 exemptions.
- M5 **5.12** — `M5.md:642` and `:653` — `tartarus gen lanetypes` *replaces* `include/tartarus_types.h` with plain typedefs; converting `T_FALSE`/`T_TRUE` to an enum here would be deleted at 5.12 — amend: the generator emits the boolean enum.
- M5 **5.11** — `M5.md:620` — "do not restore `TARTARUS_RTMATH_INLINE`/`TARTARUS_NO_INLINE_RTMATH` as a compatibility knob" — the keep-list's "until CP 5.11" is exactly this deadline; land this change before 5.11 or add a removal note.
- M13 — `M13.md:451` — card says "Add `#define T_JSON_MAX_DEPTH 64U` and `T_JSON_ERR_DEPTH`" — amend to "add both to the `t_json` constant enum".
- M13 — `M13.md:645` — "Replace literals … with named `#define`s in `t_sha256.h`" — amend to "named enum constants".
- M13 — `M13.md:929` — "Replace direct `volatile` MMIO macros with the 12.15 register structs" — compatible, but `APBUART0_BASE` survives as an exempt macro — amend to state that explicitly.
- M8 — `M8.md:1313`/`:1349` (Rules 20.15 + 5.10, feature-test macros) — `_POSIX_C_SOURCE` in `tartarus_sync.h:5` is an intentional `#define` of a reserved-ish name and must not be swept up — amend: "the lane adapter record owns it (5.12); no permit is created."
- M8 — `M8.md:2116` — context lists feature-test macros as hidden behaviour; add one line that the survival of `_POSIX_C_SOURCE` is time-boxed to 5.12.
- M6 — `M6.md:318` — Q14 records the `T_RESTRICT` object-like macro being replaced by `@tartarus-restrict`; until then it is an unlisted `#define` — amend: name it in the exemption list or confirm it is already gone.
- M3 — `index.md:97` (3.1, schema v2, "no feature-test macros in Tier 0 `defines`") — confirm slice `defines` stays empty so the enum work never leaks into manifests; no card text change if it is.
- M4/M7/M12 — not individually verified in this pass (`index.md:114` 4.1 operator header, `:117` 4.4 c23 carve-out, and the M7 capacity / M12 register-map cards are the likely hits) — run `grep -n '#define' docs/v0.4.0/checkpoints/M4.md M7.md M12.md M11.md` before writing amendments, especially for macro-based operator headers.

## Decisions Andrew must make

1. **Cast placement:** `(t_u32)` inside the enumerator initializer (documents intent but does not change the enumerator's `int` type, and may itself trip Rule 10.3 on a cast literal) versus at every use site (correct for 10.3/10.4, ~73 sites of churn). The rule's `explain` text must pick one.
2. **Out-of-int-range values** (`CANARY_SENTINEL 0xA55A` on 16-bit DOS): keep the macro, or add `static const t_u16`/`t_u32` file-scope constants as a *second* lint exemption. Affects whether the rule can be "enums only".
3. **Enum shape:** anonymous enum per header (quick, pollutes the ordinary namespace, invisible to the export partitioner) versus a named `t_*_const_t` type (adds export surface, C++ consumers and the `<SLICE_NAME>_` prefix rule at `rules.go:352`).
4. **Lint scope/severity:** Tartarus-owned roots only (`include/`, `core/`, `arch/`, `examples/`, per the 5.10/5.12 owned-root predicate) at `error` from day one, or repo-wide at `warning` first — brownfield/quarantine examples are third-party-shaped by design.
5. **Choreography:** one commit (headers + 5 re-locks + `own-findings.json` re-baseline + state reset) versus three reviewable commits with the shrink-only ratchet green at each step; the MISRA re-baseline cannot land after the header change without breaking the ratchet.

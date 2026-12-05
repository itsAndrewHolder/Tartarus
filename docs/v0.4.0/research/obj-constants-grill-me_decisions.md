# Decisions: eliminating Tier 0 object-like constants

| Q# | Decision | Option | Notes / conditions |
| :- | :- | :- | :- |
| Q1 | Type by kind of value: counts/sizes/discriminants → `enum`; unsigned values/masks → `static const t_uN`; rare constant-expression use of a typed value → literal + generated equality check | A | Andrew asked whether "declared type" meant comments; clarified it is the real C form. |
| Q4 | `tartarus gen table`: data file → enum + name array + count check, slice-local view templates for any extra expansion, `gen table --from-xmacro` importer for forks | A+ | Templates and importer added after Andrew asked for zero capability/compat loss. |
| Q2 | Values that don't fit the lane's `int`: per-lane generation (enum where it fits, typed const otherwise); the toolchain's generated per-lane copy substitutes the literal so DOS code is immediate-speed (proven by L4-asm-check/L4-size) | A | Measured 2026-12-04 in tartarus:dev: `wcc -ox` emits `xor ax,_K_SENT` (memory load) for a static const vs `xor ax,0x1234` for an enum. Open Watcom ingestion: not scheduled (Andrew: juicier things to ratchet first). |
| Q3 | `t_const` generator: floats as `static const double` (same literal as a macro); 64-bit via the opaque `t_u64` (native on LP64, portable pair on 32/16-bit with full arithmetic, `uint64_t` in C99 exports, TartarusBench floor per lane); 64-bit dispatch via `gen table`; bit-exact generated checks; static initialisers write the literal, proven equal | A | No loss: 16-bit hardware has no 64-bit registers; Watcom's own `long long` calls helpers too. |
| Q5 | Typed constants: `static const` in the header (folded to immediates); if the card's MISRA fixture shows an unused/single-use object rule trips (Required under strict GRP), fall back to an `extern` declaration + literal substitution in generated copies. `extern` without substitution rejected (speed loss = capability loss) | A | Andrew: Cppcheck causes problems again; record it as a distant-future fork/ingestion candidate. |
| Q6 | `T-L1-OBJ-MACRO-ENUM`: Tartarus-owned roots (`include/`, `core/`, `arch/`, `examples/`) at error from day one; allow-list of 6 (5 after CP 5.11); brownfield/quarantine exempt by triage class | A | |
| Q7 | New card right after 5.12; one commit per slice (headers + re-lock + own-findings re-baseline together, shrink-only ratchet green); amend affected future cards now | A | |
| Q8 | Full teaching: guide section + explain text on the 8 topics in `obj-constants-domains.md`, wired into the rule's hints | A | |

Kept macros (locked earlier): `_POSIX_C_SOURCE`, `TARTARUS_RTMATH_INLINE` (until CP 5.11), `APBUART0_BASE`, `APBUART_DATA`, `APBUART_STATUS`, `APBUART_CTRL` — 6, then 5.

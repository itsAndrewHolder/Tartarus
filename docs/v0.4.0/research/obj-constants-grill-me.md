# Grill-me: eliminating Tier 0 object-like constants

Inputs: `obj-constants-domains.md` (capability by C domain) and `obj-constants-impact.md` (done and future cards). Locked so far: 6 macros stay (`_POSIX_C_SOURCE`, `TARTARUS_RTMATH_INLINE` until 5.11, `APBUART0_BASE`, `APBUART_DATA/STATUS/CTRL`), then 5 after CP 5.11. Hard rule: zero capability or performance loss in any C domain.

Feeds: a new M5 card after 5.12 (constant conversion + `T-L1-OBJ-MACRO-ENUM`), amendments to 5.12, M13 (`M13.md:451`, `:645`, `:929`), M8 (`:1313`, `:2116`), M6 (`:318`), and a teaching section in `internal/diag/guide.go`.

| Q | Decision | Options (recommended first) |
| :- | :- | :- |
| Q1 | How is a constant's type chosen? | A: by declared Tartarus type: `enum` for int-context values (counts, sizes, discriminants), `static const t_uN` for unsigned values and masks, inline literal + generated static check where a constant expression above INT_MAX is required · B: `enum` everywhere + `(t_u32)` cast at each unsigned use · C: named enum types per slice |
| Q2 | Values that don't fit a 16-bit `int` (DOS `CANARY_SENTINEL 0xA55A`, ports above 32767) | A: generated per-lane header emits `enum` where it fits the lane's `int`, `static const t_u16/t_u32` otherwise · B: keep them as macros (exemption list grows) |
| Q3 | Float and 64-bit constants (no enum can hold them; `static const` isn't a C89 constant expression) | A: `t_const` generator emits `static const double` / `t_u64` pairs + bit-exact static checks; static initializers use the literal · B: allow object-like macros for floats/64-bit only |
| Q4 | X-macro tables (opcodes, keywords, error tables) | A: `tartarus gen table`: data file → enum + name array + count check, byte-diffed by `gen check` · B: hand-maintained parallel enum + array with a length test |
| Q5 | Shared constants in headers: storage | A: `enum` needs none; typed constants as one `extern const` definition in the slice's `.c`, declared in the header · B: `static const` in the header (copy per file, relies on dead-stripping) |
| Q6 | Lint rule `T-L1-OBJ-MACRO-ENUM` scope and severity | A: Tartarus-owned roots (`include/`, `core/`, `arch/`, `examples/`) at error from day one; brownfield/quarantine exempt by triage · B: repo-wide warning first |
| Q7 | When and how is it built? | A: one new card right after 5.12 (5.12 already regenerates `tartarus_types.h`), headers + re-locks + own-findings re-baseline in one commit per slice; also amend the future cards now · B: fold it into 5.12 |
| Q8 | Teaching | A: new `guide` section + `explain` text on all 8 topics in `obj-constants-domains.md`, wired into rule hints · B: rule hints only |

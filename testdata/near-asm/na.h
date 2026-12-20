/* Near-assembly speed experiment (CP 8.21f): the entry points every
 * implementation provides. Test data only: nothing here ships.
 *
 * Four implementations of three routines, suffixes:
 *   _twin   (a) plain Tier 0 C89, the reference every other one is
 *               diff-executed against (SHA-256: the t_sha256 slice itself)
 *   _asm    (b) hand-written x86 assembly on the lane's own instruction
 *               set (asm_x86_64.S, asm_i386.S): scalar, no ISA extension
 *               the lane's C may not use
 *   _proto  (c) proto-Ambrosia C89: the facts Ambrosia would state
 *               (widths, wrap mode, disjointness, bounds) written out
 *   _gen    (d) C89 emitted by a generator (gen_*.c, written by
 *               internal/timing/nearasm_test.go; do not edit)
 *
 * Controls (Andrew's CP 8.21f scope, 2026-12-16):
 *   _o3     the twin's own source built at -O3 (run.sh renames it)
 *   _v3     the twin's own source built at -O2 -march=x86-64-v3 (both
 *           lanes: GCC 14 accepts the level with -m32)
 *   _ni     SHA-256 with the SHA extensions (sha256rnds2), an ISA kernel
 *   _wrap   the bignum twins with each carry in the wrapping form
 *           (s = a + b; c = s < a), which the Tier 0 no-wrap rule forbids
 *   _ll     addmul8 with each product in `unsigned long long` (C99, the
 *           one file built -std=c99; CP 8.21k data point, review D3)
 *
 * Contracts shared by every implementation:
 *   copy:   dst[0..n) = src[0..n); the two ranges never overlap.
 *   add8:   r = a + b over 8 little-endian 32-bit limbs; returns the
 *           carry out (0 or 1). r may not overlap a or b.
 *   addmul8: r += a * m over 8 limbs; returns the carry limb.
 *           r may not overlap a.
 *   sha:    one SHA-256 block compression (FIPS 180-4 6.2.2) of the
 *           64-byte block into the 8-word chaining state.
 */
#ifndef NA_H
#define NA_H

#include "tartarus_types.h"

void na_copy_twin(t_u8 *dst, const t_u8 *src, t_u32 n);
void na_copy_o3(t_u8 *dst, const t_u8 *src, t_u32 n);
void na_copy_v3(t_u8 *dst, const t_u8 *src, t_u32 n);
void na_copy_asm(t_u8 *dst, const t_u8 *src, t_u32 n);
void na_copy_proto(t_u8 *dst, const t_u8 *src, t_u32 n);
void na_copy_gen(t_u8 *dst, const t_u8 *src, t_u32 n);

t_u32 na_add8_twin(t_u32 *r, const t_u32 *a, const t_u32 *b);
t_u32 na_add8_o3(t_u32 *r, const t_u32 *a, const t_u32 *b);
t_u32 na_add8_v3(t_u32 *r, const t_u32 *a, const t_u32 *b);
t_u32 na_add8_asm(t_u32 *r, const t_u32 *a, const t_u32 *b);
t_u32 na_add8_proto(t_u32 *r, const t_u32 *a, const t_u32 *b);
t_u32 na_add8_gen(t_u32 *r, const t_u32 *a, const t_u32 *b);
t_u32 na_add8_wrap(t_u32 *r, const t_u32 *a, const t_u32 *b);

t_u32 na_addmul8_twin(t_u32 *r, const t_u32 *a, t_u32 m);
t_u32 na_addmul8_o3(t_u32 *r, const t_u32 *a, t_u32 m);
t_u32 na_addmul8_v3(t_u32 *r, const t_u32 *a, t_u32 m);
t_u32 na_addmul8_asm(t_u32 *r, const t_u32 *a, t_u32 m);
t_u32 na_addmul8_proto(t_u32 *r, const t_u32 *a, t_u32 m);
t_u32 na_addmul8_gen(t_u32 *r, const t_u32 *a, t_u32 m);
t_u32 na_addmul8_wrap(t_u32 *r, const t_u32 *a, t_u32 m);
t_u32 na_addmul8_ll(t_u32 *r, const t_u32 *a, t_u32 m);

void na_sha_twin(t_u32 *state, const t_u8 *block);
void na_sha_o3(t_u32 *state, const t_u8 *block);
void na_sha_v3(t_u32 *state, const t_u8 *block);
void na_sha_asm(t_u32 *state, const t_u8 *block);
void na_sha_ni(t_u32 *state, const t_u8 *block);
void na_sha_proto(t_u32 *state, const t_u8 *block);
void na_sha_gen(t_u32 *state, const t_u8 *block);

/* Time-stamp counter, low and high words (lfence; rdtsc). */
t_u32 na_tsc_lo(void);
t_u32 na_tsc_hi(void);

/* n iterations (n >= 1) of a dependent decrement chain: n core cycles when
 * the SMT sibling is idle, about 2n when it is busy (one taken branch per
 * cycle per core). The driver's APERF check runs it. */
void na_spin(t_u32 n);

/* Low word of APERF, the core's actual clock cycles in C0 (rdpru). */
t_u32 na_aperf_lo(void);

#endif /* NA_H */

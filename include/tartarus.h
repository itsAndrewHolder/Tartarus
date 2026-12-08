#ifndef TARTARUS_H
#define TARTARUS_H

/*
 * Tartarus Audited C89 Runtime Contract Header
 *
 * Provides portable assertions, constant-time/volatile memory zeroing,
 * cross-architecture Differential Execution trace emitters, CBMC symbolic
 * nondeterminism hooks, and audited modular 32-bit wrapping/rotation math.
 */

#include <stddef.h>
#include "tartarus_types.h"

void t_assert(t_bool ok);
void t_hot_assert(t_bool ok);
/* Report an assertion failure at site and trap on the target. */
void t_assert_fail(t_u32 site);

/* Zero len bytes at ptr via volatile byte stores so the compiler cannot elide wiping. */
void t_secure_zero(void *ptr, size_t len);

/* Emit a deterministic 32-bit unsigned trace event ("T_DIFF:<tag>=<val>") for L4-diff-exec. */
void t_emit_u32(const char *tag, t_u32 val);

/* Emit a deterministic 32-bit signed trace event ("T_DIFF:<tag>=<val>") for L4-diff-exec. */
void t_emit_i32(const char *tag, t_i32 val);

/* Return a symbolic 32-bit unsigned value under CBMC (__CPROVER__), or 0U natively. */
t_u32 t_nondet_u32(void);

/* Return a symbolic 8-bit unsigned value under CBMC (__CPROVER__), or 0U natively. */
t_u8 t_nondet_u8(void);

/* Return the JPL Rule 10 guarded 64-byte scratch buffer checked for canary integrity on DOS. */
t_u8 *t_canary_scratch(void);

/*
 * Audited modular 32-bit wrapping arithmetic and bit-rotation primitives,
 * defined in core/t_rtmath/t_rtmath.c. "tartarus export --std c99" emits them
 * as static inline definitions for C99 and C++ consumers (CP 5.11).
 */
/* Compute (a + b) mod 2^32 without unsigned integer wraparound UB. */
t_u32 t_wrap_add_u32(t_u32 a, t_u32 b);

/* Compute (a - b) mod 2^32 without unsigned integer wraparound UB. */
t_u32 t_wrap_sub_u32(t_u32 a, t_u32 b);

/* Compute (a * b) mod 2^32 without unsigned integer wraparound UB. */
t_u32 t_wrap_mul_u32(t_u32 a, t_u32 b);

/* Rotate 32-bit unsigned word x left by (n & 31) bits. */
t_u32 t_rotl_u32(t_u32 x, t_u32 n);

/* Rotate 32-bit unsigned word x right by (n & 31) bits. */
t_u32 t_rotr_u32(t_u32 x, t_u32 n);

#endif /* TARTARUS_H */

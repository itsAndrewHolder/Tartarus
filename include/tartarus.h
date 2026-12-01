#ifndef TARTARUS_H
#define TARTARUS_H

#include <stddef.h>
#include "tartarus_types.h"

#ifdef __cplusplus
extern "C" {
#endif

void t_assert_fail(const char *file, unsigned long line, const char *expr);
void t_secure_zero(void *ptr, size_t len);

/* Cross-architecture Differential Execution trace emitters. */
void t_emit_u32(const char *tag, t_u32 val);
void t_emit_i32(const char *tag, t_i32 val);

/* Optional CBMC symbolic nondeterminism primitives (return 0 outside CBMC). */
t_u32 t_nondet_u32(void);
t_u8 t_nondet_u8(void);

/* JPL Rule 10 guarded 64-byte scratch slot checked for canary integrity on DOS. */
t_u8 *t_canary_scratch(void);

/* Audited modular 32-bit wrapping arithmetic and bit-rotation primitives. */
t_u32 t_wrap_add_u32(t_u32 a, t_u32 b);
t_u32 t_wrap_sub_u32(t_u32 a, t_u32 b);
t_u32 t_wrap_mul_u32(t_u32 a, t_u32 b);
t_u32 t_rotl_u32(t_u32 x, t_u32 n);
t_u32 t_rotr_u32(t_u32 x, t_u32 n);

/*
 * Audited Tartarus Assertion Primitives (the only 2 function-like macros
 * permitted under Layer 1 rules). T_ASSERT remains active in all builds.
 */
#define T_STATIC_ASSERT(cond, tag) \
    extern int t_static_assert_##tag[(cond) ? 1 : -1]

#ifdef __CPROVER__
void __CPROVER_assert(int assertion, const char *description);
#define T_ASSERT(cond) __CPROVER_assert((cond), #cond)
#else
#define T_ASSERT(cond) \
    do { \
        if (!(cond)) { \
            t_assert_fail(__FILE__, (unsigned long)__LINE__, #cond); \
        } \
    } while (0)
#endif

#ifdef __cplusplus
}
#endif

#endif /* TARTARUS_H */

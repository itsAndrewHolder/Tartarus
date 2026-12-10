#ifndef TARTARUS_CPROVER_H
#define TARTARUS_CPROVER_H

/*
 * CBMC verification declarations (CP 5.12, CP 6.1). Only L5-cbmc injects this
 * header into its private copies of the verification runtime and of every C
 * formal harness; Tier 0 source never includes it, and no export, fork or
 * lane include path names it.
 *
 * It holds no directive besides the include guard, so it cannot include
 * tartarus_types.h: the helpers are declared with the analysis lane's
 * underlying types (t_u32 = unsigned int, t_u16 = unsigned short,
 * t_u8 = unsigned char, t_bool = int), which the compiler checks against
 * the definitions in tartarus_runtime_verify.c and against tartarus.h.
 * Every name below stays legal in both C89 and C23 (no C23 keyword or
 * predefined macro as a parameter name).
 */

/* CBMC builtins and nondeterministic sources. */
void __CPROVER_assert(int assertion, const char *description);
void __CPROVER_assume(int assumption);
int __CPROVER_same_object(const void *first, const void *second);
extern unsigned int nondet_uint(void);
extern unsigned short nondet_ushort(void);
extern unsigned char nondet_uchar(void);

/* Symbolic values for formal harnesses (bodies in tartarus_runtime_verify.c). */
unsigned int t_nondet_u32(void);
unsigned short t_nondet_u16(void);
unsigned char t_nondet_u8(void);
/* Returns T_FALSE or T_TRUE, nothing else. */
int t_nondet_bool(void);

/* Restrict the paths CBMC explores to those where cond is not T_FALSE. */
void t_assume(int cond);

/* T_TRUE when both pointers point into the same object (CP 6.7 harness). */
int t_same_object(const void *first, const void *second);

#endif /* TARTARUS_CPROVER_H */

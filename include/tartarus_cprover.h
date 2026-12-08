#ifndef TARTARUS_CPROVER_H
#define TARTARUS_CPROVER_H

/*
 * CBMC verification declarations (CP 5.12). Only L5-cbmc injects this header
 * (-include) into its private copy of the runtime; Tier 0 source never
 * includes it, and no export or slice ships it.
 */

void __CPROVER_assert(int assertion, const char *description);
extern unsigned int nondet_uint(void);
extern unsigned char nondet_uchar(void);

#endif /* TARTARUS_CPROVER_H */

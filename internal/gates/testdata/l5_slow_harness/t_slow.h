#ifndef T_SLOW_H
#define T_SLOW_H

/* CP 7.19f fixture: one mixing step per round (multiply by an odd constant,
 * then xor with a right shift). Both steps are bijections on 32 bits. */
unsigned long t_slow_mix(unsigned long x, unsigned int rounds);

#endif

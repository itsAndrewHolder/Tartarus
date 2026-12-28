/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef SPLIT_H
#define SPLIT_H

#include "tartarus.h"

/* The quotient for a divisor above 0, and 0 for any other. */
t_i32 split_positive(t_i32 n, t_i32 d);

/* The remainder. It is 0 for the divisors 0 and -1. */
t_i32 split_rest(t_i32 n, t_i32 d);

/* The quotient. It is 0 for the divisor 0 and for the smallest number. */
t_i32 split_small(t_i32 n, t_i32 d);

/* Whole weeks in a number of days. */
t_i32 split_weeks(t_i32 days);

/* The quotient of two numbers without a sign, and 0 for the divisor 0. */
t_u32 split_unsigned(t_u32 n, t_u32 d);

#endif /* SPLIT_H */

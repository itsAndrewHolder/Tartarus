/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c17_strict reason="C17 line comments, and a name with a letter that is not ASCII (CP 9.15)" */
// A bill, in the C17 form of a comment.
#ifndef BILL_H
#define BILL_H

#include "tartarus.h"

/* The sum of a bill: the cost and the tax on it. */
t_u32 bill_sum(t_u32 cost, t_u32 tax);

#endif /* BILL_H */

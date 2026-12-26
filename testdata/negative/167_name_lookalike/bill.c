/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c17_strict reason="C17 line comments, and a name with a letter that is not ASCII (CP 9.15)" */
// The second cost begins with a Cyrillic letter, which C17 allows.
#include "bill.h"

t_u32 bill_sum(t_u32 cost, t_u32 tax)
{
    t_assert(cost <= 1000U);
    t_assert(tax <= 1000U);
    {
        const t_u32 сost = cost + tax;

        return cost + (сost - cost);
    }
}

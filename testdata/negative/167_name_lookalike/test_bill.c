/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c17_strict reason="C17 line comments, and a name with a letter that is not ASCII (CP 9.15)" */
// The cost and the tax, once.
#include "bill.h"

int main(void)
{
    const t_bool ok = (bill_sum(100U, 7U) == 107U) ? T_TRUE : T_FALSE;

    t_emit_u32("ok", (ok == T_TRUE) ? 1U : 0U);
    return (ok == T_TRUE) ? 0 : 1;
}

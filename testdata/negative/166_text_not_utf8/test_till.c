/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "till.h"

int main(void)
{
    const t_bool ok = ((till_change(500U, 120U) == 380U) && (till_change(100U, 120U) == 0U))
                          ? T_TRUE : T_FALSE;

    t_emit_u32("ok", (ok == T_TRUE) ? 1U : 0U);
    return (ok == T_TRUE) ? 0 : 1;
}

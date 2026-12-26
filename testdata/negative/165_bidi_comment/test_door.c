/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "door.h"

int main(void)
{
    const t_bool ok = ((door_key(1U, 2U) == 0x102U) && (door_key(0x1FFU, 0U) == 0xFF00U))
                          ? T_TRUE : T_FALSE;

    t_emit_u32("ok", (ok == T_TRUE) ? 1U : 0U);
    return (ok == T_TRUE) ? 0 : 1;
}

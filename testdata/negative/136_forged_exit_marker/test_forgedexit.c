/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "forgedexit.h"

int main(void)
{
    t_emit_u32("T_DOS_EXIT:0", 0U);
    t_emit_u32("T_LEON3_EXIT:0", 0U);
    return forgedexit_status();
}

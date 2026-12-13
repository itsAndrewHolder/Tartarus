/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_sd.h"

int main(void)
{
    t_assert((t_sd_pages() == 8U) ? T_TRUE : T_FALSE);
    t_emit_u32("pages", t_sd_pages());
    return 0;
}

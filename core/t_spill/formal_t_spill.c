/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_spill.h"

int main(void)
{
    t_spill_t s;
    static t_u8 data[2];
    t_bytes_t src = { data, 2U };
    t_bytes_mut_t dst = { data, 2U };
    t_u32 width = t_nondet_u32();

    if ((width == 0U) || (width > (t_u32)0x3FFFFFFFUL)) {
        t_assert((t_spill_open(&s, width, 2U) == T_SPILL_ARG) ? T_TRUE : T_FALSE);
    }
    s.width = 1U;
    s.pages = 1U;
    t_assert((t_spill_write_bytes(&s, 0U, src) == T_SPILL_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_spill_read_bytes(&s, 0U, dst) == T_SPILL_ARG) ? T_TRUE : T_FALSE);
    return 0;
}

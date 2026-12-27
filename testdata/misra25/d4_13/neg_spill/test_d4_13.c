/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#include "d4_13.h"

int main(void)
{
    static const t_u8 data[4] = { 1U, 2U, 3U, 4U };
    t_bytes_t src = { NULL, 4U };
    t_spill_status_t st;

    src.ptr = data;
    st = d4_13_store(src);
    t_assert((st == T_SPILL_OK) || (st == T_SPILL_IO));
    return 0;
}

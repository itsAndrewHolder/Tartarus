/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */
/* CP 7.13c fixture: the sound test, run on every lane. */
#include "tro.h"

int main(void)
{
    static const t_u8 bytes[4] = { 1U, 2U, 3U, 250U };

    t_emit_u32("t_tro_sum_4", t_tro_sum(bytes, 4U));
    t_emit_u32("t_tro_sum_0", t_tro_sum(bytes, 0U));
    return ((t_tro_sum(bytes, 4U) == 256U) && (t_tro_sum(bytes, 0U) == 0U)) ? 0 : 1;
}

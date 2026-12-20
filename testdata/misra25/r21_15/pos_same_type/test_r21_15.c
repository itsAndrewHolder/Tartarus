/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "r21_15.h"

int main(void)
{
    const r21_15_rec_t from = { 7U, 9U };
    const t_u8 bytes[2] = { 1U, 2U };
    r21_15_rec_t to = { 0U, 0U };
    t_u32 values[4] = { 1U, 2U, 3U, 4U };

    r21_15_copy(&to, &from);
    r21_15_shift(&values[0]);
    t_assert(to.value == 9U);
    t_assert(values[3] == 3U);
    t_assert(r21_15_same(&bytes[0], &bytes[0], 2U) == T_TRUE);
    return ((to.value == 9U) && (values[3] == 3U)) ? 0 : 1;
}

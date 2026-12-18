/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "r21_15.h"

int main(void)
{
    const t_u8 bytes[8] = { 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U };
    t_u32 key = r21_15_key(&bytes[0], 8U);

    t_assert(key == 0U);
    return (key == 0U) ? 0 : 1;
}

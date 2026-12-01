/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "crc32.h"

int main(void)
{
    static const t_u8 k_vec[9] = {
        (t_u8)'1', (t_u8)'2', (t_u8)'3', (t_u8)'4', (t_u8)'5',
        (t_u8)'6', (t_u8)'7', (t_u8)'8', (t_u8)'9'
    };
    static const t_u8 k_zero[1] = {0U};
    t_u32 c_vec;
    t_u32 c_zero;

    if (crc32_ieee(NULL, 4U) != 0UL) {
        return 1;
    }
    if (crc32_ieee(k_zero, 0U) != 0UL) {
        return 2;
    }

    c_vec = crc32_ieee(k_vec, sizeof(k_vec));
    if (c_vec != (t_u32)0xCBF43926UL) {
        return 3;
    }

    c_zero = crc32_ieee(k_zero, 1U);
    if (c_zero != (t_u32)0xD202EF8DUL) {
        return 4;
    }

    t_emit_u32("crc_vec", c_vec);
    t_emit_u32("crc_zero", c_zero);
    return 0;
}

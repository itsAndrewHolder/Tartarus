/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "crc32.h"

static t_u32 crc_step_byte(t_u32 crc, t_u8 byte)
{
    t_u32 cur;
    t_u32 bit;
    t_u32 poly = (t_u32)0xEDB88320UL;

    cur = crc ^ (t_u32)byte;
    for (bit = 0U; bit < 8U; ++bit) {
        if ((cur & 1UL) != 0UL) {
            cur = (cur >> 1U) ^ poly;
        } else {
            cur = cur >> 1U;
        }
    }
    t_assert(bit == 8U);
    return cur;
}

t_u32 crc32_ieee(const t_u8 *buf, size_t len)
{
    t_u32 crc;
    size_t i;
    t_u32 mask = (t_u32)0xFFFFFFFFUL;

    if ((buf == NULL) || (len == 0U)) {
        return 0UL;
    }
    t_assert(buf != NULL);

    crc = mask;
    for (i = 0U; i < len; ++i) {
        crc = crc_step_byte(crc, buf[i]);
    }
    return crc ^ mask;
}

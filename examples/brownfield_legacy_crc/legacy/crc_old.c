// Legacy C99 + GNU implementation serving as brownfield characterization oracle.
#include <stdint.h>
#include "crc32.h"

__attribute__((noinline))
static uint32_t crc_step_byte(uint32_t crc, uint8_t byte) {
    crc ^= (uint32_t)byte;
    for (int bit = 0; bit < 8; bit++) {
        if ((crc & 1U) != 0U) {
            crc = (crc >> 1) ^ 0xEDB88320U;
        } else {
            crc >>= 1;
        }
    }
    return crc;
}

t_u32 crc32_ieee(const t_u8 *buf, size_t len) {
    if (buf == NULL || len == 0U) {
        return 0U;
    }
    uint32_t crc = 0xFFFFFFFFU;
    for (size_t i = 0; i < len; i++) {
        crc = crc_step_byte(crc, buf[i]);
    }
    return (t_u32)(crc ^ 0xFFFFFFFFU);
}

/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#ifndef CRC32_H
#define CRC32_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

t_u32 crc32_ieee(const t_u8 *buf, size_t len);

#ifdef __cplusplus
}
#endif

#endif /* CRC32_H */

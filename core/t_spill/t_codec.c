/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_spill.h"
#include "tartarus_wire.h"


void t_spill_encode_u32(t_u8 *dst, t_u32 value)
{
    t_le32_write(dst, value);
}

t_u32 t_spill_decode_u32(const t_u8 *src)
{
    return t_le32_read(src);
}

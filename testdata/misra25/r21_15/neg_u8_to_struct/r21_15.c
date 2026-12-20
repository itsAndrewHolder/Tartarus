/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include <string.h>
#include "r21_15.h"

t_u32 r21_15_key(const t_u8 *bytes, t_u32 len)
{
    r21_15_rec_t rec;

    t_assert(len == (t_u32)sizeof(rec));
    (void)memcpy(&rec, bytes, sizeof(rec));
    return rec.key;
}

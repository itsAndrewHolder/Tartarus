/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "tag.h"

t_u32 tag_write(t_bytes_mut_t out, t_u8 kind, t_u32 weight)
{
    tag_t tag;
    /* SAFETY: a byte pointer may read every byte of the record */
    const t_u8 *bytes = (const t_u8 *)&tag;
    t_u32 n = 0U;

    tag.kind = kind;
    tag.weight = weight;
    if ((out.ptr != NULL) && (out.len >= (t_u32)sizeof(tag))) {
        while (n < (t_u32)sizeof(tag)) {
            out.ptr[n] = bytes[n];
            ++n;
        }
        t_assert((n <= out.len) ? T_TRUE : T_FALSE);
    }
    return n;
}

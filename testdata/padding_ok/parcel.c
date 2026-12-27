/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "parcel.h"

t_u32 parcel_sum(const t_u8 *bytes, t_u32 n)
{
    t_u32 sum = 5381U;

    if (bytes != NULL) {
        t_u32 i;

        for (i = 0U; i < n; ++i) {
            sum = t_wrap_mul_u32(sum, 33U) ^ (t_u32)bytes[i];
        }
    }
    return sum;
}

t_u32 parcel_write(t_bytes_mut_t out, const parcel_t *p)
{
    t_u8 *to = out.ptr;
    t_u32 n = 0U;

    if ((p != NULL) && (to != NULL) && (out.len >= (t_u32)PARCEL_BYTES)) {
        to[0] = p->kind;
        to[1] = (t_u8)(p->weight & 0xFFU);
        to[2] = (t_u8)((p->weight >> 8) & 0xFFU);
        to[3] = (t_u8)((p->weight >> 16) & 0xFFU);
        to[4] = (t_u8)(p->weight >> 24);
        n = (t_u32)PARCEL_BYTES;
    }
    t_assert((n <= out.len) ? T_TRUE : T_FALSE);
    return n;
}

t_u32 parcel_image(t_u8 kind, t_u32 weight)
{
    parcel_t p;

    t_secure_zero(&p, sizeof(p));
    p.kind = kind;
    p.weight = weight;
    /* SAFETY: a byte pointer may read every byte of the record, and all are set */
    return parcel_sum((const t_u8 *)&p, (t_u32)sizeof(p));
}

/* Copy the first PARCEL_NAME bytes of name into line; returns how many. */
static t_u32 parcel_line(t_u8 *line, t_bytes_t name)
{
    t_u32 len = 0U;

    if (name.ptr != NULL) {
        t_u32 i;

        len = (name.len < (t_u32)PARCEL_NAME) ? name.len : (t_u32)PARCEL_NAME;
        for (i = 0U; i < len; ++i) {
            line[i] = name.ptr[i];
        }
    }
    t_assert((len <= (t_u32)PARCEL_NAME) ? T_TRUE : T_FALSE);
    return len;
}

t_u32 parcel_seal(t_bytes_t name)
{
    t_u8 line[PARCEL_NAME];
    t_u32 i;

    for (i = parcel_line(line, name); i < (t_u32)PARCEL_NAME; ++i) {
        line[i] = (t_u8)0U;
    }
    return parcel_sum(line, (t_u32)sizeof(line));
}

t_u32 parcel_mark(t_bytes_t name)
{
    t_u8 line[PARCEL_NAME];
    t_u32 len = parcel_line(line, name);

    return parcel_sum(line, len);
}

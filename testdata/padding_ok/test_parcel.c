/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "parcel.h"

int main(void)
{
    static const t_u8 text[] = { 65U, 100U, 97U };
    static const t_u8 line[PARCEL_NAME] = { 65U, 100U, 97U, 0U, 0U, 0U, 0U, 0U };
    t_u8 buf[PARCEL_BYTES] = { 0U };
    parcel_t p;
    t_bytes_mut_t out;
    t_bytes_t name;

    p.kind = (t_u8)7U;
    p.weight = 0x01020304U;
    out.ptr = buf;
    out.len = (t_u32)sizeof(buf);
    t_assert(parcel_write(out, &p) == (t_u32)PARCEL_BYTES);
    t_assert((buf[0] == (t_u8)7U) && (buf[1] == (t_u8)4U) && (buf[4] == (t_u8)1U));
    t_assert(parcel_write(out, NULL) == 0U);
    out.len = 4U;
    t_assert(parcel_write(out, &p) == 0U);
    out.ptr = NULL;
    out.len = 0U;
    t_assert(parcel_write(out, &p) == 0U);
    t_assert(parcel_image((t_u8)7U, 250U) == parcel_image((t_u8)7U, 250U));
    t_assert(parcel_image((t_u8)7U, 250U) != parcel_image((t_u8)7U, 251U));
    name.ptr = text;
    name.len = (t_u32)sizeof(text);
    t_assert(parcel_seal(name) == parcel_sum(line, (t_u32)sizeof(line)));
    t_assert(parcel_mark(name) == parcel_sum(text, (t_u32)sizeof(text)));
    name.ptr = line;
    name.len = (t_u32)sizeof(line);
    t_assert(parcel_mark(name) == parcel_seal(name));
    t_assert(parcel_sum(NULL, 0U) == 5381U);
    return 0;
}

/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "tag.h"

int main(void)
{
    t_u8 buf[16] = { 0U };
    t_bytes_mut_t out;

    out.ptr = buf;
    out.len = (t_u32)sizeof(buf);
    t_assert(tag_write(out, (t_u8)7U, 250U) == (t_u32)sizeof(tag_t));
    t_assert(buf[0] == (t_u8)7U);
    out.len = 3U;
    t_assert(tag_write(out, (t_u8)7U, 250U) == 0U);
    out.ptr = NULL;
    out.len = 0U;
    t_assert(tag_write(out, (t_u8)7U, 250U) == 0U);
    return 0;
}

/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include <string.h>
#include "banned.h"

t_bool banned_order(const t_u32 *keys, t_u32 *perm)
{
    return t_sort_perm_u32(keys, perm, 3U);
}

t_str_status_t banned_is_hello(const char *s, t_bool *out)
{
    t_bytes_t have;
    t_bytes_t want;
    t_str_status_t st;
    t_assert(s != NULL);
    t_assert(out != NULL);
    st = t_str_from_cstr(s, 16U, &have);
    if (st == T_STR_OK) {
        st = t_str_from_cstr("hello", 16U, &want);
    }
    if (st == T_STR_OK) {
        st = t_str_eq(have, want, out);
    }
    return st;
}

t_bool banned_same_bytes(const t_u8 *a, const t_u8 *b, t_u32 n)
{
    return (memcmp(a, b, n) == 0) ? T_TRUE : T_FALSE;
}

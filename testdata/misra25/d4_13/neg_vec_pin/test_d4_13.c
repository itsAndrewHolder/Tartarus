/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#include "d4_13.h"

int main(void)
{
    t_page_entry_t table[1];
    t_page_space_t sp;
    static t_vec_t v;
    const t_u32 three = 3U;
    t_u32 out = 0U;

    t_assert(t_page_space_init(&sp, 1U, table, 1U, &T_PAGE_OPS_NONE) == T_PAGE_OK);
    t_assert(t_vec_init(&v, &sp) == T_VEC_OK);
    t_assert(t_vec_push(&v, &three) == T_VEC_OK);
    t_assert(d4_13_double(&v, 0U) == T_VEC_OK);
    t_assert(t_vec_get(&v, 0U, &out) == T_VEC_OK);
    t_assert((out == 6U) ? T_TRUE : T_FALSE);
    return 0;
}

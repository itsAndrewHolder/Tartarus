/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_opt.h"

/* Count newly fetched words separately from grouped flag steps. A
 * positional word can be pending once, even though index has advanced. */
int main(void)
{
    static const t_u8 keys[] = "vo:";
    static const t_u8 name[] = "v";
    static const t_opt_long_t table[] = { { { name, 1U }, T_FALSE, (t_u8)'v' } };
    char a[4];
    char b[4];
    char *args[3];
    t_host_t host;
    t_opt_state_t st;
    t_opt_t opt;
    t_bytes_t spec = { keys, 3U };
    t_u32 n = t_nondet_u32() % 3U;
    t_u32 i;
    t_u32 used = 0U;
    t_opt_status_t rc = T_OPT_OK;

    for (i = 0U; i < 3U; ++i) {
        a[i] = (char)(t_nondet_u32() & 127U);
        b[i] = (char)(t_nondet_u32() & 127U);
    }
    a[3] = '\0';
    b[3] = '\0';
    args[0] = a;
    args[1] = a;
    args[2] = b;
    t_assert((t_host_init(&host, (int)n + 1, args) == T_HOST_OK) ? T_TRUE : T_FALSE);
    t_assert((t_opt_init(&st, &host, spec) == T_OPT_OK) ? T_TRUE : T_FALSE);
    st.longs = table;
    st.long_count = 1U;
    for (i = 0U; (i < 5U) && (rc != T_OPT_DONE); ++i) {
        t_u32 before = st.index;
        t_u32 off = st.offset;

        rc = t_opt_next(&st, &opt);
        t_assert((rc != T_OPT_ARG) ? T_TRUE : T_FALSE);
        t_assert(((st.index >= before) && (st.index <= n + 1U)) ? T_TRUE : T_FALSE);
        if (rc != T_OPT_DONE) {
            t_assert(((st.index > before) || ((off != 0U) &&
                      ((st.offset == 0U) || (st.offset > off)))) ? T_TRUE : T_FALSE);
            if (off == 0U) {
                ++used;
            }
            if ((rc == T_OPT_OK) && (opt.key == (t_u8)'o') &&
                (opt.value.ptr != NULL) && (before + ((off == 0U) ? 1U : 0U) < st.index)) {
                ++used;
            }
        } else if ((st.word.ptr != NULL) && (st.word.len == 2U) &&
                   (st.word.ptr[0] == (t_u8)'-') && (st.word.ptr[1] == (t_u8)'-')) {
            ++used;
        }
    }
    t_assert((rc == T_OPT_DONE) ? T_TRUE : T_FALSE);
    for (i = 0U; i < 3U; ++i) {
        t_bytes_t v;
        rc = t_opt_operand(&st, &v);
        if (rc == T_OPT_OK) {
            t_assert((used < n) ? T_TRUE : T_FALSE);
            t_assert((v.ptr == (const t_u8 *)args[used + 1U]) ? T_TRUE : T_FALSE);
            ++used;
        }
    }
    t_assert(((rc == T_OPT_DONE) && (used == n) && (st.index == n + 1U)) ? T_TRUE : T_FALSE);
    return 0;
}

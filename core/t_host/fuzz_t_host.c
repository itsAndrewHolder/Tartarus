/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_host.h"

/* Compare argv views with the first generated terminator. */
t_u32 t_host_fuzz_model(t_u32 seed, t_u32 steps);

t_u32 t_host_fuzz_model(t_u32 seed, t_u32 steps)
{
    char text[33];
    char *args[1];
    t_host_t h;
    t_u32 i;

    args[0] = text;
    t_assert((t_host_init(&h, 1, args) == T_HOST_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < steps; ++i) {
        t_u32 j;
        t_u32 n = seed & 31U;
        t_bytes_t v;

        for (j = 0U; j < n; ++j) {
            text[j] = 'x';
        }
        text[n] = '\0';
        if ((t_host_arg(&h, 0U, &v) != T_HOST_OK) || (v.len != n)) {
            return 1U;
        }
        seed = (seed >> 1U) ^ (((seed & 1U) != 0U) ? (t_u32)0x80200003UL : 0U);
    }
    return 0U;
}

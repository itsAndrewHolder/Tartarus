/* Host driver for TestArenaChain (CP 7.3): reads "n s0 s1 s2 [pre]" lines,
 * builds a chain of three chunks of sizes s0..s2 (each at most 256), makes
 * an optional first allocation of pre bytes (alignment 1), then requests n
 * bytes and prints "status out_is_null used_before used_after cur_before
 * cur_after". */
#include <stdio.h>
#include <stdlib.h>
#include "t_arena.h"

void t_assert(t_bool ok) { if (!ok) { puts("t_assert failed"); exit(3); } }

static t_u8 c0[256];
static t_u8 c1[256];
static t_u8 c2[256];

int main(void)
{
    unsigned long n, s0, s1, s2, pre;
    t_arena_chunk_t table[3];
    t_arena_t a;
    t_u8 *out;
    t_u32 ub, cb;
    int st;

    while (scanf("%lu %lu %lu %lu %lu", &n, &s0, &s1, &s2, &pre) == 5) {
        if (s0 > 256UL || s1 > 256UL || s2 > 256UL) {
            puts("bad size");
            return 2;
        }
        if (t_arena_init_chain(&a, table, 3U) != T_ARENA_OK
            || t_arena_add_chunk(&a, c0, (t_u32)s0) != T_ARENA_OK
            || t_arena_add_chunk(&a, c1, (t_u32)s1) != T_ARENA_OK
            || t_arena_add_chunk(&a, c2, (t_u32)s2) != T_ARENA_OK) {
            puts("setup failed");
            return 2;
        }
        if (pre != 0UL) {
            (void)t_arena_alloc_aligned(&a, (t_u32)pre, 1U, &out);
        }
        ub = t_arena_used(&a);
        cb = a.cur;
        out = c0;
        st = (int)t_arena_alloc(&a, (t_u32)n, &out);
        printf("%d %d %lu %lu %lu %lu\n", st, out == NULL ? 1 : 0,
               (unsigned long)ub, (unsigned long)t_arena_used(&a),
               (unsigned long)cb, (unsigned long)a.cur);
    }
    return 0;
}

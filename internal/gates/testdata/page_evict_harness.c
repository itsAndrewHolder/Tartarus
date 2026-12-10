/*
 * Host driver for TestPageEvictionDeterminism (CP 7.4): runs the eviction
 * simulation of core/t_page/fuzz_t_page.c (t_page_fuzz_evictions: 8 pages
 * over 4 frames, victims chosen by t_page_pick_victim) for each seed given
 * on the command line, twice in one process, and prints one line per seed:
 * "<seed> <count> <v0> <v1> ...". A second run that differs, or a victim
 * that differs from the harness's independent model (count 0xFFFFFFFF),
 * exits 1. The Go test compares the output across processes and lanes.
 */
#include <stdio.h>
#include <stdlib.h>
#include "t_page.h"

t_u32 t_page_fuzz_evictions(t_u32 seed, t_u32 steps, t_u32 *out, t_u32 cap);

void t_assert(t_bool ok)
{
    if (!ok) {
        abort();
    }
}

void t_hot_assert(t_bool ok)
{
    t_assert(ok);
}

void t_emit_u32(const char *tag, t_u32 val)
{
    (void)tag;
    (void)val;
}

enum { STEPS = 4000, CAP = 4000 };

static t_u32 first[CAP];
static t_u32 second[CAP];

int main(int argc, char **argv)
{
    int a;
    t_u32 i;

    for (a = 1; a < argc; ++a) {
        t_u32 seed = (t_u32)strtoul(argv[a], NULL, 10);
        t_u32 n1 = t_page_fuzz_evictions(seed, (t_u32)STEPS, first, (t_u32)CAP);
        t_u32 n2 = t_page_fuzz_evictions(seed, (t_u32)STEPS, second, (t_u32)CAP);

        if ((n1 == (t_u32)0xFFFFFFFFUL) || (n1 != n2) || (n1 > (t_u32)CAP)) {
            printf("seed %lu: counts %lu %lu\n", (unsigned long)seed, (unsigned long)n1, (unsigned long)n2);
            return 1;
        }
        printf("%lu %lu", (unsigned long)seed, (unsigned long)n1);
        for (i = 0U; i < n1; ++i) {
            if (first[i] != second[i]) {
                printf("\nseed %lu: eviction %lu differs\n", (unsigned long)seed, (unsigned long)i);
                return 1;
            }
            printf(" %lu", (unsigned long)first[i]);
        }
        printf("\n");
    }
    return 0;
}

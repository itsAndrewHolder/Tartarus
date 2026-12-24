/*
 * CP 9.13k: the counters of t_page pass 2^32 through public calls alone, no
 * reach into the space. "epoch" bumps the epoch 2^32 + 1 times: every bump
 * must be OK. "clock" makes 2^32 pins, then pins page 1 before page 0: page 1
 * must be the victim. The same source builds with the t_page of before the
 * card, whose epoch refuses and whose clock stands still at 2^32 - 1, so that
 * the lower index wins.
 */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
/* One translation unit with the code under test: 2^32 calls take seconds only when inlined. */
#include "t_page.c"
#include "t_rtmath.c"

void t_assert(t_bool cond)
{
    if (!cond) {
        printf("assert failed\n");
        exit(3);
    }
}

static t_page_entry_t table[2];
static t_page_space_t space;

static int epoch(void)
{
    t_u32 i = 0U;
    t_u32 refused = 0U;

    do {
        refused += (t_page_epoch_bump(&space) == T_PAGE_OK) ? 0U : 1U;
        i++;
    } while (i != 0U);
    refused += (t_page_epoch_bump(&space) == T_PAGE_OK) ? 0U : 1U;
    printf("refused %lu\n", (unsigned long)refused);
    return refused == 0U ? 0 : 1;
}

static int access_clock(void)
{
    t_u32 i = 0U;
    t_u32 f = 0U;
    t_u32 victim = 9U;
    t_u32 bad = 0U;

    do {
        bad += (t_page_pin(&space, i & 1U, T_FALSE, &f) == T_PAGE_OK) ? 0U : 1U;
        bad += (t_page_unpin(&space, i & 1U) == T_PAGE_OK) ? 0U : 1U;
        i++;
    } while (i != 0U);
    for (i = 0U; i < 2U; i++) {
        bad += (t_page_pin(&space, 1U - i, T_FALSE, &f) == T_PAGE_OK) ? 0U : 1U;
        bad += (t_page_unpin(&space, 1U - i) == T_PAGE_OK) ? 0U : 1U;
    }
    bad += (t_page_pick_victim(table, 2U, &victim) == T_PAGE_OK) ? 0U : 1U;
    printf("bad %lu\nvictim %lu\n", (unsigned long)bad, (unsigned long)victim);
    return (bad == 0U && victim == 1U) ? 0 : 1;
}

int main(int argc, char **argv)
{
    if (t_page_space_init(&space, 2U, table, 2U, &T_PAGE_OPS_NONE) != T_PAGE_OK || argc != 2) {
        printf("usage: page_wrap epoch|clock\n");
        return 2;
    }
    return strcmp(argv[1], "epoch") == 0 ? epoch() : access_clock();
}

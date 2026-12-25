/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_page.h"

/*
 * CBMC proof of the end of a page space (CP 9.13m): t_page_secret_init,
 * t_page_release and t_page_pages. A secret space of FRAMES pages is bound to
 * the first words (0 to WORDS_MAX) of a store with any contents. Too few
 * words, a backend that can spill, and a missing argument are refused, and
 * the space keeps what it was. While a page is pinned, release is NO_VICTIM
 * and the pages, the pin and the data stay. Afterwards it wipes exactly the
 * bound words and leaves a space without pages: neither a pin nor a second
 * release takes it. A plain space ends in the same way.
 */

/* Pages (and frames) of the secret space, the most bound words, the store. */
enum { FRAMES = 2, WORDS_MAX = 5, STORE_WORDS = 6 };

static t_page_entry_t table[FRAMES];
static t_u32 data[STORE_WORDS];

/* A transfer of a backend that could spill; a secret space must not take it. */
static t_page_status_t transfer(t_u32 page, t_u32 frame)
{
    return (page == frame) ? T_PAGE_OK : T_PAGE_BACKEND_FAULT;
}

/* Every word of the store still has its first value. */
static void check_kept(const t_u32 *kept)
{
    t_u32 i;

    for (i = 0U; i < (t_u32)STORE_WORDS; ++i) {
        t_assert((data[i] == kept[i]) ? T_TRUE : T_FALSE);
    }
}

/* sp is at its end: it has no pages, and neither pin nor release takes it. */
static void check_ended(t_page_space_t *sp)
{
    t_u32 frame = 99U;

    t_assert((t_page_pages(sp) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_page_pin(sp, 0U, T_FALSE, &frame) == T_PAGE_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((frame == 99U) ? T_TRUE : T_FALSE);
    t_assert((t_page_release(sp) == T_PAGE_ERR_ARG) ? T_TRUE : T_FALSE);
}

/* sp is still a fresh plain space of one page over table, bound to no data. */
static void check_plain(const t_page_space_t *sp)
{
    t_page_count_t epoch = t_page_epoch(sp);

    t_assert((t_page_pages(sp) == 1U) ? T_TRUE : T_FALSE);
    t_assert(((sp->table == table) && (sp->ops == &T_PAGE_OPS_NONE)) ? T_TRUE : T_FALSE);
    t_assert(((sp->n_frames == 1U) && (sp->n_used == 0U)) ? T_TRUE : T_FALSE);
    t_assert(((sp->flags == 0U) && (sp->secret == NULL) && (sp->words == 0U)) ? T_TRUE
                                                                              : T_FALSE);
    t_assert(((epoch.hi == 0U) && (epoch.lo == 0U)) ? T_TRUE : T_FALSE);
}

/* The refusals of t_page_secret_init leave sp, a space of one page, alone. */
static void prove_refusals(t_page_space_t *sp)
{
    static const t_page_ops_t spills = { &transfer, &transfer };
    const t_page_ops_t *none = &T_PAGE_OPS_NONE;
    const t_u32 n = (t_u32)FRAMES;

    t_assert((t_page_secret_init(sp, n, table, &spills, data, n) == T_PAGE_SECRET_NO_SPILL)
                 ? T_TRUE : T_FALSE);
    t_assert((t_page_secret_init(sp, n, table, NULL, data, n) == T_PAGE_ERR_ARG) ? T_TRUE
                                                                                 : T_FALSE);
    t_assert((t_page_secret_init(sp, n, table, none, NULL, n) == T_PAGE_ERR_ARG) ? T_TRUE
                                                                                 : T_FALSE);
    t_assert((t_page_secret_init(sp, n, NULL, none, data, n) == T_PAGE_ERR_ARG) ? T_TRUE
                                                                                : T_FALSE);
    t_assert((t_page_secret_init(NULL, n, table, none, data, n) == T_PAGE_ERR_ARG) ? T_TRUE
                                                                                   : T_FALSE);
    t_assert((t_page_secret_init(sp, 0U, table, none, data, n) == T_PAGE_ERR_ARG) ? T_TRUE
                                                                                  : T_FALSE);
    check_plain(sp);
}

/* A secret space of FRAMES pages over the first words of data, to its end. */
static void prove_secret(t_page_space_t *sp, t_u32 words)
{
    t_u32 kept[STORE_WORDS];
    t_u32 page = t_nondet_u32() & 1U;
    t_u32 frame = 99U;
    t_u32 i;

    for (i = 0U; i < (t_u32)STORE_WORDS; ++i) {
        kept[i] = data[i];
    }
    t_assert((t_page_pages(sp) == (t_u32)FRAMES) ? T_TRUE : T_FALSE);
    t_assert((t_page_pin(sp, page, T_TRUE, &frame) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_page_release(sp) == T_PAGE_NO_VICTIM) ? T_TRUE : T_FALSE);
    t_assert((t_page_pages(sp) == (t_u32)FRAMES) ? T_TRUE : T_FALSE);
    t_assert((table[page].pins == 1U) ? T_TRUE : T_FALSE);
    check_kept(kept);
    t_assert((t_page_unpin(sp, page) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_page_release(sp) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)STORE_WORDS; ++i) {
        t_u32 want = (i < words) ? 0U : kept[i];

        t_assert((data[i] == want) ? T_TRUE : T_FALSE);
    }
    check_ended(sp);
}

/* A plain space: the same end, with nothing to wipe. */
static void prove_plain(t_page_space_t *sp)
{
    t_u32 frame = 99U;

    t_assert((t_page_space_init(sp, (t_u32)FRAMES, table, (t_u32)FRAMES, &T_PAGE_OPS_NONE)
              == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_page_pages(sp) == (t_u32)FRAMES) ? T_TRUE : T_FALSE);
    t_assert((t_page_pin(sp, 1U, T_FALSE, &frame) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_page_release(sp) == T_PAGE_NO_VICTIM) ? T_TRUE : T_FALSE);
    t_assert((t_page_unpin(sp, 1U) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_page_release(sp) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    check_ended(sp);
}

int main(void)
{
    t_page_space_t sp;
    t_u32 words = t_nondet_u32() & 7U;
    t_u32 i;
    t_page_status_t st;

    if (words > (t_u32)WORDS_MAX) {
        words = (t_u32)WORDS_MAX;
    }
    for (i = 0U; i < (t_u32)STORE_WORDS; ++i) {
        data[i] = t_nondet_u32();
    }
    t_assert((t_page_pages(NULL) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_page_release(NULL) == T_PAGE_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_page_space_init(&sp, 1U, table, 1U, &T_PAGE_OPS_NONE) == T_PAGE_OK) ? T_TRUE
                                                                                    : T_FALSE);
    prove_refusals(&sp);
    st = t_page_secret_init(&sp, (t_u32)FRAMES, table, &T_PAGE_OPS_NONE, data, words);
    if (words < (t_u32)FRAMES) {
        t_assert((st == T_PAGE_ERR_ARG) ? T_TRUE : T_FALSE);
        check_plain(&sp);
    } else {
        t_assert((st == T_PAGE_OK) ? T_TRUE : T_FALSE);
        prove_secret(&sp, words);
    }
    prove_plain(&sp);
    return 0;
}

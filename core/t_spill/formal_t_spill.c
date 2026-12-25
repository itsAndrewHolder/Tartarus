/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_spill.h"

/*
 * CBMC proof of the page store, against every t_os backend. A bad geometry is
 * refused. Any word is stored low byte first in exactly four bytes and loaded
 * back (CP 9.13m). A store of three pages opens or reports IO, as the model of
 * the OS decides; it refuses a transfer past a page or past the last page and
 * reads zeros where nothing was written. Close answers OK or IO and drops the
 * handle, and then no call takes the store any more (CP 9.13m). A store that
 * was written is in formal_t_spill_write.c.
 */

/* Geometry of the store. */
enum { PAGE_BYTES = 2, PAGES = 3 };

/* What a buffer holds before a read, and around an encoded word. */
enum { UNWRITTEN = 0x5A };

static t_bytes_t view_of(const t_u8 *p, t_u32 n)
{
    t_bytes_t v;

    v.ptr = p;
    v.len = n;
    return v;
}

static t_bytes_mut_t room_of(t_u8 *p, t_u32 n)
{
    t_bytes_mut_t r;

    r.ptr = p;
    r.len = n;
    return r;
}

/* Any word, low byte first between two bytes that must not change. */
static void prove_words(void)
{
    t_u32 value = t_nondet_u32();
    t_u8 wire[6];
    t_u32 rest = value;
    t_u32 i;

    for (i = 0U; i < 6U; ++i) {
        wire[i] = (t_u8)UNWRITTEN;
    }
    t_spill_encode_u32(&wire[1], value);
    for (i = 1U; i < 5U; ++i) {
        t_assert((wire[i] == (t_u8)(rest & 0xFFU)) ? T_TRUE : T_FALSE);
        rest = rest >> 8U;
    }
    t_assert((wire[0] == (t_u8)UNWRITTEN) ? T_TRUE : T_FALSE);
    t_assert((wire[5] == (t_u8)UNWRITTEN) ? T_TRUE : T_FALSE);
    t_assert((t_spill_decode_u32(&wire[1]) == value) ? T_TRUE : T_FALSE);
}

/* A geometry without bytes, without pages or past a signed seek, and a page
 * that is short. */
static void prove_geometry(void)
{
    t_spill_t s;
    t_u8 data[PAGE_BYTES] = { 0U, 0U };
    t_u32 width = t_nondet_u32();

    if ((width == 0U) || (width > (t_u32)0x3FFFFFFFUL)) {
        t_assert((t_spill_open(&s, width, 2U) == T_SPILL_ARG) ? T_TRUE : T_FALSE);
    }
    t_assert((t_spill_open(&s, width, 0U) == T_SPILL_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_spill_open(NULL, 1U, 1U) == T_SPILL_ARG) ? T_TRUE : T_FALSE);
    /* The width is checked first: no handle is needed to refuse two bytes. */
    s.width = 1U;
    s.pages = 1U;
    t_assert((t_spill_write_bytes(&s, 0U, view_of(data, 2U)) == T_SPILL_ARG) ? T_TRUE
                                                                            : T_FALSE);
    t_assert((t_spill_read_bytes(&s, 0U, room_of(data, 2U)) == T_SPILL_ARG) ? T_TRUE
                                                                            : T_FALSE);
}

/* An open store that nobody wrote: what it refuses, and zeros on any page. */
static void prove_unwritten(t_spill_t *s)
{
    t_u8 data[PAGE_BYTES + 1] = { (t_u8)UNWRITTEN, (t_u8)UNWRITTEN, (t_u8)UNWRITTEN };
    const t_u32 page = t_nondet_u32();

    t_assert((t_spill_write_bytes(s, 0U, view_of(data, (t_u32)PAGE_BYTES + 1U)) == T_SPILL_ARG)
                 ? T_TRUE : T_FALSE);
    t_assert((t_spill_write_bytes(s, 0U, view_of(data, 0U)) == T_SPILL_ARG) ? T_TRUE
                                                                           : T_FALSE);
    if (page < (t_u32)PAGES) {
        t_assert((t_spill_read_bytes(s, page, room_of(data, (t_u32)PAGE_BYTES)) == T_SPILL_OK)
                     ? T_TRUE : T_FALSE);
        t_assert(((data[0] == 0U) && (data[1] == 0U)) ? T_TRUE : T_FALSE);
    } else {
        t_assert((t_spill_read_bytes(s, page, room_of(data, (t_u32)PAGE_BYTES)) == T_SPILL_ARG)
                     ? T_TRUE : T_FALSE);
        t_assert((t_spill_write_bytes(s, page, view_of(data, 1U)) == T_SPILL_ARG) ? T_TRUE
                                                                                  : T_FALSE);
        t_assert((data[0] == (t_u8)UNWRITTEN) ? T_TRUE : T_FALSE);
    }
    t_assert((data[PAGE_BYTES] == (t_u8)UNWRITTEN) ? T_TRUE : T_FALSE);
}

/* s is open and nothing was written. Stored again as constants, the same
 * values let the prover follow each call step by step. */
static void settle(t_spill_t *s)
{
    t_assert(((s->width == (t_u32)PAGE_BYTES) && (s->pages == (t_u32)PAGES)) ? T_TRUE : T_FALSE);
    t_assert((s->end == 0U) ? T_TRUE : T_FALSE);
    s->width = (t_u32)PAGE_BYTES;
    s->pages = (t_u32)PAGES;
    s->end = 0U;
}

/* s is not open: it takes no call but a new open. */
static void check_closed(t_spill_t *s)
{
    t_u8 data[1] = { (t_u8)UNWRITTEN };

    t_assert((t_spill_close(s) == T_SPILL_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_spill_write_bytes(s, 0U, view_of(data, 1U)) == T_SPILL_ARG) ? T_TRUE
                                                                           : T_FALSE);
    t_assert((t_spill_read_bytes(s, 0U, room_of(data, 1U)) == T_SPILL_ARG) ? T_TRUE
                                                                          : T_FALSE);
    t_assert((data[0] == (t_u8)UNWRITTEN) ? T_TRUE : T_FALSE);
}

int main(void)
{
    t_spill_t s;
    t_spill_status_t st;

    prove_words();
    prove_geometry();
    t_assert((t_spill_close(NULL) == T_SPILL_ARG) ? T_TRUE : T_FALSE);
    st = t_spill_open(&s, (t_u32)PAGE_BYTES, (t_u32)PAGES);
    t_assert(((st == T_SPILL_OK) || (st == T_SPILL_IO)) ? T_TRUE : T_FALSE);
    if (st == T_SPILL_OK) {
        settle(&s);
        prove_unwritten(&s);
        settle(&s);
        st = t_spill_close(&s);
        t_assert(((st == T_SPILL_OK) || (st == T_SPILL_IO)) ? T_TRUE : T_FALSE);
        t_assert((t_os_open_count(&s.os) == 0U) ? T_TRUE : T_FALSE);
    }
    check_closed(&s);
    return 0;
}

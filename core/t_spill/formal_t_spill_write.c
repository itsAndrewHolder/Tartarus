/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_spill.h"

/*
 * CBMC proof of a page store that is written, on the backends with files (CP
 * 9.13m); the others refuse the open. The store has two pages of two bytes,
 * and the model of the OS may refuse each call and may take nothing of a
 * transfer, any number of times. A write of the first byte of page 1 is OK
 * exactly when that byte is counted as written. Then a read of the whole page
 * is OK or IO, and OK gives a zero for the byte that nobody wrote; after a
 * write that was refused both bytes read as zero. Close answers OK or IO and
 * drops the handle whatever the OS says. The model keeps no file contents:
 * that a read gives back what was written, that a transfer which was cut goes
 * on where it stopped, and that close writes zeros, is not shown here.
 */

/* T_TRUE when st is one of the two answers of a call that asks the OS. */
static t_bool ok_or_io(t_spill_status_t st)
{
    return ((st == T_SPILL_OK) || (st == T_SPILL_IO)) ? T_TRUE : T_FALSE;
}

/*
 * The fields of the open store s are the ones given. Stored again as
 * constants, the same values let the prover follow each call step by step.
 */
static void settle(t_spill_t *s, t_u32 end)
{
    t_assert(((s->width == 2U) && (s->pages == 2U) && (s->end == end)) ? T_TRUE : T_FALSE);
    s->width = 2U;
    s->pages = 2U;
    s->end = end;
}

int main(void)
{
    t_spill_t s;
    t_u8 page[2];
    t_bytes_t src;
    t_bytes_mut_t dst;

    page[0] = t_nondet_u8();
    page[1] = 0x5AU;
    src.ptr = page;
    src.len = 1U;
    dst.ptr = page;
    dst.len = 2U;
    if (t_spill_open(&s, 2U, 2U) == T_SPILL_OK) {
        t_spill_status_t st;

        settle(&s, 0U);
        st = t_spill_write_bytes(&s, 1U, src);
        t_assert(ok_or_io(st));
        if (st == T_SPILL_OK) {
            settle(&s, 3U);
            st = t_spill_read_bytes(&s, 1U, dst);
            t_assert(ok_or_io(st));
            t_assert(((st != T_SPILL_OK) || (page[1] == 0U)) ? T_TRUE : T_FALSE);
            t_assert(ok_or_io(t_spill_close(&s)));
        } else {
            settle(&s, 0U);
            t_assert((t_spill_read_bytes(&s, 1U, dst) == T_SPILL_OK) ? T_TRUE : T_FALSE);
            t_assert(((page[0] == 0U) && (page[1] == 0U)) ? T_TRUE : T_FALSE);
            t_assert(ok_or_io(t_spill_close(&s)));
        }
        t_assert((t_os_open_count(&s.os) == 0U) ? T_TRUE : T_FALSE);
        t_assert((t_spill_close(&s) == T_SPILL_ARG) ? T_TRUE : T_FALSE);
    }
    return 0;
}

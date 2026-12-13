/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_sb.h"

/*
 * The sticky overflow fixture (CP 7.11): an 8-char fixed buffer, append 5
 * then 5 chars: the second append is T_SB_OVERFLOW and writes nothing;
 * one more char is refused with the same status and the length stays 5.
 * Chars past the buffer (a guard in the same array) never change. Every
 * checked value is traced. A program of its own, not in the manifest's
 * tests (they link into one program): TestFmtOverflowSticky builds and
 * runs it on the host lanes and reads the trace, and test_t_sb.c repeats
 * the scenario so every lane of tartarus check runs it.
 */

/* Buffer size and guard chars after it. */
enum { BUF = 8, GUARD = 4 };

/* Trace a value and require it to equal want. */
static void u32_is(const char *tag, t_u32 got, t_u32 want)
{
    t_emit_u32(tag, got);
    t_assert((got == want) ? T_TRUE : T_FALSE);
}

/* T_TRUE when got[0 .. n-1] equals want[0 .. n-1]. */
static t_bool chars_are(const char *got, const char *want, t_u32 n)
{
    t_bool same = T_TRUE;
    t_u32 k;

    for (k = 0U; k < n; ++k) {
        if (got[k] != want[k]) {
            same = T_FALSE;
        }
    }
    return same;
}

int main(void)
{
    char store[BUF + GUARD];
    t_sb_t sb;
    const char *ptr = NULL;
    t_u32 len = 0U;
    t_u32 k;

    for (k = 0U; k < (t_u32)(BUF + GUARD); ++k) {
        store[k] = 'G';
    }
    u32_is("init", (t_u32)t_sb_init_fixed(&sb, store, (t_u32)BUF), (t_u32)T_SB_OK);
    u32_is("first", (t_u32)t_sb_append_bytes(&sb, "hello", 5U), (t_u32)T_SB_OK);
    u32_is("len_first", t_sb_len(&sb), 5U);
    u32_is("second", (t_u32)t_sb_append_bytes(&sb, "world", 5U), (t_u32)T_SB_OVERFLOW);
    u32_is("status_second", (t_u32)t_sb_status(&sb), (t_u32)T_SB_OVERFLOW);
    u32_is("len_second", t_sb_len(&sb), 5U);
    u32_is("one_more", (t_u32)t_sb_append_char(&sb, '!'), (t_u32)T_SB_OVERFLOW);
    u32_is("status_sticky", (t_u32)t_sb_status(&sb), (t_u32)T_SB_OVERFLOW);
    u32_is("len_unchanged", t_sb_len(&sb), 5U);
    u32_is("view_refused", (t_u32)t_sb_view(&sb, &ptr, &len), (t_u32)T_SB_OVERFLOW);
    u32_is("content", (chars_are(store, "hello", 6U) == T_TRUE) ? 1U : 0U, 1U);
    u32_is("guard", (chars_are(&store[BUF], "GGGG", (t_u32)GUARD) == T_TRUE) ? 1U : 0U, 1U);
    return 0;
}

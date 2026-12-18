/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_sb.h"
#include "tartarus_bench.h"

/*
 * String builder throughput (CP 7.11). Each iteration builds the same
 * record line, "id=<u32 dec> delta=<i32 dec> mask=<8 hex digits>\n", into
 * a builder, checks the status once and clears it: "sb_fixed" over a
 * static char buffer, "sb_paged" over the 2-page reference space (one pin
 * per page touched). core/t_fmt's "fmt_digits" formats the same three
 * numbers alone, so the results separate formatting from storage. "bytes"
 * counts output chars.
 */

/* Chars of one line for the values the bench uses. */
enum { LINE_CHARS = 43 };

/* Append the line for iteration i; the values stay the same width. */
static void append_line(t_sb_t *sb, t_u32 i)
{
    t_u32 id = (t_u32)1000000000UL + (i & 0xFFFFU);
    t_i32 delta = -1000000 - (t_i32)(i & 0xFFU);

    (void)t_sb_append_str(sb, "id=");
    (void)t_sb_append_u32_dec(sb, id);
    (void)t_sb_append_str(sb, " delta=");
    (void)t_sb_append_i32_dec(sb, delta);
    (void)t_sb_append_str(sb, " mask=");
    (void)t_sb_append_u32_hex(sb, id ^ (t_u32)0xA5A5A5A5UL, 8U);
    (void)t_sb_append_char(sb, '\n');
}

static void bench_fixed(void *ctx, t_u32 count)
{
    static char buf[LINE_CHARS + 1];
    static t_sb_t sb;
    t_u32 i;

    (void)ctx;
    t_assert((t_sb_init_fixed(&sb, buf, (t_u32)LINE_CHARS + 1U) == T_SB_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < count; ++i) {
        append_line(&sb, i);
        t_assert((t_sb_status(&sb) == T_SB_OK) ? T_TRUE : T_FALSE);
        t_assert((t_sb_len(&sb) == (t_u32)LINE_CHARS) ? T_TRUE : T_FALSE);
        (void)t_sb_clear(&sb);
    }
}

static void bench_paged(void *ctx, t_u32 count)
{
    static t_sb_t sb;
    static t_page_space_t sp;
    static t_page_entry_t table[T_SB_PAGES];
    t_u32 n = (t_u32)T_SB_PAGES;
    t_u32 i;

    (void)ctx;
    t_assert((t_page_space_init(&sp, n, table, n, &T_PAGE_OPS_NONE) == T_PAGE_OK) ? T_TRUE
                                                                                  : T_FALSE);
    t_assert((t_sb_init_paged(&sb, &sp) == T_SB_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < count; ++i) {
        append_line(&sb, i);
        t_assert((t_sb_status(&sb) == T_SB_OK) ? T_TRUE : T_FALSE);
        t_assert((t_sb_len(&sb) == (t_u32)LINE_CHARS) ? T_TRUE : T_FALSE);
        (void)t_sb_clear(&sb);
    }
}

int main(void)
{
    enum { SAMPLE_COUNT = 21 };
    static t_u32 samples[SAMPLE_COUNT];
    const t_bench_config fixed_config = {
        &bench_fixed, (t_u32)5000UL, (t_u32)4U, (t_u32)(5000UL * (t_u32)LINE_CHARS)
    };
    const t_bench_config paged_config = {
        &bench_paged, (t_u32)5000UL, (t_u32)4U, (t_u32)(5000UL * (t_u32)LINE_CHARS)
    };
    t_bench_result result;
    t_i32 rc = 1;

    if (t_bench_run(&fixed_config, NULL, samples, (t_u32)SAMPLE_COUNT, &result) &&
        t_bench_emit("sb_fixed", &result)) {
        if (t_bench_run(&paged_config, NULL, samples, (t_u32)SAMPLE_COUNT, &result)) {
            rc = t_bench_emit("sb_paged", &result) ? 0 : 1;
        }
    }
    return rc;
}

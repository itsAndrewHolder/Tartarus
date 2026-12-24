/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_pcheck.h"

static t_bool is_alnum(t_u8 ch)
{
    return (((ch >= (t_u8)'a') && (ch <= (t_u8)'z')) || ((ch >= (t_u8)'A') && (ch <= (t_u8)'Z')) ||
            ((ch >= (t_u8)'0') && (ch <= (t_u8)'9'))) ? T_TRUE : T_FALSE;
}

int main(void)
{
    t_u8 buf[6];
    t_pcheck_finding_t findings[4];
    t_pcheck_summary_t summary;
    t_pcheck_stamp_t stamp;
    t_u32 i;
    t_u32 line;
    t_bool documents;
    t_i32 rc;

    for (i = (t_u32)0U; i < (t_u32)6U; ++i) {
        buf[i] = t_nondet_u8();
    }

    rc = t_pcheck_scan_file(buf, (t_u32)6U, T_FALSE, findings, (t_u32)4U, &summary);
    t_assert(rc == (t_i32)T_PCHECK_OK);
    t_assert(summary.finding_count <= (t_u32)4U);
    t_assert(summary.total_lines >= (t_u32)1U);

    (void)t_pcheck_check_pp_line(buf, (t_u32)6U);

    /* Any 6 bytes are too short for a stamp: the parser reports MISSING or
     * MALFORMED, never reads out of bounds, and leaves the spans empty. */
    rc = t_pcheck_parse_stamp(buf, (t_u32)6U, &stamp);
    t_assert((rc == (t_i32)T_PCHECK_STAMP_MISSING) || (rc == (t_i32)T_PCHECK_STAMP_MALFORMED));
    t_assert((stamp.version.length == (t_u32)0U) && (stamp.reason.length == (t_u32)0U));
    t_assert(t_pcheck_parse_stamp(NULL, (t_u32)1U, &stamp) == (t_i32)T_PCHECK_STAMP_ERR_ARG);

    /* Of all texts of 6 bytes, only a comment of one letter or digit and its
     * line end document a line, and only line 2. */
    line = t_nondet_u32();
    documents = ((line == (t_u32)2U) && (buf[0] == (t_u8)'/') && (buf[1] == (t_u8)'*') &&
                 (is_alnum(buf[2]) == T_TRUE) && (buf[3] == (t_u8)'*') &&
                 (buf[4] == (t_u8)'/') && (buf[5] == (t_u8)'\n')) ? T_TRUE : T_FALSE;
    t_assert(t_pcheck_has_doc_comment_above(buf, (t_u32)6U, line) == documents);

    t_assert(t_pcheck_scan_file(NULL, (t_u32)1U, T_FALSE, findings, (t_u32)4U,
        &summary) == (t_i32)T_PCHECK_ERR_ARG);
    return 0;
}

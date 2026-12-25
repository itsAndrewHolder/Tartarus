/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_pcheck.h"

static t_bool is_alnum(t_u8 ch)
{
    return (((ch >= (t_u8)'a') && (ch <= (t_u8)'z')) || ((ch >= (t_u8)'A') && (ch <= (t_u8)'Z')) ||
            ((ch >= (t_u8)'0') && (ch <= (t_u8)'9'))) ? T_TRUE : T_FALSE;
}

/* T_TRUE when the 6 bytes of buf are an undef directive without a name. */
static t_bool is_undef(const t_u8 *buf)
{
    static const char word[] = "#undef";
    t_bool same = T_TRUE;
    t_u32 i;

    for (i = (t_u32)0U; i < (t_u32)6U; ++i) {
        if (buf[i] != (t_u8)word[i]) {
            same = T_FALSE;
        }
    }
    return same;
}

/* One finding at the start of line 1, without a value. */
static void check_finding(const t_pcheck_finding_t *finding, t_pcheck_kind_t kind)
{
    t_assert(finding->kind == (t_u32)kind);
    t_assert((finding->line == (t_u32)1U) && (finding->column == (t_u32)1U) &&
             (finding->value == (t_u32)0U));
}

int main(void)
{
    const t_bool header = t_nondet_bool();
    t_u8 buf[6];
    t_pcheck_finding_t findings[4];
    t_pcheck_summary_t summary;
    t_pcheck_stamp_t stamp;
    t_u32 i;
    t_u32 line;
    t_u32 lines = (t_u32)1U;
    t_u32 undefs;
    t_bool documents;
    t_i32 rc;

    for (i = (t_u32)0U; i < (t_u32)6U; ++i) {
        buf[i] = t_nondet_u8();
        if (buf[i] == (t_u8)'\n') {
            lines = lines + (t_u32)1U;
        }
    }
    undefs = (is_undef(buf) == T_TRUE) ? (t_u32)1U : (t_u32)0U;

    rc = t_pcheck_scan_file(buf, (t_u32)6U, header, findings, (t_u32)4U, &summary);
    t_assert(rc == (t_i32)T_PCHECK_OK);
    /* The stamp is missing, an undef is the one forbidden directive that
     * fits, and a header has no whole guard; in this order (CP 9.13m). */
    t_assert(summary.finding_count ==
             ((t_u32)1U + undefs + ((header == T_TRUE) ? (t_u32)1U : (t_u32)0U)));
    check_finding(&findings[0], T_PCHECK_KIND_PROVENANCE_STAMP);
    if (undefs == (t_u32)1U) {
        check_finding(&findings[1], T_PCHECK_KIND_UNDEF);
    }
    if (header == T_TRUE) {
        check_finding(&findings[(t_u32)1U + undefs], T_PCHECK_KIND_HEADER_GUARD);
    }
    t_assert((summary.dropped_findings == (t_u32)0U) && (summary.total_lines == lines));
    t_assert(summary.has_provenance_stamp == T_FALSE);

    t_assert(t_pcheck_check_pp_line(buf, (t_u32)6U) ==
             ((undefs == (t_u32)1U) ? (t_u32)T_PCHECK_KIND_UNDEF : (t_u32)T_PCHECK_KIND_NONE));

    /* Any 6 bytes are too short for the opening of a stamp: the parser reports
     * MISSING, never reads out of bounds, and leaves the spans empty. */
    rc = t_pcheck_parse_stamp(buf, (t_u32)6U, &stamp);
    t_assert(rc == (t_i32)T_PCHECK_STAMP_MISSING);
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

/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_pcheck.h"

int main(void)
{
    t_u8 buf[6];
    t_pcheck_finding_t findings[4];
    t_pcheck_summary_t summary;
    t_pcheck_stamp_t stamp;
    t_u32 i;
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

    t_assert(t_pcheck_scan_file(NULL, (t_u32)1U, T_FALSE, findings, (t_u32)4U,
        &summary) == (t_i32)T_PCHECK_ERR_ARG);
    return 0;
}

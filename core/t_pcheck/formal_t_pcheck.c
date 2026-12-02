/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_pcheck.h"

int main(void)
{
    t_u8 buf[6];
    t_pcheck_finding_t findings[4];
    t_pcheck_summary_t summary;
    t_u32 i;
    t_i32 rc;

    for (i = (t_u32)0U; i < (t_u32)6U; ++i) {
        buf[i] = t_nondet_u8();
    }

    rc = t_pcheck_scan_file(buf, (t_u32)6U, T_FALSE, findings, (t_u32)4U, &summary);
    T_ASSERT(rc == (t_i32)T_PCHECK_OK);
    T_ASSERT(summary.finding_count <= (t_u32)4U);
    T_ASSERT(summary.total_lines >= (t_u32)1U);

    (void)t_pcheck_check_pp_line(buf, (t_u32)6U);

    T_ASSERT(t_pcheck_scan_file(NULL, (t_u32)1U, T_FALSE, findings, (t_u32)4U,
        &summary) == (t_i32)T_PCHECK_ERR_ARG);
    return 0;
}

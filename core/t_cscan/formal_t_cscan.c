/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_cscan.h"

int main(void)
{
    t_u8 buf[5];
    t_cscan_result_t res;
    t_bool is_cpp;
    t_bool ok;
    t_u32 flags;
    t_u32 lines;
    t_u32 finc;
    t_u32 triage_class;

    /* Proof 1: arbitrary 5-byte source stream scans safely without OOB, UB, or hang. */
    buf[0] = t_nondet_u8();
    buf[1] = t_nondet_u8();
    buf[2] = t_nondet_u8();
    buf[3] = t_nondet_u8();
    buf[4] = t_nondet_u8();
    is_cpp = ((t_nondet_u8() & 1U) != 0U) ? T_TRUE : T_FALSE;
    ok = t_cscan_buffer(buf, 5U, is_cpp, &res);
    t_assert(ok == T_TRUE);
    t_assert(res.triage_class <= T_CSCAN_TRIAGE_QUARANTINE);
    t_assert(res.logical_lines <= 5UL);
    if (is_cpp == T_TRUE) {
        t_assert(res.triage_class == T_CSCAN_TRIAGE_QUARANTINE);
        t_assert(res.has_foreign_dep == T_TRUE);
    }

    /* Proof 2: symbolic lattice invariants for t_cscan_classify_flags. */
    flags = t_nondet_u32();
    lines = t_nondet_u32();
    finc = t_nondet_u32();
    triage_class = t_cscan_classify_flags(flags, lines, finc, is_cpp);
    t_assert(triage_class <= T_CSCAN_TRIAGE_QUARANTINE);
    if ((flags == 0UL) && (finc == 0UL) && (is_cpp == T_FALSE)) {
        t_assert(triage_class == T_CSCAN_TRIAGE_CORE);
    }
    if ((flags & T_CSCAN_FEAT_MASK_CPP) != 0UL) {
        t_assert(triage_class == T_CSCAN_TRIAGE_QUARANTINE);
    }
    return 0;
}

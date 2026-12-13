/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */
/*
 * CP 7.13b fixture: the test program every lane runs. It checks t_tp_add
 * and exits 0. It never calls t_tp_status: only test_tp_halt.c does, so
 * L4-coverage reaches 100% of functions only by counting both programs.
 */
#include "tp.h"

int main(void)
{
    t_u32 s = t_tp_add(2U, 3U);
    t_u32 w = t_tp_add(0xFFFFFFFFU, 1U);

    t_emit_u32("t_tp_add_2_3", s);
    t_emit_u32("t_tp_add_wrap", w);
    if ((s != 5U) || (w != 0U)) {
        return 1;
    }
    return 0;
}

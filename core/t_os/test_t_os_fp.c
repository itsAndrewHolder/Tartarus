/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_os.h"
#include "t_f64.h"
#include "t_os_sys.h"

/*
 * The directed-rounding trace of core/t_os (CP 7.16). A test program of
 * its own, run on every posix lane only (source_when os_backend=posix):
 * uart and none have no FP environment, and L4-diff-exec compares every
 * lane that runs a program line for line. In each mode, nearest, down, up
 * and toward zero, it prints the bits of 1/3, -1/3 and 2/3 (t_f64_div, the
 * bare divide on these binary64 lanes) through t_emit_f64_bits, so the
 * lanes agree on every directed result; then the mode it found is
 * restored and the flags it raised are cleared. A
 * failed set or get, or a mode left changed, fails the program.
 */

/* Run-time operands: no quotient is folded at build time. */
static volatile double g_num[3] = {1.0, -1.0, 2.0};
static volatile double g_den = 3.0;

int main(void)
{
    static const t_os_fp_round_t modes[4] = {
        T_OS_FP_NEAREST, T_OS_FP_DOWN, T_OS_FP_UP, T_OS_FP_ZERO
    };
    static const char *const tags[4][3] = {
        {"os_fp_nearest_1_3", "os_fp_nearest_m1_3", "os_fp_nearest_2_3"},
        {"os_fp_down_1_3", "os_fp_down_m1_3", "os_fp_down_2_3"},
        {"os_fp_up_1_3", "os_fp_up_m1_3", "os_fp_up_2_3"},
        {"os_fp_zero_1_3", "os_fp_zero_m1_3", "os_fp_zero_2_3"}
    };
    t_os_fp_round_t got = T_OS_FP_ZERO;
    t_os_fp_round_t start = T_OS_FP_ZERO;
    t_u32 fails = 0U;
    t_u32 m;
    t_u32 i;
    t_u32 env;

    if (t_os_fp_round_get(&start) != T_OS_OK) {
        ++fails;
    }
    for (m = 0U; m < 4U; ++m) {
        if (t_os_fp_round_set(modes[m]) != T_OS_OK) {
            ++fails;
        }
        if ((t_os_fp_round_get(&got) != T_OS_OK) || (got != modes[m])) {
            ++fails;
        }
        /* The raw register holds the table's field for the mode. */
        env = t_os_sys_fp_get();
        if ((env & t_os_sys_fp_bits[T_OS_SYS_FP_ROUND_MASK]) !=
            t_os_sys_fp_bits[(t_u32)T_OS_SYS_FP_ROUND + m]) {
            ++fails;
        }
        for (i = 0U; i < 3U; ++i) {
            t_emit_f64_bits(tags[m][i], t_f64_div(g_num[i], g_den));
        }
    }
    if (t_os_fp_round_set(start) != T_OS_OK) {
        ++fails;
    }
    if ((t_os_fp_round_get(&got) != T_OS_OK) || (got != start)) {
        ++fails;
    }
    if (t_os_fp_flags_clear((t_u32)T_OS_FP_ALL) != T_OS_OK) {
        ++fails;
    }
    /* Writing back the word just read changes nothing. */
    env = t_os_sys_fp_get();
    t_os_sys_fp_set(env);
    if (t_os_sys_fp_get() != env) {
        ++fails;
    }
    t_emit_u32("os_fp_trace_fails", fails);
    t_assert((fails == 0U) ? T_TRUE : T_FALSE);
    return (fails == 0U) ? 0 : 1;
}

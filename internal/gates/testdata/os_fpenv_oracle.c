/* Hosted oracle only. The slice itself builds under strict C89; this fixture
 * is built -std=gnu99 with <fenv.h>, which Tier 0 never includes.
 *
 * CP 7.16 (t_os floating-point environment): link the generated x86_64 (or
 * i386) regops arch/linux/t_os_sys_fp_get|fp_set.<cpu>.S and check them and
 * their bit table t_os_sys_fp_bits against the C library's <fenv.h>:
 *   (a) round: after fesetround(m), the word's rounding field is the table's
 *       value for m; after t_os_sys_fp_set with that field, 1/3, -1/3 and
 *       2/3 (volatile operands, double through SSE) have the bits libc's
 *       mode gives, and on i386 the x87 (long double) results too;
 *   (b) flags: a double operation that raises f shows in the word as the
 *       table's bit for f (inexact may come with it), and clearing that bit
 *       with t_os_sys_fp_set clears it for fetestexcept; setting it raises
 *       it for fetestexcept;
 *   (c) flush-to-zero: with the table's bit set, DBL_MIN / 4 is 0, and
 *       without it a subnormal;
 *   (d) the environment is back to nearest with no flags at the end.
 * One line per check, then "T_DIFF:os_fpenv_mismatches=<n>"; exit 0 only
 * when n is 0. */
#define _GNU_SOURCE
#include <fenv.h>
#include <float.h>
#include <stdio.h>
#include <string.h>
#include "t_os_sys.h"

static int os_checks;
static int os_mismatches;

static void check(const char *what, int ok)
{
    ++os_checks;
    if (!ok) {
        ++os_mismatches;
    }
    printf("%s %s\n", ok ? "ok" : "MISMATCH", what);
}

static const int fe_mode[4] = {FE_TONEAREST, FE_DOWNWARD, FE_UPWARD, FE_TOWARDZERO};
static const char *const mode_name[4] = {"nearest", "down", "up", "zero"};
static const int fe_flag[5] = {FE_INEXACT, FE_UNDERFLOW, FE_OVERFLOW, FE_DIVBYZERO, FE_INVALID};
static const char *const flag_name[5] = {"inexact", "underflow", "overflow", "divzero", "invalid"};

static volatile double num[3] = {1.0, -1.0, 2.0};
static volatile double den = 3.0;
static volatile long double lnum[3] = {1.0L, -1.0L, 2.0L};
static volatile long double lden = 3.0L;

static volatile double one = 1.0;
static volatile double zero = 0.0;
static volatile double big = DBL_MAX;
static volatile double small = DBL_MIN;
static volatile double sink;

/* One double operation that raises flag f (T_OS_FP_INEXACT..T_OS_FP_INVALID order). */
static void raise_flag(int f)
{
    switch (f) {
    case 0: sink = one / den; break;
    case 1: sink = small * small; break;
    case 2: sink = big * big; break;
    case 3: sink = one / zero; break;
    default: sink = zero / zero; break;
    }
}

static void quotients(double *q, long double *lq)
{
    int i;
    for (i = 0; i < 3; ++i) {
        q[i] = num[i] / den;
        lq[i] = lnum[i] / lden;
    }
}

int main(void)
{
    const t_u32 mask = t_os_sys_fp_bits[T_OS_SYS_FP_ROUND_MASK];
    const int x87 = (sizeof(void *) == 4U);
    t_u32 flags_all = 0U;
    char what[160];
    int m;
    int f;

    for (f = 0; f < T_OS_SYS_FP_FLAG_COUNT; ++f) {
        flags_all |= t_os_sys_fp_bits[T_OS_SYS_FP_FLAG + f];
    }
    check("the rounding field mask covers every mode", mask != 0U);
    for (m = 0; m < T_OS_SYS_FP_ROUND_COUNT; ++m) {
        t_u32 field = t_os_sys_fp_bits[T_OS_SYS_FP_ROUND + m];
        double want[3], got[3];
        long double lwant[3], lgot[3];
        int i;

        /* (a) libc's mode as the word shows it. */
        check("fesetround", fesetround(fe_mode[m]) == 0);
        snprintf(what, sizeof what, "round %s: word field 0x%x, table 0x%x", mode_name[m],
                 (unsigned)(t_os_sys_fp_get() & mask), (unsigned)field);
        check(what, (t_os_sys_fp_get() & mask) == field && (field & ~mask) == 0U);
        quotients(want, lwant);
        /* (a) the regop's mode as libc's arithmetic sees it. */
        fesetround(FE_TONEAREST);
        t_os_sys_fp_set((t_os_sys_fp_get() & ~mask) | field);
        quotients(got, lgot);
        for (i = 0; i < 3; ++i) {
            snprintf(what, sizeof what, "round %s: %g/3 double bits as libc's", mode_name[m], num[i]);
            check(what, memcmp(&got[i], &want[i], sizeof got[i]) == 0);
            if (x87) {
                snprintf(what, sizeof what, "round %s: %g/3 x87 long double as libc's", mode_name[m], num[i]);
                check(what, lgot[i] == lwant[i]);
            }
        }
        if (x87) {
            snprintf(what, sizeof what, "round %s: fegetround (x87 control word) agrees", mode_name[m]);
            check(what, fegetround() == fe_mode[m]);
        }
        fesetround(FE_TONEAREST);
    }
    /* Directed results differ: 1/3 up is above 1/3 down. */
    {
        double up[3], down[3];
        long double l[3];
        t_os_sys_fp_set((t_os_sys_fp_get() & ~mask) | t_os_sys_fp_bits[T_OS_SYS_FP_ROUND + 2]);
        quotients(up, l);
        t_os_sys_fp_set((t_os_sys_fp_get() & ~mask) | t_os_sys_fp_bits[T_OS_SYS_FP_ROUND + 1]);
        quotients(down, l);
        t_os_sys_fp_set(t_os_sys_fp_get() & ~mask);
        check("1/3 up > 1/3 down", up[0] > down[0]);
        check("-1/3 up > -1/3 down", up[1] > down[1]);
    }
    for (f = 0; f < T_OS_SYS_FP_FLAG_COUNT; ++f) {
        t_u32 bit = t_os_sys_fp_bits[T_OS_SYS_FP_FLAG + f];
        t_u32 inexact = t_os_sys_fp_bits[T_OS_SYS_FP_FLAG];
        t_u32 w;

        /* (b) a double operation raises the flag (SSE on both CPUs; glibc's
         * feraiseexcept raises some flags in the x87 unit on x86_64, which
         * no double operation of the lanes uses), libc sees it, and the word
         * shows the table's bit; inexact may come with it. */
        t_os_sys_fp_set(t_os_sys_fp_get() & ~flags_all);
        feclearexcept(FE_ALL_EXCEPT);
        raise_flag(f);
        snprintf(what, sizeof what, "flag %s: libc sees the operation raise it", flag_name[f]);
        check(what, fetestexcept(fe_flag[f]) != 0);
        w = t_os_sys_fp_get();
        snprintf(what, sizeof what, "flag %s: word 0x%x has bit 0x%x", flag_name[f], (unsigned)w, (unsigned)bit);
        check(what, (w & bit) != 0U && (bit & mask) == 0U);
        snprintf(what, sizeof what, "flag %s: no unrelated flag", flag_name[f]);
        check(what, (w & flags_all & ~(bit | inexact)) == 0U);
        /* (b) the regop clears it, libc sees it cleared. */
        t_os_sys_fp_set(w & ~bit);
        snprintf(what, sizeof what, "flag %s: cleared through fp_set", flag_name[f]);
        check(what, fetestexcept(fe_flag[f]) == 0);
        /* (b) the regop sets it, libc sees it raised. */
        t_os_sys_fp_set(t_os_sys_fp_get() | bit);
        snprintf(what, sizeof what, "flag %s: set through fp_set", flag_name[f]);
        check(what, fetestexcept(fe_flag[f]) != 0);
        t_os_sys_fp_set(t_os_sys_fp_get() & ~flags_all);
        snprintf(what, sizeof what, "flag %s: all flags cleared", flag_name[f]);
        check(what, fetestexcept(FE_ALL_EXCEPT) == 0);
    }
    /* (c) flush-to-zero. */
    {
        t_u32 ftz = t_os_sys_fp_bits[T_OS_SYS_FP_FTZ];
        volatile double tiny = DBL_MIN;
        volatile double r;

        check("the x86 table has flush-to-zero", ftz != 0U);
        t_os_sys_fp_set(t_os_sys_fp_get() | ftz);
        r = tiny / 4.0;
        check("ftz on: DBL_MIN / 4 is 0", r == 0.0);
        t_os_sys_fp_set(t_os_sys_fp_get() & ~ftz);
        r = tiny / 4.0;
        check("ftz off: DBL_MIN / 4 is subnormal", r > 0.0 && r < DBL_MIN);
        t_os_sys_fp_set(t_os_sys_fp_get() & ~flags_all);
    }
    /* (d) back to the start. */
    check("ends at nearest", (t_os_sys_fp_get() & mask) == t_os_sys_fp_bits[T_OS_SYS_FP_ROUND] &&
                                 fegetround() == FE_TONEAREST);
    check("ends with no flag", fetestexcept(FE_ALL_EXCEPT) == 0);
    printf("checks=%d\n", os_checks);
    printf("T_DIFF:os_fpenv_mismatches=%d\n", os_mismatches);
    return os_mismatches == 0 ? 0 : 1;
}

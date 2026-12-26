/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_os.h"

/*
 * CBMC proof of t_os_flag_take against a signal that lands at any point, inside
 * a take too (CP 9.14); formal_t_os.c sets the flag between two takes only.
 * t_model_signal stores 1 beside the first two takes: before, between and after
 * each of their reads and writes. The third comes after it. One set is reported
 * by exactly one take, whether that is the one it interrupts or the next, and
 * the flag is clear afterwards. A take that cleared the flag without having read
 * it as set would lose the set here. The model OS has the signal, so this is
 * asked on posix; the take is the same C on every backend.
 */

/* was_set is static, because the prover follows no pointer to an object that
 * ends its life beside a signal ("pointer handling for concurrency"). */
static t_u32 take_one(volatile t_u32 *flag)
{
    static t_bool was_set = T_FALSE;

    t_assert((t_os_flag_take(flag, &was_set) == T_OS_OK) ? T_TRUE : T_FALSE);
    return (was_set == T_TRUE) ? 1U : 0U;
}

int main(void)
{
    static volatile t_u32 flag = 0U;

    flag = 0U;
    if (t_os_backend() == T_OS_BACKEND_POSIX) {
        t_u32 reported;

        t_model_signal(&flag);
        reported = take_one(&flag);
        reported = reported + take_one(&flag);
        t_model_signal_came();
        reported = reported + take_one(&flag);
        t_assert((reported == 1U) ? T_TRUE : T_FALSE);
    }
    t_assert((take_one(&flag) == 0U) ? T_TRUE : T_FALSE);
    return 0;
}

/* @tartarus-file version=0.3.0 schema=1 env=hosted mem=no_alloc */
#include "lockorder_ok_steps.h"

t_mutex_t m1 = { 0 };
t_mutex_t m2 = { 0 };

t_i32 lockorder_ok_step_a(t_i32 input)
{
    t_i32 result;

    t_assert((input >= 0) && (input < 100));
    t_mutex_lock(&m1);
    t_mutex_lock(&m2);
    result = input + 1;
    t_mutex_unlock(&m2);
    t_mutex_unlock(&m1);
    return result;
}

t_i32 lockorder_ok_run(void)
{
    t_i32 step;
    t_i32 result;

    if (t_mutex_init(&m1) != 0) {
        return -1;
    }
    if (t_mutex_init(&m2) != 0) {
        t_mutex_destroy(&m1);
        return -2;
    }

    step = lockorder_ok_step_a(0);
    result = lockorder_ok_step_b(step);
    t_assert(result == 2);

    t_mutex_destroy(&m2);
    t_mutex_destroy(&m1);
    return result;
}

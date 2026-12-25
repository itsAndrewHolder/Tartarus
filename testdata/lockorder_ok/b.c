/* @tartarus-file version=0.3.0 schema=1 env=hosted mem=no_alloc */
#include "lockorder_ok_steps.h"

t_i32 lockorder_ok_step_b(t_i32 input)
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

/* @tartarus-file version=0.3.0 schema=1 env=hosted mem=no_alloc */
#include "abba.h"

t_i32 abba_step_b(t_i32 input)
{
    t_i32 result;

    t_assert(input >= 0);
    t_mutex_lock(&m2);
    t_mutex_lock(&m1);
    result = input + 1;
    t_mutex_unlock(&m1);
    t_mutex_unlock(&m2);
    return result;
}

/* @tartarus-file version=0.3.0 schema=1 env=hosted mem=no_alloc */
#include "abba.h"

int main(void)
{
    t_i32 rc = abba_run();

    t_assert(rc == 2);
    if (rc != 2) {
        return 1;
    }
    if (t_mutex_init(&m1) != 0) {
        return 1;
    }
    if (t_mutex_init(&m2) != 0) {
        t_mutex_destroy(&m1);
        return 1;
    }
    rc = abba_step_a(0);
    rc = abba_step_b(rc);
    t_mutex_destroy(&m2);
    t_mutex_destroy(&m1);
    return rc == 2 ? 0 : 1;
}

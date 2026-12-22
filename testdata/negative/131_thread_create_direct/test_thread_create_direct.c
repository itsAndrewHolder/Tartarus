/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "thread_create_direct.h"

int main(void)
{
    t_i32 rc = thread_create_direct_run();

    t_assert((rc == 0) ? T_TRUE : T_FALSE);
    return (rc == 0) ? 0 : 1;
}

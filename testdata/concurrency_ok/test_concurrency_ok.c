/* @tartarus-file version=0.3.0 schema=1 env=hosted mem=no_alloc */
#include "concurrency_ok.h"

int main(void)
{
    t_i32 rc = concurrency_ok_run();

    t_assert(rc == 1);
    if (rc != 1) {
        return 1;
    }
    return 0;
}

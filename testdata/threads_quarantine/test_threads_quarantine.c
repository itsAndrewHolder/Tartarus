#include "threads_quarantine.h"

int main(void)
{
    t_i32 rc = threads_quarantine_run();

    t_assert((rc == 0) ? T_TRUE : T_FALSE);
    return (rc == 0) ? 0 : 1;
}

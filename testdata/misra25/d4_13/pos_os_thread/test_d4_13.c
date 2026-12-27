/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "d4_13.h"

static void *idle(void *context)
{
    return context;
}

int main(void)
{
    static const t_os_entry_t entry = { &idle };
    t_os_status_t st = t_threads_init(entry);

    t_assert((st == T_OS_OK) || (st == T_OS_UNSUPPORTED) || (st == T_OS_ERR_IO));
    return 0;
}

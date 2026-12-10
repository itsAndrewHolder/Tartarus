/* CP 7.12 fixture for TestOsHalt: t_os_halt(&os, 7) closes the open
 * temporary file and ends the program with status 7 at once; nothing
 * after it runs. */
#include "t_os.h"

static t_os_t g_os;

int main(void)
{
    t_os_fd_t fd = 0U;

    (void)t_os_init(&g_os);
    (void)t_os_temp_open(&g_os, &fd);
    t_emit_u32("before", 1U);
    (void)t_os_halt(&g_os, 7U);
    t_emit_u32("after", 1U);
    return 0;
}

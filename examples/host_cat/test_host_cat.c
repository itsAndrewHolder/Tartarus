/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "host_cat.h"

int main(void)
{
    static t_u8 bytes[4096];
    t_bytes_mut_t buf = { bytes, sizeof(bytes) };
    static char program[] = "host_cat";
    static char sink[] = "/dev/null";
    static char *args[] = { program, sink, NULL };
    t_u8 rc = host_cat_run(2, args, buf);

    t_assert((rc == 0U) ? T_TRUE : T_FALSE);
    if (t_os_backend() == T_OS_BACKEND_POSIX) {
        t_assert((host_cat_run(1, args, buf) == 1U) ? T_TRUE : T_FALSE);
        t_emit_u32("host_cat", 1U);
    }
    return rc;
}

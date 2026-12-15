/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "host_cat.h"

/* Model short transfers and all OS outcomes on a bounded instance. */
int main(void)
{
    static char name[] = "f";
    static char *args[] = { name, name, NULL };
    static t_u8 bytes[3];
    t_bytes_mut_t buf = { bytes, 2U };
    t_u8 rc;

    bytes[2] = 17U;
    rc = host_cat_run(2, args, buf);
    t_assert((bytes[2] == 17U) ? T_TRUE : T_FALSE);
    t_assert(((rc == 0U) || (rc == 2U) || (rc == 3U) || (rc == 4U)) ? T_TRUE : T_FALSE);
    return 0;
}

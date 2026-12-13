/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_host.h"

/* Each operation starts with an empty t_os table. The POSIX model chooses
 * open, transfer counts (including short and zero) and close outcomes.
 * The transfer sites assert valid live handles and mode. host_finish
 * checks the one occupied slot releases even on a failed close. */
int main(void)
{
    static const t_u8 file[] = "f";
    static t_u8 buf[4];
    t_bytes_t path = { file, 1U };
    t_bytes_t data;
    t_u32 n = 4U;
    t_u32 cap = t_nondet_u32() & 3U;
    t_host_status_t st;

    buf[cap] = 91U;
    st = t_host_read_file(path, buf, cap, &n);
    t_assert((buf[cap] == 91U) ? T_TRUE : T_FALSE);
    t_assert((n <= cap) ? T_TRUE : T_FALSE);
    t_assert(((st == T_HOST_OK) || (n == 0U)) ? T_TRUE : T_FALSE);
    data.ptr = buf;
    data.len = cap;
    st = t_host_write_file(path, data);
    t_assert(((st == T_HOST_OK) || (st == T_HOST_IO) ||
              (st == T_HOST_UNSUPPORTED)) ? T_TRUE : T_FALSE);
    return 0;
}

/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "host_cat.h"

t_u8 host_cat_run(t_i32 argc, char *const argv[], t_bytes_mut_t buf)
{
    static const t_u8 text[] = "T_DIFF:host_cat=1\n";
    t_bytes_t banner = { text, sizeof(text) - 1U };
    t_bytes_t path;
    t_bytes_t data;
    t_host_t h;
    t_host_status_t st = t_host_init(&h, argc, argv);

    if (t_os_backend() == T_OS_BACKEND_UART) {
        return t_host_exit_code(t_host_out(banner));
    }
    if ((st != T_HOST_OK) || (t_host_argc(&h) != 2U)) {
        return t_host_exit_code(T_HOST_ERR_ARGUMENT);
    }
    st = t_host_arg(&h, 1U, &path);
    if (st == T_HOST_OK) {
        data.ptr = buf.ptr;
        st = t_host_read_file(path, buf.ptr, buf.len, &data.len);
        if (st == T_HOST_OK) {
            t_assert((data.len <= buf.len) ? T_TRUE : T_FALSE);
            st = t_host_out(data);
        }
    }
    return t_host_exit_code(st);
}

/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_host_env.h"

static void expect(t_host_status_t st, t_host_status_t want)
{
    t_assert((st == want) ? T_TRUE : T_FALSE);
}

static void arguments(void)
{
    static char text[] = "cat";
    static char *args[] = { text, NULL };
    static const t_u8 key[] = "PATH";
    static const t_u8 bad[] = "=";
    static t_u8 value[4096];
    t_host_t h;
    t_bytes_t view;
    t_bytes_t name = { key, 4U };
    t_bytes_t invalid = { bad, 1U };
    t_bytes_t view_empty = { NULL, 0U };
    t_u32 n = 0U;
    t_host_status_t st;

    if (t_os_backend() != T_OS_BACKEND_POSIX) {
        t_assert((t_host_env_entry(0U) == NULL) ? T_TRUE : T_FALSE);
    }
    expect(t_host_init(&h, 0, NULL), T_HOST_OK);
    expect(t_host_getenv(NULL, name, NULL, 0U, &n), T_HOST_ERR_ARGUMENT);
    expect(t_host_getenv(&h, view_empty, NULL, 0U, &n), T_HOST_ERR_ARGUMENT);
    expect(t_host_init(NULL, 0, NULL), T_HOST_ERR_ARGUMENT);
    expect(t_host_init(&h, -1, NULL), T_HOST_ERR_ARGUMENT);
    expect(t_host_init(&h, 1, NULL), T_HOST_ERR_ARGUMENT);
    expect(t_host_init(&h, 1, args), T_HOST_OK);
    t_assert((t_host_argc(&h) == 1U) ? T_TRUE : T_FALSE);
    expect(t_host_arg(&h, 0U, &view), T_HOST_OK);
    t_assert(((view.len == 3U) && (view.ptr[2] == (t_u8)'t')) ? T_TRUE : T_FALSE);
    expect(t_host_arg(&h, 1U, &view), T_HOST_ERR_ARGUMENT);
    expect(t_host_init(&h, 2, args), T_HOST_OK);
    expect(t_host_arg(&h, 1U, &view), T_HOST_ERR_ARGUMENT);
    expect(t_host_arg(NULL, 0U, &view), T_HOST_ERR_ARGUMENT);
    expect(t_host_getenv(&h, invalid, NULL, 0U, &n), T_HOST_ERR_ARGUMENT);
    expect(t_host_getenv(&h, name, NULL, 1U, &n), T_HOST_ERR_ARGUMENT);
    expect(t_host_getenv(&h, name, NULL, 0U, NULL), T_HOST_ERR_ARGUMENT);
    st = t_host_getenv(&h, name, value, 4096U, &n);
    if (t_os_backend() == T_OS_BACKEND_POSIX) {
        if (st == T_HOST_OK) {
            t_assert((n <= 4096U) ? T_TRUE : T_FALSE);
            if (n != 0U) {
                expect(t_host_getenv(&h, name, NULL, 0U, &n), T_HOST_TOO_BIG);
            }
        } else {
            t_assert(((st == T_HOST_MISSING) || (st == T_HOST_TOO_BIG)) ? T_TRUE : T_FALSE);
        }
    } else {
        expect(st, T_HOST_UNSUPPORTED);
    }
}

int main(void)
{
    static const t_u8 sink[] = "/dev/null";
    static const t_u8 line[] = "T_DIFF:host_banner=1\n";
    t_bytes_t path = { sink, 9U };
    t_bytes_t banner = { line, sizeof(line) - 1U };
    t_bytes_t bad = { NULL, 1U };
    t_bytes_t empty = { NULL, 0U };
    t_u8 buf[4];
    t_u64 now;
    t_u32 n = 0U;
    t_host_status_t want = T_HOST_UNSUPPORTED;
    static const t_u8 missing[] = "/dev/null/absent";
    t_bytes_t absent = { missing, sizeof(missing) - 1U };

    arguments();
    if (t_os_backend() == T_OS_BACKEND_POSIX) {
        want = T_HOST_OK;
        expect(t_host_read_file(absent, buf, 4U, &n), T_HOST_IO);
        expect(t_host_write_file(absent, empty), T_HOST_IO);
        t_assert((n == 0U) ? T_TRUE : T_FALSE);
    }
    expect(t_host_read_file(path, buf, 4U, &n), want);
    expect(t_host_read_file(path, NULL, 0U, &n), want);
    expect(t_host_write_file(path, banner), want);
    expect(t_host_write_file(path, empty), want);
    expect(t_host_clock_ns(&now), want);
    expect(t_host_clock_ns(NULL), T_HOST_ERR_ARGUMENT);
    expect(t_host_read_file(bad, buf, 4U, &n), T_HOST_ERR_ARGUMENT);
    expect(t_host_read_file(path, NULL, 1U, &n), T_HOST_ERR_ARGUMENT);
    expect(t_host_read_file(path, buf, 4U, NULL), T_HOST_ERR_ARGUMENT);
    expect(t_host_write_file(path, bad), T_HOST_ERR_ARGUMENT);
    expect(t_host_write_file(bad, empty), T_HOST_ERR_ARGUMENT);
    expect(t_host_write_file(bad, bad), T_HOST_ERR_ARGUMENT);
    expect(t_host_out(bad), T_HOST_ERR_ARGUMENT);
    expect(t_host_out(banner), T_HOST_OK);
    expect(t_host_err(empty), T_HOST_OK);
    t_assert((t_host_exit_code(T_HOST_IO) == 3U) ? T_TRUE : T_FALSE);
    t_emit_u32("host_ok", 1U);
    return t_host_exit_code(T_HOST_OK);
}

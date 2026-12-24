/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_host_env.h"

enum { T_HOST_LIMIT = 32767 };

t_host_status_t t_host_init(t_host_t *h, t_i32 argc, char *const argv[])
{
    if ((h == NULL) || (argc < 0) || ((argc != 0) && (argv == NULL))) {
        return T_HOST_ERR_ARGUMENT;
    }
    h->args = argv;
    h->count = (t_u32)argc;
    return T_HOST_OK;
}

t_u32 t_host_argc(const t_host_t *h)
{
    return (h == NULL) ? 0U : h->count;
}

static t_host_status_t host_view(const t_u8 *p, t_bytes_t *view)
{
    t_u32 n;

    if (p == NULL) {
        return T_HOST_ERR_ARGUMENT;
    }
    for (n = 0U; n <= (t_u32)T_HOST_LIMIT; ++n) {
        if (p[n] == 0U) {
            view->ptr = p;
            view->len = n;
            return T_HOST_OK;
        }
    }
    t_assert((n > (t_u32)T_HOST_LIMIT) ? T_TRUE : T_FALSE);
    return T_HOST_TOO_BIG;
}

t_host_status_t t_host_arg(const t_host_t *h, t_u32 i, t_bytes_t *view)
{
    if ((i >= t_host_argc(h)) || (view == NULL)) {
        return T_HOST_ERR_ARGUMENT;
    }
    /* SAFETY: unsigned character access to the bytes of a main argument. */
    return host_view((const t_u8 *)h->args[i], view);
}

static t_bool host_name(t_bytes_t name)
{
    t_u32 i;

    if ((name.ptr == NULL) || (name.len == 0U) || (name.len >= (t_u32)T_HOST_LIMIT)) {
        return T_FALSE;
    }
    for (i = 0U; i < name.len; ++i) {
        if ((name.ptr[i] == 0U) || (name.ptr[i] == (t_u8)'=')) {
            return T_FALSE;
        }
    }
    t_assert((i == name.len) ? T_TRUE : T_FALSE);
    return T_TRUE;
}

/* T_TRUE when the entry at p is "name=...". A checked name holds no NUL, so
 * the comparison stops at the end of a shorter entry. */
static t_bool host_match(const t_u8 *p, t_bytes_t name)
{
    t_u32 i;

    for (i = 0U; i < name.len; ++i) {
        if (p[i] != name.ptr[i]) {
            return T_FALSE;
        }
    }
    t_assert((i == name.len) ? T_TRUE : T_FALSE);
    return (p[i] == (t_u8)'=') ? T_TRUE : T_FALSE;
}

static t_host_status_t host_value(t_bytes_t entry, t_u32 start, t_u8 *out,
                                 t_u32 cap, t_u32 *len)
{
    t_u32 i;

    t_assert((start <= entry.len) ? T_TRUE : T_FALSE);
    if ((entry.len - start) > cap) {
        return T_HOST_TOO_BIG;
    }
    *len = entry.len - start;
    for (i = 0U; i < *len; ++i) {
        out[i] = entry.ptr[start + i];
    }
    return T_HOST_OK;
}

t_host_status_t t_host_getenv(const t_host_t *h, t_bytes_t name, t_u8 *out,
                              t_u32 cap, t_u32 *len)
{
    t_u32 i;

    if (len == NULL) {
        return T_HOST_ERR_ARGUMENT;
    }
    *len = 0U;
    if ((h == NULL) || !host_name(name) || ((out == NULL) && (cap != 0U))) {
        return T_HOST_ERR_ARGUMENT;
    }
    if (t_os_backend() != T_OS_BACKEND_POSIX) {
        return T_HOST_UNSUPPORTED;
    }
    for (i = 0U; i < (t_u32)T_HOST_LIMIT; ++i) {
        const t_u8 *p = t_host_env_entry(i);

        if (p == NULL) {
            return T_HOST_MISSING;
        }
        if (host_match(p, name) == T_TRUE) {
            t_bytes_t entry;
            t_host_status_t st = host_view(p, &entry);

            if (st == T_HOST_OK) {
                st = host_value(entry, name.len + 1U, out, cap, len);
            }
            t_assert((*len <= cap) ? T_TRUE : T_FALSE);
            return st;
        }
    }
    return T_HOST_TOO_BIG;
}

static t_host_status_t host_status(t_os_status_t st)
{
    if (st == T_OS_UNSUPPORTED) {
        return T_HOST_UNSUPPORTED;
    }
    if (st == T_OS_ERR_ARG) {
        return T_HOST_ERR_ARGUMENT;
    }
    return (st == T_OS_OK) ? T_HOST_OK : T_HOST_IO;
}

/* A private, freshly initialized table has exactly one file after open.
 * Check the protocol independently of the OS result, including failed close. */
static t_host_status_t host_finish(t_os_t *os, t_os_fd_t fd, t_host_status_t result)
{
    t_os_status_t st = t_os_close(os, fd);

    t_assert(((st != T_OS_ERR_BADF) && !os->slot[0].open) ? T_TRUE : T_FALSE);
    return (st == T_OS_OK) ? result : T_HOST_IO;
}

static t_host_status_t host_read(const t_os_t *os, t_os_fd_t fd, t_u8 *buf,
                                 t_u32 cap, t_u32 *used)
{
    t_u32 n = 0U;
    t_u32 got = 0U;
    t_u8 extra = 0U;
    t_os_status_t st;

    while (n < cap) {
        st = t_os_read(os, fd, &buf[n], cap - n, &got);
        t_assert(((st != T_OS_ERR_BADF) && (st != T_OS_ERR_MODE)) ? T_TRUE : T_FALSE);
        if (st != T_OS_OK) {
            return T_HOST_IO;
        }
        if (got == 0U) {
            *used = n;
            return T_HOST_OK;
        }
        n += got;
    }
    /* A full buffer is not evidence of overflow. Probe into a separate byte. */
    st = t_os_read(os, fd, &extra, 1U, &got);
    t_assert(((st != T_OS_ERR_BADF) && (st != T_OS_ERR_MODE)) ? T_TRUE : T_FALSE);
    if (st != T_OS_OK) {
        return T_HOST_IO;
    }
    *used = n;
    return (got == 0U) ? T_HOST_OK : T_HOST_TOO_BIG;
}

t_host_status_t t_host_read_file(t_bytes_t path, t_u8 *buf, t_u32 cap, t_u32 *len)
{
    t_os_t os;
    t_os_fd_t fd = 0U;
    t_u32 used = 0U;
    t_os_status_t st;
    t_host_status_t result;

    if (len == NULL) {
        return T_HOST_ERR_ARGUMENT;
    }
    *len = 0U;
    if ((buf == NULL) && (cap != 0U)) {
        return T_HOST_ERR_ARGUMENT;
    }
    st = t_os_init(&os);
    t_assert((st == T_OS_OK) ? T_TRUE : T_FALSE);
    st = t_os_open(&os, path, (t_u32)T_OS_FLAG_READ, &fd);
    if (st != T_OS_OK) {
        return host_status(st);
    }
    result = host_read(&os, fd, buf, cap, &used);
    result = host_finish(&os, fd, result);
    if (result == T_HOST_OK) {
        *len = used;
    }
    t_assert((*len <= cap) ? T_TRUE : T_FALSE);
    return result;
}

static t_host_status_t host_send(const t_os_t *os, t_os_fd_t fd, t_bytes_t data)
{
    t_u32 n = 0U;

    while (n < data.len) {
        t_u32 sent = 0U;
        t_os_status_t st = t_os_write(os, fd, &data.ptr[n], data.len - n, &sent);

        t_assert(((st != T_OS_ERR_BADF) && (st != T_OS_ERR_MODE)) ? T_TRUE : T_FALSE);
        if ((st != T_OS_OK) || (sent == 0U)) {
            return T_HOST_IO;
        }
        n += sent;
    }
    t_assert((n == data.len) ? T_TRUE : T_FALSE);
    return T_HOST_OK;
}

t_host_status_t t_host_write_file(t_bytes_t path, t_bytes_t data)
{
    t_os_t os;
    t_os_fd_t fd = 0U;
    t_os_status_t st;
    t_host_status_t result;
    t_u32 flags = (t_u32)T_OS_FLAG_WRITE | (t_u32)T_OS_CREATE | (t_u32)T_OS_TRUNC;

    if ((data.ptr == NULL) && (data.len != 0U)) {
        return T_HOST_ERR_ARGUMENT;
    }
    st = t_os_init(&os);
    t_assert((st == T_OS_OK) ? T_TRUE : T_FALSE);
    st = t_os_open(&os, path, flags, &fd);
    if (st != T_OS_OK) {
        return host_status(st);
    }
    result = host_send(&os, fd, data);
    return host_finish(&os, fd, result);
}

static t_host_status_t host_console(t_os_fd_t fd, t_bytes_t data)
{
    t_os_t os;
    t_os_status_t st = t_os_init(&os);

    if ((data.ptr == NULL) && (data.len != 0U)) {
        return T_HOST_ERR_ARGUMENT;
    }
    return (st == T_OS_OK) ? host_send(&os, fd, data) : T_HOST_IO;
}

t_host_status_t t_host_out(t_bytes_t data)
{
    return host_console((t_os_fd_t)T_OS_STDOUT, data);
}

t_host_status_t t_host_err(t_bytes_t data)
{
    return host_console((t_os_fd_t)T_OS_STDERR, data);
}

t_host_status_t t_host_clock_ns(t_u64 *out)
{
    if (out == NULL) {
        return T_HOST_ERR_ARGUMENT;
    }
    if (t_os_clock_unit() != T_OS_UNIT_NS) {
        return T_HOST_UNSUPPORTED;
    }
    return host_status(t_os_clock_mono(out));
}

t_u8 t_host_exit_code(t_host_status_t status)
{
    return ((t_u32)status <= (t_u32)T_HOST_MISSING) ? (t_u8)status : (t_u8)125U;
}

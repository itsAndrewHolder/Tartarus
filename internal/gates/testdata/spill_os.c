/* One memory-backed descriptor. Check the high-water mark on every close. */
#include <assert.h>
#include <stdio.h>
#include <string.h>
#include "t_os.h"

int fault;
int calls;
int dirty_close;
static t_u8 bytes[65536];
static t_u32 pos, end;
static int opened;
static int opens;

t_os_status_t t_os_init(t_os_t *os)
{
    ++calls;
    memset(os, 0, sizeof(*os));
    return T_OS_OK;
}

t_os_backend_t t_os_backend(void)
{
    ++calls;
    return T_OS_BACKEND_POSIX;
}

t_os_status_t t_os_temp_open(t_os_t *os, t_os_fd_t *fd)
{
    ++calls;
    assert(os && !opened);
    if ((fault == 1) || (fault == 5 && ++opens == 2)) {
        return T_OS_ERR_IO;
    }
    opened = 1;
    pos = end = 0U;
    memset(bytes, 0, sizeof(bytes));
    *fd = 3U;
    return T_OS_OK;
}

t_os_status_t t_os_seek(const t_os_t *os, t_os_fd_t fd, t_i32 off, t_os_whence_t whence,
                        t_u32 *out)
{
    ++calls;
    assert(os && opened && fd == 3U && whence == T_OS_SEEK_SET && off >= 0);
    *out = pos = (t_u32)off;
    return T_OS_OK;
}

t_os_status_t t_os_write(const t_os_t *os, t_os_fd_t fd, const t_u8 *buf, t_u32 n, t_u32 *done)
{
    ++calls;
    assert(os);
    if (fd == T_OS_STDOUT) {
        *done = (t_u32)fwrite(buf, 1, n, stdout);
        return T_OS_OK;
    }
    assert(opened && fd == 3U && pos + n <= sizeof(bytes));
    if (fault == 2) {
        return T_OS_ERR_IO;
    }
    *done = (fault == 4 && n > 32U) ? 32U : n;
    memcpy(&bytes[pos], buf, *done);
    pos += *done;
    if (end < pos) {
        end = pos;
    }
    return T_OS_OK;
}

t_os_status_t t_os_read(const t_os_t *os, t_os_fd_t fd, t_u8 *buf, t_u32 n, t_u32 *done)
{
    ++calls;
    assert(os && opened && fd == 3U && pos + n <= end);
    if (fault == 3) {
        return T_OS_ERR_IO;
    }
    *done = (fault == 4 && n > 32U) ? 32U : n;
    memcpy(buf, &bytes[pos], *done);
    pos += *done;
    return T_OS_OK;
}

t_os_status_t t_os_close(t_os_t *os, t_os_fd_t fd)
{
    ++calls;
    assert(os && opened && fd == 3U);
    opened = 0;
    for (pos = 0U; pos < end; ++pos) {
        if (bytes[pos] != 0U) {
            ++dirty_close;
        }
    }
    return T_OS_OK;
}

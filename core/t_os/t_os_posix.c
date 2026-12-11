/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include <fcntl.h>
#include <sys/stat.h>
#include <unistd.h>
#include "t_os_backend.h"
#include "t_os_sys.h"

/*
 * The POSIX backend of core/t_os (CP 7.12; os_backend=posix). Every OS call
 * goes through the seam t_os_sys.h (CP 7.13): per function, a lane links
 * the generated libc wrapper where its arch/<lane>/os_decls.json says the
 * headers declare the function under strict C89 with no feature-test macro
 * (doctor probe doc-os-decls), or the generated isolated .S thunk where
 * they do not. Nothing is declared by hand. A seam result below 0 means
 * the OS refused (a thunk returns -errno, the C library -1); this file maps
 * both to ERR_IO. The headers still supply the O_*, S_I* and SEEK_* values.
 * Descriptors are kept as t_u32 by t_os.c: every one came from open, so it
 * is >= 0 and converts back to the same t_i32.
 */

/* Temporary-file names tried per call before ERR_IO. */
enum { OS_POSIX_NAME_TRIES = 8 };

/* The program end: _exit through the seam (no atexit handlers, no flush). */
void (*const t_os_be_exit)(int code) = t_os_sys_exit;

t_os_backend_t t_os_be_kind(void)
{
    return T_OS_BACKEND_POSIX;
}

/* A descriptor result: r >= 0 is the descriptor, anything else ERR_IO. */
static t_os_be_res_t os_posix_fd(long r)
{
    t_os_be_res_t res;

    res.st = T_OS_ERR_IO;
    res.val = 0U;
    if ((r >= 0L) && (r <= 0x7FFFFFFFL)) {
        res.st = T_OS_OK;
        res.val = (t_u32)r;
    }
    return res;
}

/* A count result: 0 <= r <= want is the count, anything else ERR_IO. */
static t_os_be_res_t os_posix_count(long r, t_u32 want)
{
    t_os_be_res_t res;

    res.st = T_OS_ERR_IO;
    res.val = 0U;
    if ((r >= 0L) && ((unsigned long)r <= (unsigned long)want)) {
        res.st = T_OS_OK;
        res.val = (t_u32)r;
    }
    t_assert((res.val <= want) ? T_TRUE : T_FALSE);
    return res;
}

/* At most n, and at most 2^30: below SSIZE_MAX on every 32-bit lane. */
static t_u32 os_posix_chunk(t_u32 n)
{
    static const t_u32 chunk = (t_u32)0x40000000UL;

    return (n > chunk) ? chunk : n;
}

/* The open(2) flags of a t_os flag set (already checked by t_os.c). */
static int os_posix_oflags(t_u32 flags)
{
    int of = O_RDONLY;

    t_assert(((flags & ((t_u32)T_OS_READ | (t_u32)T_OS_WRITE)) != 0U) ? T_TRUE : T_FALSE);
    if (((flags & (t_u32)T_OS_READ) != 0U) && ((flags & (t_u32)T_OS_WRITE) != 0U)) {
        of = O_RDWR;
    } else if ((flags & (t_u32)T_OS_WRITE) != 0U) {
        of = O_WRONLY;
    } else {
        of = O_RDONLY;
    }
    if ((flags & (t_u32)T_OS_CREATE) != 0U) {
        of |= O_CREAT;
    }
    if ((flags & (t_u32)T_OS_TRUNC) != 0U) {
        of |= O_TRUNC;
    }
    if ((flags & (t_u32)T_OS_EXCL) != 0U) {
        of |= O_EXCL;
    }
    if ((flags & (t_u32)T_OS_APPEND) != 0U) {
        of |= O_APPEND;
    }
    return of;
}

t_os_be_res_t t_os_be_open(t_bytes_t path, t_u32 flags)
{
    t_os_be_res_t res;

    res.st = T_OS_ERR_ARG;
    res.val = 0U;
    /* A real check, not only an assert: this is a declared entry point. */
    if ((path.ptr != NULL) && (path.len >= 1U) && (path.len <= (t_u32)T_OS_PATH_MAX)) {
        unsigned char z[T_OS_PATH_MAX + 1];
        t_u32 k;
        for (k = 0U; k < path.len; ++k) {
            z[k] = path.ptr[k];
        }
        z[k] = 0U;
        /* SAFETY: char view of the NUL-terminated local copy z (character type exception). */
        res = os_posix_fd(t_os_sys_open((const char *)z, (t_i32)os_posix_oflags(flags),
                                        (t_u32)(S_IRUSR | S_IWUSR)));
    }
    t_assert(((res.st != T_OS_OK) || (path.len <= (t_u32)T_OS_PATH_MAX)) ? T_TRUE : T_FALSE);
    return res;
}

/* A temporary file name, copied by struct assignment (no loop to unwind). */
typedef struct os_posix_name_s {
    char s[28];
} os_posix_name_t;

/* Eight lower-case hex digits of v at at[0 .. 7], most significant first. */
static void os_posix_hex8(char *at, t_u32 v)
{
    static const char digits[] = "0123456789abcdef";
    t_u32 i;

    t_assert((sizeof(digits) == 17U) ? T_TRUE : T_FALSE);
    for (i = 0U; i < 8U; ++i) {
        at[i] = digits[(v >> (28U - (4U * i))) & 15U];
    }
}

t_os_be_res_t t_os_be_temp(t_u32 seq)
{
    /* "/tmp/t_os_" + 8 hex digits of the pid + "_" + 8 of seq * 16 + try
     * (8 tries: a slice that calls this proves at the default unwind 16). */
    static const os_posix_name_t tmpl = { "/tmp/t_os_00000000_00000000" };
    os_posix_name_t n = tmpl;
    char *name = n.s;
    t_os_be_res_t res;
    t_u32 tries;

    t_assert((name[27] == '\0') ? T_TRUE : T_FALSE);
    res.st = T_OS_ERR_IO;
    res.val = 0U;
    os_posix_hex8(&name[10], (t_u32)t_os_sys_getpid());
    for (tries = 0U; tries < (t_u32)OS_POSIX_NAME_TRIES; ++tries) {
        long r;
        os_posix_hex8(&name[19], (seq << 4U) + tries);
        r = t_os_sys_open(name, (t_i32)(O_RDWR | O_CREAT | O_EXCL), (t_u32)(S_IRUSR | S_IWUSR));
        if (r >= 0L) {
            long gone = t_os_sys_unlink(name);
            if (gone == 0L) {
                res = os_posix_fd(r);
            } else {
                (void)t_os_sys_close((t_i32)r);
            }
            break;
        }
    }
    return res;
}

t_os_be_res_t t_os_be_read(t_u32 bfd, t_bytes_mut_t buf)
{
    t_u32 want = os_posix_chunk(buf.len);

    return os_posix_count(t_os_sys_read((t_i32)bfd, buf.ptr, want), want);
}

t_os_be_res_t t_os_be_write(t_u32 bfd, t_bytes_t buf)
{
    t_u32 want = os_posix_chunk(buf.len);

    return os_posix_count(t_os_sys_write((t_i32)bfd, buf.ptr, want), want);
}

t_os_be_res_t t_os_be_seek(t_u32 bfd, t_i32 off, t_os_whence_t whence)
{
    t_os_be_res_t res;
    int wh = SEEK_SET;
    long r;

    res.st = T_OS_ERR_IO;
    res.val = 0U;
    if (whence == T_OS_SEEK_CUR) {
        wh = SEEK_CUR;
    } else if (whence == T_OS_SEEK_END) {
        wh = SEEK_END;
    } else {
        wh = SEEK_SET;
    }
    r = t_os_sys_lseek((t_i32)bfd, off, (t_i32)wh);
    if (r >= 0L) {
        /* A position above 0xFFFFFFFF (64-bit long) does not survive the
         * round trip through t_u32. */
        if ((long)(t_u32)r == r) {
            res.st = T_OS_OK;
            res.val = (t_u32)r;
        } else {
            res.st = T_OS_ERR_RANGE;
        }
    }
    t_assert(((res.st == T_OS_OK) || (res.val == 0U)) ? T_TRUE : T_FALSE);
    return res;
}

t_os_status_t t_os_be_close(t_u32 bfd)
{
    return (t_os_sys_close((t_i32)bfd) == 0L) ? T_OS_OK : T_OS_ERR_IO;
}

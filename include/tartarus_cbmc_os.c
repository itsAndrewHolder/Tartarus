/* @tartarus-file version=0.4.0 schema=1 env=hosted mem=no_alloc */
/*
 * The nondeterministic OS of L5-cbmc (CP 7.12): bodies for the C library
 * calls of core/t_os's posix backend, linked in place of CBMC's own
 * library models on every proof variant whose lane has os_backend=posix
 * (osModelInputs). CBMC's models are not usable there: its read indexes
 * a pipe table by the descriptor, so any descriptor its own pipe() did
 * not make is out of bounds, and _exit has no body. Here every call may
 * fail; a success returns a descriptor >= 0, a count no larger than the
 * request or a position >= 0; read writes and write reads the first and
 * last byte of the buffer, so the bounds checks see all of it; paths are
 * read at their first byte; _exit ends the path. L5 injects
 * tartarus_cprover.h; this file is never part of a slice, a native build
 * or an export.
 */
#include <fcntl.h>
#include <sys/types.h>
#include <unistd.h>

int open(const char *path, int flags, ...)
{
    int r = (int)nondet_uint();
    char first = path[0];

    (void)first;
    (void)flags;
    __CPROVER_assume(r >= -1);
    return r;
}

ssize_t read(int fd, void *buf, size_t n)
{
    ssize_t r = (ssize_t)(int)nondet_uint();
    unsigned char *p = (unsigned char *)buf;

    (void)fd;
    if (n > 0U) {
        p[0] = nondet_uchar();
        p[n - 1U] = nondet_uchar();
    }
    __CPROVER_assume((r >= -1) && ((r < 0) || ((size_t)r <= n)));
    return r;
}

ssize_t write(int fd, const void *buf, size_t n)
{
    ssize_t r = (ssize_t)(int)nondet_uint();
    const unsigned char *p = (const unsigned char *)buf;

    (void)fd;
    if (n > 0U) {
        unsigned char first = p[0];
        unsigned char last = p[n - 1U];
        (void)first;
        (void)last;
    }
    __CPROVER_assume((r >= -1) && ((r < 0) || ((size_t)r <= n)));
    return r;
}

int close(int fd)
{
    (void)fd;
    return (nondet_uchar() != 0U) ? 0 : -1;
}

off_t lseek(int fd, off_t off, int whence)
{
    off_t r = (off_t)(long)nondet_uint();

    (void)fd;
    (void)off;
    (void)whence;
    if (nondet_uchar() == 0U) {
        r = (off_t)-1;
    }
    return r;
}

int unlink(const char *path)
{
    char first = path[0];

    (void)first;
    return (nondet_uchar() != 0U) ? 0 : -1;
}

pid_t getpid(void)
{
    pid_t r = (pid_t)(int)nondet_uint();

    __CPROVER_assume(r >= 1);
    return r;
}

void _exit(int code)
{
    (void)code;
    __CPROVER_assume(0);
}

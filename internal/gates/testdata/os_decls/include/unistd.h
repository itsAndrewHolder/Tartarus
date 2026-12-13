/* CP 7.12 fixture for TestOsDeclsProbeFixture: a lane header that declares
 * read, write and close but not lseek, unlink, getpid or _exit (as a libc
 * that hides POSIX names under strict C89 would). */
typedef unsigned long size_t;
typedef long ssize_t;
ssize_t read(int fd, void *buf, size_t n);
ssize_t write(int fd, const void *buf, size_t n);
int close(int fd);

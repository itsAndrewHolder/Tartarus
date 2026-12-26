/* @tartarus-file version=0.4.0 schema=1 env=hosted mem=no_alloc */
/*
 * The nondeterministic OS of L5-cbmc (CP 7.12): bodies for the C library
 * calls of core/t_os's posix backend, linked in place of CBMC's own
 * library models on every proof variant whose lane has os_backend=posix
 * (osModelInputs). CBMC's models are not usable there: its read indexes
 * a pipe table by the descriptor, so any descriptor its own pipe() did
 * not make is out of bounds, and _exit has no body. Here every call but
 * getpid may fail; a success returns a descriptor >= 0, a count no larger than the
 * request or a position >= 0 (from SEEK_SET the one asked for); read writes
 * and write reads the first and last byte of the buffer, so the bounds
 * checks see all of it; paths are read at their first byte; _exit ends the
 * path. L5 injects
 * tartarus_cprover.h; this file is never part of a slice, a native build
 * or an export.
 *
 * Resource balance (CP 8.21a, Dir 4.13): the model counts the files
 * open() hands out and close() takes back (a close of a negative descriptor,
 * or with none counted, takes nothing back). The program's end must find
 * none open: L5 renames the program's main to tartarus_l5_program and starts
 * at tartarus_l5_entry, which checks after it returns, and _exit checks
 * before it ends the path. A count, not a table of descriptors: a table
 * matched every symbolic close against each entry and put t_os's own proof
 * past the formal timeout. The count never reports a false leak (more opens
 * than closes means a file was left open). It can miss one: descriptors made
 * without open() (pipes and sockets, through kernel thunks with no body
 * here) are not counted, so closing one can cancel a leaked file; the
 * run-time T_OS_LEAK marker still sees that leak.
 *
 * Fixed answers (CP 9.13m). A list that t_os parses byte by byte, the
 * environment and a pool of threads have too many answers for one proof, so
 * a harness may fix them with the t_model_* calls of tartarus_cprover.h. A
 * program that calls none of them meets the model that answers anything.
 * What they set is named __CPROVER_: L5 also proves each function with any
 * value in every static object (--nondet-static), and that leaves these alone.
 *
 * Threads (CP 9.13m). The model is one thread. With t_model_run_threads a
 * created thread runs to its end at one of two places; with t_model_threads
 * the harness itself stands for it. The one thing that runs beside a program
 * is the store of a signal handler (t_model_signal, CP 9.14); no proof here
 * says anything of two threads of a program that run at once.
 *
 * What the model cannot know without the harness ends in a call of a function
 * without a body, tartarus_l5_other_thread or tartarus_l5_environment: a
 * program that gets there proves nothing, and the report names the call.
 */
#include <errno.h>
#include <fcntl.h>
#include <pthread.h>
#include <stdarg.h>
#include <sys/types.h>
#include <unistd.h>

/* The files open() handed out that close() has not taken back. */
static unsigned long tartarus_l5_files_open = 0UL;

/* The program's main, renamed by L5 (-Dmain=tartarus_l5_program). */
int tartarus_l5_program(void);

/* L5's entry point (--function): the program, then the balance check. */
void tartarus_l5_entry(void)
{
    (void)tartarus_l5_program();
    __CPROVER_assert(tartarus_l5_files_open == 0UL,
                     "T-L5-HANDLE-LEAK: a file the program opened is still open when main returns");
}

/* The file of t_model_file: whether there is one, its bytes, the next one to
 * read, the most that one read gives and whether it always gives all it can, the
 * call it refuses, and the byte from
 * which on it refuses reads. */
static int __CPROVER_tartarus_file = 0;
static const unsigned char *__CPROVER_tartarus_text = 0;
static unsigned int __CPROVER_tartarus_text_len = 0U;
static unsigned int __CPROVER_tartarus_text_at = 0U;
static unsigned int __CPROVER_tartarus_piece = 0U;
static int __CPROVER_tartarus_full = 0;
static unsigned int __CPROVER_tartarus_refuse = 0U;
static unsigned int __CPROVER_tartarus_refuse_from = 0U;

void t_model_file(const unsigned char *text, unsigned int n, unsigned int piece,
                  unsigned int refuse)
{
    __CPROVER_assert((text != 0) && (piece > 0U), "t_model_file: a text and a piece above 0");
    __CPROVER_tartarus_file = 1;
    __CPROVER_tartarus_text = text;
    __CPROVER_tartarus_text_len = n;
    __CPROVER_tartarus_text_at = 0U;
    __CPROVER_tartarus_piece = piece;
    __CPROVER_tartarus_full = 0;
    __CPROVER_tartarus_refuse = refuse;
    __CPROVER_tartarus_refuse_from = 0U;
}

void t_model_full_reads(void)
{
    __CPROVER_tartarus_full = 1;
}

void t_model_refuse_from(unsigned int at)
{
    __CPROVER_tartarus_refuse_from = at;
}

/* The path of the last open of that file, cut at its room. */
static char __CPROVER_tartarus_path[64];

static void tartarus_l5_keep_path(const char *path)
{
    unsigned int k;

    for (k = 0U; (k < 63U) && (path[k] != '\0'); ++k) {
        __CPROVER_tartarus_path[k] = path[k];
    }
    __CPROVER_tartarus_path[k] = '\0';
}

int t_model_opened(const char *path)
{
    unsigned int k;

    for (k = 0U; (k < 63U) && (path[k] != '\0'); ++k) {
        if (path[k] != __CPROVER_tartarus_path[k]) {
            return 0;
        }
    }
    return (__CPROVER_tartarus_path[k] == '\0') ? 1 : 0;
}

/* One read of at most n bytes of that file into p. */
static ssize_t tartarus_l5_read_text(unsigned char *p, size_t n)
{
    unsigned int want = __CPROVER_tartarus_text_len - __CPROVER_tartarus_text_at;
    unsigned int k;

    if ((__CPROVER_tartarus_refuse == (unsigned int)T_MODEL_REFUSE_READ) &&
        (__CPROVER_tartarus_text_at >= __CPROVER_tartarus_refuse_from)) {
        return (ssize_t)-1;
    }
    if (want > __CPROVER_tartarus_piece) {
        want = __CPROVER_tartarus_piece;
    }
    if ((size_t)want > n) {
        want = (unsigned int)n;
    }
    if ((__CPROVER_tartarus_full == 0) && (want > 1U)) {
        unsigned int some = nondet_uint();

        __CPROVER_assume((some >= 1U) && (some <= want));
        want = some;
    }
    for (k = 0U; k < want; ++k) {
        p[k] = __CPROVER_tartarus_text[__CPROVER_tartarus_text_at + k];
    }
    __CPROVER_tartarus_text_at = __CPROVER_tartarus_text_at + want;
    return (ssize_t)want;
}

/* What the last open answered. */
static int __CPROVER_tartarus_last_open = -1;

int t_model_last_open(void)
{
    return __CPROVER_tartarus_last_open;
}

int open(const char *path, int flags, ...)
{
    int r = (int)nondet_uint();
    char first = path[0];

    (void)first;
    (void)flags;
    __CPROVER_assume(r >= -1);
    if (__CPROVER_tartarus_file != 0) {
        __CPROVER_tartarus_text_at = 0U;
        tartarus_l5_keep_path(path);
        r = (__CPROVER_tartarus_refuse == (unsigned int)T_MODEL_REFUSE_OPEN) ? -1 : 3;
    }
    if (r >= 0) {
        tartarus_l5_files_open = tartarus_l5_files_open + 1UL;
    }
    __CPROVER_tartarus_last_open = r;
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
    if (__CPROVER_tartarus_file != 0) {
        return tartarus_l5_read_text(p, n);
    }
    __CPROVER_assume((r >= -1) && ((r < 0) || ((size_t)r <= n)));
    return r;
}

/* The bytes that write has taken since they were last asked for, and the
 * descriptor of the last write. */
static unsigned int __CPROVER_tartarus_taken = 0U;
static int __CPROVER_tartarus_taken_fd = -1;

unsigned int t_model_written(int *fd)
{
    const unsigned int n = __CPROVER_tartarus_taken;

    *fd = __CPROVER_tartarus_taken_fd;
    __CPROVER_tartarus_taken = 0U;
    __CPROVER_tartarus_taken_fd = -1;
    return n;
}

ssize_t write(int fd, const void *buf, size_t n)
{
    ssize_t r = (ssize_t)(int)nondet_uint();
    const unsigned char *p = (const unsigned char *)buf;

    if (n > 0U) {
        unsigned char first = p[0];
        unsigned char last = p[n - 1U];
        (void)first;
        (void)last;
    }
    __CPROVER_assume((r >= -1) && ((r < 0) || ((size_t)r <= n)));
    if (r > 0) {
        __CPROVER_tartarus_taken = __CPROVER_tartarus_taken + (unsigned int)r;
    }
    __CPROVER_tartarus_taken_fd = fd;
    return r;
}

int close(int fd)
{
    /* The descriptor is released whatever close reports (as on Linux). */
    if ((fd >= 0) && (tartarus_l5_files_open > 0UL)) {
        tartarus_l5_files_open = tartarus_l5_files_open - 1UL;
    }
    if (__CPROVER_tartarus_file != 0) {
        return (__CPROVER_tartarus_refuse == (unsigned int)T_MODEL_REFUSE_CLOSE) ? -1 : 0;
    }
    return (nondet_uchar() != 0U) ? 0 : -1;
}

/* What the last lseek answered, and the offset and origin it was asked for
 * (origin -1: there was none). */
static off_t __CPROVER_tartarus_position = 0;
static off_t __CPROVER_tartarus_offset = 0;
static int __CPROVER_tartarus_whence = -1;

off_t lseek(int fd, off_t off, int whence)
{
    /* Any position of a 64-bit file offset, so that one can lie past 32 bits. */
    unsigned long high = (unsigned long)(nondet_uint() >> 1U);
    off_t r = (off_t)((high * 65536UL * 65536UL) + (unsigned long)nondet_uint());

    (void)fd;
    if (whence == SEEK_SET) {
        r = off;
    }
    if ((nondet_uchar() == 0U) || (r < 0)) {
        r = (off_t)-1;
    }
    __CPROVER_tartarus_position = r;
    __CPROVER_tartarus_offset = off;
    __CPROVER_tartarus_whence = whence;
    return r;
}

int t_model_seek(int *whence, long *offset, unsigned int *low)
{
    const unsigned long at = (unsigned long)__CPROVER_tartarus_position;

    *whence = __CPROVER_tartarus_whence;
    *offset = (long)__CPROVER_tartarus_offset;
    if (__CPROVER_tartarus_position < 0) {
        return -1;
    }
    *low = (unsigned int)(at & 0xFFFFFFFFUL);
    return ((at / 65536UL) > 0xFFFFUL) ? 1 : 0;
}

/* Of a descriptor's status flags the model keeps O_NONBLOCK alone, as the last
 * F_SETFL left it, and for the descriptor of that call only: F_GETFL gives any
 * value for the other flags and for every other descriptor. */
static int __CPROVER_tartarus_status = 0;
static int __CPROVER_tartarus_status_fd = -1;

int fcntl(int fd, int cmd, ...)
{
    int r = 0;

    if (nondet_uchar() == 0U) {
        r = -1;
    } else if (cmd == F_GETFL) {
        r = (int)(nondet_uint() >> 1U);
        if ((fd >= 0) && (fd == __CPROVER_tartarus_status_fd)) {
            r = (r & ~O_NONBLOCK) | (__CPROVER_tartarus_status & O_NONBLOCK);
        }
    } else if (cmd == F_SETFL) {
        va_list more;

        /* t_os_sys_fcntl passes the argument as an unsigned long. */
        va_start(more, cmd);
        __CPROVER_tartarus_status = (int)va_arg(more, unsigned long);
        va_end(more);
        __CPROVER_tartarus_status_fd = fd;
    } else {
        r = (int)(nondet_uint() >> 1U);
    }
    return r;
}

int t_model_nonblock(int fd)
{
    int set = ((__CPROVER_tartarus_status & O_NONBLOCK) != 0) ? 1 : 0;

    return ((fd >= 0) && (__CPROVER_tartarus_status_fd == fd)) ? set : -1;
}

/* A loop, no memcpy: with a length that is no constant the prover's own leaves
 * anything in an object that is no array of bytes. */
void t_model_copy(void *to, unsigned int to_at, const void *from, unsigned int from_at,
                  unsigned int n)
{
    unsigned char *p = (unsigned char *)to;
    const unsigned char *q = (const unsigned char *)from;
    unsigned int k;

    for (k = 0U; k < n; ++k) {
        p[to_at + k] = q[from_at + k];
    }
}

/* The path of the last unlink, cut at its room, and whether there was one since
 * it was last asked for. */
static char __CPROVER_tartarus_gone[64];
static int __CPROVER_tartarus_unlinked = 0;

int t_model_unlinked(const unsigned char *path, unsigned int n)
{
    const int called = __CPROVER_tartarus_unlinked;
    unsigned int k;

    __CPROVER_assert(n < 63U, "t_model_unlinked: a path that the model has room for");
    __CPROVER_tartarus_unlinked = 0;
    if (called == 0) {
        return -1;
    }
    for (k = 0U; k < n; ++k) {
        if (__CPROVER_tartarus_gone[k] != (char)path[k]) {
            return 0;
        }
    }
    return (__CPROVER_tartarus_gone[n] == '\0') ? 1 : 0;
}

int unlink(const char *path)
{
    unsigned int k;

    for (k = 0U; (k < 63U) && (path[k] != '\0'); ++k) {
        __CPROVER_tartarus_gone[k] = path[k];
    }
    __CPROVER_tartarus_gone[k] = '\0';
    __CPROVER_tartarus_unlinked = 1;
    return (nondet_uchar() != 0U) ? 0 : -1;
}

/* The handler body of one signal, in a thread of the prover's own: a store of 1,
 * as internal/osgen writes it for every signal. */
static int __CPROVER_tartarus_signal_came = 0;

static void tartarus_l5_handler(volatile unsigned int *flag)
{
    *flag = 1U;
    __CPROVER_tartarus_signal_came = 1;
}

void t_model_signal(volatile unsigned int *flag)
{
__CPROVER_ASYNC_1:
    tartarus_l5_handler(flag);
}

void t_model_signal_came(void)
{
    __CPROVER_assume(__CPROVER_tartarus_signal_came != 0);
}

/* The one call here that cannot fail, as on Linux: any number from 1 up. */
pid_t getpid(void)
{
    pid_t r = (pid_t)(int)nondet_uint();

    __CPROVER_assume(r >= 1);
    return r;
}

void _exit(int code)
{
    (void)code;
    __CPROVER_assert(tartarus_l5_files_open == 0UL,
                     "T-L5-HANDLE-LEAK: a file the program opened is still open when it exits");
    __CPROVER_assume(0);
}

/* The environment of t_model_environ. */
static const unsigned char *const *__CPROVER_tartarus_environ = 0;

void t_model_environ(const unsigned char *const *entries)
{
    __CPROVER_tartarus_environ = entries;
}

/* core/t_host reads the environment through this assembly entry, one string
 * for each index up to the NULL (t_host_env.h). Any answer would be a pointer
 * to no string at all, so a proof that reads it has to give the strings. */
const unsigned char *tartarus_l5_environment(void); /* no body on purpose */
const unsigned char *t_host_env_entry(unsigned int index);
const unsigned char *t_host_env_entry(unsigned int index)
{
    if (__CPROVER_tartarus_environ == 0) {
        return tartarus_l5_environment();
    }
    return __CPROVER_tartarus_environ[index];
}

void tartarus_l5_other_thread(void); /* no body on purpose */

/* The answers of t_model_threads, and the created thread that waits for its
 * join under t_model_run_threads. */
static int __CPROVER_tartarus_threads_fixed = 0;
static unsigned int __CPROVER_tartarus_create_refused = 0U;
static unsigned int __CPROVER_tartarus_join_refused = 0U;
static int __CPROVER_tartarus_threads_run = 0;
static void *(*__CPROVER_tartarus_late_entry)(void *) = 0;
static void *__CPROVER_tartarus_late_arg = 0;

void t_model_threads(unsigned int create_refused, unsigned int join_refused)
{
    __CPROVER_tartarus_threads_fixed = 1;
    __CPROVER_tartarus_create_refused = create_refused;
    __CPROVER_tartarus_join_refused = join_refused;
}

void t_model_run_threads(void)
{
    __CPROVER_tartarus_threads_run = 1;
}

/* Whether this call is refused; left counts down to the refused one. */
static int tartarus_l5_refused(unsigned int *left)
{
    int r = (nondet_uchar() == 0U) ? 1 : 0;

    if (__CPROVER_tartarus_threads_fixed != 0) {
        r = (*left == 1U) ? 1 : 0;
        if (*left > 0U) {
            *left = *left - 1U;
        }
    }
    return r;
}

/* What the last pthread_create and the last pthread_setschedparam asked for:
 * the stack size of the attribute (0: no attribute was given), whether the
 * policy is SCHED_FIFO (1), SCHED_OTHER (0) or another one (-1), and the
 * priority. t_os prepares one attribute at a time. */
static unsigned long __CPROVER_tartarus_attr_stack = 0UL;
static unsigned long __CPROVER_tartarus_stack = 0UL;
static int __CPROVER_tartarus_fifo = -1;
static int __CPROVER_tartarus_priority = -1;

unsigned long t_model_stack(void)
{
    return __CPROVER_tartarus_stack;
}

int t_model_class(int *priority)
{
    *priority = __CPROVER_tartarus_priority;
    return __CPROVER_tartarus_fifo;
}

/* The thread that the last pthread_create gave, and the one that the last
 * pthread_join or pthread_setschedparam named. */
static pthread_t __CPROVER_tartarus_made = 0;
static pthread_t __CPROVER_tartarus_named = 0;

int t_model_same_thread(void)
{
    return (__CPROVER_tartarus_named == __CPROVER_tartarus_made) ? 1 : 0;
}

int pthread_attr_init(pthread_attr_t *attr)
{
    (void)attr;
    __CPROVER_tartarus_attr_stack = 0UL;
    return ((__CPROVER_tartarus_threads_fixed == 0) && (nondet_uchar() == 0U)) ? ENOMEM : 0;
}

/* The C library refuses a size below its own minimum. */
int pthread_attr_setstacksize(pthread_attr_t *attr, size_t bytes)
{
    (void)attr;
    if ((__CPROVER_tartarus_threads_fixed == 0) && (nondet_uchar() == 0U)) {
        return EINVAL; /* the attribute keeps what it had */
    }
    __CPROVER_tartarus_attr_stack = (unsigned long)bytes;
    return 0;
}

/* t_os asserts that this succeeds, as it does on Linux for an initialised attr. */
int pthread_attr_destroy(pthread_attr_t *attr)
{
    (void)attr;
    return 0;
}

int pthread_create(pthread_t *thread, const pthread_attr_t *attr, void *(*entry)(void *),
                   void *arg)
{
    __CPROVER_tartarus_stack = (attr != 0) ? __CPROVER_tartarus_attr_stack : 0UL;
    /* Written on a refusal too: POSIX leaves it undefined then. */
    *thread = (pthread_t)nondet_uint();
    __CPROVER_tartarus_made = *thread;
    if (tartarus_l5_refused(&__CPROVER_tartarus_create_refused) != 0) {
        return EAGAIN;
    }
    if (__CPROVER_tartarus_threads_run != 0) {
        if (nondet_uchar() != 0U) {
            (void)entry(arg);
        } else {
            __CPROVER_assert(__CPROVER_tartarus_late_entry == 0,
                             "the model keeps one thread that has not run yet");
            __CPROVER_tartarus_late_entry = entry;
            __CPROVER_tartarus_late_arg = arg;
        }
    } else if (__CPROVER_tartarus_threads_fixed == 0) {
        tartarus_l5_other_thread(); /* nobody said what the thread does */
    }
    return 0;
}

int pthread_join(pthread_t thread, void **value)
{
    __CPROVER_tartarus_named = thread;
    if (tartarus_l5_refused(&__CPROVER_tartarus_join_refused) != 0) {
        return EINVAL;
    }
    if (__CPROVER_tartarus_late_entry != 0) {
        void *(*entry)(void *) = __CPROVER_tartarus_late_entry;

        __CPROVER_tartarus_late_entry = 0;
        (void)entry(__CPROVER_tartarus_late_arg);
    }
    if (value != 0) {
        void *any; /* no value yet: the prover takes every one */

        *value = any;
    }
    return 0;
}

int pthread_setschedparam(pthread_t thread, int policy, const struct sched_param *param)
{
    __CPROVER_tartarus_named = thread;
    if (policy == SCHED_FIFO) {
        __CPROVER_tartarus_fifo = 1;
    } else {
        __CPROVER_tartarus_fifo = (policy == SCHED_OTHER) ? 0 : -1;
    }
    __CPROVER_tartarus_priority = param->sched_priority;
    return (nondet_uchar() == 0U) ? EPERM : 0;
}

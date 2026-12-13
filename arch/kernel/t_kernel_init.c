/* @tartarus-file version=0.4.0 schema=1 env=hosted mem=no_alloc */
/* arch/kernel/t_kernel_init.c (CP 7.13d): /init of the real-kernel lanes
 * (gate L3-kernel, doctor probes doc-kernel-<row>). Harness code, never
 * slice code: the gate builds it statically with the row's compiler and
 * puts it in the initramfs beside the slice's test programs.
 *
 * It is process 1 of the guest. Its command line (the kernel passes
 * everything after "--" on its own command line) is the boot's token and
 * then the programs, and it runs each program as a child, one after the
 * other. A test program is never process 1: the
 * kernel ignores a default-action signal sent to process 1, so a program
 * killed by a signal would not die there.
 *
 * Output goes to /dev/t_out, the second serial port, where the initramfs
 * holds that node, so no kernel message can land inside a program's output;
 * on a machine with one usable serial port there is no node, the output
 * stays on the console and the gate boots the kernel silent:
 *   T_KERNEL_BOOT:<programs> <kernel release> <machine> <token>
 *                                     once, before the first program
 *   T_KERNEL_EXIT:<program>:<status> <token>   it ended with this status
 *   T_KERNEL_SIGNAL:<program>:<n> <token>      it was killed by signal n
 *   T_KERNEL_FAILED:<program>:<n> <token>      init could not run it
 *   T_KERNEL_DONE <token>             every program ran; power off follows
 * Each program's own output is what lies between the previous marker line
 * and its own. Every marker starts on a fresh line (a program may end
 * without a line end) and ends with the token the gate drew for this boot,
 * which no program is told: a line a program prints is never taken for a
 * marker. Markers: docs/runtime-markers.md.
 *
 * It calls only functions the guest's headers declare under strict C89
 * with no feature-test macro (it is compiled -std=c89 -pedantic-errors
 * -Wall -Wextra -Werror, so an undeclared function fails the build). The
 * wait status is decoded by its Linux layout (bits 0..6 the killing signal,
 * 0 for a normal end; bits 8..15 the exit status), the same on every Linux
 * CPU, in place of the C library's function-like macros.
 */
#include <stddef.h>
#include <fcntl.h>
#include <sys/ioctl.h>
#include <sys/reboot.h>
#include <sys/socket.h>
#include <sys/types.h>
#include <sys/utsname.h>
#include <sys/wait.h>
#include <termios.h>
#include <unistd.h>

/* What init reports for a program it could not run: the status of a child
 * that could not become the program, and the reason in T_KERNEL_FAILED when
 * no child ran at all. */
enum {
    T_KERNEL_NO_CHILD = 1,
    T_KERNEL_NO_EXEC = 127
};

static size_t t_kernel_len(const char *s)
{
    size_t n = 0U;

    while (s[n] != '\0') {
        n++;
    }
    return n;
}

static void t_kernel_put(const char *s)
{
    size_t n = t_kernel_len(s);
    size_t done = 0U;
    ssize_t w = 1;

    while ((done < n) && (w > 0)) {
        w = write(1, &s[done], n - done);
        done += (w > 0) ? (size_t)w : 0U;
    }
}

/* Writes v in decimal so that it ends at buf[n - 1]; returns the index of
 * its first digit. n is at least the 10 digits an unsigned int can need. */
static unsigned int t_kernel_digits(char *buf, unsigned int n, unsigned int v)
{
    unsigned int rest = v;
    unsigned int i = n;

    do {
        i--;
        buf[i] = (char)('0' + (rest % 10U));
        rest /= 10U;
    } while ((rest != 0U) && (i > 0U));
    return i;
}

static void t_kernel_put_uint(unsigned int v)
{
    char buf[12];
    unsigned int i;

    buf[11] = '\0';
    i = t_kernel_digits(buf, 11U, v);
    t_kernel_put(&buf[i]);
}

/* Ends a marker line with the boot's token. */
static void t_kernel_put_token(const char *token)
{
    t_kernel_put(" ");
    t_kernel_put(token);
    t_kernel_put("\n");
}

static void t_kernel_marker(const char *token, const char *kind, const char *prog, unsigned int v)
{
    t_kernel_put(kind);
    t_kernel_put(prog);
    t_kernel_put(":");
    t_kernel_put_uint(v);
    t_kernel_put_token(token);
}

/* The child's half of a spawn: becomes prog, or ends with status 127. */
static void t_kernel_child(char *prog)
{
    char *av[2];

    av[0] = prog;
    av[1] = NULL;
    (void)execv(prog, av);
    _exit((int)T_KERNEL_NO_EXEC);
}

/* Runs prog as a child; returns its wait status, or -1 when it never ran. */
static int t_kernel_spawn(char *prog)
{
    int status = 0;
    pid_t pid = fork();
    pid_t got;

    if (pid == 0) {
        t_kernel_child(prog);
    }
    got = (pid > 0) ? waitpid(pid, &status, 0) : (pid_t)-1;
    return ((pid > 0) && (got == pid)) ? status : -1;
}

/* Reports how prog ended from the bits of its wait status. */
static void t_kernel_report(const char *token, const char *prog, unsigned int bits)
{
    if ((bits & 0x7fU) != 0U) {
        t_kernel_marker(token, "\nT_KERNEL_SIGNAL:", prog, bits & 0x7fU);
    } else {
        t_kernel_marker(token, "\nT_KERNEL_EXIT:", prog, (bits >> 8) & 0xffU);
    }
}

static void t_kernel_run(const char *token, char *prog)
{
    int status = t_kernel_spawn(prog);

    if (status < 0) {
        t_kernel_marker(token, "\nT_KERNEL_FAILED:", prog, (unsigned int)T_KERNEL_NO_CHILD);
    } else {
        t_kernel_report(token, prog, (unsigned int)status);
    }
}

/* Sends standard output and standard error to the second serial port,
 * where the machine has one (else they stay on the console). */
static void t_kernel_setup(void)
{
    int out = open("/dev/t_out", O_WRONLY);

    if (out >= 0) {
        (void)dup2(out, 1);
        (void)dup2(out, 2);
    }
    if (out > 2) {
        (void)close(out);
    }
}

/* The kernel's interface request (struct ifreq, which strict C89 does not
 * declare) by its Linux layout: the interface name in 16 bytes, then the
 * flags as a short; 40 bytes cover the largest union on every CPU here. */
struct t_kernel_ifreq {
    char name[16];
    short flags;
    char rest[22];
};

/* Sets IFF_UP (1 on Linux) on lo through the socket s; the request names
 * lo and holds 0 in every other byte. */
static void t_kernel_flag_up(int s)
{
    static const struct t_kernel_ifreq lo = {"lo", 0, ""};
    static const short up = 1;
    struct t_kernel_ifreq req = lo;
    int got = ioctl(s, SIOCGIFFLAGS, &req);

    if (got == 0) {
        req.flags = (short)(req.flags | up);
        (void)ioctl(s, SIOCSIFFLAGS, &req);
    }
}

/* Brings the loopback interface up, which also gives it 127.0.0.1, so
 * programs can use the loopback network (CP 7.17: core/t_os's socket
 * tests); a guest boots with it down. IFF_UP is 1 on Linux. A failure is
 * left to the programs to report. */
static void t_kernel_loopback_up(void)
{
    int s = socket(AF_INET, SOCK_DGRAM, 0);

    if (s >= 0) {
        t_kernel_flag_up(s);
        (void)close(s);
    }
}

/* Writes the running kernel's own release and machine names. */
static void t_kernel_put_names(void)
{
    struct utsname u;
    int known = uname(&u);

    t_kernel_put(" ");
    t_kernel_put((known == 0) ? u.release : "unknown");
    t_kernel_put(" ");
    t_kernel_put((known == 0) ? u.machine : "unknown");
}

/* Moves to where the programs may create files (the initramfs is a
 * writable RAM file system and /tmp is an empty directory in it) and says
 * how many programs follow, on which kernel. */
static void t_kernel_boot(const char *token, unsigned int programs)
{
    (void)chdir("/tmp");
    t_kernel_put("\nT_KERNEL_BOOT:");
    t_kernel_put_uint(programs);
    t_kernel_put_names();
    t_kernel_put_token(token);
}

static void t_kernel_off(const char *token)
{
    t_kernel_put("\nT_KERNEL_DONE");
    t_kernel_put_token(token);
    (void)tcdrain(1);
    (void)reboot(RB_POWER_OFF);
}

/* Runs the programs: every argument after the token, in order. */
static void t_kernel_run_all(const char *token, int argc, char **argv)
{
    int i;

    for (i = 2; i < argc; i++) {
        t_kernel_run(token, argv[i]);
    }
}

int main(int argc, char **argv)
{
    const char *token = (argc > 1) ? argv[1] : "none";

    t_kernel_setup();
    t_kernel_loopback_up();
    t_kernel_boot(token, (argc > 2) ? ((unsigned int)argc - 2U) : 0U);
    t_kernel_run_all(token, argc, argv);
    t_kernel_off(token);
    /* Not reached when the power-off works; returning from process 1
     * panics the kernel, which the gate's panic=-1 turns into an exit. */
    return 0;
}

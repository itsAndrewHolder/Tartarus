/* @tartarus-file version=0.4.0 schema=1 env=hosted mem=no_alloc */
/* arch/kernel/t_kernel_sys.h (CP 8.21): the system calls of the real-kernel
 * init (arch/kernel/t_kernel_init.c), which includes no C library or OS
 * header (Q39b: OS interfaces live only in core/t_os, and the init must not
 * depend on t_os, the slice it tests).
 *
 * Every name below is an entry label of the generic system-call entry of
 * the CPU's one Linux file (arch/linux/t_os_sys.<cpu>.S since CP 8.21b,
 * which also declares them in core/t_os/t_os_sys.h): it makes system call nr with up
 * to four arguments. Each name gives that stub the argument types of one
 * call, so no caller converts a pointer to an integer. nr is a
 * T_KABI_NR_* number of the lane's t_kernel_abi.h. Every integer argument
 * is the lane's system-call word, so no stub needs to extend one.
 *
 * Result: what the kernel returns, or -errno (below 0: the call failed).
 * On SPARC a fork's child also sees a positive result (the parent's process
 * id), so the init tells parent from child by its own process id, which is
 * 1 only in the parent. */
#ifndef T_KERNEL_SYS_H
#define T_KERNEL_SYS_H

#include "tartarus_sys.h"

t_isys t_kernel_sys_write(t_isys nr, t_isys fd, const char *buf, t_isys n);
t_isys t_kernel_sys_exit(t_isys nr, t_isys status);
t_isys t_kernel_sys_fork(t_isys nr);
t_isys t_kernel_sys_getpid(t_isys nr);
t_isys t_kernel_sys_execve(t_isys nr, const char *path, char *const *argv, char *const *envp);
t_isys t_kernel_sys_wait4(t_isys nr, t_isys pid, t_irt *status, t_isys options, void *usage);
t_isys t_kernel_sys_open(t_isys nr, const char *path, t_isys flags, t_isys mode);
t_isys t_kernel_sys_dup2(t_isys nr, t_isys from, t_isys to);
t_isys t_kernel_sys_close(t_isys nr, t_isys fd);
t_isys t_kernel_sys_ioctl(t_isys nr, t_isys fd, t_isys request, void *arg);
t_isys t_kernel_sys_ioctl_int(t_isys nr, t_isys fd, t_isys request, t_isys arg);
t_isys t_kernel_sys_socket(t_isys nr, t_isys family, t_isys type, t_isys protocol);
t_isys t_kernel_sys_uname(t_isys nr, void *names);
t_isys t_kernel_sys_chdir(t_isys nr, const char *path);
t_isys t_kernel_sys_reboot(t_isys nr, t_isys magic1, t_isys magic2, t_isys cmd, void *arg);

#endif /* T_KERNEL_SYS_H */

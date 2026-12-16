/* @tartarus-asm arch=sparc64 reason=system calls of the real-kernel init without the C library or OS headers (CP 8.21, Q39b) symbols=t_kernel_sys_chdir,t_kernel_sys_close,t_kernel_sys_dup2,t_kernel_sys_execve,t_kernel_sys_exit,t_kernel_sys_fork,t_kernel_sys_getpid,t_kernel_sys_ioctl,t_kernel_sys_ioctl_int,t_kernel_sys_open,t_kernel_sys_reboot,t_kernel_sys_socket,t_kernel_sys_uname,t_kernel_sys_wait4,t_kernel_sys_write */
/* arch/kernel/t_kernel_sys.sparc64.S (CP 8.21): the one system-call stub of
 * the real-kernel init on Linux SPARC64, declared in arch/kernel/t_kernel_sys.h.
 * Every symbol is an entry label of the same code, giving it the argument
 * types of one call; nr picks the call (the lane's t_kernel_abi.h).
 * What runs: Linux SPARC64 system call nr through the trap ta 0x6d (number
 *   moved to %g1, arguments shifted down to %o0..%o3); the kernel sets the
 *   64-bit carry flag on error and leaves errno in %o0, returned negated.
 *   Clobbers: %o0 (the result), %o1..%o4, %g1 and the condition codes.
 * Result: the kernel's result, or -errno (below 0: the call failed).
 * Why not C: C89 has no syntax for a system call. */
    .text
    .align 4
    .global t_kernel_sys_chdir
    .type t_kernel_sys_chdir, #function
    .global t_kernel_sys_close
    .type t_kernel_sys_close, #function
    .global t_kernel_sys_dup2
    .type t_kernel_sys_dup2, #function
    .global t_kernel_sys_execve
    .type t_kernel_sys_execve, #function
    .global t_kernel_sys_exit
    .type t_kernel_sys_exit, #function
    .global t_kernel_sys_fork
    .type t_kernel_sys_fork, #function
    .global t_kernel_sys_getpid
    .type t_kernel_sys_getpid, #function
    .global t_kernel_sys_ioctl
    .type t_kernel_sys_ioctl, #function
    .global t_kernel_sys_ioctl_int
    .type t_kernel_sys_ioctl_int, #function
    .global t_kernel_sys_open
    .type t_kernel_sys_open, #function
    .global t_kernel_sys_reboot
    .type t_kernel_sys_reboot, #function
    .global t_kernel_sys_socket
    .type t_kernel_sys_socket, #function
    .global t_kernel_sys_uname
    .type t_kernel_sys_uname, #function
    .global t_kernel_sys_wait4
    .type t_kernel_sys_wait4, #function
    .global t_kernel_sys_write
    .type t_kernel_sys_write, #function
t_kernel_sys_chdir:
t_kernel_sys_close:
t_kernel_sys_dup2:
t_kernel_sys_execve:
t_kernel_sys_exit:
t_kernel_sys_fork:
t_kernel_sys_getpid:
t_kernel_sys_ioctl:
t_kernel_sys_ioctl_int:
t_kernel_sys_open:
t_kernel_sys_reboot:
t_kernel_sys_socket:
t_kernel_sys_uname:
t_kernel_sys_wait4:
t_kernel_sys_write:
    mov %o0, %g1
    mov %o1, %o0
    mov %o2, %o1
    mov %o3, %o2
    mov %o4, %o3
    ta 0x6d
    bcc %xcc, 1f
    nop
    sub %g0, %o0, %o0
1:
    retl
    nop
    .size t_kernel_sys_chdir, .-t_kernel_sys_chdir
    .size t_kernel_sys_close, .-t_kernel_sys_close
    .size t_kernel_sys_dup2, .-t_kernel_sys_dup2
    .size t_kernel_sys_execve, .-t_kernel_sys_execve
    .size t_kernel_sys_exit, .-t_kernel_sys_exit
    .size t_kernel_sys_fork, .-t_kernel_sys_fork
    .size t_kernel_sys_getpid, .-t_kernel_sys_getpid
    .size t_kernel_sys_ioctl, .-t_kernel_sys_ioctl
    .size t_kernel_sys_ioctl_int, .-t_kernel_sys_ioctl_int
    .size t_kernel_sys_open, .-t_kernel_sys_open
    .size t_kernel_sys_reboot, .-t_kernel_sys_reboot
    .size t_kernel_sys_socket, .-t_kernel_sys_socket
    .size t_kernel_sys_uname, .-t_kernel_sys_uname
    .size t_kernel_sys_wait4, .-t_kernel_sys_wait4
    .size t_kernel_sys_write, .-t_kernel_sys_write

    .section .note.GNU-stack,"",@progbits

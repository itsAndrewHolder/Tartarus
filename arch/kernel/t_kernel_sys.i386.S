/* @tartarus-asm arch=i386 reason=system calls of the real-kernel init without the C library or OS headers (CP 8.21, Q39b) symbols=t_kernel_sys_chdir,t_kernel_sys_close,t_kernel_sys_dup2,t_kernel_sys_execve,t_kernel_sys_exit,t_kernel_sys_fork,t_kernel_sys_getpid,t_kernel_sys_ioctl,t_kernel_sys_ioctl_int,t_kernel_sys_open,t_kernel_sys_reboot,t_kernel_sys_socket,t_kernel_sys_uname,t_kernel_sys_wait4,t_kernel_sys_write */
/* arch/kernel/t_kernel_sys.i386.S (CP 8.21): the one system-call stub of
 * the real-kernel init on Linux i386, declared in arch/kernel/t_kernel_sys.h.
 * Every symbol is an entry label of the same code, giving it the argument
 * types of one call; nr picks the call (the lane's t_kernel_abi.h).
 * What runs: Linux i386 system call nr through int $0x80 (number in
 *   %eax, arguments in %ebx, %ecx, %edx, %esi); the kernel returns -errno
 *   itself. Clobbers: %eax (the result), %ecx, %edx and the flags; %ebx
 *   and %esi are saved.
 * Result: the kernel's result, or -errno (below 0: the call failed).
 * Why not C: C89 has no syntax for a system call. */
    .text
    .align 4
    .globl t_kernel_sys_chdir
    .type t_kernel_sys_chdir, @function
    .globl t_kernel_sys_close
    .type t_kernel_sys_close, @function
    .globl t_kernel_sys_dup2
    .type t_kernel_sys_dup2, @function
    .globl t_kernel_sys_execve
    .type t_kernel_sys_execve, @function
    .globl t_kernel_sys_exit
    .type t_kernel_sys_exit, @function
    .globl t_kernel_sys_fork
    .type t_kernel_sys_fork, @function
    .globl t_kernel_sys_getpid
    .type t_kernel_sys_getpid, @function
    .globl t_kernel_sys_ioctl
    .type t_kernel_sys_ioctl, @function
    .globl t_kernel_sys_ioctl_int
    .type t_kernel_sys_ioctl_int, @function
    .globl t_kernel_sys_open
    .type t_kernel_sys_open, @function
    .globl t_kernel_sys_reboot
    .type t_kernel_sys_reboot, @function
    .globl t_kernel_sys_socket
    .type t_kernel_sys_socket, @function
    .globl t_kernel_sys_uname
    .type t_kernel_sys_uname, @function
    .globl t_kernel_sys_wait4
    .type t_kernel_sys_wait4, @function
    .globl t_kernel_sys_write
    .type t_kernel_sys_write, @function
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
    pushl %ebx
    pushl %esi
    movl 12(%esp), %eax
    movl 16(%esp), %ebx
    movl 20(%esp), %ecx
    movl 24(%esp), %edx
    movl 28(%esp), %esi
    int $0x80
    popl %esi
    popl %ebx
    ret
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

/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=non_portable profile=c99_strict reason="A C99 slice that calls t_os, so its proof links assembly (CP 9.13d)" */
#ifndef ABA_H
#define ABA_H

// core/t_os brings the assembly.
#include "tartarus.h"
#include "t_os.h"

/* Writes the low byte of v to fd; returns the count of bytes written. */
t_u32 aba_put(const t_os_t *os, t_os_fd_t fd, t_u32 v);

#endif /* ABA_H */

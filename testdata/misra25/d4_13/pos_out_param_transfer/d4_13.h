/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#ifndef D4_13_H
#define D4_13_H

#include "tartarus.h"
#include "t_os.h"

/* Open a log file; on T_OS_OK *out holds the caller's handle to close.
 * @tartarus-resource acquire=d4_13_open_log release=t_os_close ok=T_OS_OK */
t_os_status_t d4_13_open_log(t_os_t *os, t_os_fd_t *out);

#endif

/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#ifndef D4_13_H
#define D4_13_H

#include "tartarus.h"
#include "t_os.h"

/*
 * The log handle pair of this slice:
 * @tartarus-resource acquire=d4_13_open_log release=d4_13_close_log
 */

/* Open the log file of this slice; on T_OS_OK *out holds its handle. */
t_os_status_t d4_13_open_log(t_os_t *os, t_os_fd_t *out);

/* Close the log handle that d4_13_open_log returned. */
t_os_status_t d4_13_close_log(t_os_t *os, t_os_fd_t fd);

/* Write n bytes of buf to a log file the pair opens and closes. */
t_os_status_t d4_13_note(t_os_t *os, const t_u8 *buf, t_u32 n);

#endif

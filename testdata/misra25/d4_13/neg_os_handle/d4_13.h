/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#ifndef D4_13_H
#define D4_13_H

#include "tartarus.h"
#include "t_os.h"

/* Read up to n bytes of the file path into buf; *got counts them. */
t_os_status_t d4_13_load(t_os_t *os, t_bytes_t path, t_u8 *buf, t_u32 n, t_u32 *got);

#endif

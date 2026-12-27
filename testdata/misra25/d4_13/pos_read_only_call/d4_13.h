/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#ifndef D4_13_H
#define D4_13_H

#include "tartarus.h"
#include "t_os.h"

/* Save n bytes of buf to a temporary file, when the handle is a usual one. */
t_os_status_t d4_13_save(t_os_t *os, const t_u8 *buf, t_u32 n);

#endif

/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#ifndef D4_13_H
#define D4_13_H

#include "tartarus.h"
#include "t_os.h"

/* Run entry once on a thread of normal class and wait for it. Only the pool's own
 * start-up may create a thread (Dir 5.3), so this slice plays the pool. */
t_os_status_t t_threads_init(t_os_entry_t entry);

#endif

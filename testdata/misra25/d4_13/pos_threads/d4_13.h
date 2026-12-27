/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#ifndef D4_13_H
#define D4_13_H

#include "tartarus.h"
#include "t_threads.h"

/* Run both tasks on workers of pool and wait for them. */
t_threads_status_t d4_13_both(t_threads_pool_t *pool, t_threads_entry_t one, t_threads_entry_t two);

#endif

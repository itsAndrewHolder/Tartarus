/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef THREAD_CREATE_DIRECT_H
#define THREAD_CREATE_DIRECT_H

#include "tartarus.h"

/* Return zero after creating and joining one POSIX worker, or a pthread error. */
t_i32 thread_create_direct_run(void);

#endif /* THREAD_CREATE_DIRECT_H */

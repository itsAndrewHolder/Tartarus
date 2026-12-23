/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef LOCKDEEP_H
#define LOCKDEEP_H

#include "tartarus_sync.h"

/* Takes both locks in both orders and returns one on success. */
t_i32 lockdeep_run(void);

#endif /* LOCKDEEP_H */

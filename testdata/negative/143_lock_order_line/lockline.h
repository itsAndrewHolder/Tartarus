/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 mutex negative fixture (CP 9.13h)" */
#ifndef LOCKLINE_H
#define LOCKLINE_H

#include "tartarus.h"

/* Takes both locks in both orders and returns one on success. */
t_i32 lockline_run(void);

#endif /* LOCKLINE_H */

/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 mutex negative fixture (CP 9.13h)" */
#ifndef INITDEEP_H
#define INITDEEP_H

#include "tartarus.h"

/* Returns v + 1; its lock is never initialized. */
t_u32 initdeep_run(t_u32 v);

#endif /* INITDEEP_H */

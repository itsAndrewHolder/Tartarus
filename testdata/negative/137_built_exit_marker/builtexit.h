/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef BUILTEXIT_H
#define BUILTEXIT_H

#include "tartarus.h"

/* Returns 1, the exit status of a failed test. */
int builtexit_status(void);

#endif /* BUILTEXIT_H */

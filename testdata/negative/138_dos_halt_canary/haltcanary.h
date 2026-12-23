/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#ifndef HALTCANARY_H
#define HALTCANARY_H

#include "t_os.h"

/* Overwrites the first guard byte behind the scratch buffer, then halts os
 * with status 0; returns the status of a refused halt. */
t_os_status_t haltcanary_run(t_os_t *os);

#endif /* HALTCANARY_H */

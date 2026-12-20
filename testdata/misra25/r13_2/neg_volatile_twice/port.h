/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef PORT_H
#define PORT_H

#include "tartarus.h"

/* Add two samples of one port. */
t_u32 port_sum(const volatile t_u32 *port);

#endif

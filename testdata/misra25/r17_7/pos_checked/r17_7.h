/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef R17_7_H
#define R17_7_H

#include "tartarus.h"
#include <stddef.h>

/* Status codes returned by r17_7 operations. */
typedef enum {
    R17_7_OK = 0,
    R17_7_ERR_RANGE = 1
} r17_7_status_t;

/* Run a fallible step and check every returned status and value. */
r17_7_status_t r17_7_run(t_u32 *out, t_u32 x);

#endif

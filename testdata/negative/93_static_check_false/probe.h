/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef PROBE_H
#define PROBE_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Fixed-width wire header. */
struct t_probe_hdr {
    t_u8 bytes[16];
};

/* Return the length of the wire header in bytes. */
t_u16 probe_size(void);

#ifdef __cplusplus
}
#endif

#endif

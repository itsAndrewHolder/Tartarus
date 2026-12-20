/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */
#ifndef HLB_H
#define HLB_H

#include "tartarus.h"
#include "t_os.h"

/* Returns a + b modulo 2^32 (t_wrap_add_u32). */
t_u32 t_hlb_add(t_u32 a, t_u32 b);

/*
 * Writes n zero bytes (n at most 1) to a new temporary file of os and
 * closes it. ERR_ARG: n above 1, which returns with the file still open
 * (the leak this fixture is for). Otherwise the status of the open or the
 * write.
 */
t_os_status_t t_hlb_probe(t_os_t *os, t_u32 n);

#endif /* HLB_H */

/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */
#ifndef TP_H
#define TP_H

#include "tartarus.h"

/* Returns a + b modulo 2^32 (t_wrap_add_u32). */
t_u32 t_tp_add(t_u32 a, t_u32 b);

/*
 * Returns 3 when sum is 5 (what t_tp_add(2U, 3U) must give) and 1
 * otherwise: the status the halting test program ends the process with.
 */
t_u8 t_tp_status(t_u32 sum);

#endif /* TP_H */

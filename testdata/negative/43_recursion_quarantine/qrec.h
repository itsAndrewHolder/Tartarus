#ifndef QREC_H
#define QREC_H

#include "tartarus.h"

/* Process-id parity walk; quarantine is no exemption from the recursion ban. */
t_u32 qrec_depth(t_u32 n);
t_u32 qrec_even(t_u32 n);
t_u32 qrec_odd(t_u32 n);

#endif /* QREC_H */

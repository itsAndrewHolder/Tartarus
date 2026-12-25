/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="Orders of C11 atomic operations (CP 9.13l)" */
#ifndef C11WORD_H
#define C11WORD_H

#include <stdatomic.h>
#include "tartarus.h"

/* Store next in both words; return the value before in the first. */
t_u32 c11word_ordered(t_u32 next);
/* Read the words in ways that no order protects. */
t_u32 c11word_plain(memory_order order);

#endif /* C11WORD_H */

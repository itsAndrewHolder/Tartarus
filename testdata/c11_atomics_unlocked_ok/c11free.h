/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="Operations of <stdatomic.h> without a lock (CP 9.13l)" */
#ifndef C11FREE_H
#define C11FREE_H

#include "tartarus.h"

// C11 only.

/* Uses each atomic operation once; 1 when the word ends as it must. */
t_u32 c11free_run(t_u32 v);

/* Takes the flag for a moment: 1 when it was free. */
t_u32 c11free_flag(void);

/* 1 when the word ends as it must after both. */
t_u32 c11free_word(void);

#endif /* C11FREE_H */

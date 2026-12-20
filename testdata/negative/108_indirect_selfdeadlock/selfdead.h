/* @tartarus-file version=0.3.0 schema=1 env=hosted mem=no_alloc */
#ifndef SELFDEAD_H
#define SELFDEAD_H

#include "tartarus_sync.h"

/* Exercise the nested acquisition and return one on success. */
t_i32 selfdead_run(void);

#endif /* SELFDEAD_H */

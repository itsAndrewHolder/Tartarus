#ifndef THREADS_QUARANTINE_H
#define THREADS_QUARANTINE_H

#include "tartarus.h"

/* Return zero if the joined worker returns its argument, a pthread error or -1 otherwise. */
t_i32 threads_quarantine_run(void);

#endif /* THREADS_QUARANTINE_H */

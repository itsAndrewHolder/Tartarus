/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#ifndef THREAD_CREATE_LATE_H
#define THREAD_CREATE_LATE_H

#include "tartarus.h"
#include "t_os.h"

/* Simulate a late start and return the OS creation or join status. */
t_os_status_t t_threads_start(void);

#endif /* THREAD_CREATE_LATE_H */

/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#ifndef HOST_CAT_H
#define HOST_CAT_H

#include "t_host.h"

/* Copy one file to stdout, or print the guest banner on UART; returns the exit code. */
t_u8 host_cat_run(t_i32 argc, char *const argv[], t_bytes_mut_t buf);

#endif

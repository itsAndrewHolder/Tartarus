/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#ifndef HOST_CAT_H
#define HOST_CAT_H

#include "t_host.h"

/* Copy one file to stdout, or print the guest banner on UART. */
int host_cat_run(int argc, char *const argv[], t_bytes_mut_t buf);

#endif

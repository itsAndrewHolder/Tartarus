/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#ifndef T_SD_H
#define T_SD_H

#include "t_page.h"

/* The number of pages the fixture's spill workload asks for. */
t_u32 t_sd_pages(void);

#endif

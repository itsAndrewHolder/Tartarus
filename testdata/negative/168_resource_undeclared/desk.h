/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef DESK_H
#define DESK_H

#include "tartarus.h"

enum { DESK_DRAWERS = 4 };

/* DESK_FULL: every drawer is in use. DESK_ERR_ARG: a null pointer, or a drawer not in use. */
typedef enum { DESK_OK = 0, DESK_FULL = 1, DESK_ERR_ARG = 2 } desk_status_t;

/* Bit n of used is set while drawer n is in use. */
typedef struct {
    t_u32 used;
} desk_t;

/* Take a free drawer and write its number to *drawer. */
desk_status_t desk_open(desk_t *d, t_u32 *drawer);

/* Give the drawer back. No declaration says that it belongs to desk_open,
 * so nobody would hear of a drawer that a caller forgets to give back. */
desk_status_t desk_close(desk_t *d, t_u32 drawer);

#endif /* DESK_H */

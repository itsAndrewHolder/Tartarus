/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "ppbody.h"

static t_u8 *t_alloc_buffer(void);

/* The defect: an object-like macro whose body calls a function. */
#define T_BUF t_alloc_buffer()

static t_u8 *t_alloc_buffer(void)
{
    return t_canary_scratch();
}

t_u8 ppbody_first(void)
{
    const t_u8 *buf = T_BUF;
    t_assert(buf != NULL);
    return buf[0];
}

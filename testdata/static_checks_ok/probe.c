/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "probe.h"

t_u16 probe_size(void)
{
    return (t_u16)sizeof(struct t_probe_hdr);
}

/* CP 2.10 probe: stand-in for probe_float.c on a lane whose link has no
 * floating-point library. doctor links it only after the full probe failed
 * to link there, and records that link error as the evidence. */
#include "probe_ext.h"

void probe_float(int big)
{
    (void)big;
    t_emit_u32("float_available", 0UL);
}

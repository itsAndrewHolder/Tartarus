#ifndef PROBE_EXT_H
#define PROBE_EXT_H

#include "tartarus.h"

extern t_i32 t_probe_extern_name_signif_ab_a;
extern t_i32 t_probe_extern_name_signif_ab_b;
extern t_i32 t_probe_extern_name_signif_ab_B;

t_u32 probe_offset(const void *base, const void *member);
void probe_float(int big);

#endif /* PROBE_EXT_H */

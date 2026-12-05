/* CP 2.10 implementation-defined profile probe, second translation unit.
 * Three external objects whose names are 31 characters long and differ
 * only in character 31; the last two differ only in letter case. If the
 * toolchain kept fewer significant characters, or folded case, the link
 * fails or the values alias. */
#include "probe_ext.h"

t_i32 t_probe_extern_name_signif_ab_a = 11L;
t_i32 t_probe_extern_name_signif_ab_b = 22L;
t_i32 t_probe_extern_name_signif_ab_B = 33L;

t_u32 probe_offset(const void *base, const void *member)
{
    return (t_u32)((const char *)member - (const char *)base);
}

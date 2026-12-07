/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=explicit_allocator compliance=non_portable profile=gnu11_linux reason="Tier 3 gnu11_linux negative fixture for -fanalyzer double-free" */
#include "g11df.h"
#include <stdlib.h>

t_u32 g11df_bug(t_u32 n) {
    t_u32 *p = (t_u32 *)malloc(sizeof(t_u32));
    T_ASSERT(n < 100U);
    if (p == NULL) {
        return 0U;
    }
    *p = n;
    free(p);
    free(p);
    return n;
}

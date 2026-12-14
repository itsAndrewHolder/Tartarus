/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c23_strict reason="C23 tagged-union negative fixture" */
#include "tu.h"

t_u32 tu_run(const tu_c23_var_t *vp)
{
    t_assert(vp != nullptr);
    if (vp == nullptr) {
        return 0U;
    }
    typeof_unqual(*vp) local_v = *vp;
    return local_v.u.as_u32;
}

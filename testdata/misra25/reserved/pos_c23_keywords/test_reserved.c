/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c23_strict reason="C23 keyword parse smoke" */
#include "reserved.h"

int main(void)
{
    const t_u32 value = reserved_value(nullptr);

    t_assert(value == RESERVED_FALLBACK);
    return (value == RESERVED_FALLBACK) ? 0 : 1;
}

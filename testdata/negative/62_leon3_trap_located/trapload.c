#include "trapload.h"

t_u32 trapload_read(const void *raw_ptr)
{
    const volatile t_u32 *wp;
    T_ASSERT(raw_ptr != NULL);
    wp = (const volatile t_u32 *)raw_ptr;
    return *wp;
}

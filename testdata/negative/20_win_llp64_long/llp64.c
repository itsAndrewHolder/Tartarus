#include "llp64.h"

unsigned long llp64_addr(const void *p)
{
    t_assert(p != NULL);
    return (unsigned long)p;
}

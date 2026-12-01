#include "llp64.h"

unsigned long llp64_addr(const void *p)
{
    T_ASSERT(p != NULL);
    return (unsigned long)p;
}

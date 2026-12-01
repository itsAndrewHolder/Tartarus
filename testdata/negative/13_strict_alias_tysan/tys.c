#include "tys.h"
int tys_read(void *ptr)
{
    int *ip;
    T_ASSERT(ptr != NULL);
    ip = (int *)ptr;
    return *ip;
}

#include "tys.h"
int tys_read(void *ptr)
{
    int *ip;
    t_assert(ptr != NULL);
    ip = (int *)ptr;
    return *ip;
}

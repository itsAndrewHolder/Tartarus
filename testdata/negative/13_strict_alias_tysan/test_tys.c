#include "tys.h"
int main(void)
{
    float f = 1.5f;
    return tys_read(&f) != 0 ? 0 : 1;
}

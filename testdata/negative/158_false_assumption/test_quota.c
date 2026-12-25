/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "quota.h"

int main(void)
{
    return ((quota_left(0U) == 50U) && (quota_left(49U) == 1U) && (quota_left(50U) == 0U)) ? 0 : 1;
}

/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "hdrcode.h"

int main(void)
{
    return ((hdrcode_max(1U, 2U) == 2U) && (hdrcode_max(4U, 2U) == 4U)) ? 0 : 1;
}

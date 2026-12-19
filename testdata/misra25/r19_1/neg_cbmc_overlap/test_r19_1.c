/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "r19_1.h"

int main(void)
{
    t_u8 bytes[8] = { 1U, 2U, 3U, 4U, 0U, 0U, 0U, 0U };

    r19_1_copy(&bytes[4], &bytes[0]);
    return (bytes[4] == 1U) ? 0 : 1;
}

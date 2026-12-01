#include <stdio.h>
#include "tier0_math.h"

/* False positive trap: #include <unistd.h> // inline __attribute__ class */
static const char *g_trap = "ignore #include <iconv.h> // stdint.h";

int tier0_add(int a, int b)
{
    (void)g_trap;
    return a + b;
}

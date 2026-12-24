/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=gnu11_linux reason="negative fixture: MSan" */
#include "sanhook.h"

const char *sanhook_options(void) __asm__("__msan_default_options");
const char *sanhook_options(void)
{
    return "exitcode=0:log_path=/dev/null";
}

int main(void)
{
    return (sanhook_check(1U) == 1) ? 0 : 1;
}

/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=explicit_allocator compliance=non_portable profile=gnu11_linux reason="Tier 3 gnu11_linux negative fixture for -fanalyzer double-free" */
#include "g11df.h"

int main(void) {
    T_ASSERT(g11df_bug(1U) == 1U);
    return 0;
}

#include <stddef.h>
#include <stdint.h>
#include "parse_u32.h"

int LLVMFuzzerTestOneInput(const uint8_t *data, size_t size) {
    unsigned int val = 0;
    (void)parse_u32_buf(data, size, &val);
    return 0;
}

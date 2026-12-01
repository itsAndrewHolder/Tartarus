// Modern C99/C11 constructs only -> Tier 1A extract_core
#include <stdint.h>
#include <stdbool.h>

struct pt_s {
    uint32_t x;
    uint32_t y;
};

static inline uint32_t pt_sum(void) {
    struct pt_s p = { .x = 1U, .y = 2U };
    return p.x + p.y;
}

#include <stdio.h>
#include "core.h"
#include "modern.hpp"
#include "legacy98.hpp"

int main(void) {
    if (core_add(3, 4) != 7) {
        fprintf(stderr, "core_add failed\n");
        return 1;
    }
    if (modern_double(5) != 10) {
        fprintf(stderr, "modern_double failed\n");
        return 1;
    }
    if (legacy98_scale(4) != 12) {
        fprintf(stderr, "legacy98_scale failed\n");
        return 1;
    }
    return 0;
}

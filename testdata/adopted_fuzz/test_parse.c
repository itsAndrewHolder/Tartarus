#include <stdio.h>
#include "parse_u32.h"

int main(void) {
    unsigned int v = 0;
    const unsigned char ok[] = "12345";
    const unsigned char bad[] = "12a4";
    if (parse_u32_buf(ok, 5, &v) != 0 || v != 12345U) {
        fprintf(stderr, "parse ok failed: v=%u\n", v);
        return 1;
    }
    if (parse_u32_buf(bad, 4, &v) == 0) {
        fprintf(stderr, "parse bad unexpectedly succeeded\n");
        return 1;
    }
    if (parse_u32_buf(ok, 0, &v) == 0) {
        fprintf(stderr, "parse empty unexpectedly succeeded\n");
        return 1;
    }
    return 0;
}

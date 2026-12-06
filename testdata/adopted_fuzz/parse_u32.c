#include "parse_u32.h"
#include <limits.h>

int parse_u32_buf(const unsigned char *buf, size_t len, unsigned int *out) {
    unsigned int acc = 0;
    if (!buf || !out || len == 0) {
        return -1;
    }
    for (size_t i = 0; i < len; i++) {
        unsigned char c = buf[i];
        if (c < (unsigned char)'0' || c > (unsigned char)'9') {
            return -1;
        }
        unsigned int digit = (unsigned int)(c - (unsigned char)'0');
        if (acc > (UINT_MAX - digit) / 10U) {
            return -2;
        }
        acc = acc * 10U + digit;
    }
    *out = acc;
    return 0;
}

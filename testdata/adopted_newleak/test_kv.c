#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "kv_scan.h"

static int check_scan(const char *input, size_t cap, int want) {
    kv_field_t *fields = (kv_field_t *)calloc(cap, sizeof(kv_field_t));
    int n;
    if (!fields) {
        return 1;
    }
    n = kv_scan(input, strlen(input), fields, cap);
    free(fields);
    if (n != want) {
        fprintf(stderr, "scan %s: got %d, want %d\n", input, n, want);
        return 1;
    }
    return 0;
}

int main(void) {
    if (check_scan("user=alice;ok=1;;mode=fast", 8, 3) != 0) {
        return 1;
    }
    if (check_scan("a=1;b=2;c=3", 2, KV_ERR_ROOM) != 0) {
        return 1;
    }
    if (check_scan("a=1;broken", 8, KV_ERR_SHAPE) != 0) {
        return 1;
    }
    /* Deliberate single leak beyond the zero-leak baseline (CP 4.10 fixture). */
    kv_field_t *leaked = (kv_field_t *)calloc(4, sizeof(kv_field_t));
    if (!leaked) {
        return 1;
    }
    leaked[0].key_len = 1;
    if (leaked[0].key_len != 1) {
        return 1;
    }
    return 0;
}

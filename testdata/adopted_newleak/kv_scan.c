#include <string.h>
#include "kv_scan.h"

static int kv_close(const char *text, size_t from, size_t to, kv_field_t *f) {
    size_t eq = from;
    while (eq < to && text[eq] != '=') {
        eq++;
    }
    if (eq == to || eq == from) {
        return KV_ERR_SHAPE;
    }
    f->key_at = from;
    f->key_len = eq - from;
    f->val_at = eq + 1;
    f->val_len = to - (eq + 1);
    return 0;
}

int kv_scan(const char *text, size_t len, kv_field_t *out, size_t cap) {
    size_t at = 0;
    size_t used = 0;
    while (at < len) {
        size_t end = at;
        while (end < len && text[end] != ';') {
            end++;
        }
        if (end > at) {
            if (used == cap) {
                return KV_ERR_ROOM;
            }
            if (kv_close(text, at, end, &out[used]) != 0) {
                return KV_ERR_SHAPE;
            }
            used++;
        }
        at = end + 1;
    }
    return (int)used;
}

int kv_find(const char *text, const kv_field_t *fields, int count,
            const char *key, size_t key_len) {
    int i;
    for (i = 0; i < count; i++) {
        if (fields[i].key_len == key_len &&
            memcmp(text + fields[i].key_at, key, key_len) == 0) {
            return i;
        }
    }
    return -1;
}

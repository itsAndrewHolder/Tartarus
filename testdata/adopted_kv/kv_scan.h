#ifndef KV_SCAN_H
#define KV_SCAN_H

#include <stddef.h>

/* One key=value field located inside a caller-owned buffer. */
typedef struct {
    size_t key_at;
    size_t key_len;
    size_t val_at;
    size_t val_len;
} kv_field_t;

/* Scan "k=v;k=v" into at most cap fields. Returns the field count,
 * KV_ERR_ROOM when cap is too small, KV_ERR_SHAPE on a field without '='. */
enum { KV_ERR_ROOM = -1, KV_ERR_SHAPE = -2 };

int kv_scan(const char *text, size_t len, kv_field_t *out, size_t cap);
int kv_find(const char *text, const kv_field_t *fields, int count,
            const char *key, size_t key_len);

#endif

/*
 * Host driver for TestCursorReaderRecords (CP 7.9): core/t_str's cursor
 * reader parses binary record sequences the way a program would have read
 * them through fmemopen. The format: a big-endian 32-bit magic
 * 0x54535452 ("TSTR"), a little-endian 16-bit record count, then per
 * record a 1-byte tag, a little-endian 16-bit payload length, the payload,
 * and a big-endian 32-bit sum of the payload bytes. The driver prints
 * "key value" lines the Go test checks:
 *   fixed   - one known file of 3 records: magic, count, each tag, length,
 *             payload sum and checksum, and that the cursor ends exactly at
 *             the end (remaining 0, a further read_u8 is RANGE);
 *   random  - 2000 files of 0..12 records with random tags, lengths 0..40
 *             and payloads, written with a plain byte writer and parsed with
 *             the cursor; every field must match what was written;
 *   trunc   - every proper prefix of a 5-record file: the parse must stop
 *             with RANGE at the first field that does not fit, never read
 *             past the prefix (each prefix is copied to the end of a
 *             malloc'd block of exactly its size, so ASan would see an
 *             overrun) and report the records that did fit.
 */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "t_str.h"

void t_assert(t_bool ok)
{
    if (!ok) {
        abort();
    }
}

void t_hot_assert(t_bool ok)
{
    t_assert(ok);
}

void t_emit_u32(const char *tag, t_u32 val)
{
    (void)tag;
    (void)val;
}

/* Largest file the driver builds. */
#define FILE_CAP 4096

static unsigned long lcg_state = 1UL;

/* Next pseudo-random value in 0..n-1 from the high bits of an LCG. */
static unsigned lcg(unsigned n)
{
    lcg_state = (lcg_state * 1103515245UL + 12345UL) & 0xFFFFFFFFUL;
    return (unsigned)((lcg_state >> 16) % (unsigned long)n);
}

/* One record as written. */
typedef struct {
    unsigned tag;
    unsigned len;
    unsigned char payload[64];
} rec_t;

/* Append the plain byte encoding of the records to f; returns the size. */
static unsigned write_file(unsigned char *f, const rec_t *r, unsigned n)
{
    unsigned p = 0U;
    unsigned i;
    unsigned k;
    unsigned long sum;

    f[p++] = 0x54U;
    f[p++] = 0x53U;
    f[p++] = 0x54U;
    f[p++] = 0x52U;
    f[p++] = (unsigned char)(n & 0xFFU);
    f[p++] = (unsigned char)((n >> 8) & 0xFFU);
    for (i = 0U; i < n; ++i) {
        f[p++] = (unsigned char)r[i].tag;
        f[p++] = (unsigned char)(r[i].len & 0xFFU);
        f[p++] = (unsigned char)((r[i].len >> 8) & 0xFFU);
        sum = 0UL;
        for (k = 0U; k < r[i].len; ++k) {
            f[p++] = r[i].payload[k];
            sum += r[i].payload[k];
        }
        f[p++] = (unsigned char)((sum >> 24) & 0xFFUL);
        f[p++] = (unsigned char)((sum >> 16) & 0xFFUL);
        f[p++] = (unsigned char)((sum >> 8) & 0xFFUL);
        f[p++] = (unsigned char)(sum & 0xFFUL);
    }
    return p;
}

/*
 * Parse the file at buf (size bytes) with the cursor into out (at most
 * max records). Returns the number of complete records read; *status is
 * T_STR_OK when the whole file parsed and ended exactly, else the status of
 * the first read that failed (or 99 for a bad magic or checksum).
 */
static unsigned parse_file(const unsigned char *buf, unsigned size, rec_t *out, unsigned max, int *status)
{
    t_str_cursor_t c;
    t_bytes_t v;
    t_bytes_t pay;
    t_u32 magic = 0U;
    t_u16 count = 0U;
    t_u8 tag = 0U;
    t_u16 len = 0U;
    t_u32 sum = 0U;
    t_u32 rem = 0U;
    t_u8 extra = 0U;
    unsigned long mine;
    unsigned i;
    unsigned k;
    t_str_status_t st;

    *status = 0;
    if (t_str_view(buf, (t_u32)size, &v) != T_STR_OK || t_str_cur_init(&c, v) != T_STR_OK) {
        *status = 98;
        return 0U;
    }
    st = t_str_cur_read_be32(&c, &magic);
    if (st != T_STR_OK) {
        *status = (int)st;
        return 0U;
    }
    if (magic != 0x54535452UL) {
        *status = 99;
        return 0U;
    }
    st = t_str_cur_read_le16(&c, &count);
    if (st != T_STR_OK) {
        *status = (int)st;
        return 0U;
    }
    for (i = 0U; i < (unsigned)count; ++i) {
        st = t_str_cur_read_u8(&c, &tag);
        if (st == T_STR_OK) {
            st = t_str_cur_read_le16(&c, &len);
        }
        if (st == T_STR_OK) {
            st = t_str_cur_read_bytes(&c, (t_u32)len, &pay);
        }
        if (st == T_STR_OK) {
            st = t_str_cur_read_be32(&c, &sum);
        }
        if (st != T_STR_OK) {
            *status = (int)st;
            return i;
        }
        mine = 0UL;
        for (k = 0U; k < pay.len; ++k) {
            mine += pay.ptr[k];
        }
        if (mine != (unsigned long)sum || i >= max || pay.len > 64U) {
            *status = 99;
            return i;
        }
        out[i].tag = tag;
        out[i].len = pay.len;
        if (pay.len > 0U) {
            memcpy(out[i].payload, pay.ptr, pay.len);
        }
    }
    if (t_str_cur_remaining(&c, &rem) != T_STR_OK || rem != 0U
        || t_str_cur_read_u8(&c, &extra) != T_STR_RANGE) {
        *status = 97;
    }
    return (unsigned)count;
}

/* 1 when the n records a and b are equal. */
static int same_records(const rec_t *a, const rec_t *b, unsigned n)
{
    unsigned i;

    for (i = 0U; i < n; ++i) {
        if (a[i].tag != b[i].tag || a[i].len != b[i].len
            || (a[i].len > 0U && memcmp(a[i].payload, b[i].payload, a[i].len) != 0)) {
            return 0;
        }
    }
    return 1;
}

/* Fill n random records. */
static void random_records(rec_t *r, unsigned n)
{
    unsigned i;
    unsigned k;

    for (i = 0U; i < n; ++i) {
        r[i].tag = lcg(256U);
        r[i].len = lcg(41U);
        for (k = 0U; k < r[i].len; ++k) {
            r[i].payload[k] = (unsigned char)lcg(256U);
        }
    }
}

static int mode_fixed(void)
{
    static const unsigned char file[] = {
        0x54, 0x53, 0x54, 0x52, 0x03, 0x00,
        0x07, 0x02, 0x00, 0xFF, 0x01, 0x00, 0x00, 0x01, 0x00,
        0x2A, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
        0x80, 0x03, 0x00, 0x10, 0x20, 0x30, 0x00, 0x00, 0x00, 0x60
    };
    rec_t r[4];
    int status = 0;
    unsigned n;
    unsigned i;
    unsigned k;
    unsigned long sum;

    n = parse_file(file, (unsigned)sizeof(file), r, 4U, &status);
    printf("fixed_status %d\n", status);
    printf("fixed_records %u\n", n);
    for (i = 0U; i < n; ++i) {
        sum = 0UL;
        for (k = 0U; k < r[i].len; ++k) {
            sum += r[i].payload[k];
        }
        printf("fixed_%u %u/%u/%lu\n", i, r[i].tag, r[i].len, sum);
    }
    return 0;
}

static int mode_random(void)
{
    static unsigned char file[FILE_CAP];
    static rec_t want[12];
    static rec_t got[12];
    unsigned files = 0U;
    unsigned records = 0U;
    unsigned bad = 0U;
    unsigned f;
    unsigned n;
    unsigned size;
    unsigned parsed;
    unsigned char *copy;
    int status;

    lcg_state = 7UL;
    for (f = 0U; f < 2000U; ++f) {
        n = lcg(13U);
        random_records(want, n);
        size = write_file(file, want, n);
        copy = (unsigned char *)malloc(size);
        if (copy == NULL) {
            return 1;
        }
        memcpy(copy, file, size);
        parsed = parse_file(copy, size, got, 12U, &status);
        free(copy);
        if (status != 0 || parsed != n || !same_records(want, got, n)) {
            bad++;
        }
        files++;
        records += n;
    }
    printf("random_files %u\n", files);
    printf("random_records %u\n", records);
    printf("random_bad %u\n", bad);
    return 0;
}

static int mode_trunc(void)
{
    static unsigned char file[FILE_CAP];
    static rec_t want[5];
    static rec_t got[5];
    unsigned ends[6];
    unsigned size;
    unsigned cut;
    unsigned fit;
    unsigned parsed;
    unsigned bad = 0U;
    unsigned ran = 0U;
    unsigned i;
    unsigned char *copy;
    int status;

    lcg_state = 3UL;
    random_records(want, 5U);
    size = write_file(file, want, 5U);
    /* ends[i] = offset just past record i - 1 (ends[0] = header end). */
    ends[0] = 6U;
    for (i = 0U; i < 5U; ++i) {
        ends[i + 1U] = ends[i] + 1U + 2U + want[i].len + 4U;
    }
    if (ends[5] != size) {
        return 1;
    }
    for (cut = 0U; cut < size; ++cut) {
        copy = (unsigned char *)malloc(cut == 0U ? 1U : cut);
        if (copy == NULL) {
            return 1;
        }
        memcpy(copy, file, cut);
        parsed = parse_file(copy, cut, got, 5U, &status);
        free(copy);
        fit = 0U;
        for (i = 1U; i <= 5U; ++i) {
            if (ends[i] <= cut) {
                fit = i;
            }
        }
        if (status != (int)T_STR_RANGE || parsed != fit || !same_records(want, got, fit)) {
            bad++;
        }
        ran++;
    }
    printf("trunc_cases %u\n", size);
    printf("trunc_ran %u\n", ran);
    printf("trunc_bad %u\n", bad);
    return 0;
}

int main(int argc, char **argv)
{
    if (argc != 2) {
        return 2;
    }
    if (strcmp(argv[1], "fixed") == 0) {
        return mode_fixed();
    }
    if (strcmp(argv[1], "random") == 0) {
        return mode_random();
    }
    if (strcmp(argv[1], "trunc") == 0) {
        return mode_trunc();
    }
    return 2;
}

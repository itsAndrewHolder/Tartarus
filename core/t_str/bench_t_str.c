/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_str.h"
#include "tartarus_bench.h"

/*
 * View and cursor throughput (CP 7.9): each iteration splits a 64-byte
 * comma-separated line into its 8 fields, trims each field and compares it
 * with a key (eq and starts_with), finds a 4-byte needle in the line, then
 * reads a 64-byte buffer of 8 records (u8 tag, le16 length, 5 payload
 * bytes) with the cursor. 128 bytes per iteration.
 */

/* Fields in the line, records in the buffer, bytes per record. */
enum { BENCH_FIELDS = 8, BENCH_RECORD_COUNT = 8, BENCH_REC_BYTES = 8 };

/* Bytes per iteration: the line and the record buffer. */
enum { BENCH_LINE_BYTES = 64, BENCH_BUF = 64 };

/* The line: 8 fields of 7 bytes (1 space, 5 letters, 1 space) plus commas. */
static const t_u8 bench_line[BENCH_LINE_BYTES] = {
    0x20U, 0x61U, 0x6CU, 0x70U, 0x68U, 0x61U, 0x20U, 0x2CU,
    0x20U, 0x62U, 0x72U, 0x61U, 0x76U, 0x6FU, 0x20U, 0x2CU,
    0x20U, 0x63U, 0x68U, 0x61U, 0x72U, 0x6CU, 0x20U, 0x2CU,
    0x20U, 0x64U, 0x65U, 0x6CU, 0x74U, 0x61U, 0x20U, 0x2CU,
    0x20U, 0x65U, 0x63U, 0x68U, 0x6FU, 0x73U, 0x20U, 0x2CU,
    0x20U, 0x66U, 0x6FU, 0x78U, 0x65U, 0x73U, 0x20U, 0x2CU,
    0x20U, 0x67U, 0x6FU, 0x6CU, 0x66U, 0x73U, 0x20U, 0x2CU,
    0x20U, 0x68U, 0x6FU, 0x74U, 0x65U, 0x6CU, 0x20U, 0x20U
};

/* The key "delta" and the needle "golf". */
static const t_u8 bench_key[5] = { 0x64U, 0x65U, 0x6CU, 0x74U, 0x61U };
static const t_u8 bench_needle[4] = { 0x67U, 0x6FU, 0x6CU, 0x66U };

/* Split, trim and compare the line; returns the number of matching fields. */
static t_u32 bench_line_pass(t_bytes_t line, t_bytes_t key, t_bytes_t needle)
{
    t_str_split_t sp;
    t_bytes_t piece;
    t_bytes_t field;
    t_bool eq = T_FALSE;
    t_bool sw = T_FALSE;
    t_u32 hits = 0U;
    t_u32 pos = 0U;
    t_u32 k;

    t_assert((t_str_split_init(&sp, line, 0x2CU) == T_STR_OK) ? T_TRUE : T_FALSE);
    for (k = 0U; k < (t_u32)BENCH_FIELDS; ++k) {
        t_assert((t_str_split_next(&sp, &piece) == T_STR_OK) ? T_TRUE : T_FALSE);
        t_assert((t_str_trim(piece, &field) == T_STR_OK) ? T_TRUE : T_FALSE);
        (void)t_str_eq(field, key, &eq);
        (void)t_str_starts_with(field, key, &sw);
        hits += ((eq == T_TRUE) ? 1U : 0U) + ((sw == T_TRUE) ? 1U : 0U);
    }
    t_assert((t_str_find(line, needle, &pos) == T_STR_OK) ? T_TRUE : T_FALSE);
    return hits + pos;
}

/* Read every record of buf with the cursor; returns the sum of the tags and lengths. */
static t_u32 bench_records(t_bytes_t buf)
{
    t_str_cursor_t c;
    t_bytes_t payload;
    t_u8 tag = 0U;
    t_u16 len = 0U;
    t_u32 sum = 0U;
    t_u32 k;

    t_assert((t_str_cur_init(&c, buf) == T_STR_OK) ? T_TRUE : T_FALSE);
    for (k = 0U; k < (t_u32)BENCH_RECORD_COUNT; ++k) {
        t_assert((t_str_cur_read_u8(&c, &tag) == T_STR_OK) ? T_TRUE : T_FALSE);
        t_assert((t_str_cur_read_le16(&c, &len) == T_STR_OK) ? T_TRUE : T_FALSE);
        t_assert((t_str_cur_read_bytes(&c, (t_u32)len, &payload) == T_STR_OK) ? T_TRUE : T_FALSE);
        sum += (t_u32)tag + payload.len;
    }
    return sum;
}

static void bench_work(void *ctx, t_u32 count)
{
    static t_u8 recs[BENCH_BUF];
    t_bytes_t line;
    t_bytes_t key;
    t_bytes_t needle;
    t_bytes_t rbuf;
    t_u32 i;
    t_u32 k;
    t_u32 acc = 0U;

    (void)ctx;
    for (k = 0U; k < (t_u32)BENCH_RECORD_COUNT; ++k) {
        recs[k * (t_u32)BENCH_REC_BYTES] = (t_u8)(k & 0xFFU);
        t_le16_write(&recs[(k * (t_u32)BENCH_REC_BYTES) + 1U], (t_u16)5U);
    }
    t_assert((t_str_view(bench_line, (t_u32)BENCH_LINE_BYTES, &line) == T_STR_OK)
             ? T_TRUE : T_FALSE);
    t_assert((t_str_view(bench_key, 5U, &key) == T_STR_OK) ? T_TRUE : T_FALSE);
    t_assert((t_str_view(bench_needle, 4U, &needle) == T_STR_OK) ? T_TRUE : T_FALSE);
    t_assert((t_str_view(recs, (t_u32)BENCH_BUF, &rbuf) == T_STR_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < count; ++i) {
        acc = bench_line_pass(line, key, needle);
        t_assert((acc == (2U + 49U)) ? T_TRUE : T_FALSE);
        acc = bench_records(rbuf);
        t_assert((acc == (28U + 40U)) ? T_TRUE : T_FALSE);
    }
}

int main(void)
{
    enum { SAMPLE_COUNT = 21 };
    static t_u32 samples[SAMPLE_COUNT];
    const t_bench_config config = {
        &bench_work, (t_u32)20000UL, (t_u32)4U, (t_u32)(20000UL * 128UL)
    };
    t_bench_result result;

    if (!t_bench_run(&config, NULL, samples, (t_u32)SAMPLE_COUNT, &result)) {
        return 1;
    }
    return t_bench_emit("str", &result) ? 0 : 1;
}

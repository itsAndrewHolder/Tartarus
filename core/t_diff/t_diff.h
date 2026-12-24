/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#ifndef T_DIFF_H
#define T_DIFF_H

#include "tartarus.h"

/* Comparison status codes returned by t_diff_compare_traces and t_diff_count_events. */
typedef enum t_diff_status_e {
    T_DIFF_OK = 0,
    T_DIFF_ERR_ARG = -1,
    T_DIFF_ERR_EXIT_CODE = -2,
    T_DIFF_ERR_COUNT = -3,
    T_DIFF_ERR_MISMATCH = -4
} t_diff_status_t;

/* Byte slice [offset .. offset + len) identifying one trimmed T_DIFF: line. */
typedef struct t_diff_span_s {
    t_u32 offset;
    t_u32 len;
} t_diff_span_t;

/* Deterministic execution output buffer and process exit code for one target. */
typedef struct t_diff_trace_s {
    const t_u8 *buf;
    t_u32 len;
    t_i32 exit_code;
} t_diff_trace_t;

/* Structured trace comparison report with mismatch index and differing spans.
 * The two event counts end with the first difference. */
typedef struct t_diff_result_s {
    t_i32 status;
    t_i32 ref_exit;
    t_i32 cand_exit;
    t_u32 ref_events;
    t_u32 cand_events;
    t_u32 mismatch_index;
    t_diff_span_t ref_span;
    t_diff_span_t cand_span;
} t_diff_result_t;

/*
 * Scan buf[0..len) starting at *cursor for the next trimmed "T_DIFF:" line.
 * Normalizes \r\n, \r, and \n line endings and trims leading/trailing spaces
 * and horizontal tabs. Advances *cursor strictly forward and writes the
 * matching span into *out_span on success, returning T_TRUE.
 */
t_bool t_diff_next_event(const t_u8 *buf,
                         t_u32 len,
                         t_u32 *cursor,
                         t_diff_span_t *out_span);

/*
 * Count all trimmed "T_DIFF:" lines in buf[0..len) and write to *out_count.
 * Returns T_DIFF_OK on success or T_DIFF_ERR_ARG if inputs are invalid.
 */
t_i32 t_diff_count_events(const t_u8 *buf, t_u32 len, t_u32 *out_count);

/*
 * Compare two T_DIFF spans byte-for-byte across two traces.
 * Returns T_TRUE if both spans are valid within their buffers and identical.
 * A trace of length 0 may have a NULL buf, here and below.
 */
t_bool t_diff_spans_equal(const t_diff_trace_t *a,
                          t_diff_span_t sa,
                          const t_diff_trace_t *b,
                          t_diff_span_t sb);

/*
 * Compare a reference trace against a candidate trace in lockstep.
 * Checks exit codes first, then compares every T_DIFF: event in order.
 * Returns T_DIFF_OK on exact match or a negative T_DIFF_ERR_* code.
 */
t_i32 t_diff_compare_traces(const t_diff_trace_t *ref_trace,
                            const t_diff_trace_t *cand_trace,
                            t_diff_result_t *out_res);

#endif /* T_DIFF_H */

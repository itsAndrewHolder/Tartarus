/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#ifndef T_PCHECK_H
#define T_PCHECK_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Maximum permitted source line length in columns (excluding line endings). */
#define T_PCHECK_MAX_LINE_LEN 100U

/* Hygiene and preprocessor finding kind codes emitted by t_pcheck. */
typedef enum t_pcheck_kind_e {
    T_PCHECK_KIND_NONE = 0,
    T_PCHECK_KIND_PROVENANCE_STAMP = 1,
    T_PCHECK_KIND_LINE_LEN = 2,
    T_PCHECK_KIND_PRAGMA_PACK = 3,
    T_PCHECK_KIND_PRAGMA_ONCE = 4,
    T_PCHECK_KIND_UNDEF = 5,
    T_PCHECK_KIND_HEADER_GUARD = 6,
    T_PCHECK_KIND_HEADER_EXTERN_C = 7,
    T_PCHECK_KIND_PUBLIC_DOC = 8
} t_pcheck_kind_t;

/* Status codes returned by t_pcheck API functions. */
typedef enum t_pcheck_status_e {
    T_PCHECK_OK = 0,
    T_PCHECK_ERR_ARG = -1
} t_pcheck_status_t;

/* Single hygiene or preprocessor finding recorded during a file scan. */
typedef struct t_pcheck_finding_s {
    t_u32 kind;
    t_u32 line;
    t_u32 column;
    t_u32 value;
} t_pcheck_finding_t;

/* Summary counters produced by t_pcheck_scan_file. */
typedef struct t_pcheck_summary_s {
    t_u32 total_lines;
    t_u32 finding_count;
    t_u32 dropped_findings;
    t_bool has_provenance_stamp;
} t_pcheck_summary_t;

/*
 * Return T_TRUE iff line 1 of buf[0..len) contains a valid Tartarus
 * provenance stamp ("@tartarus-file ... version=... schema=1 env=... mem=...").
 */
t_bool t_pcheck_has_provenance_stamp(const t_u8 *buf, t_u32 len);

/*
 * Return T_TRUE iff any line in [max(1, target_line - 2), target_line]
 * of buf[0..len) contains the "SAFETY:" marker.
 */
t_bool t_pcheck_has_safety_comment(const t_u8 *buf, t_u32 len, t_u32 target_line);

/*
 * Return T_TRUE iff decl_line (>= 2) in buf[0..len) is immediately preceded
 * by a non-empty C89 block contract comment (and not @tartarus-file).
 */
t_bool t_pcheck_has_doc_comment_above(const t_u8 *buf, t_u32 len, t_u32 decl_line);

/*
 * Inspect a single preprocessor line (excluding line endings) for forbidden
 * undef, pragma once, or pragma pack directives.
 */
t_u32 t_pcheck_check_pp_line(const t_u8 *line, t_u32 line_len);

/*
 * Scan buf[0..len) for provenance stamp, line length, forbidden preprocessor
 * directives, and (when is_header == T_TRUE) polyglot header guards.
 */
t_i32 t_pcheck_scan_file(const t_u8 *buf,
                         t_u32 len,
                         t_bool is_header,
                         t_pcheck_finding_t *findings,
                         t_u32 max_findings,
                         t_pcheck_summary_t *out_summary);

#ifdef __cplusplus
}
#endif

#endif /* T_PCHECK_H */

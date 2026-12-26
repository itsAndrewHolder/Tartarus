/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#ifndef T_PCHECK_H
#define T_PCHECK_H

#include "tartarus.h"

/* Maximum permitted source line length in bytes (excluding line endings). */
enum {
    T_PCHECK_MAX_LINE_LEN = 100
};

/* Hygiene and preprocessor finding kinds. t_pcheck_scan_file finds all but
 * PUBLIC_DOC, which is for callers of t_pcheck_has_doc_comment_above. */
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
    T_PCHECK_ERR_ARG = -1,
    T_PCHECK_ERR_UTF8 = -2,
    T_PCHECK_ERR_NUL = -3
} t_pcheck_status_t;

/* Result codes of t_pcheck_parse_stamp. */
typedef enum t_pcheck_stamp_status_e {
    T_PCHECK_STAMP_OK = 0,
    T_PCHECK_STAMP_ERR_ARG = -1,
    T_PCHECK_STAMP_MISSING = 1,
    T_PCHECK_STAMP_MALFORMED = 2
} t_pcheck_stamp_status_t;

/* Compliance declared by a stamp: none for schema=1, else portable or not. */
typedef enum t_pcheck_stamp_kind_e {
    T_PCHECK_STAMP_KIND_NONE = 0,
    T_PCHECK_STAMP_KIND_PORTABLE = 1,
    T_PCHECK_STAMP_KIND_NON_PORTABLE = 2
} t_pcheck_stamp_kind_t;

/* Byte range [offset, offset + length) inside the parsed buffer. */
typedef struct t_pcheck_span_s {
    t_u32 offset;
    t_u32 length;
} t_pcheck_span_t;

/* Fields of a line 1 provenance stamp; unused spans have length 0. */
typedef struct t_pcheck_stamp_s {
    t_u32 schema;
    t_u32 kind;
    t_pcheck_span_t version;
    t_pcheck_span_t env;
    t_pcheck_span_t mem;
    t_pcheck_span_t compliance;
    t_pcheck_span_t profile;
    t_pcheck_span_t reason;
} t_pcheck_stamp_t;

/* Single hygiene or preprocessor finding recorded during a file scan. */
typedef struct t_pcheck_finding_s {
    t_u32 kind;
    t_u32 line;
    t_u32 column;
    t_u32 value;
} t_pcheck_finding_t;

/* Summary counters produced by t_pcheck_scan_file. total_lines is the number
 * of line ends plus one, modulo 2^32: 0 for 2^32 - 1 line ends and no other text. */
typedef struct t_pcheck_summary_s {
    t_u32 total_lines;
    t_u32 finding_count;
    t_u32 dropped_findings;
    t_bool has_provenance_stamp;
} t_pcheck_summary_t;

/*
 * Return T_TRUE iff line 1 of buf[0..len) is a schema=1 provenance stamp:
 * t_pcheck_parse_stamp accepts it, and its schema is 1.
 */
t_bool t_pcheck_has_provenance_stamp(const t_u8 *buf, t_u32 len);

/*
 * Parse the line 1 stamp of buf[0..len) into out without allocating. The
 * accepted forms, fields in this order and separated by single spaces (a second
 * one may stand before the end of the comment, and blanks after it):
 *   / * @tartarus-file version=V schema=1 env=E mem=M * /
 *   / * @tartarus-file version=V schema=2 env=E mem=M compliance=portable * /
 *   / * @tartarus-file version=V schema=2 env=E mem=M compliance=non_portable
 *       profile=P reason=R * /   (one line; R is the rest, possibly empty)
 * Returns T_PCHECK_STAMP_MISSING when line 1 does not open with
 * "/" "* @tartarus-file ", T_PCHECK_STAMP_MALFORMED for any other deviation,
 * T_PCHECK_STAMP_ERR_ARG for NULL arguments. out is zeroed first, unless an
 * argument is NULL.
 */
t_i32 t_pcheck_parse_stamp(const t_u8 *buf, t_u32 len, t_pcheck_stamp_t *out);

/*
 * Return T_TRUE iff any line in [max(1, target_line - 2), target_line]
 * of buf[0..len) contains the "SAFETY:" marker.
 */
t_bool t_pcheck_has_safety_comment(const t_u8 *buf, t_u32 len, t_u32 target_line);

/*
 * Return T_TRUE iff the line before decl_line (>= 2) of buf[0..len) ends a
 * block comment that documents: only blanks stand before the comment on its
 * first line and after it on its last, it holds an ASCII letter or digit, and
 * it is no provenance stamp. The text is read as t_pcheck_scan_file reads it.
 */
t_bool t_pcheck_has_doc_comment_above(const t_u8 *buf, t_u32 len, t_u32 decl_line);

/*
 * Inspect a single preprocessor line (excluding line endings): the
 * T_PCHECK_KIND_* code of an undef, pragma once or pragma pack directive with
 * which it begins, or T_PCHECK_KIND_NONE. Comments are read as below.
 */
t_u32 t_pcheck_check_pp_line(const t_u8 *line, t_u32 line_len);

/*
 * Scan buf[0..len) for provenance stamp, line length, forbidden preprocessor
 * directives, and (when is_header == T_TRUE) the header rules: the words
 * ifndef, define and endif each begin a directive, and nothing is given C
 * linkage (the word extern followed by the literal of the letter C).
 *
 * The text is read as C reads it: a backslash at the end of a line joins the
 * next line to it, a comment is one space, and neither a comment nor a literal
 * holds a directive. A directive stands on the line of its '#'; the words of a
 * guard follow the '#' at once. Trigraphs, the digraph for '#' and the raw
 * strings of C++ are not read. Findings come in the order in which the
 * scan has read them to the end, the two about the whole header last; those
 * past max_findings are only counted.
 *
 * T_PCHECK_ERR_ARG when out_summary is NULL, buf is NULL and len is not 0, or
 * findings is NULL and max_findings is not 0.
 */
t_i32 t_pcheck_scan_file(const t_u8 *buf,
                         t_u32 len,
                         t_bool is_header,
                         t_pcheck_finding_t *findings,
                         t_u32 max_findings,
                         t_pcheck_summary_t *out_summary);

/*
 * Find the next place in the text buf[0..len) where a person may read something
 * else than a compiler: a character that shows as nothing or that moves other
 * text, or bytes that are no character. The refused characters are
 *   - the controls U+0001 to U+001F and U+007F to U+009F, but not a tab, a line
 *     feed, or a carriage return right before a line feed;
 *   - the line separators U+2028 and U+2029;
 *   - all that Unicode calls Bidi_Control or Default_Ignorable_Code_Point, such
 *     as U+202E, U+200B and U+00AD, and U+FFF9 to U+FFFB. Two may stand in one
 *     place: U+FEFF as the first character of buf, and U+FE0F right behind a
 *     character that is neither ASCII nor refused.
 * Letters, signs and pictures of every script pass.
 *
 * The search begins behind the place (*line, *col): set both to 0 for the first
 * one, and leave them as they are to go on. Lines and columns count from 1, a
 * column is a byte, a line ends with a line feed. Returns, with the place in
 * *line and *col: the code point of the character; T_PCHECK_ERR_NUL for a NUL
 * byte; T_PCHECK_ERR_UTF8 for bytes that are no UTF-8, once for the bytes that
 * could still have become one character. Returns with the place unchanged:
 * T_PCHECK_OK when there is no other; T_PCHECK_ERR_ARG when line or col is NULL,
 * or buf is NULL and len is not 0.
 */
t_i32 t_pcheck_find_bidi(const t_u8 *buf, t_u32 len, t_u32 *line, t_u32 *col);

#endif /* T_PCHECK_H */

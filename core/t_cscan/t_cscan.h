/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#ifndef T_CSCAN_H
#define T_CSCAN_H

#include "tartarus.h"

/* Brownfield triage classes (not compliance tiers) */
enum {
    T_CSCAN_TRIAGE_CORE = 0,
    T_CSCAN_TRIAGE_MODERN_C = 1,
    T_CSCAN_TRIAGE_GNU_EXT = 2,
    T_CSCAN_TRIAGE_MIXED_IO = 3,
    T_CSCAN_TRIAGE_QUARANTINE = 4
};

/* Modern C99-C23 feature flags (bits 0..6) */
enum {
    T_CSCAN_FEAT_LINE_COMMENT = 0x0001,
    T_CSCAN_FEAT_STDINT_STDBOOL = 0x0002,
    T_CSCAN_FEAT_INLINE_RESTRICT = 0x0004,
    T_CSCAN_FEAT_STATIC_ASSERT_KW = 0x0008,
    T_CSCAN_FEAT_C11_THR_ATOMIC = 0x0010,
    T_CSCAN_FEAT_DESIGNATED_INIT = 0x0020,
    T_CSCAN_FEAT_C23_KW = 0x0040
};

/* GNU extension feature flags (bits 8..12) */
enum {
    T_CSCAN_FEAT_GNU_ATTR = 0x0100,
    T_CSCAN_FEAT_GNU_BUILTIN = 0x0200,
    T_CSCAN_FEAT_GNU_TYPEOF = 0x0400,
    T_CSCAN_FEAT_GNU_PRAGMA_ONCE = 0x0800,
    T_CSCAN_FEAT_GNU_ASM = 0x1000
};

/*
 * Flags and masks above the 16-bit int range (bits 16..27) are typed t_u32
 * objects defined in t_cscan_lex.c (CP 5.12a); each lane's build copy
 * substitutes the literal, so no lane loads them from memory.
 */

/* OS / foreign glue header flags (bits 16..20) */
extern const t_u32 T_CSCAN_FEAT_POSIX_HDR;
extern const t_u32 T_CSCAN_FEAT_WIN32_HDR;
extern const t_u32 T_CSCAN_FEAT_ICONV_LOCALE;
extern const t_u32 T_CSCAN_FEAT_PTHREAD_HDR;
extern const t_u32 T_CSCAN_FEAT_SIGNAL_HDR;

/* C++ surface flags (bits 24..26) */
extern const t_u32 T_CSCAN_FEAT_CPP_HDR;
extern const t_u32 T_CSCAN_FEAT_CPP_KW;
extern const t_u32 T_CSCAN_FEAT_CPP_SCOPE_OP;

/* Feature band masks */
enum { T_CSCAN_FEAT_MASK_MODERN_C = 0x00FF };
extern const t_u32 T_CSCAN_FEAT_MASK_GNU;
extern const t_u32 T_CSCAN_FEAT_MASK_FOREIGN_OS;
extern const t_u32 T_CSCAN_FEAT_MASK_CPP;

/* Lexical feature flags, triage classification, and structural counts for a C/C++ buffer. */
typedef struct t_cscan_result_s {
    t_u32 feature_flags;
    t_u32 triage_class;
    t_u32 logical_lines;
    t_u32 comment_lines;
    t_u32 max_brace_depth;
    t_u32 std_c89_includes;
    t_u32 foreign_includes;
    t_bool has_extern_c;
    t_bool has_foreign_dep;
} t_cscan_result_t;

/* Reset all fields of a scan result struct to initial zero/false values. */
void t_cscan_result_init(t_cscan_result_t *out);

/*
 * Lex and classify source buffer buf[0..len-1], writing metrics to out.
 *
 * The text is read as C reads it: a backslash at the end of a line joins the
 * next line to it, a comment is one space, also when it spans lines, and
 * neither a comment nor a literal holds a directive or a word. Trigraphs, the
 * digraph for '#' and the raw strings of C++ are not read. Of a directive
 * only the header an include names and "pragma once" count, so the words and
 * braces of a define do not; the text that an #if leaves out counts like any
 * other. Of a word or header name the first 63 bytes are compared. Any len is
 * accepted; a count stops at 0x7FFFFFFF.
 *
 * Returns T_TRUE on success, or T_FALSE, with *out unchanged, if out is NULL
 * or if buf is NULL and len is not 0.
 */
t_bool t_cscan_buffer(const t_u8 *buf,
                      size_t len,
                      t_bool is_cpp_ext,
                      t_cscan_result_t *out);

/* Compute the brownfield triage class (T_CSCAN_TRIAGE_*) from feature flags and metrics. */
t_u32 t_cscan_classify_flags(t_u32 flags,
                             t_u32 logical_lines,
                             t_u32 foreign_includes,
                             t_bool is_cpp_ext);

/* Return the human-readable label of triage_class (JSON key "tier_name", kept stable). */
const char *t_cscan_triage_class_name(t_u32 triage_class);

/* Return the Tartarus triage action string (e.g. "tartarus_core") for triage_class. */
const char *t_cscan_triage_name(t_u32 triage_class);

#endif /* T_CSCAN_H */

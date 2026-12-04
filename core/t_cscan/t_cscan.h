/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#ifndef T_CSCAN_H
#define T_CSCAN_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Brownfield triage classes (not compliance tiers) */
#define T_TRIAGE_CLASS_CORE        0UL
#define T_TRIAGE_CLASS_MODERN_C   1UL
#define T_TRIAGE_CLASS_GNU_EXT    2UL
#define T_TRIAGE_CLASS_MIXED_IO   3UL
#define T_TRIAGE_CLASS_QUARANTINE  4UL

/* Modern C99-C23 feature flags (bits 0..6) */
#define T_FEAT_LINE_COMMENT         0x00000001UL
#define T_FEAT_STDINT_STDBOOL       0x00000002UL
#define T_FEAT_INLINE_RESTRICT      0x00000004UL
#define T_FEAT_STATIC_ASSERT_KW     0x00000008UL
#define T_FEAT_C11_THREADS_ATOMICS  0x00000010UL
#define T_FEAT_DESIGNATED_INIT      0x00000020UL
#define T_FEAT_C23_KW               0x00000040UL

/* GNU extension feature flags (bits 8..12) */
#define T_FEAT_GNU_ATTR             0x00000100UL
#define T_FEAT_GNU_BUILTIN          0x00000200UL
#define T_FEAT_GNU_TYPEOF           0x00000400UL
#define T_FEAT_GNU_PRAGMA_ONCE      0x00000800UL
#define T_FEAT_GNU_ASM              0x00001000UL

/* OS / foreign glue header flags (bits 16..20) */
#define T_FEAT_POSIX_HDR            0x00010000UL
#define T_FEAT_WIN32_HDR            0x00020000UL
#define T_FEAT_ICONV_LOCALE         0x00040000UL
#define T_FEAT_PTHREAD_HDR          0x00080000UL
#define T_FEAT_SIGNAL_HDR           0x00100000UL

/* C++ surface flags (bits 24..26) */
#define T_FEAT_CPP_HDR              0x01000000UL
#define T_FEAT_CPP_KW               0x02000000UL
#define T_FEAT_CPP_SCOPE_OP         0x04000000UL

/* Feature band masks */
#define T_FEAT_MASK_MODERN_C        0x000000FFUL
#define T_FEAT_MASK_GNU             0x0000FF00UL
#define T_FEAT_MASK_FOREIGN_OS      0x00FF0000UL
#define T_FEAT_MASK_CPP             0x0F000000UL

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

/* Lex and classify source buffer buf[0..len-1], writing metrics to out.
 * Returns T_TRUE on success, or T_FALSE if out is NULL or len exceeds bounds. */
t_bool t_cscan_buffer(const t_u8 *buf,
                      size_t len,
                      t_bool is_cpp_ext,
                      t_cscan_result_t *out);

/* Compute the brownfield triage class (T_TRIAGE_CLASS_*) from feature flags and metrics. */
t_u32 t_cscan_classify_flags(t_u32 flags,
                             t_u32 logical_lines,
                             t_u32 foreign_includes,
                             t_bool is_cpp_ext);

/* Return the human-readable label of triage_class (JSON key "tier_name", kept stable). */
const char *t_cscan_triage_class_name(t_u32 triage_class);

/* Return the Tartarus triage action string (e.g. "tartarus_core") for triage_class. */
const char *t_cscan_triage_name(t_u32 triage_class);

#ifdef __cplusplus
}
#endif

#endif /* T_CSCAN_H */

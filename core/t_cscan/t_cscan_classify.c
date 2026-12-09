/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_cscan.h"

t_u32 t_cscan_classify_flags(t_u32 flags,
                             t_u32 logical_lines,
                             t_u32 foreign_includes,
                             t_bool is_cpp_ext)
{
    t_bool has_cpp;
    t_bool has_os;
    t_bool has_gnu;
    t_bool has_modern;

    t_assert((is_cpp_ext == T_FALSE) || (is_cpp_ext == T_TRUE));

    has_cpp = ((is_cpp_ext == T_TRUE) || ((flags & T_CSCAN_FEAT_MASK_CPP) != 0UL))
                  ? T_TRUE
                  : T_FALSE;
    if (has_cpp == T_TRUE) {
        return T_CSCAN_TRIAGE_QUARANTINE;
    }

    has_os = ((foreign_includes > 0UL) || ((flags & T_CSCAN_FEAT_MASK_FOREIGN_OS) != 0UL))
                 ? T_TRUE
                 : T_FALSE;
    if (has_os == T_TRUE) {
        if ((logical_lines <= 150UL) && ((flags & T_CSCAN_FEAT_MASK_GNU) == 0UL)) {
            return T_CSCAN_TRIAGE_QUARANTINE;
        }
        return T_CSCAN_TRIAGE_MIXED_IO;
    }

    has_gnu = ((flags & T_CSCAN_FEAT_MASK_GNU) != 0UL) ? T_TRUE : T_FALSE;
    if (has_gnu == T_TRUE) {
        return T_CSCAN_TRIAGE_GNU_EXT;
    }

    has_modern = ((flags & T_CSCAN_FEAT_MASK_MODERN_C) != 0UL) ? T_TRUE : T_FALSE;
    if (has_modern == T_TRUE) {
        return T_CSCAN_TRIAGE_MODERN_C;
    }

    return T_CSCAN_TRIAGE_CORE;
}

const char *t_cscan_triage_class_name(t_u32 triage_class)
{
    static const char *const k_class_labels[5] = {
        "Tier 0", "Tier 1A", "Tier 1B", "Tier 1C", "Tier 2"
    };
    if (triage_class > T_CSCAN_TRIAGE_QUARANTINE) {
        return "Unknown";
    }
    return k_class_labels[triage_class];
}

const char *t_cscan_triage_name(t_u32 triage_class)
{
    static const char *const k_triage[5] = {
        "tartarus_core", "extract_core", "extract_core", "extract_core", "foreign_quarantine"
    };
    if (triage_class > T_CSCAN_TRIAGE_QUARANTINE) {
        return "extract_core";
    }
    return k_triage[triage_class];
}

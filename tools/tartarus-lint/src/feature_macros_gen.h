// Code generated from internal/contract/features.go; DO NOT EDIT.
// Regenerate with: TARTARUS_UPDATE_FEATURE_MACROS=1 go test ./internal/contract -run '^TestFeatureTestMacrosHeaderInSync$'
#ifndef TARTARUS_LINT_FEATURE_MACROS_GEN_H
#define TARTARUS_LINT_FEATURE_MACROS_GEN_H

#include <cstddef>

namespace tartarus {

static const char *const kFeatureTestMacroPrefixes[] = {
    "_ISOC",
    "__STDC_WANT_",
};
static const std::size_t kFeatureTestMacroPrefixCount =
    sizeof(kFeatureTestMacroPrefixes) / sizeof(kFeatureTestMacroPrefixes[0]);

static const char *const kFeatureTestMacros[] = {
    "_ALL_SOURCE",
    "_ATFILE_SOURCE",
    "_BSD_SOURCE",
    "_DARWIN_C_SOURCE",
    "_DEFAULT_SOURCE",
    "_DYNAMIC_STACK_SIZE_SOURCE",
    "_FILE_OFFSET_BITS",
    "_FORTIFY_SOURCE",
    "_GNU_SOURCE",
    "_LARGEFILE64_SOURCE",
    "_LARGEFILE_SOURCE",
    "_NETBSD_SOURCE",
    "_OPENBSD_SOURCE",
    "_POSIX_C_SOURCE",
    "_POSIX_SOURCE",
    "_REENTRANT",
    "_SVID_SOURCE",
    "_THREAD_SAFE",
    "_TIME_BITS",
    "_XOPEN_SOURCE",
    "_XOPEN_SOURCE_EXTENDED",
    "__BSD_VISIBLE",
    "__EXTENSIONS__",
};
static const std::size_t kFeatureTestMacroCount =
    sizeof(kFeatureTestMacros) / sizeof(kFeatureTestMacros[0]);

} // namespace tartarus

#endif // TARTARUS_LINT_FEATURE_MACROS_GEN_H

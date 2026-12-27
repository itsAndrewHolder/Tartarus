#ifndef TARTARUS_LINT_JSON_OUT_H
#define TARTARUS_LINT_JSON_OUT_H

#include <map>
#include <set>
#include <string>
#include <vector>

namespace tartarus {

struct ExportedFuncLoc {
    std::string file;
    unsigned line;
    unsigned column;
};

struct IdentifierSite {
    std::string spelling;
    ExportedFuncLoc location;
};

struct IdentifierIndex {
    std::map<std::string, IdentifierSite> first;
    std::set<std::string> reported;
};

// Rule 2.8 (CP 8.29) judges the whole run: an object is unused when no
// translation unit uses it.
struct ObjectDefinition {
    std::string useKey;
    std::string name;
    ExportedFuncLoc location;
};

struct ObjectIndex {
    std::map<std::string, ObjectDefinition> definitions; // by place and name
    std::set<std::string> used;
    std::set<std::string> published; // external names the slice's public header declares
};

// LintFix describes a structured source edit attached to a LintDiagnostic
// (CP 8.1). startLine/startCol are 1-based inclusive; endLine/endCol are
// 1-based exclusive (matching Clang CharSourceRange; equal start/end encodes
// a zero-width insertion).
struct LintFix {
    std::string id;
    std::string file;
    unsigned startLine = 0;
    unsigned startCol = 0;
    unsigned endLine = 0;
    unsigned endCol = 0;
    std::string replacement;
    std::string applicability; // "machine", "suggested", or "none"
};

struct LintDiagnostic {
    std::string rule_id;
    std::string severity;
    std::string file;
    unsigned line;
    unsigned column;
    std::string message;
    std::string hint;
    std::vector<LintFix> fixes;
    std::vector<IdentifierSite> related;
};

struct CrossTUState {
    IdentifierIndex fileNames;
    ObjectIndex objects;
    IdentifierIndex externalNames; // first site per significant prefix, seen full spellings
    std::map<std::string, ExportedFuncLoc> exported_header_funcs;
    std::set<std::string> test_referenced_funcs;
    // CP 9.18: a function that the code declares by hand is the system's when
    // no file of the slice defines it. The findings wait here until all are read.
    // defined_like_system holds the functions that the slice defines.
    std::map<std::string, std::vector<LintDiagnostic>> perhaps_system;
    std::set<std::string> defined_like_system;
    // fills says for each argument of a function that other files can call how the
    // function writes to it: "" itself, else through that argument of another one.
    // perhaps_filled holds the findings that rest on one of some arguments; a '?'
    // in front counts the write when no file of the slice has the function.
    std::map<std::string, std::set<std::string>> fills;
    std::vector<std::pair<LintDiagnostic, std::set<std::string>>> perhaps_filled;
};

// ResourcePair is one @tartarus-resource declaration
// (internal/contract/resource.go describes the fields).
struct ResourcePair {
    std::vector<std::string> acquire, release, release_all;
    std::vector<std::string> ok;       // the status values that mean success
    std::vector<std::string> optional; // acquirers that nothing has to follow
    std::vector<std::string> after;    // functions that may take a handle that was given back
    std::vector<std::string> keeps;    // <function>:<parameter>: stored for longer
    std::string key, lock, object;     // the parameter that ties the calls together; "#0" is the first one
    // CP 9.17, the system's own pairs: the result of the acquirer is the handle,
    // and the first parameter of the releaser takes it.
    bool result = false;
};

struct LintConfig {
    std::string mode;       // "pure" or "concurrent"
    std::string env;        // "freestanding" or "hosted"
    std::string memory;     // "no_alloc", "static", "paged"; "explicit_allocator" (adopted)
    std::string slice_dir;  // canonical directory prefix for slice files
    std::string outdir;     // optional directory for per-TU artifacts (lockorder.<tu>.json)
    std::vector<std::string> owned_roots;
    // CP 8.13: the generated sized-type headers (tartarus gen lanetypes) that
    // define t_u8 .. t_i32, t_u64n and the syscall/runtime words, passed by
    // path (--sized-types-header) by callers whose slice root contains them
    // (scripts/lint-runtimes.sh). Dir 4.6 skips exactly these files.
    std::vector<std::string> sized_types_headers;
    std::string slice_name;
    std::string slice_mode = "greenfield"; // "greenfield" or "brownfield"
    std::string header_file;
    std::vector<std::string> test_files;
    std::vector<std::string> generated_files;
    // CP 9.15: every C text of the slice (--text-file), for source_text.h.
    // It names the files that no translation unit holds too, such as assembly.
    std::vector<std::string> text_files;
    std::vector<std::string> asm_texts; // those that only assembly includes (--asm-text)
    bool quarantine = false;
    // CP 5.12a: the manifest triage class; empty means tartarus_core (schema 1
    // fixtures and direct runs). T-L1-OBJ-MACRO-ENUM exempts the other classes.
    std::string triage;
    bool assert_fixes = false;
    unsigned max_shell_loc = 150;
    unsigned max_func_lines = 40;
    unsigned max_complexity = 8;
    // CP 3.8: the manifest's compliance tier, set only for schema_version 2
    // manifests. Empty keeps the schema=1 presence check.
    std::string compliance;
    // CP 9.3: source C/C++ dialect from the manifest (e.g. c89, c99, c11, c17, c23).
    std::string dialect;
    std::set<std::string> taint_sanitizers;
    unsigned ext_ident_limit = 0;
    std::set<std::string> ext_ident_headers;
    std::set<std::string> taint_headers;
    // CP 8.21a: the resource pairs the slice's and its dependencies' headers
    // declare with @tartarus-resource (--resource-pair, one for each), for
    // Dir 4.13 (resources.cpp).
    std::vector<ResourcePair> resource_pairs;
    // CP 9.16: the slice's own public headers (--public-header).
    std::vector<std::string> public_headers;
    // CP 9.13f: T-L1-C89-HEADER is on. Layer 1 sets it (--c89-headers) for a
    // portable slice; scripts/lint-runtimes.sh does not, because the DOS port
    // kit under arch/dos has the compiler's own headers until CP 13.20.
    bool c89_headers = false;
};

bool isPathInSlice(const std::string &path, const LintConfig &cfg);
bool isTartarusOwnedPath(const std::string &path, const LintConfig &cfg);
bool isTestFile(const std::string &path, const LintConfig &cfg);
bool isGeneratedFile(const std::string &path, const LintConfig &cfg);
std::string makeRelativeFile(const std::string &path, const LintConfig &cfg);
bool parseResourcePair(const std::string &text, ResourcePair &out);
std::string serializeDiagnosticsJSON(const std::vector<LintDiagnostic> &diags);
void dedupeAndSortDiagnostics(std::vector<LintDiagnostic> &diags);

} // namespace tartarus

#endif // TARTARUS_LINT_JSON_OUT_H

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

struct CrossTUState {
    std::map<std::string, ExportedFuncLoc> exported_header_funcs;
    std::set<std::string> test_referenced_funcs;
};

struct LintDiagnostic {
    std::string rule_id;
    std::string severity;
    std::string file;
    unsigned line;
    unsigned column;
    std::string message;
    std::string hint;
};

struct LintConfig {
    std::string mode;       // "pure" or "concurrent"
    std::string env;        // "freestanding" or "hosted"
    std::string memory;     // "no_alloc", "static", "paged"; "explicit_allocator" (adopted)
    std::string slice_dir;  // canonical directory prefix for slice files
    std::vector<std::string> owned_roots;
    std::string slice_name;
    std::string slice_mode = "greenfield"; // "greenfield" or "brownfield"
    std::string header_file;
    std::vector<std::string> test_files;
    std::vector<std::string> generated_files;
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
};

bool isPathInSlice(const std::string &path, const LintConfig &cfg);
bool isTartarusOwnedPath(const std::string &path, const LintConfig &cfg);
bool isTestFile(const std::string &path, const LintConfig &cfg);
bool isGeneratedFile(const std::string &path, const LintConfig &cfg);
std::string makeRelativeFile(const std::string &path, const LintConfig &cfg);
std::string serializeDiagnosticsJSON(const std::vector<LintDiagnostic> &diags);
void dedupeAndSortDiagnostics(std::vector<LintDiagnostic> &diags);

} // namespace tartarus

#endif // TARTARUS_LINT_JSON_OUT_H

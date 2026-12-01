#include "json_out.h"
#include "t_json.h"

#include <algorithm>
#include <filesystem>
#include <set>
#include <sstream>
#include <tuple>

namespace tartarus {

namespace fs = std::filesystem;

static std::string normalizePathStr(const std::string &p) {
    if (p.empty()) {
        return "";
    }
    std::error_code ec;
    fs::path abs_p = fs::weakly_canonical(fs::path(p), ec);
    if (ec) {
        return fs::path(p).lexically_normal().string();
    }
    return abs_p.string();
}

bool isPathInSlice(const std::string &path, const LintConfig &cfg) {
    if (path.empty() || cfg.slice_dir.empty()) {
        return false;
    }
    std::string normPath = normalizePathStr(path);
    std::string normSlice = normalizePathStr(cfg.slice_dir);
    if (normSlice.empty()) {
        return false;
    }
    if (normSlice.back() != '/') {
        normSlice.push_back('/');
    }
    return normPath.rfind(normSlice, 0) == 0;
}

bool isTestFile(const std::string &path, const LintConfig &cfg) {
    std::string normPath = normalizePathStr(path);
    std::string rel = makeRelativeFile(normPath, cfg);
    std::string base = fs::path(normPath).filename().string();
    for (const std::string &tf : cfg.test_files) {
        if (tf == rel || tf == base || normalizePathStr(tf) == normPath) {
            return true;
        }
    }
    return false;
}

std::string makeRelativeFile(const std::string &path, const LintConfig &cfg) {
    std::string normPath = normalizePathStr(path);
    std::string normSlice = normalizePathStr(cfg.slice_dir);
    if (!normSlice.empty()) {
        if (normSlice.back() != '/') {
            normSlice.push_back('/');
        }
        if (normPath.rfind(normSlice, 0) == 0) {
            return normPath.substr(normSlice.size());
        }
    }
    return normPath;
}

static std::string escapeJSON(const std::string &s) {
    if (s.empty()) {
        return "";
    }
    const t_u32 srcLen = static_cast<t_u32>(s.size());
    const t_u32 dstCap = srcLen * 6U;
    std::string out(dstCap, '\0');
    t_u32 outLen = 0U;
    t_bool ok = t_json_escape_str(
        reinterpret_cast<const t_u8 *>(s.data()),
        srcLen,
        reinterpret_cast<t_u8 *>(&out[0]),
        dstCap,
        &outLen);
    if (ok != T_TRUE) {
        return "";
    }
    out.resize(outLen);
    return out;
}

void dedupeAndSortDiagnostics(std::vector<LintDiagnostic> &diags) {
    std::sort(diags.begin(), diags.end(),
              [](const LintDiagnostic &a, const LintDiagnostic &b) {
                  return std::tie(a.file, a.line, a.column, a.rule_id, a.message) <
                         std::tie(b.file, b.line, b.column, b.rule_id, b.message);
              });
    std::vector<LintDiagnostic> unique;
    std::set<std::tuple<std::string, unsigned, unsigned, std::string, std::string>> seen;
    for (const auto &d : diags) {
        auto key = std::make_tuple(d.file, d.line, d.column, d.rule_id, d.message);
        if (seen.insert(key).second) {
            unique.push_back(d);
        }
    }
    diags.swap(unique);
}

std::string serializeDiagnosticsJSON(const std::vector<LintDiagnostic> &diags) {
    std::ostringstream out;
    out << "[\n";
    for (size_t i = 0; i < diags.size(); ++i) {
        const auto &d = diags[i];
        out << "  {"
            << "\"rule_id\":\"" << escapeJSON(d.rule_id) << "\","
            << "\"severity\":\"" << escapeJSON(d.severity) << "\","
            << "\"file\":\"" << escapeJSON(d.file) << "\","
            << "\"line\":" << d.line << ","
            << "\"column\":" << d.column << ","
            << "\"message\":\"" << escapeJSON(d.message) << "\","
            << "\"hint\":\"" << escapeJSON(d.hint) << "\""
            << "}";
        if (i + 1 < diags.size()) {
            out << ",";
        }
        out << "\n";
    }
    out << "]\n";
    return out.str();
}

} // namespace tartarus

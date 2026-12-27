#include "json_out.h"
// Tier 0 headers carry no extern "C" (CP 5.11); this C++ consumer gives
// the C core its C linkage at the include site.
extern "C" {
#include "t_json.h"
}

#include <algorithm>
#include <filesystem>
#include <map>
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

static bool isPathUnder(const std::string &path, const std::string &root) {
    if (path.empty() || root.empty()) {
        return false;
    }
    std::string normPath = normalizePathStr(path);
    std::string normSlice = normalizePathStr(root);
    if (normSlice.empty()) {
        return false;
    }
    if (normSlice.back() != '/') {
        normSlice.push_back('/');
    }
    return normPath.rfind(normSlice, 0) == 0;
}

bool isPathInSlice(const std::string &path, const LintConfig &cfg) {
    return isPathUnder(path, cfg.slice_dir);
}

bool isTartarusOwnedPath(const std::string &path, const LintConfig &cfg) {
    if (!cfg.quarantine && isPathInSlice(path, cfg)) {
        return true;
    }
    for (const auto &root : cfg.owned_roots) {
        if (isPathUnder(path, root)) {
            return true;
        }
    }
    return false;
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

bool isGeneratedFile(const std::string &path, const LintConfig &cfg) {
    std::string normPath = normalizePathStr(path);
    std::string rel = makeRelativeFile(normPath, cfg);
    for (const std::string &gf : cfg.generated_files) {
        std::string normGF = normalizePathStr(gf);
        if (normGF == rel || normGF == normPath) {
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

static bool escapeInto(const std::string &s, std::string &out) {
    const t_u32 srcLen = static_cast<t_u32>(s.size());
    const t_u32 dstCap = srcLen * 6U;
    t_u32 outLen = 0U;
    out.assign(dstCap, '\0');
    if (t_json_escape_str(reinterpret_cast<const t_u8 *>(s.data()), srcLen,
                          reinterpret_cast<t_u8 *>(&out[0]), dstCap, &outLen) != T_JSON_OK) {
        return false;
    }
    out.resize(outLen);
    return true;
}

static std::string escapeJSON(const std::string &s) {
    if (s.empty()) {
        return "";
    }
    std::string out;
    if (escapeInto(s, out)) {
        return out;
    }
    // Not well-formed UTF-8 (the escaper refuses it): escape each sequence on
    // its own and replace only the bytes that do not form one with \ufffd.
    std::string res;
    std::size_t i = 0U;
    while (i < s.size()) {
        const unsigned char lead = static_cast<unsigned char>(s[i]);
        std::size_t n = (lead < 0x80U) ? 1U : (lead < 0xE0U) ? 2U : (lead < 0xF0U) ? 3U : 4U;
        std::string piece;
        if ((i + n <= s.size()) && escapeInto(s.substr(i, n), piece)) {
            res += piece;
            i += n;
        } else {
            res += "\\ufffd";
            i += 1U;
        }
    }
    return res;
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
            << "\"hint\":\"" << escapeJSON(d.hint) << "\"";
        if (!d.related.empty()) {
            out << ",\"related\":[";
            for (size_t j = 0; j < d.related.size(); ++j) {
                const auto &site = d.related[j];
                const auto &loc = site.location;
                if (j) out << ",";
                out << "{\"file\":\"" << escapeJSON(loc.file)
                    << "\",\"line\":" << loc.line << ",\"column\":" << loc.column
                    << ",\"message\":\"First spelling: " << escapeJSON(site.spelling) << "\"}";
            }
            out << "]";
        }
        if (!d.fixes.empty()) {
            out << ",\"fixes\":[";
            for (size_t j = 0; j < d.fixes.size(); ++j) {
                const auto &fx = d.fixes[j];
                out << "{"
                    << "\"id\":\"" << escapeJSON(fx.id) << "\","
                    << "\"file\":\"" << escapeJSON(fx.file) << "\","
                    << "\"start_line\":" << fx.startLine << ","
                    << "\"start_col\":" << fx.startCol << ","
                    << "\"end_line\":" << fx.endLine << ","
                    << "\"end_col\":" << fx.endCol << ","
                    << "\"replacement\":\"" << escapeJSON(fx.replacement) << "\","
                    << "\"applicability\":\"" << escapeJSON(fx.applicability) << "\""
                    << "}";
                if (j + 1 < d.fixes.size()) {
                    out << ",";
                }
            }
            out << "]";
        }
        out << "}";
        if (i + 1 < diags.size()) {
            out << ",";
        }
        out << "\n";
    }
    out << "]\n";
    return out.str();
}

// "acquire=a,b;release=c;ok=X": the form in which Layer 1 hands a pair on.
bool parseResourcePair(const std::string &text, ResourcePair &out) {
    const std::map<std::string, std::vector<std::string> *> lists = {
        {"acquire", &out.acquire},   {"release", &out.release}, {"release_all", &out.release_all},
        {"ok", &out.ok},             {"optional", &out.optional}, {"after", &out.after}, {"keeps", &out.keeps}};
    const std::map<std::string, std::string *> names = {
        {"key", &out.key}, {"lock", &out.lock}, {"object", &out.object}};
    std::istringstream fields(text);
    std::string field;
    while (std::getline(fields, field, ';')) {
        const size_t eq = field.find('=');
        if (eq == std::string::npos) return false;
        const std::string key = field.substr(0, eq), value = field.substr(eq + 1);
        if (auto one = names.find(key); one != names.end()) {
            *one->second = value;
            continue;
        }
        auto list = lists.find(key);
        if (list == lists.end()) return false;
        std::istringstream items(value);
        std::string item;
        while (std::getline(items, item, ',')) list->second->push_back(item);
    }
    return out.acquire.empty() == out.release.empty() && !(out.acquire.empty() && out.keeps.empty());
}

} // namespace tartarus

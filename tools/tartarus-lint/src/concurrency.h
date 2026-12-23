#ifndef TARTARUS_LINT_CONCURRENCY_H
#define TARTARUS_LINT_CONCURRENCY_H

#include "clang/AST/ASTContext.h"
#include "clang/AST/Expr.h"
#include "json_out.h"
#include <algorithm>
#include <functional>
#include <string>
#include <map>
#include <set>
#include <tuple>
#include <vector>

namespace tartarus {

// Labels are diagnostic text only. Opaque arguments keep their expression
// and call site so two unknown pointees never alias by spelling.
struct MutexId {
    const clang::Decl *root = nullptr;
    std::vector<const clang::FieldDecl *> fields;
    const clang::Expr *opaque = nullptr;
    const clang::CallExpr *site = nullptr;
    std::string label;

    auto key() const { return std::tie(root, fields, opaque, site); }
    bool operator<(const MutexId &b) const {
        if (root != b.root) {
            return std::less<const clang::Decl *>()(root, b.root);
        }
        if (fields != b.fields) {
            return std::lexicographical_compare(fields.begin(), fields.end(),
                                                b.fields.begin(), b.fields.end(),
                                                std::less<const clang::FieldDecl *>());
        }
        if (opaque != b.opaque) {
            return std::less<const clang::Expr *>()(opaque, b.opaque);
        }
        return std::less<const clang::CallExpr *>()(site, b.site);
    }
    bool operator==(const MutexId &b) const { return key() == b.key(); }
    std::string detail() const {
        return opaque ? " (unresolved mutex identity, treated as distinct)" : "";
    }
};

using HeldLocksList = std::vector<MutexId>;
using LockEdges = std::map<MutexId, std::set<MutexId>>;
struct LockSummary {
    std::map<MutexId, std::string> acquires; // one witness chain per identity
    std::set<MutexId> releases;
    std::set<MutexId> consumes; // releases with no preceding local acquisition
    HeldLocksList leaves_held;
    LockEdges edges;
    bool sawExit = false;
    void exitWith(const HeldLocksList &held);
    // The chains are text for a finding and grow with every round of a
    // recursion; what is locked decides whether two rounds agree.
    bool sameAcquires(const LockSummary &b) const {
        return std::equal(acquires.begin(), acquires.end(), b.acquires.begin(), b.acquires.end(),
                          [](const auto &x, const auto &y) { return x.first == y.first; });
    }
    bool operator==(const LockSummary &b) const {
        return consumes == b.consumes && sameAcquires(b) && releases == b.releases &&
               leaves_held == b.leaves_held && edges == b.edges;
    }
};

struct CanonicalLockKey {
    std::string key;
    bool unresolved = false;
};

struct LockOrderEdgeRecord {
    std::string from;
    std::string to;
    std::string file;
    unsigned line = 0;
    std::string function;
    bool unresolved = false;

    auto key() const { return std::tie(from, to, file, line, function, unresolved); }
    bool operator<(const LockOrderEdgeRecord &b) const { return key() < b.key(); }
    bool operator==(const LockOrderEdgeRecord &b) const { return key() == b.key(); }
};

MutexId mutexId(const clang::Expr *arg, const clang::ASTContext &ctx);
MutexId bindMutex(const MutexId &id, const clang::CallExpr *call,
                  const clang::ASTContext &ctx);
CanonicalLockKey canonicalLockKey(const MutexId &id, const clang::ASTContext &ctx,
                                  const LintConfig &cfg);

} // namespace tartarus
#endif

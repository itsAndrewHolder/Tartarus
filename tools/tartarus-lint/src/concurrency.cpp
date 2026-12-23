#include "concurrency.h"
#include "checks_ast.h"
#include "clang/Basic/SourceManager.h"
#include "llvm/Support/FileSystem.h"
#include "llvm/Support/JSON.h"
#include "llvm/Support/raw_ostream.h"
#include <algorithm>
#include <system_error>

namespace tartarus {
namespace {
const clang::Expr *addressed(const clang::Expr *arg) {
    auto *op = llvm::dyn_cast<clang::UnaryOperator>(arg->IgnoreParenCasts());
    return op && op->getOpcode() == clang::UO_AddrOf
        ? op->getSubExpr()->IgnoreParenCasts() : nullptr;
}

std::string presumedFile(clang::SourceLocation loc, const clang::ASTContext &ctx,
                         const LintConfig &cfg, unsigned *lineOut = nullptr) {
    const auto &sm = ctx.getSourceManager();
    clang::SourceLocation exp = sm.getExpansionLoc(loc);
    clang::PresumedLoc pl = sm.getPresumedLoc(exp);
    if (!pl.isValid()) {
        if (lineOut) {
            *lineOut = 0;
        }
        return "";
    }
    if (lineOut) {
        *lineOut = pl.getLine();
    }
    return makeRelativeFile(pl.getFilename(), cfg);
}

std::string recordTypeName(const clang::RecordDecl *rd, const clang::ASTContext &ctx,
                           const LintConfig &cfg) {
    if (!rd) {
        return "<unknown>";
    }
    const auto *def = rd->getDefinition() ? rd->getDefinition() : rd;
    if (!def->getName().empty()) {
        return def->getNameAsString();
    }
    if (const auto *td = def->getTypedefNameForAnonDecl()) {
        return td->getNameAsString();
    }
    unsigned line = 0;
    std::string rel = presumedFile(def->getLocation(), ctx, cfg, &line);
    return "<anon@" + rel + ":" + std::to_string(line) + ">";
}

std::string formatFieldKey(const clang::FieldDecl *fd, const clang::ASTContext &ctx,
                           const LintConfig &cfg) {
    return recordTypeName(fd->getParent(), ctx, cfg) + "::" + fd->getNameAsString();
}

const clang::FieldDecl *extractLeafField(const clang::Expr *arg) {
    if (!arg) {
        return nullptr;
    }
    const clang::Expr *e = addressed(arg);
    if (!e) {
        e = arg->IgnoreParenCasts();
    }
    if (const auto *member = llvm::dyn_cast<clang::MemberExpr>(e)) {
        return llvm::dyn_cast<clang::FieldDecl>(member->getMemberDecl());
    }
    return nullptr;
}

std::string sanitizeTUFilename(std::string rel) {
    while (rel.rfind("./", 0) == 0) {
        rel.erase(0, 2);
    }
    std::string out;
    out.reserve(rel.size());
    for (char ch : rel) {
        if (ch == '/' || ch == '\\') {
            out += "__";
        } else {
            out.push_back(ch);
        }
    }
    if (out.empty()) {
        return "tu";
    }
    return out;
}
} // namespace

MutexId mutexId(const clang::Expr *arg, const clang::ASTContext &ctx) {
    MutexId id;
    auto *e = addressed(arg);
    if (!e) {
        e = arg->IgnoreParenCasts();
    }
    llvm::raw_string_ostream out(id.label);
    e->printPretty(out, nullptr, ctx.getPrintingPolicy());
    out.flush();
    while (auto *member = llvm::dyn_cast<clang::MemberExpr>(e)) {
        auto *field = llvm::dyn_cast<clang::FieldDecl>(member->getMemberDecl());
        if (!field || member->isArrow()) {
            break;
        }
        id.fields.push_back(field);
        e = member->getBase()->IgnoreParenCasts();
    }
    if (auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
        if (auto *var = llvm::dyn_cast<clang::VarDecl>(ref->getDecl())) {
            std::reverse(id.fields.begin(), id.fields.end());
            id.root = var->getCanonicalDecl();
            return id;
        }
    }
    id.opaque = arg;
    return id;
}

MutexId bindMutex(const MutexId &id, const clang::CallExpr *call,
                  const clang::ASTContext &ctx) {
    auto *param = llvm::dyn_cast_or_null<clang::ParmVarDecl>(id.root);
    if (!param || !param->getType()->isPointerType()) {
        auto result = id;
        if (result.opaque) {
            result.site = call;
        }
        return result;
    }
    unsigned i = param->getFunctionScopeIndex();
    if (i >= call->getNumArgs()) {
        return {nullptr, {}, call, call, id.label};
    }
    auto *arg = call->getArg(i);
    auto actual = mutexId(arg, ctx);
    auto *var = llvm::dyn_cast_or_null<clang::VarDecl>(actual.root);
    if (var && addressed(arg) && (var->hasGlobalStorage() || !actual.fields.empty())) {
        return actual;
    }
    // Forwarding a formal keeps it symbolic until an outer call binds it.
    if (var && llvm::isa<clang::ParmVarDecl>(var) && !addressed(arg) &&
        var->getType()->isPointerType()) {
        return actual;
    }
    return {nullptr, {}, arg, call, actual.label};
}

CanonicalLockKey canonicalLockKey(const MutexId &id, const clang::ASTContext &ctx,
                                  const LintConfig &cfg) {
    if (!id.fields.empty()) {
        return {formatFieldKey(id.fields.back(), ctx, cfg), false};
    }
    if (id.opaque) {
        if (const auto *field = extractLeafField(id.opaque)) {
            return {formatFieldKey(field, ctx, cfg), false};
        }
        unsigned line = 0;
        clang::SourceLocation loc = id.site ? id.site->getBeginLoc() : id.opaque->getBeginLoc();
        std::string rel = presumedFile(loc, ctx, cfg, &line);
        return {"unresolved:" + rel + ":" + std::to_string(line) + ":" + id.label, true};
    }
    if (const auto *vd = llvm::dyn_cast_or_null<clang::VarDecl>(id.root)) {
        if (const auto *param = llvm::dyn_cast<clang::ParmVarDecl>(vd)) {
            unsigned line = 0;
            std::string rel = presumedFile(param->getLocation(), ctx, cfg, &line);
            return {"unresolved:" + rel + ":" + std::to_string(line) + ":" +
                        param->getNameAsString(),
                    true};
        }
        if (vd->isExternallyVisible()) {
            return {vd->getNameAsString(), false};
        }
        std::string rel = presumedFile(vd->getCanonicalDecl()->getLocation(), ctx, cfg);
        if (vd->isStaticLocal() || !vd->hasGlobalStorage()) {
            std::string fnName;
            if (const auto *fn =
                    llvm::dyn_cast_or_null<clang::FunctionDecl>(vd->getParentFunctionOrMethod())) {
                fnName = fn->getNameAsString();
            }
            const std::string prefix = vd->hasGlobalStorage() ? "static:" : "local:";
            return {prefix + rel + ":" + fnName + ":" + vd->getNameAsString(), false};
        }
        return {"static:" + rel + ":" + vd->getNameAsString(), false};
    }
    return {"unresolved:" + id.label, true};
}

// Only locks held on every exit may protect a subsequent shared access.
void LockSummary::exitWith(const HeldLocksList &held) {
    if (!sawExit) {
        leaves_held = held;
        sawExit = true;
        return;
    }
    auto absent = [&](const MutexId &id) {
        return std::find(held.begin(), held.end(), id) == held.end();
    };
    leaves_held.erase(std::remove_if(leaves_held.begin(), leaves_held.end(), absent),
                      leaves_held.end());
}

// Use the same control-flow walk in both passes. Read only the previous
// round so declaration order cannot change the depth bound: a function that
// calls no deeper than n is exact after n rounds, so without recursion the
// rounds agree before the bound (CP 9.13h). When they do not, a lock may be
// missing from a summary, and the lint says so.
void TartarusASTVisitor::buildSummaries() {
    const size_t bound = SliceFuncs_.size() + 2;
    for (size_t round = 0; round < bound; ++round) {
        decltype(Summaries_) next;
        for (auto *fn : SliceFuncs_) {
            Building_ = &next[fn->getCanonicalDecl()];
            checkLockDiscipline(fn);
        }
        Building_ = nullptr;
        if (next == Summaries_) {
            return;
        }
        Summaries_ = std::move(next);
    }
    if (!SliceFuncs_.empty()) {
        addDiag("T-LINT-ERROR", SliceFuncs_.front()->getLocation(),
                "The locks that the functions of this file take and leave held did not settle, "
                "so the lock rules did not judge all of it.",
                "Remove the recursion among the functions that lock: their locks then follow from the call graph.");
    }
}

void TartarusASTVisitor::applyLockCalls(const clang::FunctionDecl *fn,
                                        const clang::Stmt *s, HeldLocksList &held) {
    if (!s || llvm::isa<clang::UnaryExprOrTypeTraitExpr>(s)) {
        return;
    }
    for (auto *child : s->children()) {
        applyLockCalls(fn, child, held);
    }
    auto *call = llvm::dyn_cast<clang::CallExpr>(s);
    auto *callee = call ? call->getDirectCallee() : nullptr;
    if (!callee) {
        return;
    }
    auto &edges = Building_ ? Building_->edges : LockOrderEdges_;
    auto contains = [&](const MutexId &id) {
        return std::find(held.begin(), held.end(), id) != held.end();
    };
    auto deadlock = [&](const MutexId &id, const std::string &chain) {
        if (!Building_) {
            addDiag("T-L1-CONCURRENT-LOCK", call->getBeginLoc(),
                    "Self-deadlock: mutex '" + id.label + "' is already locked in this path." +
                        (chain.empty() ? "" : " Call chain: " + fn->getNameAsString() + " -> " + chain),
                    "Do not re-acquire a mutex that is already held." + id.detail());
        }
    };
    auto acquire = [&](const MutexId &id, const std::string &chain) {
        if (Building_) {
            Building_->acquires.emplace(id, fn->getNameAsString() +
                                             (chain.empty() ? "" : " -> " + chain));
        }
        if (contains(id)) {
            deadlock(id, chain);
            return;
        }
        for (const auto &prev : held) {
            edges[prev].insert(id);
            if (!Building_) {
                LockEdgeAt_.try_emplace({prev, id}, call->getBeginLoc());
                recordLockOrderEdge(prev, id, fn, call->getBeginLoc());
            }
        }
    };

    const auto name = callee->getNameAsString();
    const bool c11 = Ctx_.getLangOpts().C11;
    const bool runtime = (name == "t_mutex_lock" || name == "t_mutex_unlock") &&
                         isDeclaredInTartarusRuntime(callee);
    const bool lock = (runtime && name == "t_mutex_lock") || (c11 && name == "mtx_lock");
    const bool unlock = (runtime && name == "t_mutex_unlock") || (c11 && name == "mtx_unlock");
    if ((lock || unlock) && call->getNumArgs()) {
        auto id = mutexId(call->getArg(0), Ctx_);
        if (lock) {
            acquire(id, "");
            if (!contains(id)) {
                held.push_back(id);
            }
        } else {
            if (Building_) {
                Building_->releases.insert(id);
            }
            auto it = std::find(held.begin(), held.end(), id);
            if (it != held.end()) {
                held.erase(it);
            } else if (Building_) {
                Building_->consumes.insert(id);
            } else {
                addDiag("T-L1-CONCURRENT-LOCK", call->getBeginLoc(),
                        "Unlocking mutex '" + id.label + "' without holding it first.",
                        "Pair every t_mutex_unlock() with a prior t_mutex_lock()." + id.detail());
            }
        }
        return;
    }
    auto it = Summaries_.find(callee->getCanonicalDecl());
    if (it == Summaries_.end()) {
        return;
    }
    const auto &summary = it->second;
    auto bind = [&](const MutexId &id) { return bindMutex(id, call, Ctx_); };
    for (const auto &[id, chain] : summary.acquires) {
        acquire(bind(id), chain);
    }
    // Two formal parameters can become the same mutex only at the caller.
    for (const auto &[from, targets] : summary.edges) {
        auto first = bind(from);
        for (const auto &to : targets) {
            auto second = bind(to);
            if (first == second) {
                deadlock(second, callee->getNameAsString());
            } else {
                edges[first].insert(second);
                if (!Building_) {
                    LockEdgeAt_.try_emplace({first, second}, call->getBeginLoc());
                }
                if (!Building_ && (llvm::isa_and_nonnull<clang::ParmVarDecl>(from.root) ||
                                   llvm::isa_and_nonnull<clang::ParmVarDecl>(to.root))) {
                    recordLockOrderEdge(first, second, fn, call->getBeginLoc());
                }
            }
        }
    }
    if (Building_) {
        for (const auto &id : summary.releases) {
            Building_->releases.insert(bind(id));
        }
    }
    // Balanced internal releases must never erase the caller's own lock.
    for (const auto &id : summary.consumes) {
        auto actual = bind(id);
        auto pos = std::find(held.begin(), held.end(), actual);
        if (pos != held.end()) {
            held.erase(pos);
        } else if (Building_) {
            Building_->consumes.insert(actual);
        }
    }
    for (const auto &id : summary.leaves_held) {
        auto actual = bind(id);
        if (!contains(actual)) {
            held.push_back(actual);
        }
    }
}

void TartarusASTVisitor::recordLockOrderEdge(const MutexId &from, const MutexId &to,
                                             const clang::FunctionDecl *fn,
                                             clang::SourceLocation loc) {
    CanonicalLockKey fk = canonicalLockKey(from, Ctx_, Cfg_);
    CanonicalLockKey tk = canonicalLockKey(to, Ctx_, Cfg_);
    unsigned line = 0;
    std::string file = presumedFile(loc, Ctx_, Cfg_, &line);
    if (file.empty()) {
        file = makeRelativeFile(getFileForLoc(loc), Cfg_);
    }
    std::string funcName = fn ? fn->getNameAsString() : "";
    bool unresolved = fk.unresolved || tk.unresolved;
    LockOrderRecords_.push_back(
        LockOrderEdgeRecord{fk.key, tk.key, file, line, funcName, unresolved});
    if (unresolved) {
        LockOrderNotes_.push_back(
            "edge " + fk.key + " -> " + tk.key + " at " + file + ":" + std::to_string(line) +
            " (" + funcName + ") passes through an unresolved mutex identity");
    }
}

void TartarusASTVisitor::writeLockOrderJSON() {
    if (Cfg_.outdir.empty() || Cfg_.mode != "concurrent") {
        return;
    }
    const auto &sm = Ctx_.getSourceManager();
    auto entry = sm.getFileEntryRefForID(sm.getMainFileID());
    if (!entry) {
        return;
    }
    std::string mainPath = entry->getName().str();
    if (!isPathInSlice(mainPath, Cfg_)) {
        return;
    }
    std::string tuRel = makeRelativeFile(mainPath, Cfg_);
    if (Cfg_.ext_ident_headers.count(tuRel) != 0) {
        return;
    }
    std::string outPath = Cfg_.outdir + "/lockorder." + sanitizeTUFilename(tuRel) + ".json";

    std::sort(LockOrderRecords_.begin(), LockOrderRecords_.end());
    LockOrderRecords_.erase(std::unique(LockOrderRecords_.begin(), LockOrderRecords_.end()),
                            LockOrderRecords_.end());
    std::sort(LockOrderNotes_.begin(), LockOrderNotes_.end());
    LockOrderNotes_.erase(std::unique(LockOrderNotes_.begin(), LockOrderNotes_.end()),
                          LockOrderNotes_.end());

    llvm::json::Array edgesArr;
    for (const auto &rec : LockOrderRecords_) {
        llvm::json::Object obj;
        obj["from"] = rec.from;
        obj["to"] = rec.to;
        obj["file"] = rec.file;
        obj["line"] = static_cast<int64_t>(rec.line);
        obj["function"] = rec.function;
        if (rec.unresolved) {
            obj["unresolved"] = true;
        }
        edgesArr.push_back(std::move(obj));
    }

    llvm::json::Object root;
    root["tu"] = tuRel;
    root["edges"] = std::move(edgesArr);
    if (!LockOrderNotes_.empty()) {
        llvm::json::Array notesArr;
        for (const auto &note : LockOrderNotes_) {
            notesArr.push_back(note);
        }
        root["notes"] = std::move(notesArr);
    }

    std::error_code ec;
    llvm::raw_fd_ostream out(outPath, ec, llvm::sys::fs::OF_Text);
    if (ec) {
        LintDiagnostic d;
        d.rule_id = "T-LINT-ERROR";
        d.severity = "error";
        d.file = tuRel;
        d.line = 1;
        d.column = 1;
        d.message = "Failed to write lock-order edge file '" + outPath + "': " + ec.message();
        d.hint = "Ensure the --outdir directory exists and is writable.";
        Diags_.push_back(std::move(d));
        return;
    }
    out << llvm::json::Value(std::move(root)) << "\n";
}
} // namespace tartarus

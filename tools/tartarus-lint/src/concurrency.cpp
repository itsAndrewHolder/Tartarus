#include "concurrency.h"
#include "checks_ast.h"
#include "llvm/Support/raw_ostream.h"
#include <algorithm>

namespace tartarus {
namespace {
const clang::Expr *addressed(const clang::Expr *arg) {
    auto *op = llvm::dyn_cast<clang::UnaryOperator>(arg->IgnoreParenCasts());
    return op && op->getOpcode() == clang::UO_AddrOf
        ? op->getSubExpr()->IgnoreParenCasts() : nullptr;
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
// round so declaration order cannot change the eight-round depth bound.
void TartarusASTVisitor::buildSummaries() {
    for (unsigned round = 0; round < 8; ++round) {
        decltype(Summaries_) next;
        for (auto *fn : SliceFuncs_) {
            Building_ = &next[fn->getCanonicalDecl()];
            checkLockDiscipline(fn);
        }
        Building_ = nullptr;
        if (next == Summaries_) {
            break;
        }
        Summaries_ = std::move(next);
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
} // namespace tartarus

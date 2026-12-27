#include "checks_threads.h"
#include "checks_misra25.h"

#include "clang/AST/Expr.h"
#include "clang/AST/Stmt.h"
#include "clang/Analysis/CFG.h"
#include "clang/Basic/SourceManager.h"
#include "llvm/Support/FileSystem.h"
#include "llvm/Support/JSON.h"
#include "llvm/Support/raw_ostream.h"

#include <algorithm>
#include <functional>
#include <map>
#include <set>
#include <string>
#include <system_error>
#include <vector>

namespace tartarus {

namespace {

enum class ThreadObjKind {
    None,
    Thrd,
    Mtx,
    Cnd,
    Tss,
    OnceFlag,
};

// Walk type sugar BEFORE canonicalization: glibc typedefs thrd_t to unsigned
// long and tss_t to unsigned int, which canonicalization would erase.
ThreadObjKind directThreadObjKind(clang::QualType qt) {
    while (!qt.isNull()) {
        qt = qt.getLocalUnqualifiedType();
        if (const auto *td = llvm::dyn_cast<clang::TypedefType>(qt.getTypePtr())) {
            llvm::StringRef name = td->getDecl()->getName();
            if (name == "thrd_t") {
                return ThreadObjKind::Thrd;
            }
            if (name == "mtx_t") {
                return ThreadObjKind::Mtx;
            }
            if (name == "cnd_t") {
                return ThreadObjKind::Cnd;
            }
            if (name == "tss_t") {
                return ThreadObjKind::Tss;
            }
            if (name == "once_flag") {
                return ThreadObjKind::OnceFlag;
            }
            qt = td->desugar();
            continue;
        }
        if (const auto *elab = llvm::dyn_cast<clang::ElaboratedType>(qt.getTypePtr())) {
            qt = elab->getNamedType();
            continue;
        }
        if (const auto *paren = llvm::dyn_cast<clang::ParenType>(qt.getTypePtr())) {
            qt = paren->getInnerType();
            continue;
        }
        if (const auto *attr = llvm::dyn_cast<clang::AttributedType>(qt.getTypePtr())) {
            qt = attr->getModifiedType();
            continue;
        }
        break;
    }
    return ThreadObjKind::None;
}

bool isRule2212Kind(ThreadObjKind k) {
    return k == ThreadObjKind::Thrd || k == ThreadObjKind::Mtx ||
           k == ThreadObjKind::Cnd || k == ThreadObjKind::Tss;
}

ThreadObjKind containsThreadObjKindImpl(clang::QualType qt,
                                        bool includeOnceFlag,
                                        std::set<const clang::RecordDecl *> &seen) {
    if (qt.isNull()) {
        return ThreadObjKind::None;
    }
    ThreadObjKind direct = directThreadObjKind(qt);
    if (direct != ThreadObjKind::None) {
        if (includeOnceFlag || direct != ThreadObjKind::OnceFlag) {
            return direct;
        }
    }
    if (const auto *arr = llvm::dyn_cast<clang::ArrayType>(qt.getTypePtr())) {
        return containsThreadObjKindImpl(arr->getElementType(), includeOnceFlag, seen);
    }
    if (const auto *arr = llvm::dyn_cast<clang::ArrayType>(qt.getCanonicalType().getTypePtr())) {
        return containsThreadObjKindImpl(arr->getElementType(), includeOnceFlag, seen);
    }
    if (const auto *rt = qt->getAs<clang::RecordType>()) {
        const clang::RecordDecl *rd = rt->getDecl()->getDefinition();
        if (rd && seen.insert(rd).second) {
            for (const clang::FieldDecl *fd : rd->fields()) {
                ThreadObjKind fk = containsThreadObjKindImpl(fd->getType(), includeOnceFlag, seen);
                if (fk != ThreadObjKind::None) {
                    return fk;
                }
            }
        }
    }
    return ThreadObjKind::None;
}

ThreadObjKind containsRule2212Kind(clang::QualType qt) {
    std::set<const clang::RecordDecl *> seen;
    return containsThreadObjKindImpl(qt, false, seen);
}

bool isAllocFunction(llvm::StringRef name) {
    return name == "malloc" || name == "calloc" || name == "realloc" || name == "aligned_alloc";
}

bool isMemoryOpFunction(llvm::StringRef name) {
    return name == "memcpy" || name == "memmove" || name == "memset" || name == "memcmp";
}

bool exprIsAllocCall(const clang::Expr *e) {
    if (!e) {
        return false;
    }
    e = e->IgnoreParenCasts();
    const auto *ce = llvm::dyn_cast<clang::CallExpr>(e);
    if (!ce) {
        return false;
    }
    const clang::FunctionDecl *callee = ce->getDirectCallee();
    return callee && isAllocFunction(callee->getName());
}

bool exprContainsSizeofThreadObj(const clang::Stmt *s) {
    if (!s) {
        return false;
    }
    if (const auto *ue = llvm::dyn_cast<clang::UnaryExprOrTypeTraitExpr>(s)) {
        if (ue->getKind() == clang::UETT_SizeOf) {
            clang::QualType qt = ue->isArgumentType() ? ue->getArgumentType()
                                                      : ue->getArgumentExpr()->getType();
            if (containsRule2212Kind(qt) != ThreadObjKind::None) {
                return true;
            }
        }
    }
    for (const clang::Stmt *child : s->children()) {
        if (exprContainsSizeofThreadObj(child)) {
            return true;
        }
    }
    return false;
}

// Canonical identity for BOTH by-value (thrd_join(t, ...), tss_get(k)) and
// by-address (thrd_create(&t, ...), mtx_lock(&m)) arguments so t and &t match.
MutexId threadObjId(const clang::Expr *arg, const clang::ASTContext &ctx) {
    if (!arg) {
        return mutexId(nullptr, ctx);
    }
    const clang::Expr *e = arg->IgnoreParenImpCasts();
    if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(e)) {
        if (uo->getOpcode() == clang::UO_AddrOf) {
            return mutexId(arg, ctx);
        }
    }
    // Strip explicit cast only if it does not hide a non-pointer conversion.
    if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
        if (const auto *vd = llvm::dyn_cast<clang::ValueDecl>(dre->getDecl())) {
            if (!vd->getType()->isPointerType() && !vd->getType()->isArrayType()) {
                MutexId id;
                id.root = vd->getCanonicalDecl();
                id.label = vd->getNameAsString();
                return id;
            }
        }
    }
    if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(e)) {
        if (!me->getType()->isPointerType()) {
            MutexId id;
            std::vector<const clang::FieldDecl *> rev;
            const clang::Expr *cur = me;
            while (const auto *m = llvm::dyn_cast<clang::MemberExpr>(cur->IgnoreParenImpCasts())) {
                const auto *fd = llvm::dyn_cast<clang::FieldDecl>(m->getMemberDecl());
                if (!fd) {
                    return mutexId(arg, ctx);
                }
                rev.push_back(fd->getCanonicalDecl());
                cur = m->getBase();
            }
            cur = cur->IgnoreParenImpCasts();
            if (const auto *d = llvm::dyn_cast<clang::DeclRefExpr>(cur)) {
                id.root = d->getDecl()->getCanonicalDecl();
                id.fields.assign(rev.rbegin(), rev.rend());
                id.label = d->getDecl()->getNameAsString();
                for (const clang::FieldDecl *f : id.fields) {
                    id.label += "." + f->getNameAsString();
                }
                return id;
            }
        }
    }
    return mutexId(arg, ctx);
}

// Collect CallExprs owned by `root` in evaluation order without re-visiting any
// sub-statement that is already an independent CFGStmt element of the same block.
void collectOwnedCalls(const clang::Stmt *s,
                       const clang::Stmt *root,
                       const std::set<const clang::Stmt *> &blockStmts,
                       std::vector<const clang::CallExpr *> &out) {
    if (!s) {
        return;
    }
    if (s != root && blockStmts.count(s) > 0) {
        return;
    }
    if (llvm::isa<clang::UnaryExprOrTypeTraitExpr>(s)) {
        return;
    }
    for (const clang::Stmt *child : s->children()) {
        collectOwnedCalls(child, root, blockStmts, out);
    }
    if (const auto *ce = llvm::dyn_cast<clang::CallExpr>(s)) {
        out.push_back(ce);
    }
}

void collectAllCallsInStmt(const clang::Stmt *s, std::vector<const clang::CallExpr *> &out) {
    if (!s || llvm::isa<clang::UnaryExprOrTypeTraitExpr>(s)) {
        return;
    }
    for (const clang::Stmt *child : s->children()) {
        collectAllCallsInStmt(child, out);
    }
    if (const auto *ce = llvm::dyn_cast<clang::CallExpr>(s)) {
        out.push_back(ce);
    }
}

const clang::FunctionDecl *extractFunctionArg(const clang::Expr *e) {
    if (!e) {
        return nullptr;
    }
    e = e->IgnoreParenImpCasts();
    if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(e)) {
        if (uo->getOpcode() == clang::UO_AddrOf) {
            e = uo->getSubExpr()->IgnoreParenImpCasts();
        }
    }
    if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
        if (const auto *fd = llvm::dyn_cast<clang::FunctionDecl>(dre->getDecl())) {
            return fd->getCanonicalDecl();
        }
    }
    return nullptr;
}

bool isInternalOrLocalMutexId(const MutexId &id) {
    if (!id.root || id.opaque) {
        return false;
    }
    if (const auto *vd = llvm::dyn_cast<clang::VarDecl>(id.root)) {
        if (llvm::isa<clang::ParmVarDecl>(vd)) {
            return false;
        }
        return vd->isLocalVarDecl() || vd->getStorageClass() == clang::SC_Static;
    }
    return false;
}

// Per-function summaries for Rules 22.11, 22.14, and 22.15.
struct FuncThreadSummary {
    // 22.11
    std::set<MutexId> creates;
    std::set<MutexId> joins;
    std::set<MutexId> detaches;
    // 22.14
    std::set<MutexId> mustInits;
    std::set<MutexId> mayInits;
    std::set<MutexId> usesBeforeInit;
    std::set<MutexId> destroys;
    // 22.15
    std::set<MutexId> syncObjectsTouched;
    bool touchesParamSync = false;

    bool operator==(const FuncThreadSummary &b) const {
        return creates == b.creates && joins == b.joins && detaches == b.detaches &&
               mustInits == b.mustInits && mayInits == b.mayInits &&
               usesBeforeInit == b.usesBeforeInit && destroys == b.destroys &&
               syncObjectsTouched == b.syncObjectsTouched &&
               touchesParamSync == b.touchesParamSync;
    }
};

// A thread entry starts with no locks, even if its creator holds some.
// Keep alternatives per identity, not the cross product of whole paths.
// A small saturated depth makes loop joins finite while retaining recursion.
struct Ownership {
    std::map<MutexId, std::set<unsigned>> depths;
    std::set<MutexId> liveKeys;
    std::map<MutexId, unsigned> flags;

    bool lacks(const MutexId &id, unsigned bit) const {
        auto it = flags.find(id);
        return bit && it != flags.end() && !(it->second & bit);
    }

    bool join(const Ownership &other) {
        auto before = depths;
        for (auto &[id, levels] : depths) {
            if (!other.depths.count(id)) levels.insert(0);
        }
        for (const auto &[id, levels] : other.depths) {
            auto &dst = depths[id];
            if (dst.empty()) dst.insert(0);
            dst.insert(levels.begin(), levels.end());
        }
        bool changed = false;
        for (auto &[id, bits] : flags) {
            auto it = other.flags.find(id);
            unsigned merged = bits | (it == other.flags.end() ? ~0U : it->second);
            changed |= merged != bits;
            bits = merged;
        }
        auto count = liveKeys.size();
        liveKeys.insert(other.liveKeys.begin(), other.liveKeys.end());
        return changed || depths != before || count != liveKeys.size();
    }
};

bool knownObject(const MutexId &id) {
    auto *var = llvm::dyn_cast_or_null<clang::VarDecl>(id.root);
    return var && !id.opaque && !var->getType()->isPointerType() &&
           !llvm::isa<clang::ParmVarDecl>(var);
}

// Read the bits from the target's <threads.h>, not the host ABI.
struct MutexTypes {
    unsigned recursive = 0, timed = 0;
    std::map<MutexId, unsigned> possible;

    explicit MutexTypes(clang::ASTContext &ctx) {
        for (auto *decl : ctx.getTranslationUnitDecl()->decls()) {
            auto *en = llvm::dyn_cast<clang::EnumDecl>(decl);
            if (!en || !en->isCompleteDefinition()) continue;
            for (auto *value : en->enumerators()) {
                if (value->getName() == "mtx_recursive") recursive = value->getInitVal().getLimitedValue();
                if (value->getName() == "mtx_timed") timed = value->getInitVal().getLimitedValue();
            }
        }
    }

    static unsigned evaluate(const clang::Expr *flags, clang::ASTContext &ctx) {
        clang::Expr::EvalResult result;
        return flags->EvaluateAsInt(result, ctx) ? result.Val.getInt().getLimitedValue() : ~0U;
    }
};

struct Block2211State {
    // Bit 1 = mayJoined, Bit 2 = mayDetached
    std::map<MutexId, unsigned> flags;
    bool operator==(const Block2211State &b) const { return flags == b.flags; }
};

struct Block2214State {
    bool reachable = false;
    std::set<MutexId> mustInit;
    bool operator==(const Block2214State &b) const {
        return reachable == b.reachable && mustInit == b.mustInit;
    }
};

struct ActiveThreadInfo {
    std::string workerName;
    std::set<MutexId> usedSync;
    bool detached = false;
    bool operator==(const ActiveThreadInfo &b) const {
        return workerName == b.workerName && usedSync == b.usedSync &&
               detached == b.detached;
    }
};

struct Block2215State {
    std::map<MutexId, ActiveThreadInfo> activeThreads;
    bool operator==(const Block2215State &b) const {
        return activeThreads == b.activeThreads;
    }
};

bool isSyncInitCall(llvm::StringRef name, unsigned &argIdx) {
    if (name == "mtx_init" || name == "cnd_init" || name == "tss_create") {
        argIdx = 0;
        return true;
    }
    return false;
}

bool isSyncDestroyCall(llvm::StringRef name, unsigned &argIdx) {
    if (name == "mtx_destroy" || name == "cnd_destroy" || name == "tss_delete") {
        argIdx = 0;
        return true;
    }
    return false;
}

void collectSyncUseArgs(const clang::CallExpr *ce,
                        llvm::StringRef name,
                        std::vector<const clang::Expr *> &out) {
    if (name == "mtx_lock" || name == "mtx_trylock" || name == "mtx_timedlock" ||
        name == "mtx_unlock" || name == "mtx_destroy" ||
        name == "cnd_signal" || name == "cnd_broadcast" || name == "cnd_destroy" ||
        name == "tss_get" || name == "tss_set" || name == "tss_delete") {
        if (ce->getNumArgs() >= 1) {
            out.push_back(ce->getArg(0));
        }
    } else if (name == "cnd_wait" || name == "cnd_timedwait") {
        if (ce->getNumArgs() >= 2) {
            out.push_back(ce->getArg(0));
            out.push_back(ce->getArg(1));
        }
    }
}

} // namespace

const clang::CallExpr *checkedAcquisition(const clang::Expr *condition, clang::ASTContext &ctx,
                                          bool &successOnTrue) {
    if (!condition) return nullptr;
    auto *cmp = llvm::dyn_cast<clang::BinaryOperator>(condition->IgnoreParenImpCasts());
    if (!cmp || !cmp->isEqualityOp()) return nullptr;
    auto *lhs = cmp->getLHS()->IgnoreParenImpCasts();
    auto *rhs = cmp->getRHS()->IgnoreParenImpCasts();
    if (!llvm::isa<clang::CallExpr>(lhs)) std::swap(lhs, rhs);
    auto *call = llvm::dyn_cast<clang::CallExpr>(lhs);
    if (!call || !call->getNumArgs()) return nullptr;
    clang::Expr::EvalResult value;
    if (!rhs->EvaluateAsInt(value, ctx)) return nullptr;
    bool success = false;
    for (auto *decl : ctx.getTranslationUnitDecl()->lookup(&ctx.Idents.get("thrd_success"))) {
        auto *item = llvm::dyn_cast<clang::EnumConstantDecl>(decl);
        if (item && llvm::APSInt::isSameValue(item->getInitVal(), value.Val.getInt())) {
            success = true;
            break;
        }
    }
    if (!success) return nullptr;
    auto *target = call->getDirectCallee();
    if (!target) return nullptr;
    auto name = target->getName();
    if (name != "mtx_lock" && name != "mtx_timedlock" && name != "mtx_trylock") return nullptr;
    successOnTrue = cmp->getOpcode() == clang::BO_EQ;
    return call;
}

bool isThreadCreationApiName(const std::string &Name) {
    return Name == "t_os_thread_create" || Name == "pthread_create" ||
           Name == "thrd_create" || Name == "CreateThread" ||
           Name == "_beginthread" || Name == "_beginthreadex" ||
           Name == "clone";
}

ThreadCreateSites::ThreadCreateSites(clang::ASTContext &Ctx, const LintConfig &Cfg)
    : Ctx_(Ctx), Cfg_(Cfg) {}

void ThreadCreateSites::record(const std::string &callerId,
                               const clang::FunctionDecl *callee,
                               clang::SourceLocation loc,
                               const char *kind) {
    if (!callee || !kind || loc.isInvalid()) {
        return;
    }
    if (llvm::isa<clang::CXXMethodDecl>(callee)) {
        return;
    }
    const clang::DeclContext *dc = callee->getDeclContext();
    if (dc && !dc->isTranslationUnit() && !callee->isExternC()) {
        return;
    }
    const std::string name = callee->getNameAsString();
    if (!isThreadCreationApiName(name)) {
        return;
    }
    const clang::SourceManager &SM = Ctx_.getSourceManager();
    const clang::SourceLocation expLoc = SM.getExpansionLoc(loc);
    if (expLoc.isInvalid() || SM.isInSystemHeader(expLoc)) {
        return;
    }
    const std::string rawPath = SM.getFilename(expLoc).str();
    if (rawPath.empty() || !isPathInSlice(rawPath, Cfg_) || isTestFile(rawPath, Cfg_)) {
        return;
    }
    const std::string relFile = makeRelativeFile(rawPath, Cfg_);
    if (Cfg_.ext_ident_headers.count(relFile) != 0) {
        return;
    }
    unsigned line = SM.getExpansionLineNumber(expLoc);
    unsigned col = SM.getExpansionColumnNumber(expLoc);
    if (line == 0) {
        line = 1;
    }
    if (col == 0) {
        col = 1;
    }
    auto key = std::make_tuple(callerId, name, std::string(kind), relFile, line, col);
    if (!Seen_.insert(key).second) {
        return;
    }
    Site s;
    s.callerId = callerId;
    s.callee = name;
    s.kind = kind;
    s.file = relFile;
    s.line = line;
    s.column = col;
    Sites_.push_back(std::move(s));
}

void ThreadCreateSites::write(const std::string &tuRel,
                              const std::string &sanitizedTU,
                              std::vector<LintDiagnostic> &diags) const {
    if (Cfg_.outdir.empty()) {
        return;
    }
    llvm::json::Array arr;
    for (const Site &s : Sites_) {
        llvm::json::Object obj;
        obj["caller_id"] = s.callerId;
        obj["callee"] = s.callee;
        obj["kind"] = s.kind;
        obj["file"] = s.file;
        obj["line"] = static_cast<int64_t>(s.line);
        obj["column"] = static_cast<int64_t>(s.column);
        arr.push_back(std::move(obj));
    }
    llvm::json::Object root;
    root["tu"] = tuRel;
    root["sites"] = std::move(arr);

    const std::string outPath = Cfg_.outdir + "/threadcreate." + sanitizedTU + ".json";
    std::error_code ec;
    llvm::raw_fd_ostream out(outPath, ec, llvm::sys::fs::OF_Text);
    if (ec) {
        LintDiagnostic d;
        d.rule_id = "T-LINT-ERROR";
        d.severity = "error";
        d.file = tuRel;
        d.line = 1;
        d.column = 1;
        d.message = "Failed to write thread-create file '" + outPath + "': " + ec.message();
        d.hint = "Ensure the --outdir directory exists and is writable.";
        diags.push_back(std::move(d));
        return;
    }
    out << llvm::json::Value(std::move(root)) << "\n";
    out.flush();
    if (out.has_error()) {
        out.clear_error();
        LintDiagnostic d;
        d.rule_id = "T-LINT-ERROR";
        d.severity = "error";
        d.file = tuRel;
        d.line = 1;
        d.column = 1;
        d.message = "Failed to flush thread-create file '" + outPath + "'";
        d.hint = "Ensure the --outdir directory has sufficient disk space.";
        diags.push_back(std::move(d));
    }
}

bool threadsRulesActive(const clang::ASTContext &Ctx, const LintConfig &Cfg) {
    if (Cfg.quarantine) {
        return false;
    }
    const clang::LangOptions &lo = Ctx.getLangOpts();
    if (!lo.C11 || lo.C23 || lo.CPlusPlus || lo.GNUMode) {
        return false;
    }
    std::string d = !Cfg.dialect.empty() ? Cfg.dialect : detectDialect(lo);
    return d == "c11" || d == "c17";
}

bool isC11ThreadOrSyncType(clang::QualType QT) {
    while (!QT.isNull() && directThreadObjKind(QT) == ThreadObjKind::None && QT->isArrayType()) {
        QT = QT->castAsArrayTypeUnsafe()->getElementType();
    }
    return !QT.isNull() && directThreadObjKind(QT) != ThreadObjKind::None;
}

bool holdsC11SyncObject(clang::QualType QT) {
    std::set<const clang::RecordDecl *> seen;
    return containsThreadObjKindImpl(QT, true, seen) != ThreadObjKind::None;
}

bool isC11SyncApiCallName(const std::string &Name) {
    return Name == "mtx_init" || Name == "mtx_destroy" || Name == "mtx_lock" ||
           Name == "mtx_trylock" || Name == "mtx_timedlock" || Name == "mtx_unlock" ||
           Name == "cnd_init" || Name == "cnd_destroy" || Name == "cnd_signal" ||
           Name == "cnd_broadcast" || Name == "cnd_wait" || Name == "cnd_timedwait";
}

ThreadsVisitor::ThreadsVisitor(clang::ASTContext &Ctx,
                               const LintConfig &Cfg,
                               std::vector<LintDiagnostic> &Diags,
                               const std::map<const clang::FunctionDecl *, LockSummary> &LockSummaries)
    : Ctx_(Ctx), Cfg_(Cfg), Diags_(Diags), LockSummaries_(LockSummaries) {}

bool ThreadsVisitor::locInSlice(clang::SourceLocation Loc) const {
    const clang::SourceManager &SM = Ctx_.getSourceManager();
    clang::SourceLocation expLoc = SM.getExpansionLoc(Loc);
    if (expLoc.isInvalid()) {
        return false;
    }
    return isPathInSlice(SM.getFilename(expLoc).str(), Cfg_);
}

void ThreadsVisitor::addDiag(const std::string &RuleID,
                             clang::SourceLocation Loc,
                             const std::string &Msg,
                             const std::string &Hint, const char *Severity) {
    const clang::SourceManager &SM = Ctx_.getSourceManager();
    clang::SourceLocation expLoc = SM.getExpansionLoc(Loc);
    if (expLoc.isInvalid()) {
        return;
    }
    std::string rawFile = SM.getFilename(expLoc).str();
    if (!isPathInSlice(rawFile, Cfg_)) {
        return;
    }
    std::string relFile = makeRelativeFile(rawFile, Cfg_);
    unsigned line = SM.getSpellingLineNumber(expLoc);
    unsigned col = SM.getSpellingColumnNumber(expLoc);
    auto key = std::make_tuple(RuleID, relFile, line, col);
    if (!Reported_.insert(key).second) {
        return;
    }
    LintDiagnostic d;
    d.rule_id = RuleID;
    d.severity = Severity;
    d.file = relFile;
    d.line = line;
    d.column = col;
    d.message = Msg;
    d.hint = Hint;
    Diags_.push_back(std::move(d));
}

void ThreadsVisitor::run() {
    if (!threadsRulesActive(Ctx_, Cfg_)) {
        return;
    }
    TraverseDecl(Ctx_.getTranslationUnitDecl());
    checkThreadLifecycleAndDestroy();
}

bool ThreadsVisitor::VisitFunctionDecl(clang::FunctionDecl *FD) {
    if (!FD || !FD->doesThisDeclarationHaveABody() || !locInSlice(FD->getLocation())) {
        return true;
    }
    SliceFuncs_.push_back(FD);
    return true;
}

bool ThreadsVisitor::VisitVarDecl(clang::VarDecl *VD) {
    if (!VD || VD->isImplicit() || !locInSlice(VD->getLocation())) {
        return true;
    }
    clang::QualType qt = VD->getType();

    // Rule 22.13: automatic storage duration for thread/sync objects (or struct/array containing one).
    ThreadObjKind contained = containsRule2212Kind(qt);
    if (contained != ThreadObjKind::None) {
        if (llvm::isa<clang::ParmVarDecl>(VD)) {
            if (contained == ThreadObjKind::Mtx || contained == ThreadObjKind::Cnd) {
                addDiag("T-L1-MISRA-22-13", VD->getLocation(),
                        "Thread synchronization parameter '" + VD->getNameAsString() +
                            "' has automatic storage duration; pass by pointer instead.",
                        "Pass a pointer to a static or thread-local synchronization object.");
            }
        } else if (VD->getStorageDuration() == clang::SD_Automatic) {
            addDiag("T-L1-MISRA-22-13", VD->getLocation(),
                    "C11 thread or synchronization object '" + VD->getNameAsString() +
                        "' has automatic storage duration (Rule 22.13).",
                    "Declare thrd_t, mtx_t, cnd_t and tss_t objects with static or _Thread_local storage duration.");
        }
    }

    // Rule 22.13: dynamic allocation assigned into a pointer to a thread/sync object.
    if (qt->isPointerType() && VD->hasInit()) {
        clang::QualType pointee = qt->getPointeeType();
        if (containsRule2212Kind(pointee) != ThreadObjKind::None && exprIsAllocCall(VD->getInit())) {
            addDiag("T-L1-MISRA-22-13", VD->getInit()->getBeginLoc(),
                    "C11 thread or synchronization object allocated dynamically for '" +
                        VD->getNameAsString() + "' (Rule 22.13).",
                    "Use static or _Thread_local storage duration instead of dynamic allocation.");
        }
    }

    // Rule 22.12: direct explicit initialization / copy of a thread/sync object.
    if (isRule2212Kind(directThreadObjKind(qt)) && VD->hasInit()) {
        addDiag("T-L1-MISRA-22-12", VD->getInit()->getBeginLoc(),
                "C11 thread or synchronization object '" + VD->getNameAsString() +
                    "' initialized directly outside the standard thread API (Rule 22.12).",
                "Leave the object default zero-initialized and initialize it via mtx_init(), cnd_init(), thrd_create(), or tss_create().");
    }

    return true;
}

bool ThreadsVisitor::VisitUnaryExprOrTypeTraitExpr(clang::UnaryExprOrTypeTraitExpr *E) {
    if (!E || !locInSlice(E->getBeginLoc())) {
        return true;
    }
    if (E->getKind() != clang::UETT_SizeOf && E->getKind() != clang::UETT_AlignOf) {
        return true;
    }
    clang::QualType qt = E->isArgumentType() ? E->getArgumentType()
                                             : E->getArgumentExpr()->getType();
    if (isRule2212Kind(directThreadObjKind(qt))) {
        addDiag("T-L1-MISRA-22-12", E->getBeginLoc(),
                "Applying sizeof/_Alignof to a C11 thread or synchronization object is forbidden (Rule 22.12).",
                "Interact with thrd_t, mtx_t, cnd_t and tss_t solely through the standard <threads.h> functions.");
    }
    return true;
}

bool ThreadsVisitor::VisitMemberExpr(clang::MemberExpr *ME) {
    if (!ME || !locInSlice(ME->getBeginLoc())) {
        return true;
    }
    const clang::Expr *base = ME->getBase();
    if (!base) {
        return true;
    }
    clang::QualType baseTy = base->getType();
    if (ME->isArrow() && baseTy->isPointerType()) {
        baseTy = baseTy->getPointeeType();
    }
    if (isRule2212Kind(directThreadObjKind(baseTy))) {
        addDiag("T-L1-MISRA-22-12", ME->getMemberLoc(),
                "Direct member access on a C11 thread or synchronization object is forbidden (Rule 22.12).",
                "Use only the standard <threads.h> functions; never inspect internal representation fields.");
    }
    return true;
}

bool ThreadsVisitor::VisitBinaryOperator(clang::BinaryOperator *BO) {
    if (!BO || !locInSlice(BO->getOperatorLoc())) {
        return true;
    }
    clang::QualType lhsTy = BO->getLHS()->getType();
    clang::QualType rhsTy = BO->getRHS()->getType();

    // Rule 22.13: assigning malloc/calloc/realloc/aligned_alloc to pointer to thread/sync object.
    if (BO->getOpcode() == clang::BO_Assign && lhsTy->isPointerType()) {
        if (containsRule2212Kind(lhsTy->getPointeeType()) != ThreadObjKind::None &&
            exprIsAllocCall(BO->getRHS())) {
            addDiag("T-L1-MISRA-22-13", BO->getOperatorLoc(),
                    "C11 thread or synchronization object allocated dynamically (Rule 22.13).",
                    "Use static or _Thread_local storage duration instead of dynamic allocation.");
        }
    }

    // Rule 22.12: assignment, comparison, or arithmetic/bitwise on thread/sync object.
    if (isRule2212Kind(directThreadObjKind(lhsTy)) || isRule2212Kind(directThreadObjKind(rhsTy))) {
        if (BO->isAssignmentOp()) {
            addDiag("T-L1-MISRA-22-12", BO->getOperatorLoc(),
                    "Copying or assigning a C11 thread or synchronization object directly is forbidden (Rule 22.12).",
                    "Pass pointers to static or thread-local objects instead of copying them.");
        } else if (BO->isComparisonOp()) {
            addDiag("T-L1-MISRA-22-12", BO->getOperatorLoc(),
                    "Comparing C11 thread or synchronization objects with an operator is forbidden (Rule 22.12).",
                    "Use thrd_equal() to compare thrd_t handles; never compare mtx_t, cnd_t, or tss_t values.");
        } else if (!BO->isCommaOp()) {
            addDiag("T-L1-MISRA-22-12", BO->getOperatorLoc(),
                    "Performing operator '" + BO->getOpcodeStr().str() +
                        "' on a C11 thread or synchronization object is forbidden (Rule 22.12).",
                    "Interact with thrd_t, mtx_t, cnd_t and tss_t solely through the standard <threads.h> functions.");
        }
    }
    return true;
}

bool ThreadsVisitor::VisitCStyleCastExpr(clang::CStyleCastExpr *CE) {
    if (!CE || !locInSlice(CE->getBeginLoc())) {
        return true;
    }
    clang::QualType dstTy = CE->getTypeAsWritten();
    clang::QualType srcTy = CE->getSubExpr()->getType();

    // Rule 22.13: casting an allocator result to a pointer to a thread/sync object.
    if (dstTy->isPointerType() &&
        containsRule2212Kind(dstTy->getPointeeType()) != ThreadObjKind::None &&
        exprIsAllocCall(CE->getSubExpr())) {
        addDiag("T-L1-MISRA-22-13", CE->getBeginLoc(),
                "C11 thread or synchronization object allocated dynamically (Rule 22.13).",
                "Use static or _Thread_local storage duration instead of dynamic allocation.");
    }

    // Rule 22.12: casting a thread/sync object value (or pointer to one) to/from
    // an unrelated type. Allow pointer conversion to void* (e.g. thrd_create arg).
    if (isRule2212Kind(directThreadObjKind(srcTy)) || isRule2212Kind(directThreadObjKind(dstTy))) {
        addDiag("T-L1-MISRA-22-12", CE->getBeginLoc(),
                "Casting a C11 thread or synchronization object value is forbidden (Rule 22.12).",
                "Use standard <threads.h> functions without casting thread or synchronization object values.");
        return true;
    }
    if (srcTy->isPointerType() && isRule2212Kind(directThreadObjKind(srcTy->getPointeeType()))) {
        bool toVoidPtr = dstTy->isPointerType() && dstTy->getPointeeType()->isVoidType();
        bool samePtr = dstTy->isPointerType() &&
                       directThreadObjKind(dstTy->getPointeeType()) ==
                           directThreadObjKind(srcTy->getPointeeType());
        if (!toVoidPtr && !samePtr) {
            addDiag("T-L1-MISRA-22-12", CE->getBeginLoc(),
                    "Casting a pointer to a C11 thread or synchronization object to an unrelated type is forbidden (Rule 22.12).",
                    "Never inspect or alias the underlying representation of thrd_t, mtx_t, cnd_t or tss_t.");
        }
    }
    return true;
}

bool ThreadsVisitor::VisitCallExpr(clang::CallExpr *CE) {
    if (!CE || !locInSlice(CE->getBeginLoc())) {
        return true;
    }
    const clang::FunctionDecl *callee = CE->getDirectCallee();
    if (!callee) {
        return true;
    }
    llvm::StringRef name = callee->getName();

    // Rule 22.12: memcpy/memmove/memset/memcmp on a pointer to a thread/sync object.
    if (isMemoryOpFunction(name)) {
        for (unsigned i = 0; i < CE->getNumArgs(); ++i) {
            const clang::Expr *arg = CE->getArg(i)->IgnoreParenImpCasts();
            clang::QualType argTy = arg->getType();
            if (argTy->isPointerType() &&
                containsRule2212Kind(argTy->getPointeeType()) != ThreadObjKind::None) {
                addDiag("T-L1-MISRA-22-12", CE->getBeginLoc(),
                        "Passing a C11 thread or synchronization object to " + name.str() +
                            "() is forbidden (Rule 22.12).",
                        "Never copy, zero, or compare thread or synchronization objects via raw memory routines.");
                break;
            }
        }
    }

    // Rule 22.13: allocator call passing sizeof(thread/sync type).
    if (isAllocFunction(name)) {
        for (unsigned i = 0; i < CE->getNumArgs(); ++i) {
            if (exprContainsSizeofThreadObj(CE->getArg(i))) {
                addDiag("T-L1-MISRA-22-13", CE->getBeginLoc(),
                        "Allocating a C11 thread or synchronization object via " + name.str() +
                            "() is forbidden (Rule 22.13).",
                        "Declare thrd_t, mtx_t, cnd_t and tss_t objects with static or _Thread_local storage duration.");
                break;
            }
        }
    }

    return true;
}

void ThreadsVisitor::checkThreadLifecycleAndDestroy() {
    if (SliceFuncs_.empty()) {
        return;
    }

    // 1. Pre-collect TU-wide direct sync touches & direct inits per function,
    //    then run an 8-round fixed-point summary over SliceFuncs_.
    std::map<const clang::FunctionDecl *, FuncThreadSummary> summaries;
    std::set<MutexId> tuInits;

    MutexTypes types(Ctx_);
    std::map<MutexId, MutexId> pairs;
    std::set<MutexId> keys;
    std::set<const clang::FunctionDecl *> called, workers;

    // Seed direct facts from each function body.
    std::map<const clang::FunctionDecl *, std::set<const clang::FunctionDecl *>> directCallees;
    std::map<const clang::FunctionDecl *, std::set<MutexId>> localInitsInFunc;

    for (const clang::FunctionDecl *fn : SliceFuncs_) {
        const clang::FunctionDecl *canon = fn->getCanonicalDecl();
        FuncThreadSummary &sum = summaries[canon];
        std::vector<const clang::CallExpr *> calls;
        collectAllCallsInStmt(fn->getBody(), calls);
        for (const clang::CallExpr *ce : calls) {
            const clang::FunctionDecl *callee = ce->getDirectCallee();
            if (!callee) {
                continue;
            }
            llvm::StringRef cname = callee->getName();
            unsigned argIdx = 0;
            if (cname == "thrd_create" && ce->getNumArgs() >= 1) {
                sum.creates.insert(threadObjId(ce->getArg(0), Ctx_));
            } else if (cname == "thrd_join" && ce->getNumArgs() >= 1) {
                sum.joins.insert(threadObjId(ce->getArg(0), Ctx_));
            } else if (cname == "thrd_detach" && ce->getNumArgs() >= 1) {
                sum.detaches.insert(threadObjId(ce->getArg(0), Ctx_));
            } else if (isSyncInitCall(cname, argIdx) && ce->getNumArgs() > argIdx) {
                MutexId id = threadObjId(ce->getArg(argIdx), Ctx_);
                sum.mayInits.insert(id);
                tuInits.insert(id);
                localInitsInFunc[canon].insert(id);
            } else if (isSyncDestroyCall(cname, argIdx) && ce->getNumArgs() > argIdx) {
                MutexId id = threadObjId(ce->getArg(argIdx), Ctx_);
                sum.destroys.insert(id);
                sum.syncObjectsTouched.insert(id);
                if (llvm::isa_and_nonnull<clang::ParmVarDecl>(id.root)) {
                    sum.touchesParamSync = true;
                }
            }
            std::vector<const clang::Expr *> useArgs;
            collectSyncUseArgs(ce, cname, useArgs);
            for (const clang::Expr *ua : useArgs) {
                MutexId id = threadObjId(ua, Ctx_);
                sum.syncObjectsTouched.insert(id);
                if (llvm::isa_and_nonnull<clang::ParmVarDecl>(id.root)) {
                    sum.touchesParamSync = true;
                }
            }
            // If a function references a void* param (typical worker arg) and
            // casts it to a sync pointer, mark touchesParamSync.
            directCallees[canon].insert(callee->getCanonicalDecl());
            called.insert(callee->getCanonicalDecl());
            if (cname == "thrd_create" && ce->getNumArgs() >= 2) {
                workers.insert(extractFunctionArg(ce->getArg(1)));
            } else if (cname == "mtx_init" && ce->getNumArgs() >= 2) {

                // A flag is absent only when every known initialization lacks it.
                types.possible[threadObjId(ce->getArg(0), Ctx_)] |=
                    MutexTypes::evaluate(ce->getArg(1), Ctx_);
            } else if ((cname == "tss_get" || cname == "tss_set" || cname == "tss_delete" ||
                        cname == "tss_create") && ce->getNumArgs()) {
                keys.insert(threadObjId(ce->getArg(0), Ctx_));
            }
        }
        // Check if worker uses its void* parameter in any sync call via cast/local.
        if (fn->getNumParams() >= 1) {
            const clang::ParmVarDecl *p0 = fn->getParamDecl(0);
            if (p0->getType()->isVoidPointerType()) {
                for (const clang::CallExpr *ce : calls) {
                    const clang::FunctionDecl *callee = ce->getDirectCallee();
                    if (!callee) {
                        continue;
                    }
                    std::vector<const clang::Expr *> useArgs;
                    collectSyncUseArgs(ce, callee->getName(), useArgs);
                    for (const clang::Expr *ua : useArgs) {
                        MutexId id = threadObjId(ua, Ctx_);
                        if (id.root == p0->getCanonicalDecl() || id.opaque) {
                            sum.touchesParamSync = true;
                        }
                    }
                }
            }
        }
    }

    // Propagate transitive syncObjectsTouched / touchesParamSync / creates / joins / detaches / destroys
    // and compute per-function mustInits & usesBeforeInit. As with the lock
    // summaries (CP 9.13h), the rounds agree before the bound unless functions
    // recurse; then a fact may be missing, and the lint says so.
    clang::CFG::BuildOptions cfgOpts;
    const size_t bound = SliceFuncs_.size() + 2;
    bool settled = false;
    for (size_t round = 0; round < bound; ++round) {
        auto next = summaries;
        for (const clang::FunctionDecl *fn : SliceFuncs_) {
            const clang::FunctionDecl *canon = fn->getCanonicalDecl();
            FuncThreadSummary &dst = next[canon];
            std::vector<const clang::CallExpr *> calls;
            collectAllCallsInStmt(fn->getBody(), calls);
            for (const clang::CallExpr *ce : calls) {
                const clang::FunctionDecl *callee = ce->getDirectCallee();
                if (!callee) {
                    continue;
                }
                auto it = summaries.find(callee->getCanonicalDecl());
                if (it == summaries.end()) {
                    continue;
                }
                const FuncThreadSummary &cs = it->second;
                for (const MutexId &id : cs.creates) {
                    dst.creates.insert(bindMutex(id, ce, Ctx_));
                }
                for (const MutexId &id : cs.joins) {
                    dst.joins.insert(bindMutex(id, ce, Ctx_));
                }
                for (const MutexId &id : cs.detaches) {
                    dst.detaches.insert(bindMutex(id, ce, Ctx_));
                }
                for (const MutexId &id : cs.mayInits) {
                    MutexId bound = bindMutex(id, ce, Ctx_);
                    dst.mayInits.insert(bound);
                    tuInits.insert(bound);
                }
                for (const MutexId &id : cs.destroys) {
                    dst.destroys.insert(bindMutex(id, ce, Ctx_));
                }
                for (const MutexId &id : cs.syncObjectsTouched) {
                    MutexId bound = bindMutex(id, ce, Ctx_);
                    dst.syncObjectsTouched.insert(bound);
                    if (llvm::isa_and_nonnull<clang::ParmVarDecl>(bound.root)) {
                        dst.touchesParamSync = true;
                    }
                }
                if (cs.touchesParamSync) {
                    for (unsigned i = 0; i < ce->getNumArgs(); ++i) {
                        MutexId a = threadObjId(ce->getArg(i), Ctx_);
                        if (a.root && !a.opaque) {
                            dst.syncObjectsTouched.insert(a);
                        }
                    }
                }
            }

            // Compute mustInits and usesBeforeInit via CFG over fn.
            auto graph = clang::CFG::buildCFG(fn, fn->getBody(), &Ctx_, cfgOpts);
            if (!graph) {
                continue;
            }
            std::set<const clang::Stmt *> cfgStmts;
            for (const clang::CFGBlock *b : *graph) {
                if (!b) {
                    continue;
                }
                for (const auto &el : *b) {
                    if (auto cs = el.getAs<clang::CFGStmt>()) {
                        cfgStmts.insert(cs->getStmt());
                    }
                }
            }
            std::map<const clang::CFGBlock *, Block2214State> inState;
            Block2214State entry;
            entry.reachable = true;
            inState[&graph->getEntry()] = entry;

            auto stepSummary2214 = [&](const clang::CFGBlock *blk, Block2214State &cur,
                                       bool recordUses) {
                for (const auto &el : *blk) {
                    auto cs = el.getAs<clang::CFGStmt>();
                    if (!cs) {
                        continue;
                    }
                    std::vector<const clang::CallExpr *> ownedCalls;
                    collectOwnedCalls(cs->getStmt(), cs->getStmt(), cfgStmts, ownedCalls);
                    for (const clang::CallExpr *ce : ownedCalls) {
                        const clang::FunctionDecl *callee = ce->getDirectCallee();
                        if (!callee) {
                            continue;
                        }
                        llvm::StringRef cname = callee->getName();
                        unsigned argIdx = 0;
                        if (isSyncInitCall(cname, argIdx) && ce->getNumArgs() > argIdx) {
                            cur.mustInit.insert(threadObjId(ce->getArg(argIdx), Ctx_));
                        } else if (isSyncDestroyCall(cname, argIdx) && ce->getNumArgs() > argIdx) {
                            MutexId id = threadObjId(ce->getArg(argIdx), Ctx_);
                            if (recordUses && cur.mustInit.count(id) == 0) {
                                dst.usesBeforeInit.insert(id);
                            }
                            cur.mustInit.erase(id);
                        } else {
                            std::vector<const clang::Expr *> useArgs;
                            collectSyncUseArgs(ce, cname, useArgs);
                            if (recordUses) {
                                for (const clang::Expr *ua : useArgs) {
                                    MutexId id = threadObjId(ua, Ctx_);
                                    if (cur.mustInit.count(id) == 0) {
                                        dst.usesBeforeInit.insert(id);
                                    }
                                }
                            }
                            auto cit = summaries.find(callee->getCanonicalDecl());
                            if (cit != summaries.end()) {
                                if (recordUses) {
                                    for (const MutexId &u : cit->second.usesBeforeInit) {
                                        MutexId bound = bindMutex(u, ce, Ctx_);
                                        if (cur.mustInit.count(bound) == 0) {
                                            dst.usesBeforeInit.insert(bound);
                                        }
                                    }
                                }
                                for (const MutexId &mi : cit->second.mustInits) {
                                    cur.mustInit.insert(bindMutex(mi, ce, Ctx_));
                                }
                                for (const MutexId &di : cit->second.destroys) {
                                    cur.mustInit.erase(bindMutex(di, ce, Ctx_));
                                }
                            }
                        }
                    }
                }
            };

            std::vector<const clang::CFGBlock *> work;
            work.push_back(&graph->getEntry());
            unsigned iterGuard = 0;
            while (!work.empty() && iterGuard < 4096) {
                ++iterGuard;
                const clang::CFGBlock *blk = work.back();
                work.pop_back();
                Block2214State cur = inState[blk];
                if (!cur.reachable) {
                    continue;
                }
                stepSummary2214(blk, cur, false);
                for (auto succIt = blk->succ_begin(); succIt != blk->succ_end(); ++succIt) {
                    const clang::CFGBlock *succ = *succIt;
                    if (!succ) {
                        continue;
                    }
                    Block2214State &prev = inState[succ];
                    Block2214State merged;
                    if (!prev.reachable) {
                        merged = cur;
                    } else {
                        merged.reachable = true;
                        for (const MutexId &id : prev.mustInit) {
                            if (cur.mustInit.count(id) > 0) {
                                merged.mustInit.insert(id);
                            }
                        }
                    }
                    if (!(merged == prev)) {
                        prev = std::move(merged);
                        work.push_back(succ);
                    }
                }
            }
            // Rebuild usesBeforeInit strictly from the converged CFG state.
            dst.usesBeforeInit.clear();
            for (const clang::CFGBlock *blk : *graph) {
                if (!blk || !inState[blk].reachable) {
                    continue;
                }
                Block2214State cur = inState[blk];
                stepSummary2214(blk, cur, true);
            }
            const Block2214State &exitSt = inState[&graph->getExit()];
            if (exitSt.reachable) {
                dst.mustInits = exitSt.mustInit;
            }
        }
        if (next == summaries) {
            settled = true;
            break;
        }
        summaries = std::move(next);
    }
    if (!settled && !SliceFuncs_.empty()) {
        addDiag("T-LINT-ERROR", SliceFuncs_.front()->getLocation(),
                "What the functions of this file do to threads, mutexes and conditions did not settle, "
                "so the thread rules did not judge all of it.",
                "Remove the recursion among the functions that use them: their effects then follow from the call graph.");
    }

    // CP 9.1 summaries are sets. A straight-line leaf with timed or
    // recursive locking needs the actual order and multiplicity instead.
    // Cache just those direct lock events. Keep the fixed point for calls
    // with control flow and for transitive effects.
    using LockEvent = std::pair<MutexId, std::string>;
    std::map<const clang::FunctionDecl *, std::vector<LockEvent>> ordered;
    for (auto *fn : SliceFuncs_) {
        auto *canon = fn->getCanonicalDecl();
        if (!called.count(canon)) continue;
        auto cfg = clang::CFG::buildCFG(fn, fn->getBody(), &Ctx_, cfgOpts);
        if (!cfg || cfg->size() != 3) continue;
        std::vector<const clang::CallExpr *> calls;
        collectAllCallsInStmt(fn->getBody(), calls);
        std::vector<LockEvent> events;
        bool precise = false;
        std::set<MutexId> seen;
        for (auto *ce : calls) {
            auto *callee = ce->getDirectCallee();
            if (!callee || summaries.count(callee->getCanonicalDecl()) ||
                callee->getName() == "t_mutex_lock" || callee->getName() == "t_mutex_unlock") {
                precise = false;
                break;
            }
            auto name = callee->getName();
            if (ce->getNumArgs() && (name == "mtx_lock" || name == "mtx_unlock" ||
                                     name == "mtx_trylock" || name == "mtx_timedlock")) {
                auto id = threadObjId(ce->getArg(0), Ctx_);
                precise |= name == "mtx_trylock" || name == "mtx_timedlock" ||
                           (name == "mtx_lock" && !seen.insert(id).second);
                events.emplace_back(id, name.str());
            }
        }
        if (precise) ordered.emplace(canon, std::move(events));
    }

    // 2. Analyze each function in deterministic declaration order for Rules 22.11, 22.14, 22.15.
    for (const clang::FunctionDecl *fn : SliceFuncs_) {
        if (!fn || !fn->hasBody()) {
            continue;
        }
        const clang::FunctionDecl *canon = fn->getCanonicalDecl();
        const bool isMain = fn->isMain();
        auto graph = clang::CFG::buildCFG(fn, fn->getBody(), &Ctx_, cfgOpts);
        if (!graph) {
            continue;
        }

        // Collect every CFGStmt across the whole CFG so a sub-expression
        // linearized in another block is never double-visited.
        std::set<const clang::Stmt *> allCfgStmts;
        for (const clang::CFGBlock *blk : *graph) {
            if (!blk) {
                continue;
            }
            for (const auto &el : *blk) {
                if (auto cs = el.getAs<clang::CFGStmt>()) {
                    allCfgStmts.insert(cs->getStmt());
                }
            }
        }

        // CP 9.4. A helper may receive a held lock or return one. Apply
        // CP 9.1's bound effects at its call site, checking thread boundaries
        // only on roots and actual thrd_create entries.
        const bool root = workers.count(canon) || !called.count(canon);
        std::map<const clang::CFGBlock *, Ownership> incoming;
        std::vector<const clang::CFGBlock *> pending{&graph->getEntry()};
        incoming[&graph->getEntry()].flags = types.possible;
        while (!pending.empty()) {
            auto *block = pending.back();
            pending.pop_back();
            Ownership state = incoming.at(block);
            // The failing edge of a checked acquisition retains the old depth.
            int failureEdge = -1;
            MutexId checked;
            std::set<unsigned> previous;
            std::vector<const clang::CallExpr *> calls;
            for (const auto &elem : *block) {
                if (auto stmt = elem.getAs<clang::CFGStmt>()) {
                    collectOwnedCalls(stmt->getStmt(), stmt->getStmt(), allCfgStmts, calls);
                }
            }
            for (auto *call : calls) {
                auto *target = call->getDirectCallee();
                if (!target) continue;
                auto name = target->getName();
                auto loc = call->getBeginLoc();
                auto resolved = [&](const MutexId &id) {
                    if (knownObject(id)) return true;
                    addDiag("T-L1-MUTEX-IDENTITY", loc,
                            "Unresolved mutex identity '" + id.label + "'.",
                            "Review the pointee and its ownership at the caller.", "note");
                    return false;
                };
                auto use = [&](const MutexId &id, bool acquire, bool change) {
                    if (!resolved(id)) return;
                    auto &depths = state.depths[id];
                    if (depths.empty()) depths.insert(0);
                    if (acquire && *depths.rbegin() && state.lacks(id, types.recursive)) {
                        addDiag("T-L1-MISRA-22-18", loc,
                                "Non-recursive mutex '" + id.label + "' acquired again by the same thread.",
                                "Release the mutex before acquiring it again.");
                    }
                    if (!acquire && depths.count(0) && root) {
                        addDiag("T-L1-MISRA-22-17", loc,
                                "Thread may unlock or wait without owning '" + id.label + "'.",
                                "Acquire the mutex in this thread before the unlock or wait.");
                    }
                    if (!change) return;
                    std::set<unsigned> next;
                    for (unsigned d : depths) {
                        next.insert(acquire ? std::min(8U, d + 1) : (d ? d - 1 : 0));
                    }
                    depths = std::move(next);
                };
                bool wait = name == "cnd_wait" || name == "cnd_timedwait";
                bool lock = name == "mtx_lock" || name == "mtx_trylock" || name == "mtx_timedlock";
                if ((lock || wait || name == "mtx_unlock") && call->getNumArgs() > unsigned(wait)) {
                    auto id = threadObjId(call->getArg(wait ? 1 : 0), Ctx_);
                    if (lock && knownObject(id)) {
                        auto *cond = llvm::dyn_cast_or_null<clang::Expr>(block->getTerminatorCondition());
                        bool successOnTrue = false;
                        if (checkedAcquisition(cond, Ctx_, successOnTrue) == call) {
                            failureEdge = successOnTrue ? 1 : 0;
                            checked = id;
                            previous = state.depths[id];
                            if (previous.empty()) previous.insert(0);
                        }
                    }
                    use(id, lock, !wait);
                    if (name == "mtx_timedlock" && knownObject(id) && state.lacks(id, types.timed)) {
                        addDiag("T-L1-MISRA-21-26", loc,
                                "Timed lock on mutex '" + id.label + "' initialized without mtx_timed.",
                                "Initialize with mtx_timed or use mtx_lock().");
                    }
                    if (wait && knownObject(id)) {
                        auto cond = threadObjId(call->getArg(0), Ctx_);
                        if (resolved(cond) && !(pairs.emplace(cond, id).first->second == id)) {
                            addDiag("T-L1-MISRA-22-19", loc,
                                    "Condition '" + cond.label + "' used with more than one mutex.",
                                    "Use the same mutex for every wait on this condition.");
                        }
                    }
                } else if (name == "mtx_init" && call->getNumArgs() >= 2) {
                    auto id = threadObjId(call->getArg(0), Ctx_);
                    if (resolved(id)) state.flags[id] = MutexTypes::evaluate(call->getArg(1), Ctx_);
                } else if (name == "thrd_create" && call->getNumArgs() >= 2) {
                    auto *worker = extractFunctionArg(call->getArg(1));
                    auto it = summaries.find(worker);
                    if (it == summaries.end()) continue;
                    for (const auto &key : it->second.usesBeforeInit) {
                        if (keys.count(key) && !state.liveKeys.count(key) &&
                            (localInitsInFunc[canon].count(key) || !tuInits.count(key))) {
                            addDiag("T-L1-MISRA-22-20", loc,
                                    "Worker may access key '" + key.label + "' before creation.",
                                    "Create the key before starting the worker.");
                        }
                    }
                } else if ((name == "tss_create" || name == "tss_delete") && call->getNumArgs()) {
                    auto key = threadObjId(call->getArg(0), Ctx_);
                    if (name == "tss_delete") {
                        state.liveKeys.erase(key);
                    } else if (knownObject(key) && !state.liveKeys.insert(key).second) {
                        addDiag("T-L1-MISRA-22-20", loc,
                                "Repeated creation overwrites live key '" + key.label + "'.",
                                "Create the key once outside the loop or repeated call.");
                    }
                } else {
                    auto sequence = ordered.find(target->getCanonicalDecl());
                    if (sequence != ordered.end()) {
                        for (const auto &[formal, op] : sequence->second) {
                            auto id = bindMutex(formal, call, Ctx_);
                            use(id, op != "mtx_unlock", true);
                            if (op == "mtx_timedlock" && knownObject(id) &&
                                state.lacks(id, types.timed)) {
                                addDiag("T-L1-MISRA-21-26", loc,
                                        "Helper uses a timed lock on '" + id.label + "' without mtx_timed.",
                                        "Initialize with mtx_timed or use mtx_lock().");
                            }
                        }
                        continue;
                    }
                    auto it = LockSummaries_.find(target->getCanonicalDecl());
                    if (it == LockSummaries_.end()) continue;
                    const auto &effects = it->second;
                    for (const auto &id : effects.consumes) use(bindMutex(id, call, Ctx_), false, true);
                    for (const auto &entry : effects.acquires) use(bindMutex(entry.first, call, Ctx_), true, false);
                    for (const auto &id : effects.leaves_held) use(bindMutex(id, call, Ctx_), true, true);
                }
            }
            int index = 0;
            for (auto edge = block->succ_begin(); edge != block->succ_end(); ++edge, ++index) {
                const clang::CFGBlock *succ = *edge;
                if (!succ) continue;
                Ownership out = state;
                if (index == failureEdge) out.depths[checked] = previous;
                auto [it, first] = incoming.emplace(succ, out);
                if (first || it->second.join(out)) pending.push_back(succ);
            }
        }
        // A reusable public routine must not overwrite a live static key
        // on its next invocation. Balanced create/delete pairs are safe.
        if (!isMain && fn->isExternallyVisible()) {
            for (const auto &key : incoming[&graph->getExit()].liveKeys) {
                addDiag("T-L1-MISRA-22-20", fn->getEndLoc(),
                        "Repeated calls may overwrite live key '" + key.label + "'.",
                        "Move creation to one-time initialization or delete after the last user.");
            }
        }
        if (root) {
            for (const auto &[id, levels] : incoming[&graph->getExit()].depths) {
                if (*levels.rbegin()) {
                    addDiag("T-L1-MISRA-22-16", fn->getEndLoc(),
                            "Thread can leave '" + id.label + "' locked on exit.",
                            "Unlock it in the acquiring thread on every exit path.");
                }
            }
        }

        // ---- Rule 22.11: CFG forward may-reach join/detach analysis ----
        {
            std::map<const clang::CFGBlock *, Block2211State> in2211;
            std::vector<const clang::CFGBlock *> work{&graph->getEntry()};
            std::set<const clang::CFGBlock *> visited;
            unsigned guard = 0;

            auto transfer2211 = [&](const clang::CFGBlock *blk, Block2211State &st, bool emit) {
                for (const auto &el : *blk) {
                    auto cs = el.getAs<clang::CFGStmt>();
                    if (!cs) {
                        continue;
                    }
                    std::vector<const clang::CallExpr *> ownedCalls;
                    collectOwnedCalls(cs->getStmt(), cs->getStmt(), allCfgStmts, ownedCalls);
                    for (const clang::CallExpr *ce : ownedCalls) {
                        const clang::FunctionDecl *callee = ce->getDirectCallee();
                        if (!callee) {
                            continue;
                        }
                        llvm::StringRef cname = callee->getName();
                        if (cname == "thrd_create" && ce->getNumArgs() >= 1) {
                            MutexId id = threadObjId(ce->getArg(0), Ctx_);
                            st.flags.erase(id);
                        } else if (cname == "thrd_join" && ce->getNumArgs() >= 1) {
                            MutexId id = threadObjId(ce->getArg(0), Ctx_);
                            unsigned f = st.flags[id];
                            if (emit) {
                                if ((f & 2U) != 0U) {
                                    addDiag("T-L1-MISRA-22-11", ce->getBeginLoc(),
                                            "Thread '" + id.label +
                                                "' may have already been detached before thrd_join() (Rule 22.11).",
                                            "A thread shall be either joined once or detached once, never both.");
                                } else if ((f & 1U) != 0U) {
                                    addDiag("T-L1-MISRA-22-11", ce->getBeginLoc(),
                                            "Thread '" + id.label +
                                                "' may have already been joined before thrd_join() (Rule 22.11).",
                                            "Join each started thrd_t at most once.");
                                }
                            }
                            st.flags[id] = f | 1U;
                        } else if (cname == "thrd_detach" && ce->getNumArgs() >= 1) {
                            MutexId id = threadObjId(ce->getArg(0), Ctx_);
                            unsigned f = st.flags[id];
                            if (emit) {
                                if ((f & 1U) != 0U) {
                                    addDiag("T-L1-MISRA-22-11", ce->getBeginLoc(),
                                            "Thread '" + id.label +
                                                "' may have already been joined before thrd_detach() (Rule 22.11).",
                                            "A thread shall be either joined once or detached once, never both.");
                                } else if ((f & 2U) != 0U) {
                                    addDiag("T-L1-MISRA-22-11", ce->getBeginLoc(),
                                            "Thread '" + id.label +
                                                "' may have already been detached before thrd_detach() (Rule 22.11).",
                                            "Detach each started thrd_t at most once.");
                                }
                            }
                            st.flags[id] = f | 2U;
                        } else {
                            auto cit = summaries.find(callee->getCanonicalDecl());
                            if (cit != summaries.end()) {
                                const FuncThreadSummary &csum = cit->second;
                                for (const MutexId &id : csum.creates) {
                                    st.flags.erase(bindMutex(id, ce, Ctx_));
                                }
                                for (const MutexId &id : csum.joins) {
                                    MutexId bound = bindMutex(id, ce, Ctx_);
                                    unsigned f = st.flags[bound];
                                    if (emit && f != 0U) {
                                        addDiag("T-L1-MISRA-22-11", ce->getBeginLoc(),
                                                "Call to '" + callee->getNameAsString() +
                                                    "' joins thread '" + bound.label +
                                                    "' which may already be joined or detached (Rule 22.11).",
                                                "Ensure each thrd_t is joined or detached at most once across calls.");
                                    }
                                    st.flags[bound] = f | 1U;
                                }
                                for (const MutexId &id : csum.detaches) {
                                    MutexId bound = bindMutex(id, ce, Ctx_);
                                    unsigned f = st.flags[bound];
                                    if (emit && f != 0U) {
                                        addDiag("T-L1-MISRA-22-11", ce->getBeginLoc(),
                                                "Call to '" + callee->getNameAsString() +
                                                    "' detaches thread '" + bound.label +
                                                    "' which may already be joined or detached (Rule 22.11).",
                                                "Ensure each thrd_t is joined or detached at most once across calls.");
                                    }
                                    st.flags[bound] = f | 2U;
                                }
                            }
                        }
                    }
                }
            };

            while (!work.empty() && guard < 4096) {
                ++guard;
                const clang::CFGBlock *blk = work.back();
                work.pop_back();
                visited.insert(blk);
                Block2211State cur = in2211[blk];
                transfer2211(blk, cur, false);
                for (auto succIt = blk->succ_begin(); succIt != blk->succ_end(); ++succIt) {
                    const clang::CFGBlock *succ = *succIt;
                    if (!succ) {
                        continue;
                    }
                    Block2211State &prev = in2211[succ];
                    Block2211State merged = prev;
                    for (const auto &[id, bits] : cur.flags) {
                        merged.flags[id] |= bits;
                    }
                    if (!(merged == prev) || visited.count(succ) == 0) {
                        prev = std::move(merged);
                        work.push_back(succ);
                    }
                }
            }
            for (const clang::CFGBlock *blk : *graph) {
                if (!blk || visited.count(blk) == 0) {
                    continue;
                }
                Block2211State cur = in2211[blk];
                transfer2211(blk, cur, true);
            }
        }

        // ---- Rule 22.14: CFG forward must-init (dominator) analysis ----
        {
            std::map<const clang::CFGBlock *, Block2214State> in2214;
            Block2214State entry;
            entry.reachable = true;
            // In a non-main library function, objects initialized by another
            // function in this TU (and NOT initialized inside this function)
            // are assumed initialized on entry; callers (such as main) still
            // verify dominating initialization before calling this function.
            if (!isMain) {
                const auto &localInits = localInitsInFunc[canon];
                for (const MutexId &id : tuInits) {
                    if (localInits.count(id) == 0) {
                        entry.mustInit.insert(id);
                    }
                }
            }
            in2214[&graph->getEntry()] = entry;

            auto checkSyncInitialized = [&](const MutexId &id,
                                            const Block2214State &st,
                                            clang::SourceLocation loc,
                                            const std::string &what) {
                if (st.mustInit.count(id) > 0) {
                    return;
                }
                // External globals or pointer params not initialized in this TU
                // cannot be proven uninitialized in a non-main library helper,
                // unless this function itself initializes/destroys them.
                if (!isMain && !isInternalOrLocalMutexId(id) &&
                    localInitsInFunc[canon].count(id) == 0 && tuInits.count(id) == 0) {
                    return;
                }
                if (keys.count(id) && knownObject(id)) {
                    addDiag("T-L1-MISRA-22-20", loc,
                            "Key '" + id.label + "' accessed before creation by " + what + ".",
                            "Ensure tss_create() dominates every access, including deletion.");
                }
                addDiag("T-L1-MISRA-22-14", loc,
                        "Synchronization object '" + id.label + "' used by " + what +
                            " before initialization dominates this site (Rule 22.14).",
                        "Ensure mtx_init(), cnd_init(), or tss_create() dominates every use and no destroy precedes it." +
                            id.detail());
            };

            auto transfer2214 = [&](const clang::CFGBlock *blk, Block2214State &st, bool emit) {
                for (const auto &el : *blk) {
                    auto cs = el.getAs<clang::CFGStmt>();
                    if (!cs) {
                        continue;
                    }
                    std::vector<const clang::CallExpr *> ownedCalls;
                    collectOwnedCalls(cs->getStmt(), cs->getStmt(), allCfgStmts, ownedCalls);
                    for (const clang::CallExpr *ce : ownedCalls) {
                        const clang::FunctionDecl *callee = ce->getDirectCallee();
                        if (!callee) {
                            continue;
                        }
                        llvm::StringRef cname = callee->getName();
                        unsigned argIdx = 0;
                        if (isSyncInitCall(cname, argIdx) && ce->getNumArgs() > argIdx) {
                            st.mustInit.insert(threadObjId(ce->getArg(argIdx), Ctx_));
                        } else if (isSyncDestroyCall(cname, argIdx) && ce->getNumArgs() > argIdx) {
                            MutexId id = threadObjId(ce->getArg(argIdx), Ctx_);
                            if (emit) {
                                checkSyncInitialized(id, st, ce->getBeginLoc(), cname.str() + "()");
                            }
                            st.mustInit.erase(id);
                        } else {
                            std::vector<const clang::Expr *> useArgs;
                            collectSyncUseArgs(ce, cname, useArgs);
                            for (const clang::Expr *ua : useArgs) {
                                MutexId id = threadObjId(ua, Ctx_);
                                if (emit) {
                                    checkSyncInitialized(id, st, ce->getBeginLoc(), cname.str() + "()");
                                }
                            }
                            auto cit = summaries.find(callee->getCanonicalDecl());
                            if (cit != summaries.end()) {
                                const FuncThreadSummary &csum = cit->second;
                                if (emit) {
                                    for (const MutexId &u : csum.usesBeforeInit) {
                                        MutexId bound = bindMutex(u, ce, Ctx_);
                                        if (st.mustInit.count(bound) == 0 &&
                                            (isMain || localInitsInFunc[canon].count(bound) > 0 ||
                                             isInternalOrLocalMutexId(bound))) {
                                            addDiag("T-L1-MISRA-22-14", ce->getBeginLoc(),
                                                    "Call to '" + callee->getNameAsString() +
                                                        "' uses synchronization object '" + bound.label +
                                                        "' before initialization dominates this call (Rule 22.14).",
                                                    "Initialize '" + bound.label + "' on all paths before calling '" +
                                                        callee->getNameAsString() + "'." + bound.detail());
                                        }
                                    }
                                }
                                for (const MutexId &mi : csum.mustInits) {
                                    st.mustInit.insert(bindMutex(mi, ce, Ctx_));
                                }
                                for (const MutexId &di : csum.destroys) {
                                    st.mustInit.erase(bindMutex(di, ce, Ctx_));
                                }
                            }
                        }
                    }
                }
            };

            std::vector<const clang::CFGBlock *> work{&graph->getEntry()};
            unsigned guard = 0;
            while (!work.empty() && guard < 4096) {
                ++guard;
                const clang::CFGBlock *blk = work.back();
                work.pop_back();
                Block2214State cur = in2214[blk];
                if (!cur.reachable) {
                    continue;
                }
                transfer2214(blk, cur, false);
                for (auto succIt = blk->succ_begin(); succIt != blk->succ_end(); ++succIt) {
                    const clang::CFGBlock *succ = *succIt;
                    if (!succ) {
                        continue;
                    }
                    Block2214State &prev = in2214[succ];
                    Block2214State merged;
                    if (!prev.reachable) {
                        merged = cur;
                    } else {
                        merged.reachable = true;
                        for (const MutexId &id : prev.mustInit) {
                            if (cur.mustInit.count(id) > 0) {
                                merged.mustInit.insert(id);
                            }
                        }
                    }
                    if (!(merged == prev)) {
                        prev = std::move(merged);
                        work.push_back(succ);
                    }
                }
            }
            for (const clang::CFGBlock *blk : *graph) {
                if (!blk || !in2214[blk].reachable) {
                    continue;
                }
                Block2214State cur = in2214[blk];
                transfer2214(blk, cur, true);
            }
        }

        // ---- Rule 22.15 (Part A): destroy while mutex is locked (using CP 9.1 LockSummaries_) ----
        {
            std::function<void(const clang::Stmt *, HeldLocksList &, bool &)> walkDestroyHeld;
            auto applyCallHeld = [&](const clang::Stmt *s, HeldLocksList &held) {
                std::vector<const clang::CallExpr *> calls;
                collectAllCallsInStmt(s, calls);
                for (const clang::CallExpr *ce : calls) {
                    const clang::FunctionDecl *callee = ce->getDirectCallee();
                    if (!callee) {
                        continue;
                    }
                    llvm::StringRef cname = callee->getName();
                    if (cname == "mtx_lock" && ce->getNumArgs() >= 1) {
                        MutexId id = threadObjId(ce->getArg(0), Ctx_);
                        if (std::find(held.begin(), held.end(), id) == held.end()) {
                            held.push_back(id);
                        }
                    } else if (cname == "mtx_unlock" && ce->getNumArgs() >= 1) {
                        MutexId id = threadObjId(ce->getArg(0), Ctx_);
                        auto it = std::find(held.begin(), held.end(), id);
                        if (it != held.end()) {
                            held.erase(it);
                        }
                    } else if (cname == "mtx_destroy" && ce->getNumArgs() >= 1) {
                        MutexId id = threadObjId(ce->getArg(0), Ctx_);
                        if (std::find(held.begin(), held.end(), id) != held.end()) {
                            addDiag("T-L1-MISRA-22-15", ce->getBeginLoc(),
                                    "Destroying mutex '" + id.label +
                                        "' while it is still locked (Rule 22.15).",
                                    "Call mtx_unlock() on '" + id.label +
                                        "' before calling mtx_destroy()." + id.detail());
                        }
                    } else {
                        auto sit = summaries.find(callee->getCanonicalDecl());
                        auto lit = LockSummaries_.find(callee->getCanonicalDecl());
                        if (sit != summaries.end()) {
                            for (const MutexId &did : sit->second.destroys) {
                                MutexId bound = bindMutex(did, ce, Ctx_);
                                bool releasedFirst = lit != LockSummaries_.end() &&
                                                     lit->second.consumes.count(did) > 0;
                                if (!releasedFirst &&
                                    std::find(held.begin(), held.end(), bound) != held.end()) {
                                    addDiag("T-L1-MISRA-22-15", ce->getBeginLoc(),
                                            "Call to '" + callee->getNameAsString() +
                                                "' destroys mutex '" + bound.label +
                                                "' while it is still locked by caller (Rule 22.15).",
                                            "Unlock '" + bound.label + "' before calling '" +
                                                callee->getNameAsString() + "'." + bound.detail());
                                }
                            }
                        }
                        if (lit != LockSummaries_.end()) {
                            for (const MutexId &cid : lit->second.consumes) {
                                MutexId bound = bindMutex(cid, ce, Ctx_);
                                auto pos = std::find(held.begin(), held.end(), bound);
                                if (pos != held.end()) {
                                    held.erase(pos);
                                }
                            }
                            for (const MutexId &lid : lit->second.leaves_held) {
                                MutexId bound = bindMutex(lid, ce, Ctx_);
                                if (std::find(held.begin(), held.end(), bound) == held.end()) {
                                    held.push_back(bound);
                                }
                            }
                        }
                    }
                }
            };

            walkDestroyHeld = [&](const clang::Stmt *s, HeldLocksList &held, bool &alwaysRet) {
                if (!s) {
                    alwaysRet = false;
                    return;
                }
                if (const auto *cs = llvm::dyn_cast<clang::CompoundStmt>(s)) {
                    alwaysRet = false;
                    for (const clang::Stmt *sub : cs->body()) {
                        bool subRet = false;
                        walkDestroyHeld(sub, held, subRet);
                        if (subRet) {
                            alwaysRet = true;
                            break;
                        }
                    }
                    return;
                }
                if (const auto *rs = llvm::dyn_cast<clang::ReturnStmt>(s)) {
                    applyCallHeld(rs->getRetValue(), held);
                    alwaysRet = true;
                    return;
                }
                if (const auto *is = llvm::dyn_cast<clang::IfStmt>(s)) {
                    HeldLocksList thenLocks = held;
                    HeldLocksList elseLocks = held;
                    // Handle common C11 error-check patterns:
                    //   if (mtx_lock(&m) != thrd_success) { /* not locked */ }
                    //   if (mtx_lock(&m) == thrd_success) { /* locked */ }
                    bool splitLockCond = false;
                    if (const auto *bo = llvm::dyn_cast<clang::BinaryOperator>(
                            is->getCond()->IgnoreParenImpCasts())) {
                        bool isNe = bo->getOpcode() == clang::BO_NE;
                        bool isEq = bo->getOpcode() == clang::BO_EQ;
                        if (isNe || isEq) {
                            auto extractMtxLock = [](const clang::Expr *e) -> const clang::CallExpr * {
                                const auto *ce = llvm::dyn_cast<clang::CallExpr>(
                                    e->IgnoreParenImpCasts());
                                if (!ce || ce->getNumArgs() < 1) {
                                    return nullptr;
                                }
                                const clang::FunctionDecl *cal = ce->getDirectCallee();
                                if (cal && cal->getName() == "mtx_lock") {
                                    return ce;
                                }
                                return nullptr;
                            };
                            const clang::CallExpr *lockCall = extractMtxLock(bo->getLHS());
                            const clang::Expr *other = bo->getRHS();
                            if (!lockCall) {
                                lockCall = extractMtxLock(bo->getRHS());
                                other = bo->getLHS();
                            }
                            clang::Expr::EvalResult evalRes;
                            if (lockCall && other && other->EvaluateAsInt(evalRes, Ctx_) &&
                                evalRes.Val.getInt().getSExtValue() == 0) {
                                MutexId id = threadObjId(lockCall->getArg(0), Ctx_);
                                auto addIfMissing = [&](HeldLocksList &dst) {
                                    if (std::find(dst.begin(), dst.end(), id) == dst.end()) {
                                        dst.push_back(id);
                                    }
                                };
                                if (isEq) {
                                    addIfMissing(thenLocks);
                                } else {
                                    addIfMissing(elseLocks);
                                }
                                splitLockCond = true;
                            }
                        }
                    }
                    if (!splitLockCond) {
                        applyCallHeld(is->getCond(), held);
                        thenLocks = held;
                        elseLocks = held;
                    }
                    bool thenRet = false;
                    bool elseRet = false;
                    walkDestroyHeld(is->getThen(), thenLocks, thenRet);
                    if (is->getElse()) {
                        walkDestroyHeld(is->getElse(), elseLocks, elseRet);
                    }
                    if (thenRet && !elseRet) {
                        held = elseLocks;
                        alwaysRet = false;
                    } else if (!thenRet && elseRet) {
                        held = thenLocks;
                        alwaysRet = false;
                    } else if (thenRet && elseRet) {
                        alwaysRet = true;
                    } else {
                        // Union held locks across branches so a destroy reachable
                        // while locked on either branch is caught.
                        held = thenLocks;
                        for (const MutexId &m : elseLocks) {
                            if (std::find(held.begin(), held.end(), m) == held.end()) {
                                held.push_back(m);
                            }
                        }
                        alwaysRet = false;
                    }
                    return;
                }
                if (const auto *fs = llvm::dyn_cast<clang::ForStmt>(s)) {
                    applyCallHeld(fs->getInit(), held);
                    applyCallHeld(fs->getCond(), held);
                    applyCallHeld(fs->getInc(), held);
                    HeldLocksList bodyLocks = held;
                    bool bodyRet = false;
                    walkDestroyHeld(fs->getBody(), bodyLocks, bodyRet);
                    if (!bodyRet) {
                        for (const MutexId &m : bodyLocks) {
                            if (std::find(held.begin(), held.end(), m) == held.end()) {
                                held.push_back(m);
                            }
                        }
                    }
                    alwaysRet = false;
                    return;
                }
                if (const auto *ws = llvm::dyn_cast<clang::WhileStmt>(s)) {
                    applyCallHeld(ws->getCond(), held);
                    HeldLocksList bodyLocks = held;
                    bool bodyRet = false;
                    walkDestroyHeld(ws->getBody(), bodyLocks, bodyRet);
                    if (!bodyRet) {
                        for (const MutexId &m : bodyLocks) {
                            if (std::find(held.begin(), held.end(), m) == held.end()) {
                                held.push_back(m);
                            }
                        }
                    }
                    alwaysRet = false;
                    return;
                }
                if (const auto *ds = llvm::dyn_cast<clang::DoStmt>(s)) {
                    HeldLocksList bodyLocks = held;
                    bool bodyRet = false;
                    walkDestroyHeld(ds->getBody(), bodyLocks, bodyRet);
                    applyCallHeld(ds->getCond(), bodyLocks);
                    if (!bodyRet) {
                        held = bodyLocks;
                    }
                    alwaysRet = false;
                    return;
                }
                if (const auto *ls = llvm::dyn_cast<clang::LabelStmt>(s)) {
                    walkDestroyHeld(ls->getSubStmt(), held, alwaysRet);
                    return;
                }
                applyCallHeld(s, held);
                alwaysRet = false;
            };

            HeldLocksList held;
            bool alwaysRet = false;
            walkDestroyHeld(fn->getBody(), held, alwaysRet);
        }

        // ---- Rule 22.15 (Part B): destroy while a started thread using it was not joined ----
        {
            std::map<const clang::CFGBlock *, Block2215State> in2215;
            std::vector<const clang::CFGBlock *> work{&graph->getEntry()};
            std::set<const clang::CFGBlock *> visited;
            unsigned guard = 0;

            auto transfer2215 = [&](const clang::CFGBlock *blk, Block2215State &st, bool emit) {
                for (const auto &el : *blk) {
                    auto cs = el.getAs<clang::CFGStmt>();
                    if (!cs) {
                        continue;
                    }
                    std::vector<const clang::CallExpr *> ownedCalls;
                    collectOwnedCalls(cs->getStmt(), cs->getStmt(), allCfgStmts, ownedCalls);
                    for (const clang::CallExpr *ce : ownedCalls) {
                        const clang::FunctionDecl *callee = ce->getDirectCallee();
                        if (!callee) {
                            continue;
                        }
                        llvm::StringRef cname = callee->getName();
                        unsigned argIdx = 0;
                        if (cname == "thrd_create" && ce->getNumArgs() >= 3) {
                            MutexId thrId = threadObjId(ce->getArg(0), Ctx_);
                            const clang::FunctionDecl *worker = extractFunctionArg(ce->getArg(1));
                            ActiveThreadInfo info;
                            if (worker) {
                                info.workerName = worker->getNameAsString();
                                auto wit = summaries.find(worker);
                                if (wit != summaries.end()) {
                                    info.usedSync = wit->second.syncObjectsTouched;
                                    if (wit->second.touchesParamSync) {
                                        MutexId argObj = threadObjId(ce->getArg(2), Ctx_);
                                        if (argObj.root && !argObj.opaque) {
                                            info.usedSync.insert(argObj);
                                        }
                                    }
                                }
                            }
                            // Also record if arg 2 directly takes the address of a sync object.
                            const clang::Expr *arg2 = ce->getArg(2)->IgnoreParenImpCasts();
                            if (arg2->getType()->isPointerType() &&
                                containsRule2212Kind(arg2->getType()->getPointeeType()) !=
                                    ThreadObjKind::None) {
                                MutexId argObj = threadObjId(ce->getArg(2), Ctx_);
                                if (argObj.root && !argObj.opaque) {
                                    info.usedSync.insert(argObj);
                                }
                            }
                            st.activeThreads[thrId] = std::move(info);
                        } else if (cname == "thrd_join" && ce->getNumArgs() >= 1) {
                            MutexId thrId = threadObjId(ce->getArg(0), Ctx_);
                            st.activeThreads.erase(thrId);
                        } else if (cname == "thrd_detach" && ce->getNumArgs() >= 1) {
                            MutexId thrId = threadObjId(ce->getArg(0), Ctx_);
                            auto it = st.activeThreads.find(thrId);
                            if (it != st.activeThreads.end()) {
                                it->second.detached = true;
                            }
                        } else if (isSyncDestroyCall(cname, argIdx) && ce->getNumArgs() > argIdx) {
                            MutexId syncId = threadObjId(ce->getArg(argIdx), Ctx_);
                            if (emit) {
                                for (const auto &[thrId, info] : st.activeThreads) {
                                    if (info.usedSync.count(syncId) > 0) {
                                        std::string thrDesc = "'" + thrId.label + "'";
                                        if (!info.workerName.empty()) {
                                            thrDesc += " (entry '" + info.workerName + "')";
                                        }
                                        std::string reason = info.detached
                                                                 ? " was detached and may still be running"
                                                                 : " has not been joined on this path";
                                        addDiag("T-L1-MISRA-22-15", ce->getBeginLoc(),
                                                "Destroying synchronization object '" + syncId.label +
                                                    "' while started thread " + thrDesc +
                                                    " using it" + reason + " (Rule 22.15).",
                                                "Join thread '" + thrId.label +
                                                    "' before calling " + cname.str() + "()." +
                                                    syncId.detail());
                                        break;
                                    }
                                }
                            }
                        } else {
                            auto cit = summaries.find(callee->getCanonicalDecl());
                            if (cit != summaries.end()) {
                                for (const MutexId &jid : cit->second.joins) {
                                    st.activeThreads.erase(bindMutex(jid, ce, Ctx_));
                                }
                                if (emit) {
                                    for (const MutexId &did : cit->second.destroys) {
                                        MutexId bound = bindMutex(did, ce, Ctx_);
                                        for (const auto &[thrId, info] : st.activeThreads) {
                                            if (info.usedSync.count(bound) > 0) {
                                                addDiag("T-L1-MISRA-22-15", ce->getBeginLoc(),
                                                        "Call to '" + callee->getNameAsString() +
                                                            "' destroys synchronization object '" +
                                                            bound.label + "' while thread '" +
                                                            thrId.label + "' using it is unjoined (Rule 22.15).",
                                                        "Join thread '" + thrId.label +
                                                            "' before calling '" +
                                                            callee->getNameAsString() + "'." +
                                                            bound.detail());
                                                break;
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            };

            while (!work.empty() && guard < 4096) {
                ++guard;
                const clang::CFGBlock *blk = work.back();
                work.pop_back();
                visited.insert(blk);
                Block2215State cur = in2215[blk];
                transfer2215(blk, cur, false);
                for (auto succIt = blk->succ_begin(); succIt != blk->succ_end(); ++succIt) {
                    const clang::CFGBlock *succ = *succIt;
                    if (!succ) {
                        continue;
                    }
                    Block2215State &prev = in2215[succ];
                    Block2215State merged = prev;
                    for (const auto &[thrId, info] : cur.activeThreads) {
                        auto &dstInfo = merged.activeThreads[thrId];
                        if (!info.workerName.empty() &&
                            (dstInfo.workerName.empty() || info.workerName < dstInfo.workerName)) {
                            dstInfo.workerName = info.workerName;
                        }
                        dstInfo.detached = dstInfo.detached || info.detached;
                        dstInfo.usedSync.insert(info.usedSync.begin(), info.usedSync.end());
                    }
                    if (!(merged == prev) || visited.count(succ) == 0) {
                        prev = std::move(merged);
                        work.push_back(succ);
                    }
                }
            }
            for (const clang::CFGBlock *blk : *graph) {
                if (!blk || visited.count(blk) == 0) {
                    continue;
                }
                Block2215State cur = in2215[blk];
                transfer2215(blk, cur, true);
            }
        }
    }
}

} // namespace tartarus

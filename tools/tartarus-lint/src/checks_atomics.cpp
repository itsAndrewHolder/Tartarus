#include "checks_atomics.h"
#include "checks_threads.h"

#include "clang/AST/Decl.h"
#include "clang/AST/Expr.h"
#include "clang/AST/ParentMapContext.h"
#include "clang/AST/Stmt.h"
#include "clang/Basic/SourceManager.h"

#include <algorithm>
#include <set>
#include <tuple>
#include <string>
#include <utility>
#include <vector>

namespace tartarus {

namespace {

const char kTAtomicPrefix[] = "t_atomic_u32_";

// C++ operators and constructors have no simple identifier; getName() would
// assert on them.
llvm::StringRef simpleName(const clang::NamedDecl *nd) {
    const clang::IdentifierInfo *id = nd ? nd->getIdentifier() : nullptr;
    return id ? id->getName() : llvm::StringRef();
}

// The memory order one '_'-separated word names.
AtomicOrder orderWord(llvm::StringRef word) {
    if (word == "relaxed") {
        return AtomicOrder::Relaxed;
    }
    if (word == "acquire") {
        return AtomicOrder::Acquire;
    }
    if (word == "release") {
        return AtomicOrder::Release;
    }
    if (word == "acqrel") {
        return AtomicOrder::AcqRel;
    }
    if (word == "seqcst") {
        return AtomicOrder::SeqCst;
    }
    return AtomicOrder::Unknown;
}

// The memory order a name states: its last word. The generated sanitizer
// bodies (t_atomic_u32_load_relaxed_raw) keep the order word before their
// own "_raw" suffix.
AtomicOrder nameOrder(llvm::StringRef name) {
    if (name.ends_with("_raw")) {
        name = name.drop_back(4);
    }
    std::size_t cut = name.rfind('_');
    return orderWord(cut == llvm::StringRef::npos ? name : name.drop_front(cut + 1U));
}

const char *orderName(AtomicOrder o) {
    switch (o) {
    case AtomicOrder::Relaxed:
        return "relaxed";
    case AtomicOrder::Acquire:
        return "acquire";
    case AtomicOrder::Release:
        return "release";
    case AtomicOrder::AcqRel:
        return "acqrel";
    case AtomicOrder::SeqCst:
        return "seqcst";
    default:
        return "no";
    }
}

// Classify a t_atomic_u32 API name (CP 9.5): the operation is the first word
// after the prefix, the order is the last word (before "_raw"). Only init (non-atomic set-up
// before sharing) names no order by design. False for any other name.
bool classifyTAtomicName(llvm::StringRef name, AtomicKind &kind, AtomicOrder &order) {
    if (!name.starts_with(kTAtomicPrefix)) {
        return false;
    }
    llvm::StringRef rest = name.drop_front(sizeof(kTAtomicPrefix) - 1U);
    if (rest == "init") {
        kind = AtomicKind::Init;
        order = AtomicOrder::None;
        return true;
    }
    llvm::StringRef op = rest.split('_').first;
    if (op == "load") {
        kind = AtomicKind::Load;
    } else if (op == "store") {
        kind = AtomicKind::Store;
    } else if (op == "exchange" || op == "cas" || op == "fetch") {
        kind = AtomicKind::Rmw;
    } else if (op == "fence") {
        kind = AtomicKind::Fence;
    } else {
        kind = AtomicKind::Other;
    }
    order = nameOrder(rest);
    return true;
}

bool hasAcquire(AtomicOrder o) {
    return o == AtomicOrder::Acquire || o == AtomicOrder::AcqRel || o == AtomicOrder::SeqCst;
}

bool hasRelease(AtomicOrder o) {
    return o == AtomicOrder::Release || o == AtomicOrder::AcqRel || o == AtomicOrder::SeqCst;
}

// The C11 memory_order values (__ATOMIC_RELAXED .. __ATOMIC_SEQ_CST).
AtomicOrder orderFromValue(int64_t v) {
    switch (v) {
    case 0:
        return AtomicOrder::Relaxed;
    case 1: // consume is promoted to acquire
    case 2:
        return AtomicOrder::Acquire;
    case 3:
        return AtomicOrder::Release;
    case 4:
        return AtomicOrder::AcqRel;
    case 5:
        return AtomicOrder::SeqCst;
    default:
        return AtomicOrder::Unknown;
    }
}

const char *orderSpelling(const clang::Expr *e, const clang::ASTContext &ctx) {
    clang::Expr::EvalResult r;
    if (!e || e->isValueDependent() || !e->EvaluateAsInt(r, ctx)) {
        return "a non-constant";
    }
    switch (r.Val.getInt().getExtValue()) {
    case 0:
        return "memory_order_relaxed";
    case 1:
        return "memory_order_consume";
    case 2:
        return "memory_order_acquire";
    case 3:
        return "memory_order_release";
    case 4:
        return "memory_order_acq_rel";
    case 5:
        return "memory_order_seq_cst";
    default:
        return "an unknown";
    }
}

AtomicOrder exprOrder(const clang::Expr *e, const clang::ASTContext &ctx) {
    clang::Expr::EvalResult r;
    if (!e || e->isValueDependent() || !e->EvaluateAsInt(r, ctx)) {
        return AtomicOrder::Unknown;
    }
    return orderFromValue(r.Val.getInt().getExtValue());
}

bool isTAtomicPtrType(clang::QualType qt) {
    if (qt.isNull() || !qt->isPointerType()) {
        return false;
    }
    const auto *rt = qt->getPointeeType()->getAs<clang::RecordType>();
    return rt && rt->getDecl()->getName() == "t_atomic_u32_s";
}

// memory_order is a typedef of an enum in both <stdatomic.h> headers.
bool isMemoryOrderType(clang::QualType qt) {
    while (!qt.isNull()) {
        if (const auto *td = llvm::dyn_cast<clang::TypedefType>(qt.getTypePtr())) {
            if (td->getDecl()->getName() == "memory_order") {
                return true;
            }
            qt = td->desugar();
            continue;
        }
        if (const auto *el = llvm::dyn_cast<clang::ElaboratedType>(qt.getTypePtr())) {
            qt = el->getNamedType();
            continue;
        }
        if (const auto *et = llvm::dyn_cast<clang::EnumType>(qt.getTypePtr())) {
            return et->getDecl()->getName() == "memory_order";
        }
        break;
    }
    return false;
}

// Builtins and <stdatomic.h> functions whose order is a plain argument
// (no AtomicExpr): the argument index of the order, or -1.
int builtinOrderArg(llvm::StringRef name) {
    if (name == "__c11_atomic_thread_fence" || name == "__c11_atomic_signal_fence" ||
        name == "__atomic_thread_fence" || name == "__atomic_signal_fence" ||
        name == "atomic_thread_fence" || name == "atomic_signal_fence") {
        return 0;
    }
    if (name == "__atomic_test_and_set" || name == "__atomic_clear") {
        return 1;
    }
    return -1;
}

std::string fileOf(clang::SourceLocation loc, const clang::SourceManager &sm) {
    clang::SourceLocation exp = sm.getExpansionLoc(loc);
    return exp.isValid() ? sm.getFilename(exp).str() : std::string();
}

std::string recordName(const clang::RecordDecl *rd, const clang::SourceManager &sm) {
    if (!rd) {
        return "";
    }
    if (!rd->getName().empty()) {
        return rd->getName().str();
    }
    if (const clang::TypedefNameDecl *td = rd->getTypedefNameForAnonDecl()) {
        return td->getName().str();
    }
    clang::SourceLocation exp = sm.getExpansionLoc(rd->getLocation());
    return "anon@" + fileOf(rd->getLocation(), sm) + ":" +
           std::to_string(sm.getSpellingLineNumber(exp));
}

std::string varKey(const clang::VarDecl *vd, const clang::SourceManager &sm) {
    std::string name = vd->getName().str();
    if (vd->hasGlobalStorage() && !vd->isStaticLocal()) {
        if (vd->isExternallyVisible()) {
            return "var:" + name;
        }
        return "var:" + name + "@" + fileOf(vd->getLocation(), sm);
    }
    std::string fn;
    if (const auto *fd = llvm::dyn_cast_or_null<clang::FunctionDecl>(vd->getParentFunctionOrMethod())) {
        fn = simpleName(fd).str();
    }
    return "local:" + fn + ":" + name + "@" + fileOf(vd->getLocation(), sm);
}

// The identity of the atomic object an operation names, the same in every
// translation unit: a struct member by its record and field, a file-scope
// object by its name (and file, if internal), anything else by its function.
std::string objectKey(const clang::Expr *e, const clang::SourceManager &sm) {
    if (!e) {
        return "";
    }
    e = e->IgnoreParenCasts();
    if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(e)) {
        if (uo->getOpcode() == clang::UO_AddrOf) {
            const clang::Expr *sub = uo->getSubExpr()->IgnoreParenCasts();
            if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(sub)) {
                if (const auto *fd = llvm::dyn_cast<clang::FieldDecl>(me->getMemberDecl())) {
                    return "field:" + recordName(fd->getParent(), sm) + "." + fd->getName().str();
                }
                return "";
            }
            if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(sub)) {
                if (const auto *vd = llvm::dyn_cast<clang::VarDecl>(dre->getDecl())) {
                    return varKey(vd, sm);
                }
                return "";
            }
            if (const auto *ase = llvm::dyn_cast<clang::ArraySubscriptExpr>(sub)) {
                std::string base = objectKey(ase->getBase(), sm);
                if (base.empty()) {
                    if (const auto *bd = llvm::dyn_cast<clang::DeclRefExpr>(ase->getBase()->IgnoreParenCasts())) {
                        if (const auto *vd = llvm::dyn_cast<clang::VarDecl>(bd->getDecl())) {
                            base = varKey(vd, sm);
                        }
                    }
                }
                return base.empty() ? "" : "elem:" + base;
            }
        }
        return "";
    }
    if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
        if (const auto *vd = llvm::dyn_cast<clang::VarDecl>(dre->getDecl())) {
            return "ptr:" + varKey(vd, sm);
        }
    }
    return "";
}

std::string displayName(const std::string &key) {
    std::string k = key;
    std::size_t at = k.find('@');
    if (at != std::string::npos) {
        k.resize(at);
    }
    std::size_t cut = k.find_last_of(":.");
    return cut == std::string::npos ? k : k.substr(cut + 1U);
}

// A write that other threads can see: file-scope or static storage, or any
// object reached through a pointer (member arrow, dereference, subscript of a
// pointer). Automatic objects whose address is not taken are private.
bool isSharedLValue(const clang::Expr *e) {
    if (!e) {
        return false;
    }
    e = e->IgnoreParenImpCasts();
    if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
        const auto *vd = llvm::dyn_cast<clang::VarDecl>(dre->getDecl());
        return vd && vd->hasGlobalStorage();
    }
    if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(e)) {
        return me->isArrow() || isSharedLValue(me->getBase());
    }
    if (const auto *ase = llvm::dyn_cast<clang::ArraySubscriptExpr>(e)) {
        const clang::Expr *base = ase->getBase();
        if (const auto *ice = llvm::dyn_cast<clang::ImplicitCastExpr>(base)) {
            if (ice->getCastKind() == clang::CK_ArrayToPointerDecay) {
                return isSharedLValue(ice->getSubExpr());
            }
        }
        return true;
    }
    if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(e)) {
        return uo->getOpcode() == clang::UO_Deref;
    }
    return false;
}

const char *const loadHint = "Call t_atomic_u32_load_acquire (t_atomic_u32_load_relaxed only where the value guards no data).";
const char *const storeHint = "Call t_atomic_u32_store_release (t_atomic_u32_store_relaxed only where it publishes no data).";
const char *const rmwHint = "Call the read-modify-write by its _acqrel name, e.g. t_atomic_u32_fetch_add_acqrel.";
const char *const fenceHint = "Call t_atomic_u32_fence_seqcst.";
const char *const anyHint = "Call an operation whose name ends in its order: _relaxed, _acquire, _release, _acqrel or _seqcst.";

const char *hintFor(AtomicKind kind) {
    switch (kind) {
    case AtomicKind::Load:
        return loadHint;
    case AtomicKind::Store:
        return storeHint;
    case AtomicKind::Rmw:
        return rmwHint;
    case AtomicKind::Fence:
        return fenceHint;
    default:
        return anyHint;
    }
}

// <stdatomic.h> spells atomic_thread_fence as a builtin: name the call the
// user wrote, not the builtin it expands to.
std::string userSpelling(llvm::StringRef name) {
    if (name.starts_with("__c11_atomic_")) {
        return "atomic_" + name.drop_front(13).str();
    }
    if (name.starts_with("__atomic_")) {
        return "atomic_" + name.drop_front(9).str();
    }
    return name.str();
}

AtomicKind kindFromWord(llvm::StringRef name) {
    if (name.contains("fence")) {
        return AtomicKind::Fence;
    }
    if (name.contains("load")) {
        return AtomicKind::Load;
    }
    if (name.contains("store") || name.contains("clear")) {
        return AtomicKind::Store;
    }
    return AtomicKind::Rmw;
}

// One atomic call site, classified once (Axiom 7): the three rules read this
// and nothing else. A t_atomic_u32 call states its order in its name; a C11
// operation (an AtomicExpr from the <stdatomic.h> macros, a fence or flag
// builtin, or an atomic_* function called by name) passes it as arguments.
struct AtomicSite {
    AtomicKind kind = AtomicKind::Other;
    AtomicOrder order = AtomicOrder::Unknown;   // the (success) order
    bool tatomic = false;
    std::string name;                           // the operation as written
    const clang::Expr *object = nullptr;        // the atomic object's address
    std::vector<std::pair<const clang::Expr *, std::string>> orders; // C11 order arguments
};

bool classifyAtomicSite(const clang::Expr *e, const clang::ASTContext &ctx, AtomicSite &out) {
    out = AtomicSite();
    if (const auto *ae = llvm::dyn_cast_or_null<clang::AtomicExpr>(e)) {
        out.object = ae->getPtr();
        out.name = "atomic operation";
        switch (ae->getOp()) {
        case clang::AtomicExpr::AO__c11_atomic_init:
        case clang::AtomicExpr::AO__opencl_atomic_init:
            out.kind = AtomicKind::Init;
            out.order = AtomicOrder::None;
            return true;
        case clang::AtomicExpr::AO__c11_atomic_load:
        case clang::AtomicExpr::AO__atomic_load:
        case clang::AtomicExpr::AO__atomic_load_n:
            out.kind = AtomicKind::Load;
            break;
        case clang::AtomicExpr::AO__c11_atomic_store:
        case clang::AtomicExpr::AO__atomic_store:
        case clang::AtomicExpr::AO__atomic_store_n:
            out.kind = AtomicKind::Store;
            break;
        default:
            out.kind = AtomicKind::Rmw;
            break;
        }
        out.order = exprOrder(ae->getOrder(), ctx);
        out.orders.emplace_back(ae->getOrder(), "atomic operation");
        if (ae->isCmpXChg()) {
            out.orders.emplace_back(ae->getOrderFail(), "atomic compare-exchange failure");
        }
        return true;
    }
    const auto *ce = llvm::dyn_cast_or_null<clang::CallExpr>(e);
    const clang::FunctionDecl *callee = ce ? ce->getDirectCallee() : nullptr;
    if (!callee) {
        return false;
    }
    llvm::StringRef name = simpleName(callee);
    if (classifyTAtomicName(name, out.kind, out.order)) {
        out.tatomic = true;
        out.name = name.str();
        out.object = ce->getNumArgs() > 0U ? ce->getArg(0) : nullptr;
        return true;
    }
    int idx = builtinOrderArg(name);
    if (idx >= 0) {
        if (static_cast<unsigned>(idx) >= ce->getNumArgs()) {
            return false;
        }
        out.name = userSpelling(name);
        out.kind = kindFromWord(name);
        out.object = idx == 0 ? nullptr : ce->getArg(0);
        out.order = exprOrder(ce->getArg(static_cast<unsigned>(idx)), ctx);
        out.orders.emplace_back(ce->getArg(static_cast<unsigned>(idx)), out.name);
        return true;
    }
    if (!name.starts_with("atomic_")) {
        return false;
    }
    for (const clang::Expr *arg : ce->arguments()) {
        if (isMemoryOrderType(arg->IgnoreParenImpCasts()->getType()) ||
            isMemoryOrderType(arg->getType())) {
            if (out.orders.empty()) {
                out.order = exprOrder(arg, ctx);
            }
            out.orders.emplace_back(arg, name.str());
        }
    }
    if (out.orders.empty()) {
        return false;
    }
    out.name = name.str();
    out.kind = kindFromWord(name);
    if (out.kind != AtomicKind::Fence && ce->getNumArgs() > 0U &&
        ce->getArg(0)->getType()->isPointerType()) {
        out.object = ce->getArg(0);
    }
    return true;
}

struct PublishEvent {
    clang::SourceLocation loc;
    bool write = false;
    AtomicKind kind = AtomicKind::Other;
    AtomicOrder order = AtomicOrder::Unknown;
    bool c11 = false;
    std::string key;
};

// Collects, in one function body, the non-atomic writes to shared data and
// the atomic operations with the object they name.
class PublishCollector : public clang::RecursiveASTVisitor<PublishCollector> {
public:
    PublishCollector(clang::ASTContext &ctx, std::vector<PublishEvent> &events)
        : ctx_(ctx), events_(events) {}

    bool VisitBinaryOperator(clang::BinaryOperator *bo) {
        if (bo->isAssignmentOp() && isSharedLValue(bo->getLHS())) {
            addWrite(bo->getEndLoc());
        }
        return true;
    }

    bool VisitUnaryOperator(clang::UnaryOperator *uo) {
        if (uo->isIncrementDecrementOp() && isSharedLValue(uo->getSubExpr())) {
            addWrite(uo->getEndLoc());
        }
        return true;
    }

    bool VisitCallExpr(clang::CallExpr *ce) {
        addSite(ce);
        return true;
    }

    bool VisitAtomicExpr(clang::AtomicExpr *ae) {
        addSite(ae);
        return true;
    }

private:
    clang::ASTContext &ctx_;
    std::vector<PublishEvent> &events_;

    void addSite(const clang::Expr *e) {
        AtomicSite site;
        if (!classifyAtomicSite(e, ctx_, site) || site.kind == AtomicKind::Init || !site.object) {
            return;
        }
        PublishEvent ev;
        ev.loc = e->getBeginLoc();
        ev.kind = site.kind;
        ev.order = site.order;
        ev.c11 = !site.tatomic;
        ev.key = objectKey(site.object, ctx_.getSourceManager());
        events_.push_back(ev);
    }

    void addWrite(clang::SourceLocation loc) {
        PublishEvent ev;
        ev.loc = loc;
        ev.write = true;
        events_.push_back(ev);
    }
};

} // namespace

bool holdsPointer(clang::QualType T) {
    T = T.getCanonicalType();
    if (const auto *Array = llvm::dyn_cast<clang::ArrayType>(T.getTypePtr())) {
        return holdsPointer(Array->getElementType());
    }
    if (const auto *Atomic = T->getAs<clang::AtomicType>()) {
        return holdsPointer(Atomic->getValueType());
    }
    if (const auto *Record = T->getAs<clang::RecordType>()) {
        const auto *Def = Record->getDecl()->getDefinition();
        if (Def == nullptr) {
            return true;
        }
        for (const auto *Field : Def->fields()) {
            if (holdsPointer(Field->getType())) {
                return true;
            }
        }
        return false;
    }
    return !T->isArithmeticType() && !T->isEnumeralType();
}

const clang::Expr *orderedC11Object(const clang::AtomicExpr *AE, const clang::ASTContext &Ctx) {
    AtomicSite site;
    if (!classifyAtomicSite(AE, Ctx, site) || site.kind == AtomicKind::Init) {
        return nullptr;
    }
    for (std::size_t i = 0; i < site.orders.size(); ++i) {
        const clang::Expr *arg = site.orders[i].first;
        clang::Expr::EvalResult r;
        if (!arg || arg->isValueDependent() || !arg->EvaluateAsInt(r, Ctx) ||
            r.Val.getInt().getExtValue() == 1) { // consume, which orderFromValue promotes
            return nullptr;
        }
        const AtomicOrder order = exprOrder(arg, Ctx);
        const bool reads = site.kind == AtomicKind::Load || i > 0U; // i > 0: a failed exchange
        const bool ordered = order == AtomicOrder::SeqCst ||
                             (reads ? order == AtomicOrder::Acquire
                              : site.kind == AtomicKind::Store
                                  ? order == AtomicOrder::Release
                                  : (hasRelease(order) || hasAcquire(order)));
        if (!ordered) {
            return nullptr;
        }
    }
    // The order protects the word, not what an address in it leads to.
    if (site.orders.empty() || !site.object || holdsPointer(site.object->getType()->getPointeeType())) {
        return nullptr;
    }
    return site.object;
}

bool isOrderedTAtomicCall(const clang::FunctionDecl *Callee, const clang::SourceManager &SM,
                          const LintConfig &Cfg) {
    AtomicKind kind;
    AtomicOrder order;
    if (!classifyTAtomicName(simpleName(Callee), kind, order) || kind == AtomicKind::Init ||
        kind == AtomicKind::Other || order == AtomicOrder::Unknown) {
        return false;
    }
    // The real operations stand in the header that defines the word itself.
    const clang::QualType pointed =
        Callee->getNumParams() > 0U ? Callee->getParamDecl(0)->getType()->getPointeeType() : clang::QualType();
    const clang::RecordDecl *word = pointed.isNull() ? nullptr : pointed->getAsRecordDecl();
    if (!word) {
        return false;
    }
    const std::string home = SM.getFilename(SM.getExpansionLoc(word->getLocation())).str();
    if (isPathInSlice(home, Cfg)) {
        return false;
    }
    for (const clang::FunctionDecl *decl : Callee->redecls()) {
        if (SM.getFilename(SM.getExpansionLoc(decl->getLocation())).str() != home) {
            return false;
        }
    }
    return true;
}

void reportRelaxedPublish(const AtomicsCrossTU &Cross, std::vector<LintDiagnostic> &Diags) {
    // A function in a header shared by two translation units is scanned twice.
    std::set<std::tuple<std::string, unsigned, unsigned, std::string>> seen;
    for (const auto &kv : Cross.relaxedStores) {
        const LintDiagnostic &d = kv.second;
        if (Cross.acquireFlags.count(kv.first) != 0U &&
            seen.insert(std::make_tuple(d.file, d.line, d.column, d.message)).second) {
            Diags.push_back(d);
        }
    }
}

AtomicsVisitor::AtomicsVisitor(clang::ASTContext &Ctx,
                               const LintConfig &Cfg,
                               std::vector<LintDiagnostic> &Diags,
                               AtomicsCrossTU &Cross,
                               const std::vector<clang::SourceLocation> &AtomicVoidLocations)
    : Ctx_(Ctx), Cfg_(Cfg), Diags_(Diags), Cross_(Cross),
      AtomicVoidLocations_(AtomicVoidLocations) {}

bool AtomicsVisitor::locInSlice(clang::SourceLocation Loc) const {
    const clang::SourceManager &SM = Ctx_.getSourceManager();
    clang::SourceLocation expLoc = SM.getExpansionLoc(Loc);
    if (expLoc.isInvalid()) {
        return false;
    }
    return isPathInSlice(SM.getFilename(expLoc).str(), Cfg_);
}

bool AtomicsVisitor::makeDiag(const std::string &RuleID, clang::SourceLocation Loc,
                              const std::string &Msg, const std::string &Hint,
                              LintDiagnostic &Out) {
    const clang::SourceManager &SM = Ctx_.getSourceManager();
    clang::SourceLocation expLoc = SM.getExpansionLoc(Loc);
    if (expLoc.isInvalid()) {
        return false;
    }
    std::string rawFile = SM.getFilename(expLoc).str();
    if (!isPathInSlice(rawFile, Cfg_)) {
        return false;
    }
    std::string relFile = makeRelativeFile(rawFile, Cfg_);
    unsigned line = SM.getSpellingLineNumber(expLoc);
    unsigned col = SM.getSpellingColumnNumber(expLoc);
    if (!Reported_.insert(std::make_tuple(RuleID, relFile, line, col, Msg)).second) {
        return false;
    }
    Out.rule_id = RuleID;
    Out.severity = "error";
    Out.file = relFile;
    Out.line = line;
    Out.column = col;
    Out.message = Msg;
    Out.hint = Hint;
    return true;
}

void AtomicsVisitor::addDiag(const std::string &RuleID, clang::SourceLocation Loc,
                             const std::string &Msg, const std::string &Hint) {
    LintDiagnostic d;
    if (makeDiag(RuleID, Loc, Msg, Hint, d)) {
        Diags_.push_back(std::move(d));
    }
}

void AtomicsVisitor::run() {
    misraActive_ = threadsRulesActive(Ctx_, Cfg_);
    if (misraActive_) {
        for (auto loc : AtomicVoidLocations_) {
            addDiag("T-L1-MISRA-11-10", loc, "Atomic qualification of void (Rule 11.10).",
                    "Use a complete value type or make the pointer atomic with _Atomic(void *).");
        }
    }
    TraverseDecl(Ctx_.getTranslationUnitDecl());
}

// Clang inserts AtomicToNonAtomic on both dot and arrow bases. Look
// through implicit conversions only. A loaded snapshot is a plain record.
bool AtomicsVisitor::VisitMemberExpr(clang::MemberExpr *ME) {
    if (!misraActive_ || ME->isImplicitAccess()) return true;
    const auto *base = ME->getBase()->IgnoreParens();
    // Preserve array decay in array->field and pointer loads in p->field.
    if (const auto *cast = llvm::dyn_cast<clang::ImplicitCastExpr>(base)) {
        if (cast->getCastKind() == clang::CK_AtomicToNonAtomic) base = cast->getSubExpr();
    }
    auto type = base->getType();
    if (ME->isArrow()) type = type->getPointeeType();
    if (type.isNull()) return true;
    const auto *atomic = type->getAs<clang::AtomicType>();
    if (atomic && atomic->getValueType()->isRecordType()) {
        addDiag("T-L1-MISRA-12-6", ME->getMemberLoc(),
                "Direct member access on an atomic struct or union (Rule 12.6).",
                "Load a whole snapshot before reading fields. Update the whole object atomically.");
    }
    return true;
}

bool AtomicsVisitor::VisitFunctionDecl(clang::FunctionDecl *FD) {
    if (!FD || !FD->doesThisDeclarationHaveABody() || !locInSlice(FD->getLocation())) {
        return true;
    }
    checkForwardingWrapper(FD);
    scanPublication(FD);
    return true;
}

// T-L1-ATOMIC-ORDER-EXPLICIT: a function that only forwards its t_atomic_u32
// parameter to one ordered operation is an alias of it; its name must keep
// the order visible at the call sites.
void AtomicsVisitor::checkForwardingWrapper(const clang::FunctionDecl *FD) {
    llvm::StringRef own = simpleName(FD);
    const auto *body = llvm::dyn_cast_or_null<clang::CompoundStmt>(FD->getBody());
    if (own.empty() || !body || body->size() != 1U) {
        return;
    }
    const clang::Stmt *only = body->body_front();
    const clang::Expr *e = nullptr;
    if (const auto *rs = llvm::dyn_cast<clang::ReturnStmt>(only)) {
        e = rs->getRetValue();
    } else {
        e = llvm::dyn_cast<clang::Expr>(only);
    }
    AtomicSite site;
    if (!e || !classifyAtomicSite(e->IgnoreParenCasts(), Ctx_, site) || !site.tatomic ||
        site.kind == AtomicKind::Init || site.order == AtomicOrder::Unknown || !site.object) {
        return;
    }
    const auto *arg = llvm::dyn_cast<clang::DeclRefExpr>(site.object->IgnoreParenCasts());
    const auto *parm = arg ? llvm::dyn_cast<clang::ParmVarDecl>(arg->getDecl()) : nullptr;
    if (!parm || !isTAtomicPtrType(parm->getType()) || parm->getDeclContext() != FD) {
        return;
    }
    AtomicOrder ownOrder = nameOrder(own);
    if (ownOrder == site.order) {
        return;
    }
    std::string suffix = std::string("_") + orderName(site.order);
    std::string msg = ownOrder == AtomicOrder::Unknown
        ? "'" + own.str() + "' forwards its atomic object to " + site.name +
              " but its name does not state the memory order."
        : "'" + own.str() + "' forwards its atomic object to " + site.name +
              " but its name states " + orderName(ownOrder) + " order.";
    addDiag("T-L1-ATOMIC-ORDER-EXPLICIT", FD->getLocation(), msg,
            "Call " + site.name + " directly, or end the wrapper's name with " + suffix + ".");
}

// T-L1-RELAXED-PUBLISH, first half: record the acquiring readers and the
// stores without release that follow a non-atomic write to shared data.
void AtomicsVisitor::scanPublication(const clang::FunctionDecl *FD) {
    std::vector<PublishEvent> events;
    PublishCollector collector(Ctx_, events);
    collector.TraverseStmt(FD->getBody());
    const clang::SourceManager &SM = Ctx_.getSourceManager();
    std::stable_sort(events.begin(), events.end(), [&SM](const PublishEvent &a, const PublishEvent &b) {
        return SM.isBeforeInTranslationUnit(SM.getExpansionLoc(a.loc), SM.getExpansionLoc(b.loc));
    });
    const PublishEvent *lastWrite = nullptr;
    for (const PublishEvent &ev : events) {
        if (ev.write) {
            lastWrite = &ev;
            continue;
        }
        if (ev.key.empty()) {
            continue;
        }
        if ((ev.kind == AtomicKind::Load || ev.kind == AtomicKind::Rmw) && hasAcquire(ev.order)) {
            Cross_.acquireFlags.insert(ev.key);
        }
        if ((ev.kind != AtomicKind::Store && ev.kind != AtomicKind::Rmw) || hasRelease(ev.order) ||
            ev.order == AtomicOrder::Unknown || !lastWrite) {
            continue;
        }
        unsigned writeLine = SM.getSpellingLineNumber(SM.getExpansionLoc(lastWrite->loc));
        std::string what = ev.kind == AtomicKind::Store ? "Store" : "Read-modify-write";
        std::string hint = ev.c11
            ? "Store the flag with memory_order_release (memory_order_seq_cst on C11/C17 slices) "
              "so the writes before it are visible to the acquiring reader."
            : (ev.kind == AtomicKind::Store
                   ? "Call t_atomic_u32_store_release so the writes before it are visible to the "
                     "acquiring reader."
                   : "Call the _acqrel form so the writes before it are visible to the acquiring "
                     "reader.");
        LintDiagnostic d;
        if (makeDiag("T-L1-RELAXED-PUBLISH", ev.loc,
                     what + " to '" + displayName(ev.key) +
                         "' without release order follows the non-atomic write to shared data at line " +
                         std::to_string(writeLine) +
                         "; a reader loads it with acquire, so that write is not published.",
                     hint, d)) {
            Cross_.relaxedStores.emplace_back(ev.key, std::move(d));
        }
    }
}

// T-L1-ATOMIC-ORDER-EXPLICIT: a t_atomic_u32 function used other than as the
// callee of a direct call is a function pointer, whose calls hide the order.
bool AtomicsVisitor::VisitDeclRefExpr(clang::DeclRefExpr *DRE) {
    const auto *fd = llvm::dyn_cast_or_null<clang::FunctionDecl>(DRE ? DRE->getDecl() : nullptr);
    AtomicKind kind;
    AtomicOrder order;
    if (!fd || !classifyTAtomicName(simpleName(fd), kind, order) || kind == AtomicKind::Init ||
        !locInSlice(DRE->getBeginLoc())) {
        return true;
    }
    const clang::Expr *cur = DRE;
    for (;;) {
        auto parents = Ctx_.getParents(*cur);
        if (parents.size() != 1U) {
            break;
        }
        if (const auto *ce = parents[0].get<clang::CallExpr>()) {
            if (ce->getCallee()->IgnoreParenImpCasts() == DRE) {
                return true;
            }
            break;
        }
        const auto *pe = parents[0].get<clang::Expr>();
        if (!pe || !(llvm::isa<clang::ImplicitCastExpr>(pe) || llvm::isa<clang::ParenExpr>(pe))) {
            break;
        }
        cur = pe;
    }
    addDiag("T-L1-ATOMIC-ORDER-EXPLICIT", DRE->getBeginLoc(),
            "'" + simpleName(fd).str() + "' is used as a function pointer; a call through it does not "
                "show its memory order.",
            "Call the order-suffixed operation directly at each site.");
    return true;
}

bool AtomicsVisitor::VisitCallExpr(clang::CallExpr *CE) {
    if (!CE || !locInSlice(CE->getBeginLoc())) {
        return true;
    }
    const clang::FunctionDecl *callee = CE->getDirectCallee();
    if (!callee) {
        // A call through a pointer that hands over a t_atomic_u32 object.
        const auto *fpt = CE->getCallee()->getType()->getPointeeType().isNull()
            ? nullptr
            : CE->getCallee()->getType()->getPointeeType()->getAs<clang::FunctionProtoType>();
        if (fpt) {
            for (clang::QualType pt : fpt->param_types()) {
                if (isTAtomicPtrType(pt)) {
                    addDiag("T-L1-ATOMIC-ORDER-EXPLICIT", CE->getBeginLoc(),
                            "Call through a function pointer passes a t_atomic_u32 object; the "
                            "memory order is not visible at the call site.",
                            "Call the order-suffixed operation directly at each site.");
                    break;
                }
            }
        }
        return true;
    }
    AtomicSite site;
    if (!classifyAtomicSite(CE, Ctx_, site)) {
        return true;
    }
    if (site.tatomic) {
        if (site.kind != AtomicKind::Init && site.order == AtomicOrder::Unknown) {
            addDiag("T-L1-ATOMIC-ORDER-EXPLICIT", CE->getBeginLoc(),
                    "Atomic operation '" + site.name + "' names no memory order.",
                    hintFor(site.kind));
        }
        return true;
    }
    if (misraActive_) {
        for (const auto &o : site.orders) {
            checkSeqCst(o.first, CE->getBeginLoc(), o.second);
        }
    }
    return true;
}

bool AtomicsVisitor::VisitAtomicExpr(clang::AtomicExpr *AE) {
    if (!misraActive_ || !AE || !locInSlice(AE->getBeginLoc())) {
        return true;
    }
    AtomicSite site;
    if (!classifyAtomicSite(AE, Ctx_, site) || site.kind == AtomicKind::Init) {
        return true;
    }
    for (const auto &o : site.orders) {
        checkSeqCst(o.first, AE->getBeginLoc(), o.second);
    }
    return true;
}

// T-L1-MISRA-21-25: the order must be the constant memory_order_seq_cst.
void AtomicsVisitor::checkSeqCst(const clang::Expr *Order, clang::SourceLocation Loc,
                                 const std::string &What) {
    if (exprOrder(Order, Ctx_) == AtomicOrder::SeqCst) {
        return;
    }
    addDiag("T-L1-MISRA-21-25", Loc,
            "C11 " + What + " uses " + orderSpelling(Order, Ctx_) +
                " order; C11/C17 slices use memory_order_seq_cst only (Rule 21.25).",
            "Pass memory_order_seq_cst, or call the plain form (atomic_load, atomic_store, "
            "atomic_fetch_add, ...) that implies it.");
}

} // namespace tartarus

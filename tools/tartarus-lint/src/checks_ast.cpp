#include "checks_ast.h"
#include "slice_loc.h"
#include "checks_atomics.h"
#include "checks_misra25.h"
#include "checks_state.h"
#include "checks_threads.h"
// Tier 0 headers carry no extern "C" (CP 5.11); this C++ consumer gives
// the C core its C linkage at the include site.
extern "C" {
#include "t_pcheck.h"
}

#include "clang/AST/Attr.h"
#include "clang/AST/Expr.h"
#include "clang/AST/ExprCXX.h"
#include "clang/AST/PrettyPrinter.h"
#include "clang/AST/ParentMapContext.h"
#include "clang/AST/Stmt.h"
#include "clang/Basic/SourceManager.h"
#include "clang/Lex/Lexer.h"

#include <algorithm>
#include <cctype>
#include <functional>
#include <sstream>

namespace tartarus {

namespace {

// True when type is the structure whose tag is name, or, for a structure
// without a tag, whose typedef is (t_mutex_t has none).
bool isRecordNamed(clang::QualType type, llvm::StringRef name) {
    const auto *rt = type.isNull() ? nullptr : type->getAs<clang::RecordType>();
    if (!rt) {
        return false;
    }
    const clang::TypedefNameDecl *alias = rt->getDecl()->getTypedefNameForAnonDecl();
    return (alias ? alias->getName() : rt->getDecl()->getName()) == name;
}

bool assertionStatement(clang::ASTContext &ctx, const clang::CallExpr *call) {
    const auto parents = ctx.getParents(*call);
    if (parents.size() != 1) {
        return false;
    }
    if (const auto *p = parents[0].get<clang::IfStmt>()) {
        return p->getThen() == call || p->getElse() == call;
    }
    if (const auto *p = parents[0].get<clang::ForStmt>()) {
        return p->getBody() == call;
    }
    if (const auto *p = parents[0].get<clang::WhileStmt>()) {
        return p->getBody() == call;
    }
    if (const auto *p = parents[0].get<clang::DoStmt>()) {
        return p->getBody() == call;
    }
    return parents[0].get<clang::CompoundStmt>() || parents[0].get<clang::LabelStmt>() ||
           parents[0].get<clang::SwitchCase>();
}

bool assertionHasEffects(const clang::Stmt *stmt) {
    if (const auto *bin = llvm::dyn_cast<clang::BinaryOperator>(stmt)) {
        if (bin->isAssignmentOp()) {
            return true;
        }
    }
    if (const auto *un = llvm::dyn_cast<clang::UnaryOperator>(stmt)) {
        if (un->isIncrementDecrementOp()) {
            return true;
        }
    }
    if (const auto *call = llvm::dyn_cast<clang::CallExpr>(stmt)) {
        const auto *fn = call->getDirectCallee();
        if (!fn || (!fn->hasAttr<clang::PureAttr>() && !fn->hasAttr<clang::ConstAttr>())) {
            return true;
        }
    }
    if (const auto *cast = llvm::dyn_cast<clang::ImplicitCastExpr>(stmt)) {
        if (cast->getCastKind() == clang::CK_LValueToRValue &&
            cast->getSubExpr()->getType().isVolatileQualified()) {
            return true;
        }
    }
    for (const auto *child : stmt->children()) {
        if (child && assertionHasEffects(child)) {
            return true;
        }
    }
    return false;
}

bool essentiallyBoolean(clang::ASTContext &ctx, const clang::Expr *expr) {
    expr = expr->IgnoreParenImpCasts();
    if (const auto *type = expr->getType()->getAs<clang::TypedefType>()) {
        if (type->getDecl()->getName() == "t_bool") {
            return true;
        }
    }
    if (const auto *bin = llvm::dyn_cast<clang::BinaryOperator>(expr)) {
        return bin->isComparisonOp() || bin->isLogicalOp();
    }
    if (const auto *un = llvm::dyn_cast<clang::UnaryOperator>(expr)) {
        return un->getOpcode() == clang::UO_LNot;
    }
    if (const auto *choice = llvm::dyn_cast<clang::ConditionalOperator>(expr)) {
        return essentiallyBoolean(ctx, choice->getTrueExpr()) && essentiallyBoolean(ctx, choice->getFalseExpr());
    }
    if (expr->getExprLoc().isMacroID()) {
        const auto name = clang::Lexer::getImmediateMacroName(
            expr->getExprLoc(), ctx.getSourceManager(), ctx.getLangOpts());
        if (name == "T_TRUE" || name == "T_FALSE") {
            return true;
        }
    }
    if (const auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(expr)) {
        return ref->getDecl()->getName() == "T_TRUE" || ref->getDecl()->getName() == "T_FALSE";
    }
    return expr->getType()->isBooleanType();
}

bool endsWith(const std::string &s, const std::string &suffix) {
    return s.size() >= suffix.size() &&
           s.compare(s.size() - suffix.size(), suffix.size(), suffix) == 0;
}

bool startsWith(const std::string &s, const std::string &prefix) {
    return s.rfind(prefix, 0) == 0;
}

const clang::Expr *stripExpr(const clang::Expr *E) {
    while (E) {
        if (const auto *PE = llvm::dyn_cast<clang::ParenExpr>(E)) {
            E = PE->getSubExpr();
        } else if (const auto *ICE = llvm::dyn_cast<clang::ImplicitCastExpr>(E)) {
            E = ICE->getSubExpr();
        } else {
            break;
        }
    }
    return E;
}

const clang::Expr *stripAllCasts(const clang::Expr *E) {
    while (E) {
        if (const auto *PE = llvm::dyn_cast<clang::ParenExpr>(E)) {
            E = PE->getSubExpr();
        } else if (const auto *CE = llvm::dyn_cast<clang::CastExpr>(E)) {
            E = CE->getSubExpr();
        } else {
            break;
        }
    }
    return E;
}

// isPlainCharData: an argument is a string literal or points to (or is an
// array of) plain char, Tartarus's character data; t_u8 byte data is not.
bool isPlainCharData(const clang::Expr *Arg) {
    const clang::Expr *E = stripAllCasts(Arg);
    if (!E) {
        return false;
    }
    if (llvm::isa<clang::StringLiteral>(E)) {
        return true;
    }
    clang::QualType T = E->getType().getCanonicalType();
    clang::QualType Elem;
    if (const auto *PT = T->getAs<clang::PointerType>()) {
        Elem = PT->getPointeeType();
    } else if (T->isArrayType()) {
        Elem = clang::QualType(T->getArrayElementTypeNoTypeQual(), 0);
    } else {
        return false;
    }
    const auto *BT = Elem.getCanonicalType()->getAs<clang::BuiltinType>();
    return BT && (BT->getKind() == clang::BuiltinType::Char_S ||
                  BT->getKind() == clang::BuiltinType::Char_U);
}

bool isMallocFamilyName(const std::string &name) {
    return name == "malloc" || name == "calloc" || name == "realloc" ||
           name == "free" || name == "alloca" || name == "__builtin_alloca" ||
           name == "aligned_alloc";
}

// CP 9.18: the other functions of C and POSIX that take memory from the heap or
// give it back. Somebody may have a function of their own with such a name.
bool isLibraryAllocator(const std::string &name) {
    static const std::set<std::string> names = {
        "strdup", "strndup", "wcsdup", "reallocarray", "posix_memalign", "memalign", "valloc", "pvalloc",
        "free_sized", "free_aligned_sized", "asprintf", "vasprintf", "getline", "getdelim",
        "open_memstream", "open_wmemstream", "tempnam",
    };
    return names.count(name) > 0;
}

bool isCtypeFuncName(const std::string &name) {
    static const char *const kCtype[] = {
        "isalnum", "isalpha", "isblank", "iscntrl", "isdigit", "isgraph",
        "islower", "isprint", "ispunct", "isspace", "isupper", "isxdigit",
        "tolower", "toupper"
    };
    for (const char *c : kCtype) {
        if (name == c) {
            return true;
        }
    }
    return false;
}

void collectExprVars(const clang::Stmt *S,
                     std::set<const clang::VarDecl *> &Vars,
                     std::set<std::string> &Fields) {
    if (!S) {
        return;
    }
    if (const auto *DRE = llvm::dyn_cast<clang::DeclRefExpr>(S)) {
        if (const auto *VD = llvm::dyn_cast<clang::VarDecl>(DRE->getDecl())) {
            Vars.insert(VD->getCanonicalDecl());
        }
    } else if (const auto *ME = llvm::dyn_cast<clang::MemberExpr>(S)) {
        if (const auto *FD = llvm::dyn_cast<clang::FieldDecl>(ME->getMemberDecl())) {
            Fields.insert(FD->getNameAsString());
        }
    }
    for (const clang::Stmt *Child : S->children()) {
        collectExprVars(Child, Vars, Fields);
    }
}

void collectModifiedVars(const clang::Stmt *S,
                         std::set<const clang::VarDecl *> &ModVars,
                         std::set<std::string> &ModFields) {
    if (!S) {
        return;
    }
    auto recordLVal = [&](const clang::Expr *LHS) {
        LHS = stripAllCasts(LHS);
        if (!LHS) {
            return;
        }
        if (const auto *DRE = llvm::dyn_cast<clang::DeclRefExpr>(LHS)) {
            if (const auto *VD = llvm::dyn_cast<clang::VarDecl>(DRE->getDecl())) {
                ModVars.insert(VD->getCanonicalDecl());
            }
        } else if (const auto *ME = llvm::dyn_cast<clang::MemberExpr>(LHS)) {
            if (const auto *FD = llvm::dyn_cast<clang::FieldDecl>(ME->getMemberDecl())) {
                ModFields.insert(FD->getNameAsString());
            }
        }
    };

    if (const auto *BO = llvm::dyn_cast<clang::BinaryOperator>(S)) {
        if (BO->isAssignmentOp()) {
            recordLVal(BO->getLHS());
        }
    } else if (const auto *UO = llvm::dyn_cast<clang::UnaryOperator>(S)) {
        if (UO->isIncrementDecrementOp() || UO->getOpcode() == clang::UO_AddrOf) {
            recordLVal(UO->getSubExpr());
        }
    }
    for (const clang::Stmt *Child : S->children()) {
        collectModifiedVars(Child, ModVars, ModFields);
    }
}

// T-L1-U64-OPAQUE (CP 6.6): the opaque handle is the record t_u64_s or any
// type spelled through the typedef name t_u64 (the sugar walk also catches a
// t_u64 typedef'd to a native integer, whose operators would compile).
bool isU64Type(clang::QualType QT) {
    if (QT.isNull()) {
        return false;
    }
    clang::QualType Cur = QT;
    while (const auto *TT = Cur->getAs<clang::TypedefType>()) {
        if (TT->getDecl()->getName() == "t_u64") {
            return true;
        }
        Cur = TT->desugar();
    }
    const auto *RT = QT.getCanonicalType()->getAs<clang::RecordType>();
    if (!RT) {
        return false;
    }
    const clang::RecordDecl *RD = RT->getDecl();
    if (RD->getName() == "t_u64_s") {
        return true;
    }
    const clang::TypedefNameDecl *TD = RD->getTypedefNameForAnonDecl();
    return TD && TD->getName() == "t_u64";
}

// True when QT is t_u64 or a pointer to / array of (pointers to) t_u64.
bool involvesU64(clang::QualType QT) {
    for (unsigned depth = 0U; depth < 16U && !QT.isNull(); ++depth) {
        if (isU64Type(QT)) {
            return true;
        }
        if (QT->isPointerType()) {
            QT = QT->getPointeeType();
        } else if (const auto *AT = QT->getAsArrayTypeUnsafe()) {
            QT = AT->getElementType();
        } else {
            return false;
        }
    }
    return false;
}

clang::QualType stripArrays(clang::QualType QT) {
    for (unsigned depth = 0U; depth < 16U && !QT.isNull(); ++depth) {
        const auto *AT = QT->getAsArrayTypeUnsafe();
        if (!AT) {
            break;
        }
        QT = AT->getElementType();
    }
    return QT;
}

const char *const kU64OpaqueHint =
    "Use `t_u64_add` etc.: the t_u64_* API (t_u64_add, t_u64_sub, t_u64_cmp, t_u64_eq, t_u64_lo, "
    "t_u64_hi); only pass, return and assign whole t_u64 values or pointers to them.";

} // namespace

TartarusASTVisitor::TartarusASTVisitor(clang::ASTContext &Ctx,
                                       const LintConfig &Cfg,
                                       std::vector<LintDiagnostic> &Diags,
                                       CrossTUState &CrossTU)
    : Ctx_(Ctx), Cfg_(Cfg), Diags_(Diags), CrossTU_(CrossTU) {}

std::string TartarusASTVisitor::getFileForLoc(clang::SourceLocation Loc) const {
    const clang::SourceManager &SM = Ctx_.getSourceManager();
    clang::SourceLocation ExpLoc = SM.getExpansionLoc(Loc);
    if (ExpLoc.isInvalid()) {
        return "";
    }
    return SM.getFilename(ExpLoc).str();
}

bool TartarusASTVisitor::locInSlice(clang::SourceLocation Loc, bool skipTestFiles) const {
    std::string f = getFileForLoc(Loc);
    if (!isPathInSlice(f, Cfg_)) {
        return false;
    }
    if (skipTestFiles && isTestFile(f, Cfg_)) {
        return false;
    }
    return true;
}

void TartarusASTVisitor::addDiag(const std::string &RuleID,
                                 clang::SourceLocation Loc,
                                 const std::string &Msg,
                                 const std::string &Hint) {
    const clang::SourceManager &SM = Ctx_.getSourceManager();
    clang::SourceLocation ExpLoc = SM.getExpansionLoc(Loc);
    const clang::PresumedLoc PL = sliceLoc(SM, ExpLoc, Cfg_);
    if (PL.isInvalid()) {
        return;
    }
    const std::string file = PL.getFilename();
    LintDiagnostic d;
    d.rule_id = RuleID;
    d.severity = "error";
    d.file = makeRelativeFile(file, Cfg_);
    d.line = PL.getLine();
    d.column = PL.getColumn();
    d.message = Msg;
    d.hint = Hint;
    Diags_.push_back(d);
}

unsigned TartarusASTVisitor::countLogicalLines(clang::SourceRange Range) const {
    const clang::SourceManager &SM = Ctx_.getSourceManager();
    clang::SourceLocation B = SM.getExpansionLoc(Range.getBegin());
    clang::SourceLocation E = SM.getExpansionLoc(Range.getEnd());
    if (B.isInvalid() || E.isInvalid()) {
        return 0;
    }
    clang::FileID FID = SM.getFileID(B);
    if (FID != SM.getFileID(E)) {
        return 0;
    }
    bool invalid = false;
    llvm::StringRef buf = SM.getBufferData(FID, &invalid);
    if (invalid) {
        return 0;
    }
    unsigned offB = SM.getFileOffset(B);
    unsigned offE = SM.getFileOffset(E);
    if (offE < offB || offE >= buf.size()) {
        return 0;
    }
    llvm::StringRef text = buf.substr(offB, offE - offB + 1);
    unsigned count = 0;
    bool inBlockComment = false;
    std::istringstream iss(text.str());
    std::string line;
    while (std::getline(iss, line)) {
        bool hasCode = false;
        for (size_t i = 0; i < line.size(); ++i) {
            char c = line[i];
            if (inBlockComment) {
                if (c == '*' && i + 1 < line.size() && line[i + 1] == '/') {
                    inBlockComment = false;
                    ++i;
                }
                continue;
            }
            if (c == ' ' || c == '\t' || c == '\r') {
                continue;
            }
            if (c == '/' && i + 1 < line.size() && line[i + 1] == '*') {
                inBlockComment = true;
                ++i;
                continue;
            }
            if (c == '/' && i + 1 < line.size() && line[i + 1] == '/') {
                break;
            }
            hasCode = true;
            break;
        }
        if (hasCode) {
            ++count;
        }
    }
    return count;
}

unsigned TartarusASTVisitor::computeComplexity(const clang::Stmt *S) const {
    unsigned score = 0;
    if (!S) {
        return 0;
    }
    if (llvm::isa<clang::IfStmt>(S) || llvm::isa<clang::ForStmt>(S) ||
        llvm::isa<clang::WhileStmt>(S) || llvm::isa<clang::DoStmt>(S) ||
        llvm::isa<clang::ConditionalOperator>(S) ||
        llvm::isa<clang::SwitchStmt>(S)) {
        // Flat switch case labels are intentionally exempted; nested control flow
        // inside each case still increments score.
        score += 1;
    } else if (const auto *BO = llvm::dyn_cast<clang::BinaryOperator>(S)) {
        if (BO->getOpcode() == clang::BO_LAnd || BO->getOpcode() == clang::BO_LOr) {
            score += 1;
        }
    }
    for (const clang::Stmt *Child : S->children()) {
        score += computeComplexity(Child);
    }
    return score;
}

unsigned TartarusASTVisitor::pointerDepth(clang::QualType QT) const {
    unsigned depth = 0;
    clang::QualType cur = QT.getCanonicalType();
    while (const auto *PT = cur->getAs<clang::PointerType>()) {
        ++depth;
        cur = PT->getPointeeType().getCanonicalType();
    }
    return depth;
}

bool TartarusASTVisitor::containsAssertCall(const clang::Stmt *S) const {
    if (!S) {
        return false;
    }
    if (const auto *CE = llvm::dyn_cast<clang::CallExpr>(S)) {
        if (const clang::FunctionDecl *Callee = CE->getDirectCallee()) {
            const auto Name = Callee->getNameAsString();
            if (Name == "t_assert_fail" ||
                Name == "t_assert" || Name == "t_hot_assert") {
                return true;
            }
        }
    }
    for (const clang::Stmt *Child : S->children()) {
        if (containsAssertCall(Child)) {
            return true;
        }
    }
    return false;
}

void TartarusASTVisitor::collectCallGraph(const clang::FunctionDecl *Caller,
                                          const clang::Stmt *S) {
    if (!S) {
        return;
    }
    if (const auto *CE = llvm::dyn_cast<clang::CallExpr>(S)) {
        if (const clang::FunctionDecl *Callee = CE->getDirectCallee()) {
            CallGraph_[Caller->getCanonicalDecl()].insert(Callee->getCanonicalDecl());
        }
    }
    for (const clang::Stmt *Child : S->children()) {
        collectCallGraph(Caller, Child);
    }
}

void TartarusASTVisitor::checkGotoPolicy(const clang::FunctionDecl *FD) {
    const clang::SourceManager &SM = Ctx_.getSourceManager();
    const clang::CompoundStmt *Body = llvm::dyn_cast<clang::CompoundStmt>(FD->getBody());
    if (!Body) {
        return;
    }

    std::map<const clang::LabelDecl *, std::pair<unsigned, bool>> labels;
    std::vector<const clang::GotoStmt *> gotos;

    // Identify top-level labels inside the function body
    std::set<const clang::LabelDecl *> topLevelLabels;
    for (const clang::Stmt *TopS : Body->body()) {
        const clang::Stmt *Cur = TopS;
        while (const auto *LS = llvm::dyn_cast<clang::LabelStmt>(Cur)) {
            topLevelLabels.insert(LS->getDecl());
            Cur = LS->getSubStmt();
            if (!Cur) {
                break;
            }
        }
    }

    std::function<void(const clang::Stmt *)> walk = [&](const clang::Stmt *S) {
        if (!S) {
            return;
        }
        if (const auto *LS = llvm::dyn_cast<clang::LabelStmt>(S)) {
            unsigned off = SM.getFileOffset(SM.getExpansionLoc(LS->getBeginLoc()));
            bool isTop = topLevelLabels.count(LS->getDecl()) > 0;
            labels[LS->getDecl()] = std::make_pair(off, isTop);
        } else if (const auto *GS = llvm::dyn_cast<clang::GotoStmt>(S)) {
            gotos.push_back(GS);
        }
        for (const clang::Stmt *Child : S->children()) {
            walk(Child);
        }
    };
    walk(Body);

    for (const clang::GotoStmt *GS : gotos) {
        const clang::LabelDecl *LD = GS->getLabel();
        if (!LD) {
            continue;
        }
        std::string lname = LD->getNameAsString();
        unsigned gotoOff = SM.getFileOffset(SM.getExpansionLoc(GS->getGotoLoc()));
        auto it = labels.find(LD);
        if (it == labels.end()) {
            continue;
        }
        unsigned labelOff = it->second.first;
        bool isTop = it->second.second;
        if (labelOff <= gotoOff) {
            addDiag("T-L1-GOTO-POLICY", GS->getGotoLoc(),
                    "Backward or self-targeting goto '" + lname + "' is forbidden.",
                    "Use structured bounded loops instead of backward jumps.");
        } else if (!startsWith(lname, "cleanup") || !isTop) {
            addDiag("T-L1-GOTO-POLICY", GS->getGotoLoc(),
                    "goto '" + lname + "' violates Tartarus policy: only forward-only goto cleanup* to top-level teardown is permitted.",
                    "Name the teardown label 'cleanup' at the bottom of the function, or use early return guard clauses.");
        }
    }
}

uint64_t TartarusASTVisitor::sumLocalStackBytes(const clang::Stmt *S) const {
    if (!S) {
        return 0;
    }
    uint64_t total = 0;
    if (const auto *DS = llvm::dyn_cast<clang::DeclStmt>(S)) {
        for (const clang::Decl *D : DS->decls()) {
            const auto *VD = llvm::dyn_cast<clang::VarDecl>(D);
            if (!VD || VD->isStaticLocal() || VD->hasGlobalStorage() ||
                llvm::isa<clang::ParmVarDecl>(VD)) {
                continue;
            }
            clang::QualType QT = VD->getType();
            if (!QT.isNull() && !QT->isDependentType() && !QT->isIncompleteType() && !QT->isUndeducedType()) {
                int64_t bytes = Ctx_.getTypeSizeInChars(QT).getQuantity();
                if (bytes > 0) {
                    total += static_cast<uint64_t>(bytes);
                }
            }
        }
    }
    for (const clang::Stmt *Child : S->children()) {
        total += sumLocalStackBytes(Child);
    }
    return total;
}

bool TartarusASTVisitor::hasNearbySafetyComment(clang::SourceLocation Loc) const {
    const clang::SourceManager &SM = Ctx_.getSourceManager();
    clang::SourceLocation ExpLoc = SM.getExpansionLoc(Loc);
    if (ExpLoc.isInvalid()) {
        return false;
    }
    clang::FileID FID = SM.getFileID(ExpLoc);
    bool invalid = false;
    llvm::StringRef buf = SM.getBufferData(FID, &invalid);
    if (invalid) {
        return false;
    }
    unsigned targetLine = SM.getExpansionLineNumber(ExpLoc);
    return t_pcheck_has_safety_comment(
        reinterpret_cast<const t_u8 *>(buf.data()),
        static_cast<t_u32>(buf.size()),
        static_cast<t_u32>(targetLine)) == T_TRUE;
}

bool TartarusASTVisitor::hasDocCommentAbove(clang::SourceLocation Loc) const {
    const clang::SourceManager &SM = Ctx_.getSourceManager();
    clang::SourceLocation ExpLoc = SM.getExpansionLoc(Loc);
    if (ExpLoc.isInvalid()) {
        return false;
    }
    clang::FileID FID = SM.getFileID(ExpLoc);
    bool invalid = false;
    llvm::StringRef buf = SM.getBufferData(FID, &invalid);
    if (invalid) {
        return false;
    }
    unsigned declLine = SM.getExpansionLineNumber(ExpLoc);
    return t_pcheck_has_doc_comment_above(
        reinterpret_cast<const t_u8 *>(buf.data()),
        static_cast<t_u32>(buf.size()),
        static_cast<t_u32>(declLine)) == T_TRUE;
}

bool TartarusASTVisitor::isDeclaredInTartarusRuntime(const clang::FunctionDecl *FD) const {
    if (!FD) {
        return false;
    }
    for (const clang::FunctionDecl *Redecl : FD->redecls()) {
        std::string rfile = getFileForLoc(Redecl->getLocation());
        if (rfile.find("/include/tartarus") != std::string::npos) {
            return true;
        }
    }
    return false;
}

bool TartarusASTVisitor::VisitFunctionDecl(clang::FunctionDecl *FD) {
    if (!FD || FD->isImplicit()) {
        return true;
    }

    std::string fname = FD->getNameAsString();
    if (FD->doesThisDeclarationHaveABody() && FD->isExternC() && FD->isExternallyVisible() && locInSlice(FD->getLocation(), true)) {
        CrossTU_.defined_like_system.insert(fname); // CP 9.18
    }
    if (!Cfg_.quarantine && (Cfg_.env == "freestanding" || Cfg_.env == "kernel") &&
        FD->isThisDeclarationADefinition() && FD->hasBody() &&
        locInSlice(FD->getLocation(), false)) {
        uint64_t stackBytes = sumLocalStackBytes(FD->getBody());
        uint64_t limit = (Cfg_.env == "kernel") ? 4096U : 2048U;
        if (stackBytes > limit) {
            addDiag("T-L1-STACK-FRAME", FD->getLocation(),
                    "Function '" + fname + "' allocates " + std::to_string(stackBytes) +
                        " bytes of local stack variables (" + Cfg_.env + " limit is " +
                        std::to_string(limit) + " bytes).",
                    "Move large local arrays/structs to static storage or caller-owned buffers to respect the stack ceiling.");
        }
    }

    if (!locInSlice(FD->getLocation(), true)) {
        return true;
    }
    std::string file = getFileForLoc(FD->getLocation());

    if (!Cfg_.quarantine) {
        // Record & validate exported slice header functions (T-L1-PUBLIC-DOC, T-L1-API-PREFIX, T-L1-API-TESTED)
        if (endsWith(file, ".h") && FD->getStorageClass() != clang::SC_Static) {
            const clang::SourceManager &SM = Ctx_.getSourceManager();
            clang::PresumedLoc PL = SM.getPresumedLoc(SM.getExpansionLoc(FD->getBeginLoc()), false);
            if (!PL.isInvalid()) {
                ExportedFuncLoc &locEntry = CrossTU_.exported_header_funcs[fname];
                if (locEntry.file.empty()) {
                    locEntry.file = makeRelativeFile(file, Cfg_);
                    locEntry.line = PL.getLine();
                    locEntry.column = PL.getColumn();
                }
            }
            if (!hasDocCommentAbove(FD->getBeginLoc())) {
                addDiag("T-L1-PUBLIC-DOC", FD->getBeginLoc(),
                        "Exported header function '" + fname + "' lacks a /* ... */ contract comment immediately above it.",
                        "Add a C89 /* ... */ comment directly above '" + fname + "' documenting behavior and error returns.");
            }
            if (Cfg_.slice_mode == "greenfield" && !Cfg_.slice_name.empty() &&
                !isDeclaredInTartarusRuntime(FD) &&
                !startsWith(fname, Cfg_.slice_name + "_")) {
                addDiag("T-L1-API-PREFIX", FD->getLocation(),
                        "Exported function '" + fname + "' must use the '" + Cfg_.slice_name + "_' namespace prefix.",
                        "Rename '" + fname + "' to '" + Cfg_.slice_name + "_" + fname + "' to prevent symbol collisions.");
            }
        }

        // T-L1-NO-TENTATIVE-DEF: explicit `extern` declaration inside .c file
        if (endsWith(file, ".c") && FD->getStorageClass() == clang::SC_Extern &&
            !FD->isThisDeclarationADefinition()) {
            addDiag("T-L1-NO-TENTATIVE-DEF", FD->getLocation(),
                    "Explicit extern function declaration '" + fname + "' inside .c file is forbidden.",
                    "Declare cross-TU interfaces in the slice .h header file.");
        }

        if (FD->param_size() > 6) {
            addDiag("T-L1-PARAMS", FD->getLocation(),
                    "Function '" + fname + "' has " + std::to_string(FD->param_size()) +
                        " parameters (limit is 6).",
                    "Group related parameters into a validated struct.");
        }

        for (const clang::ParmVarDecl *PVD : FD->parameters()) {
            if (!PVD) {
                continue;
            }
            unsigned depth = pointerDepth(PVD->getType());
            if (depth > 2) {
                addDiag("T-L1-PTR-DEPTH", PVD->getLocation(),
                        "Parameter '" + PVD->getNameAsString() + "' has pointer depth " +
                            std::to_string(depth) + " (limit is 2).",
                        "Avoid deep multi-level pointer indirection.");
            }
            if (PVD->getType().getCanonicalType()->isFunctionPointerType() &&
                !PVD->getType().isConstQualified()) {
                addDiag("T-L1-FNPTR-CONST", PVD->getLocation(),
                        "Function pointer parameter '" + PVD->getNameAsString() +
                            "' must be const-qualified.",
                        "Declare parameter as 'ret (* const " + PVD->getNameAsString() + ")(...)'.");
            }
        }
    }

    if (!FD->isThisDeclarationADefinition() || !FD->hasBody()) {
        return true;
    }

    const clang::FunctionDecl *CanonFD = FD->getCanonicalDecl();
    SliceFuncs_.push_back(CanonFD);
    collectCallGraph(CanonFD, FD->getBody());

    unsigned lines = countLogicalLines(FD->getBody()->getSourceRange());
    unsigned complexity = 1 + computeComplexity(FD->getBody());

    if (Cfg_.quarantine) {
        if (tartarus::isGeneratedFile(file, Cfg_)) {
            return true;
        }
        if (lines > Cfg_.max_func_lines) {
            addDiag("T-L1-QUARANTINE-FUNC-LEN", FD->getLocation(),
                    "Quarantine shell function '" + fname + "' has " + std::to_string(lines) +
                        " logical lines (cap is " + std::to_string(Cfg_.max_func_lines) + ").",
                    "Keep foreign_quarantine functions minimal; extract computational logic into C89 core.");
        }
        if (complexity > Cfg_.max_complexity) {
            addDiag("T-L1-QUARANTINE-COMPLEXITY", FD->getLocation(),
                    "Quarantine shell function '" + fname + "' has cyclomatic complexity " +
                        std::to_string(complexity) + " (cap is " + std::to_string(Cfg_.max_complexity) + ").",
                    "Flatten branching or move business rules into a Tartarus C89 core slice.");
        }
        return true;
    }

    if (lines > 120) {
        addDiag("T-L1-FUNC-LEN", FD->getLocation(),
                "Function '" + fname + "' has " + std::to_string(lines) +
                    " logical lines (limit is 120).",
                "Decompose large functions into cohesive, testable helpers.");
    }

    if (lines > 10 && !containsAssertCall(FD->getBody())) {
        addDiag("T-L1-ASSERT-DENSITY", FD->getLocation(),
                "Function '" + fname + "' (" + std::to_string(lines) +
                    " logical lines) lacks a t_assert(...) invariant check.",
                "Add at least one t_assert(...) precondition or invariant check (required for functions > 10 logical lines).");
    }

    if (complexity > 20) {
        addDiag("T-L1-COMPLEXITY", FD->getLocation(),
                "Function '" + fname + "' has cyclomatic complexity " +
                    std::to_string(complexity) + " (limit is 20).",
                "Split nested branches into helper functions or use a flat switch dispatch table.");
    }

    checkGotoPolicy(FD);

    return true;
}

// The shared atomic object an argument hands to an ordered operation: a
// t_atomic_u32 (CP 9.13j), an _Atomic object of C11 or an atomic_flag (CP 9.13l),
// or null. Only &word and &words[i] count: a copy, a member access and a pointer
// kept in shared state read the word directly.
const clang::Expr *TartarusASTVisitor::atomicWordArgument(const clang::Expr *arg) const {
    const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(arg->IgnoreParenImpCasts());
    if (!uo || uo->getOpcode() != clang::UO_AddrOf) {
        return nullptr;
    }
    const clang::Expr *obj = uo->getSubExpr()->IgnoreParens();
    // <stdatomic.h> hands on the member _Value of the flag that &flag names.
    if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(obj)) {
        const auto *flag = llvm::dyn_cast<clang::UnaryOperator>(me->getBase()->IgnoreParenImpCasts());
        if (!me->isArrow() || me->getMemberDecl()->getName() != "_Value" || !flag ||
            flag->getOpcode() != clang::UO_AddrOf ||
            !isRecordNamed(flag->getSubExpr()->getType(), "atomic_flag")) {
            return nullptr;
        }
        obj = flag->getSubExpr()->IgnoreParens();
    } else if (!isRecordNamed(obj->getType(), "t_atomic_u32_s") && !obj->getType()->isAtomicType()) {
        return nullptr;
    }
    const clang::Expr *base = obj;
    if (const auto *ase = llvm::dyn_cast<clang::ArraySubscriptExpr>(obj)) {
        base = ase->getBase()->IgnoreParenImpCasts();
        if (!base->getType()->isArrayType()) {
            return nullptr;
        }
    }
    return llvm::isa<clang::DeclRefExpr>(base) ? obj : nullptr;
}

// True when S hands the same word to an operation: store(&w, load(&w) + 1).
bool TartarusASTVisitor::readsAtomicWord(const clang::Stmt *S, const clang::Expr *word) const {
    if (!S) {
        return false;
    }
    if (llvm::isa<clang::CallExpr>(S) || llvm::isa<clang::AtomicExpr>(S)) {
        llvm::FoldingSetNodeID want;
        word->Profile(want, Ctx_, true);
        for (const clang::Stmt *child : S->children()) {
            const auto *arg = llvm::dyn_cast_or_null<clang::Expr>(child);
            if (const clang::Expr *other = arg ? atomicWordArgument(arg) : nullptr) {
                llvm::FoldingSetNodeID got;
                other->Profile(got, Ctx_, true);
                if (got == want) {
                    return true;
                }
            }
        }
    }
    for (const clang::Stmt *Child : S->children()) {
        if (readsAtomicWord(Child, word)) {
            return true;
        }
    }
    return false;
}

bool TartarusASTVisitor::isMutexVarDecl(const clang::VarDecl *VD) const {
    if (!VD) {
        return false;
    }
    if (threadsRulesActive(Ctx_, Cfg_) && isC11ThreadOrSyncType(VD->getType())) {
        return true;
    }
    // The type itself, not its name as text (CP 9.13j): a pointer to a mutex
    // and a function that takes one are shared state like any other.
    return isRecordNamed(Ctx_.getBaseElementType(VD->getType()), "t_mutex_t");
}

bool TartarusASTVisitor::VisitVarDecl(clang::VarDecl *VD) {
    if (Cfg_.quarantine || !VD || VD->isImplicit() || !locInSlice(VD->getLocation(), true)) {
        return true;
    }

    std::string vname = VD->getNameAsString();

    unsigned depth = pointerDepth(VD->getType());
    if (depth > 2) {
        addDiag("T-L1-PTR-DEPTH", VD->getLocation(),
                "Variable '" + vname + "' has pointer depth " +
                    std::to_string(depth) + " (limit is 2).",
                "Avoid pointer indirection deeper than 2 levels.");
    }

    if (VD->getType().getCanonicalType()->isFunctionPointerType() &&
        !VD->getType().isConstQualified()) {
        addDiag("T-L1-FNPTR-CONST", VD->getLocation(),
                "Function pointer variable '" + vname + "' must be const-qualified.",
                "Mark function pointer variables as const.");
    }

    std::string file = getFileForLoc(VD->getLocation());
    if (endsWith(file, ".h") && VD->isFileVarDecl() &&
        !VD->hasInit() && VD->getStorageClass() != clang::SC_Extern) {
        addDiag("T-L1-NO-TENTATIVE-DEF", VD->getLocation(),
                "Tentative definition '" + vname + "' in header file is forbidden.",
                "Use 'extern' in the header and define the object in exactly one .c file.");
    }
    if (endsWith(file, ".c") &&
        !llvm::isa<clang::ParmVarDecl>(VD) &&
        VD->getStorageClass() == clang::SC_Extern &&
        VD->isThisDeclarationADefinition() == clang::VarDecl::DeclarationOnly) {
        addDiag("T-L1-NO-TENTATIVE-DEF", VD->getLocation(),
                "Explicit extern object declaration '" + vname + "' inside .c file is forbidden.",
                "Move the extern declaration of '" + vname + "' into the slice .h header.");
    }
    if (endsWith(file, ".c") && VD->isFileVarDecl() &&
        VD->isThisDeclarationADefinition() == clang::VarDecl::TentativeDefinition) {
        bool hasPriorDef = false;
        for (const clang::VarDecl *prev = VD->getPreviousDecl(); prev; prev = prev->getPreviousDecl()) {
            if (prev->isThisDeclarationADefinition() != clang::VarDecl::DeclarationOnly) {
                hasPriorDef = true;
                break;
            }
        }
        if (hasPriorDef) {
            addDiag("T-L1-NO-TENTATIVE-DEF", VD->getLocation(),
                    "Duplicate tentative definition '" + vname + "' in .c file is forbidden.",
                    "Keep a single explicit definition with an initializer in one .c file.");
        } else if (VD->getStorageClass() == clang::SC_None) {
            addDiag("T-L1-NO-TENTATIVE-DEF", VD->getLocation(),
                    "Tentative definition '" + vname + "' in .c file is forbidden.",
                    "Add an explicit initializer, or declare the object 'static' if it is internal to this file.");
        }
    }

    if ((VD->isFileVarDecl() || VD->isStaticLocal()) &&
        VD->getStorageClass() != clang::SC_Extern &&
        !VD->getType().isConstQualified()) {
        if (Cfg_.mode == "pure") {
            addDiag("T-L1-PURE-GLOBALS", VD->getLocation(),
                    "Mutable global or static state '" + vname +
                        "' is forbidden in pure concurrency mode.",
                    "Pass explicit state structs by pointer or declare read-only data 'const'.");
        } else if (Cfg_.mode == "concurrent" && !isMutexVarDecl(VD)) {
            SharedVars_.insert(VD->getCanonicalDecl());
        }
    }

    return true;
}

bool TartarusASTVisitor::VisitFieldDecl(clang::FieldDecl *FD) {
    if (Cfg_.quarantine || !FD || FD->isImplicit() || !locInSlice(FD->getLocation(), true)) {
        return true;
    }
    std::string fname = FD->getNameAsString();

    if (FD->hasAttr<clang::PackedAttr>()) {
        addDiag("T-L1-NO-BITFIELD-PACK", FD->getLocation(),
                "Packed struct field '" + fname + "' is forbidden.",
                "Remove packed attributes and use natural field ordering.");
    }
    if (FD->isBitField() && FD->getType()->isSignedIntegerType()) {
        addDiag("T-L1-NO-BITFIELD-PACK", FD->getLocation(),
                "Signed bit-field '" + fname + "' has implementation-defined representation.",
                "Use unsigned fixed-width fields with explicit bit masks.");
    }

    unsigned depth = pointerDepth(FD->getType());
    if (depth > 2) {
        addDiag("T-L1-PTR-DEPTH", FD->getLocation(),
                "Struct field '" + fname + "' has pointer depth " +
                    std::to_string(depth) + " (limit is 2).",
                "Avoid pointer indirection deeper than 2 levels.");
    }
    if (FD->getType().getCanonicalType()->isFunctionPointerType() &&
        !FD->getType().isConstQualified()) {
        addDiag("T-L1-FNPTR-CONST", FD->getLocation(),
                "Function pointer field '" + fname + "' must be const-qualified.",
                "Declare function pointer struct fields as const.");
    }
    return true;
}

bool TartarusASTVisitor::VisitRecordDecl(clang::RecordDecl *RD) {
    if (Cfg_.quarantine || !RD || RD->isImplicit() || !locInSlice(RD->getLocation(), true)) {
        return true;
    }
    if (RD->hasAttr<clang::PackedAttr>() || RD->hasAttr<clang::MaxFieldAlignmentAttr>()) {
        addDiag("T-L1-NO-BITFIELD-PACK", RD->getLocation(),
                "Packed struct/union '" + RD->getNameAsString() + "' is forbidden.",
                "Remove __attribute__((packed)) / #pragma pack and serialize fields explicitly.");
    }
    return true;
}

bool TartarusASTVisitor::VisitTypedefDecl(clang::TypedefDecl *TD) {
    if (Cfg_.quarantine || !TD || TD->isImplicit() || !locInSlice(TD->getLocation(), true)) {
        return true;
    }
    std::string file = getFileForLoc(TD->getLocation());
    if (endsWith(file, ".h")) {
        clang::QualType UT = TD->getUnderlyingType();
        if ((UT->isRecordType() || UT->isEnumeralType()) &&
            !hasDocCommentAbove(TD->getBeginLoc())) {
            addDiag("T-L1-PUBLIC-DOC", TD->getBeginLoc(),
                    "Exported typedef '" + TD->getNameAsString() + "' lacks a /* ... */ contract comment immediately above it.",
                    "Add a C89 /* ... */ comment directly above '" + TD->getNameAsString() + "'.");
        }
    }
    unsigned depth = pointerDepth(TD->getUnderlyingType());
    if (depth > 2) {
        addDiag("T-L1-PTR-DEPTH", TD->getLocation(),
                "Typedef '" + TD->getNameAsString() + "' creates pointer depth " +
                    std::to_string(depth) + " (limit is 2).",
                "Limit pointer typedef nesting to at most 2 levels.");
    }
    return true;
}

bool TartarusASTVisitor::VisitEnumConstantDecl(clang::EnumConstantDecl *ECD) {
    if (Cfg_.quarantine || Cfg_.slice_mode != "greenfield" || Cfg_.slice_name.empty() ||
        !ECD || ECD->isImplicit() || !locInSlice(ECD->getLocation(), true)) {
        return true;
    }
    std::string file = getFileForLoc(ECD->getLocation());
    if (!endsWith(file, ".h")) {
        return true;
    }
    std::string upperPrefix;
    upperPrefix.reserve(Cfg_.slice_name.size() + 1);
    for (char ch : Cfg_.slice_name) {
        upperPrefix.push_back(static_cast<char>(std::toupper(static_cast<unsigned char>(ch))));
    }
    upperPrefix.push_back('_');
    std::string ename = ECD->getNameAsString();
    if (!startsWith(ename, upperPrefix)) {
        addDiag("T-L1-API-PREFIX", ECD->getLocation(),
                "Exported enum constant '" + ename + "' must use the '" + upperPrefix + "' prefix.",
                "Rename '" + ename + "' to '" + upperPrefix + ename + "' to prevent enum collisions.");
    }
    return true;
}

// noteAllocator reports a heap function the storage policy forbids, by its
// library name or the compiler's __builtin_ spelling of it.
void TartarusASTVisitor::noteAllocator(const clang::FunctionDecl *FD, clang::SourceLocation loc) {
    const std::string name = FD->getNameAsString();
    llvm::StringRef library(name);
    library.consume_front("__builtin_");
    const size_t before = Diags_.size();
    bool perhaps = false;
    if (!isMallocFamilyName(library.str())) {
        if (!isLibraryAllocator(library.str()) || !FD->isExternC()) {
            return; // std::getline() is another function
        }
        const Owner owner = ownerOf(FD, Cfg_);
        if (owner == Owner::SLICE) {
            return;
        }
        perhaps = owner == Owner::UNKNOWN;
    }
    if (Cfg_.memory == "no_alloc") {
        addDiag("T-L1-NO-MALLOC", loc,
                "Dynamic allocation '" + name + "' is forbidden in no_alloc mode.",
                "Pass caller-owned bounded buffers instead of heap allocation.");
    } else if (Cfg_.memory == "static" || Cfg_.memory == "paged") {
        // CP 7.1 (Q39): no heap under any storage policy; containers live
        // on caller-supplied or static storage.
        addDiag("T-L1-NO-MALLOC", loc,
                "Dynamic allocation '" + name + "' is forbidden in " + Cfg_.memory + " mode.",
                "Use t_arena or a typed static-capacity container over caller-supplied storage "
                "(compliant-mechanism catalogue mech-static-containers).");
    } else if (Cfg_.memory == "explicit_allocator" && !isTestFile(getFileForLoc(loc), Cfg_)) {
        addDiag("T-L1-NO-MALLOC", loc,
                "Direct libc heap call '" + name + "' is forbidden in explicit_allocator mode.",
                "Route allocations through an injected caller allocator interface.");
    }
    if (perhaps && Diags_.size() > before) {
        CrossTU_.perhaps_system[name].push_back(std::move(Diags_.back()));
        Diags_.pop_back();
    }
}

bool TartarusASTVisitor::VisitDeclRefExpr(clang::DeclRefExpr *DRE) {
    if (Cfg_.quarantine || !DRE || !locInSlice(DRE->getBeginLoc(), false)) {
        return true;
    }
    // CP 8.37: a heap function whose address is taken can be called unseen.
    // VisitCallExpr, which runs first, reports the direct calls.
    if (const auto *FD = llvm::dyn_cast<clang::FunctionDecl>(DRE->getDecl())) {
        if (!DirectCallees_.count(DRE)) {
            const std::string name = FD->getNameAsString();
            noteAllocator(FD, DRE->getBeginLoc());
            const BannedFacility *B = findBannedFacility(name, BannedFacility::FUNCTION); // CP 9.18
            if (B && (!B->tier0_only || normalizeComplianceTier(Cfg_.compliance) == "tier0")) {
                addDiag(B->rule, DRE->getBeginLoc(),
                        "The address of the forbidden libc function '" + name + "' is taken.",
                        bannedFacilityHint(*B));
            }
        }
    }
    std::string file = getFileForLoc(DRE->getBeginLoc());
    if (!isTestFile(file, Cfg_)) {
        return true;
    }
    if (const auto *FD = llvm::dyn_cast<clang::FunctionDecl>(DRE->getDecl())) {
        CrossTU_.test_referenced_funcs.insert(FD->getNameAsString());
    }
    return true;
}

void TartarusASTVisitor::noteBooleanAssertArgument(clang::SourceLocation loc,
                                                    const clang::Expr *arg,
                                                    llvm::StringRef macro) {
    if (!Cfg_.assert_fixes || !loc.isMacroID() ||
        clang::Lexer::getImmediateMacroName(loc, Ctx_.getSourceManager(),
                                            Ctx_.getLangOpts()) != macro ||
        !essentiallyBoolean(Ctx_, arg)) {
        return;
    }
    const auto before = Diags_.size();
    addDiag("T-L1-ASSERT-FORM", loc, "Legacy assertion argument is essentially Boolean.", "");
    if (Diags_.size() != before) {
        Diags_.back().severity = "note";
    }
}

bool TartarusASTVisitor::VisitConditionalOperator(clang::ConditionalOperator *CO) {
    noteBooleanAssertArgument(CO->getQuestionLoc(), CO->getCond(), "assert");
    return true;
}

bool TartarusASTVisitor::VisitCallExpr(clang::CallExpr *CE) {
    if (!CE || !locInSlice(CE->getBeginLoc(), false)) {
        return true;
    }
    const clang::FunctionDecl *Callee = CE->getDirectCallee();
    if (!Callee) {
        return true;
    }
    const clang::Expr *Named = CE->getCallee()->IgnoreParenImpCasts();
    while (const auto *Op = llvm::dyn_cast<clang::UnaryOperator>(Named)) { // (*f)(x), (&f)(x)
        Named = Op->getSubExpr()->IgnoreParenImpCasts();
    }
    if (const auto *Ref = llvm::dyn_cast<clang::DeclRefExpr>(Named)) {
        DirectCallees_.insert(Ref);
    }
    std::string cname = Callee->getNameAsString();
    if (!Cfg_.quarantine && normalizeComplianceTier(Cfg_.compliance) == "tier0" &&
        (cname == "t_assert" || cname == "t_hot_assert")) {
        if (CE->getNumArgs() != 1 || !assertionStatement(Ctx_, CE) ||
            !essentiallyBoolean(Ctx_, CE->getArg(0))) {
            addDiag("T-L1-ASSERT-FORM", CE->getBeginLoc(),
                    "Assertion requires a standalone call with one t_bool argument.",
                    "Use t_assert((condition) != 0) for an integer condition.");
        } else if (cname == "t_hot_assert" && assertionHasEffects(CE->getArg(0))) {
            addDiag("T-L1-ASSERT-FORM", CE->getBeginLoc(),
                    "t_hot_assert condition has side effects.",
                    "Use a side-effect-free condition or move the effects to t_assert.");
        }
    }
    if (!Cfg_.quarantine && isTestFile(getFileForLoc(CE->getBeginLoc()), Cfg_)) {
        CrossTU_.test_referenced_funcs.insert(cname);
    }

    // CP 8.20: the banned-library table (checks_misra25.cpp). A call spelled
    // through a banned macro of the same name is reported by the macro check.
    const bool tier0 = normalizeComplianceTier(Cfg_.compliance) == "tier0";
    const BannedFacility *B = findBannedFacility(cname, BannedFacility::FUNCTION);
    if (B && (!B->tier0_only || tier0)) {
        const bool signalRule = std::string(B->rule) == "T-L1-NO-SIGNAL";
        bool viaBannedMacro = false;
        if (CE->getBeginLoc().isMacroID()) {
            llvm::StringRef macro = clang::Lexer::getImmediateMacroName(
                CE->getBeginLoc(), Ctx_.getSourceManager(), Ctx_.getLangOpts());
            viaBannedMacro = findBannedFacility(macro.str(), BannedFacility::MACRO) != nullptr;
        }
        if (!viaBannedMacro && !(signalRule && Cfg_.quarantine)) {
            addDiag(B->rule, CE->getBeginLoc(),
                    signalRule ? "Signal handler function '" + cname + "' is forbidden."
                               : "Unsafe or nondeterministic libc function '" + cname + "' is forbidden.",
                    bannedFacilityHint(*B));
        }
    }

    if (Cfg_.quarantine) {
        return true;
    }

    if (const BannedFacility *B = findBannedFacility(cname, BannedFacility::CHAR_DATA)) {
        if (!B->tier0_only || tier0) {
            for (unsigned i = 0; i < 2 && i < CE->getNumArgs(); ++i) {
                if (isPlainCharData(CE->getArg(i))) {
                    addDiag(B->rule, CE->getBeginLoc(),
                            "Comparing character data with '" + cname + "' is forbidden" +
                                bannedFacilityGuideline(*B) + ".",
                            bannedFacilityHint(*B));
                    break;
                }
            }
        }
    }

    noteAllocator(Callee, CE->getBeginLoc());

    if (!locInSlice(CE->getBeginLoc(), true)) {
        return true;
    }

    if (cname == "memcmp") {
        for (unsigned i = 0; i < 2 && i < CE->getNumArgs(); ++i) {
            const clang::Expr *Arg = stripAllCasts(CE->getArg(i));
            if (Arg) {
                clang::QualType ArgT = Arg->getType().getCanonicalType();
                if (ArgT->isPointerType() &&
                    ArgT->getPointeeType()->isRecordType()) {
                    addDiag("T-L1-NO-MEMCMP-STRUCT", CE->getArg(i)->getBeginLoc(),
                            "Calling memcmp() on struct/union pointer ignores uninitialized padding bytes.",
                            "Compare struct fields explicitly field-by-field.");
                    break;
                }
            }
        }
    }

    if (isCtypeFuncName(cname) && CE->getNumArgs() >= 1) {
        const clang::Expr *Arg = stripExpr(CE->getArg(0));
        if (Arg) {
            clang::QualType ArgT = Arg->getType().getCanonicalType();
            if (const auto *BT = ArgT->getAs<clang::BuiltinType>()) {
                if (BT->getKind() == clang::BuiltinType::Char_S ||
                    BT->getKind() == clang::BuiltinType::Char_U ||
                    BT->getKind() == clang::BuiltinType::SChar) {
                    addDiag("T-L1-CTYPE-CAST", CE->getArg(0)->getBeginLoc(),
                            "Passing raw 'char' directly to <ctype.h> function '" + cname +
                                "()' triggers undefined behavior for negative char values.",
                            "Cast explicitly to (unsigned char) before calling " + cname + "().");
                }
            } else if (const auto *Cast = llvm::dyn_cast<clang::CStyleCastExpr>(Arg)) {
                clang::QualType SubT = Cast->getSubExpr()->getType().getCanonicalType();
                if (const auto *SBT = SubT->getAs<clang::BuiltinType>()) {
                    if ((SBT->getKind() == clang::BuiltinType::Char_S ||
                         SBT->getKind() == clang::BuiltinType::SChar) &&
                        !ArgT->isUnsignedIntegerType()) {
                        addDiag("T-L1-CTYPE-CAST", CE->getArg(0)->getBeginLoc(),
                                "Casting signed char to non-unsigned type for <ctype.h> function '" + cname + "()' can pass negative values.",
                                "Cast to (unsigned char) instead.");
                    }
                }
            }
        }
    }

    return true;
}

bool TartarusASTVisitor::VisitCStyleCastExpr(clang::CStyleCastExpr *CE) {
    if (Cfg_.quarantine || !CE || !locInSlice(CE->getBeginLoc(), true)) {
        return true;
    }
    clang::QualType Dest = CE->getType().getCanonicalType();
    clang::QualType Src = CE->getSubExpr()->getType().getCanonicalType();
    if (!Dest->isPointerType() || !Src->isPointerType()) {
        return true;
    }
    if (CE->getSubExpr()->isNullPointerConstant(Ctx_, clang::Expr::NPC_ValueDependentIsNull) !=
        clang::Expr::NPCK_NotNull) {
        return true;
    }
    if (Dest->getPointeeType().getUnqualifiedType() == Src->getPointeeType().getUnqualifiedType() &&
        Dest->getPointeeType().isConstQualified()) {
        return true;
    }
    if (!hasNearbySafetyComment(CE->getBeginLoc())) {
        addDiag("T-L1-SAFETY-COMMENT", CE->getBeginLoc(),
                "Explicit pointer cast lacks a nearby /* SAFETY: ... */ invariant comment.",
                "Add a /* SAFETY: ... */ comment on this line or within 2 lines above explaining alignment, bounds, and aliasing.");
    }
    return true;
}

bool TartarusASTVisitor::VisitBinaryOperator(clang::BinaryOperator *BO) {
    if (BO) {
        checkU64Binary(BO);
        checkF64Binary(BO);
    }
    if (Cfg_.quarantine || !BO || !locInSlice(BO->getOperatorLoc(), true)) {
        return true;
    }
    if (BO->getOpcode() == clang::BO_EQ || BO->getOpcode() == clang::BO_NE) {
        if (BO->getLHS()->getType()->isFloatingType() ||
            BO->getRHS()->getType()->isFloatingType()) {
            addDiag("T-L1-FLOAT-EQ", BO->getOperatorLoc(),
                    "Direct == / != comparison on floating-point values is forbidden.",
                    "Compare absolute difference against an explicit epsilon tolerance.");
        }
    }
    if (BO->getOpcode() == clang::BO_Add || BO->getOpcode() == clang::BO_Sub ||
        BO->getOpcode() == clang::BO_AddAssign || BO->getOpcode() == clang::BO_SubAssign) {
        if (BO->getLHS()->getType()->isPointerType() ||
            BO->getRHS()->getType()->isPointerType()) {
            if (!hasNearbySafetyComment(BO->getOperatorLoc())) {
                addDiag("T-L1-SAFETY-COMMENT", BO->getOperatorLoc(),
                        "Raw pointer arithmetic lacks a nearby /* SAFETY: ... */ invariant comment.",
                        "Prefer bounded array indexing buf[idx], or add a /* SAFETY: ... */ comment within 2 lines proving pointer bounds.");
            }
        }
    }
    return true;
}

// ---------------------------------------------------------------------------
// T-L1-U64-OPAQUE (CP 6.6, Q15): outside the slice named t_u64, code may only
// pass, return and assign whole t_u64 values (and take or follow pointers to
// them). Member access, offsetof, non-zero brace initializers, casts that
// change a t_u64 type, operators and sizeof/alignof all depend on the
// representation. Test files and formal harnesses are checked too: the rule
// covers all code outside core/t_u64. Quarantine slices are not exempt.
// ---------------------------------------------------------------------------
bool TartarusASTVisitor::u64RuleApplies(clang::SourceLocation Loc) const {
    return Cfg_.slice_name != "t_u64" && Loc.isValid() && locInSlice(Loc, false);
}

void TartarusASTVisitor::addU64Diag(clang::SourceLocation Loc, const std::string &Msg) {
    addDiag("T-L1-U64-OPAQUE", Loc, Msg, kU64OpaqueHint);
}

void TartarusASTVisitor::checkU64Binary(const clang::BinaryOperator *BO) {
    if (BO->getOpcode() == clang::BO_Assign || BO->getOpcode() == clang::BO_Comma) {
        return;
    }
    if (!isU64Type(BO->getLHS()->getType()) && !isU64Type(BO->getRHS()->getType())) {
        return;
    }
    if (!u64RuleApplies(BO->getOperatorLoc())) {
        return;
    }
    addU64Diag(BO->getOperatorLoc(),
               "Operator '" + BO->getOpcodeStr().str() +
                   "' applied to a t_u64 value outside core/t_u64; t_u64 is opaque.");
}

// ---------------------------------------------------------------------------
// T-L1-F64-OP (CP 6.10b, D10): in a Tier 0 (portable) slice, a binary *, /,
// *= or /= with a double operand is refused: on x87 lanes a bare product or
// quotient can round twice when the result is subnormal, so it differs from
// binary64 by a bit. t_f64_mul and t_f64_div are correctly rounded on every
// lane. A slice's test files are checked too (their emitted doubles are
// diff-exec events). The slice named t_f64 is exempt as a whole, its tests
// and formal harnesses included: it holds the bare-operator targets and
// harnesses that compare against the operator.
// ---------------------------------------------------------------------------
void TartarusASTVisitor::checkF64Binary(const clang::BinaryOperator *BO) {
    const clang::BinaryOperatorKind Op = BO->getOpcode();
    if (Op != clang::BO_Mul && Op != clang::BO_Div && Op != clang::BO_MulAssign &&
        Op != clang::BO_DivAssign) {
        return;
    }
    if (Cfg_.quarantine || Cfg_.slice_name == "t_f64" ||
        normalizeComplianceTier(Cfg_.compliance) != "tier0" ||
        !locInSlice(BO->getOperatorLoc(), false)) {
        return;
    }
    const bool lhsDouble = BO->getLHS()->getType().getCanonicalType()->isSpecificBuiltinType(
        clang::BuiltinType::Double);
    const bool rhsDouble = BO->getRHS()->getType().getCanonicalType()->isSpecificBuiltinType(
        clang::BuiltinType::Double);
    if (!lhsDouble && !rhsDouble) {
        return;
    }
    const bool isDiv = (Op == clang::BO_Div || Op == clang::BO_DivAssign);
    addDiag("T-L1-F64-OP", BO->getOperatorLoc(),
            "Operator '" + BO->getOpcodeStr().str() +
                "' on a double in a Tier 0 slice; on x87 lanes it can round twice (D10).",
            std::string("Call ") + (isDiv ? "t_f64_div(a, b)" : "t_f64_mul(a, b)") +
                " from core/t_f64 (t_f64.h; add \"../t_f64\" or its path to deps); for " +
                BO->getOpcodeStr().str() + " write x = " + (isDiv ? "t_f64_div" : "t_f64_mul") +
                "(x, y) instead.");
}

bool TartarusASTVisitor::VisitMemberExpr(clang::MemberExpr *ME) {
    if (!ME) {
        return true;
    }
    clang::QualType Base = ME->getBase()->getType();
    if (ME->isArrow() && Base->isPointerType()) {
        Base = Base->getPointeeType();
    }
    if (!isU64Type(Base) || !u64RuleApplies(ME->getMemberLoc())) {
        return true;
    }
    addU64Diag(ME->getMemberLoc(),
               "Member '" + ME->getMemberDecl()->getNameAsString() +
                   "' of t_u64 accessed outside core/t_u64; its fields are private.");
    return true;
}

bool TartarusASTVisitor::VisitOffsetOfExpr(clang::OffsetOfExpr *OE) {
    if (!OE || !OE->getTypeSourceInfo() || !isU64Type(OE->getTypeSourceInfo()->getType()) ||
        !u64RuleApplies(OE->getBeginLoc())) {
        return true;
    }
    addU64Diag(OE->getBeginLoc(), "offsetof on t_u64 outside core/t_u64; its fields are private.");
    return true;
}

bool TartarusASTVisitor::VisitInitListExpr(clang::InitListExpr *IL) {
    if (!IL || !IL->isSyntacticForm() || !isU64Type(IL->getType())) {
        return true;
    }
    bool allZero = true;
    for (unsigned i = 0U; i < IL->getNumInits(); ++i) {
        const clang::Expr *Init = IL->getInit(i);
        clang::Expr::EvalResult Eval;
        if (!Init || llvm::isa<clang::DesignatedInitExpr>(Init) ||
            Init->isValueDependent() || !Init->EvaluateAsInt(Eval, Ctx_) ||
            !Eval.Val.isInt() || !Eval.Val.getInt().isZero()) {
            allZero = false;
            break;
        }
    }
    if (allZero || !u64RuleApplies(IL->getLBraceLoc())) {
        return true;
    }
    addU64Diag(IL->getLBraceLoc(),
               "Brace initializer sets t_u64 fields outside core/t_u64; only {0} is layout-free.");
    return true;
}

bool TartarusASTVisitor::VisitExplicitCastExpr(clang::ExplicitCastExpr *CE) {
    if (!CE) {
        return true;
    }
    clang::QualType Dest = CE->getType();
    clang::QualType Src = CE->getSubExpr()->getType();
    if (Dest->isVoidType()) {
        return true;
    }
    // A null pointer constant carries no representation: (t_u64 *)0 is allowed.
    if (Dest->isPointerType() &&
        CE->getSubExpr()->isNullPointerConstant(Ctx_, clang::Expr::NPC_ValueDependentIsNull) !=
            clang::Expr::NPCK_NotNull) {
        return true;
    }
    const bool destU64 = involvesU64(Dest);
    const bool srcU64 = involvesU64(Src);
    if (!destU64 && !srcU64) {
        return true;
    }
    if (destU64 && srcU64) {
        clang::QualType D = Dest.getCanonicalType();
        clang::QualType S = Src.getCanonicalType();
        if (D->isPointerType() && S->isPointerType()) {
            D = D->getPointeeType();
            S = S->getPointeeType();
        }
        if (D.getUnqualifiedType() == S.getUnqualifiedType()) {
            return true;  // qualifier-only cast of the same handle type
        }
    }
    if (!u64RuleApplies(CE->getBeginLoc())) {
        return true;
    }
    addU64Diag(CE->getBeginLoc(),
               std::string("Cast ") + (destU64 ? "to" : "from") +
                   " a t_u64 type outside core/t_u64 depends on its representation.");
    return true;
}

bool TartarusASTVisitor::VisitUnaryOperator(clang::UnaryOperator *UO) {
    if (!UO || UO->getOpcode() == clang::UO_AddrOf || UO->getOpcode() == clang::UO_Deref ||
        !isU64Type(UO->getSubExpr()->getType()) || !u64RuleApplies(UO->getOperatorLoc())) {
        return true;
    }
    addU64Diag(UO->getOperatorLoc(),
               "Operator '" + std::string(clang::UnaryOperator::getOpcodeStr(UO->getOpcode())) +
                   "' applied to a t_u64 value outside core/t_u64; t_u64 is opaque.");
    return true;
}

// In C, clang rejects arithmetic, comparison and logical operators on a
// struct (and a struct used as a condition) and keeps the operands in a
// RecoveryExpr; report it here so the
// agent gets the API hint instead of only "invalid operands". Calls are left
// to the compiler (a callee operand is a function).
bool TartarusASTVisitor::VisitRecoveryExpr(clang::RecoveryExpr *RE) {
    if (!RE) {
        return true;
    }
    bool hasU64 = false;
    for (const clang::Expr *Sub : RE->subExpressions()) {
        if (!Sub) {
            continue;
        }
        const clang::Expr *E = stripExpr(Sub);
        if (E->getType()->isFunctionType() || E->getType()->isFunctionPointerType() ||
            llvm::isa<clang::OverloadExpr>(E) || llvm::isa<clang::CallExpr>(E)) {
            return true;
        }
        if (const auto *DRE = llvm::dyn_cast<clang::DeclRefExpr>(E)) {
            if (llvm::isa<clang::FunctionDecl>(DRE->getDecl())) {
                return true;
            }
        }
        hasU64 = hasU64 || isU64Type(E->getType());
    }
    if (!hasU64 || !u64RuleApplies(RE->getBeginLoc())) {
        return true;
    }
    addU64Diag(RE->getBeginLoc(),
               "t_u64 value used as an operand or scalar (operator, comparison or condition) "
               "outside core/t_u64; t_u64 is opaque.");
    return true;
}

bool TartarusASTVisitor::VisitCXXOperatorCallExpr(clang::CXXOperatorCallExpr *OC) {
    if (!OC || OC->getOperator() == clang::OO_Equal || OC->getOperator() == clang::OO_Comma ||
        OC->getOperator() == clang::OO_Amp) {
        return true;
    }
    bool hasU64 = false;
    for (unsigned i = 0U; i < OC->getNumArgs(); ++i) {
        hasU64 = hasU64 || isU64Type(OC->getArg(i)->getType());
    }
    if (!hasU64 || !u64RuleApplies(OC->getOperatorLoc())) {
        return true;
    }
    addU64Diag(OC->getOperatorLoc(),
               std::string("Operator '") + clang::getOperatorSpelling(OC->getOperator()) +
                   "' applied to a t_u64 value outside core/t_u64; t_u64 is opaque.");
    return true;
}

bool TartarusASTVisitor::VisitUnaryExprOrTypeTraitExpr(clang::UnaryExprOrTypeTraitExpr *E) {
    if (!E) {
        return true;
    }
    const clang::UnaryExprOrTypeTrait K = E->getKind();
    if (K != clang::UETT_SizeOf && K != clang::UETT_AlignOf && K != clang::UETT_PreferredAlignOf) {
        return true;
    }
    if (!isU64Type(stripArrays(E->getTypeOfArgument())) || !u64RuleApplies(E->getBeginLoc())) {
        return true;
    }
    addU64Diag(E->getBeginLoc(),
               std::string(K == clang::UETT_SizeOf ? "sizeof" : "alignof") +
                   " of t_u64 outside core/t_u64 depends on its representation.");
    return true;
}

void TartarusASTVisitor::checkLoopBounds(const clang::Stmt *LoopStmt,
                                         const clang::Expr *Cond,
                                         const clang::Stmt *Inc,
                                         const clang::Stmt *Body) {
    if (Cfg_.quarantine || !locInSlice(LoopStmt->getBeginLoc(), true)) {
        return;
    }
    if (!Cond) {
        addDiag("T-L1-BOUNDED-LOOP", LoopStmt->getBeginLoc(),
                "Unbounded loop with empty condition is forbidden.",
                "Specify an explicit upper bound and statically progressing termination condition.");
        return;
    }

    clang::Expr::EvalResult Eval;
    if (Cond->EvaluateAsInt(Eval, Ctx_)) {
        if (Eval.Val.getInt().getBoolValue()) {
            addDiag("T-L1-BOUNDED-LOOP", LoopStmt->getBeginLoc(),
                    "Infinite constant-true loop condition is forbidden.",
                    "Replace with a statically bounded loop counter or remaining-capacity check.");
        }
        return;
    }

    std::set<const clang::VarDecl *> CondVars;
    std::set<std::string> CondFields;
    collectExprVars(Cond, CondVars, CondFields);

    std::set<const clang::VarDecl *> ModVars;
    std::set<std::string> ModFields;
    collectModifiedVars(Inc, ModVars, ModFields);
    collectModifiedVars(Body, ModVars, ModFields);

    bool progresses = false;
    for (const clang::VarDecl *V : CondVars) {
        if (ModVars.count(V) > 0) {
            progresses = true;
            break;
        }
    }
    if (!progresses) {
        for (const std::string &F : CondFields) {
            if (ModFields.count(F) > 0) {
                progresses = true;
                break;
            }
        }
    }
    if (!progresses && (!CondVars.empty() || !CondFields.empty())) {
        addDiag("T-L1-BOUNDED-LOOP", LoopStmt->getBeginLoc(),
                "Loop condition variables do not appear to make progress inside the loop.",
                "Ensure at least one loop-bound variable/field tested in the condition is modified per iteration.");
    }
}

bool TartarusASTVisitor::VisitForStmt(clang::ForStmt *FS) {
    if (FS) {
        checkLoopBounds(FS, FS->getCond(), FS->getInc(), FS->getBody());
    }
    return true;
}

bool TartarusASTVisitor::VisitWhileStmt(clang::WhileStmt *WS) {
    if (WS) {
        checkLoopBounds(WS, WS->getCond(), nullptr, WS->getBody());
    }
    return true;
}

bool TartarusASTVisitor::VisitDoStmt(clang::DoStmt *DS) {
    if (DS) {
        checkLoopBounds(DS, DS->getCond(), nullptr, DS->getBody());
    }
    return true;
}

void TartarusASTVisitor::checkExprForUnlockedShared(const clang::FunctionDecl *FD,
                                                    const clang::Stmt *S,
                                                    const HeldLocksList &HeldLocks) {
    (void)FD;
    if (Building_ || !S || !HeldLocks.empty()) {
        return;
    }
    if (const auto *CE = llvm::dyn_cast<clang::CallExpr>(S)) {
        if (const clang::FunctionDecl *Callee = CE->getDirectCallee()) {
            std::string cn = Callee->getNameAsString();
            if (cn == "t_mutex_init" || cn == "t_mutex_destroy" ||
                cn == "t_mutex_lock" || cn == "t_mutex_unlock" ||
                (threadsRulesActive(Ctx_, Cfg_) && isC11SyncApiCallName(cn))) {
                return;
            }
            // A new thread is given the address of a record with its lock inside.
            if (cn == "thrd_create" && threadsRulesActive(Ctx_, Cfg_)) {
                for (const clang::Expr *arg : CE->arguments()) {
                    const auto *ref = llvm::dyn_cast<clang::UnaryOperator>(arg->IgnoreParenCasts());
                    const bool whole = ref && ref->getOpcode() == clang::UO_AddrOf &&
                                       llvm::isa<clang::DeclRefExpr>(ref->getSubExpr()->IgnoreParens()) &&
                                       holdsC11SyncObject(ref->getSubExpr()->getType());
                    if (!whole) checkExprForUnlockedShared(FD, arg, HeldLocks);
                }
                return;
            }
            // An ordered operation on an atomic word is its own protection; its
            // other arguments, and the index of the word, are read as usual.
            if (isOrderedTAtomicCall(Callee, Ctx_.getSourceManager(), Cfg_)) {
                const llvm::ArrayRef<const clang::Expr *> args(CE->getArgs(), CE->getNumArgs());
                checkOrderedOperation(FD, args, args.empty() ? nullptr : atomicWordArgument(args[0]),
                                      llvm::StringRef(cn).contains("_cas_"));
                return;
            }
        }
    }
    if (const auto *AE = llvm::dyn_cast<clang::AtomicExpr>(S)) {
        const clang::Expr *object = orderedC11Object(AE, Ctx_);
        const clang::Expr *target = object ? atomicWordArgument(object) : nullptr;
        if (target && !isRecordNamed(target->getType(), "t_atomic_u32_s")) {
            llvm::SmallVector<const clang::Expr *, 6> args;
            for (const clang::Stmt *child : AE->children()) {
                if (const auto *arg = llvm::dyn_cast_or_null<clang::Expr>(child)) {
                    args.push_back(arg);
                }
            }
            checkOrderedOperation(FD, args, target, AE->isCmpXChg());
            return;
        }
    }
    // A lock or a thread that is a member of a shared record is none of its data.
    if (const auto *ME = llvm::dyn_cast<clang::MemberExpr>(S)) {
        if (threadsRulesActive(Ctx_, Cfg_) && isC11ThreadOrSyncType(ME->getType())) {
            return;
        }
    }
    if (const auto *DRE = llvm::dyn_cast<clang::DeclRefExpr>(S)) {
        if (const auto *VD = llvm::dyn_cast<clang::VarDecl>(DRE->getDecl())) {
            const clang::VarDecl *CanonVD = VD->getCanonicalDecl();
            if (SharedVars_.count(CanonVD) > 0) {
                addDiag("T-L1-CONCURRENT-LOCK", DRE->getBeginLoc(),
                        "Shared state '" + VD->getNameAsString() +
                            "' accessed without holding a t_mutex_lock().",
                        "Acquire the protecting mutex via t_mutex_lock() before reading or writing shared state.");
                return;
            }
        }
    }
    for (const clang::Stmt *Child : S->children()) {
        checkExprForUnlockedShared(FD, Child, HeldLocks);
    }
}

// The arguments of an ordered atomic operation on Target, which needs no lock.
void TartarusASTVisitor::checkOrderedOperation(const clang::FunctionDecl *FD,
                                               llvm::ArrayRef<const clang::Expr *> Args,
                                               const clang::Expr *Target, bool Exchange) {
    const HeldLocksList none;
    for (const clang::Expr *arg : Args) {
        const clang::Expr *word = atomicWordArgument(arg);
        if (!word || word != Target) { // the address of another word is a value
            if (Target && !Exchange && readsAtomicWord(arg, Target)) {
                addDiag("T-L1-CONCURRENT-LOCK", arg->getBeginLoc(),
                        "Shared state is read and written back in two steps, so a "
                        "change that another thread makes in between is lost.",
                        isRecordNamed(Target->getType(), "t_atomic_u32_s")
                            ? "Use one t_atomic_u32_fetch_* operation, a loop over "
                              "t_atomic_u32_cas_acqrel, or a lock."
                            : "Use one atomic_fetch_* operation, a loop over "
                              "atomic_compare_exchange_strong, or a lock.");
            }
            checkExprForUnlockedShared(FD, arg, none);
        } else if (const auto *ase = llvm::dyn_cast<clang::ArraySubscriptExpr>(word)) {
            checkExprForUnlockedShared(FD, ase->getIdx(), none);
        }
    }
}

void TartarusASTVisitor::walkLockStmt(const clang::FunctionDecl *FD,
                                      const clang::Stmt *S,
                                      HeldLocksList &HeldLocks,
                                      bool &AlwaysReturns) {
    if (!S) {
        AlwaysReturns = false;
        return;
    }

    if (const auto *CS = llvm::dyn_cast<clang::CompoundStmt>(S)) {
        AlwaysReturns = false;
        for (const clang::Stmt *Sub : CS->body()) {
            bool subRet = false;
            walkLockStmt(FD, Sub, HeldLocks, subRet);
            if (subRet) {
                AlwaysReturns = true;
                break;
            }
        }
        return;
    }

    if (const auto *RS = llvm::dyn_cast<clang::ReturnStmt>(S)) {
        checkExprForUnlockedShared(FD, RS->getRetValue(), HeldLocks);
        applyLockCalls(FD, RS->getRetValue(), HeldLocks);
        if (Building_) {
            Building_->exitWith(HeldLocks);
        } else if (!HeldLocks.empty()) {
            addDiag("T-L1-CONCURRENT-LOCK", RS->getBeginLoc(),
                    "Function '" + FD->getNameAsString() +
                        "' returns while mutex '" + HeldLocks.back().label + "' is still locked.",
                    "Call t_mutex_unlock() on every exit path before returning." + HeldLocks.back().detail());
        }
        AlwaysReturns = true;
        return;
    }

    if (const auto *IS = llvm::dyn_cast<clang::IfStmt>(S)) {
        checkExprForUnlockedShared(FD, IS->getCond(), HeldLocks);
        bool successOnTrue = false;
        auto *acquisition = threadsRulesActive(Ctx_, Cfg_)
            ? checkedAcquisition(IS->getCond(), Ctx_, successOnTrue) : nullptr;
        HeldLocksList before = HeldLocks;
        applyLockCalls(FD, IS->getCond(), HeldLocks);
        HeldLocksList thenLocks = HeldLocks;
        HeldLocksList elseLocks = HeldLocks;
        // A timed/try acquisition can protect the success branch only.
        // Keep duplicate entries for a recursive mutex. The C11 visitor
        // diagnoses non-recursive re-entry from the initialization flags.
        if (acquisition) {
            if (acquisition->getDirectCallee()->getName() == "mtx_lock") {
                (successOnTrue ? elseLocks : thenLocks) = before;
            } else {
                auto id = mutexId(acquisition->getArg(0), Ctx_);
                auto &success = successOnTrue ? thenLocks : elseLocks;
                if (id.root && !id.opaque) {
                    if (Building_) Building_->acquires.emplace(id, FD->getNameAsString());
                    for (const auto &prior : HeldLocks) {
                        if (prior == id) continue;
                        if (Building_) {
                            Building_->edges[prior].insert(id);
                        } else {
                            LockOrderEdges_[prior].insert(id);
                            LockEdgeAt_.try_emplace({prior, id}, acquisition->getBeginLoc());
                            recordLockOrderEdge(prior, id, FD, acquisition->getBeginLoc());
                        }
                    }
                    success.push_back(id);
                }
            }
        }
        bool thenRet = false;
        bool elseRet = false;
        walkLockStmt(FD, IS->getThen(), thenLocks, thenRet);
        if (IS->getElse()) {
            walkLockStmt(FD, IS->getElse(), elseLocks, elseRet);
        }
        if (thenRet && !elseRet) {
            HeldLocks = elseLocks;
            AlwaysReturns = false;
        } else if (!thenRet && elseRet) {
            HeldLocks = thenLocks;
            AlwaysReturns = false;
        } else if (thenRet && elseRet) {
            AlwaysReturns = true;
        } else {
            if (!Building_ && thenLocks != elseLocks) {
                addDiag("T-L1-CONCURRENT-LOCK", IS->getBeginLoc(),
                        "Imbalanced mutex lock state across if/else branches in '" +
                            FD->getNameAsString() + "'.",
                        "Ensure both branches leave the same locks held.");
            }
            if (Building_) {
                // A conditional acquisition cannot protect the caller.
                auto missing = [&](const MutexId &id) {
                    return std::find(elseLocks.begin(), elseLocks.end(), id) == elseLocks.end();
                };
                thenLocks.erase(std::remove_if(thenLocks.begin(), thenLocks.end(), missing),
                                thenLocks.end());
            }
            HeldLocks = thenLocks;
            AlwaysReturns = false;
        }
        return;
    }

    // Walk nested statements/expressions for mutex calls and shared variable accesses
    if (llvm::isa<clang::ForStmt>(S) || llvm::isa<clang::WhileStmt>(S) ||
        llvm::isa<clang::DoStmt>(S)) {
        bool loopRet = false;
        const clang::Stmt *body = nullptr;
        if (const auto *FS = llvm::dyn_cast<clang::ForStmt>(S)) {
            checkExprForUnlockedShared(FD, FS->getInit(), HeldLocks);
            applyLockCalls(FD, FS->getInit(), HeldLocks);
            checkExprForUnlockedShared(FD, FS->getCond(), HeldLocks);
            applyLockCalls(FD, FS->getCond(), HeldLocks);
            checkExprForUnlockedShared(FD, FS->getInc(), HeldLocks);
            applyLockCalls(FD, FS->getInc(), HeldLocks);
            body = FS->getBody();
        } else if (const auto *WS = llvm::dyn_cast<clang::WhileStmt>(S)) {
            checkExprForUnlockedShared(FD, WS->getCond(), HeldLocks);
            applyLockCalls(FD, WS->getCond(), HeldLocks);
            body = WS->getBody();
        } else if (const auto *DS = llvm::dyn_cast<clang::DoStmt>(S)) {
            body = DS->getBody();
            checkExprForUnlockedShared(FD, DS->getCond(), HeldLocks);
            applyLockCalls(FD, DS->getCond(), HeldLocks);
        }
        if (body) {
            HeldLocksList loopLocks = HeldLocks;
            walkLockStmt(FD, body, loopLocks, loopRet);
            if (!Building_ && !loopRet && loopLocks != HeldLocks) {
                addDiag("T-L1-CONCURRENT-LOCK", S->getBeginLoc(),
                        "Loop body alters mutex lock state without restoring it at loop end.",
                        "Lock and unlock consistently around or within each iteration.");
            }
        }
        AlwaysReturns = false;
        return;
    }

    checkExprForUnlockedShared(FD, S, HeldLocks);
    applyLockCalls(FD, S, HeldLocks);
    AlwaysReturns = false;
}

void TartarusASTVisitor::checkLockDiscipline(const clang::FunctionDecl *FD) {
    if (!FD || !FD->hasBody()) {
        return;
    }
    HeldLocksList heldLocks;
    bool alwaysReturns = false;
    walkLockStmt(FD, FD->getBody(), heldLocks, alwaysReturns);
    if (Building_ && !alwaysReturns) {
        Building_->exitWith(heldLocks);
    } else if (!alwaysReturns && !heldLocks.empty()) {
        addDiag("T-L1-CONCURRENT-LOCK", FD->getBody()->getEndLoc(),
                "Function '" + FD->getNameAsString() +
                    "' finishes while mutex '" + heldLocks.back().label + "' remains locked.",
                "Ensure every lock acquired in a function is unlocked before exiting." + heldLocks.back().detail());
    }
}

void TartarusASTVisitor::finalizeTranslationUnit() {
    // Run concurrent lock discipline after all file-scope and static-local SharedVars_ are collected.
    if (Cfg_.mode == "concurrent") {
        buildSummaries();
        for (const clang::FunctionDecl *fn : SliceFuncs_) {
            checkLockDiscipline(fn);
        }
    } else if (threadsRulesActive(Ctx_, Cfg_)) {
        buildSummaries();
    }

    // 1. Tarjan / DFS cycle detection for T-L1-NO-RECURSION. Q22 (CP 7.7): it
    // runs for every tier and for foreign_quarantine shells (the call graph is
    // collected before the quarantine early return); only adopted C, which
    // never reaches tartarus-lint, is exempt. The hint matches
    // diag.RecursionHint (internal/diag/rules.go); the message is a
    // fingerprint input and must not change.
    std::map<const clang::FunctionDecl *, int> indexMap;
    std::map<const clang::FunctionDecl *, int> lowLink;
    std::set<const clang::FunctionDecl *> onStack;
    std::vector<const clang::FunctionDecl *> stack;
    int nextIndex = 0;

    std::function<void(const clang::FunctionDecl *)> strongconnect =
        [&](const clang::FunctionDecl *v) {
            indexMap[v] = nextIndex;
            lowLink[v] = nextIndex;
            ++nextIndex;
            stack.push_back(v);
            onStack.insert(v);

            auto it = CallGraph_.find(v);
            if (it != CallGraph_.end()) {
                for (const clang::FunctionDecl *w : it->second) {
                    if (indexMap.find(w) == indexMap.end()) {
                        strongconnect(w);
                        lowLink[v] = std::min(lowLink[v], lowLink[w]);
                    } else if (onStack.count(w) > 0) {
                        lowLink[v] = std::min(lowLink[v], indexMap[w]);
                    }
                }
            }

            if (lowLink[v] == indexMap[v]) {
                std::vector<const clang::FunctionDecl *> scc;
                while (true) {
                    const clang::FunctionDecl *w = stack.back();
                    stack.pop_back();
                    onStack.erase(w);
                    scc.push_back(w);
                    if (w == v) {
                        break;
                    }
                }
                bool hasCycle = scc.size() > 1;
                if (!hasCycle && scc.size() == 1) {
                    auto edgeIt = CallGraph_.find(v);
                    if (edgeIt != CallGraph_.end() && edgeIt->second.count(v) > 0) {
                        hasCycle = true;
                    }
                }
                if (hasCycle) {
                    for (const clang::FunctionDecl *fn : scc) {
                        if (locInSlice(fn->getLocation(), true)) {
                            addDiag("T-L1-NO-RECURSION", fn->getLocation(),
                                    "Recursion detected involving function '" +
                                        fn->getNameAsString() + "'.",
                                    "Replace the recursion with an explicit worklist on t_vec (core/t_vec): "
                                    "put the locals of one call in a frame struct, generate a vec instance "
                                    "for it (tartarus gen container --kind vec --type <frame_t> "
                                    "--type-header <file.h>), then loop while the worklist is not empty: "
                                    "pop a frame, and to descend push that frame back with its next step "
                                    "before pushing the child (see the worklist comment in the generated "
                                    "t_vec.h). A full worklist returns FULL instead of overflowing the stack.");
                        }
                    }
                }
            }
        };

    for (const clang::FunctionDecl *fn : SliceFuncs_) {
        if (indexMap.find(fn) == indexMap.end()) {
            strongconnect(fn);
        }
    }

    // 2. Lock-order cycle detection for T-L1-CONCURRENT-LOCK
    if (Cfg_.mode == "concurrent" && !LockOrderEdges_.empty()) {
        // Of the acquisitions that close a cycle, the last one in the file is
        // reported: it is the one that breaks the order set before it.
        const clang::SourceManager &SM = Ctx_.getSourceManager();
        std::set<MutexId> seen;
        std::function<bool(const MutexId &, const MutexId &)> reaches =
            [&](const MutexId &from, const MutexId &to) -> bool {
                if (from == to) {
                    return true;
                }
                auto it = LockOrderEdges_.find(from);
                return it != LockOrderEdges_.end() && seen.insert(from).second &&
                       std::any_of(it->second.begin(), it->second.end(),
                                   [&](const MutexId &next) { return reaches(next, to); });
            };
        clang::SourceLocation at;
        const MutexId *taken = nullptr;
        for (const auto &[held, targets] : LockOrderEdges_) {
            for (const MutexId &next : targets) {
                seen.clear();
                if (!reaches(next, held)) {
                    continue;
                }
                const clang::SourceLocation loc = LockEdgeAt_[{held, next}];
                if (!taken || SM.isBeforeInTranslationUnit(at, loc)) {
                    at = loc;
                    taken = &next;
                }
            }
        }
        if (taken) {
            addDiag("T-L1-CONCURRENT-LOCK", at,
                    "Inconsistent multi-lock acquisition order detected (lock order inversion around '" +
                        taken->label + "').",
                    "Establish a strict global rank order for acquiring multiple mutexes.");
        }
    }

    if (Cfg_.mode == "concurrent" && !Cfg_.outdir.empty()) {
        writeLockOrderJSON();
    }
}

} // namespace tartarus

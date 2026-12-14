#include "checks_misra25.h"

#include "clang/AST/ExprCXX.h"
#include "clang/AST/ParentMapContext.h"
#include "clang/Basic/SourceManager.h"
#include "clang/Lex/Lexer.h"
#include "clang/Lex/MacroInfo.h"

#include <cstring>
#include <iterator>
#include <map>
#include <set>

namespace tartarus {

std::string normalizeComplianceTier(const std::string &compliance) {
    if (compliance.empty() || compliance == "portable" || compliance == "tier0") {
        return "tier0";
    }
    if (compliance == "tier1" || compliance == "c89_lp64") {
        return "tier1";
    }
    if (compliance == "tier2" || compliance == "c99_strict" ||
        compliance == "c11_strict" || compliance == "c17_strict" ||
        compliance == "c23_strict") {
        return "tier2";
    }
    if (compliance == "tier3" || compliance == "gnu99_linux" ||
        compliance == "gnu11_linux" || compliance == "gnu17_linux" ||
        compliance == "gnu11_kernel") {
        return "tier3";
    }
    if (compliance == "cxx17_strict" || compliance == "cxx20_strict" ||
        compliance == "cxx23_strict" || compliance == "gnuxx17_linux" ||
        compliance == "gnuxx20_linux" || compliance == "gnuxx23_linux") {
        return "cxx";
    }
    return "other";
}

bool isBareTierFlag(const std::string &compliance) {
    return compliance == "tier0" || compliance == "tier1" ||
           compliance == "tier2" || compliance == "tier3";
}

std::string detectDialect(const clang::LangOptions &langOpts) {
    if (langOpts.CPlusPlus) {
        if (langOpts.CPlusPlus23) {
            return "cxx23";
        }
        if (langOpts.CPlusPlus20) {
            return "cxx20";
        }
        return "cxx17";
    }
    if (langOpts.C23) {
        return "c23";
    }
    if (langOpts.C17) {
        return "c17";
    }
    if (langOpts.C11) {
        return "c11";
    }
    if (langOpts.C99) {
        return "c99";
    }
    return "c89";
}

static bool dialectInList(const char *const dialects[Misra25Rule::kMaxDialects],
                          const std::string &dialect) {
    for (size_t i = 0; i < Misra25Rule::kMaxDialects && dialects[i] != nullptr; ++i) {
        if (dialect == dialects[i]) {
            return true;
        }
    }
    return false;
}

bool ruleApplies(const Misra25Rule &rule,
                 const std::string &complianceTier,
                 const std::string &dialect) {
    if (rule.scope == Misra25Rule::SCOPE_TIER0 && complianceTier != "tier0") {
        return false;
    }
    // Enforce the C23 QC / C++ boundary in code, independent of per-rule arrays:
    // MISRA C:2025 stops at C17 and never applies to C23 or C++.
    if (rule.claim == Misra25Rule::CLAIM_MISRA &&
        (dialect == "c23" || dialect.rfind("cxx", 0) == 0)) {
        return false;
    }
    return dialectInList(rule.dialects, dialect);
}

bool Misra25Ctx::locInSlice(clang::SourceLocation loc, bool skipTestFiles) const {
    const clang::SourceManager &SM = ast.getSourceManager();
    clang::SourceLocation expLoc = SM.getExpansionLoc(loc);
    if (expLoc.isInvalid()) {
        return false;
    }
    std::string file = SM.getFilename(expLoc).str();
    if (!isPathInSlice(file, cfg)) {
        return false;
    }
    if (skipTestFiles && isTestFile(file, cfg)) {
        return false;
    }
    return true;
}

bool Misra25Ctx::makeLintFix(clang::CharSourceRange range,
                             const std::string &replacement,
                             const std::string &applicability,
                             const std::string &id,
                             LintFix &out) const {
    if (range.isInvalid()) {
        return false;
    }
    const clang::SourceManager &SM = ast.getSourceManager();
    clang::SourceLocation beginLoc = SM.getExpansionLoc(range.getBegin());
    clang::SourceLocation endLoc = SM.getExpansionLoc(range.getEnd());
    if (beginLoc.isInvalid() || endLoc.isInvalid()) {
        return false;
    }
    if (SM.getFileID(beginLoc) != SM.getFileID(endLoc)) {
        return false;
    }
    // Token ranges point at the start of the last token; convert to exclusive
    // end-of-token. Character ranges (including FixItHint::CreateInsertion,
    // which uses a zero-width char range begin==end) keep their exact endLoc.
    if (range.isTokenRange()) {
        clang::SourceLocation after =
            clang::Lexer::getLocForEndOfToken(endLoc, 0, SM, ast.getLangOpts());
        if (after.isValid() && SM.getFileID(after) == SM.getFileID(beginLoc)) {
            endLoc = after;
        }
    }
    clang::PresumedLoc plBegin = SM.getPresumedLoc(beginLoc);
    clang::PresumedLoc plEnd = SM.getPresumedLoc(endLoc);
    if (plBegin.isInvalid() || plEnd.isInvalid()) {
        return false;
    }
    if (plBegin.getLine() == 0 || plBegin.getColumn() == 0 ||
        plEnd.getLine() < plBegin.getLine() ||
        (plEnd.getLine() == plBegin.getLine() && plEnd.getColumn() < plBegin.getColumn())) {
        return false;
    }
    std::string file = plBegin.getFilename();
    if (!isPathInSlice(file, cfg)) {
        return false;
    }
    out.id = id;
    out.file = makeRelativeFile(file, cfg);
    out.startLine = plBegin.getLine();
    out.startCol = plBegin.getColumn();
    out.endLine = plEnd.getLine();
    out.endCol = plEnd.getColumn();
    out.replacement = replacement;
    out.applicability = applicability.empty() ? "suggested" : applicability;
    return true;
}

bool Misra25Ctx::makeFixFromHint(const clang::FixItHint &hint,
                                 const std::string &applicability,
                                 const std::string &id,
                                 LintFix &out) const {
    if (hint.isNull()) {
        return false;
    }
    if (hint.RemoveRange.isValid()) {
        return makeLintFix(hint.RemoveRange, hint.CodeToInsert, applicability, id, out);
    }
    if (hint.InsertFromRange.isValid()) {
        return makeLintFix(hint.InsertFromRange, hint.CodeToInsert, applicability, id, out);
    }
    return false;
}

void Misra25Ctx::addM25Diag(const std::string &ruleId,
                            clang::SourceLocation loc,
                            const std::string &msg,
                            const std::string &hint,
                            const std::vector<LintFix> &fixes) {
    const clang::SourceManager &SM = ast.getSourceManager();
    clang::SourceLocation expLoc = SM.getExpansionLoc(loc);
    clang::PresumedLoc PL = SM.getPresumedLoc(expLoc);
    if (PL.isInvalid()) {
        return;
    }
    std::string file = PL.getFilename();
    if (!isPathInSlice(file, cfg)) {
        return;
    }
    LintDiagnostic d;
    d.rule_id = ruleId;
    d.severity = "error";
    d.file = makeRelativeFile(file, cfg);
    d.line = PL.getLine();
    d.column = PL.getColumn();
    d.message = msg;
    d.hint = hint;
    d.fixes = fixes;
    diags.push_back(d);
}

// Collect discarded expression-statement calls for Rule 17.7 / Dir 4.7.
// Stops on any explicit cast to void (e.g. (void)fn()) and handles comma and
// conditional expressions recursively without double-collecting comma LHS
// (which VisitStmt collects once per comma operator).
void Misra25Visitor::collectDiscarded(const clang::Stmt *stmt) {
    if (!stmt) return;
    const auto *outer = llvm::dyn_cast<clang::Expr>(stmt);
    if (!outer) return;

    const clang::Expr *e = outer;
    while (e) {
        if (const auto *ewc = llvm::dyn_cast<clang::ExprWithCleanups>(e)) {
            e = ewc->getSubExpr();
        } else if (const auto *pe = llvm::dyn_cast<clang::ParenExpr>(e)) {
            e = pe->getSubExpr();
        } else if (const auto *ce = llvm::dyn_cast<clang::CastExpr>(e)) {
            if (!ce->getType().isNull() && ce->getType()->isVoidType()) {
                return;
            }
            e = ce->getSubExpr();
        } else {
            break;
        }
    }
    if (!e) return;

    if (const auto *op = llvm::dyn_cast<clang::BinaryOperator>(e)) {
        if (op->getOpcode() == clang::BO_Comma) {
            // VisitStmt(BinaryOperator) always collects the comma LHS; only
            // the RHS needs collecting when the comma itself is discarded.
            collectDiscarded(op->getRHS());
            return;
        }
    }
    if (const auto *co = llvm::dyn_cast<clang::ConditionalOperator>(e)) {
        collectDiscarded(co->getTrueExpr());
        collectDiscarded(co->getFalseExpr());
        return;
    }
    if (const auto *call = llvm::dyn_cast<clang::CallExpr>(e)) {
        if (llvm::isa<clang::CXXMemberCallExpr>(call)) {
            return;
        }
        if (SeenDiscardedCalls_.insert(call).second) {
            DiscardedCalls_.push_back({call, outer});
        }
    }
}

// In C a controlling expression may still have pointer type. Inspect just
// the truth-tested operands, including any implicit conversion to Boolean.
// A comparison already has integer type and its operands are never tested.
bool Misra25Visitor::VisitStmt(clang::Stmt *stmt) {
    auto collect = [this](const clang::Expr *expr, const clang::UnaryOperator *neg = nullptr) {
        if (!expr) return;
        if (const auto *cast = llvm::dyn_cast<clang::ImplicitCastExpr>(expr)) {
            if (cast->getCastKind() == clang::CK_PointerToBoolean) {
                expr = cast->getSubExpr();
            }
        }
        if (!expr->getType().isNull() && expr->getType()->isPointerType()) {
            PointerTests_.push_back({expr, neg});
        }
    };
    if (auto *cs = llvm::dyn_cast<clang::CompoundStmt>(stmt)) {
        auto parents = Ctx_.getParents(*cs);
        bool isStmtExpr = !parents.empty() && parents[0].get<clang::StmtExpr>() != nullptr;
        size_t count = cs->size();
        size_t idx = 0;
        for (const clang::Stmt *child : cs->body()) {
            if (!(isStmtExpr && idx + 1 == count)) {
                collectDiscarded(child);
            }
            ++idx;
        }
    } else if (auto *s = llvm::dyn_cast<clang::IfStmt>(stmt)) {
        collect(s->getCond());
        collectDiscarded(s->getThen());
        collectDiscarded(s->getElse());
    } else if (auto *s = llvm::dyn_cast<clang::WhileStmt>(stmt)) {
        collect(s->getCond());
        collectDiscarded(s->getBody());
    } else if (auto *s = llvm::dyn_cast<clang::DoStmt>(stmt)) {
        collect(s->getCond());
        collectDiscarded(s->getBody());
    } else if (auto *s = llvm::dyn_cast<clang::ForStmt>(stmt)) {
        collect(s->getCond());
        collectDiscarded(s->getInit());
        collectDiscarded(s->getInc());
        collectDiscarded(s->getBody());
    } else if (auto *s = llvm::dyn_cast<clang::SwitchStmt>(stmt)) {
        collectDiscarded(s->getBody());
    } else if (auto *s = llvm::dyn_cast<clang::CaseStmt>(stmt)) {
        collectDiscarded(s->getSubStmt());
    } else if (auto *s = llvm::dyn_cast<clang::DefaultStmt>(stmt)) {
        collectDiscarded(s->getSubStmt());
    } else if (auto *s = llvm::dyn_cast<clang::LabelStmt>(stmt)) {
        collectDiscarded(s->getSubStmt());
    } else if (auto *s = llvm::dyn_cast<clang::ConditionalOperator>(stmt)) {
        collect(s->getCond());
    } else if (auto *op = llvm::dyn_cast<clang::UnaryOperator>(stmt)) {
        if (op->getOpcode() == clang::UO_LNot) collect(op->getSubExpr(), op);
    } else if (auto *op = llvm::dyn_cast<clang::BinaryOperator>(stmt)) {
        if (op->isLogicalOp()) {
            collect(op->getLHS());
            collect(op->getRHS());
        } else if (op->getOpcode() == clang::BO_Comma) {
            collectDiscarded(op->getLHS());
        }
    }
    return true;
}

static bool containsMacro(const clang::Stmt *stmt) {
    if (stmt->getBeginLoc().isMacroID() || stmt->getEndLoc().isMacroID()) return true;
    for (const auto *child : stmt->children()) {
        if (child && containsMacro(child)) return true;
    }
    return false;
}

// Equality binds more tightly than && and ||, but replacing !p in e.g.
// 1 + !p must preserve the grouping of the original unary expression.
static bool wrapNegation(clang::ASTContext &ast, const clang::UnaryOperator *neg) {
    auto parents = ast.getParents(*neg);
    if (parents.size() != 1) return true;
    const auto &p = parents[0];
    if (auto *op = p.get<clang::BinaryOperator>()) {
        return !op->isLogicalOp() && !op->isAssignmentOp() && op->getOpcode() != clang::BO_Comma;
    }
    return p.get<clang::UnaryOperator>() || p.get<clang::CastExpr>() ||
           p.get<clang::UnaryExprOrTypeTraitExpr>();
}

static void checkR1111(Misra25Ctx &ctx) {
    const auto &sm = ctx.ast.getSourceManager();
    for (const auto &test : ctx.pointerTests) {
        const clang::Expr *operand = test.operand;
        const clang::Expr *target = test.negation ? test.negation : operand;
        auto loc = target->getBeginLoc();
        if (!ctx.locInSlice(loc)) continue;

        auto range = clang::CharSourceRange::getTokenRange(target->getSourceRange());
        auto source = clang::Lexer::getSourceText(
            clang::CharSourceRange::getTokenRange(operand->getSourceRange()),
            sm, ctx.ast.getLangOpts()).str();
        std::string symbol = source;
        if (auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(operand->IgnoreParenImpCasts())) {
            symbol = ref->getDecl()->getNameAsString();
        }
        LintFix fix;
        const char *id = "T-M25-R11-11-compare";
        bool editable = ctx.locInSlice(loc, true) && !containsMacro(target) && !source.empty();
        if (editable) {
            // Assignment, comma and conditional expressions bind below equality.
            const auto *written = operand->IgnoreImpCasts();
            const auto *bin = llvm::dyn_cast<clang::BinaryOperator>(written);
            if ((bin && (bin->isAssignmentOp() || bin->getOpcode() == clang::BO_Comma)) ||
                llvm::isa<clang::AbstractConditionalOperator>(written)) {
                source = "(" + source + ")";
            }
            source += test.negation ? " == NULL" : " != NULL";
            if (test.negation && wrapNegation(ctx.ast, test.negation)) source = "(" + source + ")";
            editable = ctx.makeLintFix(range, source, "machine", id, fix);
        }
        std::vector<LintFix> fixes;
        auto expansion = sm.getExpansionLoc(loc);
        if (editable || ctx.makeLintFix(clang::CharSourceRange::getCharRange(expansion, expansion),
                                        "", "none", id, fix)) {
            fixes.push_back(fix);
        }
        ctx.addM25Diag("T-M25-R11-11", loc,
                       "Implicit pointer test: " + symbol,
                       "Compare the pointer with NULL using != or ==.", fixes);
    }
}

static bool hasSuffix(const std::string &s, const char *suffix) {
    size_t slen = std::strlen(suffix);
    return s.size() >= slen && s.compare(s.size() - slen, slen, suffix) == 0;
}

static void checkR177(Misra25Ctx &ctx) {
    const auto &sm = ctx.ast.getSourceManager();
    for (const auto &dc : ctx.discardedCalls) {
        const clang::CallExpr *call = dc.call;
        const clang::Expr *outer = dc.outer;
        if (!call || !outer || llvm::isa<clang::CXXMemberCallExpr>(call)) {
            continue;
        }
        clang::QualType rt = call->getType();
        if (rt.isNull() || rt->isVoidType()) {
            continue;
        }
        const clang::FunctionDecl *fd = call->getDirectCallee();
        if (fd && fd->getReturnType()->isVoidType()) {
            continue;
        }
        clang::SourceLocation loc = outer->getBeginLoc();
        if (!ctx.locInSlice(loc)) {
            continue;
        }

        std::string callee;
        if (fd) {
            callee = fd->getNameAsString();
        } else if (const clang::Expr *ce = call->getCallee()) {
            callee = clang::Lexer::getSourceText(
                clang::CharSourceRange::getTokenRange(ce->IgnoreParenImpCasts()->getSourceRange()),
                sm, ctx.ast.getLangOpts()).str();
        }
        if (callee.empty()) {
            callee = "call";
        }
        std::string retType = rt.getAsString(ctx.ast.getPrintingPolicy());
        std::string hint;
        if (hasSuffix(retType, "_status_t") || retType == "status_t") {
            hint = "Check the returned " + retType +
                   " first (handle errors); use (void) only for results that carry no information.";
        } else {
            hint = "Check the returned " + retType +
                   " value (and any _status_t error code) first; use (void) only for results that carry no information.";
        }

        LintFix fix;
        const char *id = "T-M25-R17-7-void-cast";
        bool editable = ctx.locInSlice(loc, true) && !loc.isMacroID();
        if (editable) {
            editable = ctx.makeLintFix(
                clang::CharSourceRange::getCharRange(loc, loc),
                "(void)", "suggested", id, fix);
        }
        std::vector<LintFix> fixes;
        auto expansion = sm.getExpansionLoc(loc);
        if (editable || ctx.makeLintFix(
                            clang::CharSourceRange::getCharRange(expansion, expansion),
                            "", "none", id, fix)) {
            fixes.push_back(fix);
        }
        ctx.addM25Diag("T-M25-R17-7", loc,
                       "Discarded return value of '" + callee + "' (" + retType + ").",
                       hint, fixes);
    }
}

namespace {

struct UnionObjKey {
    const clang::VarDecl *var = nullptr;
    std::vector<const clang::FieldDecl *> prefix;

    bool operator<(const UnionObjKey &o) const {
        if (var != o.var) return var < o.var;
        return prefix < o.prefix;
    }
};

struct UnionAccessStep {
    UnionObjKey key;
    const clang::FieldDecl *member = nullptr;
    clang::SourceLocation loc;
};

struct ObjectAccess {
    const clang::VarDecl *baseVar = nullptr;
    std::vector<const clang::FieldDecl *> allFields;
    std::vector<UnionAccessStep> unionSteps;
    std::vector<const clang::Expr *> subscriptIndices;
    bool throughPointer = false;
    bool hasSubscript = false;
};

static const clang::VarDecl *asTrackedUnionVar(const clang::ValueDecl *d) {
    const auto *vd = llvm::dyn_cast_or_null<clang::VarDecl>(d);
    if (!vd || llvm::isa<clang::ParmVarDecl>(vd)) {
        return nullptr;
    }
    if (!vd->isLocalVarDecl() && !vd->hasGlobalStorage()) {
        return nullptr;
    }
    return vd->getCanonicalDecl();
}

static std::string formatUnionObjName(const UnionObjKey &key) {
    std::string out = key.var ? key.var->getNameAsString() : "";
    for (const clang::FieldDecl *f : key.prefix) {
        if (!f) continue;
        std::string fn = f->getNameAsString();
        if (!fn.empty()) {
            if (!out.empty()) out += ".";
            out += fn;
        }
    }
    return out;
}

static bool isPrefixOf(const std::vector<const clang::FieldDecl *> &pfx,
                       const std::vector<const clang::FieldDecl *> &full) {
    if (pfx.size() > full.size()) return false;
    for (size_t i = 0; i < pfx.size(); ++i) {
        if (pfx[i] != full[i]) return false;
    }
    return true;
}

static const clang::Expr *stripLValueWrappers(const clang::Expr *e) {
    while (e) {
        if (const auto *pe = llvm::dyn_cast<clang::ParenExpr>(e)) {
            e = pe->getSubExpr();
        } else if (const auto *ewc = llvm::dyn_cast<clang::ExprWithCleanups>(e)) {
            e = ewc->getSubExpr();
        } else if (const auto *ice = llvm::dyn_cast<clang::ImplicitCastExpr>(e)) {
            clang::CastKind ck = ice->getCastKind();
            if (ck == clang::CK_LValueToRValue || ck == clang::CK_NoOp) {
                e = ice->getSubExpr();
            } else {
                break;
            }
        } else {
            break;
        }
    }
    return e;
}

static const clang::VarDecl *findRootTrackedVar(const clang::Expr *e) {
    const clang::Expr *cur = e;
    while (cur) {
        cur = stripLValueWrappers(cur);
        if (!cur) return nullptr;
        if (const auto *ice = llvm::dyn_cast<clang::ImplicitCastExpr>(cur)) {
            if (ice->getCastKind() == clang::CK_ArrayToPointerDecay) {
                cur = ice->getSubExpr();
                continue;
            }
            return nullptr;
        }
        if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(cur)) {
            if (me->isArrow()) return nullptr;
            cur = me->getBase();
        } else if (const auto *ase = llvm::dyn_cast<clang::ArraySubscriptExpr>(cur)) {
            const clang::Expr *base = stripLValueWrappers(ase->getBase());
            if (const auto *ice = llvm::dyn_cast_or_null<clang::ImplicitCastExpr>(base)) {
                if (ice->getCastKind() == clang::CK_ArrayToPointerDecay) {
                    base = ice->getSubExpr();
                }
            }
            base = stripLValueWrappers(base);
            if (!base || base->getType().isNull() || !base->getType()->isArrayType()) {
                return nullptr;
            }
            cur = base;
        } else if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(cur)) {
            return asTrackedUnionVar(dre->getDecl());
        } else {
            return nullptr;
        }
    }
    return nullptr;
}

static ObjectAccess decomposeObjectAccess(const clang::Expr *e) {
    ObjectAccess out;
    struct RawStep {
        bool isSubscript = false;
        const clang::FieldDecl *field = nullptr;
        clang::SourceLocation loc;
    };
    std::vector<RawStep> revSteps;
    const clang::Expr *cur = e;
    while (cur) {
        cur = stripLValueWrappers(cur);
        if (!cur) break;
        if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(cur)) {
            if (me->isArrow()) {
                out.throughPointer = true;
                break;
            }
            const auto *fd = llvm::dyn_cast_or_null<clang::FieldDecl>(me->getMemberDecl());
            if (!fd) {
                break;
            }
            clang::SourceLocation loc = me->getMemberLoc();
            if (loc.isInvalid()) loc = me->getBeginLoc();
            revSteps.push_back({false, fd->getCanonicalDecl(), loc});
            cur = me->getBase();
        } else if (const auto *ase = llvm::dyn_cast<clang::ArraySubscriptExpr>(cur)) {
            out.hasSubscript = true;
            if (ase->getIdx()) {
                out.subscriptIndices.push_back(ase->getIdx());
            }
            const clang::Expr *base = stripLValueWrappers(ase->getBase());
            if (const auto *ice = llvm::dyn_cast_or_null<clang::ImplicitCastExpr>(base)) {
                if (ice->getCastKind() == clang::CK_ArrayToPointerDecay) {
                    base = ice->getSubExpr();
                }
            }
            base = stripLValueWrappers(base);
            if (!base || base->getType().isNull() || !base->getType()->isArrayType()) {
                out.throughPointer = true;
                break;
            }
            revSteps.push_back({true, nullptr, ase->getBeginLoc()});
            cur = base;
        } else if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(cur)) {
            if (uo->getOpcode() == clang::UO_Deref) {
                out.throughPointer = true;
            }
            break;
        } else if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(cur)) {
            out.baseVar = asTrackedUnionVar(dre->getDecl());
            break;
        } else {
            break;
        }
    }

    if (!out.baseVar) {
        return out;
    }

    std::vector<const clang::FieldDecl *> prefix;
    bool seenSubscriptBelow = false;
    for (auto it = revSteps.rbegin(); it != revSteps.rend(); ++it) {
        if (it->isSubscript) {
            seenSubscriptBelow = true;
            continue;
        }
        const clang::FieldDecl *fd = it->field;
        if (!fd) continue;
        if (!seenSubscriptBelow) {
            out.allFields.push_back(fd);
            const clang::RecordDecl *parent = fd->getParent();
            if (parent && parent->isUnion()) {
                out.unionSteps.push_back({UnionObjKey{out.baseVar, prefix}, fd, it->loc});
            }
            prefix.push_back(fd);
        }
    }
    return out;
}

class R193Analyzer {
public:
    explicit R193Analyzer(Misra25Ctx &ctx) : Ctx_(ctx) {}

    void run(const clang::Stmt *body) {
        if (!body) return;
        collectEscapedVars(body, false);
        walkStmt(body);
    }

private:
    Misra25Ctx &Ctx_;
    std::set<const clang::VarDecl *> EscapedVars_;
    std::map<UnionObjKey, const clang::FieldDecl *> ActiveMember_;

    struct BranchEffects {
        std::set<const clang::VarDecl *> modifiedVars;
        bool hasCall = false;
        bool hasIndirectWrite = false;
    };

    void clearGlobals() {
        for (auto it = ActiveMember_.begin(); it != ActiveMember_.end();) {
            if (it->first.var && it->first.var->hasGlobalStorage()) {
                it = ActiveMember_.erase(it);
            } else {
                ++it;
            }
        }
    }

    void clearPrefix(const clang::VarDecl *var,
                     const std::vector<const clang::FieldDecl *> &prefix,
                     bool strictDescendantsOnly) {
        for (auto it = ActiveMember_.begin(); it != ActiveMember_.end();) {
            if (it->first.var == var && isPrefixOf(prefix, it->first.prefix) &&
                (!strictDescendantsOnly || it->first.prefix.size() > prefix.size())) {
                it = ActiveMember_.erase(it);
            } else {
                ++it;
            }
        }
    }

    void collectEscapedVars(const clang::Stmt *s, bool allowTopArrayDecay) {
        if (!s) return;
        if (llvm::isa<clang::UnaryExprOrTypeTraitExpr>(s) ||
            llvm::isa<clang::OffsetOfExpr>(s)) {
            return;
        }
        if (const auto *gse = llvm::dyn_cast<clang::GenericSelectionExpr>(s)) {
            if (!gse->isResultDependent()) {
                collectEscapedVars(gse->getResultExpr(), false);
            }
            return;
        }
        if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(s)) {
            if (uo->getOpcode() == clang::UO_AddrOf) {
                if (const clang::VarDecl *vd = findRootTrackedVar(uo->getSubExpr())) {
                    EscapedVars_.insert(vd);
                }
            }
            collectEscapedVars(uo->getSubExpr(), false);
            return;
        }
        if (const auto *ase = llvm::dyn_cast<clang::ArraySubscriptExpr>(s)) {
            collectEscapedVars(ase->getBase(), true);
            collectEscapedVars(ase->getIdx(), false);
            return;
        }
        if (const auto *ice = llvm::dyn_cast<clang::ImplicitCastExpr>(s)) {
            if (ice->getCastKind() == clang::CK_ArrayToPointerDecay) {
                if (!allowTopArrayDecay) {
                    if (const clang::VarDecl *vd = findRootTrackedVar(ice->getSubExpr())) {
                        EscapedVars_.insert(vd);
                    }
                }
                collectEscapedVars(ice->getSubExpr(), false);
                return;
            }
            collectEscapedVars(ice->getSubExpr(), allowTopArrayDecay);
            return;
        }
        if (const auto *pe = llvm::dyn_cast<clang::ParenExpr>(s)) {
            collectEscapedVars(pe->getSubExpr(), allowTopArrayDecay);
            return;
        }
        if (const auto *ewc = llvm::dyn_cast<clang::ExprWithCleanups>(s)) {
            collectEscapedVars(ewc->getSubExpr(), allowTopArrayDecay);
            return;
        }
        if (const auto *ga = llvm::dyn_cast<clang::GCCAsmStmt>(s)) {
            for (const clang::Stmt *child : ga->children()) {
                if (const auto *ce = llvm::dyn_cast_or_null<clang::Expr>(child)) {
                    if (const clang::VarDecl *vd = findRootTrackedVar(ce)) {
                        EscapedVars_.insert(vd);
                    }
                }
                collectEscapedVars(child, false);
            }
            return;
        }
        if (const auto *ds = llvm::dyn_cast<clang::DeclStmt>(s)) {
            for (const clang::Decl *d : ds->decls()) {
                if (const auto *vd = llvm::dyn_cast<clang::VarDecl>(d)) {
                    if (vd->hasInit()) {
                        collectEscapedVars(vd->getInit(), false);
                    }
                }
            }
            return;
        }
        for (const clang::Stmt *child : s->children()) {
            collectEscapedVars(child, false);
        }
    }

    void collectBranchEffects(const clang::Stmt *s, BranchEffects &eff) const {
        if (!s) return;
        if (llvm::isa<clang::UnaryExprOrTypeTraitExpr>(s) ||
            llvm::isa<clang::OffsetOfExpr>(s)) {
            return;
        }
        if (const auto *gse = llvm::dyn_cast<clang::GenericSelectionExpr>(s)) {
            if (!gse->isResultDependent()) {
                collectBranchEffects(gse->getResultExpr(), eff);
            }
            return;
        }
        if (const auto *bo = llvm::dyn_cast<clang::BinaryOperator>(s)) {
            if (bo->isAssignmentOp()) {
                ObjectAccess acc = decomposeObjectAccess(bo->getLHS());
                if (acc.baseVar) {
                    eff.modifiedVars.insert(acc.baseVar);
                } else if (acc.throughPointer) {
                    eff.hasIndirectWrite = true;
                }
            }
        } else if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(s)) {
            if (uo->isIncrementDecrementOp()) {
                ObjectAccess acc = decomposeObjectAccess(uo->getSubExpr());
                if (acc.baseVar) {
                    eff.modifiedVars.insert(acc.baseVar);
                } else if (acc.throughPointer) {
                    eff.hasIndirectWrite = true;
                }
            }
        } else if (llvm::isa<clang::CallExpr>(s)) {
            eff.hasCall = true;
        } else if (llvm::isa<clang::GCCAsmStmt>(s)) {
            eff.hasCall = true;
            eff.hasIndirectWrite = true;
        }
        if (const auto *ds = llvm::dyn_cast<clang::DeclStmt>(s)) {
            for (const clang::Decl *d : ds->decls()) {
                if (const auto *vd = llvm::dyn_cast<clang::VarDecl>(d)) {
                    if (vd->hasInit()) {
                        collectBranchEffects(vd->getInit(), eff);
                    }
                }
            }
            return;
        }
        for (const clang::Stmt *child : s->children()) {
            collectBranchEffects(child, eff);
        }
    }

    void applyBranchEffects(const BranchEffects &eff) {
        if (eff.hasCall || eff.hasIndirectWrite) {
            clearGlobals();
        }
        for (const clang::VarDecl *vd : eff.modifiedVars) {
            clearPrefix(vd, {}, false);
        }
    }

    void recordWrite(const ObjectAccess &acc, const clang::Expr *lhs) {
        if (!acc.baseVar) {
            if (acc.throughPointer) {
                clearGlobals();
            }
            return;
        }
        if (EscapedVars_.count(acc.baseVar)) {
            return;
        }
        if (!acc.unionSteps.empty()) {
            // Writing a member of a tracked union activates each union along
            // the access chain and invalidates deeper nested unions under them.
            for (const UnionAccessStep &step : acc.unionSteps) {
                clearPrefix(step.key.var, step.key.prefix, true);
                ActiveMember_[step.key] = step.member;
            }
            return;
        }
        // Whole-object assignment to a union or a struct containing unions
        // (e.g. `u = u2`, `s.u = u2`, `s = s2`) resets tracked state to unknown.
        if (lhs && !lhs->getType().isNull() &&
            (lhs->getType()->isUnionType() || lhs->getType()->isStructureType())) {
            clearPrefix(acc.baseVar, acc.allFields, false);
        }
    }

    void checkRead(const ObjectAccess &acc) {
        if (!acc.baseVar || EscapedVars_.count(acc.baseVar)) {
            return;
        }
        for (const UnionAccessStep &step : acc.unionSteps) {
            auto it = ActiveMember_.find(step.key);
            if (it == ActiveMember_.end() || !it->second) {
                continue;
            }
            if (it->second != step.member) {
                std::string objName = formatUnionObjName(step.key);
                std::string writtenName = it->second->getNameAsString();
                std::string readName = step.member->getNameAsString();
                if (writtenName.empty()) writtenName = "<unnamed>";
                if (readName.empty()) readName = "<unnamed>";
                Ctx_.addM25Diag(
                    "T-M25-R19-3",
                    step.loc,
                    "Union member read through inactive member in '" + objName +
                        "': wrote '" + writtenName + "', read '" + readName + "'.",
                    "Keep reading the member that was last stored ('" + writtenName +
                        "'), or use the tagged-union pattern (checked tag on every read).");
                return;
            }
        }
    }

    void applyInitExpr(const clang::VarDecl *var,
                       std::vector<const clang::FieldDecl *> prefix,
                       const clang::Expr *init) {
        if (!var || !init) return;
        const clang::Expr *e = stripLValueWrappers(init);
        if (!e) return;

        const auto *ile = llvm::dyn_cast<clang::InitListExpr>(e);
        if (!ile) {
            // By-value copy or call initializer: evaluate reads, leave unknown.
            walkExpr(init);
            clearPrefix(var, prefix, false);
            return;
        }
        if (ile->isSyntacticForm() && ile->getSemanticForm()) {
            ile = ile->getSemanticForm();
        }
        clang::QualType qt = ile->getType();
        if (qt.isNull()) {
            for (unsigned i = 0; i < ile->getNumInits(); ++i) {
                walkExpr(ile->getInit(i));
            }
            return;
        }
        if (qt->isUnionType()) {
            const clang::FieldDecl *initField = ile->getInitializedFieldInUnion();
            if (initField) {
                initField = initField->getCanonicalDecl();
            }
            if (ile->getNumInits() > 0 && initField) {
                const clang::Expr *sub = ile->getInit(0);
                if (!EscapedVars_.count(var)) {
                    UnionObjKey key{var, prefix};
                    clearPrefix(var, prefix, true);
                    // Evaluate the initializing value before recording the store
                    // so `union U u = { u2.inactive };` checks reads first.
                    std::vector<const clang::FieldDecl *> nextPrefix = prefix;
                    nextPrefix.push_back(initField);
                    if (sub && !sub->getType().isNull() &&
                        (sub->getType()->isUnionType() || sub->getType()->isStructureType()) &&
                        llvm::isa<clang::InitListExpr>(stripLValueWrappers(sub))) {
                        applyInitExpr(var, std::move(nextPrefix), sub);
                    } else {
                        walkExpr(sub);
                    }
                    ActiveMember_[key] = initField;
                } else {
                    walkExpr(sub);
                }
            } else {
                for (unsigned i = 0; i < ile->getNumInits(); ++i) {
                    walkExpr(ile->getInit(i));
                }
                if (initField && !EscapedVars_.count(var)) {
                    UnionObjKey key{var, prefix};
                    clearPrefix(var, prefix, true);
                    ActiveMember_[key] = initField;
                }
            }
            return;
        }
        if (qt->isStructureType()) {
            const clang::RecordDecl *rd = qt->getAsRecordDecl();
            if (!rd || !rd->isCompleteDefinition()) {
                for (unsigned i = 0; i < ile->getNumInits(); ++i) {
                    walkExpr(ile->getInit(i));
                }
                return;
            }
            unsigned idx = 0;
            for (const clang::FieldDecl *f : rd->fields()) {
                if (f->isUnnamedBitField()) {
                    continue;
                }
                if (idx >= ile->getNumInits()) {
                    break;
                }
                const clang::Expr *sub = ile->getInit(idx++);
                if (!sub) continue;
                const clang::Expr *stripped = stripLValueWrappers(sub);
                if (stripped && llvm::isa<clang::InitListExpr>(stripped) &&
                    !f->getType().isNull() &&
                    (f->getType()->isUnionType() || f->getType()->isStructureType())) {
                    std::vector<const clang::FieldDecl *> nextPrefix = prefix;
                    nextPrefix.push_back(f->getCanonicalDecl());
                    applyInitExpr(var, std::move(nextPrefix), stripped);
                } else {
                    walkExpr(sub);
                }
            }
            return;
        }
        for (unsigned i = 0; i < ile->getNumInits(); ++i) {
            walkExpr(ile->getInit(i));
        }
    }

    void walkExpr(const clang::Expr *e) {
        if (!e) return;
        if (llvm::isa<clang::UnaryExprOrTypeTraitExpr>(e) ||
            llvm::isa<clang::OffsetOfExpr>(e)) {
            return;
        }
        if (const auto *gse = llvm::dyn_cast<clang::GenericSelectionExpr>(e)) {
            if (!gse->isResultDependent()) {
                walkExpr(gse->getResultExpr());
            }
            return;
        }
        if (const auto *pe = llvm::dyn_cast<clang::ParenExpr>(e)) {
            walkExpr(pe->getSubExpr());
            return;
        }
        if (const auto *ewc = llvm::dyn_cast<clang::ExprWithCleanups>(e)) {
            walkExpr(ewc->getSubExpr());
            return;
        }
        if (const auto *ce = llvm::dyn_cast<clang::CastExpr>(e)) {
            walkExpr(ce->getSubExpr());
            return;
        }
        if (const auto *bo = llvm::dyn_cast<clang::BinaryOperator>(e)) {
            if (bo->getOpcode() == clang::BO_Assign) {
                // RHS read happens before LHS write (`u.a = u.b`).
                walkExpr(bo->getRHS());
                ObjectAccess acc = decomposeObjectAccess(bo->getLHS());
                for (const clang::Expr *idx : acc.subscriptIndices) {
                    walkExpr(idx);
                }
                if (!acc.baseVar) {
                    // Still walk arbitrary LHS expressions (e.g. `arr[u.b] = 1`
                    // or `(*get_ptr()) = 1`) for embedded reads/calls.
                    walkLHSFallback(bo->getLHS());
                }
                recordWrite(acc, bo->getLHS());
                return;
            }
            if (bo->isCompoundAssignmentOp()) {
                walkExpr(bo->getRHS());
                ObjectAccess acc = decomposeObjectAccess(bo->getLHS());
                for (const clang::Expr *idx : acc.subscriptIndices) {
                    walkExpr(idx);
                }
                if (acc.baseVar) {
                    checkRead(acc);
                } else {
                    walkLHSFallback(bo->getLHS());
                }
                recordWrite(acc, bo->getLHS());
                return;
            }
            if (bo->getOpcode() == clang::BO_Comma) {
                walkExpr(bo->getLHS());
                walkExpr(bo->getRHS());
                return;
            }
            if (bo->isLogicalOp()) {
                walkExpr(bo->getLHS());
                BranchEffects eff;
                collectBranchEffects(bo->getRHS(), eff);
                auto saved = ActiveMember_;
                ActiveMember_.clear();
                walkExpr(bo->getRHS());
                ActiveMember_ = std::move(saved);
                applyBranchEffects(eff);
                return;
            }
            walkExpr(bo->getLHS());
            walkExpr(bo->getRHS());
            return;
        }
        if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(e)) {
            if (uo->getOpcode() == clang::UO_AddrOf) {
                // Taking an address is not a read of the union member, though
                // subscript indices or pointer bases inside `&(p[u.b])` are.
                ObjectAccess acc = decomposeObjectAccess(uo->getSubExpr());
                for (const clang::Expr *idx : acc.subscriptIndices) {
                    walkExpr(idx);
                }
                if (!acc.baseVar) {
                    walkLHSFallback(uo->getSubExpr());
                }
                return;
            }
            if (uo->isIncrementDecrementOp()) {
                ObjectAccess acc = decomposeObjectAccess(uo->getSubExpr());
                for (const clang::Expr *idx : acc.subscriptIndices) {
                    walkExpr(idx);
                }
                if (acc.baseVar) {
                    checkRead(acc);
                } else {
                    walkLHSFallback(uo->getSubExpr());
                }
                recordWrite(acc, uo->getSubExpr());
                return;
            }
            walkExpr(uo->getSubExpr());
            return;
        }
        if (const auto *co = llvm::dyn_cast<clang::ConditionalOperator>(e)) {
            walkExpr(co->getCond());
            BranchEffects eff;
            collectBranchEffects(co->getTrueExpr(), eff);
            collectBranchEffects(co->getFalseExpr(), eff);
            auto saved = ActiveMember_;
            ActiveMember_.clear();
            walkExpr(co->getTrueExpr());
            ActiveMember_.clear();
            walkExpr(co->getFalseExpr());
            ActiveMember_ = std::move(saved);
            applyBranchEffects(eff);
            return;
        }
        if (const auto *call = llvm::dyn_cast<clang::CallExpr>(e)) {
            walkExpr(call->getCallee());
            for (const clang::Expr *arg : call->arguments()) {
                walkExpr(arg);
            }
            clearGlobals();
            return;
        }
        if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(e)) {
            if (!me->isArrow()) {
                ObjectAccess acc = decomposeObjectAccess(me);
                for (const clang::Expr *idx : acc.subscriptIndices) {
                    walkExpr(idx);
                }
                if (acc.baseVar) {
                    checkRead(acc);
                    return;
                }
            }
            walkExpr(me->getBase());
            return;
        }
        if (const auto *ase = llvm::dyn_cast<clang::ArraySubscriptExpr>(e)) {
            ObjectAccess acc = decomposeObjectAccess(ase);
            if (acc.baseVar && !acc.unionSteps.empty()) {
                for (const clang::Expr *idx : acc.subscriptIndices) {
                    walkExpr(idx);
                }
                checkRead(acc);
                return;
            }
            walkExpr(ase->getBase());
            walkExpr(ase->getIdx());
            return;
        }
        if (const auto *se = llvm::dyn_cast<clang::StmtExpr>(e)) {
            walkStmt(se->getSubStmt());
            return;
        }
        for (const clang::Stmt *child : e->children()) {
            if (const auto *ce = llvm::dyn_cast_or_null<clang::Expr>(child)) {
                walkExpr(ce);
            }
        }
    }

    // Walk non-tracked assignment LHS expressions so embedded reads/calls
    // (such as `arr[u.b] = 1` or `*get_ptr() = 1`) are still observed without
    // treating the destination lvalue itself as a read.
    void walkLHSFallback(const clang::Expr *lhs) {
        const clang::Expr *cur = stripLValueWrappers(lhs);
        if (!cur) return;
        if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(cur)) {
            if (me->isArrow()) {
                walkExpr(me->getBase());
            } else {
                walkLHSFallback(me->getBase());
            }
            return;
        }
        if (const auto *ase = llvm::dyn_cast<clang::ArraySubscriptExpr>(cur)) {
            walkExpr(ase->getIdx());
            const clang::Expr *base = stripLValueWrappers(ase->getBase());
            if (const auto *ice = llvm::dyn_cast_or_null<clang::ImplicitCastExpr>(base)) {
                if (ice->getCastKind() == clang::CK_ArrayToPointerDecay) {
                    walkLHSFallback(ice->getSubExpr());
                    return;
                }
            }
            walkExpr(ase->getBase());
            return;
        }
        if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(cur)) {
            if (uo->getOpcode() == clang::UO_Deref) {
                walkExpr(uo->getSubExpr());
                return;
            }
        }
    }

    void walkStmt(const clang::Stmt *s) {
        if (!s) return;
        if (const auto *cs = llvm::dyn_cast<clang::CompoundStmt>(s)) {
            for (const clang::Stmt *child : cs->body()) {
                walkStmt(child);
            }
            return;
        }
        if (const auto *ds = llvm::dyn_cast<clang::DeclStmt>(s)) {
            for (const clang::Decl *d : ds->decls()) {
                const auto *vd = llvm::dyn_cast<clang::VarDecl>(d);
                if (!vd) continue;
                const clang::VarDecl *canon = asTrackedUnionVar(vd);
                if (vd->hasInit()) {
                    if (canon) {
                        applyInitExpr(canon, {}, vd->getInit());
                    } else {
                        walkExpr(vd->getInit());
                    }
                } else if (canon) {
                    clearPrefix(canon, {}, false);
                }
            }
            return;
        }
        if (const auto *ifs = llvm::dyn_cast<clang::IfStmt>(s)) {
            if (ifs->getInit()) {
                walkStmt(ifs->getInit());
            }
            walkExpr(ifs->getCond());
            BranchEffects eff;
            collectBranchEffects(ifs->getThen(), eff);
            collectBranchEffects(ifs->getElse(), eff);
            auto saved = ActiveMember_;
            ActiveMember_.clear();
            walkStmt(ifs->getThen());
            ActiveMember_.clear();
            walkStmt(ifs->getElse());
            ActiveMember_ = std::move(saved);
            applyBranchEffects(eff);
            return;
        }
        if (const auto *sw = llvm::dyn_cast<clang::SwitchStmt>(s)) {
            if (sw->getInit()) {
                walkStmt(sw->getInit());
            }
            walkExpr(sw->getCond());
            BranchEffects eff;
            collectBranchEffects(sw->getBody(), eff);
            auto saved = ActiveMember_;
            ActiveMember_.clear();
            walkStmt(sw->getBody());
            ActiveMember_ = std::move(saved);
            applyBranchEffects(eff);
            return;
        }
        if (const auto *cs = llvm::dyn_cast<clang::CaseStmt>(s)) {
            ActiveMember_.clear();
            walkStmt(cs->getSubStmt());
            return;
        }
        if (const auto *df = llvm::dyn_cast<clang::DefaultStmt>(s)) {
            ActiveMember_.clear();
            walkStmt(df->getSubStmt());
            return;
        }
        if (const auto *ls = llvm::dyn_cast<clang::LabelStmt>(s)) {
            ActiveMember_.clear();
            walkStmt(ls->getSubStmt());
            return;
        }
        if (const auto *ws = llvm::dyn_cast<clang::WhileStmt>(s)) {
            BranchEffects eff;
            collectBranchEffects(ws->getCond(), eff);
            collectBranchEffects(ws->getBody(), eff);
            auto saved = ActiveMember_;
            ActiveMember_.clear();
            walkExpr(ws->getCond());
            ActiveMember_.clear();
            walkStmt(ws->getBody());
            ActiveMember_ = std::move(saved);
            applyBranchEffects(eff);
            return;
        }
        if (const auto *ds = llvm::dyn_cast<clang::DoStmt>(s)) {
            BranchEffects eff;
            collectBranchEffects(ds->getBody(), eff);
            collectBranchEffects(ds->getCond(), eff);
            auto saved = ActiveMember_;
            ActiveMember_.clear();
            walkStmt(ds->getBody());
            ActiveMember_.clear();
            walkExpr(ds->getCond());
            ActiveMember_ = std::move(saved);
            applyBranchEffects(eff);
            return;
        }
        if (const auto *fs = llvm::dyn_cast<clang::ForStmt>(s)) {
            walkStmt(fs->getInit());
            BranchEffects eff;
            collectBranchEffects(fs->getCond(), eff);
            collectBranchEffects(fs->getBody(), eff);
            collectBranchEffects(fs->getInc(), eff);
            auto saved = ActiveMember_;
            ActiveMember_.clear();
            walkExpr(fs->getCond());
            ActiveMember_.clear();
            walkStmt(fs->getBody());
            ActiveMember_.clear();
            walkExpr(fs->getInc());
            ActiveMember_ = std::move(saved);
            applyBranchEffects(eff);
            return;
        }
        if (const auto *rs = llvm::dyn_cast<clang::ReturnStmt>(s)) {
            walkExpr(rs->getRetValue());
            ActiveMember_.clear();
            return;
        }
        if (llvm::isa<clang::GotoStmt>(s) ||
            llvm::isa<clang::BreakStmt>(s) ||
            llvm::isa<clang::ContinueStmt>(s)) {
            ActiveMember_.clear();
            return;
        }
        if (const auto *as = llvm::dyn_cast<clang::AttributedStmt>(s)) {
            walkStmt(as->getSubStmt());
            return;
        }
        if (llvm::isa<clang::NullStmt>(s)) {
            return;
        }
        if (const auto *e = llvm::dyn_cast<clang::Expr>(s)) {
            walkExpr(e);
            return;
        }
        // Any other control-flow or inline-asm statement conservatively resets.
        ActiveMember_.clear();
    }
};

} // namespace

static void checkR193(Misra25Ctx &ctx) {
    for (const clang::FunctionDecl *fd : ctx.functions) {
        if (!fd || !fd->isThisDeclarationADefinition() || fd->isDependentContext()) {
            continue;
        }
        const clang::Stmt *body = fd->getBody();
        if (!body || !ctx.locInSlice(fd->getLocation())) {
            continue;
        }
        R193Analyzer analyzer(ctx);
        analyzer.run(body);
    }
}

#ifdef TARTARUS_LINT_SELFTEST
// Selftest rule T-M25-R0-0 (CP 8.1): fires on a function named m25_example_bad
// with a structured suggested fix. Compiled only under TARTARUS_LINT_SELFTEST
// and excluded from release `explain --list`.
static void checkSelftestR00(Misra25Ctx &ctx) {
    for (const clang::FunctionDecl *fd : ctx.functions) {
        if (!fd || !fd->isThisDeclarationADefinition()) {
            continue;
        }
        if (fd->getNameAsString() != "m25_example_bad") {
            continue;
        }
        clang::SourceLocation loc = fd->getLocation();
        if (!ctx.locInSlice(loc, true)) {
            continue;
        }
        std::vector<LintFix> fixes;
        LintFix fx;
        clang::CharSourceRange nameRange = clang::CharSourceRange::getTokenRange(loc);
        clang::FixItHint hint = clang::FixItHint::CreateReplacement(nameRange, "m25_example_ok");
        if (ctx.makeFixFromHint(hint, "suggested", "T-M25-R0-0-rename", fx)) {
            fixes.push_back(fx);
        }
        ctx.addM25Diag(
            "T-M25-R0-0",
            loc,
            "Selftest rule T-M25-R0-0 matched function 'm25_example_bad'.",
            "Rename the selftest function from 'm25_example_bad' to 'm25_example_ok'.",
            fixes);
    }
}

// Selftest rule T-L1-SELFTEST-T0 (CP 8.1): SCOPE_TIER0 + CLAIM_TARTARUS rule
// exercising tier0-only scoping and C23/C++ dialect selection without adding
// any real MISRA rule.
static void checkSelftestTier0(Misra25Ctx &ctx) {
    for (const clang::FunctionDecl *fd : ctx.functions) {
        if (!fd || !fd->isThisDeclarationADefinition()) {
            continue;
        }
        if (fd->getNameAsString() != "m25_example_tier0_bad") {
            continue;
        }
        clang::SourceLocation loc = fd->getLocation();
        if (!ctx.locInSlice(loc, true)) {
            continue;
        }
        ctx.addM25Diag(
            "T-L1-SELFTEST-T0",
            loc,
            "Tier 0 selftest rule matched function 'm25_example_tier0_bad'.",
            "Rename the Tier 0 selftest function from 'm25_example_tier0_bad'.");
    }
}
#endif // TARTARUS_LINT_SELFTEST

static const Misra25Rule kMisra25Rules[] = {
    {
        "T-M25-R11-11",
        "11.11",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR1111,
    },
    {
        "T-M25-R17-7",
        "17.7",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR177,
    },
    {
        "T-M25-R19-3",
        "19.3",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR193,
    },
#ifdef TARTARUS_LINT_SELFTEST
    {
        "T-M25-R0-0",
        "0.0",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkSelftestR00,
    },
    {
        "T-L1-SELFTEST-T0",
        "",
        Misra25Rule::SCOPE_TIER0,
        Misra25Rule::CLAIM_TARTARUS,
        {"c89", "c99", "c11", "c17", "c23", "cxx17", "cxx20", "cxx23", nullptr},
        &checkSelftestTier0,
    },
#endif
    {
        nullptr,
        nullptr,
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_TARTARUS,
        {nullptr},
        nullptr,
    },
};

Misra25PPCallbacks::Misra25PPCallbacks(clang::Preprocessor &pp,
                                       const LintConfig &cfg,
                                       std::vector<LintDiagnostic> &diags,
                                       std::shared_ptr<Misra25PPState> state)
    : PP_(pp), Cfg_(cfg), Diags_(diags), State_(std::move(state)) {}

void Misra25PPCallbacks::MacroDefined(const clang::Token &macroNameTok,
                                      const clang::MacroDirective *md) {
    if (!State_ || !md) {
        return;
    }
    const clang::SourceManager &SM = PP_.getSourceManager();
    clang::SourceLocation spellLoc = SM.getSpellingLoc(macroNameTok.getLocation());
    clang::PresumedLoc PL = SM.getPresumedLoc(spellLoc);
    if (PL.isInvalid()) {
        return;
    }
    std::string file = PL.getFilename();
    if (!isPathInSlice(file, Cfg_)) {
        return;
    }
    Misra25PPState::MacroEvent ev;
    ev.name = PP_.getSpelling(macroNameTok);
    ev.file = makeRelativeFile(file, Cfg_);
    ev.line = PL.getLine();
    ev.column = PL.getColumn();
    if (const clang::MacroInfo *mi = md->getMacroInfo()) {
        ev.isFunctionLike = mi->isFunctionLike();
    }
    State_->macros.push_back(std::move(ev));
}

void Misra25PPCallbacks::InclusionDirective(clang::SourceLocation hashLoc,
                                            const clang::Token &includeTok,
                                            llvm::StringRef fileName,
                                            bool isAngled,
                                            clang::CharSourceRange filenameRange,
                                            clang::OptionalFileEntryRef file,
                                            llvm::StringRef searchPath,
                                            llvm::StringRef relativePath,
                                            const clang::Module *suggestedModule,
                                            bool moduleImported,
                                            clang::SrcMgr::CharacteristicKind fileType) {
    (void)includeTok;
    (void)filenameRange;
    (void)file;
    (void)searchPath;
    (void)relativePath;
    (void)suggestedModule;
    (void)moduleImported;
    (void)fileType;
    if (!State_) {
        return;
    }
    const clang::SourceManager &SM = PP_.getSourceManager();
    clang::SourceLocation expLoc = SM.getExpansionLoc(hashLoc);
    clang::PresumedLoc PL = SM.getPresumedLoc(expLoc);
    if (PL.isInvalid()) {
        return;
    }
    std::string srcFile = PL.getFilename();
    if (!isPathInSlice(srcFile, Cfg_)) {
        return;
    }
    Misra25PPState::IncludeEvent ev;
    ev.header = fileName.str();
    ev.file = makeRelativeFile(srcFile, Cfg_);
    ev.line = PL.getLine();
    ev.column = PL.getColumn();
    ev.isAngled = isAngled;
    State_->includes.push_back(std::move(ev));
}

void Misra25PPCallbacks::EndOfMainFile() {
    (void)Diags_;
}

Misra25Visitor::Misra25Visitor(clang::ASTContext &ctx,
                               const LintConfig &cfg,
                               std::vector<LintDiagnostic> &diags,
                               CrossTUState &crossTU,
                               std::shared_ptr<Misra25PPState> ppState)
    : Ctx_(ctx),
      Cfg_(cfg),
      Diags_(diags),
      CrossTU_(crossTU),
      PPState_(std::move(ppState)) {}

bool Misra25Visitor::VisitFunctionDecl(clang::FunctionDecl *fd) {
    if (fd) {
        Functions_.push_back(fd);
    }
    return true;
}

void Misra25Visitor::runRules() {
    Misra25PPState emptyPP;
    const Misra25PPState &ppRef = PPState_ ? *PPState_ : emptyPP;
    Misra25Ctx ctx{
        Ctx_,
        Cfg_,
        Diags_,
        CrossTU_,
        ppRef,
        detectDialect(Ctx_.getLangOpts()),
        normalizeComplianceTier(Cfg_.compliance),
        Functions_,
        PointerTests_,
        DiscardedCalls_,
    };
    for (const Misra25Rule &rule : kMisra25Rules) {
        if (!rule.id || !rule.run) {
            continue;
        }
        if (!ruleApplies(rule, ctx.complianceTier, ctx.dialect)) {
            continue;
        }
        rule.run(ctx);
    }
}

} // namespace tartarus

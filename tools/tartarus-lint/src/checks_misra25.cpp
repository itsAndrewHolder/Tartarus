#include "checks_misra25.h"
#include "slice_loc.h"
#include "feature_macros_gen.h"
#include "reserved_names.h"
#include "llvm/ADT/StringExtras.h"

#include "clang/Analysis/CFG.h"
#include "clang/Basic/FileManager.h"
#include "clang/AST/ExprCXX.h"
#include "clang/AST/ParentMapContext.h"
#include "clang/Basic/DiagnosticSema.h"
#include "clang/Basic/DiagnosticLex.h"
#include "clang/Lex/HeaderSearchOptions.h"
#include "clang/Lex/MacroArgs.h"
#include "clang/Lex/ModuleLoader.h"
#include "clang/Lex/PreprocessorOptions.h"
#include "clang/Basic/SourceManager.h"
#include "clang/Lex/Lexer.h"
#include "clang/Lex/MacroInfo.h"
#include "llvm/ADT/APFloat.h"
#include "llvm/ADT/APSInt.h"
#include "llvm/ADT/SmallString.h"
#include "llvm/Support/FileSystem.h"
#include "llvm/Support/Path.h"

#include <algorithm>
#include <array>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <functional>
#include <iterator>
#include <cctype>
#include <map>
#include <optional>
#include <set>
#include <utility>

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
        // C23 QC (CP 8.1/8.6): c23_strict is normalized under tier2 and has no
        // MISRA claim, so Tartarus-own rules whose dialect list includes "c23"
        // (such as T-L1-TAGGED-UNION replacing disapplied Rule 19.2) still run.
        if (!(rule.claim == Misra25Rule::CLAIM_TARTARUS &&
              dialect == "c23" && complianceTier == "tier2")) {
            return false;
        }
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
    // The lines of the real file: a fix is applied there, whatever a #line says.
    clang::PresumedLoc plBegin = SM.getPresumedLoc(beginLoc, false);
    clang::PresumedLoc plEnd = SM.getPresumedLoc(endLoc, false);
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
    const clang::PresumedLoc PL = sliceLoc(SM, expLoc, cfg);
    if (PL.isInvalid()) {
        return;
    }
    const std::string file = PL.getFilename();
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
// Clang rejects pointer/floating conversions before the AST walk. Use the
// typed diagnostic arguments so unrelated incompatible assignments stay out.
void Misra25Diagnostics::BeginSourceFile(const clang::LangOptions &langOpts,
                                         const clang::Preprocessor *pp) {
    clang::DiagnosticConsumer::BeginSourceFile(langOpts, pp);
    unitHasError_ = false;
}

void Misra25Diagnostics::HandleDiagnostic(clang::DiagnosticsEngine::Level level,
                                          const clang::Diagnostic &info) {
    clang::DiagnosticConsumer::HandleDiagnostic(level, info);
    if (level >= clang::DiagnosticsEngine::Error && !unitHasError_) {
        unitHasError_ = true;
        CompileError err;
        llvm::SmallString<128> text;
        info.FormatDiagnostic(text);
        err.message = text.str().str();
        if (info.hasSourceManager() && info.getLocation().isValid()) {
            const clang::SourceManager &SM = info.getSourceManager();
            const clang::PresumedLoc PL = SM.getPresumedLoc(SM.getExpansionLoc(info.getLocation()));
            if (PL.isValid()) {
                err.file = PL.getFilename();
                err.line = PL.getLine();
                err.column = PL.getColumn();
            }
        }
        compileErrors.push_back(std::move(err));
    }
    const unsigned id = info.getID();
    // Clang recovers _Atomic(void) as int and drops the qualifier on
    // _Atomic void. Preserve the semantic type check before either recovery.
    if (id == clang::diag::err_atomic_specifier_bad_type) {
        if (auto current = state.lock()) {
            for (unsigned i = 0; i < info.getNumArgs(); ++i) {
                if (info.getArgKind(i) != clang::DiagnosticsEngine::ak_qualtype) continue;
                auto type = clang::QualType::getFromOpaquePtr(
                    reinterpret_cast<void *>(info.getRawArg(i)));
                if (!type.isNull() && type->isVoidType()) {
                    current->atomicVoidLocations.push_back(info.getLocation());
                    break;
                }
            }
        }
        return;
    }
    // Clang executes or rejects embedded directives while gathering the
    // arguments, before MacroExpands can see their tokens.
    if (id == clang::diag::ext_embedded_directive || id == clang::diag::err_embedded_directive) {
        if (auto current = state.lock()) {
            current->argumentDirectives.push_back(info.getLocation());
        }
        return;
    }
    if (id == clang::diag::err_defined_macro_name) {
        if (auto current = state.lock()) {
            current->macroDirectives.push_back({info.getLocation(), "defined"});
        }
        return;
    }
    if (id == clang::diag::ext_typecheck_function_qualifiers_unspecified) {
        auto current = state.lock();
        if (!current || info.getLocation().isInvalid()) return;
        Misra25PPState::QualifiedFunction found{info.getLocation(), "const or volatile", "unknown"};
        for (unsigned i = 0; i < info.getNumArgs(); ++i) {
            const auto kind = info.getArgKind(i);
            if (kind == clang::DiagnosticsEngine::ak_c_string) {
                found.qualifier = info.getArgCStr(i);
            } else if (kind == clang::DiagnosticsEngine::ak_qualtype) {
                const auto type = clang::QualType::getFromOpaquePtr(
                    reinterpret_cast<void *>(info.getRawArg(i)));
                if (!type.isNull()) found.type = type.getAsString();
            }
        }
        current->qualifiedFunctions.push_back(std::move(found));
        return;
    }
    if (id != clang::diag::err_cast_pointer_from_non_pointer_int &&
        id != clang::diag::err_cast_pointer_to_non_pointer_int &&
        id != clang::diag::err_typecheck_convert_incompatible) return;
    auto current = state.lock();
    if (!current || info.getLocation().isInvalid()) return;
    bool pointer = id != clang::diag::err_typecheck_convert_incompatible;
    bool floating = false;
    for (unsigned i = 0; i < info.getNumArgs(); ++i) {
        if (info.getArgKind(i) != clang::DiagnosticsEngine::ak_qualtype) continue;
        auto type = clang::QualType::getFromOpaquePtr(
            reinterpret_cast<void *>(info.getRawArg(i)));
        if (type.isNull()) continue;
        pointer |= type->isPointerType();
        floating |= type->isFloatingType();
    }
    if (pointer && floating) current->pointerArithmetic.push_back(info.getLocation());
}

static void checkR114(Misra25Ctx &ctx) {
    const auto &sm = ctx.ast.getSourceManager();
    for (auto loc : ctx.ppState.pointerArithmetic) {
        if (!ctx.locInSlice(loc) || sm.isInSystemHeader(sm.getSpellingLoc(loc))) continue;
        ctx.addM25Diag("T-M25-R11-4", loc,
                       "Conversion between a pointer and an arithmetic value.",
                       "Use a linker-placed register struct for MMIO, a fixmap window for "
                       "discovered devices, a handle or index for identity, or a t_bytes_t "
                       "view for hashing or printing.");
    }
}

bool Misra25Visitor::VisitStmt(clang::Stmt *stmt) {
    if (const auto *size = llvm::dyn_cast_or_null<clang::UnaryExprOrTypeTraitExpr>(stmt)) {
        if (size->getKind() == clang::UETT_SizeOf && !size->isArgumentType()) {
            SizeofExprs_.push_back(size);
        }
    }
    // Recursive traversal includes implicit conversions in compound literal
    // initializers. NullToPointer and PointerToBoolean (11.11) are distinct.
    if (const auto *cast = llvm::dyn_cast<clang::CastExpr>(stmt)) {
        const auto kind = cast->getCastKind();
        if (kind == clang::CK_PointerToIntegral || kind == clang::CK_IntegralToPointer) {
            PPState_->pointerArithmetic.push_back(cast->getBeginLoc());
        }
    }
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

namespace {

static const char *const kTaggedUnionRuleID = "T-L1-TAGGED-UNION";
static const char *const kTaggedUnionDeclHint =
    "Wrap the union as the second field of a struct immediately after an enum "
    "or t_u8/t_u16 tag, with no bit-fields, and never pass or store a bare union.";
static const char *const kTaggedUnionReadHint =
    "Guard every payload union read with an enclosing switch(v.tag) case or "
    "if(v.tag == ...) testing the same variant's tag in the same function.";
static const char *const kTaggedUnionStoreHint =
    "Accompany every payload union store with an assignment to the same "
    "variant's tag in the same compound statement.";

struct TaggedStructInfo {
    const clang::RecordDecl *structDecl = nullptr;
    const clang::FieldDecl *tagField = nullptr;
    const clang::FieldDecl *unionField = nullptr;
    const clang::RecordDecl *unionDecl = nullptr;
};

static const clang::RecordDecl *canonDef(const clang::RecordDecl *rd) {
    if (!rd) return nullptr;
    if (const clang::RecordDecl *def = rd->getDefinition()) {
        return llvm::cast<clang::RecordDecl>(def->getCanonicalDecl());
    }
    return llvm::cast<clang::RecordDecl>(rd->getCanonicalDecl());
}

static const clang::RecordDecl *peelUnionRecord(clang::QualType qt) {
    if (qt.isNull()) return nullptr;
    if (const clang::RecordType *rt = qt->getAsUnionType()) {
        return canonDef(rt->getDecl());
    }
    return nullptr;
}

static bool isValidTagType(clang::QualType qt) {
    for (int depth = 0; depth < 32 && !qt.isNull(); ++depth) {
        qt = qt.getLocalUnqualifiedType();
        const clang::Type *tp = qt.getTypePtr();
        if (!tp) return false;
        if (const auto *tdt = llvm::dyn_cast<clang::TypedefType>(tp)) {
            std::string name = tdt->getDecl()->getNameAsString();
            if (name == "t_u8" || name == "t_u16") {
                return true;
            }
            qt = tdt->desugar();
            continue;
        }
        if (const auto *et = llvm::dyn_cast<clang::ElaboratedType>(tp)) {
            qt = et->getNamedType();
            continue;
        }
        if (const auto *pt = llvm::dyn_cast<clang::ParenType>(tp)) {
            qt = pt->getInnerType();
            continue;
        }
        if (const auto *at = llvm::dyn_cast<clang::AttributedType>(tp)) {
            qt = at->getModifiedType();
            continue;
        }
        if (const auto *toe = llvm::dyn_cast<clang::TypeOfExprType>(tp)) {
            if (const clang::Expr *ue = toe->getUnderlyingExpr()) {
                qt = ue->getType();
            } else {
                qt = toe->desugar();
            }
            continue;
        }
        if (const auto *tot = llvm::dyn_cast<clang::TypeOfType>(tp)) {
            qt = tot->desugar();
            continue;
        }
        break;
    }
    return !qt.isNull() && qt.getCanonicalType()->isEnumeralType();
}

static bool containsBareUnionType(const clang::ASTContext &ast,
                                  clang::QualType qt,
                                  const clang::RecordDecl *&outUnion) {
    for (int depth = 0; depth < 32 && !qt.isNull(); ++depth) {
        if (const clang::RecordDecl *u = peelUnionRecord(qt)) {
            outUnion = u;
            return true;
        }
        if (const clang::PointerType *pt = qt->getAs<clang::PointerType>()) {
            qt = pt->getPointeeType();
            continue;
        }
        if (const clang::ArrayType *at = ast.getAsArrayType(qt)) {
            qt = at->getElementType();
            continue;
        }
        break;
    }
    return false;
}

static std::string recordDisplayName(const clang::RecordDecl *rd) {
    if (!rd) return "<anonymous>";
    std::string n = rd->getNameAsString();
    if (!n.empty()) return n;
    if (const clang::TypedefNameDecl *td = rd->getTypedefNameForAnonDecl()) {
        std::string tn = td->getNameAsString();
        if (!tn.empty()) return tn;
    }
    return "<anonymous>";
}

static std::string ptrKey(const void *p) {
    char buf[32];
    std::snprintf(buf, sizeof(buf), "%llx",
                  static_cast<unsigned long long>(reinterpret_cast<uintptr_t>(p)));
    return std::string(buf);
}

static const clang::Expr *stripTagExpr(const clang::Expr *e) {
    while (e) {
        if (const auto *pe = llvm::dyn_cast<clang::ParenExpr>(e)) {
            e = pe->getSubExpr();
        } else if (const auto *ewc = llvm::dyn_cast<clang::ExprWithCleanups>(e)) {
            e = ewc->getSubExpr();
        } else if (const auto *ice = llvm::dyn_cast<clang::ImplicitCastExpr>(e)) {
            clang::CastKind ck = ice->getCastKind();
            if (ck == clang::CK_LValueToRValue ||
                ck == clang::CK_NoOp ||
                ck == clang::CK_IntegralCast ||
                ck == clang::CK_ArrayToPointerDecay) {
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

static std::string indexExprKey(const clang::Expr *e) {
    e = stripTagExpr(e);
    if (!e) return "";
    if (const auto *il = llvm::dyn_cast<clang::IntegerLiteral>(e)) {
        return "lit:" + std::to_string(il->getValue().getZExtValue());
    }
    if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
        if (dre->getDecl()) {
            return "var:" + ptrKey(dre->getDecl()->getCanonicalDecl());
        }
    }
    return "";
}

static std::string buildOwnerKey(const clang::Expr *e, std::string &displayName);

static std::string buildArrowBaseKey(const clang::Expr *base, std::string &displayName) {
    const clang::Expr *stripped = stripTagExpr(base);
    if (!stripped) return "";
    if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(stripped)) {
        if (uo->getOpcode() == clang::UO_AddrOf) {
            return buildOwnerKey(uo->getSubExpr(), displayName);
        }
    }
    std::string subDisp;
    std::string subKey = buildOwnerKey(stripped, subDisp);
    if (subKey.empty()) return "";
    displayName = subDisp;
    return "*(" + subKey + ")";
}

static std::string buildOwnerKey(const clang::Expr *e, std::string &displayName) {
    e = stripTagExpr(e);
    if (!e) return "";
    if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
        if (!dre->getDecl()) return "";
        displayName = dre->getDecl()->getNameAsString();
        return "v:" + ptrKey(dre->getDecl()->getCanonicalDecl());
    }
    if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(e)) {
        if (uo->getOpcode() == clang::UO_Deref) {
            std::string subDisp;
            std::string subKey = buildOwnerKey(uo->getSubExpr(), subDisp);
            if (subKey.empty()) return "";
            displayName = "*" + subDisp;
            return "*(" + subKey + ")";
        }
        return "";
    }
    if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(e)) {
        const auto *fd = llvm::dyn_cast_or_null<clang::FieldDecl>(me->getMemberDecl());
        if (!fd) return "";
        std::string baseDisp;
        std::string baseKey = me->isArrow()
            ? buildArrowBaseKey(me->getBase(), baseDisp)
            : buildOwnerKey(me->getBase(), baseDisp);
        if (baseKey.empty()) return "";
        displayName = baseDisp + (me->isArrow() ? "->" : ".") + fd->getNameAsString();
        return baseKey + "." + ptrKey(fd->getCanonicalDecl());
    }
    if (const auto *ase = llvm::dyn_cast<clang::ArraySubscriptExpr>(e)) {
        std::string baseDisp;
        std::string baseKey = buildOwnerKey(ase->getBase(), baseDisp);
        std::string idxKey = indexExprKey(ase->getIdx());
        if (baseKey.empty() || idxKey.empty()) return "";
        displayName = baseDisp + "[...]";
        return baseKey + "[" + idxKey + "]";
    }
    return "";
}

class TaggedUnionDeclCollector : public clang::RecursiveASTVisitor<TaggedUnionDeclCollector> {
public:
    std::vector<const clang::RecordDecl *> structs;
    std::vector<const clang::RecordDecl *> unions;
    std::vector<const clang::FieldDecl *> fields;
    std::vector<const clang::VarDecl *> vars;
    std::vector<const clang::FunctionDecl *> funcs;

    bool VisitRecordDecl(clang::RecordDecl *rd) {
        if (!rd || !rd->isCompleteDefinition() || rd->isImplicit()) {
            return true;
        }
        if (rd->isStruct()) {
            structs.push_back(rd);
        } else if (rd->isUnion()) {
            unions.push_back(rd);
        }
        return true;
    }

    bool VisitFieldDecl(clang::FieldDecl *fd) {
        if (fd && !fd->isImplicit()) {
            fields.push_back(fd);
        }
        return true;
    }

    bool VisitVarDecl(clang::VarDecl *vd) {
        if (vd && !vd->isImplicit()) {
            vars.push_back(vd);
        }
        return true;
    }

    bool VisitFunctionDecl(clang::FunctionDecl *fd) {
        if (fd && !fd->isImplicit()) {
            funcs.push_back(fd);
        }
        return true;
    }
};

class TaggedUnionFnChecker {
public:
    TaggedUnionFnChecker(Misra25Ctx &ctx,
                         const std::map<const clang::RecordDecl *, TaggedStructInfo> &taggedStructs)
        : Ctx_(ctx), SM_(ctx.ast.getSourceManager()), TaggedStructs_(taggedStructs) {}

    void run(const clang::Stmt *body) {
        walkStmt(body);
    }

private:
    Misra25Ctx &Ctx_;
    const clang::SourceManager &SM_;
    const std::map<const clang::RecordDecl *, TaggedStructInfo> &TaggedStructs_;

    // Active tag guards (tagKey -> nesting depth).
    std::map<std::string, int> ActiveGuards_;
    // Single-assignment local aliases: local VarDecl* -> tagKey.
    std::map<const clang::VarDecl *, std::string> TagAliases_;

    struct BlockStoreCtx {
        // tagKey -> direct statement indices where tagKey is assigned.
        std::map<std::string, std::vector<size_t>> tagStores;
        // Sorted indices of control-flow barriers inside this CompoundStmt.
        std::vector<size_t> barriers;
        size_t currentIdx = 0;
        bool atDirectStmt = false;
    };
    std::vector<BlockStoreCtx> BlockStack_;

    struct MatchedPayload {
        TaggedStructInfo info;
        std::string ownerKey;
        std::string ownerDisp;
        std::string tagKey;
        clang::SourceLocation loc;
    };

    bool matchTaggedMember(const clang::MemberExpr *me,
                           TaggedStructInfo &outInfo,
                           std::string &outOwnerKey,
                           std::string &outOwnerDisp,
                           bool &outIsTag,
                           bool &outIsUnion) const {
        if (!me) return false;
        const auto *fd = llvm::dyn_cast_or_null<clang::FieldDecl>(me->getMemberDecl());
        if (!fd) return false;
        const clang::RecordDecl *parent = canonDef(fd->getParent());
        auto it = TaggedStructs_.find(parent);
        if (it == TaggedStructs_.end()) return false;
        outInfo = it->second;
        outOwnerKey = me->isArrow()
            ? buildArrowBaseKey(me->getBase(), outOwnerDisp)
            : buildOwnerKey(me->getBase(), outOwnerDisp);
        outIsTag = (fd->getCanonicalDecl() == outInfo.tagField->getCanonicalDecl());
        outIsUnion = (fd->getCanonicalDecl() == outInfo.unionField->getCanonicalDecl());
        return outIsTag || outIsUnion;
    }

    std::string makeTagKey(const std::string &ownerKey, const clang::FieldDecl *tagField) const {
        if (ownerKey.empty() || !tagField) return "";
        return ownerKey + "#" + ptrKey(tagField->getCanonicalDecl());
    }

    // Match an expression that directly names a variant's tag (or a local alias).
    std::string matchTagExpr(const clang::Expr *e) const {
        e = stripTagExpr(e);
        if (!e) return "";
        if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(e)) {
            TaggedStructInfo info;
            std::string ownerKey, ownerDisp;
            bool isTag = false, isUnion = false;
            if (matchTaggedMember(me, info, ownerKey, ownerDisp, isTag, isUnion) && isTag) {
                return makeTagKey(ownerKey, info.tagField);
            }
        }
        if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
            if (const auto *vd = llvm::dyn_cast_or_null<clang::VarDecl>(dre->getDecl())) {
                auto it = TagAliases_.find(vd->getCanonicalDecl());
                if (it != TagAliases_.end()) {
                    return it->second;
                }
            }
        }
        return "";
    }

    // Match an lvalue expression that accesses a member inside a tagged-union
    // payload (e.g. s.u.m, p->u.m, s.u.sub.x, s.u.arr[i]).
    bool matchPayloadAccess(const clang::Expr *e, MatchedPayload &out) const {
        const clang::Expr *cur = stripLValueWrappers(e);
        while (cur) {
            cur = stripLValueWrappers(cur);
            if (!cur) return false;
            if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(cur)) {
                const auto *fd = llvm::dyn_cast_or_null<clang::FieldDecl>(me->getMemberDecl());
                if (fd && fd->getParent() && fd->getParent()->isUnion()) {
                    const clang::Expr *base = stripLValueWrappers(me->getBase());
                    if (const auto *outerME = llvm::dyn_cast_or_null<clang::MemberExpr>(base)) {
                        TaggedStructInfo info;
                        std::string ownerKey, ownerDisp;
                        bool isTag = false, isUnion = false;
                        if (matchTaggedMember(outerME, info, ownerKey, ownerDisp, isTag, isUnion) &&
                            isUnion) {
                            out.info = info;
                            out.ownerKey = ownerKey;
                            out.ownerDisp = ownerDisp.empty() ? recordDisplayName(info.structDecl) : ownerDisp;
                            out.tagKey = makeTagKey(ownerKey, info.tagField);
                            out.loc = me->getMemberLoc().isValid() ? me->getMemberLoc() : me->getExprLoc();
                            return true;
                        }
                    }
                    return false;
                }
                if (me->isArrow()) return false;
                cur = me->getBase();
            } else if (const auto *ase = llvm::dyn_cast<clang::ArraySubscriptExpr>(cur)) {
                cur = ase->getBase();
            } else {
                return false;
            }
        }
        return false;
    }

    // Match a direct tag assignment LHS (s.tag = ... or p->tag = ...).
    std::string matchTagStoreTarget(const clang::Expr *lhs) const {
        const clang::Expr *e = stripLValueWrappers(lhs);
        if (const auto *me = llvm::dyn_cast_or_null<clang::MemberExpr>(e)) {
            TaggedStructInfo info;
            std::string ownerKey, ownerDisp;
            bool isTag = false, isUnion = false;
            if (matchTaggedMember(me, info, ownerKey, ownerDisp, isTag, isUnion) && isTag) {
                return makeTagKey(ownerKey, info.tagField);
            }
        }
        return "";
    }

    void extractGuardsForBranch(const clang::Expr *cond,
                                bool isThenBranch,
                                std::set<std::string> &out) const {
        cond = stripTagExpr(cond);
        if (!cond) return;
        if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(cond)) {
            if (uo->getOpcode() == clang::UO_LNot) {
                extractGuardsForBranch(uo->getSubExpr(), !isThenBranch, out);
            }
            return;
        }
        if (const auto *bo = llvm::dyn_cast<clang::BinaryOperator>(cond)) {
            clang::BinaryOperatorKind op = bo->getOpcode();
            if (op == clang::BO_LAnd) {
                if (isThenBranch) {
                    extractGuardsForBranch(bo->getLHS(), true, out);
                    extractGuardsForBranch(bo->getRHS(), true, out);
                }
                return;
            }
            if (op == clang::BO_LOr) {
                if (!isThenBranch) {
                    extractGuardsForBranch(bo->getLHS(), false, out);
                    extractGuardsForBranch(bo->getRHS(), false, out);
                }
                return;
            }
            if (op == clang::BO_EQ || op == clang::BO_NE) {
                std::string k = matchTagExpr(bo->getLHS());
                if (k.empty()) {
                    k = matchTagExpr(bo->getRHS());
                }
                if (!k.empty()) {
                    out.insert(k);
                }
                return;
            }
        }
    }

    void pushGuards(const std::set<std::string> &guards) {
        for (const std::string &k : guards) {
            ActiveGuards_[k]++;
        }
    }

    void popGuards(const std::set<std::string> &guards) {
        for (const std::string &k : guards) {
            auto it = ActiveGuards_.find(k);
            if (it != ActiveGuards_.end()) {
                it->second--;
                if (it->second <= 0) {
                    ActiveGuards_.erase(it);
                }
            }
        }
    }

    bool isGuarded(const std::string &tagKey) const {
        if (tagKey.empty()) return false;
        auto it = ActiveGuards_.find(tagKey);
        return it != ActiveGuards_.end() && it->second > 0;
    }

    static bool stmtAlwaysExits(const clang::Stmt *s) {
        if (!s) return false;
        if (llvm::isa<clang::ReturnStmt>(s) ||
            llvm::isa<clang::BreakStmt>(s) ||
            llvm::isa<clang::ContinueStmt>(s) ||
            llvm::isa<clang::GotoStmt>(s)) {
            return true;
        }
        if (const auto *cs = llvm::dyn_cast<clang::CompoundStmt>(s)) {
            for (const clang::Stmt *sub : cs->body()) {
                if (stmtAlwaysExits(sub)) return true;
            }
        }
        if (const auto *as = llvm::dyn_cast<clang::AttributedStmt>(s)) {
            return stmtAlwaysExits(as->getSubStmt());
        }
        return false;
    }

    static bool isBarrierStmt(const clang::Stmt *s) {
        if (!s) return false;
        return llvm::isa<clang::ReturnStmt>(s) ||
               llvm::isa<clang::BreakStmt>(s) ||
               llvm::isa<clang::ContinueStmt>(s) ||
               llvm::isa<clang::GotoStmt>(s) ||
               llvm::isa<clang::CaseStmt>(s) ||
               llvm::isa<clang::DefaultStmt>(s) ||
               llvm::isa<clang::LabelStmt>(s);
    }

    void collectDirectTagStores(const clang::Stmt *s, size_t idx, BlockStoreCtx &bctx) const {
        if (!s) return;
        if (const auto *as = llvm::dyn_cast<clang::AttributedStmt>(s)) {
            collectDirectTagStores(as->getSubStmt(), idx, bctx);
            return;
        }
        if (const auto *cs = llvm::dyn_cast<clang::CaseStmt>(s)) {
            collectDirectTagStores(cs->getSubStmt(), idx, bctx);
            return;
        }
        if (const auto *ds = llvm::dyn_cast<clang::DefaultStmt>(s)) {
            collectDirectTagStores(ds->getSubStmt(), idx, bctx);
            return;
        }
        if (const auto *ls = llvm::dyn_cast<clang::LabelStmt>(s)) {
            collectDirectTagStores(ls->getSubStmt(), idx, bctx);
            return;
        }
        const clang::Expr *e = llvm::dyn_cast<clang::Expr>(s);
        if (!e) return;
        e = stripLValueWrappers(e);
        if (const auto *bo = llvm::dyn_cast_or_null<clang::BinaryOperator>(e)) {
            if (bo->getOpcode() == clang::BO_Assign) {
                std::string tk = matchTagStoreTarget(bo->getLHS());
                if (!tk.empty()) {
                    bctx.tagStores[tk].push_back(idx);
                }
            }
        }
    }

    bool hasPairedTagStore(const std::string &tagKey) const {
        if (tagKey.empty() || BlockStack_.empty()) return false;
        const BlockStoreCtx &bctx = BlockStack_.back();
        if (!bctx.atDirectStmt) return false;
        auto it = bctx.tagStores.find(tagKey);
        if (it == bctx.tagStores.end()) return false;
        size_t cur = bctx.currentIdx;
        for (size_t tIdx : it->second) {
            size_t lo = (cur < tIdx) ? cur : tIdx;
            size_t hi = (cur < tIdx) ? tIdx : cur;
            bool blocked = false;
            for (size_t b : bctx.barriers) {
                if (b > lo && b < hi) {
                    blocked = true;
                    break;
                }
                // A case/default/label at hi starts a new section unless cur == hi.
                if (b == hi && lo < hi) {
                    blocked = true;
                    break;
                }
            }
            if (!blocked) {
                return true;
            }
        }
        return false;
    }

    void invalidateAliasesForVar(const clang::VarDecl *vd) {
        if (!vd) return;
        TagAliases_.erase(vd->getCanonicalDecl());
    }

    void invalidateAliasesForTag(const std::string &tagKey) {
        if (tagKey.empty()) return;
        for (auto it = TagAliases_.begin(); it != TagAliases_.end(); ) {
            if (it->second == tagKey) {
                it = TagAliases_.erase(it);
            } else {
                ++it;
            }
        }
    }

    void reportRead(const MatchedPayload &mp) {
        if (!Ctx_.locInSlice(mp.loc)) return;
        Ctx_.addM25Diag(
            kTaggedUnionRuleID,
            mp.loc,
            "Union payload member in '" + mp.ownerDisp +
                "' read without an enclosing switch or if test on its tag.",
            kTaggedUnionReadHint);
    }

    void reportMissingTagStore(const MatchedPayload &mp) {
        if (!Ctx_.locInSlice(mp.loc)) return;
        Ctx_.addM25Diag(
            kTaggedUnionRuleID,
            mp.loc,
            "Union payload member store in '" + mp.ownerDisp +
                "' is missing an accompanying tag store in the same block.",
            kTaggedUnionStoreHint);
    }

    void checkDirectPayloadStore(const clang::BinaryOperator *bo, const MatchedPayload &mp) {
        // Walk RHS first (still evaluated in current guard context).
        bool savedDirect = !BlockStack_.empty() && BlockStack_.back().atDirectStmt;
        if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = false;
        walkExpr(bo->getRHS());
        if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = savedDirect;

        if (!hasPairedTagStore(mp.tagKey)) {
            reportMissingTagStore(mp);
        }
    }

    void checkTaggedInitList(const clang::VarDecl *vd, const clang::InitListExpr *ile) {
        if (!vd || !ile) return;
        const clang::RecordDecl *sd = nullptr;
        if (const clang::RecordType *rt = vd->getType()->getAsStructureType()) {
            sd = canonDef(rt->getDecl());
        }
        if (!sd) return;
        auto it = TaggedStructs_.find(sd);
        if (it == TaggedStructs_.end()) return;
        const TaggedStructInfo &info = it->second;
        const clang::InitListExpr *syn = ile->isSyntacticForm() ? ile : ile->getSyntacticForm();
        if (!syn) return;
        bool hasDesignated = false;
        bool setsTag = false;
        bool setsUnion = false;
        clang::SourceLocation unionInitLoc = ile->getBeginLoc();
        for (unsigned i = 0; i < syn->getNumInits(); ++i) {
            const clang::Expr *elem = syn->getInit(i);
            if (const auto *die = llvm::dyn_cast_or_null<clang::DesignatedInitExpr>(elem)) {
                hasDesignated = true;
                if (die->size() > 0) {
                    const clang::DesignatedInitExpr::Designator *des = die->getDesignator(0);
                    if (des && des->isFieldDesignator() && des->getFieldDecl()) {
                        const clang::FieldDecl *f = des->getFieldDecl()->getCanonicalDecl();
                        if (f == info.tagField->getCanonicalDecl()) {
                            setsTag = true;
                        } else if (f == info.unionField->getCanonicalDecl()) {
                            setsUnion = true;
                            unionInitLoc = die->getBeginLoc();
                        }
                    }
                }
            }
        }
        if (hasDesignated && setsUnion && !setsTag && Ctx_.locInSlice(unionInitLoc)) {
            Ctx_.addM25Diag(
                kTaggedUnionRuleID,
                unionInitLoc,
                "Union payload initializer in '" + vd->getNameAsString() +
                    "' is missing an accompanying tag initializer.",
                kTaggedUnionStoreHint);
        }
    }

    void walkExpr(const clang::Expr *e) {
        if (!e) return;
        // Skip unevaluated sizeof / _Alignof operands.
        if (llvm::isa<clang::UnaryExprOrTypeTraitExpr>(e)) {
            return;
        }
        // C11/C23 _Generic: only the selected result expression is evaluated.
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
                // Invalidate tag aliases if a local var or tag field is assigned.
                if (const auto *dre = llvm::dyn_cast_or_null<clang::DeclRefExpr>(
                        stripLValueWrappers(bo->getLHS()))) {
                    if (const auto *vd = llvm::dyn_cast_or_null<clang::VarDecl>(dre->getDecl())) {
                        invalidateAliasesForVar(vd);
                    }
                }
                std::string tk = matchTagStoreTarget(bo->getLHS());
                if (!tk.empty()) {
                    invalidateAliasesForTag(tk);
                }
                // Direct payload member store (s.u.m = rhs): rule (c).
                MatchedPayload mp;
                if (matchPayloadAccess(bo->getLHS(), mp)) {
                    checkDirectPayloadStore(bo, mp);
                    return;
                }
                // Direct whole-payload-union store (s.u = ...): also check RHS + paired tag store.
                if (const auto *lhsME = llvm::dyn_cast_or_null<clang::MemberExpr>(
                        stripLValueWrappers(bo->getLHS()))) {
                    TaggedStructInfo info;
                    std::string ownerKey, ownerDisp;
                    bool isTag = false, isUnion = false;
                    if (matchTaggedMember(lhsME, info, ownerKey, ownerDisp, isTag, isUnion) &&
                        isUnion) {
                        mp.info = info;
                        mp.ownerKey = ownerKey;
                        mp.ownerDisp = ownerDisp.empty() ? recordDisplayName(info.structDecl) : ownerDisp;
                        mp.tagKey = makeTagKey(ownerKey, info.tagField);
                        mp.loc = lhsME->getMemberLoc().isValid() ? lhsME->getMemberLoc() : lhsME->getExprLoc();
                        checkDirectPayloadStore(bo, mp);
                        return;
                    }
                }
                bool savedDirect = !BlockStack_.empty() && BlockStack_.back().atDirectStmt;
                if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = false;
                walkExpr(bo->getLHS());
                walkExpr(bo->getRHS());
                if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = savedDirect;
                return;
            }
            // Non-direct subexpressions clear atDirectStmt.
            bool savedDirect = !BlockStack_.empty() && BlockStack_.back().atDirectStmt;
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = false;
            walkExpr(bo->getLHS());
            walkExpr(bo->getRHS());
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = savedDirect;
            return;
        }
        if (const auto *co = llvm::dyn_cast<clang::ConditionalOperator>(e)) {
            bool savedDirect = !BlockStack_.empty() && BlockStack_.back().atDirectStmt;
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = false;
            walkExpr(co->getCond());
            std::set<std::string> thenG, elseG;
            extractGuardsForBranch(co->getCond(), true, thenG);
            extractGuardsForBranch(co->getCond(), false, elseG);
            pushGuards(thenG);
            walkExpr(co->getTrueExpr());
            popGuards(thenG);
            pushGuards(elseG);
            walkExpr(co->getFalseExpr());
            popGuards(elseG);
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = savedDirect;
            return;
        }
        if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(e)) {
            if (uo->getOpcode() == clang::UO_AddrOf) {
                const clang::Expr *sub = stripLValueWrappers(uo->getSubExpr());
                if (const auto *dre = llvm::dyn_cast_or_null<clang::DeclRefExpr>(sub)) {
                    if (const auto *vd = llvm::dyn_cast_or_null<clang::VarDecl>(dre->getDecl())) {
                        invalidateAliasesForVar(vd);
                    }
                }
                // Taking the address of the bare payload union (&s.u or &p->u) is forbidden.
                if (const auto *me = llvm::dyn_cast_or_null<clang::MemberExpr>(sub)) {
                    TaggedStructInfo info;
                    std::string ownerKey, ownerDisp;
                    bool isTag = false, isUnion = false;
                    if (matchTaggedMember(me, info, ownerKey, ownerDisp, isTag, isUnion) &&
                        isUnion) {
                        clang::SourceLocation loc = uo->getOperatorLoc().isValid()
                            ? uo->getOperatorLoc() : me->getMemberLoc();
                        if (Ctx_.locInSlice(loc)) {
                            std::string disp = ownerDisp.empty()
                                ? recordDisplayName(info.structDecl) : ownerDisp;
                            Ctx_.addM25Diag(
                                kTaggedUnionRuleID,
                                loc,
                                "Taking address of bare payload union in '" + disp +
                                    "' is forbidden in Tier 0; pass a pointer to the tagged-variant struct.",
                                kTaggedUnionDeclHint);
                        }
                        return;
                    }
                }
            }
            bool savedDirect = !BlockStack_.empty() && BlockStack_.back().atDirectStmt;
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = false;
            walkExpr(uo->getSubExpr());
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = savedDirect;
            return;
        }
        if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(e)) {
            const auto *fd = llvm::dyn_cast_or_null<clang::FieldDecl>(me->getMemberDecl());
            if (fd && fd->getParent() && fd->getParent()->isUnion()) {
                // Skip system-header unions (e.g. Watcom union INTPACK in <dos.h>).
                const clang::RecordDecl *ud = canonDef(fd->getParent());
                if (ud && SM_.isInSystemHeader(ud->getLocation())) {
                    walkExpr(me->getBase());
                    return;
                }
                MatchedPayload mp;
                if (matchPayloadAccess(me, mp)) {
                    if (!isGuarded(mp.tagKey)) {
                        reportRead(mp);
                    }
                    // Walk the struct owner base for nested expressions (e.g. array index).
                    if (const auto *outerME = llvm::dyn_cast_or_null<clang::MemberExpr>(
                            stripLValueWrappers(me->getBase()))) {
                        walkExpr(outerME->getBase());
                    }
                    return;
                }
                // Access into a non-tagged union (if not already flagged at RecordDecl in this file).
                walkExpr(me->getBase());
                return;
            }
            walkExpr(me->getBase());
            return;
        }
        if (const auto *call = llvm::dyn_cast<clang::CallExpr>(e)) {
            bool savedDirect = !BlockStack_.empty() && BlockStack_.back().atDirectStmt;
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = false;
            walkExpr(call->getCallee());
            for (const clang::Expr *arg : call->arguments()) {
                // Passing a bare payload union by value (foo(s.u)) is forbidden.
                const clang::RecordDecl *uDecl = nullptr;
                if (arg && containsBareUnionType(Ctx_.ast, arg->getType(), uDecl) &&
                    !SM_.isInSystemHeader(uDecl->getLocation())) {
                    clang::SourceLocation loc = arg->getExprLoc();
                    if (Ctx_.locInSlice(loc)) {
                        Ctx_.addM25Diag(
                            kTaggedUnionRuleID,
                            loc,
                            "Passing bare union '" + recordDisplayName(uDecl) +
                                "' as an argument is forbidden in Tier 0; pass the tagged-variant struct.",
                            kTaggedUnionDeclHint);
                    }
                }
                walkExpr(arg);
            }
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = savedDirect;
            return;
        }
        if (const auto *ile = llvm::dyn_cast<clang::InitListExpr>(e)) {
            bool savedDirect = !BlockStack_.empty() && BlockStack_.back().atDirectStmt;
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = false;
            for (unsigned i = 0; i < ile->getNumInits(); ++i) {
                walkExpr(ile->getInit(i));
            }
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = savedDirect;
            return;
        }
        if (const auto *cle = llvm::dyn_cast<clang::CompoundLiteralExpr>(e)) {
            walkExpr(cle->getInitializer());
            return;
        }
        // Generic child walk for other expressions (subscripts, stmt exprs, etc.).
        bool savedDirect = !BlockStack_.empty() && BlockStack_.back().atDirectStmt;
        if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = false;
        for (const clang::Stmt *child : e->children()) {
            if (const auto *ce = llvm::dyn_cast_or_null<clang::Expr>(child)) {
                walkExpr(ce);
            } else if (child) {
                walkStmt(child);
            }
        }
        if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = savedDirect;
    }

    void walkSwitchBody(const clang::Stmt *body, const std::string &switchTagKey) {
        if (!body) return;
        if (const auto *cs = llvm::dyn_cast<clang::CompoundStmt>(body)) {
            // Pre-scan for direct tag stores and barriers in this switch compound stmt.
            BlockStoreCtx bctx;
            std::vector<const clang::Stmt *> stmts(cs->body_begin(), cs->body_end());
            for (size_t i = 0; i < stmts.size(); ++i) {
                if (isBarrierStmt(stmts[i])) {
                    bctx.barriers.push_back(i);
                }
                collectDirectTagStores(stmts[i], i, bctx);
            }
            BlockStack_.push_back(std::move(bctx));

            bool inCase = false;
            std::set<std::string> swGuard;
            if (!switchTagKey.empty()) {
                swGuard.insert(switchTagKey);
            }
            for (size_t i = 0; i < stmts.size(); ++i) {
                const clang::Stmt *st = stmts[i];
                if (llvm::isa<clang::CaseStmt>(st)) {
                    if (!inCase && !swGuard.empty()) {
                        pushGuards(swGuard);
                    }
                    inCase = true;
                } else if (llvm::isa<clang::DefaultStmt>(st)) {
                    if (inCase && !swGuard.empty()) {
                        popGuards(swGuard);
                    }
                    inCase = false;
                }
                BlockStack_.back().currentIdx = i;
                BlockStack_.back().atDirectStmt = true;
                walkStmt(st);
            }
            if (inCase && !swGuard.empty()) {
                popGuards(swGuard);
            }
            BlockStack_.pop_back();
            return;
        }
        // Single-statement switch body (no braces).
        if (llvm::isa<clang::CaseStmt>(body) && !switchTagKey.empty()) {
            std::set<std::string> swGuard{switchTagKey};
            pushGuards(swGuard);
            walkStmt(body);
            popGuards(swGuard);
            return;
        }
        walkStmt(body);
    }

    void walkStmt(const clang::Stmt *s) {
        if (!s) return;
        if (const auto *cs = llvm::dyn_cast<clang::CompoundStmt>(s)) {
            BlockStoreCtx bctx;
            std::vector<const clang::Stmt *> stmts(cs->body_begin(), cs->body_end());
            for (size_t i = 0; i < stmts.size(); ++i) {
                if (isBarrierStmt(stmts[i])) {
                    bctx.barriers.push_back(i);
                }
                collectDirectTagStores(stmts[i], i, bctx);
            }
            BlockStack_.push_back(std::move(bctx));
            std::set<std::string> earlyExitGuards;
            for (size_t i = 0; i < stmts.size(); ++i) {
                const clang::Stmt *st = stmts[i];
                BlockStack_.back().currentIdx = i;
                BlockStack_.back().atDirectStmt = true;
                walkStmt(st);
                // Early-exit guard: if (cond) { return/break/continue/goto; } with no else.
                if (const auto *ifs = llvm::dyn_cast<clang::IfStmt>(st)) {
                    if (ifs->getElse() == nullptr && stmtAlwaysExits(ifs->getThen())) {
                        std::set<std::string> fallthroughG;
                        extractGuardsForBranch(ifs->getCond(), false, fallthroughG);
                        for (const std::string &gk : fallthroughG) {
                            if (earlyExitGuards.insert(gk).second) {
                                ActiveGuards_[gk]++;
                            }
                        }
                    }
                }
            }
            popGuards(earlyExitGuards);
            BlockStack_.pop_back();
            return;
        }
        if (const auto *ds = llvm::dyn_cast<clang::DeclStmt>(s)) {
            bool savedDirect = !BlockStack_.empty() && BlockStack_.back().atDirectStmt;
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = false;
            for (const clang::Decl *d : ds->decls()) {
                if (const auto *vd = llvm::dyn_cast<clang::VarDecl>(d)) {
                    if (const clang::Expr *init = vd->getInit()) {
                        if (const auto *ile = llvm::dyn_cast<clang::InitListExpr>(
                                stripLValueWrappers(init))) {
                            checkTaggedInitList(vd, ile);
                        }
                        std::string tk = matchTagExpr(init);
                        if (!tk.empty()) {
                            TagAliases_[vd->getCanonicalDecl()] = tk;
                        }
                        walkExpr(init);
                    }
                }
            }
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = savedDirect;
            return;
        }
        if (const auto *sw = llvm::dyn_cast<clang::SwitchStmt>(s)) {
            bool savedDirect = !BlockStack_.empty() && BlockStack_.back().atDirectStmt;
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = false;
            if (sw->getInit()) walkStmt(sw->getInit());
            walkExpr(sw->getCond());
            std::string swTag = matchTagExpr(sw->getCond());
            walkSwitchBody(sw->getBody(), swTag);
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = savedDirect;
            return;
        }
        if (const auto *ifs = llvm::dyn_cast<clang::IfStmt>(s)) {
            bool savedDirect = !BlockStack_.empty() && BlockStack_.back().atDirectStmt;
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = false;
            if (ifs->getInit()) walkStmt(ifs->getInit());
            walkExpr(ifs->getCond());
            std::set<std::string> thenG, elseG;
            extractGuardsForBranch(ifs->getCond(), true, thenG);
            extractGuardsForBranch(ifs->getCond(), false, elseG);
            pushGuards(thenG);
            walkStmt(ifs->getThen());
            popGuards(thenG);
            if (ifs->getElse()) {
                pushGuards(elseG);
                walkStmt(ifs->getElse());
                popGuards(elseG);
            }
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = savedDirect;
            return;
        }
        if (const auto *cs = llvm::dyn_cast<clang::CaseStmt>(s)) {
            walkStmt(cs->getSubStmt());
            return;
        }
        if (const auto *ds = llvm::dyn_cast<clang::DefaultStmt>(s)) {
            walkStmt(ds->getSubStmt());
            return;
        }
        if (const auto *ls = llvm::dyn_cast<clang::LabelStmt>(s)) {
            walkStmt(ls->getSubStmt());
            return;
        }
        if (const auto *as = llvm::dyn_cast<clang::AttributedStmt>(s)) {
            walkStmt(as->getSubStmt());
            return;
        }
        if (const auto *ws = llvm::dyn_cast<clang::WhileStmt>(s)) {
            bool savedDirect = !BlockStack_.empty() && BlockStack_.back().atDirectStmt;
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = false;
            walkExpr(ws->getCond());
            walkStmt(ws->getBody());
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = savedDirect;
            return;
        }
        if (const auto *ds = llvm::dyn_cast<clang::DoStmt>(s)) {
            bool savedDirect = !BlockStack_.empty() && BlockStack_.back().atDirectStmt;
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = false;
            walkStmt(ds->getBody());
            walkExpr(ds->getCond());
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = savedDirect;
            return;
        }
        if (const auto *fs = llvm::dyn_cast<clang::ForStmt>(s)) {
            bool savedDirect = !BlockStack_.empty() && BlockStack_.back().atDirectStmt;
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = false;
            walkStmt(fs->getInit());
            walkExpr(fs->getCond());
            walkStmt(fs->getBody());
            walkExpr(fs->getInc());
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = savedDirect;
            return;
        }
        if (const auto *rs = llvm::dyn_cast<clang::ReturnStmt>(s)) {
            bool savedDirect = !BlockStack_.empty() && BlockStack_.back().atDirectStmt;
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = false;
            walkExpr(rs->getRetValue());
            if (!BlockStack_.empty()) BlockStack_.back().atDirectStmt = savedDirect;
            return;
        }
        if (const auto *e = llvm::dyn_cast<clang::Expr>(s)) {
            walkExpr(e);
            return;
        }
    }
};

} // namespace

static void checkTaggedUnion(Misra25Ctx &ctx) {
    const clang::SourceManager &SM = ctx.ast.getSourceManager();
    TaggedUnionDeclCollector col;
    col.TraverseDecl(ctx.ast.getTranslationUnitDecl());

    std::map<const clang::RecordDecl *, TaggedStructInfo> taggedStructs;
    std::set<const clang::RecordDecl *> allowedPayloadUnions;
    std::set<const clang::FieldDecl *> allowedUnionFields;
    std::set<const clang::RecordDecl *> reportedUnions;

    // 1. Identify valid tagged-variant structs:
    //    field[0] = non-bitfield enum or t_u8/t_u16 tag;
    //    field[1] = union with no bit-fields;
    //    no other field is a bare union (or pointer/array of union).
    for (const clang::RecordDecl *sd : col.structs) {
        std::vector<const clang::FieldDecl *> fields(sd->field_begin(), sd->field_end());
        if (fields.size() < 2) {
            continue;
        }
        const clang::RecordDecl *ud = peelUnionRecord(fields[1]->getType());
        if (!ud) {
            continue;
        }
        if (fields[0]->isBitField() || !isValidTagType(fields[0]->getType())) {
            continue;
        }
        bool otherUnionField = false;
        for (size_t i = 0; i < fields.size(); ++i) {
            if (i == 1) continue;
            const clang::RecordDecl *tmpU = nullptr;
            if (containsBareUnionType(ctx.ast, fields[i]->getType(), tmpU)) {
                otherUnionField = true;
                break;
            }
        }
        if (otherUnionField) {
            continue;
        }
        // Check that the payload union contains no bit-fields (Rule 6.3).
        bool hasBitField = false;
        const clang::RecordDecl *udDef = ud->getDefinition();
        if (udDef) {
            for (const clang::FieldDecl *uf : udDef->fields()) {
                if (uf->isBitField()) {
                    hasBitField = true;
                    if (!SM.isInSystemHeader(uf->getLocation()) &&
                        ctx.locInSlice(uf->getLocation())) {
                        ctx.addM25Diag(
                            kTaggedUnionRuleID,
                            uf->getLocation(),
                            "Union bit-field '" + uf->getNameAsString() +
                                "' in '" + recordDisplayName(sd) +
                                "' is forbidden in a tagged-variant payload.",
                            kTaggedUnionDeclHint);
                        reportedUnions.insert(canonDef(ud));
                    }
                }
            }
        }
        if (hasBitField) {
            continue;
        }
        TaggedStructInfo info;
        info.structDecl = canonDef(sd);
        info.tagField = fields[0]->getCanonicalDecl();
        info.unionField = fields[1]->getCanonicalDecl();
        info.unionDecl = canonDef(ud);
        taggedStructs[info.structDecl] = info;
        allowedPayloadUnions.insert(info.unionDecl);
        allowedUnionFields.insert(info.unionField);
    }

    // 2. Report any union RecordDecl not acting as a valid tagged-variant payload.
    for (const clang::RecordDecl *ud : col.unions) {
        const clang::RecordDecl *cu = canonDef(ud);
        if (SM.isInSystemHeader(ud->getLocation()) || !ctx.locInSlice(ud->getLocation())) {
            continue;
        }
        if (allowedPayloadUnions.count(cu) != 0 || reportedUnions.count(cu) != 0) {
            continue;
        }
        reportedUnions.insert(cu);
        std::string name = recordDisplayName(ud);
        if (name == "<anonymous>") {
            if (const auto *parentRD = llvm::dyn_cast_or_null<clang::RecordDecl>(ud->getDeclContext())) {
                name = recordDisplayName(parentRD);
            }
        }
        ctx.addM25Diag(
            kTaggedUnionRuleID,
            ud->getLocation(),
            "Untagged or standalone union '" + name +
                "' is forbidden in Tier 0; use a tagged-variant struct.",
            kTaggedUnionDeclHint);
    }

    // 3. Report standalone union variables, parameters, return types, and invalid union fields.
    for (const clang::FieldDecl *fd : col.fields) {
        if (allowedUnionFields.count(fd->getCanonicalDecl()) != 0) {
            continue;
        }
        if (SM.isInSystemHeader(fd->getLocation()) || !ctx.locInSlice(fd->getLocation())) {
            continue;
        }
        const clang::RecordDecl *uDecl = nullptr;
        if (!containsBareUnionType(ctx.ast, fd->getType(), uDecl)) {
            continue;
        }
        if (SM.isInSystemHeader(uDecl->getLocation())) {
            continue;
        }
        // Avoid duplicating a finding already emitted for an inline anonymous union in the same struct.
        if (peelUnionRecord(fd->getType()) != nullptr &&
            reportedUnions.count(uDecl) != 0 &&
            uDecl->getDeclContext() == fd->getParent()) {
            continue;
        }
        ctx.addM25Diag(
            kTaggedUnionRuleID,
            fd->getLocation(),
            "Standalone union field '" + fd->getNameAsString() +
                "' is forbidden in Tier 0; place the union as the second field after an enum or t_u8/t_u16 tag.",
            kTaggedUnionDeclHint);
    }

    for (const clang::VarDecl *vd : col.vars) {
        if (SM.isInSystemHeader(vd->getLocation()) || !ctx.locInSlice(vd->getLocation())) {
            continue;
        }
        const clang::RecordDecl *uDecl = nullptr;
        if (!containsBareUnionType(ctx.ast, vd->getType(), uDecl)) {
            continue;
        }
        if (SM.isInSystemHeader(uDecl->getLocation())) {
            continue;
        }
        ctx.addM25Diag(
            kTaggedUnionRuleID,
            vd->getLocation(),
            "Standalone union object or parameter '" + vd->getNameAsString() +
                "' is forbidden in Tier 0; use a tagged-variant struct.",
            kTaggedUnionDeclHint);
    }

    for (const clang::FunctionDecl *fn : col.funcs) {
        if (SM.isInSystemHeader(fn->getLocation()) || !ctx.locInSlice(fn->getLocation())) {
            continue;
        }
        const clang::RecordDecl *uDecl = nullptr;
        if (!containsBareUnionType(ctx.ast, fn->getReturnType(), uDecl)) {
            continue;
        }
        if (SM.isInSystemHeader(uDecl->getLocation())) {
            continue;
        }
        ctx.addM25Diag(
            kTaggedUnionRuleID,
            fn->getLocation(),
            "Function '" + fn->getNameAsString() +
                "' returns a standalone union, which is forbidden in Tier 0; return a tagged-variant struct.",
            kTaggedUnionDeclHint);
    }

    // 4. Check every slice function body for guarded reads (b) and paired tag stores (c).
    for (const clang::FunctionDecl *fd : ctx.functions) {
        if (!fd || !fd->isThisDeclarationADefinition() || fd->isDependentContext()) {
            continue;
        }
        const clang::Stmt *body = fd->getBody();
        if (!body || !ctx.locInSlice(fd->getLocation())) {
            continue;
        }
        TaggedUnionFnChecker checker(ctx, taggedStructs);
        checker.run(body);
    }
}

static const char *const kR182Hint =
    "Replace pointer subtraction with integer array indices or offsets into the same array, "
    "or pass a base pointer and index instead of two independent pointers.";

static const char *const kR183Hint =
    "Replace address ordering with integer array indices or t_pool handles instead of "
    "comparing pointer addresses.";

namespace {

enum class PtrBaseKind {
    Unknown,
    Object,
    Literal,
};

enum class PtrUnknownReason {
    None,
    Parameter,
    CallResult,
    PointerLoad,
    NonPointerCast,
    BranchMerge,
    EscapedVar,
    Reassigned,
    DynamicSubArray,
    Other,
};

struct PtrPathStep {
    bool isIndex = false;
    const clang::FieldDecl *field = nullptr;
    int64_t index = 0;

    bool operator==(const PtrPathStep &o) const {
        return isIndex == o.isIndex && field == o.field && index == o.index;
    }
    bool operator!=(const PtrPathStep &o) const { return !(*this == o); }
    bool operator<(const PtrPathStep &o) const {
        if (isIndex != o.isIndex) return isIndex < o.isIndex;
        if (field != o.field) return std::less<const clang::FieldDecl *>{}(field, o.field);
        return index < o.index;
    }
};

struct PointerBase {
    PtrBaseKind kind = PtrBaseKind::Unknown;
    PtrUnknownReason reason = PtrUnknownReason::Other;

    const clang::ValueDecl *rootDecl = nullptr;
    bool isPointerVarRoot = false;
    unsigned varGen = 0;
    std::vector<PtrPathStep> path;

    const clang::Expr *literalNode = nullptr;
    std::string label;

    bool isKnown() const { return kind != PtrBaseKind::Unknown; }

    bool sameObject(const PointerBase &o) const {
        if (!isKnown() || !o.isKnown() || kind != o.kind) {
            return false;
        }
        if (kind == PtrBaseKind::Literal) {
            return literalNode != nullptr && literalNode == o.literalNode;
        }
        return rootDecl != nullptr &&
               rootDecl == o.rootDecl &&
               isPointerVarRoot == o.isPointerVarRoot &&
               varGen == o.varGen &&
               path == o.path;
    }

    // Rule 18.3 (ISO C89 3.3.8 / C99 6.5.8p5): relational ordering is defined
    // between pointers into the same aggregate object (e.g. a byte view of a
    // struct and one of its members, or two members of the same non-union
    // struct). Rule 18.2 (subtraction) stays stricter and requires sameObject.
    bool sameContainingObject(const PointerBase &o) const {
        if (sameObject(o)) {
            return true;
        }
        if (kind != PtrBaseKind::Object || o.kind != PtrBaseKind::Object) {
            return false;
        }
        if (rootDecl == nullptr || rootDecl != o.rootDecl ||
            isPointerVarRoot != o.isPointerVarRoot || varGen != o.varGen) {
            return false;
        }
        size_t common = 0;
        while (common < path.size() && common < o.path.size() &&
               path[common] == o.path[common]) {
            ++common;
        }
        auto allStructFieldsFrom = [](const std::vector<PtrPathStep> &steps, size_t start) {
            for (size_t i = start; i < steps.size(); ++i) {
                if (steps[i].isIndex || !steps[i].field) {
                    return false;
                }
                const clang::RecordDecl *parent = steps[i].field->getParent();
                if (!parent || parent->isUnion()) {
                    return false;
                }
            }
            return true;
        };
        return allStructFieldsFrom(path, common) && allStructFieldsFrom(o.path, common);
    }

    static PointerBase makeUnknown(PtrUnknownReason r, std::string lbl = {}) {
        PointerBase b;
        b.kind = PtrBaseKind::Unknown;
        b.reason = r;
        b.label = std::move(lbl);
        return b;
    }
};

struct PtrFieldKey {
    const clang::VarDecl *root = nullptr;
    std::vector<PtrPathStep> path;

    bool operator<(const PtrFieldKey &o) const {
        if (root != o.root) return std::less<const clang::VarDecl *>{}(root, o.root);
        return path < o.path;
    }
};

static bool evalConstIndex(const clang::Expr *e, clang::ASTContext &ast, int64_t &out) {
    if (!e || e->isValueDependent()) {
        return false;
    }
    clang::Expr::EvalResult res;
    if (!e->EvaluateAsInt(res, ast) || !res.Val.isInt()) {
        return false;
    }
    const llvm::APSInt &v = res.Val.getInt();
    if (!v.isSignedIntN(64)) {
        return false;
    }
    out = v.getExtValue();
    return true;
}

static bool isNullPointerExpr(const clang::Expr *e, clang::ASTContext &ast) {
    while (e) {
        e = e->IgnoreParens();
        if (!e) {
            return false;
        }
        if (e->isNullPointerConstant(ast, clang::Expr::NPC_ValueDependentIsNotNull) !=
            clang::Expr::NPCK_NotNull) {
            return true;
        }
        if (const auto *ce = llvm::dyn_cast<clang::CastExpr>(e)) {
            if (ce->getCastKind() == clang::CK_NullToPointer ||
                ce->getCastKind() == clang::CK_NullToMemberPointer) {
                return true;
            }
            if (!ce->getType().isNull() && ce->getType()->isPointerType()) {
                e = ce->getSubExpr();
                continue;
            }
        }
        break;
    }
    return false;
}

static const clang::Expr *stripPtrWrappers(const clang::Expr *e) {
    while (e) {
        if (const auto *pe = llvm::dyn_cast<clang::ParenExpr>(e)) {
            e = pe->getSubExpr();
        } else if (const auto *ewc = llvm::dyn_cast<clang::ExprWithCleanups>(e)) {
            e = ewc->getSubExpr();
        } else {
            break;
        }
    }
    return e;
}

static std::string describeUnknownSide(const PointerBase &b) {
    switch (b.reason) {
    case PtrUnknownReason::Parameter:
        if (!b.label.empty()) {
            return "parameter '" + b.label + "'";
        }
        return "function parameter";
    case PtrUnknownReason::CallResult:
        return "function call result";
    case PtrUnknownReason::PointerLoad:
        return "load through pointer";
    case PtrUnknownReason::NonPointerCast:
        return "cast from non-pointer";
    case PtrUnknownReason::BranchMerge:
        if (!b.label.empty()) {
            return "reassigned pointer '" + b.label + "' across branches";
        }
        return "pointer reassigned across branches";
    case PtrUnknownReason::EscapedVar:
        if (!b.label.empty()) {
            return "address-taken pointer '" + b.label + "'";
        }
        return "address-taken pointer";
    case PtrUnknownReason::Reassigned:
        if (!b.label.empty()) {
            return "reassigned pointer '" + b.label + "'";
        }
        return "reassigned pointer";
    case PtrUnknownReason::DynamicSubArray:
        return "non-constant sub-array index";
    case PtrUnknownReason::None:
    case PtrUnknownReason::Other:
        if (!b.label.empty()) {
            return "pointer '" + b.label + "'";
        }
        return "pointer of unknown origin";
    }
    return "pointer of unknown origin";
}

class R18PointerAnalyzer {
public:
    R18PointerAnalyzer(Misra25Ctx &ctx, bool checkSub, bool checkRel)
        : Ctx_(ctx), CheckSub_(checkSub), CheckRel_(checkRel) {}

    void runFunction(const clang::FunctionDecl *fd) {
        if (!fd) return;
        const clang::Stmt *body = fd->getBody();
        if (!body) return;

        EscapedVars_.clear();
        Env_.clear();
        FieldEnv_.clear();
        NextGen_ = 1;

        collectEscapedVars(body);

        for (const clang::ParmVarDecl *param : fd->parameters()) {
            if (!param || param->getType().isNull()) {
                continue;
            }
            const auto *canon = llvm::cast<clang::VarDecl>(param->getCanonicalDecl());
            if (param->getType()->isPointerType()) {
                if (EscapedVars_.count(canon)) {
                    Env_[canon] = PointerBase::makeUnknown(
                        PtrUnknownReason::EscapedVar, param->getNameAsString());
                } else {
                    PointerBase b;
                    b.kind = PtrBaseKind::Object;
                    b.reason = PtrUnknownReason::Parameter;
                    b.rootDecl = canon;
                    b.isPointerVarRoot = true;
                    b.varGen = 0;
                    b.label = param->getNameAsString();
                    Env_[canon] = std::move(b);
                }
            }
        }

        walkStmt(body);
    }

    void runInitializer(const clang::Expr *init) {
        if (!init) return;
        EscapedVars_.clear();
        Env_.clear();
        FieldEnv_.clear();
        NextGen_ = 1;
        walkExpr(init);
    }

private:
    struct EnvState {
        std::map<const clang::VarDecl *, PointerBase> vars;
        std::map<PtrFieldKey, PointerBase> fields;
    };

    struct MutationSummary {
        std::set<const clang::VarDecl *> reassignedPtrVars;
        std::set<const clang::VarDecl *> modifiedStructs;
        bool hasCall = false;
        bool hasIndirectWrite = false;
    };

    Misra25Ctx &Ctx_;
    bool CheckSub_ = false;
    bool CheckRel_ = false;
    std::set<const clang::VarDecl *> EscapedVars_;
    std::map<const clang::VarDecl *, PointerBase> Env_;
    std::map<PtrFieldKey, PointerBase> FieldEnv_;
    unsigned NextGen_ = 1;

    static const clang::VarDecl *canonicalVar(const clang::Decl *d) {
        const auto *vd = llvm::dyn_cast_or_null<clang::VarDecl>(d);
        if (!vd) return nullptr;
        return llvm::cast<clang::VarDecl>(vd->getCanonicalDecl());
    }

    static bool isPointerVar(const clang::VarDecl *vd) {
        return vd && !vd->getType().isNull() && vd->getType()->isPointerType();
    }

    static bool isTrackedLocalVar(const clang::VarDecl *vd) {
        return vd && vd->hasLocalStorage();
    }

    // Collect any local variable whose address is taken directly (`&p` or `&s.p`)
    // so pointer variables that may be modified indirectly are never trusted.
    void collectEscapedVars(const clang::Stmt *s) {
        if (!s) return;
        if (llvm::isa<clang::UnaryExprOrTypeTraitExpr>(s) ||
            llvm::isa<clang::OffsetOfExpr>(s)) {
            return;
        }
        if (const auto *gs = llvm::dyn_cast<clang::GenericSelectionExpr>(s)) {
            if (!gs->isResultDependent()) {
                collectEscapedVars(gs->getResultExpr());
            }
            return;
        }
        if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(s)) {
            if (uo->getOpcode() == clang::UO_AddrOf) {
                const clang::Expr *sub = stripPtrWrappers(uo->getSubExpr());
                if (const auto *dre = llvm::dyn_cast_or_null<clang::DeclRefExpr>(sub)) {
                    if (const clang::VarDecl *vd = canonicalVar(dre->getDecl())) {
                        if (isPointerVar(vd) ||
                            (!vd->getType().isNull() && vd->getType()->isRecordType())) {
                            EscapedVars_.insert(vd);
                        }
                    }
                } else if (const auto *me = llvm::dyn_cast_or_null<clang::MemberExpr>(sub)) {
                    if (!me->isArrow() && !me->getType().isNull() &&
                        (me->getType()->isPointerType() || me->getType()->isRecordType())) {
                        const clang::Expr *cur = me->getBase();
                        while (cur) {
                            cur = stripPtrWrappers(cur);
                            if (const auto *innerMe = llvm::dyn_cast_or_null<clang::MemberExpr>(cur)) {
                                if (innerMe->isArrow()) break;
                                cur = innerMe->getBase();
                            } else if (const auto *dre = llvm::dyn_cast_or_null<clang::DeclRefExpr>(cur)) {
                                if (const clang::VarDecl *vd = canonicalVar(dre->getDecl())) {
                                    EscapedVars_.insert(vd);
                                }
                                break;
                            } else {
                                break;
                            }
                        }
                    }
                }
            }
        }
        for (const clang::Stmt *child : s->children()) {
            collectEscapedVars(child);
        }
    }

    // Check whether `rhs` is a pure additive offset of variable `lhsVar`
    // (e.g. `p + n`, `n + p`, `p - n`, `(const T *)p + n`).
    static bool isSelfAdditiveStep(const clang::VarDecl *lhsVar, const clang::Expr *rhs) {
        const clang::Expr *e = stripPtrWrappers(rhs);
        while (e) {
            e = stripPtrWrappers(e);
            if (!e) return false;
            if (const auto *ce = llvm::dyn_cast<clang::CastExpr>(e)) {
                auto ck = ce->getCastKind();
                if (ck == clang::CK_LValueToRValue || ck == clang::CK_NoOp ||
                    ck == clang::CK_BitCast) {
                    e = ce->getSubExpr();
                    continue;
                }
                return false;
            }
            if (const auto *bo = llvm::dyn_cast<clang::BinaryOperator>(e)) {
                if (bo->getOpcode() == clang::BO_Add) {
                    const clang::Expr *l = bo->getLHS();
                    const clang::Expr *r = bo->getRHS();
                    if (l && !l->getType().isNull() && l->getType()->isPointerType()) {
                        e = l;
                        continue;
                    }
                    if (r && !r->getType().isNull() && r->getType()->isPointerType()) {
                        e = r;
                        continue;
                    }
                    return false;
                }
                if (bo->getOpcode() == clang::BO_Sub) {
                    const clang::Expr *l = bo->getLHS();
                    const clang::Expr *r = bo->getRHS();
                    if (l && !l->getType().isNull() && l->getType()->isPointerType() &&
                        r && !r->getType().isNull() && !r->getType()->isPointerType()) {
                        e = l;
                        continue;
                    }
                    return false;
                }
                return false;
            }
            if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
                return canonicalVar(dre->getDecl()) == lhsVar;
            }
            return false;
        }
        return false;
    }

    void collectMutations(const clang::Stmt *s, MutationSummary &out) const {
        if (!s) return;
        if (llvm::isa<clang::UnaryExprOrTypeTraitExpr>(s) ||
            llvm::isa<clang::OffsetOfExpr>(s)) {
            return;
        }
        if (const auto *gs = llvm::dyn_cast<clang::GenericSelectionExpr>(s)) {
            if (!gs->isResultDependent()) {
                collectMutations(gs->getResultExpr(), out);
            }
            return;
        }
        if (llvm::isa<clang::CallExpr>(s)) {
            out.hasCall = true;
        }
        if (const auto *bo = llvm::dyn_cast<clang::BinaryOperator>(s)) {
            if (bo->getOpcode() == clang::BO_Assign) {
                const clang::Expr *lhs = stripPtrWrappers(bo->getLHS());
                if (const auto *dre = llvm::dyn_cast_or_null<clang::DeclRefExpr>(lhs)) {
                    if (const clang::VarDecl *vd = canonicalVar(dre->getDecl())) {
                        if (isPointerVar(vd)) {
                            if (!isSelfAdditiveStep(vd, bo->getRHS())) {
                                out.reassignedPtrVars.insert(vd);
                            }
                        } else if (!vd->getType().isNull() && vd->getType()->isRecordType()) {
                            out.modifiedStructs.insert(vd);
                        }
                    }
                } else if (const auto *me = llvm::dyn_cast_or_null<clang::MemberExpr>(lhs)) {
                    if (me->isArrow()) {
                        out.hasIndirectWrite = true;
                    } else {
                        const clang::Expr *cur = me->getBase();
                        while (cur) {
                            cur = stripPtrWrappers(cur);
                            if (const auto *inner = llvm::dyn_cast_or_null<clang::MemberExpr>(cur)) {
                                if (inner->isArrow()) {
                                    out.hasIndirectWrite = true;
                                    break;
                                }
                                cur = inner->getBase();
                            } else if (const auto *dre = llvm::dyn_cast_or_null<clang::DeclRefExpr>(cur)) {
                                if (const clang::VarDecl *vd = canonicalVar(dre->getDecl())) {
                                    out.modifiedStructs.insert(vd);
                                }
                                break;
                            } else {
                                out.hasIndirectWrite = true;
                                break;
                            }
                        }
                    }
                } else {
                    out.hasIndirectWrite = true;
                }
            } else if (bo->isCompoundAssignmentOp()) {
                // `p += n` and `p -= n` preserve pointer provenance; other
                // compound ops or indirect targets mark mutation conservatively.
                const clang::Expr *lhs = stripPtrWrappers(bo->getLHS());
                if (const auto *dre = llvm::dyn_cast_or_null<clang::DeclRefExpr>(lhs)) {
                    const clang::VarDecl *vd = canonicalVar(dre->getDecl());
                    if (vd && isPointerVar(vd) &&
                        bo->getOpcode() != clang::BO_AddAssign &&
                        bo->getOpcode() != clang::BO_SubAssign) {
                        out.reassignedPtrVars.insert(vd);
                    }
                } else if (lhs && !llvm::isa<clang::DeclRefExpr>(lhs)) {
                    if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(lhs)) {
                        if (me->isArrow()) {
                            out.hasIndirectWrite = true;
                        }
                    } else if (llvm::isa<clang::UnaryOperator>(lhs) ||
                               llvm::isa<clang::ArraySubscriptExpr>(lhs)) {
                        out.hasIndirectWrite = true;
                    }
                }
            }
        }
        for (const clang::Stmt *child : s->children()) {
            collectMutations(child, out);
        }
    }

    void invalidateGlobals() {
        for (auto it = Env_.begin(); it != Env_.end(); ) {
            if (!isTrackedLocalVar(it->first)) {
                it = Env_.erase(it);
            } else {
                ++it;
            }
        }
        for (auto it = FieldEnv_.begin(); it != FieldEnv_.end(); ) {
            if (!isTrackedLocalVar(it->first.root)) {
                it = FieldEnv_.erase(it);
            } else {
                ++it;
            }
        }
    }

    void applyMutations(const MutationSummary &mut, PtrUnknownReason reason) {
        if (mut.hasCall || mut.hasIndirectWrite) {
            invalidateGlobals();
        }
        for (const clang::VarDecl *vd : mut.reassignedPtrVars) {
            Env_[vd] = PointerBase::makeUnknown(reason, vd->getNameAsString());
        }
        for (const clang::VarDecl *sd : mut.modifiedStructs) {
            for (auto it = FieldEnv_.begin(); it != FieldEnv_.end(); ) {
                if (it->first.root == sd) {
                    it = FieldEnv_.erase(it);
                } else {
                    ++it;
                }
            }
        }
    }

    EnvState saveEnv() const { return {Env_, FieldEnv_}; }
    void restoreEnv(const EnvState &st) {
        Env_ = st.vars;
        FieldEnv_ = st.fields;
    }

    void mergeEnvs(const EnvState &a, const EnvState &b) {
        Env_.clear();
        FieldEnv_.clear();

        std::set<const clang::VarDecl *> allVars;
        for (const auto &kv : a.vars) allVars.insert(kv.first);
        for (const auto &kv : b.vars) allVars.insert(kv.first);
        for (const clang::VarDecl *vd : allVars) {
            auto ita = a.vars.find(vd);
            auto itb = b.vars.find(vd);
            if (ita != a.vars.end() && itb != b.vars.end() &&
                ita->second.sameObject(itb->second)) {
                Env_[vd] = ita->second;
            } else {
                Env_[vd] = PointerBase::makeUnknown(
                    PtrUnknownReason::BranchMerge, vd->getNameAsString());
            }
        }

        std::set<PtrFieldKey> allFields;
        for (const auto &kv : a.fields) allFields.insert(kv.first);
        for (const auto &kv : b.fields) allFields.insert(kv.first);
        for (const PtrFieldKey &fk : allFields) {
            auto ita = a.fields.find(fk);
            auto itb = b.fields.find(fk);
            if (ita != a.fields.end() && itb != b.fields.end() &&
                ita->second.sameObject(itb->second)) {
                FieldEnv_[fk] = ita->second;
            }
        }
    }

    // Extract the base object of an lvalue expression (used for `&expr`,
    // array decay, and direct struct member bases).
    PointerBase extractLValueBase(const clang::Expr *e, bool stripOuterSubscript) const {
        e = stripPtrWrappers(e);
        if (!e) {
            return PointerBase::makeUnknown(PtrUnknownReason::Other);
        }

        if (const auto *ase = llvm::dyn_cast<clang::ArraySubscriptExpr>(e)) {
            if (stripOuterSubscript) {
                return extractPointerBase(ase->getBase());
            }
            // Inner subscript (e.g., `&m[0][1]` -> `m[0]` or `&arr[0].x` -> `arr[0]`):
            // require a compile-time constant index so distinct rows/elements never alias.
            int64_t idxVal = 0;
            if (!evalConstIndex(ase->getIdx(), Ctx_.ast, idxVal)) {
                return PointerBase::makeUnknown(PtrUnknownReason::DynamicSubArray);
            }
            PointerBase base = extractPointerBase(ase->getBase());
            if (!base.isKnown()) {
                return base;
            }
            PtrPathStep step;
            step.isIndex = true;
            step.index = idxVal;
            base.path.push_back(step);
            base.label += "[" + std::to_string(idxVal) + "]";
            return base;
        }

        if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(e)) {
            if (uo->getOpcode() == clang::UO_Deref) {
                // `&(*p)` cancels out to `p`.
                return extractPointerBase(uo->getSubExpr());
            }
            return PointerBase::makeUnknown(PtrUnknownReason::Other);
        }

        if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(e)) {
            const auto *fd = llvm::dyn_cast_or_null<clang::FieldDecl>(me->getMemberDecl());
            if (!fd) {
                return PointerBase::makeUnknown(PtrUnknownReason::Other);
            }
            PointerBase base = me->isArrow()
                ? extractPointerBase(me->getBase())
                : extractLValueBase(me->getBase(), false);
            if (!base.isKnown()) {
                return base;
            }
            PtrPathStep step;
            step.isIndex = false;
            step.field = llvm::cast<clang::FieldDecl>(fd->getCanonicalDecl());
            base.path.push_back(step);
            base.label += (me->isArrow() ? "->" : ".") + fd->getNameAsString();
            return base;
        }

        if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
            const clang::ValueDecl *vd = dre->getDecl();
            if (!vd) {
                return PointerBase::makeUnknown(PtrUnknownReason::Other);
            }
            PointerBase b;
            b.kind = PtrBaseKind::Object;
            b.reason = PtrUnknownReason::None;
            b.rootDecl = llvm::cast<clang::ValueDecl>(vd->getCanonicalDecl());
            b.isPointerVarRoot = false;
            b.varGen = 0;
            b.label = vd->getNameAsString();
            return b;
        }

        if (const auto *sl = llvm::dyn_cast<clang::StringLiteral>(e)) {
            PointerBase b;
            b.kind = PtrBaseKind::Literal;
            b.reason = PtrUnknownReason::None;
            b.literalNode = sl;
            b.label = "<string literal>";
            return b;
        }

        if (const auto *cl = llvm::dyn_cast<clang::CompoundLiteralExpr>(e)) {
            PointerBase b;
            b.kind = PtrBaseKind::Literal;
            b.reason = PtrUnknownReason::None;
            b.literalNode = cl;
            b.label = "<compound literal>";
            return b;
        }

        return PointerBase::makeUnknown(PtrUnknownReason::Other);
    }

    // Extract the proven object base of a pointer-valued expression, stripping
    // pointer-to-pointer casts, additive offsets, and resolving tracked locals.
    PointerBase extractPointerBase(const clang::Expr *e) const {
        e = stripPtrWrappers(e);
        if (!e) {
            return PointerBase::makeUnknown(PtrUnknownReason::Other);
        }

        if (const auto *ce = llvm::dyn_cast<clang::CastExpr>(e)) {
            const clang::Expr *sub = ce->getSubExpr();
            auto ck = ce->getCastKind();
            if (ck == clang::CK_ArrayToPointerDecay) {
                return extractLValueBase(sub, false);
            }
            if (ck == clang::CK_FunctionToPointerDecay) {
                return extractLValueBase(sub, false);
            }
            if (ck == clang::CK_NoOp || ck == clang::CK_BitCast) {
                if (sub && !sub->getType().isNull() &&
                    (sub->getType()->isPointerType() || sub->getType()->isArrayType())) {
                    return extractPointerBase(sub);
                }
                return PointerBase::makeUnknown(PtrUnknownReason::NonPointerCast);
            }
            if (ck == clang::CK_LValueToRValue) {
                return extractPointerLoadBase(sub);
            }
            if (ck == clang::CK_IntegralToPointer) {
                return PointerBase::makeUnknown(PtrUnknownReason::NonPointerCast);
            }
            return PointerBase::makeUnknown(PtrUnknownReason::Other);
        }

        if (const auto *bo = llvm::dyn_cast<clang::BinaryOperator>(e)) {
            if (bo->getOpcode() == clang::BO_Add) {
                const clang::Expr *l = bo->getLHS();
                const clang::Expr *r = bo->getRHS();
                if (l && !l->getType().isNull() && l->getType()->isPointerType()) {
                    return extractPointerBase(l);
                }
                if (r && !r->getType().isNull() && r->getType()->isPointerType()) {
                    return extractPointerBase(r);
                }
            }
            if (bo->getOpcode() == clang::BO_Sub) {
                const clang::Expr *l = bo->getLHS();
                const clang::Expr *r = bo->getRHS();
                if (l && !l->getType().isNull() && l->getType()->isPointerType() &&
                    r && !r->getType().isNull() && !r->getType()->isPointerType()) {
                    return extractPointerBase(l);
                }
            }
            if (bo->getOpcode() == clang::BO_AddAssign ||
                bo->getOpcode() == clang::BO_SubAssign) {
                return extractPointerLoadBase(bo->getLHS());
            }
            if (bo->getOpcode() == clang::BO_Assign) {
                return extractPointerBase(bo->getRHS());
            }
            if (bo->getOpcode() == clang::BO_Comma) {
                return extractPointerBase(bo->getRHS());
            }
            return PointerBase::makeUnknown(PtrUnknownReason::Other);
        }

        if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(e)) {
            if (uo->getOpcode() == clang::UO_AddrOf) {
                return extractLValueBase(uo->getSubExpr(), true);
            }
            if (uo->isIncrementDecrementOp()) {
                return extractPointerLoadBase(uo->getSubExpr());
            }
            if (uo->getOpcode() == clang::UO_Deref) {
                return PointerBase::makeUnknown(PtrUnknownReason::PointerLoad);
            }
            return PointerBase::makeUnknown(PtrUnknownReason::Other);
        }

        if (const auto *co = llvm::dyn_cast<clang::ConditionalOperator>(e)) {
            PointerBase tb = extractPointerBase(co->getTrueExpr());
            PointerBase fb = extractPointerBase(co->getFalseExpr());
            if (tb.sameObject(fb)) {
                return tb;
            }
            return PointerBase::makeUnknown(PtrUnknownReason::BranchMerge);
        }

        if (llvm::isa<clang::CallExpr>(e)) {
            return PointerBase::makeUnknown(PtrUnknownReason::CallResult);
        }

        if (const auto *gs = llvm::dyn_cast<clang::GenericSelectionExpr>(e)) {
            if (!gs->isResultDependent()) {
                return extractPointerBase(gs->getResultExpr());
            }
            return PointerBase::makeUnknown(PtrUnknownReason::Other);
        }

        if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
            if (!dre->getType().isNull() && dre->getType()->isArrayType()) {
                return extractLValueBase(dre, false);
            }
            return extractPointerLoadBase(dre);
        }

        if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(e)) {
            if (!me->getType().isNull() && me->getType()->isArrayType()) {
                return extractLValueBase(me, false);
            }
            return extractPointerLoadBase(me);
        }

        if (llvm::isa<clang::ArraySubscriptExpr>(e)) {
            return PointerBase::makeUnknown(PtrUnknownReason::PointerLoad);
        }

        if (const auto *sl = llvm::dyn_cast<clang::StringLiteral>(e)) {
            PointerBase b;
            b.kind = PtrBaseKind::Literal;
            b.reason = PtrUnknownReason::None;
            b.literalNode = sl;
            b.label = "<string literal>";
            return b;
        }

        return PointerBase::makeUnknown(PtrUnknownReason::Other);
    }

    // Extract provenance when reading a pointer-typed lvalue (pointer variable,
    // struct pointer field, or dereference).
    PointerBase extractPointerLoadBase(const clang::Expr *lval) const {
        lval = stripPtrWrappers(lval);
        if (!lval) {
            return PointerBase::makeUnknown(PtrUnknownReason::Other);
        }

        if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(lval)) {
            const clang::VarDecl *vd = canonicalVar(dre->getDecl());
            if (!vd) {
                return PointerBase::makeUnknown(PtrUnknownReason::Other);
            }
            if (EscapedVars_.count(vd)) {
                return PointerBase::makeUnknown(
                    PtrUnknownReason::EscapedVar, vd->getNameAsString());
            }
            auto it = Env_.find(vd);
            if (it != Env_.end()) {
                return it->second;
            }
            // Untracked file-scope pointer variable: unknown provenance unless
            // compared against itself + offset with no intervening invalidation.
            if (!isTrackedLocalVar(vd)) {
                PointerBase b;
                b.kind = PtrBaseKind::Object;
                b.reason = PtrUnknownReason::Other;
                b.rootDecl = vd;
                b.isPointerVarRoot = true;
                b.varGen = 0;
                b.label = vd->getNameAsString();
                return b;
            }
            return PointerBase::makeUnknown(PtrUnknownReason::Other, vd->getNameAsString());
        }

        if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(lval)) {
            if (me->isArrow()) {
                return PointerBase::makeUnknown(PtrUnknownReason::PointerLoad);
            }
            PointerBase obj = extractLValueBase(me, false);
            if (!obj.isKnown() || obj.kind != PtrBaseKind::Object) {
                return PointerBase::makeUnknown(PtrUnknownReason::PointerLoad);
            }
            const auto *rootVar = llvm::dyn_cast_or_null<clang::VarDecl>(obj.rootDecl);
            if (!rootVar || EscapedVars_.count(rootVar)) {
                return PointerBase::makeUnknown(PtrUnknownReason::PointerLoad);
            }
            PtrFieldKey fk{rootVar, obj.path};
            auto it = FieldEnv_.find(fk);
            if (it != FieldEnv_.end()) {
                return it->second;
            }
            return PointerBase::makeUnknown(PtrUnknownReason::PointerLoad, obj.label);
        }

        if (llvm::isa<clang::UnaryOperator>(lval) ||
            llvm::isa<clang::ArraySubscriptExpr>(lval)) {
            return PointerBase::makeUnknown(PtrUnknownReason::PointerLoad);
        }

        return PointerBase::makeUnknown(PtrUnknownReason::Other);
    }

    bool sameObjectBase(const clang::Expr *lhs,
                        const clang::Expr *rhs,
                        bool allowSameStructObject,
                        PointerBase &outLhs,
                        PointerBase &outRhs) const {
        outLhs = extractPointerBase(lhs);
        outRhs = extractPointerBase(rhs);
        return allowSameStructObject
            ? outLhs.sameContainingObject(outRhs)
            : outLhs.sameObject(outRhs);
    }

    bool sameObjectBase(const clang::Expr *lhs, const clang::Expr *rhs) const {
        PointerBase l, r;
        return sameObjectBase(lhs, rhs, false, l, r);
    }

    void reportPairViolation(const clang::BinaryOperator *bo,
                             const PointerBase &lhsBase,
                             const PointerBase &rhsBase) {
        clang::SourceLocation loc = bo->getOperatorLoc();
        const clang::SourceManager &sm = Ctx_.ast.getSourceManager();
        if (!Ctx_.locInSlice(loc) || sm.isInSystemHeader(sm.getSpellingLoc(loc))) {
            return;
        }
        const bool isSub = (bo->getOpcode() == clang::BO_Sub);
        const std::string ruleId = isSub ? "T-M25-R18-2" : "T-M25-R18-3";
        const std::string hint = isSub ? kR182Hint : kR183Hint;
        const std::string opStr = clang::BinaryOperator::getOpcodeStr(bo->getOpcode()).str();

        // Determine whether the failure is two distinct known declared objects
        // or unknown provenance (parameter, function call, pointer load, etc.).
        const bool lhsDeclaredObj =
            lhsBase.kind == PtrBaseKind::Object && !lhsBase.isPointerVarRoot &&
            lhsBase.reason == PtrUnknownReason::None;
        const bool rhsDeclaredObj =
            rhsBase.kind == PtrBaseKind::Object && !rhsBase.isPointerVarRoot &&
            rhsBase.reason == PtrUnknownReason::None;

        std::string msg;
        if (lhsDeclaredObj && rhsDeclaredObj &&
            !lhsBase.label.empty() && !rhsBase.label.empty()) {
            if (isSub) {
                msg = "Pointer subtraction between distinct objects '" +
                      lhsBase.label + "' and '" + rhsBase.label + "'.";
            } else {
                msg = "Pointer relational comparison '" + opStr +
                      "' between distinct objects '" + lhsBase.label +
                      "' and '" + rhsBase.label + "'.";
            }
        } else {
            const bool lhsUnknown = !lhsDeclaredObj;
            const bool rhsUnknown = !rhsDeclaredObj;
            std::string reason;
            if (lhsUnknown && rhsUnknown) {
                std::string dl = describeUnknownSide(lhsBase);
                std::string dr = describeUnknownSide(rhsBase);
                reason = (dl == dr) ? dl : (dl + " and " + dr);
            } else if (lhsUnknown) {
                reason = describeUnknownSide(lhsBase);
            } else {
                reason = describeUnknownSide(rhsBase);
            }
            if (isSub) {
                msg = "Pointer subtraction cannot be proved within one array (unknown provenance: " +
                      reason + ").";
            } else {
                msg = "Pointer relational comparison '" + opStr +
                      "' cannot be proved within one object (unknown provenance: " +
                      reason + ").";
            }
        }

        Ctx_.addM25Diag(ruleId, loc, msg, hint);
    }

    void assignPointerVar(const clang::VarDecl *vd, const clang::Expr *rhs) {
        if (!vd || !isPointerVar(vd)) {
            return;
        }
        if (EscapedVars_.count(vd)) {
            Env_[vd] = PointerBase::makeUnknown(
                PtrUnknownReason::EscapedVar, vd->getNameAsString());
            return;
        }
        if (!rhs) {
            Env_[vd] = PointerBase::makeUnknown(
                PtrUnknownReason::Other, vd->getNameAsString());
            return;
        }
        PointerBase b = extractPointerBase(rhs);
        if (b.isKnown()) {
            Env_[vd] = std::move(b);
            return;
        }
        // Unknown RHS (e.g. function call or pointer load): bind a fresh unique
        // token to this local pointer variable so `p` vs `p + k` matches while
        // `p` vs `q` or `p` vs `&arr[0]` fails with the original unknown reason.
        if (isTrackedLocalVar(vd)) {
            PointerBase self;
            self.kind = PtrBaseKind::Object;
            self.reason = b.reason;
            self.rootDecl = vd;
            self.isPointerVarRoot = true;
            self.varGen = NextGen_++;
            self.label = vd->getNameAsString();
            Env_[vd] = std::move(self);
        } else {
            Env_[vd] = PointerBase::makeUnknown(b.reason, vd->getNameAsString());
        }
    }

    void assignMemberField(const clang::MemberExpr *me, const clang::Expr *rhs) {
        if (!me || me->isArrow()) {
            invalidateGlobals();
            return;
        }
        PointerBase obj = extractLValueBase(me, false);
        if (!obj.isKnown() || obj.kind != PtrBaseKind::Object) {
            return;
        }
        const auto *rootVar = llvm::dyn_cast_or_null<clang::VarDecl>(obj.rootDecl);
        if (!rootVar || !isTrackedLocalVar(rootVar) || EscapedVars_.count(rootVar) ||
            rootVar->getType().isNull() || !rootVar->getType()->isRecordType()) {
            return;
        }
        PtrFieldKey fk{rootVar, obj.path};
        if (!me->getType().isNull() && me->getType()->isPointerType()) {
            PointerBase b = extractPointerBase(rhs);
            if (b.isKnown()) {
                FieldEnv_[fk] = std::move(b);
            } else {
                FieldEnv_.erase(fk);
            }
        } else {
            // Struct sub-object assignment invalidates nested pointer fields.
            for (auto it = FieldEnv_.begin(); it != FieldEnv_.end(); ) {
                if (it->first.root == rootVar) {
                    it = FieldEnv_.erase(it);
                } else {
                    ++it;
                }
            }
        }
    }

    void walkExpr(const clang::Expr *e) {
        if (!e) return;
        if (llvm::isa<clang::UnaryExprOrTypeTraitExpr>(e) ||
            llvm::isa<clang::OffsetOfExpr>(e)) {
            return;
        }
        if (const auto *gs = llvm::dyn_cast<clang::GenericSelectionExpr>(e)) {
            if (!gs->isResultDependent()) {
                walkExpr(gs->getResultExpr());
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
            const auto op = bo->getOpcode();
            if (op == clang::BO_Assign) {
                walkExpr(bo->getRHS());
                const clang::Expr *lhs = stripPtrWrappers(bo->getLHS());
                if (const auto *dre = llvm::dyn_cast_or_null<clang::DeclRefExpr>(lhs)) {
                    if (const clang::VarDecl *vd = canonicalVar(dre->getDecl())) {
                        if (isPointerVar(vd)) {
                            assignPointerVar(vd, bo->getRHS());
                        } else if (!vd->getType().isNull() && vd->getType()->isRecordType()) {
                            for (auto it = FieldEnv_.begin(); it != FieldEnv_.end(); ) {
                                if (it->first.root == vd) it = FieldEnv_.erase(it);
                                else ++it;
                            }
                        }
                    }
                } else if (const auto *me = llvm::dyn_cast_or_null<clang::MemberExpr>(lhs)) {
                    if (me->isArrow()) {
                        walkExpr(me->getBase());
                    }
                    assignMemberField(me, bo->getRHS());
                } else {
                    walkExpr(bo->getLHS());
                    invalidateGlobals();
                }
                return;
            }
            if (bo->isCompoundAssignmentOp()) {
                walkExpr(bo->getRHS());
                const clang::Expr *lhs = stripPtrWrappers(bo->getLHS());
                if (const auto *dre = llvm::dyn_cast_or_null<clang::DeclRefExpr>(lhs)) {
                    const clang::VarDecl *vd = canonicalVar(dre->getDecl());
                    if (vd && isPointerVar(vd) &&
                        op != clang::BO_AddAssign && op != clang::BO_SubAssign) {
                        Env_[vd] = PointerBase::makeUnknown(
                            PtrUnknownReason::Reassigned, vd->getNameAsString());
                    }
                } else {
                    walkExpr(bo->getLHS());
                    invalidateGlobals();
                }
                return;
            }
            if (op == clang::BO_Comma) {
                walkExpr(bo->getLHS());
                walkExpr(bo->getRHS());
                return;
            }
            if (bo->isLogicalOp()) {
                walkExpr(bo->getLHS());
                EnvState beforeRhs = saveEnv();
                walkExpr(bo->getRHS());
                EnvState afterRhs = saveEnv();
                mergeEnvs(beforeRhs, afterRhs);
                return;
            }

            // Check Rule 18.2 (BO_Sub) and Rule 18.3 (BO_LT/GT/LE/GE) on pointer pairs.
            const bool isPtrSub = (op == clang::BO_Sub);
            const bool isPtrRel =
                (op == clang::BO_LT || op == clang::BO_GT ||
                 op == clang::BO_LE || op == clang::BO_GE);
            if ((isPtrSub && CheckSub_) || (isPtrRel && CheckRel_)) {
                const clang::Expr *lhs = bo->getLHS();
                const clang::Expr *rhs = bo->getRHS();
                if (lhs && rhs &&
                    !lhs->getType().isNull() && !rhs->getType().isNull() &&
                    lhs->getType()->isPointerType() && rhs->getType()->isPointerType()) {
                    bool skipNull = isPtrRel &&
                        (isNullPointerExpr(lhs, Ctx_.ast) || isNullPointerExpr(rhs, Ctx_.ast));
                    if (!skipNull) {
                        PointerBase lBase, rBase;
                        if (!sameObjectBase(lhs, rhs, isPtrRel, lBase, rBase)) {
                            reportPairViolation(bo, lBase, rBase);
                        }
                    }
                }
            }

            walkExpr(bo->getLHS());
            walkExpr(bo->getRHS());
            return;
        }
        if (const auto *co = llvm::dyn_cast<clang::ConditionalOperator>(e)) {
            walkExpr(co->getCond());
            EnvState before = saveEnv();
            walkExpr(co->getTrueExpr());
            EnvState afterTrue = saveEnv();
            restoreEnv(before);
            walkExpr(co->getFalseExpr());
            EnvState afterFalse = saveEnv();
            mergeEnvs(afterTrue, afterFalse);
            return;
        }
        if (const auto *call = llvm::dyn_cast<clang::CallExpr>(e)) {
            walkExpr(call->getCallee());
            for (const clang::Expr *arg : call->arguments()) {
                walkExpr(arg);
            }
            invalidateGlobals();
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
                const clang::VarDecl *canon = canonicalVar(vd);
                if (vd->hasInit()) {
                    walkExpr(vd->getInit());
                    if (isPointerVar(canon)) {
                        assignPointerVar(canon, vd->getInit());
                    }
                } else if (isPointerVar(canon)) {
                    Env_[canon] = PointerBase::makeUnknown(
                        PtrUnknownReason::Other, canon->getNameAsString());
                }
            }
            return;
        }
        if (const auto *ifs = llvm::dyn_cast<clang::IfStmt>(s)) {
            if (ifs->getInit()) {
                walkStmt(ifs->getInit());
            }
            walkExpr(ifs->getCond());
            EnvState before = saveEnv();
            walkStmt(ifs->getThen());
            EnvState afterThen = saveEnv();
            restoreEnv(before);
            if (ifs->getElse()) {
                walkStmt(ifs->getElse());
            }
            EnvState afterElse = saveEnv();
            mergeEnvs(afterThen, afterElse);
            return;
        }
        if (const auto *sw = llvm::dyn_cast<clang::SwitchStmt>(s)) {
            if (sw->getInit()) {
                walkStmt(sw->getInit());
            }
            walkExpr(sw->getCond());
            MutationSummary mut;
            collectMutations(sw->getBody(), mut);
            EnvState before = saveEnv();
            applyMutations(mut, PtrUnknownReason::BranchMerge);
            EnvState caseBase = saveEnv();
            walkSwitchBody(sw->getBody(), caseBase);
            restoreEnv(before);
            applyMutations(mut, PtrUnknownReason::BranchMerge);
            return;
        }
        if (const auto *ls = llvm::dyn_cast<clang::LabelStmt>(s)) {
            // A goto may jump to this label after arbitrary reassignments.
            for (auto &kv : Env_) {
                kv.second = PointerBase::makeUnknown(
                    PtrUnknownReason::BranchMerge, kv.first->getNameAsString());
            }
            FieldEnv_.clear();
            walkStmt(ls->getSubStmt());
            return;
        }
        if (const auto *ws = llvm::dyn_cast<clang::WhileStmt>(s)) {
            MutationSummary mut;
            collectMutations(ws->getCond(), mut);
            collectMutations(ws->getBody(), mut);
            EnvState before = saveEnv();
            applyMutations(mut, PtrUnknownReason::Reassigned);
            walkExpr(ws->getCond());
            walkStmt(ws->getBody());
            restoreEnv(before);
            applyMutations(mut, PtrUnknownReason::Reassigned);
            return;
        }
        if (const auto *ds = llvm::dyn_cast<clang::DoStmt>(s)) {
            MutationSummary mut;
            collectMutations(ds->getBody(), mut);
            collectMutations(ds->getCond(), mut);
            EnvState before = saveEnv();
            applyMutations(mut, PtrUnknownReason::Reassigned);
            walkStmt(ds->getBody());
            walkExpr(ds->getCond());
            restoreEnv(before);
            applyMutations(mut, PtrUnknownReason::Reassigned);
            return;
        }
        if (const auto *fs = llvm::dyn_cast<clang::ForStmt>(s)) {
            if (fs->getInit()) {
                walkStmt(fs->getInit());
            }
            MutationSummary mut;
            collectMutations(fs->getCond(), mut);
            collectMutations(fs->getBody(), mut);
            collectMutations(fs->getInc(), mut);
            EnvState afterInit = saveEnv();
            applyMutations(mut, PtrUnknownReason::Reassigned);
            walkExpr(fs->getCond());
            walkStmt(fs->getBody());
            walkExpr(fs->getInc());
            restoreEnv(afterInit);
            applyMutations(mut, PtrUnknownReason::Reassigned);
            return;
        }
        if (const auto *rs = llvm::dyn_cast<clang::ReturnStmt>(s)) {
            walkExpr(rs->getRetValue());
            return;
        }
        if (llvm::isa<clang::GotoStmt>(s) ||
            llvm::isa<clang::BreakStmt>(s) ||
            llvm::isa<clang::ContinueStmt>(s) ||
            llvm::isa<clang::NullStmt>(s)) {
            return;
        }
        if (const auto *as = llvm::dyn_cast<clang::AttributedStmt>(s)) {
            walkStmt(as->getSubStmt());
            return;
        }
        if (const auto *cs = llvm::dyn_cast<clang::CaseStmt>(s)) {
            walkStmt(cs->getSubStmt());
            return;
        }
        if (const auto *df = llvm::dyn_cast<clang::DefaultStmt>(s)) {
            walkStmt(df->getSubStmt());
            return;
        }
        if (const auto *e = llvm::dyn_cast<clang::Expr>(s)) {
            walkExpr(e);
            return;
        }
        for (const clang::Stmt *child : s->children()) {
            walkStmt(child);
        }
    }

    void walkSwitchBody(const clang::Stmt *s, const EnvState &caseBase) {
        if (!s) return;
        if (const auto *cs = llvm::dyn_cast<clang::CompoundStmt>(s)) {
            for (const clang::Stmt *child : cs->body()) {
                if (const auto *c = llvm::dyn_cast<clang::CaseStmt>(child)) {
                    restoreEnv(caseBase);
                    walkSwitchBody(c->getSubStmt(), caseBase);
                } else if (const auto *d = llvm::dyn_cast<clang::DefaultStmt>(child)) {
                    restoreEnv(caseBase);
                    walkSwitchBody(d->getSubStmt(), caseBase);
                } else {
                    walkStmt(child);
                }
            }
            return;
        }
        if (const auto *c = llvm::dyn_cast<clang::CaseStmt>(s)) {
            restoreEnv(caseBase);
            walkSwitchBody(c->getSubStmt(), caseBase);
            return;
        }
        if (const auto *d = llvm::dyn_cast<clang::DefaultStmt>(s)) {
            restoreEnv(caseBase);
            walkSwitchBody(d->getSubStmt(), caseBase);
            return;
        }
        walkStmt(s);
    }
};

static void runR18PointerRule(Misra25Ctx &ctx, bool checkSub, bool checkRel) {
    R18PointerAnalyzer analyzer(ctx, checkSub, checkRel);
    for (const clang::FunctionDecl *fd : ctx.functions) {
        if (!fd || !fd->isThisDeclarationADefinition() || fd->isDependentContext()) {
            continue;
        }
        if (!fd->getBody() || !ctx.locInSlice(fd->getLocation())) {
            continue;
        }
        analyzer.runFunction(fd);
    }
    if (const clang::TranslationUnitDecl *tu = ctx.ast.getTranslationUnitDecl()) {
        for (const clang::Decl *d : tu->decls()) {
            const auto *vd = llvm::dyn_cast<clang::VarDecl>(d);
            if (!vd || !vd->hasInit() || !ctx.locInSlice(vd->getLocation())) {
                continue;
            }
            analyzer.runInitializer(vd->getInit());
        }
    }
}

} // namespace

static void checkR182(Misra25Ctx &ctx) {
    runR18PointerRule(ctx, true, false);
}

static void checkR183(Misra25Ctx &ctx) {
    runR18PointerRule(ctx, false, true);
}

// ============================================================================
// CP 8.9: MISRA C:2025 Rule 18.6 (T-M25-R18-6) — automatic storage address
// escape detection (intraprocedural).
// ============================================================================
namespace {

static const char *const kR186Hint =
    "Pass caller-supplied storage as a parameter (Q20) or return an index/handle "
    "instead of an automatic object's address.";

struct R186Origin {
    const clang::VarDecl *var = nullptr;
    const clang::CompoundLiteralExpr *compLit = nullptr;
    int scopeId = 0; // 1 = parameters and function body; >1 = nested block scopes
    std::string name;

    bool valid() const { return var != nullptr || compLit != nullptr; }
};

enum class R186TargetKind {
    None,
    Return,
    OutParam,
    GlobalOrStatic,
    Local,
};

struct R186Target {
    R186TargetKind kind = R186TargetKind::None;
    std::string name;
    int localScopeId = 0;

    bool validExternal() const {
        return kind == R186TargetKind::OutParam || kind == R186TargetKind::GlobalOrStatic;
    }
    bool sameExternal(const R186Target &o) const {
        return validExternal() && kind == o.kind && name == o.name;
    }
};

class R186EscapeAnalyzer {
public:
    explicit R186EscapeAnalyzer(Misra25Ctx &ctx) : Ctx_(ctx) {}

    void runFunction(const clang::FunctionDecl *fd) {
        if (!fd) return;
        const clang::Stmt *body = fd->getBody();
        if (!body) return;

        EscapedVars_.clear();
        VarScope_.clear();
        ScopeParent_.clear();
        ScopeParent_.push_back(-1); // index 0 unused
        ScopeParent_.push_back(0);  // scope 1: function params and body top level
        CurrentScope_ = 1;
        Env_.clear();
        FieldEnv_.clear();
        TargetEnv_.clear();
        TargetFieldEnv_.clear();

        collectEscapedVars(body);

        for (const clang::ParmVarDecl *param : fd->parameters()) {
            if (!param) continue;
            const auto *canon = llvm::cast<clang::VarDecl>(param->getCanonicalDecl());
            VarScope_[canon] = 1;
        }

        if (const auto *cs = llvm::dyn_cast<clang::CompoundStmt>(body)) {
            for (const clang::Stmt *child : cs->body()) {
                walkStmt(child);
            }
        } else {
            walkStmt(body);
        }
    }

private:
    struct EnvState {
        std::map<const clang::VarDecl *, R186Origin> vars;
        std::map<PtrFieldKey, R186Origin> fields;
        std::map<const clang::VarDecl *, R186Target> targetVars;
        std::map<PtrFieldKey, R186Target> targetFields;
    };

    struct MutationSummary {
        std::set<const clang::VarDecl *> reassignedPtrVars;
        std::set<const clang::VarDecl *> modifiedStructs;
    };

    Misra25Ctx &Ctx_;
    std::set<const clang::VarDecl *> EscapedVars_;
    std::map<const clang::VarDecl *, int> VarScope_;
    std::vector<int> ScopeParent_;
    int CurrentScope_ = 1;
    std::map<const clang::VarDecl *, R186Origin> Env_;
    std::map<PtrFieldKey, R186Origin> FieldEnv_;
    std::map<const clang::VarDecl *, R186Target> TargetEnv_;
    std::map<PtrFieldKey, R186Target> TargetFieldEnv_;

    static const clang::VarDecl *canonicalVar(const clang::Decl *d) {
        const auto *vd = llvm::dyn_cast_or_null<clang::VarDecl>(d);
        if (!vd) return nullptr;
        return llvm::cast<clang::VarDecl>(vd->getCanonicalDecl());
    }

    static bool isPointerVar(const clang::VarDecl *vd) {
        return vd && !vd->getType().isNull() && vd->getType()->isPointerType();
    }

    bool isAutoLocal(const clang::VarDecl *vd) const {
        if (!vd || !vd->hasLocalStorage()) {
            return false;
        }
        if (vd->getStorageClass() == clang::SC_Static ||
            vd->getStorageClass() == clang::SC_Extern) {
            return false;
        }
        return VarScope_.count(vd) > 0;
    }

    int scopeOf(const clang::VarDecl *vd) const {
        auto it = VarScope_.find(vd);
        return (it != VarScope_.end()) ? it->second : 0;
    }

    int pushScope() {
        int id = static_cast<int>(ScopeParent_.size());
        ScopeParent_.push_back(CurrentScope_);
        int prev = CurrentScope_;
        CurrentScope_ = id;
        return prev;
    }

    bool scopeStrictlyOutlives(int targetScope, int sourceScope) const {
        if (targetScope <= 0 || sourceScope <= 0 || targetScope == sourceScope) {
            return false;
        }
        if (sourceScope >= static_cast<int>(ScopeParent_.size())) {
            return false;
        }
        int cur = ScopeParent_[sourceScope];
        while (cur > 0 && cur < static_cast<int>(ScopeParent_.size())) {
            if (cur == targetScope) {
                return true;
            }
            cur = ScopeParent_[cur];
        }
        return false;
    }

    bool isDeeperOrigin(const R186Origin &a, const R186Origin &b) const {
        if (!a.valid()) return false;
        if (!b.valid()) return true;
        return scopeStrictlyOutlives(b.scopeId, a.scopeId);
    }

    // Collect local pointer or record variables whose address is taken so we
    // never trust stale straight-line Env_/FieldEnv_ entries across indirect writes.
    void collectEscapedVars(const clang::Stmt *s) {
        if (!s) return;
        if (llvm::isa<clang::UnaryExprOrTypeTraitExpr>(s) ||
            llvm::isa<clang::OffsetOfExpr>(s)) {
            return;
        }
        if (const auto *gs = llvm::dyn_cast<clang::GenericSelectionExpr>(s)) {
            if (!gs->isResultDependent()) {
                collectEscapedVars(gs->getResultExpr());
            }
            return;
        }
        if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(s)) {
            if (uo->getOpcode() == clang::UO_AddrOf) {
                const clang::Expr *sub = stripPtrWrappers(uo->getSubExpr());
                if (const auto *dre = llvm::dyn_cast_or_null<clang::DeclRefExpr>(sub)) {
                    if (const clang::VarDecl *vd = canonicalVar(dre->getDecl())) {
                        if (isPointerVar(vd) ||
                            (!vd->getType().isNull() && vd->getType()->isRecordType())) {
                            EscapedVars_.insert(vd);
                        }
                    }
                } else if (const auto *me = llvm::dyn_cast_or_null<clang::MemberExpr>(sub)) {
                    if (!me->isArrow() && !me->getType().isNull() &&
                        (me->getType()->isPointerType() || me->getType()->isRecordType())) {
                        const clang::Expr *cur = me->getBase();
                        while (cur) {
                            cur = stripPtrWrappers(cur);
                            if (const auto *innerMe = llvm::dyn_cast_or_null<clang::MemberExpr>(cur)) {
                                if (innerMe->isArrow()) break;
                                cur = innerMe->getBase();
                            } else if (const auto *dre = llvm::dyn_cast_or_null<clang::DeclRefExpr>(cur)) {
                                if (const clang::VarDecl *vd = canonicalVar(dre->getDecl())) {
                                    EscapedVars_.insert(vd);
                                }
                                break;
                            } else {
                                break;
                            }
                        }
                    }
                }
            }
        }
        for (const clang::Stmt *child : s->children()) {
            collectEscapedVars(child);
        }
    }

    static bool isSelfAdditiveStep(const clang::VarDecl *lhsVar, const clang::Expr *rhs) {
        const clang::Expr *e = stripPtrWrappers(rhs);
        while (e) {
            e = stripPtrWrappers(e);
            if (!e) return false;
            if (const auto *ce = llvm::dyn_cast<clang::CastExpr>(e)) {
                auto ck = ce->getCastKind();
                if (ck == clang::CK_LValueToRValue || ck == clang::CK_NoOp ||
                    ck == clang::CK_BitCast) {
                    e = ce->getSubExpr();
                    continue;
                }
                return false;
            }
            if (const auto *bo = llvm::dyn_cast<clang::BinaryOperator>(e)) {
                if (bo->getOpcode() == clang::BO_Add) {
                    const clang::Expr *l = bo->getLHS();
                    const clang::Expr *r = bo->getRHS();
                    if (l && !l->getType().isNull() && l->getType()->isPointerType()) {
                        e = l;
                        continue;
                    }
                    if (r && !r->getType().isNull() && r->getType()->isPointerType()) {
                        e = r;
                        continue;
                    }
                    return false;
                }
                if (bo->getOpcode() == clang::BO_Sub) {
                    const clang::Expr *l = bo->getLHS();
                    const clang::Expr *r = bo->getRHS();
                    if (l && !l->getType().isNull() && l->getType()->isPointerType() &&
                        r && !r->getType().isNull() && !r->getType()->isPointerType()) {
                        e = l;
                        continue;
                    }
                    return false;
                }
                return false;
            }
            if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
                return canonicalVar(dre->getDecl()) == lhsVar;
            }
            return false;
        }
        return false;
    }

    void collectMutations(const clang::Stmt *s, MutationSummary &out) const {
        if (!s) return;
        if (llvm::isa<clang::UnaryExprOrTypeTraitExpr>(s) ||
            llvm::isa<clang::OffsetOfExpr>(s)) {
            return;
        }
        if (const auto *gs = llvm::dyn_cast<clang::GenericSelectionExpr>(s)) {
            if (!gs->isResultDependent()) {
                collectMutations(gs->getResultExpr(), out);
            }
            return;
        }
        if (const auto *bo = llvm::dyn_cast<clang::BinaryOperator>(s)) {
            if (bo->getOpcode() == clang::BO_Assign) {
                const clang::Expr *lhs = stripPtrWrappers(bo->getLHS());
                if (const auto *dre = llvm::dyn_cast_or_null<clang::DeclRefExpr>(lhs)) {
                    if (const clang::VarDecl *vd = canonicalVar(dre->getDecl())) {
                        if (isPointerVar(vd)) {
                            if (!isSelfAdditiveStep(vd, bo->getRHS())) {
                                out.reassignedPtrVars.insert(vd);
                            }
                        } else if (!vd->getType().isNull() && vd->getType()->isRecordType()) {
                            out.modifiedStructs.insert(vd);
                        }
                    }
                } else if (const auto *me = llvm::dyn_cast_or_null<clang::MemberExpr>(lhs)) {
                    if (!me->isArrow()) {
                        const clang::Expr *cur = me->getBase();
                        while (cur) {
                            cur = stripPtrWrappers(cur);
                            if (const auto *inner = llvm::dyn_cast_or_null<clang::MemberExpr>(cur)) {
                                if (inner->isArrow()) {
                                    break;
                                }
                                cur = inner->getBase();
                            } else if (const auto *dre = llvm::dyn_cast_or_null<clang::DeclRefExpr>(cur)) {
                                if (const clang::VarDecl *vd = canonicalVar(dre->getDecl())) {
                                    out.modifiedStructs.insert(vd);
                                }
                                break;
                            } else {
                                break;
                            }
                        }
                    }
                }
            } else if (bo->isCompoundAssignmentOp()) {
                const clang::Expr *lhs = stripPtrWrappers(bo->getLHS());
                if (const auto *dre = llvm::dyn_cast_or_null<clang::DeclRefExpr>(lhs)) {
                    const clang::VarDecl *vd = canonicalVar(dre->getDecl());
                    if (vd && isPointerVar(vd) &&
                        bo->getOpcode() != clang::BO_AddAssign &&
                        bo->getOpcode() != clang::BO_SubAssign) {
                        out.reassignedPtrVars.insert(vd);
                    }
                }
            }
        }
        for (const clang::Stmt *child : s->children()) {
            collectMutations(child, out);
        }
    }

    void clearStructFields(const clang::VarDecl *rootVar) {
        for (auto it = FieldEnv_.begin(); it != FieldEnv_.end(); ) {
            if (it->first.root == rootVar) it = FieldEnv_.erase(it);
            else ++it;
        }
        for (auto it = TargetFieldEnv_.begin(); it != TargetFieldEnv_.end(); ) {
            if (it->first.root == rootVar) it = TargetFieldEnv_.erase(it);
            else ++it;
        }
    }

    void applyMutations(const MutationSummary &mut) {
        for (const clang::VarDecl *vd : mut.reassignedPtrVars) {
            Env_.erase(vd);
            TargetEnv_.erase(vd);
        }
        for (const clang::VarDecl *sd : mut.modifiedStructs) {
            clearStructFields(sd);
        }
    }

    EnvState saveEnv() const { return {Env_, FieldEnv_, TargetEnv_, TargetFieldEnv_}; }
    void restoreEnv(const EnvState &st) {
        Env_ = st.vars;
        FieldEnv_ = st.fields;
        TargetEnv_ = st.targetVars;
        TargetFieldEnv_ = st.targetFields;
    }

    void mergeEnvs(const EnvState &a, const EnvState &b) {
        Env_.clear();
        FieldEnv_.clear();
        TargetEnv_.clear();
        TargetFieldEnv_.clear();

        // Keep an automatic origin after a branch merge only when both
        // reachable paths carry an automatic origin (avoids correlated-branch FPs).
        for (const auto &kv : a.vars) {
            auto itb = b.vars.find(kv.first);
            if (itb != b.vars.end() && kv.second.valid() && itb->second.valid()) {
                Env_[kv.first] = isDeeperOrigin(itb->second, kv.second) ? itb->second : kv.second;
            }
        }
        for (const auto &kv : a.fields) {
            auto itb = b.fields.find(kv.first);
            if (itb != b.fields.end() && kv.second.valid() && itb->second.valid()) {
                FieldEnv_[kv.first] = isDeeperOrigin(itb->second, kv.second) ? itb->second : kv.second;
            }
        }
        for (const auto &kv : a.targetVars) {
            auto itb = b.targetVars.find(kv.first);
            if (itb != b.targetVars.end() && kv.second.sameExternal(itb->second)) {
                TargetEnv_[kv.first] = kv.second;
            }
        }
        for (const auto &kv : a.targetFields) {
            auto itb = b.targetFields.find(kv.first);
            if (itb != b.targetFields.end() && kv.second.sameExternal(itb->second)) {
                TargetFieldEnv_[kv.first] = kv.second;
            }
        }
    }

    static bool stmtAlwaysExits(const clang::Stmt *s) {
        if (!s) return false;
        if (llvm::isa<clang::ReturnStmt>(s) ||
            llvm::isa<clang::GotoStmt>(s) ||
            llvm::isa<clang::BreakStmt>(s) ||
            llvm::isa<clang::ContinueStmt>(s)) {
            return true;
        }
        if (const auto *as = llvm::dyn_cast<clang::AttributedStmt>(s)) {
            return stmtAlwaysExits(as->getSubStmt());
        }
        if (const auto *cs = llvm::dyn_cast<clang::CompoundStmt>(s)) {
            if (cs->body_empty()) return false;
            return stmtAlwaysExits(cs->body_back());
        }
        if (const auto *ifs = llvm::dyn_cast<clang::IfStmt>(s)) {
            return ifs->getElse() &&
                   stmtAlwaysExits(ifs->getThen()) &&
                   stmtAlwaysExits(ifs->getElse());
        }
        return false;
    }

    // Build a non-arrow field path rooted at a local record variable.
    bool extractLocalFieldKey(const clang::MemberExpr *me, PtrFieldKey &out) const {
        if (!me || me->isArrow()) return false;
        std::vector<PtrPathStep> rev;
        const clang::Expr *cur = me;
        while (cur) {
            cur = stripPtrWrappers(cur);
            if (const auto *m = llvm::dyn_cast_or_null<clang::MemberExpr>(cur)) {
                if (m->isArrow()) return false;
                const auto *fd = llvm::dyn_cast_or_null<clang::FieldDecl>(m->getMemberDecl());
                if (!fd) return false;
                PtrPathStep step;
                step.isIndex = false;
                step.field = llvm::cast<clang::FieldDecl>(fd->getCanonicalDecl());
                rev.push_back(step);
                cur = m->getBase();
            } else if (const auto *dre = llvm::dyn_cast_or_null<clang::DeclRefExpr>(cur)) {
                const clang::VarDecl *vd = canonicalVar(dre->getDecl());
                if (!vd || !isAutoLocal(vd) || EscapedVars_.count(vd)) {
                    return false;
                }
                out.root = vd;
                out.path.assign(rev.rbegin(), rev.rend());
                return true;
            } else {
                return false;
            }
        }
        return false;
    }

    // Determine whether an lvalue expression lives inside an automatic object
    // of this function (used for `&expr` and array-to-pointer decay).
    R186Origin evalLValueAutoOrigin(const clang::Expr *e) const {
        e = stripPtrWrappers(e);
        if (!e) return {};

        if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
            const clang::VarDecl *vd = canonicalVar(dre->getDecl());
            if (isAutoLocal(vd)) {
                R186Origin o;
                o.var = vd;
                o.scopeId = scopeOf(vd);
                o.name = vd->getNameAsString();
                return o;
            }
            return {};
        }

        if (const auto *ase = llvm::dyn_cast<clang::ArraySubscriptExpr>(e)) {
            return evalAutoOrigin(ase->getBase(), true);
        }

        if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(e)) {
            if (me->isArrow()) {
                return evalAutoOrigin(me->getBase(), true);
            }
            return evalLValueAutoOrigin(me->getBase());
        }

        if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(e)) {
            if (uo->getOpcode() == clang::UO_Deref) {
                return evalAutoOrigin(uo->getSubExpr(), true);
            }
            return {};
        }

        if (const auto *cle = llvm::dyn_cast<clang::CompoundLiteralExpr>(e)) {
            if (!cle->isFileScope()) {
                R186Origin o;
                o.compLit = cle;
                o.scopeId = CurrentScope_;
                o.name = "<compound literal>";
                return o;
            }
            return {};
        }

        return {};
    }

    R186Origin evalPointerLoadAutoOrigin(const clang::Expr *lval) const {
        lval = stripPtrWrappers(lval);
        if (!lval) return {};

        if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(lval)) {
            const clang::VarDecl *vd = canonicalVar(dre->getDecl());
            if (!vd || EscapedVars_.count(vd)) return {};
            auto it = Env_.find(vd);
            if (it != Env_.end()) {
                return it->second;
            }
            return {};
        }

        if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(lval)) {
            PtrFieldKey fk;
            if (extractLocalFieldKey(me, fk)) {
                auto it = FieldEnv_.find(fk);
                if (it != FieldEnv_.end()) {
                    return it->second;
                }
            }
            return {};
        }

        return {};
    }

    // Determine whether a pointer-valued expression points to an automatic
    // object of this function.
    R186Origin evalAutoOrigin(const clang::Expr *e, bool allowEitherBranch) const {
        e = stripPtrWrappers(e);
        if (!e || isNullPointerExpr(e, Ctx_.ast)) {
            return {};
        }

        if (const auto *ce = llvm::dyn_cast<clang::CastExpr>(e)) {
            const clang::Expr *sub = ce->getSubExpr();
            auto ck = ce->getCastKind();
            if (ck == clang::CK_ArrayToPointerDecay) {
                return evalLValueAutoOrigin(sub);
            }
            if (ck == clang::CK_FunctionToPointerDecay ||
                ck == clang::CK_NullToPointer ||
                ck == clang::CK_IntegralToPointer) {
                return {};
            }
            if (ck == clang::CK_NoOp || ck == clang::CK_BitCast) {
                if (sub && !sub->getType().isNull() &&
                    (sub->getType()->isPointerType() || sub->getType()->isArrayType())) {
                    return evalAutoOrigin(sub, allowEitherBranch);
                }
                return {};
            }
            if (ck == clang::CK_LValueToRValue) {
                return evalPointerLoadAutoOrigin(sub);
            }
            return {};
        }

        if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(e)) {
            if (uo->getOpcode() == clang::UO_AddrOf) {
                return evalLValueAutoOrigin(uo->getSubExpr());
            }
            if (uo->isIncrementDecrementOp()) {
                return evalPointerLoadAutoOrigin(uo->getSubExpr());
            }
            return {};
        }

        if (const auto *bo = llvm::dyn_cast<clang::BinaryOperator>(e)) {
            const auto op = bo->getOpcode();
            if (op == clang::BO_Add) {
                const clang::Expr *l = bo->getLHS();
                const clang::Expr *r = bo->getRHS();
                if (l && !l->getType().isNull() && l->getType()->isPointerType()) {
                    return evalAutoOrigin(l, allowEitherBranch);
                }
                if (r && !r->getType().isNull() && r->getType()->isPointerType()) {
                    return evalAutoOrigin(r, allowEitherBranch);
                }
                return {};
            }
            if (op == clang::BO_Sub) {
                const clang::Expr *l = bo->getLHS();
                const clang::Expr *r = bo->getRHS();
                if (l && !l->getType().isNull() && l->getType()->isPointerType() &&
                    r && !r->getType().isNull() && !r->getType()->isPointerType()) {
                    return evalAutoOrigin(l, allowEitherBranch);
                }
                return {};
            }
            if (op == clang::BO_AddAssign || op == clang::BO_SubAssign) {
                return evalPointerLoadAutoOrigin(bo->getLHS());
            }
            if (op == clang::BO_Assign || op == clang::BO_Comma) {
                return evalAutoOrigin(bo->getRHS(), allowEitherBranch);
            }
            return {};
        }

        if (const auto *co = llvm::dyn_cast<clang::ConditionalOperator>(e)) {
            R186Origin tb = evalAutoOrigin(co->getTrueExpr(), allowEitherBranch);
            R186Origin fb = evalAutoOrigin(co->getFalseExpr(), allowEitherBranch);
            if (tb.valid() && fb.valid()) {
                return isDeeperOrigin(fb, tb) ? fb : tb;
            }
            if (allowEitherBranch) {
                return tb.valid() ? tb : fb;
            }
            return {};
        }

        if (const auto *gs = llvm::dyn_cast<clang::GenericSelectionExpr>(e)) {
            if (!gs->isResultDependent()) {
                return evalAutoOrigin(gs->getResultExpr(), allowEitherBranch);
            }
            return {};
        }

        if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
            if (!dre->getType().isNull() && dre->getType()->isArrayType()) {
                return evalLValueAutoOrigin(dre);
            }
            return evalPointerLoadAutoOrigin(dre);
        }

        if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(e)) {
            if (!me->getType().isNull() && me->getType()->isArrayType()) {
                return evalLValueAutoOrigin(me);
            }
            return evalPointerLoadAutoOrigin(me);
        }

        return {};
    }

    // Find an escaping automatic origin in a returned or assigned RHS value,
    // including local structs whose pointer fields hold automatic addresses.
    R186Origin findEscapingOrigin(const clang::Expr *rhs) const {
        rhs = stripPtrWrappers(rhs);
        if (!rhs || rhs->getType().isNull()) {
            return {};
        }
        if (rhs->getType()->isPointerType() || rhs->getType()->isArrayType()) {
            return evalAutoOrigin(rhs, true);
        }
        if (rhs->getType()->isRecordType()) {
            return findRecordAutoOrigin(rhs);
        }
        return {};
    }

    R186Origin findInitListAutoOrigin(const clang::InitListExpr *ile) const {
        if (!ile) return {};
        R186Origin best;
        for (const clang::Expr *init : ile->inits()) {
            if (!init) continue;
            R186Origin cur;
            if (const auto *subIle = llvm::dyn_cast<clang::InitListExpr>(stripPtrWrappers(init))) {
                cur = findInitListAutoOrigin(subIle);
            } else {
                cur = findEscapingOrigin(init);
            }
            if (cur.valid() && (!best.valid() || isDeeperOrigin(cur, best))) {
                best = cur;
            }
        }
        return best;
    }

    R186Origin findRecordAutoOrigin(const clang::Expr *e) const {
        e = stripPtrWrappers(e);
        if (!e) return {};
        if (const auto *ce = llvm::dyn_cast<clang::CastExpr>(e)) {
            if (ce->getCastKind() == clang::CK_LValueToRValue ||
                ce->getCastKind() == clang::CK_NoOp) {
                return findRecordAutoOrigin(ce->getSubExpr());
            }
            return {};
        }
        if (const auto *co = llvm::dyn_cast<clang::ConditionalOperator>(e)) {
            R186Origin t = findRecordAutoOrigin(co->getTrueExpr());
            R186Origin f = findRecordAutoOrigin(co->getFalseExpr());
            if (t.valid() && f.valid()) {
                return isDeeperOrigin(f, t) ? f : t;
            }
            return t.valid() ? t : f;
        }
        if (const auto *ile = llvm::dyn_cast<clang::InitListExpr>(e)) {
            return findInitListAutoOrigin(ile);
        }
        if (const auto *cle = llvm::dyn_cast<clang::CompoundLiteralExpr>(e)) {
            if (const auto *ile = llvm::dyn_cast_or_null<clang::InitListExpr>(
                    stripPtrWrappers(cle->getInitializer()))) {
                return findInitListAutoOrigin(ile);
            }
            return {};
        }
        if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
            const clang::VarDecl *vd = canonicalVar(dre->getDecl());
            if (!vd || !isAutoLocal(vd) || EscapedVars_.count(vd)) return {};
            R186Origin best;
            for (const auto &kv : FieldEnv_) {
                if (kv.first.root == vd && kv.second.valid()) {
                    if (!best.valid() || isDeeperOrigin(kv.second, best)) {
                        best = kv.second;
                    }
                }
            }
            return best;
        }
        if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(e)) {
            PtrFieldKey prefix;
            if (!extractLocalFieldKey(me, prefix)) return {};
            R186Origin best;
            for (const auto &kv : FieldEnv_) {
                if (kv.first.root != prefix.root || kv.first.path.size() < prefix.path.size()) {
                    continue;
                }
                bool match = true;
                for (size_t i = 0; i < prefix.path.size(); ++i) {
                    if (kv.first.path[i] != prefix.path[i]) {
                        match = false;
                        break;
                    }
                }
                if (match && kv.second.valid()) {
                    if (!best.valid() || isDeeperOrigin(kv.second, best)) {
                        best = kv.second;
                    }
                }
            }
            return best;
        }
        return {};
    }

    // Classify the storage targeted by writing to lvalue `lhs`.
    R186Target classifyAssignTarget(const clang::Expr *lhs) const {
        lhs = stripPtrWrappers(lhs);
        if (!lhs) return {};

        if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(lhs)) {
            const clang::VarDecl *vd = canonicalVar(dre->getDecl());
            if (!vd) return {};
            if (!vd->hasLocalStorage() ||
                vd->getStorageClass() == clang::SC_Static ||
                vd->getStorageClass() == clang::SC_Extern) {
                return {R186TargetKind::GlobalOrStatic, vd->getNameAsString(), 0};
            }
            if (isAutoLocal(vd)) {
                return {R186TargetKind::Local, vd->getNameAsString(), scopeOf(vd)};
            }
            return {};
        }

        if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(lhs)) {
            if (me->isArrow()) {
                return classifyPointerTarget(me->getBase());
            }
            return classifyAssignTarget(me->getBase());
        }

        if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(lhs)) {
            if (uo->getOpcode() == clang::UO_Deref) {
                return classifyPointerTarget(uo->getSubExpr());
            }
            return {};
        }

        if (const auto *ase = llvm::dyn_cast<clang::ArraySubscriptExpr>(lhs)) {
            const clang::Expr *base = stripPtrWrappers(ase->getBase());
            if (const auto *ce = llvm::dyn_cast_or_null<clang::CastExpr>(base)) {
                if (ce->getCastKind() == clang::CK_ArrayToPointerDecay) {
                    return classifyAssignTarget(ce->getSubExpr());
                }
            }
            return classifyPointerTarget(base);
        }

        return {};
    }

    // Classify the storage pointed to by `ptrExpr` (used when writing through
    // `*ptrExpr`, `ptrExpr->field`, or `ptrExpr[i]`).
    R186Target classifyPointerTarget(const clang::Expr *ptrExpr) const {
        ptrExpr = stripPtrWrappers(ptrExpr);
        if (!ptrExpr || isNullPointerExpr(ptrExpr, Ctx_.ast)) {
            return {};
        }

        // First: if the pointer points into a tracked local object, the store
        // lands in that local's scope (so same-block indirect writes stay clean
        // while outer-block local stores are caught).
        R186Origin localDest = evalAutoOrigin(ptrExpr, false);
        if (localDest.valid()) {
            return {R186TargetKind::Local, localDest.name, localDest.scopeId};
        }

        if (const auto *ce = llvm::dyn_cast<clang::CastExpr>(ptrExpr)) {
            const clang::Expr *sub = ce->getSubExpr();
            auto ck = ce->getCastKind();
            if (ck == clang::CK_ArrayToPointerDecay) {
                return classifyAssignTarget(sub);
            }
            if (ck == clang::CK_NoOp || ck == clang::CK_BitCast) {
                if (sub && !sub->getType().isNull() &&
                    (sub->getType()->isPointerType() || sub->getType()->isArrayType())) {
                    return classifyPointerTarget(sub);
                }
                return {};
            }
            if (ck == clang::CK_LValueToRValue) {
                return classifyPointerLoadTarget(sub);
            }
            return {};
        }

        if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(ptrExpr)) {
            if (uo->getOpcode() == clang::UO_AddrOf) {
                return classifyAssignTarget(uo->getSubExpr());
            }
            if (uo->isIncrementDecrementOp()) {
                return classifyPointerLoadTarget(uo->getSubExpr());
            }
            return {};
        }

        if (const auto *bo = llvm::dyn_cast<clang::BinaryOperator>(ptrExpr)) {
            const auto op = bo->getOpcode();
            if (op == clang::BO_Add) {
                const clang::Expr *l = bo->getLHS();
                const clang::Expr *r = bo->getRHS();
                if (l && !l->getType().isNull() && l->getType()->isPointerType()) {
                    return classifyPointerTarget(l);
                }
                if (r && !r->getType().isNull() && r->getType()->isPointerType()) {
                    return classifyPointerTarget(r);
                }
                return {};
            }
            if (op == clang::BO_Sub) {
                const clang::Expr *l = bo->getLHS();
                const clang::Expr *r = bo->getRHS();
                if (l && !l->getType().isNull() && l->getType()->isPointerType() &&
                    r && !r->getType().isNull() && !r->getType()->isPointerType()) {
                    return classifyPointerTarget(l);
                }
                return {};
            }
            if (op == clang::BO_AddAssign || op == clang::BO_SubAssign) {
                return classifyPointerLoadTarget(bo->getLHS());
            }
            if (op == clang::BO_Assign || op == clang::BO_Comma) {
                return classifyPointerTarget(bo->getRHS());
            }
            return {};
        }

        if (const auto *co = llvm::dyn_cast<clang::ConditionalOperator>(ptrExpr)) {
            R186Target t = classifyPointerTarget(co->getTrueExpr());
            R186Target f = classifyPointerTarget(co->getFalseExpr());
            if (t.validExternal()) return t;
            if (f.validExternal()) return f;
            return {};
        }

        if (const auto *gs = llvm::dyn_cast<clang::GenericSelectionExpr>(ptrExpr)) {
            if (!gs->isResultDependent()) {
                return classifyPointerTarget(gs->getResultExpr());
            }
            return {};
        }

        if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(ptrExpr)) {
            if (!dre->getType().isNull() && dre->getType()->isArrayType()) {
                return classifyAssignTarget(dre);
            }
            return classifyPointerLoadTarget(dre);
        }

        if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(ptrExpr)) {
            if (!me->getType().isNull() && me->getType()->isArrayType()) {
                return classifyAssignTarget(me);
            }
            return classifyPointerLoadTarget(me);
        }

        return {};
    }

    R186Target classifyPointerLoadTarget(const clang::Expr *lval) const {
        lval = stripPtrWrappers(lval);
        if (!lval) return {};

        if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(lval)) {
            const clang::VarDecl *vd = canonicalVar(dre->getDecl());
            if (!vd) return {};
            if (llvm::isa<clang::ParmVarDecl>(vd)) {
                return {R186TargetKind::OutParam, vd->getNameAsString(), 0};
            }
            if (!vd->hasLocalStorage() ||
                vd->getStorageClass() == clang::SC_Static ||
                vd->getStorageClass() == clang::SC_Extern) {
                return {R186TargetKind::GlobalOrStatic, vd->getNameAsString(), 0};
            }
            if (!EscapedVars_.count(vd)) {
                auto it = TargetEnv_.find(vd);
                if (it != TargetEnv_.end()) {
                    return it->second;
                }
            }
            return {};
        }

        if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(lval)) {
            if (me->isArrow()) {
                return classifyPointerTarget(me->getBase());
            }
            PtrFieldKey fk;
            if (extractLocalFieldKey(me, fk)) {
                auto it = TargetFieldEnv_.find(fk);
                if (it != TargetFieldEnv_.end()) {
                    return it->second;
                }
                return {};
            }
            // Non-arrow member of a non-local struct (global/static struct holding a pointer).
            R186Target baseT = classifyAssignTarget(me->getBase());
            if (baseT.validExternal()) {
                return baseT;
            }
            return {};
        }

        if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(lval)) {
            if (uo->getOpcode() == clang::UO_Deref) {
                return classifyPointerTarget(uo->getSubExpr());
            }
            return {};
        }

        if (const auto *ase = llvm::dyn_cast<clang::ArraySubscriptExpr>(lval)) {
            const clang::Expr *base = stripPtrWrappers(ase->getBase());
            if (const auto *ce = llvm::dyn_cast_or_null<clang::CastExpr>(base)) {
                if (ce->getCastKind() == clang::CK_ArrayToPointerDecay) {
                    R186Target baseT = classifyAssignTarget(ce->getSubExpr());
                    if (baseT.validExternal()) return baseT;
                    return {};
                }
            }
            return classifyPointerTarget(base);
        }

        return {};
    }

    bool targetEscapesOrigin(const R186Target &target, const R186Origin &origin) const {
        if (!origin.valid()) return false;
        switch (target.kind) {
        case R186TargetKind::Return:
        case R186TargetKind::OutParam:
        case R186TargetKind::GlobalOrStatic:
            return true;
        case R186TargetKind::Local:
            return scopeStrictlyOutlives(target.localScopeId, origin.scopeId);
        case R186TargetKind::None:
            return false;
        }
        return false;
    }

    void reportEscape(clang::SourceLocation loc,
                      const R186Origin &origin,
                      const R186Target &target) {
        const clang::SourceManager &sm = Ctx_.ast.getSourceManager();
        if (!Ctx_.locInSlice(loc) || sm.isInSystemHeader(sm.getSpellingLoc(loc))) {
            return;
        }
        std::string objDesc = origin.compLit
            ? "automatic compound literal"
            : ("automatic object '" + origin.name + "'");
        std::string msg;
        switch (target.kind) {
        case R186TargetKind::Return:
            msg = "Address of " + objDesc + " escapes function via return.";
            break;
        case R186TargetKind::OutParam:
            msg = "Address of " + objDesc + " escapes through parameter '" +
                  target.name + "'.";
            break;
        case R186TargetKind::GlobalOrStatic:
            msg = "Address of " + objDesc + " escapes into static or file-scope pointer '" +
                  target.name + "'.";
            break;
        case R186TargetKind::Local:
            msg = "Address of " + objDesc + " escapes into longer-lived local '" +
                  target.name + "'.";
            break;
        case R186TargetKind::None:
            return;
        }
        Ctx_.addM25Diag("T-M25-R18-6", loc, msg, kR186Hint);
    }

    void assignPointerVar(const clang::VarDecl *vd, const clang::Expr *rhs) {
        if (!vd || !isPointerVar(vd) || !isAutoLocal(vd)) {
            return;
        }
        if (EscapedVars_.count(vd) || !rhs) {
            Env_.erase(vd);
            TargetEnv_.erase(vd);
            return;
        }
        R186Origin orig = evalAutoOrigin(rhs, true);
        if (orig.valid()) {
            Env_[vd] = std::move(orig);
            TargetEnv_.erase(vd);
            return;
        }
        Env_.erase(vd);
        R186Target ext = classifyPointerTarget(rhs);
        if (ext.validExternal()) {
            TargetEnv_[vd] = std::move(ext);
        } else {
            TargetEnv_.erase(vd);
        }
    }

    void applyInitListToStruct(const clang::VarDecl *rootVar,
                               const clang::RecordDecl *rd,
                               const clang::InitListExpr *ile,
                               std::vector<PtrPathStep> &path) {
        if (!rootVar || !rd || !ile) return;
        const clang::RecordDecl *def = rd->getDefinition();
        if (!def) return;
        if (def->isUnion()) {
            const clang::FieldDecl *initField = ile->getInitializedFieldInUnion();
            if (!initField || ile->getNumInits() == 0) return;
            const clang::Expr *init = stripPtrWrappers(ile->getInit(0));
            if (!init) return;
            PtrPathStep step;
            step.isIndex = false;
            step.field = llvm::cast<clang::FieldDecl>(initField->getCanonicalDecl());
            path.push_back(step);
            if (!initField->getType().isNull() && initField->getType()->isPointerType()) {
                R186Origin orig = evalAutoOrigin(init, true);
                if (orig.valid()) {
                    FieldEnv_[{rootVar, path}] = std::move(orig);
                } else {
                    R186Target ext = classifyPointerTarget(init);
                    if (ext.validExternal()) {
                        TargetFieldEnv_[{rootVar, path}] = std::move(ext);
                    }
                }
            } else if (const auto *subIle = llvm::dyn_cast<clang::InitListExpr>(init)) {
                if (const auto *rt = initField->getType()->getAs<clang::RecordType>()) {
                    applyInitListToStruct(rootVar, rt->getDecl(), subIle, path);
                }
            }
            path.pop_back();
            return;
        }

        unsigned idx = 0;
        for (const clang::FieldDecl *f : def->fields()) {
            if (!f || f->isUnnamedBitField()) continue;
            if (idx >= ile->getNumInits()) break;
            const clang::Expr *init = stripPtrWrappers(ile->getInit(idx));
            ++idx;
            if (!init) continue;
            PtrPathStep step;
            step.isIndex = false;
            step.field = llvm::cast<clang::FieldDecl>(f->getCanonicalDecl());
            path.push_back(step);
            if (!f->getType().isNull() && f->getType()->isPointerType()) {
                R186Origin orig = evalAutoOrigin(init, true);
                if (orig.valid()) {
                    FieldEnv_[{rootVar, path}] = std::move(orig);
                } else {
                    R186Target ext = classifyPointerTarget(init);
                    if (ext.validExternal()) {
                        TargetFieldEnv_[{rootVar, path}] = std::move(ext);
                    }
                }
            } else if (const auto *subIle = llvm::dyn_cast<clang::InitListExpr>(init)) {
                if (!f->getType().isNull()) {
                    if (const auto *rt = f->getType()->getAs<clang::RecordType>()) {
                        applyInitListToStruct(rootVar, rt->getDecl(), subIle, path);
                    }
                }
            }
            path.pop_back();
        }
    }

    void copyRecordFields(const clang::VarDecl *dstVar, const clang::Expr *rhs) {
        if (!dstVar || !isAutoLocal(dstVar) || EscapedVars_.count(dstVar)) return;
        clearStructFields(dstVar);
        rhs = stripPtrWrappers(rhs);
        while (const auto *ce = llvm::dyn_cast_or_null<clang::CastExpr>(rhs)) {
            if (ce->getCastKind() == clang::CK_LValueToRValue ||
                ce->getCastKind() == clang::CK_NoOp) {
                rhs = stripPtrWrappers(ce->getSubExpr());
            } else {
                break;
            }
        }
        if (!rhs) return;
        if (const auto *ile = llvm::dyn_cast<clang::InitListExpr>(rhs)) {
            if (!dstVar->getType().isNull()) {
                if (const auto *rt = dstVar->getType()->getAs<clang::RecordType>()) {
                    std::vector<PtrPathStep> path;
                    applyInitListToStruct(dstVar, rt->getDecl(), ile, path);
                }
            }
            return;
        }
        if (const auto *cle = llvm::dyn_cast<clang::CompoundLiteralExpr>(rhs)) {
            if (const auto *ile = llvm::dyn_cast_or_null<clang::InitListExpr>(
                    stripPtrWrappers(cle->getInitializer()))) {
                if (!dstVar->getType().isNull()) {
                    if (const auto *rt = dstVar->getType()->getAs<clang::RecordType>()) {
                        std::vector<PtrPathStep> path;
                        applyInitListToStruct(dstVar, rt->getDecl(), ile, path);
                    }
                }
            }
            return;
        }
        if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(rhs)) {
            const clang::VarDecl *srcVar = canonicalVar(dre->getDecl());
            if (!srcVar || srcVar == dstVar || !isAutoLocal(srcVar) ||
                EscapedVars_.count(srcVar)) {
                return;
            }
            std::vector<std::pair<PtrFieldKey, R186Origin>> addOrigins;
            for (const auto &kv : FieldEnv_) {
                if (kv.first.root == srcVar) {
                    addOrigins.push_back({{dstVar, kv.first.path}, kv.second});
                }
            }
            for (auto &item : addOrigins) {
                FieldEnv_[std::move(item.first)] = std::move(item.second);
            }
            std::vector<std::pair<PtrFieldKey, R186Target>> addTargets;
            for (const auto &kv : TargetFieldEnv_) {
                if (kv.first.root == srcVar) {
                    addTargets.push_back({{dstVar, kv.first.path}, kv.second});
                }
            }
            for (auto &item : addTargets) {
                TargetFieldEnv_[std::move(item.first)] = std::move(item.second);
            }
        }
    }

    void walkAssignLhsSubexprs(const clang::Expr *lhs) {
        lhs = stripPtrWrappers(lhs);
        if (!lhs) return;
        if (llvm::isa<clang::DeclRefExpr>(lhs)) {
            return;
        }
        if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(lhs)) {
            if (uo->getOpcode() == clang::UO_Deref) {
                walkExpr(uo->getSubExpr());
                return;
            }
        }
        if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(lhs)) {
            if (me->isArrow()) {
                walkExpr(me->getBase());
            } else {
                walkAssignLhsSubexprs(me->getBase());
            }
            return;
        }
        if (const auto *ase = llvm::dyn_cast<clang::ArraySubscriptExpr>(lhs)) {
            walkExpr(ase->getIdx());
            const clang::Expr *base = stripPtrWrappers(ase->getBase());
            if (const auto *ce = llvm::dyn_cast_or_null<clang::CastExpr>(base)) {
                if (ce->getCastKind() == clang::CK_ArrayToPointerDecay) {
                    walkAssignLhsSubexprs(ce->getSubExpr());
                    return;
                }
            }
            walkExpr(base);
            return;
        }
        walkExpr(lhs);
    }

    void walkExpr(const clang::Expr *e) {
        if (!e) return;
        if (llvm::isa<clang::UnaryExprOrTypeTraitExpr>(e) ||
            llvm::isa<clang::OffsetOfExpr>(e)) {
            return;
        }
        if (const auto *gs = llvm::dyn_cast<clang::GenericSelectionExpr>(e)) {
            if (!gs->isResultDependent()) {
                walkExpr(gs->getResultExpr());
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
            const auto op = bo->getOpcode();
            if (op == clang::BO_Assign) {
                walkExpr(bo->getRHS());
                walkAssignLhsSubexprs(bo->getLHS());

                R186Target target = classifyAssignTarget(bo->getLHS());
                R186Origin origin = findEscapingOrigin(bo->getRHS());
                if (targetEscapesOrigin(target, origin)) {
                    reportEscape(bo->getOperatorLoc(), origin, target);
                }

                const clang::Expr *lhs = stripPtrWrappers(bo->getLHS());
                if (const auto *dre = llvm::dyn_cast_or_null<clang::DeclRefExpr>(lhs)) {
                    if (const clang::VarDecl *vd = canonicalVar(dre->getDecl())) {
                        if (isPointerVar(vd)) {
                            assignPointerVar(vd, bo->getRHS());
                        } else if (!vd->getType().isNull() && vd->getType()->isRecordType()) {
                            copyRecordFields(vd, bo->getRHS());
                        }
                    }
                } else if (const auto *me = llvm::dyn_cast_or_null<clang::MemberExpr>(lhs)) {
                    PtrFieldKey fk;
                    if (extractLocalFieldKey(me, fk)) {
                        if (!me->getType().isNull() && me->getType()->isPointerType()) {
                            R186Origin fOrig = evalAutoOrigin(bo->getRHS(), true);
                            if (fOrig.valid()) {
                                FieldEnv_[fk] = std::move(fOrig);
                                TargetFieldEnv_.erase(fk);
                            } else {
                                FieldEnv_.erase(fk);
                                R186Target ext = classifyPointerTarget(bo->getRHS());
                                if (ext.validExternal()) {
                                    TargetFieldEnv_[fk] = std::move(ext);
                                } else {
                                    TargetFieldEnv_.erase(fk);
                                }
                            }
                        } else {
                            clearStructFields(fk.root);
                        }
                    }
                }
                return;
            }
            if (bo->isCompoundAssignmentOp()) {
                walkExpr(bo->getRHS());
                walkAssignLhsSubexprs(bo->getLHS());
                const clang::Expr *lhs = stripPtrWrappers(bo->getLHS());
                if (const auto *dre = llvm::dyn_cast_or_null<clang::DeclRefExpr>(lhs)) {
                    const clang::VarDecl *vd = canonicalVar(dre->getDecl());
                    if (vd && isPointerVar(vd) &&
                        op != clang::BO_AddAssign && op != clang::BO_SubAssign) {
                        Env_.erase(vd);
                        TargetEnv_.erase(vd);
                    }
                }
                return;
            }
            if (op == clang::BO_Comma) {
                walkExpr(bo->getLHS());
                walkExpr(bo->getRHS());
                return;
            }
            if (bo->isLogicalOp()) {
                walkExpr(bo->getLHS());
                EnvState beforeRhs = saveEnv();
                walkExpr(bo->getRHS());
                EnvState afterRhs = saveEnv();
                mergeEnvs(beforeRhs, afterRhs);
                return;
            }
            walkExpr(bo->getLHS());
            walkExpr(bo->getRHS());
            return;
        }
        if (const auto *co = llvm::dyn_cast<clang::ConditionalOperator>(e)) {
            walkExpr(co->getCond());
            EnvState before = saveEnv();
            walkExpr(co->getTrueExpr());
            EnvState afterTrue = saveEnv();
            restoreEnv(before);
            walkExpr(co->getFalseExpr());
            EnvState afterFalse = saveEnv();
            mergeEnvs(afterTrue, afterFalse);
            return;
        }
        if (const auto *call = llvm::dyn_cast<clang::CallExpr>(e)) {
            walkExpr(call->getCallee());
            for (const clang::Expr *arg : call->arguments()) {
                walkExpr(arg);
            }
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

    // Walk a statement that introduces a block scope even when written without
    // braces (e.g. a single-statement if/else/loop body with a compound literal).
    void walkScopedSubStmt(const clang::Stmt *s) {
        if (!s) return;
        if (llvm::isa<clang::CompoundStmt>(s)) {
            walkStmt(s);
            return;
        }
        int prevScope = pushScope();
        walkStmt(s);
        CurrentScope_ = prevScope;
    }

    void walkStmt(const clang::Stmt *s) {
        if (!s) return;
        if (const auto *cs = llvm::dyn_cast<clang::CompoundStmt>(s)) {
            int prevScope = pushScope();
            for (const clang::Stmt *child : cs->body()) {
                walkStmt(child);
            }
            CurrentScope_ = prevScope;
            return;
        }
        if (const auto *ds = llvm::dyn_cast<clang::DeclStmt>(s)) {
            for (const clang::Decl *d : ds->decls()) {
                const auto *vd = llvm::dyn_cast<clang::VarDecl>(d);
                if (!vd) continue;
                const clang::VarDecl *canon = canonicalVar(vd);
                const bool isAuto = vd->hasLocalStorage() &&
                                    vd->getStorageClass() != clang::SC_Static &&
                                    vd->getStorageClass() != clang::SC_Extern;
                if (isAuto) {
                    VarScope_[canon] = CurrentScope_;
                }
                if (vd->hasInit()) {
                    walkExpr(vd->getInit());
                    if (!isAuto) {
                        R186Origin orig = findEscapingOrigin(vd->getInit());
                        if (orig.valid()) {
                            reportEscape(
                                vd->getLocation(),
                                orig,
                                {R186TargetKind::GlobalOrStatic, vd->getNameAsString(), 0});
                        }
                    } else if (isPointerVar(canon)) {
                        assignPointerVar(canon, vd->getInit());
                    } else if (!canon->getType().isNull() && canon->getType()->isRecordType()) {
                        copyRecordFields(canon, vd->getInit());
                    }
                } else if (isAuto && isPointerVar(canon)) {
                    Env_.erase(canon);
                    TargetEnv_.erase(canon);
                }
            }
            return;
        }
        if (const auto *ifs = llvm::dyn_cast<clang::IfStmt>(s)) {
            int prevScope = CurrentScope_;
            bool pushed = false;
            if (ifs->getInit()) {
                prevScope = pushScope();
                pushed = true;
                walkStmt(ifs->getInit());
            }
            walkExpr(ifs->getCond());
            EnvState before = saveEnv();
            walkScopedSubStmt(ifs->getThen());
            EnvState afterThen = saveEnv();
            const bool thenExits = stmtAlwaysExits(ifs->getThen());
            restoreEnv(before);
            bool elseExits = false;
            if (ifs->getElse()) {
                walkScopedSubStmt(ifs->getElse());
                elseExits = stmtAlwaysExits(ifs->getElse());
            }
            EnvState afterElse = saveEnv();
            if (thenExits && !elseExits) {
                restoreEnv(afterElse);
            } else if (!thenExits && elseExits) {
                restoreEnv(afterThen);
            } else {
                mergeEnvs(afterThen, afterElse);
            }
            if (pushed) {
                CurrentScope_ = prevScope;
            }
            return;
        }
        if (const auto *sw = llvm::dyn_cast<clang::SwitchStmt>(s)) {
            int prevScope = CurrentScope_;
            bool pushed = false;
            if (sw->getInit()) {
                prevScope = pushScope();
                pushed = true;
                walkStmt(sw->getInit());
            }
            walkExpr(sw->getCond());
            MutationSummary mut;
            collectMutations(sw->getBody(), mut);
            EnvState before = saveEnv();
            applyMutations(mut);
            EnvState caseBase = saveEnv();
            walkSwitchBody(sw->getBody(), caseBase);
            restoreEnv(before);
            applyMutations(mut);
            if (pushed) {
                CurrentScope_ = prevScope;
            }
            return;
        }
        if (const auto *ls = llvm::dyn_cast<clang::LabelStmt>(s)) {
            Env_.clear();
            FieldEnv_.clear();
            TargetEnv_.clear();
            TargetFieldEnv_.clear();
            walkStmt(ls->getSubStmt());
            return;
        }
        if (const auto *ws = llvm::dyn_cast<clang::WhileStmt>(s)) {
            MutationSummary mut;
            collectMutations(ws->getCond(), mut);
            collectMutations(ws->getBody(), mut);
            EnvState before = saveEnv();
            applyMutations(mut);
            walkExpr(ws->getCond());
            walkScopedSubStmt(ws->getBody());
            restoreEnv(before);
            applyMutations(mut);
            return;
        }
        if (const auto *ds = llvm::dyn_cast<clang::DoStmt>(s)) {
            MutationSummary mut;
            collectMutations(ds->getBody(), mut);
            collectMutations(ds->getCond(), mut);
            EnvState before = saveEnv();
            applyMutations(mut);
            walkScopedSubStmt(ds->getBody());
            walkExpr(ds->getCond());
            restoreEnv(before);
            applyMutations(mut);
            return;
        }
        if (const auto *fs = llvm::dyn_cast<clang::ForStmt>(s)) {
            int prevScope = CurrentScope_;
            bool pushed = false;
            if (fs->getInit()) {
                if (llvm::isa<clang::DeclStmt>(fs->getInit())) {
                    prevScope = pushScope();
                    pushed = true;
                }
                walkStmt(fs->getInit());
            }
            MutationSummary mut;
            collectMutations(fs->getCond(), mut);
            collectMutations(fs->getBody(), mut);
            collectMutations(fs->getInc(), mut);
            EnvState afterInit = saveEnv();
            applyMutations(mut);
            walkExpr(fs->getCond());
            walkScopedSubStmt(fs->getBody());
            walkExpr(fs->getInc());
            restoreEnv(afterInit);
            applyMutations(mut);
            if (pushed) {
                CurrentScope_ = prevScope;
            }
            return;
        }
        if (const auto *rs = llvm::dyn_cast<clang::ReturnStmt>(s)) {
            if (rs->getRetValue()) {
                walkExpr(rs->getRetValue());
                R186Origin orig = findEscapingOrigin(rs->getRetValue());
                if (orig.valid()) {
                    reportEscape(
                        rs->getReturnLoc(),
                        orig,
                        {R186TargetKind::Return, "", 0});
                }
            }
            return;
        }
        if (llvm::isa<clang::GotoStmt>(s) ||
            llvm::isa<clang::BreakStmt>(s) ||
            llvm::isa<clang::ContinueStmt>(s) ||
            llvm::isa<clang::NullStmt>(s)) {
            return;
        }
        if (const auto *as = llvm::dyn_cast<clang::AttributedStmt>(s)) {
            walkStmt(as->getSubStmt());
            return;
        }
        if (const auto *cs = llvm::dyn_cast<clang::CaseStmt>(s)) {
            walkStmt(cs->getSubStmt());
            return;
        }
        if (const auto *df = llvm::dyn_cast<clang::DefaultStmt>(s)) {
            walkStmt(df->getSubStmt());
            return;
        }
        if (const auto *e = llvm::dyn_cast<clang::Expr>(s)) {
            walkExpr(e);
            return;
        }
        for (const clang::Stmt *child : s->children()) {
            walkStmt(child);
        }
    }

    void walkSwitchBody(const clang::Stmt *s, const EnvState &caseBase) {
        if (!s) return;
        if (const auto *cs = llvm::dyn_cast<clang::CompoundStmt>(s)) {
            int prevScope = pushScope();
            for (const clang::Stmt *child : cs->body()) {
                if (const auto *c = llvm::dyn_cast<clang::CaseStmt>(child)) {
                    restoreEnv(caseBase);
                    walkSwitchBody(c->getSubStmt(), caseBase);
                } else if (const auto *d = llvm::dyn_cast<clang::DefaultStmt>(child)) {
                    restoreEnv(caseBase);
                    walkSwitchBody(d->getSubStmt(), caseBase);
                } else if (llvm::isa<clang::CompoundStmt>(child)) {
                    walkSwitchBody(child, caseBase);
                } else {
                    walkStmt(child);
                }
            }
            CurrentScope_ = prevScope;
            return;
        }
        if (const auto *c = llvm::dyn_cast<clang::CaseStmt>(s)) {
            restoreEnv(caseBase);
            walkSwitchBody(c->getSubStmt(), caseBase);
            return;
        }
        if (const auto *d = llvm::dyn_cast<clang::DefaultStmt>(s)) {
            restoreEnv(caseBase);
            walkSwitchBody(d->getSubStmt(), caseBase);
            return;
        }
        walkStmt(s);
    }
};

} // namespace

static void checkR186(Misra25Ctx &ctx) {
    R186EscapeAnalyzer analyzer(ctx);
    for (const clang::FunctionDecl *fd : ctx.functions) {
        if (!fd || !fd->isThisDeclarationADefinition() || fd->isDependentContext()) {
            continue;
        }
        if (!fd->getBody() || !ctx.locInSlice(fd->getLocation())) {
            continue;
        }
        analyzer.runFunction(fd);
    }
}

// ---------------------------------------------------------------------------
// Dir 4.15 (CP 8.10): guard floating-point boundaries.
// Checks three guardable cases using a non-path-sensitive lexical guard model:
//   1. floating-point division / division-assign with an unguarded divisor;
//   2. domain-limited floating-point calls (t_f64_div, sqrt/log/acos/pow/fmod/...)
//      with an unguarded argument;
//   3. floating-to-integer conversions without a two-sided range test.
// ---------------------------------------------------------------------------
namespace {

struct D415GuardKey {
    const clang::VarDecl *base = nullptr;
    const clang::FieldDecl *field = nullptr;

    bool valid() const { return base != nullptr; }

    bool operator<(const D415GuardKey &o) const {
        if (base != o.base) {
            return std::less<const clang::VarDecl *>{}(base, o.base);
        }
        return std::less<const clang::FieldDecl *>{}(field, o.field);
    }

    bool operator==(const D415GuardKey &o) const {
        return base == o.base && field == o.field;
    }
};

struct D415GuardFlags {
    bool hasCompare = false;  // any relational/equality/classify test on the key
    bool hasDivGuard = false; // a test that excludes zero
    bool hasLower = false;    // a test implying a lower bound
    bool hasUpper = false;    // a test implying an upper bound

    void merge(const D415GuardFlags &o) {
        hasCompare = hasCompare || o.hasCompare;
        hasDivGuard = hasDivGuard || o.hasDivGuard;
        hasLower = hasLower || o.hasLower;
        hasUpper = hasUpper || o.hasUpper;
    }
};

using D415GuardMap = std::map<D415GuardKey, D415GuardFlags>;

class D415FloatBoundaryAnalyzer {
public:
    explicit D415FloatBoundaryAnalyzer(Misra25Ctx &ctx) : Ctx_(ctx) {}

    void runFunction(const clang::FunctionDecl *fd) {
        if (!fd || !fd->getBody()) {
            return;
        }
        Scopes_.clear();
        Scopes_.push_back(D415GuardMap());
        ModifiedStack_.clear();
        ModifiedStack_.push_back(std::set<D415GuardKey>());
        CondPos_.clear();
        CondNeg_.clear();
        walkStmt(fd->getBody());
        Scopes_.clear();
        ModifiedStack_.clear();
        CondPos_.clear();
        CondNeg_.clear();
    }

private:
    Misra25Ctx &Ctx_;
    std::vector<D415GuardMap> Scopes_;
    std::vector<std::set<D415GuardKey>> ModifiedStack_;
    std::map<const clang::VarDecl *, D415GuardMap> CondPos_;
    std::map<const clang::VarDecl *, D415GuardMap> CondNeg_;

    const D415GuardMap &currentGuards() const { return Scopes_.back(); }

    void pushScope(const D415GuardMap &extra) {
        D415GuardMap next = Scopes_.empty() ? D415GuardMap() : Scopes_.back();
        for (const auto &kv : extra) {
            next[kv.first].merge(kv.second);
        }
        Scopes_.push_back(std::move(next));
        ModifiedStack_.push_back(std::set<D415GuardKey>());
    }

    std::set<D415GuardKey> popScope() {
        std::set<D415GuardKey> mods;
        if (ModifiedStack_.size() > 1) {
            mods = std::move(ModifiedStack_.back());
            ModifiedStack_.pop_back();
        }
        if (Scopes_.size() > 1) {
            Scopes_.pop_back();
        }
        return mods;
    }

    void mergeIntoCurrent(const D415GuardMap &g) {
        if (Scopes_.empty()) {
            Scopes_.push_back(D415GuardMap());
        }
        D415GuardMap &cur = Scopes_.back();
        for (const auto &kv : g) {
            cur[kv.first].merge(kv.second);
        }
    }

    void dropKey(const D415GuardKey &k) {
        if (!k.valid() || Scopes_.empty()) {
            return;
        }
        D415GuardMap &cur = Scopes_.back();
        if (k.field == nullptr) {
            for (auto it = cur.begin(); it != cur.end();) {
                if (it->first.base == k.base) {
                    it = cur.erase(it);
                } else {
                    ++it;
                }
            }
        } else {
            cur.erase(k);
        }
        if (!ModifiedStack_.empty()) {
            ModifiedStack_.back().insert(k);
        }
        for (auto it = CondPos_.begin(); it != CondPos_.end();) {
            bool hit = (k.field == nullptr && it->first == k.base);
            if (!hit) {
                const auto dependsOnKey = [&](const D415GuardMap &facts) {
                    for (const auto &kv : facts) {
                        if (kv.first == k || (k.field == nullptr && kv.first.base == k.base)) {
                            return true;
                        }
                    }
                    return false;
                };
                hit = dependsOnKey(it->second) || dependsOnKey(CondNeg_.at(it->first));
            }
            if (hit) {
                CondNeg_.erase(it->first);
                it = CondPos_.erase(it);
            } else {
                ++it;
            }
        }
    }

    static const clang::VarDecl *canonicalVar(const clang::ValueDecl *vd) {
        const auto *v = llvm::dyn_cast_or_null<clang::VarDecl>(vd);
        if (!v) {
            return nullptr;
        }
        return llvm::cast<clang::VarDecl>(v->getCanonicalDecl());
    }

    static const clang::FieldDecl *canonicalField(const clang::ValueDecl *vd) {
        const auto *f = llvm::dyn_cast_or_null<clang::FieldDecl>(vd);
        if (!f) {
            return nullptr;
        }
        return llvm::cast<clang::FieldDecl>(f->getCanonicalDecl());
    }

    static const clang::Expr *stripToKey(const clang::Expr *e) {
        while (e) {
            if (const auto *pe = llvm::dyn_cast<clang::ParenExpr>(e)) {
                e = pe->getSubExpr();
                continue;
            }
            if (const auto *ewc = llvm::dyn_cast<clang::ExprWithCleanups>(e)) {
                e = ewc->getSubExpr();
                continue;
            }
            if (const auto *ce = llvm::dyn_cast<clang::ImplicitCastExpr>(e)) {
                switch (ce->getCastKind()) {
                case clang::CK_LValueToRValue:
                case clang::CK_NoOp:
                case clang::CK_FloatingCast:
                case clang::CK_IntegralToFloating:
                case clang::CK_IntegralCast:
                    e = ce->getSubExpr();
                    continue;
                default:
                    return nullptr;
                }
            }
            if (const auto *cse = llvm::dyn_cast<clang::CStyleCastExpr>(e)) {
                const clang::QualType t = cse->getType();
                if (!t.isNull() &&
                    (t->isFloatingType() || t->isIntegralOrEnumerationType())) {
                    e = cse->getSubExpr();
                    continue;
                }
                return nullptr;
            }
            if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(e)) {
                if (uo->getOpcode() == clang::UO_Plus || uo->getOpcode() == clang::UO_Minus) {
                    e = uo->getSubExpr();
                    continue;
                }
                return nullptr;
            }
            break;
        }
        return e;
    }

    static D415GuardKey extractKey(const clang::Expr *e) {
        D415GuardKey k;
        e = stripToKey(e);
        if (!e) {
            return k;
        }
        if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
            k.base = canonicalVar(dre->getDecl());
            return k;
        }
        if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(e)) {
            const clang::Expr *b = stripToKey(me->getBase());
            const auto *bdre = llvm::dyn_cast_or_null<clang::DeclRefExpr>(b);
            if (!bdre) {
                return k;
            }
            k.base = canonicalVar(bdre->getDecl());
            k.field = canonicalField(me->getMemberDecl());
            if (!k.field) {
                k.base = nullptr;
            }
            return k;
        }
        return k;
    }

    static double apFloatToDouble(const llvm::APFloat &v) {
        llvm::APFloat copy = v;
        bool losesInfo = false;
        copy.convert(llvm::APFloat::IEEEdouble(), llvm::APFloat::rmNearestTiesToEven, &losesInfo);
        return copy.convertToDouble();
    }

    static bool evalFiniteConst(const clang::Expr *e, clang::ASTContext &ast, double &outVal) {
        if (!e || e->isValueDependent()) {
            return false;
        }
        clang::Expr::EvalResult res;
        if (!e->EvaluateAsRValue(res, ast) || res.HasSideEffects) {
            return false;
        }
        if (res.Val.isFloat()) {
            const llvm::APFloat &f = res.Val.getFloat();
            if (!f.isFinite()) {
                return false;
            }
            outVal = apFloatToDouble(f);
            return true;
        }
        if (res.Val.isInt()) {
            const llvm::APSInt &iv = res.Val.getInt();
            outVal = iv.roundToDouble(iv.isSigned());
            return true;
        }
        return false;
    }

    struct ConstSignInfo {
        bool isConst = false;
        bool isZero = false;
        bool isPositive = false;
        bool isNegative = false;
    };

    static ConstSignInfo classifyConst(const clang::Expr *e, clang::ASTContext &ast) {
        ConstSignInfo info;
        double val = 0.0;
        if (!evalFiniteConst(e, ast, val)) {
            return info;
        }
        info.isConst = true;
        if (val == 0.0) {
            info.isZero = true;
        } else if (val > 0.0) {
            info.isPositive = true;
        } else {
            info.isNegative = true;
        }
        return info;
    }

    static bool isBoolTrueConst(const clang::Expr *e) {
        if (!e) {
            return false;
        }
        const clang::Expr *inner = e->IgnoreParenImpCasts();
        if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(inner)) {
            const llvm::StringRef n = dre->getDecl()->getName();
            if (n == "T_TRUE" || n == "true" || n == "TRUE") {
                return true;
            }
        }
        if (const auto *bl = llvm::dyn_cast<clang::CXXBoolLiteralExpr>(inner)) {
            return bl->getValue();
        }
        return false;
    }

    static bool isBoolFalseConst(const clang::Expr *e, clang::ASTContext &ast) {
        if (!e) {
            return false;
        }
        const clang::Expr *inner = e->IgnoreParenImpCasts();
        if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(inner)) {
            const llvm::StringRef n = dre->getDecl()->getName();
            if (n == "T_FALSE" || n == "false" || n == "FALSE") {
                return true;
            }
        }
        if (const auto *bl = llvm::dyn_cast<clang::CXXBoolLiteralExpr>(inner)) {
            return !bl->getValue();
        }
        clang::Expr::EvalResult res;
        if (inner->getType()->isIntegralOrEnumerationType() &&
            inner->EvaluateAsRValue(res, ast) && !res.HasSideEffects &&
            res.Val.isInt() && res.Val.getInt().isZero()) {
            return true;
        }
        return false;
    }

    static clang::BinaryOperatorKind flipCompareOp(clang::BinaryOperatorKind op) {
        switch (op) {
        case clang::BO_LT: return clang::BO_GT;
        case clang::BO_LE: return clang::BO_GE;
        case clang::BO_GT: return clang::BO_LT;
        case clang::BO_GE: return clang::BO_LE;
        default: return op;
        }
    }

    static clang::BinaryOperatorKind invertCompareOp(clang::BinaryOperatorKind op) {
        switch (op) {
        case clang::BO_EQ: return clang::BO_NE;
        case clang::BO_NE: return clang::BO_EQ;
        case clang::BO_LT: return clang::BO_GE;
        case clang::BO_LE: return clang::BO_GT;
        case clang::BO_GT: return clang::BO_LE;
        case clang::BO_GE: return clang::BO_LT;
        default: return op;
        }
    }

    static const clang::Expr *fabsOperand(const clang::CallExpr *ce) {
        const clang::FunctionDecl *callee = ce->getDirectCallee();
        if (!callee || ce->getNumArgs() != 1) {
            return nullptr;
        }
        const llvm::StringRef n = callee->getName();
        if (n == "fabs" || n == "fabsf" || n == "fabsl" || n == "rtm_f64_abs" ||
            n == "__builtin_fabs" || n == "__builtin_fabsf" || n == "__builtin_fabsl") {
            return ce->getArg(0);
        }
        return nullptr;
    }

    static bool isClassifyCall(const clang::CallExpr *ce, bool &isNormal) {
        const clang::FunctionDecl *callee = ce->getDirectCallee();
        if (!callee || ce->getNumArgs() != 1) {
            return false;
        }
        const llvm::StringRef n = callee->getName();
        isNormal = (n == "isnormal" || n == "__builtin_isnormal");
        return n == "isfinite" || n == "isnormal" || n == "isnan" || n == "isinf" ||
               n == "fpclassify" || n == "__builtin_isfinite" || n == "__builtin_isnormal" ||
               n == "__builtin_isnan" || n == "__builtin_isinf" || n == "__builtin_fpclassify" ||
               n == "__isnan" || n == "__isnanf" || n == "__isinf" || n == "__isinff" ||
               n == "__finite" || n == "__finitef";
    }

    static bool isAssertFailName(llvm::StringRef n) {
        return n == "t_assert_fail" || n == "__assert_fail" || n == "__assert" ||
               n == "__assert_perror_fail" || n == "abort" || n == "exit" ||
               n == "_exit" || n == "__builtin_trap";
    }

    void applyComparison(const D415GuardKey &k,
                         clang::BinaryOperatorKind op,
                         const clang::Expr *otherSide,
                         bool flipped,
                         bool negated,
                         D415GuardMap &out) const {
        if (!k.valid()) {
            return;
        }
        if (flipped) {
            op = flipCompareOp(op);
        }
        if (negated) {
            op = invertCompareOp(op);
        }
        const ConstSignInfo ci = classifyConst(otherSide, Ctx_.ast);
        D415GuardFlags &f = out[k];
        f.hasCompare = true;
        switch (op) {
        case clang::BO_EQ:
            f.hasLower = true;
            f.hasUpper = true;
            if (!ci.isConst || !ci.isZero) {
                f.hasDivGuard = true;
            }
            break;
        case clang::BO_NE:
            if (!ci.isConst || ci.isZero) {
                f.hasDivGuard = true;
            }
            break;
        case clang::BO_GT:
            f.hasLower = true;
            if (!ci.isConst || ci.isZero || ci.isPositive) {
                f.hasDivGuard = true;
            }
            break;
        case clang::BO_GE:
            f.hasLower = true;
            if (!ci.isConst || ci.isPositive) {
                f.hasDivGuard = true;
            }
            break;
        case clang::BO_LT:
            f.hasUpper = true;
            if (!ci.isConst || ci.isZero || ci.isNegative) {
                f.hasDivGuard = true;
            }
            break;
        case clang::BO_LE:
            f.hasUpper = true;
            if (!ci.isConst || ci.isNegative) {
                f.hasDivGuard = true;
            }
            break;
        default:
            break;
        }
    }

    void applyFabsComparison(const D415GuardKey &k,
                             clang::BinaryOperatorKind op,
                             const clang::Expr *otherSide,
                             bool flipped,
                             bool negated,
                             D415GuardMap &out) const {
        if (!k.valid()) {
            return;
        }
        if (flipped) {
            op = flipCompareOp(op);
        }
        if (negated) {
            op = invertCompareOp(op);
        }
        const ConstSignInfo ci = classifyConst(otherSide, Ctx_.ast);
        D415GuardFlags &f = out[k];
        f.hasCompare = true;
        switch (op) {
        case clang::BO_LT:
        case clang::BO_LE:
            f.hasLower = true;
            f.hasUpper = true;
            break;
        case clang::BO_GT:
            if (!ci.isConst || ci.isZero || ci.isPositive) {
                f.hasDivGuard = true;
            }
            break;
        case clang::BO_GE:
            if (!ci.isConst || ci.isPositive) {
                f.hasDivGuard = true;
            }
            break;
        case clang::BO_NE:
            if (!ci.isConst || ci.isZero) {
                f.hasDivGuard = true;
            }
            break;
        case clang::BO_EQ:
            f.hasLower = true;
            f.hasUpper = true;
            if (!ci.isConst || !ci.isZero) {
                f.hasDivGuard = true;
            }
            break;
        default:
            break;
        }
    }

    void extractFromCondition(const clang::Expr *cond,
                              bool negated,
                              D415GuardMap &out) const {
        if (!cond) {
            return;
        }
        cond = cond->IgnoreParenImpCasts();
        if (!cond) {
            return;
        }

        if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(cond)) {
            if (uo->getOpcode() == clang::UO_LNot) {
                extractFromCondition(uo->getSubExpr(), !negated, out);
                return;
            }
        }

        if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(cond)) {
            const clang::VarDecl *v = canonicalVar(dre->getDecl());
            if (v) {
                const auto &tbl = negated ? CondNeg_ : CondPos_;
                auto it = tbl.find(v);
                if (it != tbl.end()) {
                    for (const auto &kv : it->second) {
                        out[kv.first].merge(kv.second);
                    }
                    return;
                }
            }
        }

        if (const auto *ce = llvm::dyn_cast<clang::CallExpr>(cond)) {
            bool isNormal = false;
            if (isClassifyCall(ce, isNormal)) {
                const D415GuardKey k = extractKey(ce->getArg(0));
                if (k.valid()) {
                    D415GuardFlags &f = out[k];
                    f.hasCompare = true;
                    if (!negated && isNormal) {
                        f.hasDivGuard = true;
                    }
                }
                return;
            }
        }

        if (const auto *bo = llvm::dyn_cast<clang::BinaryOperator>(cond)) {
            const clang::BinaryOperatorKind op = bo->getOpcode();
            if (op == clang::BO_LAnd) {
                if (!negated) {
                    extractFromCondition(bo->getLHS(), false, out);
                    extractFromCondition(bo->getRHS(), false, out);
                }
                return;
            }
            if (op == clang::BO_LOr) {
                if (negated) {
                    extractFromCondition(bo->getLHS(), true, out);
                    extractFromCondition(bo->getRHS(), true, out);
                }
                return;
            }
            if (op == clang::BO_EQ || op == clang::BO_NE) {
                const clang::Expr *lhs = bo->getLHS();
                const clang::Expr *rhs = bo->getRHS();
                const bool lhsFloat = !lhs->getType().isNull() && lhs->getType()->isFloatingType();
                const bool rhsFloat = !rhs->getType().isNull() && rhs->getType()->isFloatingType();
                if (!lhsFloat && !rhsFloat) {
                    if (isBoolTrueConst(rhs)) {
                        extractFromCondition(lhs, op == clang::BO_NE ? !negated : negated, out);
                        return;
                    }
                    if (isBoolTrueConst(lhs)) {
                        extractFromCondition(rhs, op == clang::BO_NE ? !negated : negated, out);
                        return;
                    }
                    if (isBoolFalseConst(rhs, Ctx_.ast)) {
                        extractFromCondition(lhs, op == clang::BO_EQ ? !negated : negated, out);
                        return;
                    }
                    if (isBoolFalseConst(lhs, Ctx_.ast)) {
                        extractFromCondition(rhs, op == clang::BO_EQ ? !negated : negated, out);
                        return;
                    }
                }
            }
            if (op == clang::BO_EQ || op == clang::BO_NE ||
                op == clang::BO_LT || op == clang::BO_LE ||
                op == clang::BO_GT || op == clang::BO_GE) {
                const clang::Expr *lhsInner = bo->getLHS()->IgnoreParenImpCasts();
                const clang::Expr *rhsInner = bo->getRHS()->IgnoreParenImpCasts();

                if (const auto *lce = llvm::dyn_cast<clang::CallExpr>(lhsInner)) {
                    if (const clang::Expr *arg0 = fabsOperand(lce)) {
                        applyFabsComparison(extractKey(arg0), op, rhsInner, false, negated, out);
                        return;
                    }
                }
                if (const auto *rce = llvm::dyn_cast<clang::CallExpr>(rhsInner)) {
                    if (const clang::Expr *arg0 = fabsOperand(rce)) {
                        applyFabsComparison(extractKey(arg0), op, lhsInner, true, negated, out);
                        return;
                    }
                }

                const D415GuardKey lk = extractKey(bo->getLHS());
                const D415GuardKey rk = extractKey(bo->getRHS());
                if (lk.valid() && !rk.valid()) {
                    applyComparison(lk, op, rhsInner, false, negated, out);
                } else if (!lk.valid() && rk.valid()) {
                    applyComparison(rk, op, lhsInner, true, negated, out);
                } else if (lk.valid() && rk.valid()) {
                    applyComparison(lk, op, rhsInner, false, negated, out);
                    applyComparison(rk, op, lhsInner, true, negated, out);
                }
            }
        }
    }

    D415GuardMap extractGuards(const clang::Expr *cond, bool negated) const {
        D415GuardMap out;
        extractFromCondition(cond, negated, out);
        return out;
    }

    void recordAssignment(const clang::VarDecl *lhsVar, const clang::Expr *rhs) {
        const clang::VarDecl *canon = canonicalVar(lhsVar);
        if (!canon) {
            return;
        }
        D415GuardKey lhsKey;
        lhsKey.base = canon;
        if (!rhs) {
            dropKey(lhsKey);
            return;
        }

        const D415GuardKey rhsKey = extractKey(rhs);
        D415GuardFlags copied;
        bool hasCopied = false;
        if (rhsKey.valid() && !(rhsKey == lhsKey)) {
            const D415GuardMap &cur = currentGuards();
            auto it = cur.find(rhsKey);
            if (it != cur.end()) {
                copied = it->second;
                hasCopied = true;
            }
        }

        D415GuardMap posCond;
        D415GuardMap negCond;
        const bool isCondVar = !canon->getType().isNull() &&
                               (canon->getType()->isBooleanType() ||
                                canon->getType()->isIntegralOrEnumerationType());
        if (isCondVar) {
            posCond = extractGuards(rhs, false);
            negCond = extractGuards(rhs, true);
        }

        dropKey(lhsKey);

        if (hasCopied) {
            D415GuardMap add;
            add[lhsKey] = copied;
            mergeIntoCurrent(add);
        }
        if (isCondVar && (!posCond.empty() || !negCond.empty())) {
            CondPos_[canon] = std::move(posCond);
            CondNeg_[canon] = std::move(negCond);
        }
    }

    void invalidateModifiedExpr(const clang::Expr *e) {
        if (!e) {
            return;
        }
        if (const auto *bo = llvm::dyn_cast<clang::BinaryOperator>(e)) {
            if (bo->getOpcode() == clang::BO_Assign) {
                const clang::Expr *lhs = bo->getLHS()->IgnoreParenImpCasts();
                if (const auto *dre = llvm::dyn_cast<clang::DeclRefExpr>(lhs)) {
                    recordAssignment(canonicalVar(dre->getDecl()), bo->getRHS());
                    return;
                }
                dropKey(extractKey(bo->getLHS()));
                return;
            }
            if (bo->isCompoundAssignmentOp()) {
                dropKey(extractKey(bo->getLHS()));
                return;
            }
        }
        if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(e)) {
            const clang::UnaryOperatorKind op = uo->getOpcode();
            if (op == clang::UO_PreInc || op == clang::UO_PreDec ||
                op == clang::UO_PostInc || op == clang::UO_PostDec ||
                op == clang::UO_AddrOf) {
                dropKey(extractKey(uo->getSubExpr()));
            }
        }
    }

    static bool isCallToExit(const clang::Stmt *s) {
        const auto *e = llvm::dyn_cast_or_null<clang::Expr>(s);
        if (!e) {
            return false;
        }
        e = e->IgnoreParenImpCasts();
        if (const auto *cse = llvm::dyn_cast<clang::CStyleCastExpr>(e)) {
            e = cse->getSubExpr()->IgnoreParenImpCasts();
        }
        if (const auto *ce = llvm::dyn_cast<clang::CallExpr>(e)) {
            const clang::FunctionDecl *callee = ce->getDirectCallee();
            return callee && isAssertFailName(callee->getName());
        }
        return false;
    }

    bool stmtAlwaysExits(const clang::Stmt *s) const {
        if (!s) {
            return false;
        }
        if (llvm::isa<clang::ReturnStmt>(s) || llvm::isa<clang::BreakStmt>(s) ||
            llvm::isa<clang::ContinueStmt>(s) || llvm::isa<clang::GotoStmt>(s)) {
            return true;
        }
        if (isCallToExit(s)) {
            return true;
        }
        if (const auto *cs = llvm::dyn_cast<clang::CompoundStmt>(s)) {
            for (const clang::Stmt *child : cs->body()) {
                if (stmtAlwaysExits(child)) {
                    return true;
                }
            }
            return false;
        }
        if (const auto *is = llvm::dyn_cast<clang::IfStmt>(s)) {
            return is->getElse() && stmtAlwaysExits(is->getThen()) &&
                   stmtAlwaysExits(is->getElse());
        }
        return false;
    }

    void report(clang::SourceLocation loc,
                const std::string &msg,
                const std::string &hint) {
        if (loc.isInvalid() || !Ctx_.locInSlice(loc, /*skipTestFiles=*/true)) {
            return;
        }
        const clang::SourceManager &sm = Ctx_.ast.getSourceManager();
        if (sm.isInSystemHeader(sm.getSpellingLoc(loc))) {
            return;
        }
        Ctx_.addM25Diag("T-M25-D4-15", loc, msg, hint);
    }

    void checkDivision(const clang::BinaryOperator *bo) {
        if (!bo) {
            return;
        }
        if (bo->getOpcode() != clang::BO_Div && bo->getOpcode() != clang::BO_DivAssign) {
            return;
        }
        const clang::Expr *lhs = bo->getLHS();
        const clang::Expr *rhs = bo->getRHS();
        const bool floating = (!bo->getType().isNull() && bo->getType()->isFloatingType()) ||
                              (!lhs->getType().isNull() && lhs->getType()->isFloatingType()) ||
                              (!rhs->getType().isNull() && rhs->getType()->isFloatingType());
        if (!floating) {
            return;
        }

        const ConstSignInfo ci = classifyConst(rhs, Ctx_.ast);
        if (ci.isConst && !ci.isZero) {
            return;
        }

        const D415GuardKey k = extractKey(rhs);
        if (k.valid()) {
            const D415GuardMap &cur = currentGuards();
            auto it = cur.find(k);
            if (it != cur.end() && it->second.hasDivGuard) {
                return;
            }
        }

        report(bo->getOperatorLoc(),
               "Floating-point division without a dominating non-zero divisor guard (Dir 4.15).",
               "Guard the floating-point divisor against zero before dividing, or select a safe fallback value.");
    }

    enum class D415Domain {
        Div,
        Sqrt,
        Log,
        Log1p,
        Logb,
        Asin,
        Acosh,
        Atanh,
        Exp,
        ExpPositive,
        Pow,
        Atan2,
    };

    static bool classifyDomainCallee(llvm::StringRef n, D415Domain &out) {
        // t_f64_div and t_f64_div_ref take a divisor like fmod (CP 8.11b: no
        // slice is exempt; t_f64_div_checked is the unguarded route).
        if (n == "t_f64_div" || n == "t_f64_div_ref" ||
            n == "fmod" || n == "fmodf" || n == "fmodl" ||
            n == "remainder" || n == "remainderf" || n == "remainderl" ||
            n == "remquo" || n == "remquof" || n == "remquol") {
            out = D415Domain::Div;
            return true;
        }
        if (n == "sqrt" || n == "sqrtf" || n == "sqrtl") {
            out = D415Domain::Sqrt;
            return true;
        }
        if (n == "log" || n == "logf" || n == "logl" ||
            n == "log10" || n == "log10f" || n == "log10l" ||
            n == "log2" || n == "log2f" || n == "log2l") {
            out = D415Domain::Log;
            return true;
        }
        if (n == "log1p" || n == "log1pf" || n == "log1pl") {
            out = D415Domain::Log1p;
            return true;
        }
        if (n == "logb" || n == "logbf" || n == "logbl" ||
            n == "ilogb" || n == "ilogbf" || n == "ilogbl") {
            out = D415Domain::Logb;
            return true;
        }
        if (n == "asin" || n == "asinf" || n == "asinl" ||
            n == "acos" || n == "acosf" || n == "acosl") {
            out = D415Domain::Asin;
            return true;
        }
        if (n == "acosh" || n == "acoshf" || n == "acoshl") {
            out = D415Domain::Acosh;
            return true;
        }
        if (n == "atanh" || n == "atanhf" || n == "atanhl") {
            out = D415Domain::Atanh;
            return true;
        }
        if (n == "exp" || n == "expf" || n == "expl" ||
            n == "exp2" || n == "exp2f" || n == "exp2l" ||
            n == "expm1" || n == "expm1f" || n == "expm1l" ||
            n == "sinh" || n == "sinhf" || n == "sinhl" ||
            n == "cosh" || n == "coshf" || n == "coshl" ||
            n == "tan" || n == "tanf" || n == "tanl") {
            out = D415Domain::Exp;
            return true;
        }
        if (n == "tgamma" || n == "tgammaf" || n == "tgammal" ||
            n == "lgamma" || n == "lgammaf" || n == "lgammal") {
            out = D415Domain::ExpPositive;
            return true;
        }
        if (n == "pow" || n == "powf" || n == "powl") {
            out = D415Domain::Pow;
            return true;
        }
        if (n == "atan2" || n == "atan2f" || n == "atan2l") {
            out = D415Domain::Atan2;
            return true;
        }
        return false;
    }

    bool domainArgSatisfied(const clang::Expr *arg, D415Domain dom) const {
        if (!arg) {
            return true;
        }
        double val = 0.0;
        const bool finite = evalFiniteConst(arg, Ctx_.ast, val);
        if (finite) {
            switch (dom) {
            case D415Domain::Div:
            case D415Domain::Logb:
            case D415Domain::Atan2:
                if (val != 0.0) return true;
                break;
            case D415Domain::Sqrt:
                if (val >= 0.0) return true;
                break;
            case D415Domain::Log:
            case D415Domain::ExpPositive:
                if (val > 0.0) return true;
                break;
            case D415Domain::Log1p:
                if (val > -1.0) return true;
                break;
            case D415Domain::Asin:
                if (val >= -1.0 && val <= 1.0) return true;
                break;
            case D415Domain::Acosh:
                if (val >= 1.0) return true;
                break;
            case D415Domain::Atanh:
                if (val > -1.0 && val < 1.0) return true;
                break;
            case D415Domain::Exp:
                return true;
            case D415Domain::Pow:
                break;
            }
        }

        const D415GuardKey k = extractKey(arg);
        if (!k.valid()) {
            return false;
        }
        const D415GuardMap &cur = currentGuards();
        auto it = cur.find(k);
        if (it == cur.end()) {
            return false;
        }
        const D415GuardFlags &f = it->second;
        switch (dom) {
        case D415Domain::Div:
        case D415Domain::Logb:
        case D415Domain::Atan2:
            return f.hasDivGuard;
        case D415Domain::Sqrt:
        case D415Domain::Log:
        case D415Domain::Log1p:
        case D415Domain::Acosh:
        case D415Domain::ExpPositive:
            return f.hasLower;
        case D415Domain::Asin:
        case D415Domain::Atanh:
            return f.hasLower && f.hasUpper;
        default:
            return f.hasCompare;
        }
    }

    void checkDomainCall(const clang::CallExpr *ce) {
        if (!ce) {
            return;
        }
        const clang::FunctionDecl *callee = ce->getDirectCallee();
        if (!callee) {
            return;
        }
        D415Domain dom = D415Domain::Exp;
        if (!classifyDomainCallee(callee->getName(), dom)) {
            return;
        }
        const unsigned n = ce->getNumArgs();
        if (n == 0) {
            return;
        }
        const std::string cname = callee->getNameAsString();

        if (dom == D415Domain::Atan2) {
            bool ok = false;
            if (n >= 1) ok = ok || domainArgSatisfied(ce->getArg(0), D415Domain::Atan2);
            if (n >= 2) ok = ok || domainArgSatisfied(ce->getArg(1), D415Domain::Atan2);
            if (!ok) {
                report(ce->getBeginLoc(),
                       "Call to '" + cname + "' without a dominating domain guard on its arguments (Dir 4.15).",
                       "Guard the floating-point arguments against the domain of '" + cname +
                           "' before calling it, or select a safe fallback value.");
            }
            return;
        }

        if (dom == D415Domain::Pow) {
            if (n < 2) {
                return;
            }
            if (!domainArgSatisfied(ce->getArg(0), D415Domain::ExpPositive) ||
                !domainArgSatisfied(ce->getArg(1), D415Domain::Exp)) {
                report(ce->getBeginLoc(),
                       "Call to '" + cname + "' without a dominating domain guard on its arguments (Dir 4.15).",
                       "Guard the floating-point arguments against the domain of '" + cname +
                           "' before calling it, or select a safe fallback value.");
            }
            return;
        }

        const unsigned argIndex = (dom == D415Domain::Div) ? 1u : 0u;
        if (argIndex >= n) {
            return;
        }
        if (domainArgSatisfied(ce->getArg(argIndex), dom)) {
            return;
        }

        report(ce->getBeginLoc(),
               "Call to '" + cname + "' without a dominating domain guard on its argument (Dir 4.15).",
               "Guard the floating-point argument against the domain of '" + cname +
                   "' before calling it, or select a safe fallback value.");
    }

    bool fitsConstFloat(const clang::CastExpr *ce) const {
        const clang::Expr *sub = ce->getSubExpr();
        if (!sub || sub->isValueDependent()) {
            return false;
        }
        clang::Expr::EvalResult res;
        if (!sub->EvaluateAsRValue(res, Ctx_.ast) || res.HasSideEffects || !res.Val.isFloat()) {
            return false;
        }
        const llvm::APFloat &v = res.Val.getFloat();
        if (!v.isFinite()) {
            return false;
        }
        const clang::QualType dt = ce->getType();
        if (dt.isNull() || dt->isBooleanType() || !dt->isIntegralOrEnumerationType()) {
            return false;
        }
        const unsigned bits = Ctx_.ast.getIntWidth(dt);
        if (bits == 0 || bits > 128) {
            return false;
        }
        const bool isSigned = dt->isSignedIntegerType();
        llvm::APSInt converted(bits, /*isUnsigned=*/!isSigned);
        bool isExact = false;
        const auto st = v.convertToInteger(converted, llvm::APFloat::rmTowardZero, &isExact);
        return (st & llvm::APFloat::opInvalidOp) == 0 &&
               (st & llvm::APFloat::opOverflow) == 0;
    }

    void checkFloatToInt(const clang::CastExpr *ce) {
        if (!ce || ce->getCastKind() != clang::CK_FloatingToIntegral) {
            return;
        }
        if (fitsConstFloat(ce)) {
            return;
        }
        const D415GuardKey k = extractKey(ce->getSubExpr());
        if (k.valid()) {
            const D415GuardMap &cur = currentGuards();
            auto it = cur.find(k);
            if (it != cur.end() && it->second.hasLower && it->second.hasUpper) {
                return;
            }
        }
        report(ce->getBeginLoc(),
               "Floating-point value converted to an integer without a dominating range guard (Dir 4.15).",
               "Guard the floating-point value against both lower and upper target integer bounds before converting.");
    }

    void walkExpr(const clang::Expr *e) {
        if (!e) {
            return;
        }
        if (llvm::isa<clang::UnaryExprOrTypeTraitExpr>(e) ||
            llvm::isa<clang::OffsetOfExpr>(e)) {
            return;
        }
        if (const auto *gs = llvm::dyn_cast<clang::GenericSelectionExpr>(e)) {
            if (!gs->isResultDependent()) {
                walkExpr(gs->getResultExpr());
            } else {
                for (const clang::Expr *alt : gs->getAssocExprs()) {
                    walkExpr(alt);
                }
            }
            return;
        }
        if (const auto *se = llvm::dyn_cast<clang::StmtExpr>(e)) {
            if (const clang::CompoundStmt *sub = se->getSubStmt()) {
                for (const clang::Stmt *child : sub->body()) {
                    walkStmt(child);
                }
            }
            return;
        }
        if (const auto *bo = llvm::dyn_cast<clang::BinaryOperator>(e)) {
            if (bo->getOpcode() == clang::BO_LAnd) {
                walkExpr(bo->getLHS());
                pushScope(extractGuards(bo->getLHS(), false));
                walkExpr(bo->getRHS());
                for (const auto &k : popScope()) dropKey(k);
                return;
            }
            if (bo->getOpcode() == clang::BO_LOr) {
                walkExpr(bo->getLHS());
                pushScope(extractGuards(bo->getLHS(), true));
                walkExpr(bo->getRHS());
                for (const auto &k : popScope()) dropKey(k);
                return;
            }
            if (bo->getOpcode() == clang::BO_DivAssign) {
                walkExpr(bo->getLHS());
                walkExpr(bo->getRHS());
                checkDivision(bo);
                invalidateModifiedExpr(bo);
                return;
            }
            walkExpr(bo->getLHS());
            walkExpr(bo->getRHS());
            checkDivision(bo);
            invalidateModifiedExpr(bo);
            return;
        }
        if (const auto *co = llvm::dyn_cast<clang::ConditionalOperator>(e)) {
            walkExpr(co->getCond());
            if (isCallToExit(co->getFalseExpr())) {
                mergeIntoCurrent(extractGuards(co->getCond(), false));
                walkExpr(co->getTrueExpr());
                walkExpr(co->getFalseExpr());
                return;
            }
            if (isCallToExit(co->getTrueExpr())) {
                mergeIntoCurrent(extractGuards(co->getCond(), true));
                walkExpr(co->getTrueExpr());
                walkExpr(co->getFalseExpr());
                return;
            }
            pushScope(extractGuards(co->getCond(), false));
            walkExpr(co->getTrueExpr());
            auto mods = popScope();
            pushScope(extractGuards(co->getCond(), true));
            walkExpr(co->getFalseExpr());
            for (const auto &k : popScope()) dropKey(k);
            for (const auto &k : mods) dropKey(k);
            return;
        }
        if (const auto *ce = llvm::dyn_cast<clang::CallExpr>(e)) {
            for (const clang::Expr *arg : ce->arguments()) {
                walkExpr(arg);
            }
            if (const clang::FunctionDecl *callee = ce->getDirectCallee()) {
                const llvm::StringRef n = callee->getName();
                if ((n == "t_assert" || n == "t_hot_assert" || n == "assert") &&
                    ce->getNumArgs() == 1) {
                    mergeIntoCurrent(extractGuards(ce->getArg(0), false));
                    return;
                }
                checkDomainCall(ce);
            }
            return;
        }
        if (const auto *cse = llvm::dyn_cast<clang::CStyleCastExpr>(e)) {
            walkExpr(cse->getSubExpr());
            if (cse->getCastKind() == clang::CK_FloatingToIntegral) {
                checkFloatToInt(cse);
            }
            return;
        }
        if (const auto *ice = llvm::dyn_cast<clang::ImplicitCastExpr>(e)) {
            walkExpr(ice->getSubExpr());
            if (ice->getCastKind() == clang::CK_FloatingToIntegral) {
                checkFloatToInt(ice);
            }
            return;
        }
        if (const auto *ee = llvm::dyn_cast<clang::ExplicitCastExpr>(e)) {
            walkExpr(ee->getSubExpr());
            if (ee->getCastKind() == clang::CK_FloatingToIntegral) {
                checkFloatToInt(ee);
            }
            return;
        }
        if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(e)) {
            walkExpr(uo->getSubExpr());
            invalidateModifiedExpr(uo);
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
        for (const clang::Stmt *child : e->children()) {
            if (const auto *sub = llvm::dyn_cast_or_null<clang::Expr>(child)) {
                walkExpr(sub);
            }
        }
    }

    void walkDeclStmt(const clang::DeclStmt *ds) {
        for (const clang::Decl *d : ds->decls()) {
            const auto *vd = llvm::dyn_cast<clang::VarDecl>(d);
            if (!vd) {
                continue;
            }
            if (const clang::Expr *init = vd->getInit()) {
                walkExpr(init);
                recordAssignment(vd, init);
            } else {
                D415GuardKey k;
                k.base = canonicalVar(vd);
                dropKey(k);
            }
        }
    }

    void walkStmt(const clang::Stmt *s) {
        if (!s) {
            return;
        }
        if (llvm::isa<clang::UnaryExprOrTypeTraitExpr>(s) ||
            llvm::isa<clang::OffsetOfExpr>(s)) {
            return;
        }
        if (const auto *cs = llvm::dyn_cast<clang::CompoundStmt>(s)) {
            pushScope(D415GuardMap());
            for (const clang::Stmt *child : cs->body()) {
                walkStmt(child);
            }
            std::set<D415GuardKey> mods = popScope();
            for (const D415GuardKey &k : mods) {
                dropKey(k);
            }
            return;
        }
        if (const auto *is = llvm::dyn_cast<clang::IfStmt>(s)) {
            walkExpr(is->getCond());
            const bool thenExits = stmtAlwaysExits(is->getThen());
            const bool elseExits = is->getElse() && stmtAlwaysExits(is->getElse());

            pushScope(extractGuards(is->getCond(), false));
            walkStmt(is->getThen());
            std::set<D415GuardKey> thenMods = popScope();

            std::set<D415GuardKey> elseMods;
            if (is->getElse()) {
                pushScope(extractGuards(is->getCond(), true));
                walkStmt(is->getElse());
                elseMods = popScope();
            }

            if (thenExits && !elseExits) {
                mergeIntoCurrent(extractGuards(is->getCond(), true));
            } else if (elseExits && !thenExits) {
                mergeIntoCurrent(extractGuards(is->getCond(), false));
            }
            if (!thenExits) {
                for (const D415GuardKey &k : thenMods) {
                    dropKey(k);
                }
            }
            if (is->getElse() && !elseExits) {
                for (const D415GuardKey &k : elseMods) {
                    dropKey(k);
                }
            }
            return;
        }
        if (const auto *ws = llvm::dyn_cast<clang::WhileStmt>(s)) {
            walkExpr(ws->getCond());
            pushScope(extractGuards(ws->getCond(), false));
            walkStmt(ws->getBody());
            std::set<D415GuardKey> mods = popScope();
            for (const D415GuardKey &k : mods) {
                dropKey(k);
            }
            return;
        }
        if (const auto *ds = llvm::dyn_cast<clang::DoStmt>(s)) {
            pushScope(D415GuardMap());
            walkStmt(ds->getBody());
            std::set<D415GuardKey> mods = popScope();
            for (const D415GuardKey &k : mods) {
                dropKey(k);
            }
            walkExpr(ds->getCond());
            return;
        }
        if (const auto *fs = llvm::dyn_cast<clang::ForStmt>(s)) {
            pushScope(D415GuardMap());
            if (fs->getInit()) {
                walkStmt(fs->getInit());
            }
            if (fs->getCond()) {
                walkExpr(fs->getCond());
            }
            pushScope(extractGuards(fs->getCond(), false));
            walkStmt(fs->getBody());
            if (fs->getInc()) {
                walkExpr(fs->getInc());
            }
            std::set<D415GuardKey> bodyMods = popScope();
            for (const D415GuardKey &k : bodyMods) {
                dropKey(k);
            }
            std::set<D415GuardKey> loopMods = popScope();
            for (const D415GuardKey &k : loopMods) {
                dropKey(k);
            }
            return;
        }
        if (const auto *sw = llvm::dyn_cast<clang::SwitchStmt>(s)) {
            walkExpr(sw->getCond());
            pushScope(D415GuardMap());
            walkStmt(sw->getBody());
            std::set<D415GuardKey> mods = popScope();
            for (const D415GuardKey &k : mods) {
                dropKey(k);
            }
            return;
        }
        if (const auto *rs = llvm::dyn_cast<clang::ReturnStmt>(s)) {
            if (rs->getRetValue()) {
                walkExpr(rs->getRetValue());
            }
            return;
        }
        if (const auto *ss = llvm::dyn_cast<clang::DeclStmt>(s)) {
            walkDeclStmt(ss);
            return;
        }
        if (const auto *as = llvm::dyn_cast<clang::AttributedStmt>(s)) {
            walkStmt(as->getSubStmt());
            return;
        }
        if (const auto *cs = llvm::dyn_cast<clang::CaseStmt>(s)) {
            walkStmt(cs->getSubStmt());
            return;
        }
        if (const auto *df = llvm::dyn_cast<clang::DefaultStmt>(s)) {
            walkStmt(df->getSubStmt());
            return;
        }
        if (const auto *ls = llvm::dyn_cast<clang::LabelStmt>(s)) {
            walkStmt(ls->getSubStmt());
            return;
        }
        if (llvm::isa<clang::BreakStmt>(s) || llvm::isa<clang::ContinueStmt>(s) ||
            llvm::isa<clang::GotoStmt>(s) || llvm::isa<clang::NullStmt>(s)) {
            return;
        }
        if (const auto *e = llvm::dyn_cast<clang::Expr>(s)) {
            walkExpr(e);
            return;
        }
        for (const clang::Stmt *child : s->children()) {
            walkStmt(child);
        }
    }
};

} // namespace

namespace {

// Each reachable path contributes unvalidated sources. A join keeps a
// finding possible until every incoming path has cleared the value.
class BoundaryTaint {
    using Sources = std::set<std::string>;
    using State = std::map<const clang::ValueDecl *, Sources>;
    Misra25Ctx &ctx;
    State state;
    std::set<clang::FileID> headers;
    std::set<const clang::Expr *> reported;

    static const clang::ValueDecl *object(const clang::Expr *expr) {
        using namespace clang;
        expr = expr->IgnoreParenCasts();
        if (auto *ref = llvm::dyn_cast<DeclRefExpr>(expr))
            return ref->getDecl();
        if (auto *op = llvm::dyn_cast<UnaryOperator>(expr)) {
            if (op->getOpcode() == UO_AddrOf || op->getOpcode() == UO_Deref)
                return object(op->getSubExpr());
        }
        if (auto *sub = llvm::dyn_cast<ArraySubscriptExpr>(expr))
            return object(sub->getBase());
        if (auto *member = llvm::dyn_cast<MemberExpr>(expr))
            return object(member->getBase());
        return nullptr;
    }

    std::string source(const clang::CallExpr *call) const {
        auto *fd = call->getDirectCallee();
        if (!fd) return {};
        auto name = fd->getNameAsString();
        if (name.compare(0, 5, "t_os_") && name.compare(0, 7, "t_host_")) return {};
        auto &sm = ctx.ast.getSourceManager();
        for (auto *decl : fd->redecls()) {
            auto file = sm.getFileID(sm.getExpansionLoc(decl->getLocation()));
            if (headers.count(file)) return name;
        }
        return {};
    }

    Sources origins(const clang::Expr *expr) const {
        using namespace clang;
        if (!expr) return {};
        expr = expr->IgnoreParenCasts();
        if (auto *call = llvm::dyn_cast<CallExpr>(expr)) {
            auto name = source(call);
            return name.empty() ? Sources{} : Sources{name};
        }
        // A truth value is 0 or 1, and a mask or remainder by a constant is
        // bounded by that constant, whatever the input was.
        if (auto *un = llvm::dyn_cast<UnaryOperator>(expr)) {
            if (un->getOpcode() == UO_LNot) return {};
        }
        if (auto *bin = llvm::dyn_cast<BinaryOperator>(expr)) {
            if (bin->isComparisonOp() || bin->isLogicalOp()) return {};
            auto literal = [](const Expr *e) {
                auto *lit = llvm::dyn_cast<IntegerLiteral>(e->IgnoreParenCasts());
                return lit && !lit->getValue().isZero();
            };
            if (bin->getOpcode() == BO_And && (literal(bin->getLHS()) || literal(bin->getRHS())))
                return {};
            if (bin->getOpcode() == BO_Rem && literal(bin->getRHS())) return {};
        }
        if (auto *key = object(expr)) {
            auto it = state.find(key);
            return it == state.end() ? Sources{} : it->second;
        }
        if (llvm::isa<UnaryExprOrTypeTraitExpr>(expr)) return {};
        Sources result;
        for (auto *child : expr->children()) {
            if (auto *e = llvm::dyn_cast_or_null<Expr>(child)) {
                auto more = origins(e);
                result.insert(more.begin(), more.end());
            }
        }
        return result;
    }

    // A loop condition's value is a truth value: what bounds the loop is
    // what it compares, so collect the operands of its comparisons.
    Sources bounds(const clang::Expr *expr) const {
        using namespace clang;
        expr = expr->IgnoreParenCasts();
        if (auto *un = llvm::dyn_cast<UnaryOperator>(expr)) {
            if (un->getOpcode() == UO_LNot) return bounds(un->getSubExpr());
        }
        if (auto *bin = llvm::dyn_cast<BinaryOperator>(expr)) {
            if (bin->isComparisonOp() || bin->isLogicalOp()) {
                auto result = bin->isLogicalOp() ? bounds(bin->getLHS()) : origins(bin->getLHS());
                auto more = bin->isLogicalOp() ? bounds(bin->getRHS()) : origins(bin->getRHS());
                result.insert(more.begin(), more.end());
                return result;
            }
        }
        return origins(expr);
    }

    void sink(const clang::Expr *expr, const char *kind, bool loop = false) {
        auto names = loop ? bounds(expr) : origins(expr);
        if (names.empty() || !reported.insert(expr).second) return;
        ctx.addM25Diag("T-M25-D4-14", expr->getExprLoc(),
                       "Unchecked input from " + *names.begin() + " used as " + kind,
                       "Validate against the buffer capacity or documented range before use.");
    }

    void callEffects(const clang::CallExpr *call) {
        auto *fd = call->getDirectCallee();
        if (!fd) return;
        auto name = fd->getNameAsString();
        if (call->getNumArgs() >= 3) {
            if (name == "memcpy" || name == "memmove" || name == "t_memcpy" ||
                name == "t_memmove" || name == "t_bytes_copy")
                sink(call->getArg(2), "copy length");
            if (name == "memset" || name == "t_memset" || name == "t_bytes_fill")
                sink(call->getArg(2), "fill length");
        }
        auto input = source(call);
        bool sanitize = ctx.cfg.taint_sanitizers.count(name);
        if (input.empty() && !sanitize) return;
        bool first = true;
        for (unsigned i = 0; i < call->getNumArgs() && i < fd->getNumParams(); ++i) {
            auto type = fd->getParamDecl(i)->getType();
            if (!type->isIntegerType() && !type->isPointerType()) continue;
            bool output = type->isPointerType() && !type->getPointeeType().isConstQualified();
            if (auto *key = object(call->getArg(i))) {
                if (sanitize && (first || output)) state.erase(key);
                else if (output && !input.empty()) state[key] = {input};
            }
            first = false;
        }
    }

    void transfer(const clang::Stmt *stmt) {
        using namespace clang;
        if (auto *decl = llvm::dyn_cast<DeclStmt>(stmt)) {
            for (auto *d : decl->decls()) {
                if (auto *var = llvm::dyn_cast<VarDecl>(d))
                    state[var] = origins(var->getInit());
            }
        } else if (auto *call = llvm::dyn_cast<CallExpr>(stmt)) {
            callEffects(call);
        } else if (auto *sub = llvm::dyn_cast<ArraySubscriptExpr>(stmt)) {
            sink(sub->getIdx(), "array index");
        } else if (auto *op = llvm::dyn_cast<BinaryOperator>(stmt)) {
            switch (op->getOpcode()) {
            case BO_Div: case BO_Rem: case BO_DivAssign: case BO_RemAssign:
                sink(op->getRHS(), "divisor");
                break;
            case BO_Shl: case BO_Shr: case BO_ShlAssign: case BO_ShrAssign:
                sink(op->getRHS(), "shift count");
                break;
            default: break;
            }
            if (op->isAssignmentOp()) {
                auto *lhs = op->getLHS()->IgnoreParenCasts();
                auto value = origins(op->isCompoundAssignmentOp() ? op : op->getRHS());
                if (auto *ref = llvm::dyn_cast<DeclRefExpr>(lhs)) {
                    state[ref->getDecl()] = value;
                } else if (auto *key = object(lhs)) {
                    // One element or field of the object: add, never clear.
                    if (!value.empty()) state[key].insert(value.begin(), value.end());
                }
            }
        }
    }

    // CFG successor zero is the true edge. Keep the unchecked value on
    // the rejecting edge, so a later join cannot borrow a sibling guard.
    void guard(const clang::Expr *test, bool truth, State &edge) const {
        using namespace clang;
        if (!test) return;
        test = test->IgnoreParenCasts();
        while (auto *un = llvm::dyn_cast<UnaryOperator>(test)) {
            if (un->getOpcode() != UO_LNot) return;
            test = un->getSubExpr()->IgnoreParenCasts();
            truth = !truth;
        }
        auto *cmp = llvm::dyn_cast<BinaryOperator>(test);
        if (!cmp || !cmp->isComparisonOp()) return;
        for (auto *operand : {cmp->getLHS(), cmp->getRHS()}) {
            // Only a plain variable is validated by its own comparison. Taint
            // is kept per base object, so clearing it on a field or element
            // guard would also clear its unchecked siblings.
            auto *ref = llvm::dyn_cast<DeclRefExpr>(operand->IgnoreParenCasts());
            if (!ref) continue;
            const ValueDecl *key = ref->getDecl();
            bool left = operand == cmp->getLHS();
            auto *other = left ? cmp->getRHS() : cmp->getLHS();
            auto *lit = llvm::dyn_cast<IntegerLiteral>(other->IgnoreParenCasts());
            bool zero = lit && lit->getValue().isZero();
            auto op = left ? cmp->getOpcode() : BinaryOperator::reverseComparisonOp(cmp->getOpcode());
            bool accepted = op == BO_LT || op == BO_LE || op == BO_EQ;
            if (zero) accepted = op == BO_GT || op == BO_GE || op == BO_NE;
            if (accepted == truth) edge.erase(key);
        }
    }

public:
    explicit BoundaryTaint(Misra25Ctx &context) : ctx(context) {
        auto &sm = ctx.ast.getSourceManager();
        for (const auto &path : ctx.cfg.taint_headers) {
            if (auto entry = sm.getFileManager().getOptionalFileRef(path)) {
                auto id = sm.translateFile(*entry);
                if (id.isValid()) headers.insert(id);
            }
        }
    }

    void run(const clang::FunctionDecl *fd) {
        using namespace clang;
        CFG::BuildOptions opts;
        opts.setAllAlwaysAdd();
        auto graph = CFG::buildCFG(fd, fd->getBody(), &ctx.ast, opts);
        if (!graph) return;
        std::map<const CFGBlock *, State> incoming;
        std::vector<const CFGBlock *> work{&graph->getEntry()};
        while (!work.empty()) {
            auto *block = work.back();
            work.pop_back();
            state = incoming[block];
            for (const auto &element : *block) {
                if (auto stmt = element.getAs<CFGStmt>()) transfer(stmt->getStmt());
            }
            auto *test = llvm::dyn_cast_or_null<Expr>(block->getTerminatorCondition());
            auto *term = block->getTerminatorStmt();
            if (test && term && llvm::isa<ForStmt, WhileStmt, DoStmt>(term))
                sink(test, "loop bound", true);
            // A short-circuit operand's block tests only that operand, but its
            // terminator condition is the whole `||`/`&&`: guard the operand.
            const Expr *tested = block->getLastCondition();
            if (!tested) tested = test;
            unsigned index = 0;
            for (const CFGBlock *next : block->succs()) {
                bool truth = index++ == 0;
                if (!next) continue;
                State edge = state;
                if (block->succ_size() == 2 && !llvm::isa_and_nonnull<SwitchStmt>(term))
                    guard(tested, truth, edge);
                // First visit must run even with an empty incoming set.
                auto [it, changed] = incoming.try_emplace(next);
                for (const auto &[key, names] : edge) {
                    auto &dest = it->second[key];
                    auto before = dest.size();
                    dest.insert(names.begin(), names.end());
                    if (dest.size() != before) changed = true;
                }
                if (changed) work.push_back(next);
            }
        }
    }
};

// Dir 4.13 (CP 8.21a): a handle an acquirer writes into a local (&v) is held
// once the acquirer reported T_OS_OK, and must be released on every path, or
// handed to the caller (returned, or stored anywhere but a local). Forward
// may-dataflow over the CFG with one transfer per element (setAllAlwaysAdd
// lists every subexpression once, in evaluation order); the state is the set
// of held handles, joined by union. A function of the slice that hands one of
// its parameters to a releaser (t_host's host_finish) releases that argument
// at its call sites. A handle copied into another local is not followed.
class ResourceHandles {
    struct Handle {
        const clang::CallExpr *call; // the acquiring call
        const clang::VarDecl *var;   // the handle variable
        const clang::VarDecl *tie;   // the status variable, or null
        bool operator<(const Handle &other) const {
            if (call != other.call) return call < other.call;
            if (var != other.var) return var < other.var;
            return tie < other.tie;
        }
    };
    using State = std::set<Handle>;
    Misra25Ctx &ctx;
    const clang::FunctionDecl *func = nullptr;
    std::map<std::string, std::string> releaserTypes; // written type -> releaser
    std::map<const clang::FunctionDecl *, std::set<unsigned>> paramReleases;
    std::map<const clang::CallExpr *, const clang::VarDecl *> ties;
    State state;

    static bool local(const clang::VarDecl *var) {
        return var && var->hasLocalStorage() && !var->isStaticLocal() &&
               var->getDeclContext() && var->getDeclContext()->isFunctionOrMethod();
    }

    static const clang::VarDecl *refVar(const clang::Expr *expr) {
        const auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(expr->IgnoreParenCasts());
        return ref ? llvm::dyn_cast<clang::VarDecl>(ref->getDecl()) : nullptr;
    }

    std::string writtenType(clang::QualType type) const {
        return type.getUnqualifiedType().getAsString(ctx.ast.getPrintingPolicy());
    }

    static std::string calleeName(const clang::CallExpr *call) {
        const clang::FunctionDecl *callee = call->getDirectCallee();
        return callee ? callee->getNameAsString() : std::string();
    }

    bool isAcquirer(const clang::CallExpr *call) const {
        return ctx.cfg.resource_acquirers.count(calleeName(call)) != 0;
    }

    // A releaser's non-pointer parameters name the written type of the handles
    // it takes back: t_os_close(const t_os_t *os, t_os_fd_t fd) gives "t_os_fd_t".
    void collectReleasers() {
        const clang::TranslationUnitDecl *tu = ctx.ast.getTranslationUnitDecl();
        if (!tu) return;
        for (const clang::Decl *decl : tu->decls()) {
            const auto *fd = llvm::dyn_cast<clang::FunctionDecl>(decl);
            if (!fd || !ctx.cfg.resource_releasers.count(fd->getNameAsString())) continue;
            for (const clang::ParmVarDecl *param : fd->parameters()) {
                auto type = param->getType();
                if (type->isAnyPointerType() || type->isReferenceType()) continue;
                releaserTypes.emplace(writtenType(type), fd->getNameAsString());
            }
        }
    }

    static void calls(const clang::Stmt *stmt, std::vector<const clang::CallExpr *> &out) {
        if (!stmt) return;
        if (const auto *call = llvm::dyn_cast<clang::CallExpr>(stmt)) out.push_back(call);
        for (const clang::Stmt *child : stmt->children()) calls(child, out);
    }

    // Whether the call takes back the handle passed as argument i.
    bool releasesArg(const clang::CallExpr *call, unsigned i) const {
        const clang::FunctionDecl *callee = call->getDirectCallee();
        if (!callee) return false;
        if (ctx.cfg.resource_releasers.count(callee->getNameAsString())) return true;
        auto it = paramReleases.find(callee->getCanonicalDecl());
        return it != paramReleases.end() && it->second.count(i) != 0;
    }

    // The parameters each function with a body hands to a releaser, directly
    // or through another such function (to a fixpoint).
    void collectParamReleases() {
        bool changed = true;
        while (changed) {
            changed = false;
            for (const auto *fd : ctx.functions) {
                const clang::FunctionDecl *def = nullptr;
                if (!fd || !fd->getBody(def) || !def) continue;
                std::vector<const clang::CallExpr *> found;
                calls(def->getBody(), found);
                for (const auto *call : found) {
                    for (unsigned i = 0; i < call->getNumArgs(); ++i) {
                        const auto *ref =
                            llvm::dyn_cast<clang::DeclRefExpr>(call->getArg(i)->IgnoreParenCasts());
                        const auto *parm =
                            ref ? llvm::dyn_cast<clang::ParmVarDecl>(ref->getDecl()) : nullptr;
                        if (!parm || parm->getDeclContext() != def || !releasesArg(call, i)) continue;
                        if (paramReleases[def->getCanonicalDecl()]
                                .insert(parm->getFunctionScopeIndex())
                                .second)
                            changed = true;
                    }
                }
            }
        }
    }

    // The status variable each acquiring call is assigned to (st = acq(...),
    // T st = acq(...)).
    void collectTies(const clang::Stmt *stmt) {
        using namespace clang;
        if (!stmt) return;
        if (const auto *op = llvm::dyn_cast<BinaryOperator>(stmt)) {
            if (op->getOpcode() == BO_Assign) {
                const auto *call = llvm::dyn_cast<CallExpr>(op->getRHS()->IgnoreParenCasts());
                const VarDecl *var = refVar(op->getLHS());
                if (call && local(var) && isAcquirer(call)) ties[call] = var;
            }
        }
        if (const auto *decl = llvm::dyn_cast<DeclStmt>(stmt)) {
            for (const Decl *d : decl->decls()) {
                const auto *var = llvm::dyn_cast<VarDecl>(d);
                if (!local(var) || !var->hasInit()) continue;
                const auto *call = llvm::dyn_cast<CallExpr>(var->getInit()->IgnoreParenCasts());
                if (call && isAcquirer(call)) ties[call] = var;
            }
        }
        for (const Stmt *child : stmt->children()) collectTies(child);
    }

    void release(const clang::VarDecl *var) {
        if (!var) return;
        for (auto it = state.begin(); it != state.end();) {
            if (it->var == var) it = state.erase(it);
            else ++it;
        }
    }

    // Assigning the status variable anything else breaks the tie: a later
    // test of it says nothing about the handle.
    void untie(const clang::VarDecl *status) {
        State kept;
        for (const Handle &handle : state) {
            Handle next = handle;
            if (next.tie == status) next.tie = nullptr;
            kept.insert(next);
        }
        state.swap(kept);
    }

    void callEffects(const clang::CallExpr *call) {
        using namespace clang;
        const std::string name = calleeName(call);
        if (name.empty()) return;
        if (ctx.cfg.resource_release_all.count(name)) {
            state.clear();
            return;
        }
        const bool acquires = isAcquirer(call);
        auto tie = ties.find(call);
        for (unsigned i = 0; i < call->getNumArgs(); ++i) {
            const Expr *arg = call->getArg(i)->IgnoreParenCasts();
            if (llvm::isa<DeclRefExpr>(arg) && releasesArg(call, i)) release(refVar(arg));
            const auto *addr = llvm::dyn_cast<UnaryOperator>(arg);
            if (!addr || addr->getOpcode() != UO_AddrOf) continue;
            const VarDecl *var = refVar(addr->getSubExpr());
            if (!acquires) {
                release(var); // handed to a callee that may keep it
                continue;
            }
            if (!local(var) || !releaserTypes.count(writtenType(var->getType()))) continue;
            state.insert(Handle{call, var, tie == ties.end() ? nullptr : tie->second});
        }
    }

    void transfer(const clang::Stmt *stmt) {
        using namespace clang;
        if (const auto *call = llvm::dyn_cast<CallExpr>(stmt)) {
            callEffects(call);
            return;
        }
        if (const auto *ret = llvm::dyn_cast<ReturnStmt>(stmt)) {
            // Returning the handle hands it to the caller.
            if (const Expr *value = ret->getRetValue()) release(refVar(value));
            return;
        }
        const auto *op = llvm::dyn_cast<BinaryOperator>(stmt);
        if (!op || !op->isAssignmentOp()) return;
        const VarDecl *lhs = refVar(op->getLHS());
        if (local(lhs)) {
            const auto *call = llvm::dyn_cast<CallExpr>(op->getRHS()->IgnoreParenCasts());
            auto tie = call ? ties.find(call) : ties.end();
            if (tie == ties.end() || tie->second != lhs) untie(lhs);
            return;
        }
        // Stored anywhere but a local (*out = v, p->fd = v): the handle leaves.
        release(refVar(op->getRHS()));
    }

    static bool isOkConstant(const clang::Expr *expr) {
        const auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(expr->IgnoreParenCasts());
        return ref && ref->getDecl()->getNameAsString() == "T_OS_OK";
    }

    // CFG successor zero is the true edge. On the failing edge of a status
    // test the acquisition did not hold, so its handle is gone there.
    static void guard(const clang::Expr *tested, bool truth, State &edge) {
        using namespace clang;
        if (!tested) return;
        const Expr *expr = tested->IgnoreParenCasts();
        while (const auto *un = llvm::dyn_cast<UnaryOperator>(expr)) {
            if (un->getOpcode() != UO_LNot) return;
            expr = un->getSubExpr()->IgnoreParenCasts();
            truth = !truth;
        }
        const auto *cmp = llvm::dyn_cast<BinaryOperator>(expr);
        if (!cmp || (cmp->getOpcode() != BO_EQ && cmp->getOpcode() != BO_NE)) return;
        const Expr *status = nullptr;
        if (isOkConstant(cmp->getRHS())) status = cmp->getLHS()->IgnoreParenCasts();
        else if (isOkConstant(cmp->getLHS())) status = cmp->getRHS()->IgnoreParenCasts();
        else return;
        const bool success = cmp->getOpcode() == BO_EQ ? truth : !truth;
        if (success) return;
        const VarDecl *var = refVar(status);
        for (auto it = edge.begin(); it != edge.end();) {
            if ((it->tie && it->tie == var) || status == it->call) it = edge.erase(it);
            else ++it;
        }
    }

    void report(const State &exit) {
        if (exit.empty() || !func) return;
        const auto &sm = ctx.ast.getSourceManager();
        std::vector<Handle> found(exit.begin(), exit.end());
        std::sort(found.begin(), found.end(), [&sm](const Handle &a, const Handle &b) {
            auto left = sm.getExpansionLoc(a.call->getBeginLoc()).getRawEncoding();
            auto right = sm.getExpansionLoc(b.call->getBeginLoc()).getRawEncoding();
            if (left != right) return left < right;
            return a.var->getNameAsString() < b.var->getNameAsString();
        });
        std::set<const clang::CallExpr *> seen;
        for (const Handle &handle : found) {
            if (!seen.insert(handle.call).second) continue;
            auto releaser = releaserTypes.find(writtenType(handle.var->getType()));
            ctx.addM25Diag(
                "T-M25-D4-13", handle.call->getExprLoc(),
                "handle '" + handle.var->getNameAsString() + "' from " + calleeName(handle.call) +
                    "() can reach the end of " + func->getNameAsString() +
                    "() still open on some path; release it with " +
                    (releaser == releaserTypes.end() ? std::string("its releaser")
                                                    : releaser->second) +
                    "() on every path, or hand it to the caller (Dir 4.13)",
                "Release the handle on every path, error paths included, or hand it to the "
                "caller through an out-parameter or the return value.");
        }
    }

public:
    explicit ResourceHandles(Misra25Ctx &context) : ctx(context) {
        collectReleasers();
        collectParamReleases();
    }

    void run(const clang::FunctionDecl *fd) {
        using namespace clang;
        func = fd;
        ties.clear();
        collectTies(fd->getBody());
        CFG::BuildOptions opts;
        opts.setAllAlwaysAdd();
        auto graph = CFG::buildCFG(fd, fd->getBody(), &ctx.ast, opts);
        if (!graph) return;
        std::map<const CFGBlock *, State> incoming;
        std::vector<const CFGBlock *> work{&graph->getEntry()};
        while (!work.empty()) {
            const CFGBlock *block = work.back();
            work.pop_back();
            state = incoming[block];
            for (const auto &element : *block) {
                if (auto stmt = element.getAs<CFGStmt>()) transfer(stmt->getStmt());
            }
            const Stmt *term = block->getTerminatorStmt();
            // A short-circuit operand's block tests only that operand.
            const Expr *tested = block->getLastCondition();
            if (!tested) tested = llvm::dyn_cast_or_null<Expr>(block->getTerminatorCondition());
            unsigned index = 0;
            for (const CFGBlock *next : block->succs()) {
                bool truth = index++ == 0;
                if (!next) continue;
                State edge = state;
                if (block->succ_size() == 2 && !llvm::isa_and_nonnull<SwitchStmt>(term))
                    guard(tested, truth, edge);
                // First visit must run even with an empty incoming set.
                auto [it, changed] = incoming.try_emplace(next);
                for (const Handle &handle : edge) {
                    if (it->second.insert(handle).second) changed = true;
                }
                if (changed) work.push_back(next);
            }
        }
        report(incoming[&graph->getExit()]);
    }
};

} // namespace

static void checkD414(Misra25Ctx &ctx) {
    if (ctx.cfg.taint_headers.empty()) return;
    for (const auto *fd : ctx.functions) {
        if (fd && fd->isThisDeclarationADefinition() && !fd->isDependentContext() &&
            fd->getBody() && ctx.locInSlice(fd->getLocation(), true))
            BoundaryTaint(ctx).run(fd);
    }
}

static void checkD413(Misra25Ctx &ctx) {
    if (ctx.cfg.resource_acquirers.empty() || ctx.cfg.resource_releasers.empty()) return;
    ResourceHandles handles(ctx);
    for (const auto *fd : ctx.functions) {
        if (fd && fd->isThisDeclarationADefinition() && !fd->isDependentContext() &&
            fd->getBody() && ctx.locInSlice(fd->getLocation(), true))
            handles.run(fd);
    }
}

static void checkD415(Misra25Ctx &ctx) {
    D415FloatBoundaryAnalyzer analyzer(ctx);
    for (const clang::FunctionDecl *fd : ctx.functions) {
        if (!fd || !fd->isThisDeclarationADefinition() || fd->isDependentContext()) {
            continue;
        }
        if (!fd->getBody() || !ctx.locInSlice(fd->getLocation(), /*skipTestFiles=*/true)) {
            continue;
        }
        analyzer.runFunction(fd);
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

namespace {

// Dir 4.5 uses an ASCII table, independent of the host locale.
std::string foldIdentifier(std::string name) {
    for (char &c : name) {
        if (c >= 'A' && c <= 'Z') c += 'a' - 'A';
    }
    std::string key;
    for (size_t i = 0; i < name.size(); ++i) {
        char c = name[i];
        if (c == '_' && !key.empty() && key.back() == '_') continue;
        if (c == 'r' && name[i + 1] == 'n') {
            c = 'm';
            ++i;
        } else if (c == 'v' && name[i + 1] == 'v') {
            c = 'w';
            ++i;
        }
        switch (c) {
        case '1': case 'i': c = 'l'; break;
        case '0': c = 'o'; break;
        case '5': c = 's'; break;
        case '2': c = 'z'; break;
        case '8': c = 'b'; break;
        }
        key += c;
    }
    return key;
}

// A parameter of a function type that declares no function (a function
// pointer, a typedef, a callback parameter) lives in its own prototype scope.
// Clang leaves such a parameter in the translation unit context, so key it by
// the first parameter of the prototype it belongs to; alone if none is found.
const void *prototypeScope(clang::ASTContext &ast, const clang::ParmVarDecl *parm) {
    for (const auto &parent : ast.getParents(*parm)) {
        const auto *loc = parent.get<clang::TypeLoc>();
        if (!loc) continue;
        const auto fn = loc->getAs<clang::FunctionTypeLoc>();
        if (fn && fn.getNumParams() != 0U && fn.getParam(0) != nullptr) return fn.getParam(0);
    }
    return parm;
}

// A null key denotes the slice-wide index. Other keys live only for this TU.
// C enumerators belong to the enclosing scope. A function's parameters and
// outer block share a scope, but sibling and nested blocks do not; a
// prototype that declares no function is a scope of its own.
const void *identifierScope(clang::ASTContext &ast, const clang::NamedDecl *decl) {
    if (const auto *parm = llvm::dyn_cast<clang::ParmVarDecl>(decl)) {
        const auto *owner = llvm::dyn_cast<clang::FunctionDecl>(parm->getDeclContext());
        if (!owner || std::find(owner->param_begin(), owner->param_end(), parm) == owner->param_end()) {
            return prototypeScope(ast, parm);
        }
    }
    const auto *dc = decl->getDeclContext();
    if (llvm::isa<clang::EnumConstantDecl>(decl)) dc = dc->getParent();
    if (llvm::isa<clang::FieldDecl>(decl)) return dc;
    dc = dc->getRedeclContext();
    if (dc->isFileContext() || decl->hasExternalFormalLinkage()) return nullptr;
    const auto *fn = llvm::dyn_cast<clang::FunctionDecl>(dc);
    if (!fn || llvm::isa<clang::ParmVarDecl, clang::LabelDecl>(decl)) return dc;
    auto node = clang::DynTypedNode::create(*decl);
    while (true) {
        auto parents = ast.getParents(node);
        if (parents.empty()) break;
        node = parents[0];
        if (node.get<clang::FunctionDecl>()) break;
        if (const auto *block = node.get<clang::CompoundStmt>()) {
            if (block == fn->getBody()) break;
            return block;
        }
        if (const auto *loop = node.get<clang::ForStmt>()) return loop;
    }
    return dc;
}

void checkD45(Misra25Ctx &ctx) {
    struct Name {
        clang::SourceLocation loc;
        std::string spelling;
        const void *scope;
    };
    std::vector<Name> names;
    auto &sm = ctx.ast.getSourceManager();
    for (const auto *decl : ctx.names) {
        auto loc = sm.getExpansionLoc(decl->getLocation());
        if (ctx.locInSlice(loc)) {
            names.push_back({loc, decl->getNameAsString(), identifierScope(ctx.ast, decl)});
        }
    }
    for (const auto &macro : ctx.ppState.macros) {
        names.push_back({sm.getExpansionLoc(macro.loc), macro.name, nullptr});
    }
    // Interleave preprocessing and declaration events in source order.
    std::stable_sort(names.begin(), names.end(), [&](const Name &a, const Name &b) {
        return sm.isBeforeInTranslationUnit(a.loc, b.loc);
    });
    std::map<const void *, IdentifierIndex> locals;
    for (const auto &name : names) {
        auto &index = name.scope ? locals[name.scope] : ctx.crossTU.fileNames;
        const auto pl = sm.getPresumedLoc(name.loc);
        if (pl.isInvalid()) continue;
        const auto &word = name.spelling;
        auto entry = index.first.emplace(foldIdentifier(word), IdentifierSite{word,
            {makeRelativeFile(pl.getFilename(), ctx.cfg), pl.getLine(), pl.getColumn()}});
        const auto &first = entry.first->second;
        if (entry.second || first.spelling == word || !index.reported.insert(word).second) {
            continue;
        }
        const auto pair = "'" + first.spelling + "' and '" + word + "'";
        const auto before = ctx.diags.size();
        ctx.addM25Diag("T-M25-D4-5", name.loc,
                       "Identifiers " + pair + " look alike.",
                       "Rename one of " + pair + " so they differ by a whole word.");
        if (ctx.diags.size() != before) ctx.diags.back().related.push_back(first);
    }
}

// Dir 4.6 (CP 8.13): a declaration names a basic integer type where a sized
// typedef belongs. Plain char is the character type and _Bool, the floating
// types, _BitInt(N) and every typedef (t_u32, size_t, ...) already say what
// they are, so only the written short/int/long/long long forms and
// signed/unsigned char are reported.
bool isBasicIntegerKind(clang::BuiltinType::Kind kind) {
    switch (kind) {
    case clang::BuiltinType::SChar:
    case clang::BuiltinType::UChar:
    case clang::BuiltinType::Short:
    case clang::BuiltinType::UShort:
    case clang::BuiltinType::Int:
    case clang::BuiltinType::UInt:
    case clang::BuiltinType::Long:
    case clang::BuiltinType::ULong:
    case clang::BuiltinType::LongLong:
    case clang::BuiltinType::ULongLong:
    case clang::BuiltinType::Int128:
    case clang::BuiltinType::UInt128:
        return true;
    default:
        return false;
    }
}

const char *const kD46Hint =
    "Declare it with a sized typedef from tartarus_types.h (t_u8, t_i8, t_u16, t_i16, "
    "t_u32, t_i32) or the t_u64 API for 64-bit values; plain char stays for text.";

std::string sizedTypedefFor(const clang::ASTContext &ast, const clang::BuiltinType *bt) {
    const uint64_t bits = ast.getTypeSize(bt);
    const bool isSigned = bt->isSignedInteger();
    switch (bits) {
    case 8: return isSigned ? "t_i8" : "t_u8";
    case 16: return isSigned ? "t_i16" : "t_u16";
    case 32: return isSigned ? "t_i32" : "t_u32";
    default: return "";
    }
}

std::string describeD46(const clang::NamedDecl *decl) {
    std::string name = decl->getNameAsString();
    if (llvm::isa<clang::ParmVarDecl>(decl)) {
        return name.empty() ? "an unnamed parameter" : "parameter '" + name + "'";
    }
    if (llvm::isa<clang::FieldDecl>(decl)) return "field '" + name + "'";
    if (llvm::isa<clang::TypedefNameDecl>(decl)) return "typedef '" + name + "'";
    if (llvm::isa<clang::FunctionDecl>(decl)) return "the return type of '" + name + "'";
    return "object '" + name + "'";
}

// MISRA's main exception: main's result and argc are sized by the
// environment, so neither main's return type nor its own parameters count.
bool isMainParameter(const clang::ParmVarDecl *parm) {
    const auto *fn = llvm::dyn_cast<clang::FunctionDecl>(parm->getDeclContext());
    return fn != nullptr && fn->isMain() &&
           std::find(fn->param_begin(), fn->param_end(), parm) != fn->param_end();
}

// The headers tartarus gen lanetypes writes define the sized types
// themselves (Dir 4.6's exception for a typedef that defines a sized type):
// tartarus_types.h (t_u8 .. t_i32, t_u64n) and tartarus_sys.h (t_isys/t_usys,
// t_irt/t_urt). Skipped only when the caller names the exact file with
// --sized-types-header (compared by real path), never by file name, so a
// slice cannot ship its own tartarus_types.h past the rule. Slice L1 never
// needs it: those headers sit outside the slice directory.
bool isSizedTypesHeader(const clang::SourceManager &sm, clang::SourceLocation loc,
                        const tartarus::LintConfig &cfg) {
    if (cfg.sized_types_headers.empty()) return false;
    llvm::SmallString<256> real;
    if (llvm::sys::fs::real_path(sm.getFilename(loc), real)) return false;
    for (const std::string &h : cfg.sized_types_headers) {
        llvm::SmallString<256> want;
        if (!llvm::sys::fs::real_path(h, want) && want == real) return true;
    }
    return false;
}

class D46Walker {
public:
    explicit D46Walker(Misra25Ctx &ctx) : ctx_(ctx) {}

    void declaration(const clang::DeclaratorDecl *decl) {
        if (!decl || decl->isImplicit()) return;
        if (const auto *var = llvm::dyn_cast<clang::VarDecl>(decl)) {
            if (var->isConstexpr()) return; // C23 text, inferred from its initializer
        }
        if (const auto *parm = llvm::dyn_cast<clang::ParmVarDecl>(decl)) {
            if (isMainParameter(parm)) return;
        }
        const clang::TypeSourceInfo *tsi = decl->getTypeSourceInfo();
        if (!tsi) return;
        if (const auto *fn = llvm::dyn_cast<clang::FunctionDecl>(decl)) {
            if (fn->isMain()) return;
            walk(tsi->getTypeLoc(), describeD46(fn));
            for (const clang::ParmVarDecl *parm : fn->parameters()) declaration(parm);
            return;
        }
        walk(tsi->getTypeLoc(), describeD46(decl));
    }

    void typedefName(const clang::TypedefNameDecl *td) {
        if (!td || td->isImplicit() || !td->getTypeSourceInfo()) return;
        walk(td->getTypeSourceInfo()->getTypeLoc(), describeD46(td));
    }

private:
    void walk(clang::TypeLoc tl, const std::string &desc) {
        while (!tl.isNull()) {
            if (auto q = tl.getAs<clang::QualifiedTypeLoc>()) {
                tl = q.getUnqualifiedLoc();
            } else if (auto p = tl.getAs<clang::PointerTypeLoc>()) {
                tl = p.getPointeeLoc();
            } else if (auto a = tl.getAs<clang::ArrayTypeLoc>()) {
                tl = a.getElementLoc();
            } else if (auto paren = tl.getAs<clang::ParenTypeLoc>()) {
                tl = paren.getInnerLoc();
            } else if (auto attr = tl.getAs<clang::AttributedTypeLoc>()) {
                tl = attr.getModifiedLoc();
            } else if (auto mq = tl.getAs<clang::MacroQualifiedTypeLoc>()) {
                tl = mq.getInnerLoc();
            } else if (auto atomic = tl.getAs<clang::AtomicTypeLoc>()) {
                tl = atomic.getValueLoc();
            } else if (auto fn = tl.getAs<clang::FunctionTypeLoc>()) {
                // A function type written inside a declarator (a function
                // pointer, a function typedef): its parameters and result.
                for (unsigned i = 0; i < fn.getNumParams(); ++i) {
                    const clang::ParmVarDecl *parm = fn.getParam(i);
                    if (parm && parm->getTypeSourceInfo()) {
                        walk(parm->getTypeSourceInfo()->getTypeLoc(), describeD46(parm));
                    }
                }
                tl = fn.getReturnLoc();
            } else if (auto to = tl.getAs<clang::TypeOfTypeLoc>()) {
                // typeof(int) / __typeof__(int) writes the type it names.
                const clang::TypeSourceInfo *inner = to.getUnmodifiedTInfo();
                if (!inner) return;
                tl = inner->getTypeLoc();
            } else if (auto b = tl.getAs<clang::BuiltinTypeLoc>()) {
                report(b, desc);
                return;
            } else {
                // Typedef names, tags, typeof(expression), _BitInt(N) and
                // auto carry their own meaning: nothing written to check.
                return;
            }
        }
    }

    void report(clang::BuiltinTypeLoc b, const std::string &desc) {
        const auto *bt = b.getTypePtr();
        if (!bt || !isBasicIntegerKind(bt->getKind())) return;
        auto &sm = ctx_.ast.getSourceManager();
        clang::SourceLocation loc = sm.getExpansionLoc(b.getBeginLoc());
        if (loc.isInvalid() || sm.isInSystemHeader(loc) || !ctx_.locInSlice(loc)) return;
        if (isSizedTypesHeader(sm, loc, ctx_.cfg)) return;
        if (!seen_.insert(loc.getRawEncoding()).second) return;

        clang::PrintingPolicy policy(ctx_.ast.getLangOpts());
        const std::string spelled = bt->getName(policy).str();
        const std::string sized = sizedTypedefFor(ctx_.ast, bt);
        const std::string bits = std::to_string(ctx_.ast.getTypeSize(bt));
        std::string msg = "Declaration of " + desc + " uses the basic type '" + spelled + "'; ";
        if (!sized.empty()) {
            msg += "use " + sized + " (" + bits + "-bit " +
                   (bt->isSignedInteger() ? "signed" : "unsigned") + " on this lane).";
        } else {
            msg += "it is " + bits + " bits on this lane and no sized typedef has that width; "
                   "keep the value in 32 bits or use the t_u64 API.";
        }

        std::vector<LintFix> fixes;
        clang::CharSourceRange range = clang::CharSourceRange::getTokenRange(b.getSourceRange());
        bool invalid = false;
        const std::string written =
            clang::Lexer::getSourceText(range, sm, ctx_.ast.getLangOpts(), &invalid).str();
        std::string replacement;
        if (!invalid && written == "unsigned char" && sized == "t_u8") replacement = "t_u8";
        if (!invalid && written == "int" && sized == "t_i32") replacement = "t_i32";
        LintFix fix;
        if (!replacement.empty() &&
            ctx_.makeLintFix(range, replacement, "suggested", "T-M25-D4-6-typedef", fix)) {
            fixes.push_back(fix);
        }
        ctx_.addM25Diag("T-M25-D4-6", loc, msg, kD46Hint, fixes);
    }

    Misra25Ctx &ctx_;
    std::set<unsigned> seen_;
};

void checkD46(Misra25Ctx &ctx) {
    D46Walker walker(ctx);
    for (const clang::FunctionDecl *fd : ctx.functions) walker.declaration(fd);
    for (const clang::NamedDecl *decl : ctx.names) {
        if (const auto *td = llvm::dyn_cast<clang::TypedefNameDecl>(decl)) {
            walker.typedefName(td);
        } else if (const auto *dd = llvm::dyn_cast<clang::DeclaratorDecl>(decl)) {
            if (!llvm::isa<clang::FunctionDecl>(dd)) walker.declaration(dd);
        }
    }
}

// Dir 4.8 (CP 8.14): a translation unit that sees a complete struct or union
// from a slice header but only ever handles pointers to it should see the
// type opaque. Tier 0 containers live in caller-supplied storage, so any use
// that needs the complete type counts: a member access, sizeof/_Alignof/
// offsetof, an object, field, parameter or return of the type (arrays
// included), any expression of the type (a dereference, a call returning it,
// a compound literal) and pointer arithmetic on a pointer to it. Uses are
// counted anywhere in the unit (a header that embeds the type needs it
// complete); the finding points at the first pointer use in the unit's own
// file. Test and spill files (--test-file) are exempt as whole units.
const char *const kD48Hint =
    "Split the header: <slice>.h keeps 'typedef struct x_s x_t;' and the functions, "
    "<slice>_impl.h defines 'struct x_s { ... };', and only the units that touch members, "
    "sizeof or storage include <slice>_impl.h.";

class D48Visitor : public clang::RecursiveASTVisitor<D48Visitor> {
public:
    explicit D48Visitor(Misra25Ctx &ctx)
        : ctx_(ctx), sm_(ctx.ast.getSourceManager()), mainFile_(sm_.getMainFileID()) {}

    bool VisitRecordDecl(clang::RecordDecl *rd) {
        if (!rd || rd->isImplicit() || !rd->isCompleteDefinition()) return true;
        if (!rd->isStruct() && !rd->isUnion()) return true;
        clang::SourceLocation loc = sm_.getExpansionLoc(rd->getLocation());
        if (loc.isInvalid() || sm_.isInSystemHeader(loc)) return true;
        if (sm_.getFileID(loc) == mainFile_) return true; // the unit's own type
        if (!ctx_.locInSlice(loc, true)) return true;     // not a slice header (tests excluded)
        candidates_.insert(rd->getDefinition());
        return true;
    }

    bool VisitDeclaratorDecl(clang::DeclaratorDecl *dd) {
        if (!dd || dd->isImplicit()) return true;
        clang::QualType t = dd->getType();
        if (const auto *fn = llvm::dyn_cast<clang::FunctionDecl>(dd)) {
            t = fn->getReturnType();
        } else if (const auto *parm = llvm::dyn_cast<clang::ParmVarDecl>(dd)) {
            t = parm->getOriginalType(); // 'struct s a[4]' before it decays to a pointer
        }
        need(valueRecord(t));
        pointerUse(t, dd->getLocation());
        return true;
    }

    bool VisitTypedefNameDecl(clang::TypedefNameDecl *td) {
        // A typedef of the type itself needs nothing; an array typedef does.
        if (!td || td->isImplicit()) return true;
        clang::QualType t = td->getUnderlyingType();
        if (t->isArrayType()) need(valueRecord(t));
        pointerUse(t, td->getLocation());
        return true;
    }

    bool VisitExpr(clang::Expr *e) {
        if (!e) return true;
        clang::QualType t = e->getType();
        if (!t.isNull()) {
            need(valueRecord(t));
            pointerUse(t, e->getExprLoc());
        }
        if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(e)) {
            clang::QualType base = me->getBase()->getType();
            if (me->isArrow() && base->isPointerType()) base = base->getPointeeType();
            need(valueRecord(base));
        } else if (const auto *ue = llvm::dyn_cast<clang::UnaryExprOrTypeTraitExpr>(e)) {
            need(valueRecord(ue->getTypeOfArgument()));
            if (ue->isArgumentType()) pointerUse(ue->getArgumentType(), ue->getExprLoc());
        } else if (const auto *oe = llvm::dyn_cast<clang::OffsetOfExpr>(e)) {
            if (const clang::TypeSourceInfo *tsi = oe->getTypeSourceInfo()) need(valueRecord(tsi->getType()));
        } else if (const auto *uo = llvm::dyn_cast<clang::UnaryOperator>(e)) {
            if (uo->isIncrementDecrementOp() || uo->getOpcode() == clang::UO_Deref) {
                need(pointeeRecord(uo->getSubExpr()->getType()));
            }
        } else if (const auto *bo = llvm::dyn_cast<clang::BinaryOperator>(e)) {
            switch (bo->getOpcode()) {
            case clang::BO_Add: case clang::BO_Sub:
            case clang::BO_AddAssign: case clang::BO_SubAssign:
                need(pointeeRecord(bo->getLHS()->getType()));
                need(pointeeRecord(bo->getRHS()->getType()));
                break;
            default:
                break;
            }
        } else if (const auto *ae = llvm::dyn_cast<clang::ArraySubscriptExpr>(e)) {
            need(pointeeRecord(ae->getBase()->getType()));
        }
        return true;
    }

    void report() {
        for (const clang::RecordDecl *rd : candidates_) {
            if (needed_.count(rd)) continue;
            auto it = firstPointer_.find(rd);
            if (it == firstPointer_.end()) continue;
            std::string name = rd->getName().str();
            if (const clang::TypedefNameDecl *td = rd->getTypedefNameForAnonDecl()) {
                name = td->getName().str();
            }
            const std::string kind = rd->isUnion() ? "union" : "struct";
            std::string label = name.empty() ? ("an unnamed " + kind) : (kind + " '" + name + "'");
            ctx_.addM25Diag("T-M25-D4-8", it->second,
                            "This unit only handles pointers to " + label +
                                ", but its header makes the type complete here; hide its "
                                "members from this unit (Dir 4.8).",
                            kD48Hint);
        }
    }

private:
    // t without qualifiers or an _Atomic wrapper, canonical.
    static clang::QualType bare(clang::QualType t) {
        t = t.getCanonicalType();
        if (const auto *at = t->getAs<clang::AtomicType>()) t = at->getValueType().getCanonicalType();
        return t;
    }

    // The record a value of type t is (arrays of it included), else null.
    const clang::RecordDecl *valueRecord(clang::QualType t) const {
        if (t.isNull()) return nullptr;
        t = bare(t);
        while (const clang::ArrayType *a = ctx_.ast.getAsArrayType(t)) {
            t = bare(a->getElementType());
        }
        if (const auto *rt = t->getAs<clang::RecordType>()) return rt->getDecl()->getDefinition();
        return nullptr;
    }

    // The record a pointer of type t points at directly, else null.
    const clang::RecordDecl *pointeeRecord(clang::QualType t) const {
        if (t.isNull()) return nullptr;
        t = bare(t);
        if (const auto *pt = t->getAs<clang::PointerType>()) {
            clang::QualType p = bare(pt->getPointeeType());
            if (const auto *rt = p->getAs<clang::RecordType>()) return rt->getDecl()->getDefinition();
        }
        return nullptr;
    }

    // Records reached through one or more pointers in t: arrays of pointers,
    // and the parameters and result of a function type on the way.
    void pointerUse(clang::QualType t, clang::SourceLocation where) {
        if (t.isNull() || where.isInvalid()) return;
        clang::SourceLocation loc = sm_.getExpansionLoc(where);
        if (loc.isInvalid() || sm_.getFileID(loc) != mainFile_) return;
        collectPointers(t, false, loc, 0);
    }

    void collectPointers(clang::QualType t, bool viaPointer, clang::SourceLocation loc, int depth) {
        if (t.isNull() || depth > 16) return;
        t = bare(t);
        if (const clang::ArrayType *a = ctx_.ast.getAsArrayType(t)) {
            collectPointers(a->getElementType(), viaPointer, loc, depth + 1);
        } else if (const auto *pt = t->getAs<clang::PointerType>()) {
            collectPointers(pt->getPointeeType(), true, loc, depth + 1);
        } else if (const auto *fn = t->getAs<clang::FunctionType>()) {
            collectPointers(fn->getReturnType(), false, loc, depth + 1);
            if (const auto *proto = llvm::dyn_cast<clang::FunctionProtoType>(fn)) {
                for (clang::QualType p : proto->getParamTypes()) collectPointers(p, false, loc, depth + 1);
            }
        } else if (viaPointer) {
            const auto *rt = t->getAs<clang::RecordType>();
            if (!rt) return;
            const clang::RecordDecl *rd = rt->getDecl()->getDefinition();
            if (!rd) return;
            auto it = firstPointer_.find(rd);
            if (it == firstPointer_.end() || sm_.isBeforeInTranslationUnit(loc, it->second)) {
                firstPointer_[rd] = loc;
            }
        }
    }

    void need(const clang::RecordDecl *rd) {
        if (rd) needed_.insert(rd);
    }

    Misra25Ctx &ctx_;
    const clang::SourceManager &sm_;
    clang::FileID mainFile_;
    std::set<const clang::RecordDecl *> candidates_;
    std::set<const clang::RecordDecl *> needed_;
    std::map<const clang::RecordDecl *, clang::SourceLocation> firstPointer_;
};

void checkD48(Misra25Ctx &ctx) {
    const clang::SourceManager &sm = ctx.ast.getSourceManager();
    clang::SourceLocation mainLoc = sm.getLocForStartOfFile(sm.getMainFileID());
    // The whole unit is judged, so a test or spill unit is skipped whole.
    if (mainLoc.isInvalid() || !ctx.locInSlice(mainLoc, true)) return;
    D48Visitor visitor(ctx);
    visitor.TraverseDecl(ctx.ast.getTranslationUnitDecl());
    visitor.report();
}

} // namespace


// ---------------------------------------------------------------------------
// T-M25-OS-CONFINE (CP 8.21, Q39/Q39b): OS interfaces live only in core/t_os,
// and stdio and time stay out of Tier 0 altogether (t_os included). The
// includes themselves: <stdio.h> and <time.h> are T-L1-BANNED-HEADER rows of
// the banned-library table; an OS header outside a slice named t_os is
// reported here. Every use of a name whose declaration or macro comes from
// one of those headers is reported here too, as are FILE, EOF and errno
// wherever they come from.
// ---------------------------------------------------------------------------

namespace {

enum class OSConfineClass { NONE, STDIO, OS, OS_IN_SOURCES };

// Class OS_IN_SOURCES (CP 9.13f): core/t_os owns these like the other OS
// headers, but a test may include them as before, such as a ThreadSanitizer
// test that starts its own threads. glibc declares poll() in <sys/poll.h>,
// so a use of it in a test is reported there, also as before.
const char *const kOSInSources[] = {"poll.h", "pthread.h"};

// plainHeaderName is the header a spelling names: case ignored (<Windows.h>),
// and without "." and ".." steps, so <sys/../stdint.h> is stdint.h.
std::string plainHeaderName(const std::string &written) {
    llvm::SmallString<64> path(written);
    llvm::sys::path::remove_dots(path, /*remove_dot_dot=*/true, llvm::sys::path::Style::posix);
    return llvm::StringRef(path).lower();
}

// osConfineClassOf sorts a header as written: stdio.h and time.h never in
// Tier 0; the OS headers only in core/t_os.
OSConfineClass osConfineClassOf(const std::string &written) {
    const std::string header = plainHeaderName(written);
    if (header == "stdio.h" || header == "time.h") {
        return OSConfineClass::STDIO;
    }
    if (header.compare(0, 4, "sys/") == 0 || header == "unistd.h" || header == "fcntl.h" ||
        header == "errno.h" || header == "dirent.h" || header == "windows.h") {
        return OSConfineClass::OS;
    }
    const bool inSources = std::any_of(std::begin(kOSInSources), std::end(kOSInSources),
                                       [&header](const char *name) { return header == name; });
    return inSources ? OSConfineClass::OS_IN_SOURCES : OSConfineClass::NONE;
}

// osConfineClassAt is the class of a header where the slice names it.
OSConfineClass osConfineClassAt(const Misra25Ctx &ctx, const std::string &written, clang::SourceLocation loc) {
    const OSConfineClass cls = osConfineClassOf(written);
    if (cls != OSConfineClass::OS_IN_SOURCES) {
        return cls;
    }
    return ctx.locInSlice(loc, true) ? OSConfineClass::OS : OSConfineClass::NONE;
}

// headerAsWritten turns a resolved path into the name an #include writes:
// "sys/stat.h" only for a file directly in a sys directory, else its base
// name, so a checkout under some ".../sys/..." path never looks like one.
std::string headerAsWritten(const std::string &path) {
    size_t slash = path.rfind('/');
    std::string base = (slash == std::string::npos) ? path : path.substr(slash + 1U);
    if (slash != std::string::npos && slash >= 4U && path.compare(slash - 4U, 4U, "/sys") == 0) {
        return "sys/" + base;
    }
    return base;
}

} // namespace

std::string originSystemHeader(const clang::SourceManager &SM, clang::SourceLocation loc,
                               std::map<unsigned, std::string> *cache) {
    if (loc.isInvalid()) {
        return "";
    }
    clang::SourceLocation fileLoc = SM.getFileLoc(loc);
    if (fileLoc.isInvalid()) {
        return "";
    }
    clang::FileID fid = SM.getFileID(fileLoc);
    if (fid.isInvalid()) {
        return "";
    }
    const unsigned key = fid.getHashValue();
    if (cache) {
        auto hit = cache->find(key);
        if (hit != cache->end()) {
            return hit->second;
        }
    }
    std::string found;
    for (unsigned depth = 0; depth < 64U && fid.isValid(); ++depth) {
        clang::OptionalFileEntryRef fe = SM.getFileEntryRefForID(fid);
        if (fe) {
            std::string written = headerAsWritten(fe->getName().str());
            if (osConfineClassOf(written) != OSConfineClass::NONE) {
                found = written;
                break;
            }
        }
        clang::SourceLocation inc = SM.getIncludeLoc(fid);
        if (inc.isInvalid()) {
            break;
        }
        fid = SM.getFileID(inc);
    }
    if (cache) {
        (*cache)[key] = found;
    }
    return found;
}

namespace {

const char *const kOSConfineHint =
    "Write through core/t_host (t_host_out, t_host_write_file, t_host_read_file) or call core/t_os "
    "(t_os_*) over t_bytes_t buffers and t_os status codes; only core/t_os includes OS headers or reads errno, "
    "and no Tier 0 file uses <stdio.h> or <time.h>.";

// OSRefCollector gathers every name a slice file writes that refers to a
// declaration (a function, an object, an enumerator, a typedef or a tag).
class OSRefCollector : public clang::RecursiveASTVisitor<OSRefCollector> {
public:
    struct Ref {
        const clang::NamedDecl *decl;
        clang::SourceLocation loc;
    };
    std::vector<Ref> refs;

    bool VisitDeclRefExpr(clang::DeclRefExpr *e) {
        refs.push_back({e->getDecl(), e->getLocation()});
        return true;
    }
    bool VisitTypedefTypeLoc(clang::TypedefTypeLoc tl) {
        refs.push_back({tl.getTypedefNameDecl(), tl.getNameLoc()});
        return true;
    }
    bool VisitRecordTypeLoc(clang::RecordTypeLoc tl) {
        refs.push_back({tl.getDecl(), tl.getNameLoc()});
        return true;
    }
};

// reportOSConfine reports one use of name (from origin) when the slice may
// not use it; FILE, EOF and errno are reported whatever declares them.
void reportOSConfine(Misra25Ctx &ctx, clang::SourceLocation loc, const std::string &name,
                     std::string origin) {
    // FILE and EOF are stdio's whatever header declares them, so t_os cannot
    // reach them through an OS header either; errno is an OS name.
    OSConfineClass cls = OSConfineClass::NONE;
    if (name == "FILE" || name == "EOF") {
        cls = OSConfineClass::STDIO;
        origin = "stdio.h";
    } else {
        cls = osConfineClassAt(ctx, origin, loc);
        if (cls == OSConfineClass::NONE && name == "errno") {
            cls = OSConfineClass::OS;
            origin = "errno.h";
        }
    }
    if (cls == OSConfineClass::NONE || (cls == OSConfineClass::OS && ctx.cfg.slice_name == "t_os")) {
        return;
    }
    // Reported as T-L1-BANNED-LIBC by the banned-library table.
    if (findBannedFacility(name, BannedFacility::FUNCTION) || findBannedFacility(name, BannedFacility::MACRO)) {
        return;
    }
    std::string msg = (cls == OSConfineClass::STDIO)
        ? "'" + name + "' from <" + origin + "> is forbidden in Tier 0 (no stdio or time, core/t_os included)."
        : "'" + name + "' from <" + origin + "> is used outside core/t_os (OS interfaces live only there).";
    if (name == origin) {
        msg = "Including <" + origin + "> outside core/t_os is forbidden (OS interfaces live only there).";
    }
    ctx.addM25Diag("T-M25-OS-CONFINE", loc, msg, kOSConfineHint);
}

} // namespace

static void checkOSConfine(Misra25Ctx &ctx) {
    if (ctx.cfg.quarantine) {
        return;
    }
    const clang::SourceManager &SM = ctx.ast.getSourceManager();
    for (const auto &ev : ctx.ppState.includes) {
        // Quoted or angled: a slice names no OS header at all.
        if (osConfineClassOf(ev.header) == OSConfineClass::OS && ctx.cfg.slice_name != "t_os") {
            ctx.addM25Diag("T-M25-OS-CONFINE", ev.loc,
                           "Including <" + ev.header + "> outside core/t_os is forbidden (OS interfaces live only there).",
                           kOSConfineHint);
        }
        if (osConfineClassOf(ev.header) == OSConfineClass::OS_IN_SOURCES) {
            reportOSConfine(ctx, ev.loc, ev.header, ev.header);
        }
    }
    for (const auto &use : ctx.ppState.macroUses) {
        reportOSConfine(ctx, use.loc, use.name, use.origin);
    }
    std::map<unsigned, std::string> origins;
    OSRefCollector col;
    col.TraverseDecl(ctx.ast.getTranslationUnitDecl());
    for (const auto &r : col.refs) {
        if (!r.decl || !r.decl->getIdentifier() || r.loc.isInvalid() || !r.loc.isFileID() ||
            !ctx.locInSlice(r.loc)) {
            continue;
        }
        reportOSConfine(ctx, r.loc, r.decl->getNameAsString(),
                        originSystemHeader(SM, r.decl->getLocation(), &origins));
    }
}

// ---------------------------------------------------------------------------
// T-L1-C89-HEADER (CP 9.13f): a portable slice includes no header that C89
// does not have. The compilers of every lane accept <stdint.h> under
// -std=c89, so only this rule sees it; an own C89 library has the fifteen
// headers below and no others.
// ---------------------------------------------------------------------------

// The standard headers of C89, closed: a header not named here is refused.
static const char *const kC89Headers[] = {
    "assert.h", "ctype.h",  "errno.h",  "float.h",  "limits.h",
    "locale.h", "math.h",   "setjmp.h", "signal.h", "stdarg.h",
    "stddef.h", "stdio.h",  "stdlib.h", "string.h", "time.h",
};

// Headers a later C standard added, with what a portable slice uses instead.
// They are refused everywhere, tests included: they are the compiler's, not
// the operating system's.
struct LaterHeader {
    const char *name;
    const char *since;
    const char *hint;
};
static const LaterHeader kLaterHeaders[] = {
    {"stdint.h", "C99", "Use the sized types of tartarus_types.h (t_u8, t_u16, t_u32, t_i32)."},
    {"inttypes.h", "C99", "Use the sized types of tartarus_types.h and write numbers as text with core/t_fmt."},
    {"stdbool.h", "C99", "Use t_bool, T_TRUE and T_FALSE of tartarus_types.h."},
    {"iso646.h", "C95", "Write the operators themselves: &&, ||, !, &, |, ^, ~."},
    {"fenv.h", "C99", "Use the floating-point calls of core/t_os (t_os_fp_round_get, t_os_fp_flags_get)."},
    {"wchar.h", "C95", "Keep text as bytes (t_bytes_t) and read it with core/t_str."},
    {"wctype.h", "C95", "Keep text as bytes (t_bytes_t) and read it with core/t_str."},
    {"complex.h", "C99", "Keep the real and imaginary parts as two members of a struct."},
    {"tgmath.h", "C99", "Call the function for the type itself."},
    {"stdalign.h", "C11", "Order the members from the largest to the smallest alignment."},
    {"stdatomic.h", "C11", "Use core/t_atomic."},
    {"stdnoreturn.h", "C11", "Return a status code."},
    {"threads.h", "C11", "Use core/t_threads."},
    {"uchar.h", "C11", "Keep text as bytes (t_bytes_t) and read it with core/t_str."},
    {"stdbit.h", "C23", "Use t_clz_u32, t_ctz_u32 and t_popcnt_u32 of tartarus.h."},
    {"stdckdint.h", "C23", "Check the range before the operation, or use core/t_u64."},
};

static const char *const kNoC89HeaderHint =
    "Include only C89's headers. Operating system calls go through core/t_os or core/t_host; a slice that "
    "needs a later C standard declares it in tartarus.json (compliance: c99_strict or higher).";

static void checkC89Headers(Misra25Ctx &ctx) {
    if (!ctx.cfg.c89_headers || ctx.cfg.quarantine) {
        return;
    }
    for (const auto &ev : ctx.ppState.includes) {
        const std::string header = plainHeaderName(ev.header);
        const bool inC89 = std::any_of(std::begin(kC89Headers), std::end(kC89Headers),
                                       [&header](const char *name) { return header == name; });
        // A header of the slice, a dependency or the runtime is not the
        // compiler's. T-M25-OS-CONFINE judges its own list: no line is
        // reported twice.
        if (!(ev.isSystem || ev.byPath) || inC89 || osConfineClassOf(ev.header) != OSConfineClass::NONE) {
            continue;
        }
        const llvm::StringRef base = llvm::sys::path::filename(header, llvm::sys::path::Style::posix);
        const auto later = std::find_if(std::begin(kLaterHeaders), std::end(kLaterHeaders),
                                        [base](const LaterHeader &row) { return base == row.name; });
        if (later != std::end(kLaterHeaders)) {
            ctx.addM25Diag("T-L1-C89-HEADER", ev.loc,
                           "<" + ev.header + "> is not a C89 header (" + later->since + " added it).",
                           later->hint);
            continue;
        }
        // Any other header belongs to a system or a compiler. Only the tests
        // may use it: what core/t_os needs is in T-M25-OS-CONFINE's list. A
        // quoted name without a file is a missing file (T-LINT-COMPILE).
        if (!ctx.locInSlice(ev.loc, true) || (!ev.isAngled && !ev.found)) {
            continue;
        }
        ctx.addM25Diag("T-L1-C89-HEADER", ev.loc, "<" + ev.header + "> is not a C89 header.", kNoC89HeaderHint);
    }
}

// ---------------------------------------------------------------------------
// Essential type model (CP 8.22, D17) and the rules built on it: 10.2
// (arithmetic on characters), 10.5 (casts between unrelated categories) and
// 14.1 (floating loop counters). The model is described in checks_misra25.h.

// The configured Boolean type of a Tier 0 slice (include/tartarus_types.h)
// and its two constants.
static const char *const kBooleanTypedefName = "t_bool";

static bool isBooleanConstantName(llvm::StringRef name) {
    return name == "T_TRUE" || name == "T_FALSE";
}

// An enum counts as named when it has a tag or a typedef name; the constants
// of an enum with neither are plain signed values.
static bool isNamedEnum(const clang::EnumDecl *ed) {
    return ed && (!ed->getName().empty() || ed->getTypedefNameForAnonDecl() != nullptr);
}

static EssentialType makeEssential(EssentialCategory category,
                                   const clang::EnumDecl *ed = nullptr) {
    EssentialType et;
    et.category = category;
    et.enumDecl = ed ? ed->getCanonicalDecl() : nullptr;
    return et;
}

const char *essentialCategoryName(EssentialCategory category) {
    switch (category) {
    case EssentialCategory::Boolean: return "Boolean";
    case EssentialCategory::Character: return "character";
    case EssentialCategory::Signed: return "signed";
    case EssentialCategory::Unsigned: return "unsigned";
    case EssentialCategory::Enum: return "enum";
    case EssentialCategory::Floating: return "floating";
    case EssentialCategory::Other: break;
    }
    return "other";
}

EssentialType essentialTypeOfType(clang::QualType type) {
    if (type.isNull()) return {};
    // The Boolean typedef counts at any depth of typedef sugar.
    for (clang::QualType cur = type; !cur.isNull();) {
        const auto *td = cur->getAs<clang::TypedefType>();
        if (!td) break;
        if (td->getDecl()->getName() == kBooleanTypedefName) {
            return makeEssential(EssentialCategory::Boolean);
        }
        cur = td->getDecl()->getUnderlyingType();
    }
    const clang::Type *ct = type.getCanonicalType().getTypePtr();
    if (const auto *bt = llvm::dyn_cast<clang::BuiltinType>(ct)) {
        if (bt->getKind() == clang::BuiltinType::Bool) {
            return makeEssential(EssentialCategory::Boolean);
        }
        if (bt->getKind() == clang::BuiltinType::Char_S || bt->getKind() == clang::BuiltinType::Char_U) {
            return makeEssential(EssentialCategory::Character);
        }
    }
    if (const auto *et = llvm::dyn_cast<clang::EnumType>(ct)) {
        return makeEssential(EssentialCategory::Enum, et->getDecl());
    }
    if (ct->isRealFloatingType()) return makeEssential(EssentialCategory::Floating);
    if (ct->isSignedIntegerType()) return makeEssential(EssentialCategory::Signed);
    if (ct->isUnsignedIntegerType()) return makeEssential(EssentialCategory::Unsigned);
    return {};
}

EssentialType essentialType(const clang::Expr *expr) {
    if (!expr) return {};
    const clang::Expr *e = expr->IgnoreParens();
    // Promotions and arithmetic conversions leave the category alone.
    if (const auto *ice = llvm::dyn_cast<clang::ImplicitCastExpr>(e)) {
        return essentialType(ice->getSubExpr());
    }
    if (const auto *cast = llvm::dyn_cast<clang::ExplicitCastExpr>(e)) {
        return essentialTypeOfType(cast->getTypeAsWritten());
    }
    if (const auto *ch = llvm::dyn_cast<clang::CharacterLiteral>(e)) {
        if (ch->getKind() == clang::CharacterLiteralKind::Ascii ||
            ch->getKind() == clang::CharacterLiteralKind::UTF8) {
            return makeEssential(EssentialCategory::Character);
        }
        return essentialTypeOfType(ch->getType());
    }
    if (const auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
        if (const auto *ec = llvm::dyn_cast<clang::EnumConstantDecl>(ref->getDecl())) {
            if (isBooleanConstantName(ec->getName())) {
                return makeEssential(EssentialCategory::Boolean);
            }
            const auto *ed = llvm::dyn_cast<clang::EnumDecl>(ec->getDeclContext());
            if (isNamedEnum(ed)) return makeEssential(EssentialCategory::Enum, ed);
            EssentialType t = essentialTypeOfType(ref->getType());
            if (t.category == EssentialCategory::Enum) t = makeEssential(EssentialCategory::Signed);
            return t;
        }
        return essentialTypeOfType(ref->getType());
    }
    if (const auto *un = llvm::dyn_cast<clang::UnaryOperator>(e)) {
        switch (un->getOpcode()) {
        case clang::UO_LNot:
            return makeEssential(EssentialCategory::Boolean);
        case clang::UO_Extension:
        case clang::UO_PreInc:
        case clang::UO_PreDec:
        case clang::UO_PostInc:
        case clang::UO_PostDec:
            return essentialType(un->getSubExpr());
        case clang::UO_Plus:
        case clang::UO_Minus:
        case clang::UO_Not: {
            const EssentialType sub = essentialType(un->getSubExpr());
            if (sub.isInteger() || sub.category == EssentialCategory::Floating) return sub;
            break;
        }
        default:
            break;
        }
        return essentialTypeOfType(un->getType());
    }
    if (const auto *bin = llvm::dyn_cast<clang::BinaryOperator>(e)) {
        if (bin->isComparisonOp() || bin->isLogicalOp()) {
            return makeEssential(EssentialCategory::Boolean);
        }
        if (bin->isAssignmentOp()) return essentialType(bin->getLHS());
        if (bin->getOpcode() == clang::BO_Comma) return essentialType(bin->getRHS());
        const EssentialType l = essentialType(bin->getLHS());
        const EssentialType r = essentialType(bin->getRHS());
        const bool lc = l.category == EssentialCategory::Character;
        const bool rc = r.category == EssentialCategory::Character;
        switch (bin->getOpcode()) {
        case clang::BO_Add:
            // A character moved by an integer offset is still a character.
            if ((lc && r.isInteger()) || (rc && l.isInteger())) {
                return makeEssential(EssentialCategory::Character);
            }
            break;
        case clang::BO_Sub:
            if (lc && r.isInteger()) return makeEssential(EssentialCategory::Character);
            // The distance between two characters is a signed number.
            if (lc && rc) return makeEssential(EssentialCategory::Signed);
            break;
        case clang::BO_Shl:
        case clang::BO_Shr:
            if (l.isInteger()) return l;
            break;
        default:
            break;
        }
        if (l == r && (l.isInteger() || l.category == EssentialCategory::Floating)) return l;
        return essentialTypeOfType(bin->getType());
    }
    if (const auto *cond = llvm::dyn_cast<clang::AbstractConditionalOperator>(e)) {
        const EssentialType t = essentialType(cond->getTrueExpr());
        if (t == essentialType(cond->getFalseExpr())) return t;
        return essentialTypeOfType(cond->getType());
    }
    if (const auto *ov = llvm::dyn_cast<clang::OpaqueValueExpr>(e)) {
        if (ov->getSourceExpr()) return essentialType(ov->getSourceExpr());
    }
    return essentialTypeOfType(e->getType());
}

const char *const kR102Hint =
    "Keep byte data in t_u8 and cast character constants to it ((t_u8)'0'); convert a "
    "digit or letter with c - '0', c - 'a' or c - 'A'; or map values through a lookup table.";
const char *const kR105Hint =
    "Turn a Boolean into a number with a choice (b == T_TRUE) ? 1U : 0U and a number "
    "into a Boolean with a comparison (x != 0U); map other values into an enum with a "
    "switch or lookup table.";
const char *const kR141Hint =
    "Count iterations with an integer (t_u32) and compute the floating value from the "
    "count inside the loop (x = start + ((double)i * step)).";

// EssentialTypeRules walks the whole translation unit once per rule and
// reports what that rule owns (CP 8.22). Code outside the slice, and code
// spelled in a system header, is skipped.
class EssentialTypeRules : public clang::RecursiveASTVisitor<EssentialTypeRules> {
public:
    enum Rule { R10_2, R10_5, R14_1 };

    EssentialTypeRules(Misra25Ctx &ctx, Rule rule) : ctx_(ctx), rule_(rule) {}

    void run() { TraverseDecl(ctx_.ast.getTranslationUnitDecl()); }

    bool VisitBinaryOperator(clang::BinaryOperator *bin) {
        if (rule_ == R10_2) checkCharacterArithmetic(bin);
        return true;
    }
    bool VisitCStyleCastExpr(clang::CStyleCastExpr *cast) {
        if (rule_ == R10_5) checkCast(cast);
        return true;
    }
    bool VisitForStmt(clang::ForStmt *s) {
        if (rule_ == R14_1) checkLoop(s, s->getCond(), s->getInc(), s->getBody());
        return true;
    }
    bool VisitWhileStmt(clang::WhileStmt *s) {
        if (rule_ == R14_1) checkLoop(s, s->getCond(), nullptr, s->getBody());
        return true;
    }
    bool VisitDoStmt(clang::DoStmt *s) {
        if (rule_ == R14_1) checkLoop(s, s->getCond(), nullptr, s->getBody());
        return true;
    }

private:
    struct FloatRead {
        std::string key;
        clang::SourceLocation loc;
        std::string text;
    };

    bool inSlice(clang::SourceLocation loc) const {
        const clang::SourceManager &sm = ctx_.ast.getSourceManager();
        if (loc.isInvalid() || !ctx_.locInSlice(loc)) return false;
        return !sm.isInSystemHeader(sm.getSpellingLoc(loc));
    }

    void report(const char *ruleId, clang::SourceLocation loc, const std::string &msg,
                const char *hint) {
        const clang::SourceManager &sm = ctx_.ast.getSourceManager();
        const unsigned key = sm.getExpansionLoc(loc).getRawEncoding();
        if (!seen_.insert(key).second) return;
        ctx_.addM25Diag(ruleId, loc, msg, hint);
    }

    std::string text(const clang::Expr *e) const {
        const clang::SourceManager &sm = ctx_.ast.getSourceManager();
        bool invalid = false;
        llvm::StringRef s = clang::Lexer::getSourceText(
            clang::CharSourceRange::getTokenRange(sm.getExpansionRange(e->getSourceRange()).getAsRange()),
            sm, ctx_.ast.getLangOpts(), &invalid);
        if (invalid || s.empty()) return "expression";
        std::string out = s.str();
        if (out.size() > 60) out = out.substr(0, 57) + "...";
        return out;
    }

    // ---- Rule 10.2 -------------------------------------------------------

    // c - '0', c - 'a' and c - 'A': the offset forms for digits and letters.
    static bool isOffsetBase(const clang::Expr *e) {
        const auto *ch = llvm::dyn_cast<clang::CharacterLiteral>(e->IgnoreParenImpCasts());
        if (!ch || (ch->getKind() != clang::CharacterLiteralKind::Ascii &&
                    ch->getKind() != clang::CharacterLiteralKind::UTF8)) {
            return false;
        }
        const unsigned v = ch->getValue();
        return v == static_cast<unsigned>('0') || v == static_cast<unsigned>('a') ||
               v == static_cast<unsigned>('A');
    }

    // storedAsCharacter: the value of e goes, through parentheses, implicit
    // conversions and explicit casts to char, straight into a char object by
    // a plain assignment or a variable's initializer.
    bool storedAsCharacter(const clang::Expr *e) const {
        const clang::Expr *cur = e;
        for (;;) {
            const auto parents = ctx_.ast.getParents(*cur);
            if (parents.size() != 1) return false;
            if (const auto *pe = parents[0].get<clang::ParenExpr>()) {
                cur = pe;
                continue;
            }
            if (const auto *ice = parents[0].get<clang::ImplicitCastExpr>()) {
                cur = ice;
                continue;
            }
            if (const auto *cast = parents[0].get<clang::CStyleCastExpr>()) {
                if (essentialTypeOfType(cast->getTypeAsWritten()).category !=
                    EssentialCategory::Character) {
                    return false;
                }
                cur = cast;
                continue;
            }
            if (const auto *bin = parents[0].get<clang::BinaryOperator>()) {
                return bin->getOpcode() == clang::BO_Assign && bin->getRHS() == cur &&
                       essentialType(bin->getLHS()).category == EssentialCategory::Character;
            }
            if (const auto *vd = parents[0].get<clang::VarDecl>()) {
                return vd->getInit() == cur &&
                       essentialTypeOfType(vd->getType()).category == EssentialCategory::Character;
            }
            return false;
        }
    }

    void checkCharacterArithmetic(const clang::BinaryOperator *bin) {
        const clang::BinaryOperatorKind op = bin->getOpcode();
        const bool add = op == clang::BO_Add || op == clang::BO_AddAssign;
        const bool sub = op == clang::BO_Sub || op == clang::BO_SubAssign;
        if ((!add && !sub) || !inSlice(bin->getOperatorLoc())) return;
        const clang::Expr *lhs = bin->getLHS();
        const clang::Expr *rhs = bin->getRHS();
        const EssentialType l = essentialType(lhs);
        const EssentialType r = essentialType(rhs);
        const bool lc = l.category == EssentialCategory::Character;
        const bool rc = r.category == EssentialCategory::Character;
        if (!lc && !rc) return;
        if (sub && lc && isOffsetBase(rhs)) return;
        if (add && (lc != rc)) {
            const clang::Expr *offset = lc ? rhs : lhs;
            const EssentialType o = lc ? r : l;
            const bool stored = bin->isCompoundAssignmentOp() ? lc : storedAsCharacter(bin);
            if (o.isInteger() && offset->isIntegerConstantExpr(ctx_.ast) && stored) return;
        }
        report("T-M25-R10-2", bin->getOperatorLoc(),
               "Arithmetic on a character value: '" + text(bin) + "' combines " +
                   essentialCategoryName(l.category) + " and " + essentialCategoryName(r.category) +
                   " operands; only c - '0', c - 'a', c - 'A', and c + <numeric constant> stored "
                   "back into a char, are allowed.",
               kR102Hint);
    }

    // ---- Rule 10.5 -------------------------------------------------------

    static const char *inappropriateCast(const EssentialType &from, const EssentialType &to) {
        if (to.category == EssentialCategory::Boolean && from.category != EssentialCategory::Boolean) {
            return "only a Boolean value becomes a Boolean";
        }
        if (from.category == EssentialCategory::Boolean && to.category != EssentialCategory::Boolean) {
            return "a Boolean value becomes only a Boolean";
        }
        if (to.category == EssentialCategory::Enum && from != to) {
            return "an enum type takes only values of the same enum";
        }
        if ((from.category == EssentialCategory::Character && to.category == EssentialCategory::Floating) ||
            (from.category == EssentialCategory::Floating && to.category == EssentialCategory::Character)) {
            return "character and floating values do not convert to each other";
        }
        return nullptr;
    }

    void checkCast(const clang::CStyleCastExpr *cast) {
        if (!inSlice(cast->getBeginLoc())) return;
        const EssentialType to = essentialTypeOfType(cast->getTypeAsWritten());
        if (to.category == EssentialCategory::Other) return;
        const EssentialType from = essentialType(cast->getSubExpr());
        if (from.category == EssentialCategory::Other) return;
        const char *why = inappropriateCast(from, to);
        if (!why) return;
        clang::PrintingPolicy policy(ctx_.ast.getLangOpts());
        report("T-M25-R10-5", cast->getBeginLoc(),
               std::string("Cast of a ") + essentialCategoryName(from.category) + " value to '" +
                   cast->getTypeAsWritten().getAsString(policy) + "' (" +
                   essentialCategoryName(to.category) + "): " + why + ".",
               kR105Hint);
    }

    // ---- Rule 14.1 -------------------------------------------------------

    static bool isBreakTarget(const clang::Stmt *s) {
        return llvm::isa<clang::ForStmt>(s) || llvm::isa<clang::WhileStmt>(s) ||
               llvm::isa<clang::DoStmt>(s) || llvm::isa<clang::SwitchStmt>(s);
    }

    // containsOwnBreak: s holds a break that leaves the loop being checked
    // (one not inside a nested loop or switch).
    static bool containsOwnBreak(const clang::Stmt *s) {
        if (!s) return false;
        if (llvm::isa<clang::BreakStmt>(s)) return true;
        if (isBreakTarget(s)) return false;
        for (const clang::Stmt *child : s->children()) {
            if (containsOwnBreak(child)) return true;
        }
        return false;
    }

    // collectBreakGuards: the condition of every if in the loop body whose
    // branches can break out of the loop being checked.
    static void collectBreakGuards(const clang::Stmt *s, bool own,
                                   std::vector<const clang::Expr *> &out) {
        if (!s) return;
        if (const auto *ifs = llvm::dyn_cast<clang::IfStmt>(s)) {
            if (own && (containsOwnBreak(ifs->getThen()) || containsOwnBreak(ifs->getElse()))) {
                out.push_back(ifs->getCond());
            }
        }
        const bool childOwn = own && !isBreakTarget(s);
        for (const clang::Stmt *child : s->children()) collectBreakGuards(child, childOwn, out);
    }

    // objectKey names a variable or a field path from one (s.f, p->f).
    static std::string objectKey(const clang::Expr *e) {
        if (!e) return "";
        e = e->IgnoreParenImpCasts();
        if (const auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
            if (llvm::isa<clang::VarDecl>(ref->getDecl())) {
                return "v" + ptrKey(ref->getDecl()->getCanonicalDecl());
            }
            return "";
        }
        if (const auto *me = llvm::dyn_cast<clang::MemberExpr>(e)) {
            const std::string base = objectKey(me->getBase());
            if (base.empty()) return "";
            return base + (me->isArrow() ? "->" : ".") + ptrKey(me->getMemberDecl());
        }
        return "";
    }

    void collectFloatReads(const clang::Stmt *s, std::vector<FloatRead> &out) const {
        if (!s || llvm::isa<clang::UnaryExprOrTypeTraitExpr>(s)) return; // sizeof: not evaluated
        if (llvm::isa<clang::DeclRefExpr>(s) || llvm::isa<clang::MemberExpr>(s)) {
            const auto *e = llvm::cast<clang::Expr>(s);
            if (essentialTypeOfType(e->getType()).category == EssentialCategory::Floating) {
                const std::string key = objectKey(e);
                if (!key.empty()) {
                    out.push_back({key, e->getExprLoc(), text(e)});
                    return;
                }
            }
        }
        for (const clang::Stmt *child : s->children()) collectFloatReads(child, out);
    }

    static void collectWrites(const clang::Stmt *s, std::vector<std::string> &out) {
        if (!s || llvm::isa<clang::UnaryExprOrTypeTraitExpr>(s)) return;
        if (const auto *bin = llvm::dyn_cast<clang::BinaryOperator>(s)) {
            if (bin->isAssignmentOp()) out.push_back(objectKey(bin->getLHS()));
        } else if (const auto *un = llvm::dyn_cast<clang::UnaryOperator>(s)) {
            // A taken address may be written through: count it as a write.
            if (un->isIncrementDecrementOp() || un->getOpcode() == clang::UO_AddrOf) {
                out.push_back(objectKey(un->getSubExpr()));
            }
        }
        for (const clang::Stmt *child : s->children()) collectWrites(child, out);
    }

    // A write to an object also writes every field reached from it.
    static bool written(const std::string &key, const std::vector<std::string> &writes) {
        for (const std::string &w : writes) {
            if (w.empty() || key.compare(0, w.size(), w) != 0) continue;
            if (key.size() == w.size() || key[w.size()] == '.' || key[w.size()] == '-') return true;
        }
        return false;
    }

    void checkLoop(const clang::Stmt *loop, const clang::Expr *cond, const clang::Expr *inc,
                   const clang::Stmt *body) {
        if (!inSlice(loop->getBeginLoc())) return;
        // The loop's exit decisions: its controlling expression and every if
        // in its body that can break out of it.
        std::vector<const clang::Expr *> decisions;
        if (cond) decisions.push_back(cond);
        collectBreakGuards(body, true, decisions);
        std::vector<FloatRead> reads;
        for (const clang::Expr *d : decisions) collectFloatReads(d, reads);
        if (reads.empty()) return;
        std::vector<std::string> writes;
        collectWrites(cond, writes);
        collectWrites(inc, writes);
        collectWrites(body, writes);
        std::set<std::string> done;
        for (const FloatRead &rd : reads) {
            if (done.count(rd.key) || !written(rd.key, writes)) continue;
            done.insert(rd.key);
            report("T-M25-R14-1", rd.loc,
                   "Loop counter '" + rd.text + "' has floating type: it decides when the loop "
                   "ends and is modified inside the loop.",
                   kR141Hint);
        }
    }

    Misra25Ctx &ctx_;
    Rule rule_;
    std::set<unsigned> seen_;
};

static void checkR102(Misra25Ctx &ctx) {
    EssentialTypeRules(ctx, EssentialTypeRules::R10_2).run();
}

static void checkR105(Misra25Ctx &ctx) {
    EssentialTypeRules(ctx, EssentialTypeRules::R10_5).run();
}

static void checkR141(Misra25Ctx &ctx) {
    EssentialTypeRules(ctx, EssentialTypeRules::R14_1).run();
}

// ---- Pointer conversions and decays (CP 8.23: 11.1, 11.2, 17.12, 18.9) ----
//
// One walk over every conversion in the slice, written or implicit, and over
// every use of a function's name. In Tartarus's own words:
//  11.1  A value of function-pointer type is converted to any other type, or
//        any other value is converted to a function-pointer type.
//  11.2  A pointer whose pointed-to type is incomplete where the conversion
//        happens (a structure or union declared but not yet defined there, or
//        an array of unknown size) is converted to any other type, or a value
//        is converted to such a pointer. A pointer to void is not counted:
//        Rule 11.5 governs it.
//  17.12 A function's name is used other than as the function a call calls
//        or as the operand of a unary &.
//  18.9  An array that is not an lvalue (an array member of a structure or
//        union value: a call's result, an assignment, a conditional or a comma
//        expression) is converted to a pointer to its first element.
// For 11.1 and 11.2 these conversions are not counted: a function becoming a
// pointer to its own type, a null pointer constant becoming a pointer, a cast
// to void, and a conversion that only changes qualifiers on the same
// pointed-to type. Reading an object's value and an array becoming a pointer
// to its first element change no pointer type either. A pointer tested for
// truth, if (p) or !p, converts nothing in C (Rule 11.11 judges it); a pointer
// stored in a _Bool does, and is counted.
static const char *const kR111Hint =
    "Keep each function-pointer object or table to one function-pointer type whose "
    "signature matches every function stored in it; pass data through a typed "
    "argument instead of converting the function pointer.";
static const char *const kR112Hint =
    "Keep an opaque handle in its own pointer type end to end; only the slice that "
    "defines the structure converts or reads it.";
static const char *const kR1712Hint =
    "Write &name to take the function's address, or call it with an argument list.";
static const char *const kR189Hint =
    "Store the structure or union value in a local object first, then index or pass "
    "the local object's array member.";

class PointerConversionRules : public clang::RecursiveASTVisitor<PointerConversionRules> {
public:
    enum Rule { R11_1, R11_2, R17_12, R18_9 };

    PointerConversionRules(Misra25Ctx &ctx, Rule rule) : ctx_(ctx), rule_(rule) {}

    void run() { TraverseDecl(ctx_.ast.getTranslationUnitDecl()); }

    bool VisitCastExpr(clang::CastExpr *cast) {
        if (!cast) return true;
        if (rule_ == R18_9) {
            checkTemporaryDecay(cast);
        } else if (rule_ == R11_1 || rule_ == R11_2) {
            checkConversion(cast);
        }
        return true;
    }

    bool VisitDeclRefExpr(clang::DeclRefExpr *ref) {
        if (rule_ == R17_12 && ref) checkDesignator(ref);
        return true;
    }

private:
    bool inSlice(clang::SourceLocation loc) const {
        const clang::SourceManager &sm = ctx_.ast.getSourceManager();
        if (loc.isInvalid() || !ctx_.locInSlice(loc)) return false;
        return !sm.isInSystemHeader(sm.getSpellingLoc(loc));
    }

    // One finding per expression: the walk meets an initializer list's
    // expressions twice (as written and as completed), and a place in the
    // source can hold two findings (nested conversions, one macro body).
    void report(const char *ruleId, const clang::Expr *at, clang::SourceLocation loc,
                const std::string &msg, const char *hint) {
        if (!seen_.insert(at).second) return;
        ctx_.addM25Diag(ruleId, loc, msg, hint);
    }

    static std::string typeName(clang::QualType t) {
        return t.isNull() ? std::string("unknown") : t.getAsString();
    }

    // The conversions neither 11.1 nor 11.2 counts (see the block comment).
    static bool exemptKind(clang::CastKind kind) {
        switch (kind) {
        case clang::CK_FunctionToPointerDecay:
        case clang::CK_BuiltinFnToFnPtr:
        case clang::CK_NullToPointer:
        case clang::CK_ToVoid:
        case clang::CK_LValueToRValue:
        case clang::CK_ArrayToPointerDecay:
            return true;
        default:
            return false;
        }
    }

    // unatomic: the type an _Atomic type holds (C11 on), else t itself; an
    // atomic load or store changes no pointed-to type.
    static clang::QualType unatomic(clang::QualType t) {
        if (t.isNull()) return t;
        if (const auto *at = t->getAs<clang::AtomicType>()) return at->getValueType();
        return t;
    }

    // sameUnqualifiedPointee: both are pointers to the same type, qualifiers
    // on the pointed-to type ignored, or both are the same type.
    bool sameUnqualifiedPointee(clang::QualType a, clang::QualType b) const {
        a = unatomic(a);
        b = unatomic(b);
        if (a.isNull() || b.isNull()) return false;
        const clang::ASTContext &ast = ctx_.ast;
        if (ast.hasSameUnqualifiedType(a, b)) return true;
        const auto *pa = a->getAs<clang::PointerType>();
        const auto *pb = b->getAs<clang::PointerType>();
        if (!pa || !pb) return false;
        return ast.hasSameUnqualifiedType(pa->getPointeeType(), pb->getPointeeType());
    }

    static bool isFunctionPointer(clang::QualType t) {
        t = unatomic(t);
        return !t.isNull() && t->isFunctionPointerType();
    }

    // incompleteAt: t is a pointer whose pointed-to type, other than void, is
    // incomplete at loc: a structure or union with no definition, or one
    // whose definition ends after loc, or an array of unknown size.
    bool incompleteAt(clang::QualType t, clang::SourceLocation loc) const {
        t = unatomic(t);
        if (t.isNull()) return false;
        const auto *ptr = t->getAs<clang::PointerType>();
        if (!ptr) return false;
        const clang::QualType pointee = ptr->getPointeeType();
        if (pointee.isNull() || pointee->isVoidType() || pointee->isFunctionType()) return false;
        if (const clang::RecordDecl *rd = pointee->getAsRecordDecl()) {
            const clang::RecordDecl *def = rd->getDefinition();
            if (!def) return true;
            // The unresolved places: clang orders those through macro bodies
            // and macro arguments, in the order the compiler reads the tokens.
            const clang::SourceLocation end = def->getEndLoc();
            if (end.isInvalid() || loc.isInvalid()) return false;
            return ctx_.ast.getSourceManager().isBeforeInTranslationUnit(loc, end);
        }
        return pointee->isIncompleteType();
    }

    void checkConversion(const clang::CastExpr *cast) {
        if (exemptKind(cast->getCastKind())) return;
        const clang::Expr *sub = cast->getSubExpr();
        if (!sub) return;
        const clang::QualType from = sub->getType();
        const clang::QualType to = cast->getType();
        if (sameUnqualifiedPointee(from, to)) return;
        const clang::SourceLocation loc = cast->getBeginLoc();
        if (!inSlice(loc)) return;
        const std::string pair = "'" + typeName(from) + "' to '" + typeName(to) + "'";
        if (rule_ == R11_1) {
            if (!isFunctionPointer(from) && !isFunctionPointer(to)) return;
            report("T-M25-R11-1", cast, loc,
                   "Conversion between a function pointer and another type (" + pair + ").",
                   kR111Hint);
            return;
        }
        if (!incompleteAt(from, loc) && !incompleteAt(to, loc)) return;
        report("T-M25-R11-2", cast, loc,
               "Conversion to or from a pointer whose pointed-to type is not complete here (" + pair + ").",
               kR112Hint);
    }

    // checkDesignator: from the name, step out through parentheses and the
    // one conversion of a function to a pointer; the name is used rightly
    // when that reaches a call as its callee, or a unary & before any
    // conversion.
    void checkDesignator(const clang::DeclRefExpr *ref) {
        const auto *fn = llvm::dyn_cast<clang::FunctionDecl>(ref->getDecl());
        if (!fn) return;
        const clang::SourceLocation loc = ref->getLocation();
        if (!inSlice(loc)) return;
        const clang::Expr *cur = ref;
        bool decayed = false;
        for (;;) {
            const auto parents = ctx_.ast.getParents(*cur);
            if (parents.size() != 1) break;
            // Code the compiler could not build (an error is reported for
            // it): a recovery node, or a call left with an undecayed callee
            // because an argument failed. No use to judge.
            if (const auto *up = parents[0].get<clang::Expr>()) {
                if (up->containsErrors()) return;
            }
            if (const auto *pe = parents[0].get<clang::ParenExpr>()) {
                cur = pe;
                continue;
            }
            if (const auto *ice = parents[0].get<clang::ImplicitCastExpr>()) {
                const clang::CastKind kind = ice->getCastKind();
                if (!decayed && (kind == clang::CK_FunctionToPointerDecay ||
                                 kind == clang::CK_BuiltinFnToFnPtr)) {
                    decayed = true;
                    cur = ice;
                    continue;
                }
                break;
            }
            if (const auto *uo = parents[0].get<clang::UnaryOperator>()) {
                if (!decayed && uo->getOpcode() == clang::UO_AddrOf) return;
                break;
            }
            if (const auto *call = parents[0].get<clang::CallExpr>()) {
                if (decayed && call->getCallee() == cur) return;
                break;
            }
            break;
        }
        report("T-M25-R17-12", ref, loc,
               "Function '" + fn->getNameAsString() +
                   "' is named without a call or a preceding &.",
               kR1712Hint);
    }

    void checkTemporaryDecay(const clang::CastExpr *cast) {
        if (cast->getCastKind() != clang::CK_ArrayToPointerDecay) return;
        const clang::Expr *sub = cast->getSubExpr();
        if (!sub || sub->isGLValue()) return;
        const clang::SourceLocation loc = sub->getBeginLoc();
        if (!inSlice(loc)) return;
        report("T-M25-R18-9", cast, loc,
               "An array member of a temporary structure or union value is converted "
               "to a pointer.",
               kR189Hint);
    }

    Misra25Ctx &ctx_;
    Rule rule_;
    std::set<const clang::Expr *> seen_;
};

static void checkR111(Misra25Ctx &ctx) {
    PointerConversionRules(ctx, PointerConversionRules::R11_1).run();
}

static void checkR112(Misra25Ctx &ctx) {
    PointerConversionRules(ctx, PointerConversionRules::R11_2).run();
}

static void checkR1712(Misra25Ctx &ctx) {
    PointerConversionRules(ctx, PointerConversionRules::R17_12).run();
}

static void checkR189(Misra25Ctx &ctx) {
    PointerConversionRules(ctx, PointerConversionRules::R18_9).run();
}

// Rule 17.13, in Tartarus's own words: const or volatile written on a function
// type. A function type gets a name through a typedef (or typeof), and a
// qualifier beside that name lands on the function type itself:
//   typedef void step_fn(void);
//   const step_fn *p;      reported: the function type is qualified
//   step_fn const *p;      reported: the same type, other order
//   void run(const step_fn step);          reported, in any declaration,
//                                          type name, cast or sizeof
//   step_fn *const p;      not reported: the pointer is const
//   const step_t p;        not reported when step_t is a pointer to function
// C leaves the meaning undefined, and compilers drop the qualifier, so the
// type in the syntax tree no longer holds it. The finding is taken where the
// compiler drops it (Misra25Diagnostics), one per qualifier as written.
static const char *const kR1713Hint =
    "Delete the qualifier; where the pointer must not change, qualify the pointer: "
    "name its type (typedef step_fn *step_t; const step_t p) or write step_fn *const p.";

void pinJudgedDiagnostics(clang::DiagnosticsEngine &diags, clang::SourceLocation loc) {
    diags.setSeverity(clang::diag::ext_embedded_directive, clang::diag::Severity::Warning, loc);
    diags.setSeverity(clang::diag::ext_typecheck_function_qualifiers_unspecified,
                      clang::diag::Severity::Warning, loc);
}

// spelledOutside: the text at loc comes from a system header that is not one of
// the slice's own files. A slice file that calls itself a system header
// (#pragma GCC system_header) is still the slice's.
static bool spelledOutside(const Misra25Ctx &ctx, clang::SourceLocation loc) {
    const clang::SourceManager &sm = ctx.ast.getSourceManager();
    const clang::SourceLocation spelled = sm.getSpellingLoc(loc);
    return sm.isInSystemHeader(spelled) &&
           !isPathInSlice(sm.getFilename(spelled).str(), ctx.cfg);
}

// deleteWordFix builds the edit that deletes the word at loc and the blanks
// after it. It declines (false) unless the word is written there as itself:
// inside a macro the same text serves other uses, and a test file is locked.
static bool deleteWordFix(const Misra25Ctx &ctx, clang::SourceLocation loc,
                          const std::string &word, const char *id, LintFix &fix) {
    const clang::SourceManager &sm = ctx.ast.getSourceManager();
    if (!loc.isFileID() || !ctx.locInSlice(loc, true)) return false;
    bool invalid = false;
    const auto at = sm.getDecomposedLoc(loc);
    const llvm::StringRef text = sm.getBufferData(at.first, &invalid);
    if (invalid) return false;
    const size_t length = clang::Lexer::MeasureTokenLength(loc, sm, ctx.ast.getLangOpts());
    if (length != word.size() || text.substr(at.second, length) != word) return false;
    size_t end = at.second + length;
    while (end < text.size() && (text[end] == ' ' || text[end] == '\t')) ++end;
    const auto range = clang::CharSourceRange::getCharRange(
        loc, loc.getLocWithOffset(static_cast<int>(end - at.second)));
    return ctx.makeLintFix(range, "", "machine", id, fix);
}

static void checkR1713(Misra25Ctx &ctx) {
    const clang::SourceManager &sm = ctx.ast.getSourceManager();
    const char *const fixId = "T-M25-R17-13-delete-qualifier";
    // The compiler builds the type once per declarator (const step_fn *a, *b;),
    // so one written qualifier arrives more than once.
    std::set<clang::SourceLocation> seen;
    for (const auto &found : ctx.ppState.qualifiedFunctions) {
        if (!ctx.locInSlice(found.loc) || spelledOutside(ctx, found.loc)) continue;
        if (!seen.insert(found.loc).second) continue;
        LintFix fix;
        std::vector<LintFix> fixes;
        const clang::SourceLocation place = sm.getExpansionLoc(found.loc);
        if (deleteWordFix(ctx, found.loc, found.qualifier, fixId, fix) ||
            ctx.makeLintFix(clang::CharSourceRange::getCharRange(place, place), "", "none", fixId, fix)) {
            fixes.push_back(fix);
        }
        ctx.addM25Diag("T-M25-R17-13", found.loc,
                       "Function type '" + found.type + "' is qualified " + found.qualifier + ".",
                       kR1713Hint, fixes);
    }
}

// Rule 21.15, in Tartarus's own words: memcpy, memmove and memcmp work on the
// bytes of two objects, so both pointers must point to compatible types. The
// parameters are void pointers, which hides the types from the compiler; the
// rule reads the arguments as written, before that conversion:
//   memcpy(&rec, bytes, n)     bytes is t_u8 *: reported
//   memcpy(shorts, ints, n)    an array counts as its element type: reported
//   memcpy((void *)a, b, n)    the cast is looked through: a decides
//   memcmp(text, bytes, n)     char and t_u8 are different types: reported
//   memcpy(&array, array, n)   the array against its element: reported
//   memcpy(blob, ints, n)      blob is itself a void *: reported, void is not
//                              the type of any object
//   memcpy(to, from, n)        both are void *: not reported
// const and volatile on the pointed-to type itself do not matter; deeper down
// (int ** against const int **) they make a different type, as in C.
// char, signed char and unsigned char are three different types here, as in C.
// Both points are as strict as the guideline (Andrew 2026-12-18).
static const char *const kR2115Hint =
    "Pass two pointers to the same type; move a record to or from bytes field by field, "
    "through an accessor or a pack and an unpack function.";

class CopyArgumentRule : public clang::RecursiveASTVisitor<CopyArgumentRule> {
public:
    explicit CopyArgumentRule(Misra25Ctx &ctx) : ctx_(ctx) {}

    void run() { TraverseDecl(ctx_.ast.getTranslationUnitDecl()); }

    bool VisitCallExpr(clang::CallExpr *call) {
        const clang::FunctionDecl *callee = call->getDirectCallee();
        if (!callee || !callee->getIdentifier() || call->getNumArgs() < 3) return true;
        llvm::StringRef name = callee->getName();
        name.consume_front("__builtin_");
        if (name != "memcpy" && name != "memmove" && name != "memcmp") return true;
        // A call a C library's own macro makes is not the slice's, but a
        // library may also define the name, or an argument, as a macro: the
        // slice wrote the call when it spelled any of the three.
        const clang::SourceLocation loc = call->getBeginLoc();
        if (!ctx_.locInSlice(loc) ||
            (spelledOutside(ctx_, loc) && spelledOutside(ctx_, call->getArg(0)->getBeginLoc()) &&
             spelledOutside(ctx_, call->getArg(1)->getBeginLoc())))
            return true;
        const clang::QualType a = pointedTo(call->getArg(0));
        const clang::QualType b = pointedTo(call->getArg(1));
        if (a.isNull() || b.isNull()) return true;
        if (ctx_.ast.typesAreCompatible(a, b)) return true;
        // The walk meets an initializer list's expressions twice.
        if (!seen_.insert(call).second) return true;
        ctx_.addM25Diag("T-M25-R21-15", loc,
                        "The pointers given to " + name.str() + " point to different types: '" +
                            a.getAsString() + "' and '" + b.getAsString() + "'.",
                        kR2115Hint);
        return true;
    }

private:
    // pointedTo: the unqualified type an argument points to as written, an
    // array as its element type; null for anything else (a null constant).
    clang::QualType pointedTo(const clang::Expr *arg) const {
        const clang::Expr *e = arg->IgnoreParenImpCasts();
        while (const auto *cast = llvm::dyn_cast<clang::ExplicitCastExpr>(e)) {
            if (!cast->getType()->isVoidPointerType()) break;
            e = cast->getSubExpr()->IgnoreParenImpCasts();
        }
        clang::QualType t = e->getType();
        if (const auto *atomic = t->getAs<clang::AtomicType>()) t = atomic->getValueType();
        if (const clang::ArrayType *array = ctx_.ast.getAsArrayType(t)) {
            t = array->getElementType();
        } else if (const auto *pointer = t->getAs<clang::PointerType>()) {
            t = pointer->getPointeeType();
        } else {
            return clang::QualType();
        }
        clang::Qualifiers dropped;
        return ctx_.ast.getUnqualifiedArrayType(t, dropped);
    }

    Misra25Ctx &ctx_;
    std::set<const clang::CallExpr *> seen_;
};

static void checkR2115(Misra25Ctx &ctx) { CopyArgumentRule(ctx).run(); }

// Rule 21.18. A count must be positive and fit each object passed. Measure
// the named object, including an array member but excluding neighbouring
// fields. A pointer load carries no declared bound.
class StringCountRule : public clang::RecursiveASTVisitor<StringCountRule> {
    Misra25Ctx &ctx_;
    std::set<const clang::CallExpr *> seen_;

    bool indexed(const clang::Expr *base, const clang::Expr *index, uint64_t &bytes) {
        int64_t n;
        if (!base->getType()->isPointerType() || !evalConstIndex(index, ctx_.ast, n) ||
            n < 0 || !extent(base, bytes)) return false;
        auto elem = base->getType()->getPointeeType();
        if (elem->isIncompleteType() || elem->isVariablyModifiedType()) return false;
        const uint64_t width = ctx_.ast.getTypeSizeInChars(elem).getQuantity();
        if (!width) return false;
        bytes = uint64_t(n) > bytes / width ? 0 : bytes - uint64_t(n) * width;
        return true;
    }

    bool extent(const clang::Expr *arg, uint64_t &bytes) {
        const auto *e = arg->IgnoreParenCasts();
        if (const auto *op = llvm::dyn_cast<clang::BinaryOperator>(e)) {
            if (op->getOpcode() == clang::BO_Add)
                return op->getLHS()->getType()->isPointerType()
                           ? indexed(op->getLHS(), op->getRHS(), bytes)
                           : indexed(op->getRHS(), op->getLHS(), bytes);
        }
        const auto *u = llvm::dyn_cast<clang::UnaryOperator>(e);
        if (u && u->getOpcode() == clang::UO_AddrOf) {
            e = u->getSubExpr()->IgnoreParens();
            if (const auto *sub = llvm::dyn_cast<clang::ArraySubscriptExpr>(e))
                return indexed(sub->getBase(), sub->getIdx(), bytes);
            if (const auto *ptr = llvm::dyn_cast<clang::UnaryOperator>(e))
                if (ptr->getOpcode() == clang::UO_Deref) return extent(ptr->getSubExpr(), bytes);
        } else if (!e->getType()->isArrayType()) {
            return false;
        }
        auto type = e->getType();
        if (type->isIncompleteType() || type->isVariablyModifiedType() ||
            !type->isObjectType()) return false;
        bytes = ctx_.ast.getTypeSizeInChars(type).getQuantity();
        return true;
    }

public:
    explicit StringCountRule(Misra25Ctx &ctx) : ctx_(ctx) {}

    bool VisitCallExpr(clang::CallExpr *call) {
        const auto *fn = call->getDirectCallee();
        if (!fn || !fn->getIdentifier() || call->getNumArgs() < 3 ||
            !ctx_.locInSlice(call->getBeginLoc())) return true;
        auto name = fn->getName();
        if (name.consume_front("__builtin_") && name.consume_front("__") &&
            !name.consume_back("_chk")) return true;
        const bool single = name == "memset" || name == "memchr";
        if (!single && name != "memcpy" && name != "memmove" && name != "memcmp" &&
            name != "strncpy" && name != "strncat" && name != "strncmp" &&
            name != "strxfrm") return true;
        clang::Expr::EvalResult result;
        const auto *count = call->getArg(2);
        if (count->isValueDependent() || !count->EvaluateAsInt(result, ctx_.ast) ||
            !result.Val.isInt() || !seen_.insert(call).second) return true;
        const uint64_t size = result.Val.getInt().getLimitedValue();
        if (size == 0) {
            ctx_.addM25Diag("T-M25-R21-18", call->getBeginLoc(),
                            name.str() + " count is zero.",
                            "Pass a positive count or remove the call.");
            return true;
        }
        for (unsigned i = 0; i < (single ? 1U : 2U); ++i) {
            uint64_t bytes;
            if (!extent(call->getArg(i), bytes) || size <= bytes) continue;
            ctx_.addM25Diag("T-M25-R21-18", call->getBeginLoc(),
                            name.str() + " count " + std::to_string(size) +
                                " exceeds the " + std::to_string(bytes) +
                                " bytes available at argument " + std::to_string(i + 1) + ".",
                            "Check the count against the available bytes at each pointer.");
            break;
        }
        return true;
    }
};

static void checkR2118(Misra25Ctx &ctx) {
    StringCountRule(ctx).TraverseDecl(ctx.ast.getTranslationUnitDecl());
}

// StraightLine reads one function in program order (from CP 8.36, shared since
// CP 8.37). The rule on top says what a value and an lvalue mean and how two
// states join; this says which statement runs after which.
//
// Where paths join, the rule keeps what both agree on. A loop body is read as
// its first pass, and the loop then forgets what it may have assigned. A label
// forgets every variable, because a jump can reach it from anywhere.
//
// Rule supplies value, place, declare, returned, joined, either, tested,
// forget and forgetAll. State is copyable and has a bool named dead.
template <typename Rule, typename State, typename Value> class StraightLine {
protected:
    // Changes lists what a statement may assign, and whether it can jump out.
    struct Changes : clang::RecursiveASTVisitor<Changes> {
        std::set<const clang::VarDecl *> assigned, addressed;
        bool jumps = false;

        void note(std::set<const clang::VarDecl *> &set, const clang::Expr *e) {
            if (const auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(e->IgnoreParens()))
                if (const auto *var = llvm::dyn_cast<clang::VarDecl>(ref->getDecl())) set.insert(var);
        }
        bool VisitBinaryOperator(clang::BinaryOperator *op) {
            if (op->isAssignmentOp()) note(assigned, op->getLHS());
            return true;
        }
        bool VisitUnaryOperator(clang::UnaryOperator *op) {
            if (op->getOpcode() == clang::UO_AddrOf) note(addressed, op->getSubExpr());
            return true;
        }
        bool VisitGCCAsmStmt(clang::GCCAsmStmt *stmt) {
            for (const clang::Expr *out : stmt->outputs()) note(addressed, out);
            return true;
        }
        bool VisitVarDecl(clang::VarDecl *var) { assigned.insert(var); return true; }
        bool VisitBreakStmt(clang::BreakStmt *) { return jumps = true; }
        bool VisitContinueStmt(clang::ContinueStmt *) { return jumps = true; }
        bool VisitGotoStmt(clang::GotoStmt *) { return jumps = true; }
        bool VisitIndirectGotoStmt(clang::IndirectGotoStmt *) { return jumps = true; }
    };

    State state_;
    std::vector<State> switches_;

    Rule &rule() { return static_cast<Rule &>(*this); }

    static Changes changesOf(std::initializer_list<const clang::Stmt *> parts) {
        Changes out;
        for (const auto *part : parts)
            if (part) out.TraverseStmt(const_cast<clang::Stmt *>(part));
        return out;
    }

    template <typename Other> void branch(Other other) {
        const State before = state_;
        other();
        state_ = rule().joined(state_, before);
    }

    void visit(const clang::Stmt *s) {
        const auto *e = llvm::dyn_cast_or_null<clang::Expr>(s);
        if (!e) {
            exec(s);
        } else if (e->isGLValue()) {
            (void)rule().place(e);
        } else {
            (void)rule().value(e);
        }
    }

    // test evaluates a condition that decides which way control goes.
    void test(const clang::Expr *cond) {
        if (cond) visit(cond);
        rule().tested();
    }

    // compound evaluates the expressions that only pass a value on, choose
    // between values, or are never evaluated.
    bool compound(const clang::Expr *e, Value &out) {
        if (const auto *full = llvm::dyn_cast<clang::FullExpr>(e)) {
            out = rule().value(full->getSubExpr());
            return true;
        }
        if (llvm::isa<clang::UnaryExprOrTypeTraitExpr, clang::OffsetOfExpr>(e)) return true;
        if (const auto *op = llvm::dyn_cast<clang::UnaryOperator>(e)) {
            if (op->getOpcode() != clang::UO_Extension) return false;
            out = rule().value(op->getSubExpr());
            return true;
        }
        if (const auto *op = llvm::dyn_cast<clang::BinaryOperator>(e)) {
            if (op->getOpcode() == clang::BO_Comma) {
                visit(op->getLHS());
                out = rule().value(op->getRHS());
                return true;
            }
            if (!op->isLogicalOp()) return false;
            test(op->getLHS());
            branch([&] { visit(op->getRHS()); });
            return true;
        }
        if (const auto *cond = llvm::dyn_cast<clang::ConditionalOperator>(e)) {
            test(cond->getCond());
            const State before = state_;
            const Value left = rule().value(cond->getTrueExpr());
            const State after = state_;
            state_ = before;
            const Value right = rule().value(cond->getFalseExpr());
            state_ = rule().joined(after, state_);
            out = rule().either(left, right);
            return true;
        }
        if (const auto *cond = llvm::dyn_cast<clang::BinaryConditionalOperator>(e)) {
            const Value left = rule().value(cond->getCommon());
            rule().tested();
            Value right;
            branch([&] { right = rule().value(cond->getFalseExpr()); });
            out = rule().either(left, right);
            return true;
        }
        if (const auto *pick = llvm::dyn_cast<clang::GenericSelectionExpr>(e)) {
            if (!pick->isResultDependent()) out = rule().value(pick->getResultExpr());
            return true;
        }
        if (const auto *pick = llvm::dyn_cast<clang::ChooseExpr>(e)) {
            out = rule().value(pick->getChosenSubExpr());
            return true;
        }
        if (const auto *block = llvm::dyn_cast<clang::StmtExpr>(e)) {
            for (const auto *s : block->getSubStmt()->body()) {
                const auto *last = llvm::dyn_cast<clang::Expr>(s);
                if (last && s == block->getSubStmt()->body_back()) {
                    out = rule().value(last);
                } else {
                    visit(s);
                }
            }
            return true;
        }
        return false;
    }

    void exec(const clang::Stmt *s) {
        if (!s) return;
        if (const auto *e = llvm::dyn_cast<clang::Expr>(s)) return visit(e);
        if (const auto *decl = llvm::dyn_cast<clang::DeclStmt>(s)) return rule().declare(decl);
        if (const auto *choice = llvm::dyn_cast<clang::IfStmt>(s)) {
            test(choice->getCond());
            const State before = state_;
            exec(choice->getThen());
            const State after = state_;
            state_ = before;
            exec(choice->getElse());
            state_ = rule().joined(after, state_);
            return;
        }
        if (const auto *loop = llvm::dyn_cast<clang::WhileStmt>(s)) {
            test(loop->getCond());
            const State before = state_;
            exec(loop->getBody());
            state_ = before;
            return rule().forget(changesOf({loop->getCond(), loop->getBody()}));
        }
        if (const auto *loop = llvm::dyn_cast<clang::ForStmt>(s)) {
            exec(loop->getInit());
            test(loop->getCond());
            const State before = state_;
            exec(loop->getBody());
            if (loop->getInc()) visit(loop->getInc());
            state_ = before;
            return rule().forget(changesOf({loop->getCond(), loop->getInc(), loop->getBody()}));
        }
        if (const auto *loop = llvm::dyn_cast<clang::DoStmt>(s)) {
            const State before = state_;
            exec(loop->getBody());
            test(loop->getCond());
            const Changes changes = changesOf({loop->getBody(), loop->getCond()});
            if (changes.jumps) {
                state_ = before;
                rule().forget(changes);
            }
            return;
        }
        if (const auto *choice = llvm::dyn_cast<clang::SwitchStmt>(s)) {
            test(choice->getCond());
            const State before = state_;
            switches_.push_back(before);
            state_.dead = true;
            exec(choice->getBody());
            switches_.pop_back();
            state_ = before;
            return rule().forget(changesOf({choice->getBody()}));
        }
        if (const auto *label = llvm::dyn_cast<clang::SwitchCase>(s)) {
            if (!switches_.empty()) state_ = rule().joined(state_, switches_.back());
            return exec(label->getSubStmt());
        }
        if (const auto *label = llvm::dyn_cast<clang::LabelStmt>(s)) {
            rule().forgetAll();
            state_.dead = false;
            return exec(label->getSubStmt());
        }
        if (const auto *ret = llvm::dyn_cast<clang::ReturnStmt>(s)) {
            if (const auto *e = ret->getRetValue()) rule().returned(e);
            state_.dead = true;
            return;
        }
        for (const auto *child : s->children())
            if (child) visit(child);
        if (llvm::isa<clang::BreakStmt, clang::ContinueStmt, clang::GotoStmt, clang::IndirectGotoStmt>(s))
            state_.dead = true;
    }
};

// Rules 21.19 and 21.20 (CP 8.36). getenv, setlocale, localeconv, strerror
// and the time functions return pointers into storage the library owns. The
// walk follows one function in program order and remembers which local
// pointer holds which result. A result must reach only pointers to const,
// must not be written through, and is over once a later call may reuse its
// storage. Tartarus applies the read-only half to the time results too.
//
// Only a straight line is judged. Where paths join, a pointer keeps its
// result when every path agrees, and a result counts as over when every path
// ended it. A label forgets everything, and a loop body is read as its first
// pass. Calls made by other functions are not seen. A search such as strchr
// returns a pointer into its argument, so it keeps the argument's result.
struct LibraryResults {
    enum Group { GETENV, SETLOCALE, LOCALECONV, STRERROR, TIME_TEXT, TIME_PARTS, GROUPS };

    // Borrow is one library result held by a value: when it was handed out
    // and the local pointer it was last read from.
    struct Borrow {
        Group group = GETENV;
        unsigned born = 0;
        std::string source;
        const clang::VarDecl *via = nullptr;
        bool reported = false;
    };
    using Held = std::optional<Borrow>;

    struct State {
        std::map<const clang::VarDecl *, Borrow> vars;
        std::array<unsigned, GROUPS> ended{}; // when a call last reused the group's storage
        bool dead = false;                    // control left by return, break, continue or goto
    };
};

class LibraryResultRule
    : LibraryResults,
      StraightLine<LibraryResultRule, LibraryResults::State, LibraryResults::Held> {
    friend StraightLine;

    // Place is what an lvalue names: a whole variable, or library storage.
    struct Place {
        const clang::VarDecl *var = nullptr;
        Held storage;
    };

    struct Finding {
        const char *rule;
        clang::SourceLocation loc;
        std::string message;
        std::string hint;
        const clang::VarDecl *declared = nullptr; // the declaration a const would fix
    };

    Misra25Ctx &ctx_;
    unsigned clock_ = 0;
    std::set<const clang::VarDecl *> addressed_, mutated_;
    std::map<const clang::VarDecl *, const clang::DeclStmt *> single_;
    std::vector<Finding> findings_;
    std::set<std::pair<std::string, clang::SourceLocation>> seen_;

    static bool libraryName(const clang::FunctionDecl *fn) {
        return fn && fn->getIdentifier() && fn->isExternallyVisible();
    }

    // searches says whether a call returns a pointer into its first argument.
    static bool searches(const clang::FunctionDecl *fn) {
        static const std::set<std::string> names = {"strchr", "strrchr", "strstr", "strpbrk", "memchr"};
        return libraryName(fn) && names.count(fn->getName().str()) != 0;
    }

    static bool sourceGroup(const clang::FunctionDecl *fn, Group &group) {
        if (!libraryName(fn)) return false;
        static const std::map<std::string, Group> table = {
            {"getenv", GETENV},       {"setlocale", SETLOCALE},   {"localeconv", LOCALECONV},
            {"strerror", STRERROR},   {"asctime", TIME_TEXT},     {"ctime", TIME_TEXT},
            {"gmtime", TIME_PARTS},   {"localtime", TIME_PARTS},
        };
        const auto it = table.find(fn->getName().str());
        if (it == table.end()) return false;
        group = it->second;
        return true;
    }

    bool over(const Borrow &b) const { return b.born < state_.ended[b.group]; }

    void report(const char *rule, clang::SourceLocation loc, std::string message, std::string hint,
                const clang::VarDecl *declared = nullptr) {
        if (seen_.insert({rule, ctx_.ast.getSourceManager().getExpansionLoc(loc)}).second)
            findings_.push_back({rule, loc, std::move(message), std::move(hint), declared});
    }

    // used reports a result read after a later call ended it, once per read.
    void used(Held &held, clang::SourceLocation loc) {
        if (!held || held->reported || !over(*held)) return;
        held->reported = true;
        const std::string what = held->via ? "'" + held->via->getNameAsString() + "' holds a"
                                           : std::string("This expression holds a");
        report("T-M25-R21-20", loc,
               what + " result of " + held->source +
                   " that a later library call may already have overwritten.",
               "Copy the data before the next call, or call " + held->source + " again before this use.");
    }

    std::string readOnlyNote(const Borrow &b) const {
        return b.group == TIME_TEXT || b.group == TIME_PARTS
                   ? " Tartarus applies the read-only limit to time results too."
                   : "";
    }

    // converted reports a result handed to a pointer type that allows writes.
    void converted(const Held &held, clang::QualType type, clang::SourceLocation loc,
                   const clang::VarDecl *declared = nullptr) {
        if (!held || !type->isPointerType()) return;
        const clang::QualType target = type->getPointeeType();
        if (target.isConstQualified() || target->isFunctionType()) return;
        if (held->via) mutated_.insert(held->via);
        report("T-M25-R21-19", loc,
               "A result of " + held->source + " reaches a pointer that allows writes." + readOnlyNote(*held),
               "Use a pointer to const, and copy the data into your own buffer before editing it.",
               declared);
    }

    void written(const Held &held, clang::SourceLocation loc) {
        if (!held) return;
        if (held->via) mutated_.insert(held->via);
        report("T-M25-R21-19", loc,
               "This writes to storage that " + held->source + " returned." + readOnlyNote(*held),
               "Copy the data into your own buffer and edit the copy.");
    }

    void hold(const clang::VarDecl *var, const Held &held) {
        if (held && var->isLocalVarDeclOrParm() && var->getType()->isPointerType() &&
            !var->getType().isVolatileQualified() && !addressed_.count(var)) {
            state_.vars[var] = *held;
        } else {
            state_.vars.erase(var);
        }
    }

    static State joined(const State &a, const State &b) {
        if (a.dead) return b;
        if (b.dead) return a;
        State out;
        for (const auto &[var, left] : a.vars) {
            const auto it = b.vars.find(var);
            if (it == b.vars.end() || it->second.group != left.group) continue;
            out.vars[var] = it->second.born > left.born ? it->second : left;
        }
        for (size_t i = 0; i < out.ended.size(); ++i) out.ended[i] = std::min(a.ended[i], b.ended[i]);
        return out;
    }

    static Held either(const Held &a, const Held &b) { return a ? a : b; }

    // tested: a condition says nothing about who owns a result.
    void tested() {}

    void forget(const Changes &changes) {
        for (const auto *var : changes.assigned) state_.vars.erase(var);
    }

    void forgetAll() { state_.vars.clear(); }

    Place place(const clang::Expr *e) {
        e = e->IgnoreParens();
        if (const auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
            return {llvm::dyn_cast<clang::VarDecl>(ref->getDecl()), std::nullopt};
        }
        if (const auto *member = llvm::dyn_cast<clang::MemberExpr>(e)) {
            const auto *base = member->getBase();
            return {nullptr, member->isArrow() || !base->isGLValue() ? value(base) : place(base).storage};
        }
        if (const auto *sub = llvm::dyn_cast<clang::ArraySubscriptExpr>(e)) {
            Held left = value(sub->getLHS()), right = value(sub->getRHS());
            return {nullptr, left ? left : right};
        }
        if (const auto *op = llvm::dyn_cast<clang::UnaryOperator>(e)) {
            if (op->getOpcode() == clang::UO_Deref) return {nullptr, value(op->getSubExpr())};
            if (op->getOpcode() == clang::UO_Extension) return place(op->getSubExpr());
        }
        for (const auto *child : e->children()) visit(child);
        return {};
    }

    // load reads an lvalue. A pointer kept inside library storage, such as a
    // member of struct lconv, leads to library storage as well.
    Held load(const clang::Expr *sub, clang::QualType type) {
        Place from = place(sub);
        used(from.storage, sub->getExprLoc());
        if (!type->isPointerType()) return std::nullopt;
        if (!from.var) return from.storage;
        const auto it = state_.vars.find(from.var);
        if (it == state_.vars.end()) return std::nullopt;
        Held held = it->second;
        held->via = from.var;
        used(held, sub->getExprLoc());
        return held;
    }

    Held call(const clang::CallExpr *c) {
        if (c->isUnevaluatedBuiltinCall(ctx_.ast)) return std::nullopt;
        const auto *fn = c->getDirectCallee();
        if (!fn) visit(c->getCallee());
        const auto *type = c->getCallee()->getType()->isPointerType()
                               ? c->getCallee()->getType()->getPointeeType()->getAs<clang::FunctionProtoType>()
                               : nullptr;
        std::vector<Held> held;
        for (const auto *arg : c->arguments()) {
            if (arg->isGLValue()) {
                (void)place(arg);
                held.push_back(std::nullopt);
            } else {
                held.push_back(value(arg));
            }
        }
        // Every argument is evaluated before the call, so a result that one
        // argument fetched is over if another argument's call reused it.
        for (unsigned i = 0; i < held.size(); ++i) {
            used(held[i], c->getArg(i)->getExprLoc());
            // Without a prototype nothing promises to leave the storage alone.
            if (!type || i < type->getNumParams()) {
                converted(held[i], c->getArg(i)->getType(), c->getArg(i)->getExprLoc());
            }
        }
        if (fn && fn->isNoReturn()) state_.dead = true;
        if (searches(fn) && !held.empty()) return held[0];
        Group group;
        if (!sourceGroup(fn, group)) return std::nullopt;
        state_.ended[group] = ++clock_;
        if (group == SETLOCALE) state_.ended[LOCALECONV] = clock_;
        Borrow out;
        out.group = group;
        out.born = clock_;
        out.source = fn->getName().str();
        return out;
    }

    Held assign(const clang::BinaryOperator *op) {
        Place to = place(op->getLHS());
        Held held = value(op->getRHS());
        used(to.storage, op->getOperatorLoc());
        written(to.storage, op->getOperatorLoc());
        if (op->getOpcode() == clang::BO_Assign) {
            used(held, op->getRHS()->getExprLoc());
            converted(held, op->getRHS()->getType(), op->getRHS()->getExprLoc());
            if (to.var) hold(to.var, held);
            return held;
        }
        return op->getType()->isPointerType() && to.var ? load(op->getLHS(), op->getType()) : std::nullopt;
    }

    Held binary(const clang::BinaryOperator *op) {
        if (op->isAssignmentOp()) return assign(op);
        Held left = value(op->getLHS()), right = value(op->getRHS());
        used(left, op->getLHS()->getExprLoc());
        used(right, op->getRHS()->getExprLoc());
        if (!op->getType()->isPointerType()) return std::nullopt;
        return left ? left : right;
    }

    Held value(const clang::Expr *e) {
        e = e->IgnoreParens();
        if (e->isGLValue()) {
            return place(e).storage;
        }
        Held through;
        if (compound(e, through)) return through;
        if (const auto *c = llvm::dyn_cast<clang::CallExpr>(e)) return call(c);
        if (const auto *cast = llvm::dyn_cast<clang::CastExpr>(e)) {
            const auto *sub = cast->getSubExpr();
            if (cast->getCastKind() == clang::CK_LValueToRValue) return load(sub, e->getType());
            if (cast->getCastKind() == clang::CK_ArrayToPointerDecay) return place(sub).storage;
            // (void)p discards p without using it.
            if (cast->getCastKind() == clang::CK_ToVoid &&
                llvm::isa<clang::DeclRefExpr>(sub->IgnoreParenImpCasts())) return std::nullopt;
            if (sub->isGLValue()) {
                (void)place(sub);
                return std::nullopt;
            }
            Held held = value(sub);
            return e->getType()->isPointerType() ? held : std::nullopt;
        }
        if (const auto *op = llvm::dyn_cast<clang::BinaryOperator>(e)) return binary(op);
        if (const auto *op = llvm::dyn_cast<clang::UnaryOperator>(e)) {
            if (op->getOpcode() == clang::UO_AddrOf) return place(op->getSubExpr()).storage;
            if (op->isIncrementDecrementOp()) {
                Place at = place(op->getSubExpr());
                if (at.var) return load(op->getSubExpr(), op->getType());
                used(at.storage, op->getOperatorLoc());
                written(at.storage, op->getOperatorLoc());
                return std::nullopt;
            }
        }
        if (const auto *list = llvm::dyn_cast<clang::InitListExpr>(e)) {
            if (const auto *semantic = list->getSemanticForm()) list = semantic;
            const bool scalar = !e->getType()->isRecordType() && !e->getType()->isArrayType();
            if (scalar && list->getNumInits() == 1) return value(list->getInit(0));
            for (const auto *init : list->inits()) {
                if (!init) continue;
                Held held = value(init);
                used(held, init->getExprLoc());
                converted(held, init->getType(), init->getExprLoc());
            }
            return std::nullopt;
        }
        for (const auto *child : e->children())
            if (child) visit(child);
        return std::nullopt;
    }

    void declare(const clang::DeclStmt *s) {
        for (const auto *decl : s->decls()) {
            const auto *var = llvm::dyn_cast<clang::VarDecl>(decl);
            if (!var) continue;
            state_.vars.erase(var);
            const auto *init = var->getInit();
            if (!init) continue;
            Held held = value(init);
            if (!var->getType()->isPointerType()) continue;
            used(held, init->getExprLoc());
            converted(held, init->getType(), init->getExprLoc(), s->isSingleDecl() ? var : nullptr);
            hold(var, held);
        }
    }

    void returned(const clang::Expr *e) {
        Held held = value(e);
        used(held, e->getExprLoc());
        converted(held, e->getType(), e->getExprLoc());
    }

    // constFix inserts const before the type a declaration names. It is not
    // offered when the function also writes through the pointer or passes it
    // on as writable: const alone would only move the error.
    std::vector<LintFix> constFix(const clang::VarDecl *var) const {
        if (!var || mutated_.count(var) || !var->getTypeSourceInfo() ||
            var->getTypeSourceInfo()->getTypeLoc().getUnqualifiedLoc().getAs<clang::PointerTypeLoc>().isNull()) return {};
        const auto at = var->getTypeSpecStartLoc();
        LintFix fix;
        if (!at.isFileID() || !var->getLocation().isFileID() ||
            !ctx_.makeLintFix(clang::CharSourceRange::getCharRange(at, at), "const ", "suggested",
                              "T-M25-R21-19-const", fix)) return {};
        return {fix};
    }

public:
    explicit LibraryResultRule(Misra25Ctx &ctx) : ctx_(ctx) {}

    void run(const std::string &rule) {
        for (const auto *fn : ctx_.functions) {
            if (!fn->doesThisDeclarationHaveABody() || !ctx_.locInSlice(fn->getLocation())) continue;
            state_ = State();
            addressed_ = changesOf({fn->getBody()}).addressed;
            mutated_.clear();
            findings_.clear();
            exec(fn->getBody());
            for (const auto &f : findings_) {
                if (rule == f.rule) ctx_.addM25Diag(f.rule, f.loc, f.message, f.hint, constFix(f.declared));
            }
        }
    }
};

static void checkLibraryResults(Misra25Ctx &ctx, const char *rule) {
    LibraryResultRule(ctx).run(rule);
}

static void checkR2119(Misra25Ctx &ctx) { checkLibraryResults(ctx, "T-M25-R21-19"); }

static void checkR2120(Misra25Ctx &ctx) { checkLibraryResults(ctx, "T-M25-R21-20"); }

// Rule 22.2 (CP 8.37). Only memory an allocator returned may be released, and
// only once. The walk follows local pointers through one function and reports
// free, or realloc, of an object, a string literal, a function, alloca storage,
// a pointer moved away from the start of its block, or a block already released.
//
// A release on one path, or by realloc (which releases only on success), counts
// until the next test: that test may be what tells the cases apart. Pointers in
// objects and releases inside other functions are not followed, and a label
// starts afresh.
struct FreedMemory {
    struct Target {
        enum Kind { MEMORY, NONE, OBJECT, TEXT, FUNCTION, STACK } kind = MEMORY;
        unsigned id = 0; // which value a MEMORY pointer holds; 0 is not known
        const clang::VarDecl *object = nullptr;
        std::optional<int64_t> offset = 0; // in bytes from that value or object
    };

    enum Release { HELD, MAYBE, GONE };

    // Block is what is known about the memory one pointer value names.
    struct Block {
        std::optional<int64_t> start; // where it begins, once a call has shown it
        Release release = HELD;
        bool moved = false; // released by realloc, if that call succeeded
    };

    struct State {
        std::map<const clang::VarDecl *, Target> vars;
        std::map<unsigned, Block> blocks;
        bool dead = false;
    };
};

class FreedMemoryRule
    : FreedMemory,
      StraightLine<FreedMemoryRule, FreedMemory::State, FreedMemory::Target> {
    friend StraightLine;

    struct Place {
        const clang::VarDecl *var = nullptr; // set when the lvalue is a whole variable
        Target at;                           // its address
    };

    Misra25Ctx &ctx_;
    unsigned last_ = 0;
    std::set<const clang::VarDecl *> addressed_;

    Target fresh() {
        Target out;
        out.id = ++last_;
        return out;
    }

    Target bound(const Target &t) { return t.kind == Target::MEMORY && t.id == 0 ? fresh() : t; }

    bool tracked(const clang::VarDecl *var) const {
        return var && var->isLocalVarDeclOrParm() && var->getType()->isPointerType() &&
               !var->getType().isVolatileQualified() && !addressed_.count(var);
    }

    static bool same(const Target &a, const Target &b) {
        return a.kind == b.kind && a.id == b.id && a.object == b.object;
    }

    static Target either(const Target &a, const Target &b) {
        if (!same(a, b)) return {};
        Target out = a;
        if (a.offset != b.offset) out.offset.reset();
        return out;
    }

    State joined(const State &a, const State &b) {
        if (a.dead) return b;
        if (b.dead) return a;
        State out;
        for (const auto &[var, left] : a.vars) {
            const auto it = b.vars.find(var);
            if (it != b.vars.end()) out.vars[var] = bound(either(left, it->second));
        }
        std::set<unsigned> ids;
        for (const auto &entry : a.blocks) ids.insert(entry.first);
        for (const auto &entry : b.blocks) ids.insert(entry.first);
        for (const unsigned id : ids) {
            const auto left = a.blocks.find(id), right = b.blocks.find(id);
            const Block x = left == a.blocks.end() ? Block() : left->second;
            const Block y = right == b.blocks.end() ? Block() : right->second;
            Block both;
            if (x.start == y.start) both.start = x.start;
            if (x.release == GONE && y.release == GONE) {
                both.release = GONE;
            } else if (x.release != HELD || y.release != HELD) {
                both.release = MAYBE;
                both.moved = (x.release == HELD || x.moved) && (y.release == HELD || y.moved);
            }
            out.blocks[id] = both;
        }
        return out;
    }

    void tested() {
        for (auto &entry : state_.blocks)
            if (entry.second.release == MAYBE) entry.second.release = HELD;
    }

    void forget(const Changes &changes) {
        for (const auto *var : changes.assigned)
            if (tracked(var)) state_.vars[var] = fresh();
    }

    void forgetAll() {
        for (auto &entry : state_.vars) entry.second = fresh();
    }

    // moved is t plus count elements of the type that pointer points to.
    Target moved(Target t, clang::QualType pointer, std::optional<int64_t> count) const {
        // A GNU vector is subscripted too, but it is not a pointer.
        if (t.kind == Target::NONE || !pointer->isPointerType()) return {};
        if (count && *count == 0) return t;
        const clang::QualType element = pointer->getPointeeType();
        int64_t bytes = 1;
        if (!element->isVoidType() && !element->isFunctionType()) {
            if (element->isIncompleteType() || !element->isConstantSizeType()) count.reset();
            else bytes = ctx_.ast.getTypeSizeInChars(element).getQuantity();
        }
        int64_t by = 0, at = 0;
        if (!count || !t.offset || __builtin_mul_overflow(*count, bytes, &by) ||
            __builtin_add_overflow(*t.offset, by, &at)) {
            t.offset.reset();
        } else {
            t.offset = at;
        }
        return t;
    }

    std::optional<int64_t> constant(const clang::Expr *e, bool negate = false) const {
        int64_t n = 0;
        if (!evalConstIndex(e, ctx_.ast, n)) return std::nullopt;
        if (negate && __builtin_sub_overflow(int64_t(0), n, &n)) return std::nullopt;
        return n;
    }

    Place place(const clang::Expr *e) {
        e = e->IgnoreParens();
        Place out;
        if (const auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
            out.var = llvm::dyn_cast<clang::VarDecl>(ref->getDecl());
            if (out.var) {
                out.at.kind = Target::OBJECT;
                out.at.object = out.var;
            } else if (llvm::isa<clang::FunctionDecl>(ref->getDecl())) {
                out.at.kind = Target::FUNCTION;
            }
            return out;
        }
        if (const auto *member = llvm::dyn_cast<clang::MemberExpr>(e)) {
            const auto *base = member->getBase();
            if (member->isArrow()) {
                out.at = value(base);
            } else if (base->isGLValue()) {
                out.at = place(base).at;
            } else {
                visit(base);
                return out;
            }
            const auto *field = llvm::dyn_cast<clang::FieldDecl>(member->getMemberDecl());
            if (!field) return {};
            const auto at = ctx_.ast.toCharUnitsFromBits(int64_t(ctx_.ast.getFieldOffset(field)));
            out.at = moved(out.at, ctx_.ast.getPointerType(ctx_.ast.CharTy), at.getQuantity());
            return out;
        }
        if (const auto *sub = llvm::dyn_cast<clang::ArraySubscriptExpr>(e)) {
            const Target base = value(sub->getBase());
            visit(sub->getIdx());
            out.at = moved(base, sub->getBase()->getType(), constant(sub->getIdx()));
            return out;
        }
        if (const auto *op = llvm::dyn_cast<clang::UnaryOperator>(e)) {
            if (op->getOpcode() == clang::UO_Extension) return place(op->getSubExpr());
            if (op->getOpcode() == clang::UO_Deref) {
                out.at = value(op->getSubExpr());
                return out;
            }
        }
        if (llvm::isa<clang::StringLiteral, clang::PredefinedExpr>(e)) {
            out.at.kind = Target::TEXT;
            return out;
        }
        for (const auto *child : e->children())
            if (child) visit(child);
        if (llvm::isa<clang::CompoundLiteralExpr>(e)) out.at.kind = Target::OBJECT;
        return out;
    }

    Target load(const clang::Expr *sub, clang::QualType type) {
        const Place from = place(sub);
        if (!type->isPointerType() || !tracked(from.var)) return {};
        const auto it = state_.vars.find(from.var);
        return it != state_.vars.end() ? it->second : (state_.vars[from.var] = fresh());
    }

    void report(const clang::CallExpr *c, const std::string &message, const std::string &hint) {
        ctx_.addM25Diag("T-M25-R22-2", c->getBeginLoc(), message, hint);
    }

    // release judges the pointer handed to free or realloc.
    void release(const clang::CallExpr *c, const std::string &name, const Target &t) {
        static const char *const kObjectHint =
            "Release only a pointer that malloc, calloc or realloc returned.";
        if (state_.dead || t.kind == Target::NONE) return;
        if (t.kind == Target::OBJECT) {
            return report(c, "'" + name + "' is given the address of " +
                                 (t.object ? "'" + t.object->getNameAsString() + "'" : "a compound literal") +
                                 ", which no allocator returned.", kObjectHint);
        }
        if (t.kind != Target::MEMORY) {
            return report(c, "'" + name + "' is given " +
                                 (t.kind == Target::TEXT       ? "a string literal"
                                  : t.kind == Target::FUNCTION ? "the address of a function"
                                                               : "storage from alloca") +
                                 ", which no allocator returned.", kObjectHint);
        }
        if (t.id == 0) return;
        Block &block = state_.blocks[t.id];
        if (block.release != HELD) {
            report(c, block.release == GONE ? "This memory has already been released."
                      : block.moved ? "An earlier realloc may already have released this memory."
                                    : "One path to this call has already released this memory.",
                   block.moved ? "Use the pointer realloc returned; release the old one only where realloc returned NULL."
                               : "Release each allocation in one place, and set the pointer to NULL after it.");
        } else if (block.start && t.offset && *block.start != *t.offset) {
            return report(c, "'" + name + "' is given a pointer that is not the start of its allocation.",
                          "Keep the pointer the allocator returned and release that one.");
        }
        if (!block.start) block.start = t.offset;
        if (block.release == GONE) return;
        block.moved = name != "free";
        block.release = block.moved ? MAYBE : GONE;
    }

    static bool in(const std::set<std::string> &names, const std::string &name) {
        return names.count(name) != 0;
    }

    Target call(const clang::CallExpr *c) {
        static const std::set<std::string> allocators = {
            "malloc", "calloc", "realloc", "reallocarray", "aligned_alloc", "memalign", "valloc",
            "strdup", "strndup"};
        static const std::set<std::string> copies = {
            "memcpy", "memmove", "memset", "strcpy", "strncpy", "strcat", "strncat"};
        static const std::set<std::string> searches = {
            "memchr", "strchr", "strrchr", "strstr", "strpbrk"};

        if (c->isUnevaluatedBuiltinCall(ctx_.ast)) return {};
        const auto *fn = c->getDirectCallee();
        if (!fn) visit(c->getCallee());
        std::vector<Target> args;
        for (const auto *arg : c->arguments()) {
            if (arg->isGLValue()) {
                (void)place(arg);
                args.emplace_back();
            } else {
                args.push_back(value(arg));
            }
        }
        if (!fn || !fn->getIdentifier() || !fn->isExternallyVisible()) return {};
        if (fn->isNoReturn()) state_.dead = true;
        llvm::StringRef spelled = fn->getName();
        spelled.consume_front("__builtin_");
        const std::string name = spelled.str();
        if (!args.empty() && (name == "free" || name == "realloc" || name == "reallocarray"))
            release(c, name, args[0]);
        if (in(allocators, name)) {
            const Target out = fresh();
            state_.blocks[out.id].start = 0;
            return out;
        }
        Target out;
        if (name == "alloca" || name == "alloca_with_align") {
            out.kind = Target::STACK;
        } else if (!args.empty() && in(copies, name)) {
            out = args[0];
        } else if (!args.empty() && in(searches, name)) {
            out = moved(args[0], ctx_.ast.getPointerType(ctx_.ast.CharTy), std::nullopt);
        }
        return out;
    }

    Target assign(const clang::BinaryOperator *op) {
        const Place to = place(op->getLHS());
        const Target right = value(op->getRHS());
        if (!tracked(to.var)) return op->getOpcode() == clang::BO_Assign ? right : Target();
        if (op->getOpcode() == clang::BO_Assign) return state_.vars[to.var] = bound(right);
        return step(to.var, op->getLHS()->getType(),
                    constant(op->getRHS(), op->getOpcode() == clang::BO_SubAssign));
    }

    // step moves a tracked pointer and returns where it now points.
    Target step(const clang::VarDecl *var, clang::QualType type, std::optional<int64_t> count) {
        const auto it = state_.vars.find(var);
        const Target old = it == state_.vars.end() ? fresh() : it->second;
        return state_.vars[var] = bound(moved(old, type, count));
    }

    Target value(const clang::Expr *e) {
        e = e->IgnoreParens();
        if (e->isGLValue()) {
            (void)place(e);
            return {};
        }
        Target through;
        if (compound(e, through)) return through;
        if (const auto *c = llvm::dyn_cast<clang::CallExpr>(e)) return call(c);
        if (const auto *cast = llvm::dyn_cast<clang::CastExpr>(e)) {
            const auto *sub = cast->getSubExpr();
            switch (cast->getCastKind()) {
            case clang::CK_LValueToRValue: return load(sub, e->getType());
            case clang::CK_ArrayToPointerDecay:
            case clang::CK_FunctionToPointerDecay: return place(sub).at;
            case clang::CK_NullToPointer: {
                Target none;
                none.kind = Target::NONE;
                return none;
            }
            default: break;
            }
            if (sub->isGLValue()) {
                (void)place(sub);
                return {};
            }
            const Target held = value(sub);
            return e->getType()->isPointerType() && sub->getType()->isPointerType() ? held : Target();
        }
        if (const auto *op = llvm::dyn_cast<clang::BinaryOperator>(e)) {
            if (op->isAssignmentOp()) return assign(op);
            const Target left = value(op->getLHS()), right = value(op->getRHS());
            if (!op->isAdditiveOp() || !op->getType()->isPointerType()) return {};
            if (op->getLHS()->getType()->isPointerType())
                return moved(left, op->getType(), constant(op->getRHS(), op->getOpcode() == clang::BO_Sub));
            return moved(right, op->getType(), constant(op->getLHS()));
        }
        if (const auto *op = llvm::dyn_cast<clang::UnaryOperator>(e)) {
            if (op->getOpcode() == clang::UO_AddrOf) return place(op->getSubExpr()).at;
            if (op->isIncrementDecrementOp()) {
                const auto *var = place(op->getSubExpr()).var;
                if (!tracked(var)) return {};
                const Target before = load(op->getSubExpr(), op->getType());
                const Target after = step(var, op->getType(), op->isIncrementOp() ? 1 : -1);
                return op->isPrefix() ? after : before;
            }
        }
        if (const auto *list = llvm::dyn_cast<clang::InitListExpr>(e)) {
            if (const auto *semantic = list->getSemanticForm()) list = semantic;
            if (e->getType()->isPointerType() && list->getNumInits() == 1) return value(list->getInit(0));
            for (const auto *init : list->inits())
                if (init) visit(init);
            return {};
        }
        for (const auto *child : e->children())
            if (child) visit(child);
        return {};
    }

    void declare(const clang::DeclStmt *s) {
        for (const auto *decl : s->decls()) {
            const auto *var = llvm::dyn_cast<clang::VarDecl>(decl);
            if (!var) continue;
            // A static object is initialized once, before any call.
            const Target held = var->hasInit() && !var->isStaticLocal() ? value(var->getInit()) : Target();
            if (tracked(var)) state_.vars[var] = bound(held);
        }
    }

    void returned(const clang::Expr *e) { visit(e); }

public:
    explicit FreedMemoryRule(Misra25Ctx &ctx) : ctx_(ctx) {}

    void run() {
        for (const auto *fn : ctx_.functions) {
            if (!fn->doesThisDeclarationHaveABody() || !ctx_.locInSlice(fn->getLocation())) continue;
            state_ = State();
            addressed_ = changesOf({fn->getBody()}).addressed;
            for (const auto *parm : fn->parameters())
                if (tracked(parm)) state_.vars[parm] = fresh();
            exec(fn->getBody());
        }
    }
};

static void checkR222(Misra25Ctx &ctx) { FreedMemoryRule(ctx).run(); }

// Rules 22.4-6. A local copy shares the stream's identity. Reassigning
// either variable replaces just its binding, closing affects every copy.
struct Streams {
    struct Handle {
        unsigned id = 0;
        bool readOnly = false;
        bool closed = false;
    };
    struct State {
        std::map<const clang::VarDecl *, Handle> vars;
        bool dead = false;
    };
};

class StreamRule : Streams, StraightLine<StreamRule, Streams::State, Streams::Handle> {
    friend StraightLine;
    Misra25Ctx &ctx_;
    const unsigned rule_;
    clang::QualType file_;
    unsigned next_ = 0;

    bool file(clang::QualType type) const {
        return !type.isNull() && !file_.isNull() && ctx_.ast.hasSameUnqualifiedType(type, file_);
    }

    Handle either(const Handle &a, const Handle &b) {
        return {a.id == b.id ? a.id : 0, a.readOnly && b.readOnly, a.closed && b.closed};
    }

    State joined(const State &a, const State &b) {
        if (a.dead) return b;
        if (b.dead) return a;
        State out;
        for (const auto &[var, left] : a.vars) {
            const auto it = b.vars.find(var);
            if (it != b.vars.end()) out.vars[var] = either(left, it->second);
        }
        return out;
    }

    void forget(const Changes &c) {
        for (const auto *v : c.assigned) state_.vars.erase(v);
        for (const auto *v : c.addressed) state_.vars.erase(v);
    }
    void forgetAll() { state_.vars.clear(); }
    void tested() {}

    Handle bind(const clang::VarDecl *v, Handle h) {
        if (v && v->getType()->isPointerType()) {
            if (!h.id) h.id = ++next_;
            state_.vars[v] = h;
        }
        return h;
    }

    void declare(const clang::DeclStmt *s) {
        for (const auto *d : s->decls())
            if (const auto *v = llvm::dyn_cast<clang::VarDecl>(d))
                bind(v, v->hasInit() ? value(v->getInit()) : Handle());
    }
    void returned(const clang::Expr *e) { visit(e); }

    void deref(const clang::Expr *e) {
        if (rule_ == 5 && ctx_.locInSlice(e->getExprLoc()))
            ctx_.addM25Diag("T-M25-R22-5", e->getExprLoc(),
                            "This expression accesses the contents of a FILE.",
                            "Keep the stream opaque and pass its pointer to a stream function.");
    }

    void place(const clang::Expr *e) { (void)value(e); }

    // A plain assignment and &f take the location without reading the handle.
    const clang::VarDecl *location(const clang::Expr *e) {
        e = e->IgnoreParens();
        if (const auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(e))
            return llvm::dyn_cast<clang::VarDecl>(ref->getDecl());
        (void)value(e);
        return nullptr;
    }

    Handle call(const clang::CallExpr *c) {
        if (c->isUnevaluatedBuiltinCall(ctx_.ast)) return {};
        const auto *fn = c->getDirectCallee();
        if (!fn) visit(c->getCallee());
        std::vector<Handle> args;
        for (const auto *arg : c->arguments()) args.push_back(value(arg));
        if (!fn || !fn->getIdentifier() || !fn->isExternallyVisible()) return {};
        if (fn->isNoReturn()) state_.dead = true;
        llvm::StringRef name = fn->getName();
        name.consume_front("__builtin_");
        if (name == "fopen" && args.size() == 2) {
            Handle h{++next_};
            if (const auto *lit = llvm::dyn_cast<clang::StringLiteral>(c->getArg(1)->IgnoreParenCasts())) {
                if (lit->getCharByteWidth() == 1) {
                    const auto mode = lit->getString().split('\0').first;
                    h.readOnly = !mode.empty() && mode.front() == 'r' && !mode.contains('+');
                }
            }
            return h;
        }
        if (name == "fclose" && args.size() == 1 && args[0].id) {
            for (auto &[var, h] : state_.vars)
                if (h.id == args[0].id) h.closed = true;
        }
        if (rule_ != 4 || state_.dead || !ctx_.locInSlice(c->getBeginLoc())) return {};
        unsigned index;
        if (name == "fprintf" || name == "__fprintf_chk" || name == "fflush") index = 0;
        else if (name == "fputc" || name == "putc" || name == "fputs") index = 1;
        else if (name == "fwrite") index = 3;
        else return {};
        if (index < args.size() && args[index].readOnly)
            ctx_.addM25Diag("T-M25-R22-4", c->getBeginLoc(),
                            "'" + name.str() + "' targets a stream opened for reading only.",
                            "Use a stream opened for output or remove the write.");
        return {};
    }

    Handle value(const clang::Expr *e) {
        e = e->IgnoreParens();
        Handle out;
        if (compound(e, out)) return out;
        if (const auto *c = llvm::dyn_cast<clang::CallExpr>(e)) return call(c);
        if (const auto *cast = llvm::dyn_cast<clang::CastExpr>(e)) {
            const Handle h = value(cast->getSubExpr());
            return e->getType()->isPointerType() ? h : Handle();
        }
        if (const auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
            const auto *v = llvm::dyn_cast<clang::VarDecl>(ref->getDecl());
            const auto it = state_.vars.find(v);
            if (it == state_.vars.end()) return bind(v, {});
            if (rule_ == 6 && it->second.closed && !state_.dead && ctx_.locInSlice(e->getExprLoc()))
                ctx_.addM25Diag("T-M25-R22-6", e->getExprLoc(),
                                "This pointer refers to a stream already closed by fclose.",
                                "Replace the pointer before using it again.");
            return it->second;
        }
        if (const auto *op = llvm::dyn_cast<clang::BinaryOperator>(e)) {
            if (op->isCompoundAssignmentOp()) {
                (void)value(op->getLHS());
                (void)value(op->getRHS());
                if (const auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(op->getLHS()->IgnoreParens()))
                    state_.vars.erase(llvm::dyn_cast<clang::VarDecl>(ref->getDecl()));
                return {};
            }
            if (op->getOpcode() == clang::BO_Assign) {
                const Handle h = value(op->getRHS());
                return bind(location(op->getLHS()), h);
            }
        }
        if (const auto *op = llvm::dyn_cast<clang::UnaryOperator>(e)) {
            if (op->isIncrementDecrementOp()) {
                (void)value(op->getSubExpr());
                if (const auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(op->getSubExpr()->IgnoreParens()))
                    state_.vars.erase(llvm::dyn_cast<clang::VarDecl>(ref->getDecl()));
                return {};
            }
            if (op->getOpcode() == clang::UO_AddrOf) {
                state_.vars.erase(location(op->getSubExpr()));
                return {};
            }
            if (op->getOpcode() == clang::UO_Deref && file(e->getType())) deref(e);
        }
        if (const auto *member = llvm::dyn_cast<clang::MemberExpr>(e))
            if (member->isArrow() && file(member->getBase()->getType()->getPointeeType())) deref(e);
        if (llvm::isa<clang::ArraySubscriptExpr>(e) && file(e->getType())) deref(e);
        if (const auto *list = llvm::dyn_cast<clang::InitListExpr>(e))
            if (e->getType()->isPointerType() && list->getNumInits() == 1) return value(list->getInit(0));
        for (const auto *child : e->children())
            if (child) visit(child);
        return {};
    }

public:
    StreamRule(Misra25Ctx &ctx, unsigned rule) : ctx_(ctx), rule_(rule) {}

    void run() {
        // Match the underlying type even through qualified aliases.
        for (const auto *d : ctx_.ast.getTranslationUnitDecl()->decls()) {
            const auto *td = llvm::dyn_cast<clang::TypedefNameDecl>(d);
            if (td && td->getName() == "FILE") {
                file_ = td->getUnderlyingType();
                break;
            }
        }
        if (rule_ == 5 && file_.isNull()) return;
        for (const auto *fn : ctx_.functions) {
            if (!fn->doesThisDeclarationHaveABody() || !ctx_.locInSlice(fn->getLocation())) continue;
            state_ = State();
            for (const auto *parm : fn->parameters()) bind(parm, {});
            exec(fn->getBody());
        }
    }
};

static void checkR224(Misra25Ctx &ctx) { StreamRule(ctx, 4).run(); }
static void checkR225(Misra25Ctx &ctx) { StreamRule(ctx, 5).run(); }
static void checkR226(Misra25Ctx &ctx) { StreamRule(ctx, 6).run(); }

// Rule 19.1. Keep the address of a pointer distinct from its value. Each
// load starts a new byte range, identified by the location of the load.
// Thus p->a and p->b share storage but p->a.ptr and p->b.ptr need not.
class OverlapRule : public clang::RecursiveASTVisitor<OverlapRule> {
    struct Address {
        const clang::Decl *root = nullptr;
        std::vector<int64_t> loads;
        int64_t offset = 0;
        bool known = true;

        bool sharesBase(const Address &other) const {
            return root && root == other.root && loads == other.loads;
        }

        // Subtract in unsigned arithmetic even when the offsets straddle zero.
        bool intersects(const Address &other, uint64_t bytes) const {
            const auto lo = std::min(offset, other.offset);
            const auto hi = std::max(offset, other.offset);
            return uint64_t(hi) - uint64_t(lo) < bytes;
        }
    };

    Misra25Ctx &ctx_;
    std::set<const clang::Expr *> seen_;

    Address indexed(const clang::Expr *base, const clang::Expr *index, bool subtract) {
        Address a = address(base);
        if (!a.root || !a.known) return a;
        if (!base->getType()->isPointerType()) return {};
        clang::QualType elem = base->getType()->getPointeeType();
        int64_t n, delta;
        a.known = !elem->isIncompleteType() && !elem->isVariablyModifiedType() &&
                  evalConstIndex(index, ctx_.ast, n) &&
                  !__builtin_mul_overflow(n, ctx_.ast.getTypeSizeInChars(elem).getQuantity(), &delta) &&
                  !(subtract ? __builtin_sub_overflow(a.offset, delta, &a.offset)
                             : __builtin_add_overflow(a.offset, delta, &a.offset));
        return a;
    }

    Address address(const clang::Expr *expr) {
        const clang::Expr *e = expr->IgnoreParens();
        if (const auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
            Address a;
            a.root = ref->getDecl()->getCanonicalDecl();
            return a;
        }
        if (const auto *cast = llvm::dyn_cast<clang::CastExpr>(e)) {
            if (cast->getCastKind() == clang::CK_LValueToRValue && e->getType()->isPointerType()) {
                Address a = address(cast->getSubExpr());
                if (!a.known || e->HasSideEffects(ctx_.ast)) return {};
                a.loads.push_back(a.offset);
                a.offset = 0;
                return a;
            }
            if (cast->getCastKind() == clang::CK_ArrayToPointerDecay ||
                cast->getCastKind() == clang::CK_NoOp ||
                cast->getCastKind() == clang::CK_LValueToRValue ||
                (cast->getCastKind() == clang::CK_BitCast && e->getType()->isPointerType()))
                return address(cast->getSubExpr());
        }
        if (const auto *op = llvm::dyn_cast<clang::UnaryOperator>(e)) {
            if (op->getOpcode() == clang::UO_AddrOf || op->getOpcode() == clang::UO_Deref)
                return address(op->getSubExpr());
        }
        if (const auto *sub = llvm::dyn_cast<clang::ArraySubscriptExpr>(e))
            return indexed(sub->getBase(), sub->getIdx(), false);
        if (const auto *op = llvm::dyn_cast<clang::BinaryOperator>(e)) {
            if (op->isAdditiveOp() && e->getType()->isPointerType()) {
                if (op->getLHS()->getType()->isPointerType())
                    return indexed(op->getLHS(), op->getRHS(), op->getOpcode() == clang::BO_Sub);
                return indexed(op->getRHS(), op->getLHS(), false);
            }
        }
        if (const auto *member = llvm::dyn_cast<clang::MemberExpr>(e)) {
            const auto *field = llvm::dyn_cast<clang::FieldDecl>(member->getMemberDecl());
            if (!field || field->isBitField()) return {};
            Address a = address(member->getBase());
            const uint64_t bytes = ctx_.ast.getFieldOffset(field) / ctx_.ast.getCharWidth();
            a.known = a.known && !__builtin_add_overflow(a.offset, bytes, &a.offset);
            return a;
        }
        return {};
    }

public:
    explicit OverlapRule(Misra25Ctx &ctx) : ctx_(ctx) {}

    bool VisitBinaryOperator(clang::BinaryOperator *op) {
        if (op->getOpcode() != clang::BO_Assign || !op->getType()->isRecordType() ||
            !ctx_.locInSlice(op->getOperatorLoc()) || op->getType()->isIncompleteType()) return true;
        const Address dst = address(op->getLHS()), src = address(op->getRHS());
        if (dst.sharesBase(src) && dst.known && src.known &&
            dst.intersects(src, ctx_.ast.getTypeSizeInChars(op->getType()).getQuantity()) &&
            seen_.insert(op).second)
            ctx_.addM25Diag("T-M25-R19-1", op->getOperatorLoc(),
                            "Record assignment reads and writes overlapping storage.",
                            "Remove a redundant assignment or copy through a separate temporary.");
        return true;
    }

    bool VisitCallExpr(clang::CallExpr *call) {
        const auto *fn = call->getDirectCallee();
        if (!fn || !fn->getIdentifier() || call->getNumArgs() < 3 ||
            !ctx_.locInSlice(call->getBeginLoc())) return true;
        const auto name = fn->getName();
        if (name != "memcpy" && name != "__builtin_memcpy" &&
            name != "__builtin___memcpy_chk") return true;
        const Address dst = address(call->getArg(0)), src = address(call->getArg(1));
        if (!dst.sharesBase(src)) return true;
        int64_t bytes = 0;
        const bool sized = evalConstIndex(call->getArg(2), ctx_.ast, bytes) && bytes >= 0;
        const bool known = sized && dst.known && src.known;
        if ((sized && bytes == 0) || (known && !dst.intersects(src, bytes)) ||
            !seen_.insert(call).second) return true;

        std::vector<LintFix> fixes;
        const auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(call->getCallee()->IgnoreParenImpCasts());
        if (ref && name == "memcpy" && ref->getLocation().isFileID()) {
            LintFix fix;
            const auto range = clang::CharSourceRange::getTokenRange(ref->getSourceRange());
            if (ctx_.makeLintFix(range, "memmove", "suggested", "T-M25-R19-1-move", fix))
                fixes.push_back(fix);
        }
        ctx_.addM25Diag("T-M25-R19-1", call->getBeginLoc(),
                        known ? "The byte ranges passed to memcpy overlap."
                              : "Cannot establish disjoint ranges for memcpy on the same base.",
                        "Check the offsets and length. Use memmove if overlap is intended.", fixes);
        return true;
    }
};

static void checkR191(Misra25Ctx &ctx) {
    OverlapRule(ctx).TraverseDecl(ctx.ast.getTranslationUnitDecl());
}

static void checkR201(Misra25Ctx &ctx) {
    for (auto loc : ctx.ppState.lateIncludes) {
        ctx.addM25Diag("T-M25-R20-1", loc, "Include follows a program token in this file.",
                       "Group includes before declarations and definitions.");
    }
}

static void checkR202(Misra25Ctx &ctx) {
    for (auto loc : ctx.ppState.badHeaderNames) {
        ctx.addM25Diag("T-M25-R20-2", loc, "Header name contains a quote, backslash or comment opener.",
                       "Use a portable header name with single forward slashes.");
    }
}

static void checkR206(Misra25Ctx &ctx) {
    for (auto loc : ctx.ppState.argumentDirectives) {
        ctx.addM25Diag("T-M25-R20-6", loc, "Preprocessing directive inside a macro argument.",
                       "Select the argument before invoking the macro.");
    }
}

static void checkR208(Misra25Ctx &ctx) {
    for (auto loc : ctx.ppState.nonBooleanConditions) {
        ctx.addM25Diag("T-M25-R20-8", loc, "Conditional directive has a value outside 0 and 1.",
                       "Compare the expression explicitly with zero.");
    }
}

// ---------------------------------------------------------------------------
// Reserved names (CP 8.27, Q39b): Rule 20.15 on #define and #undef, Rule 5.10
// on declarations. The names are in reserved_names.h.

struct ReservedRow {
    const ReservedNames *group; // null for a C23 word
};

static const std::multimap<std::string, ReservedRow> &reservedIndex() {
    static const std::multimap<std::string, ReservedRow> index = [] {
        std::multimap<std::string, ReservedRow> out;
        const auto add = [&out](const char *words, const ReservedNames *group) {
            llvm::SmallVector<llvm::StringRef, 64> parts;
            llvm::StringRef(words).split(parts, ' ', -1, false);
            for (llvm::StringRef word : parts) out.insert({word.str(), ReservedRow{group}});
        };
        add(kC23Words, nullptr);
        for (const ReservedNames &group : kReservedNames) add(group.names, &group);
        return out;
    }();
    return index;
}

static unsigned dialectYear(const std::string &dialect) {
    if (dialect == "c89") return 1989;
    if (dialect == "c99") return 1999;
    return 2011; // C11 and C17 have the same library names
}

// What a name is used for decides which rows reserve it. A macro name, an
// underscore name and a C23 word are reserved everywhere. The library's other
// names are reserved at file scope and wherever a declaration has external
// linkage (a tag against tags, the rest against objects, functions, typedefs
// and enumerators): a local or a parameter named time takes nothing from the
// library. Those, members and labels are Other.
enum class NameUse { MacroName, Ordinary, Tag, Other };

// reservedReason says why name is reserved for this use, or returns "".
static std::string reservedReason(const std::string &name, NameUse use, unsigned year) {
    if (name.empty()) return "";
    if (name[0] == '_') return "every name that begins with an underscore is reserved";
    const auto rows = reservedIndex().equal_range(name);
    for (auto it = rows.first; it != rows.second; ++it) {
        const ReservedNames *group = it->second.group;
        if (!group) return "C23 gives this word a meaning of its own";
        if (group->since > year || (group->until != 0 && group->until <= year)) continue;
        const bool hit = use == NameUse::MacroName || group->kind == ReservedNames::MACRO ||
                         (use == NameUse::Tag && group->kind == ReservedNames::TAG) ||
                         (use == NameUse::Ordinary && group->kind == ReservedNames::ORDINARY);
        if (hit) return std::string("it belongs to <") + group->header + ">";
    }
    return "";
}

// The macros that ask a system's headers for more declarations.
// Defined once in internal/contract/features.go -> feature_macros_gen.h (CP 8.44).
static bool isFeatureTestMacro(llvm::StringRef name) {
    for (std::size_t i = 0; i < tartarus::kFeatureTestMacroPrefixCount; ++i) {
        if (name.starts_with(tartarus::kFeatureTestMacroPrefixes[i])) return true;
    }
    for (std::size_t i = 0; i < tartarus::kFeatureTestMacroCount; ++i) {
        if (name == tartarus::kFeatureTestMacros[i]) return true;
    }
    return false;
}

static void checkR2015(Misra25Ctx &ctx) {
    const unsigned year = dialectYear(ctx.dialect);
    for (const auto &directive : ctx.ppState.macroDirectives) {
        const std::string &name = directive.name;
        if (!ctx.locInSlice(directive.loc)) continue; // Clang's own refusal of `defined` has no filter
        if (isFeatureTestMacro(name)) {
            ctx.addM25Diag("T-M25-R20-15", directive.loc,
                           "Feature-test macro '" + name + "' is set in source.",
                           "Ask the capability probe, never define it: the lane's probe "
                           "(arch/<lane>/os_decls.json) records which functions the headers declare "
                           "without it, and core/t_os supplies the rest.");
            continue;
        }
        const std::string reason = name == "defined"
                                       ? "the preprocessor owns this word"
                                       : reservedReason(name, NameUse::MacroName, year);
        if (reason.empty()) continue;
        ctx.addM25Diag("T-M25-R20-15", directive.loc,
                       "#define or #undef of the reserved name '" + name + "': " + reason + ".",
                       "Leave the name alone and use one of your own: the slice's prefix first, no "
                       "leading underscore (an include guard is SLICE_H).");
    }
}

// spelledBySystemHeader: a system header's macro spells the name, such as a
// loop variable inside it. A pasted name is judged where the macro that pastes
// it is called.
static bool spelledBySystemHeader(const clang::SourceManager &sm, clang::SourceLocation loc) {
    while (loc.isMacroID() && sm.isWrittenInScratchSpace(sm.getSpellingLoc(loc))) {
        loc = sm.getImmediateMacroCallerLoc(loc);
    }
    return sm.isInSystemHeader(sm.getSpellingLoc(loc));
}

class ReservedDeclarationRule {
public:
    explicit ReservedDeclarationRule(Misra25Ctx &ctx)
        : ctx_(ctx), sm_(ctx.ast.getSourceManager()), year_(dialectYear(ctx.dialect)) {}

    // The syntax tree walk misses a label and a tag first written inside a
    // parameter list, a cast or a sizeof; the function holding one lists it.
    void run() {
        for (const auto *decl : ctx_.names) add(decl);
        for (const auto *fn : ctx_.functions) {
            for (const auto *decl : fn->decls()) add(decl);
        }
    }

private:
    void add(const clang::Decl *decl) {
        if (!seen_.insert(decl).second) return;
        const auto *named = llvm::dyn_cast<clang::NamedDecl>(decl);
        if (named && named->getIdentifier() && !named->isImplicit()) judge(named);
        if (const auto *tag = llvm::dyn_cast<clang::TagDecl>(decl)) {
            for (const auto *member : tag->decls()) add(member);
        }
    }

    void judge(const clang::NamedDecl *decl) {
        const auto loc = decl->getLocation();
        if (!ctx_.locInSlice(loc) || spelledBySystemHeader(sm_, loc)) return;
        const bool libraryScope = !llvm::isa<clang::ParmVarDecl>(decl) &&
                                  (decl->getDeclContext()->getRedeclContext()->isFileContext() ||
                                   decl->hasExternalFormalLinkage());
        NameUse use = libraryScope ? NameUse::Ordinary : NameUse::Other;
        const char *what = "Object";
        if (llvm::isa<clang::FunctionDecl>(decl)) {
            what = "Function";
        } else if (llvm::isa<clang::ParmVarDecl>(decl)) {
            what = "Parameter";
        } else if (llvm::isa<clang::TypedefNameDecl>(decl)) {
            what = "Type name";
        } else if (llvm::isa<clang::EnumConstantDecl>(decl)) {
            what = "Enumerator";
        } else if (llvm::isa<clang::TagDecl>(decl)) {
            what = "Tag";
            if (libraryScope) use = NameUse::Tag;
        } else if (llvm::isa<clang::FieldDecl, clang::IndirectFieldDecl>(decl)) {
            what = "Member";
            use = NameUse::Other;
        } else if (llvm::isa<clang::LabelDecl>(decl)) {
            what = "Label";
            use = NameUse::Other;
        }
        const std::string name = decl->getNameAsString();
        const std::string reason = reservedReason(name, use, year_);
        if (reason.empty()) return;
        ctx_.addM25Diag("T-M25-R5-10", loc,
                        std::string(what) + " '" + name + "' declares a reserved name: " + reason + ".",
                        "To use the library's own, include its header and declare nothing; otherwise "
                        "pick a name with the slice's prefix and no leading underscore.");
    }

    Misra25Ctx &ctx_;
    const clang::SourceManager &sm_;
    unsigned year_;
    std::set<const clang::Decl *> seen_;
};

// Rule 5.1 runs at TU finalization. Retain values only: each AST and its
// source manager go away before the next translation unit is parsed.
static void checkR51(Misra25Ctx &ctx) {
    auto &index = ctx.crossTU.externalNames;
    auto &sm = ctx.ast.getSourceManager();
    const auto limit = ctx.cfg.ext_ident_limit;
    const auto count = std::to_string(limit);
    for (const auto *decl : ctx.names) {
        if (!llvm::isa<clang::FunctionDecl, clang::VarDecl>(decl) ||
            !decl->hasExternalFormalLinkage()) continue;
        const auto loc = sm.getExpansionLoc(decl->getLocation());
        if (loc.isInvalid()) continue;
        const auto path = sm.getFilename(loc).str();
        const auto file = makeRelativeFile(path, ctx.cfg);
        if (!isPathInSlice(path, ctx.cfg) && !ctx.cfg.ext_ident_headers.count(file)) continue;
        const auto word = decl->getNameAsString();
        if (!index.reported.insert(word).second) continue; // same entity redeclared

        // Clang gives us UTF-8, including for universal character names.
        size_t end = 0;
        unsigned chars = 0;
        for (; end < word.size(); ++end) {
            if ((word[end] & 0xc0) != 0x80 && ++chars > limit) break;
        }
        auto entry = index.first.emplace(word.substr(0, end), IdentifierSite{word,
            {file, sm.getExpansionLineNumber(loc), sm.getExpansionColumnNumber(loc)}});
        if (entry.second && end == word.size()) continue;

        LintDiagnostic d;
        d.rule_id = "T-M25-R5-1";
        d.severity = "error";
        d.file = file;
        d.line = sm.getExpansionLineNumber(loc);
        d.column = sm.getExpansionColumnNumber(loc);
        if (end < word.size()) {
            d.message = "External identifier '" + word + "' exceeds " + count + " characters.";
        }
        if (!entry.second) {
            const auto &first = entry.first->second;
            if (!d.message.empty()) d.message += " ";
            d.message += "'" + word + "' and '" + first.spelling +
                         "' share the first " + count + " characters.";
            d.related.push_back(first);
        }
        d.hint = "Keep the slice prefix and shorten the suffix to make the name unique within " +
                 count + " characters.";
        ctx.diags.push_back(std::move(d));
    }
}

static void checkR510(Misra25Ctx &ctx) { ReservedDeclarationRule(ctx).run(); }

// Rule 2.6: a label no goto and no address-of-label names. The parser marks a
// label when it reads such a use; the function that holds a label lists it.
static void checkR26(Misra25Ctx &ctx) {
    const auto &sm = ctx.ast.getSourceManager();
    for (const auto *fn : ctx.functions) {
        for (const auto *decl : fn->decls()) {
            const auto *label = llvm::dyn_cast<clang::LabelDecl>(decl);
            if (!label || label->isUsed(false) || label->isReferenced()) continue;
            if (spelledBySystemHeader(sm, label->getLocation())) continue;
            ctx.addM25Diag("T-M25-R2-6", label->getLocation(),
                           "No goto names label '" + label->getNameAsString() + "'.",
                           "Delete the label, or restore the goto that should reach it.");
        }
    }
}

// Rule 2.8: an object is unused when the program still compiles without its
// definition and declarations. So any mention counts as a use (a write, sizeof,
// a cast to void), but not one inside the object's own initializer.
class UnusedObjectRule {
public:
    explicit UnusedObjectRule(Misra25Ctx &ctx)
        : ctx_(ctx), sm_(ctx.ast.getSourceManager()), index_(ctx.crossTU.objects),
          header_(publicHeader(ctx.cfg)) {}

    void run() {
        const auto main = sm_.getFileEntryRefForID(sm_.getMainFileID());
        const bool inTest = main && isTestFile(main->getName().str(), ctx_.cfg);
        for (const auto *decl : ctx_.names) {
            const auto *var = llvm::dyn_cast<clang::VarDecl>(decl);
            if (var && !llvm::isa<clang::ParmVarDecl>(var)) record(var, inTest);
        }
    }

private:
    static std::string publicHeader(const LintConfig &cfg) {
        if (cfg.header_file.empty()) return "";
        llvm::SmallString<256> path(cfg.header_file);
        if (llvm::sys::path::is_relative(path)) {
            path = cfg.slice_dir;
            llvm::sys::path::append(path, cfg.header_file);
        }
        return makeRelativeFile(path.str().str(), cfg);
    }

    struct Mentions : clang::RecursiveASTVisitor<Mentions> {
        const clang::VarDecl *target = nullptr;
        unsigned count = 0;
        bool VisitDeclRefExpr(clang::DeclRefExpr *ref) {
            count += ref->getDecl()->getCanonicalDecl() == target;
            return true;
        }
    };

    bool used(const clang::VarDecl *var) const {
        if (!var->isReferenced() && !var->isUsed(false)) return false;
        const clang::VarDecl *holder = nullptr;
        const clang::Expr *init = var->getAnyInitializer(holder);
        if (!init) return true;
        // Every mention inside the initializer goes away with the definition.
        Mentions own;
        own.target = var->getCanonicalDecl();
        own.TraverseStmt(const_cast<clang::Expr *>(init));
        if (own.count == 0) return true;
        Mentions all;
        all.target = own.target;
        all.TraverseDecl(ctx_.ast.getTranslationUnitDecl());
        return all.count > own.count;
    }

    void record(const clang::VarDecl *var, bool inTest) {
        const auto loc = sm_.getExpansionLoc(var->getLocation());
        if (loc.isInvalid()) return;
        const auto file = makeRelativeFile(sm_.getFilename(loc).str(), ctx_.cfg);
        const bool inSlice = ctx_.locInSlice(loc);
        // Only a file-scope object is interface, not a local in a header function.
        const bool published = inSlice && !header_.empty() && file == header_ && var->isFileVarDecl();
        const bool external = var->hasExternalFormalLinkage();
        const auto name = var->getNameAsString();
        const ExportedFuncLoc site{file, sm_.getExpansionLineNumber(loc),
                                   sm_.getExpansionColumnNumber(loc)};
        const auto place = file + ":" + std::to_string(site.line) + ":" +
                           std::to_string(site.column) + ":" + name;
        const auto &key = external ? name : place;
        if (external && published) index_.published.insert(name);
        // A test that includes a source file sees its static objects. That is
        // no use: the program itself still has none.
        const bool borrowed = inTest && !external && ctx_.locInSlice(loc, true) &&
                              llvm::sys::path::extension(file) == ".c";
        if (!borrowed && used(var)) index_.used.insert(key);
        // One report per object: `static int n; static int n;` defines it once.
        for (const auto *prior = var->getPreviousDecl(); prior; prior = prior->getPreviousDecl()) {
            if (prior->isThisDeclarationADefinition() != clang::VarDecl::DeclarationOnly) return;
        }
        if (var->isThisDeclarationADefinition() == clang::VarDecl::DeclarationOnly || !inSlice ||
            (published && !external) || spelledBySystemHeader(sm_, var->getLocation())) {
            return;
        }
        index_.definitions.emplace(place, ObjectDefinition{key, name, site});
    }

    Misra25Ctx &ctx_;
    const clang::SourceManager &sm_;
    ObjectIndex &index_;
    std::string header_;
};

static void checkR28(Misra25Ctx &ctx) { UnusedObjectRule(ctx).run(); }

void reportUnusedObjects(const ObjectIndex &objects, std::vector<LintDiagnostic> &diags) {
    for (const auto &entry : objects.definitions) {
        const auto &object = entry.second;
        if (objects.used.count(object.useKey)) continue;
        if (object.useKey == object.name && objects.published.count(object.name)) continue;
        LintDiagnostic d;
        d.rule_id = "T-M25-R2-8";
        d.severity = "error";
        d.file = object.location.file;
        d.line = object.location.line;
        d.column = object.location.column;
        d.message = "Nothing uses object '" + object.name + "'.";
        d.hint = "Delete the definition and its declarations, or use the object. An object meant "
                 "for other slices is declared in the public header.";
        diags.push_back(std::move(d));
    }
}

// Rule 4.1. Work within one literal at a time. An escaped backslash
// consumes both bytes, so the following x or digit is ordinary text.
static void checkR41(Misra25Ctx &ctx) {
    const auto &sm = ctx.ast.getSourceManager();
    std::set<unsigned> seen;
    for (const auto &literal : ctx.ppState.escapedLiterals) {
        auto loc = sm.getSpellingLoc(literal.loc);
        if (sm.isWrittenInScratchSpace(loc)) loc = sm.getExpansionLoc(literal.loc);
        if (!ctx.locInSlice(loc) || !seen.insert(loc.getRawEncoding()).second) continue;
        const auto &s = literal.spelling;
        const auto open = s.find_first_of("\"'");
        if (open == std::string::npos || open + 1 >= s.size() || s.back() != s[open]) continue;
        const auto end = s.size() - 1;
        std::string split;
        size_t from = 0;
        for (size_t i = open + 1; i < end;) {
            if (s[i++] != '\\' || i == end) continue;
            const bool hex = s[i] == 'x';
            if (hex) ++i;
            const size_t start = i;
            if (hex) {
                while (i < end && llvm::isHexDigit(s[i])) ++i;
            } else {
                while (i < end && i - start < 3 && s[i] >= '0' && s[i] <= '7') ++i;
            }
            if (i == start) {
                if (!hex) ++i;
                continue;
            }
            // An escape too large for the literal element can
            // swallow the intended next digit. Keep leading zeroes.
            size_t boundary = i;
            if (hex) {
                clang::QualType element = ctx.ast.CharTy;
                if (s[0] == 'L') element = ctx.ast.WCharTy;
                if (s[0] == 'u' && open == 1) element = ctx.ast.Char16Ty;
                if (s[0] == 'U') element = ctx.ast.Char32Ty;
                const size_t digits = ctx.ast.getTypeSize(element) / 4;
                size_t first = start;
                while (first < i && s[first] == '0') ++first;
                if (digits && i - first > digits) boundary = first + digits;
            }
            if (boundary == end || s[boundary] == '\\') continue;
            split.append(s, from, boundary - from);
            split += "\" " + s.substr(0, open) + "\"";
            from = boundary;
        }
        if (!from) continue;
        std::vector<LintFix> fixes;
        // Adjacent character constants cannot be concatenated. Never
        // replace a macro invocation with a fragment of its expansion.
        if (s[open] == '"' && literal.loc.isFileID()) {
            LintFix fix;
            auto range = clang::CharSourceRange::getTokenRange(loc, loc);
            if (ctx.makeLintFix(range, split + s.substr(from), "suggested", "T-M25-R4-1", fix))
                fixes.push_back(fix);
        }
        ctx.addM25Diag("T-M25-R4-1", loc, "Text runs into a numeric escape.",
                       "Check the intended digits. Split the string or encode the next character "
                       "as another escape.", fixes);
    }
}

// An anonymous struct injects its members into the enclosing record.
// A named member, even of an untagged struct type, ends that chain.
static void checkR63(Misra25Ctx &ctx) {
    for (const clang::FieldDecl *field : ctx.bitFields) {
        const clang::RecordDecl *record = field->getParent();
        while (record && record->isStruct() && record->isAnonymousStructOrUnion()) {
            record = llvm::dyn_cast<clang::RecordDecl>(record->getDeclContext());
        }
        if (record && record->isUnion() && ctx.locInSlice(field->getLocation())) {
            ctx.addM25Diag("T-M25-R6-3", field->getLocation(),
                           "A union member is a bit-field.",
                           "Use a whole unsigned field with masks or move the bit-field to a struct.");
        }
    }
}

// Rule 13.2 (CP 8.32): the result of an expression must not depend on the
// order its operands run in. The walk collects what every operand reads and
// writes, then compares the operands C leaves unordered: the sides of a binary
// operator, the arguments of one call, and so on.
//
// Two writes to one lvalue in plain sight (i = i++) are gcc's -Wsequence-point,
// an error in every compile gate. This rule adds what no compiler reports: what
// a called function reads and writes, and a second volatile access.
class EvaluationOrderRule {
public:
    explicit EvaluationOrderRule(Misra25Ctx &ctx) : ctx_(ctx) {}

    void run() {
        reporting_ = true;
        for (const auto *fn : ctx_.functions) {
            if (!fn->isThisDeclarationADefinition() || !fn->getBody()) continue;
            if (!ctx_.locInSlice(fn->getLocation())) continue;
            walk(fn->getBody(), kCallDepth);
        }
    }

private:
    // Calls followed below the expression under test, within this source file.
    static constexpr unsigned kCallDepth = 4;

    // One step from an object to the part an access touches.
    struct Step {
        enum Kind { Field, Element, Target } kind; // Target: what a pointer points to
        enum Index { Constant, Symbol, Unknown } index = Unknown;
        const clang::FieldDecl *field = nullptr;
        int64_t value = 0; // a constant index, or the hash of an index expression

        bool operator==(const Step &o) const {
            return kind == o.kind && index == o.index && field == o.field && value == o.value;
        }
    };
    struct Place {
        const clang::VarDecl *root = nullptr; // null: not a named object
        std::vector<Step> steps;

        bool operator==(const Place &o) const { return root == o.root && steps == o.steps; }
    };
    struct Access {
        Place place;
        bool write = false;
        bool isVolatile = false;
        // The operator that uses the operand's value waits for this access: it
        // is inside a call, or left of a sequence point.
        bool settled = false;
        // The compilers see it: not made by a called function.
        bool direct = true;
        const clang::Expr *site = nullptr;

        bool sameEffect(const Access &o) const {
            return place == o.place && write == o.write && isVolatile == o.isVolatile &&
                   settled == o.settled && direct == o.direct;
        }
    };
    using Accesses = std::vector<Access>;

    static Step element(int64_t value) {
        Step s{Step::Element};
        s.index = Step::Constant;
        s.value = value;
        return s;
    }
    static Step target() { return Step{Step::Target}; }

    static void add(Accesses &to, const Access &access) {
        if (!access.place.root && !access.isVolatile) return;
        for (const auto &known : to) {
            if (known.sameEffect(access)) return;
        }
        to.push_back(access);
    }
    static void addAll(Accesses &to, const Accesses &from, bool settled = false) {
        for (Access access : from) {
            access.settled |= settled;
            add(to, access);
        }
    }

    Step indexStep(const clang::Expr *index) {
        Step s{Step::Element};
        int64_t value = 0;
        if (evalConstIndex(index, ctx_.ast, value)) {
            s.index = Step::Constant;
            s.value = value;
        } else if (!index->HasSideEffects(ctx_.ast)) {
            llvm::FoldingSetNodeID id;
            index->IgnoreParenImpCasts()->Profile(id, ctx_.ast, true);
            s.index = Step::Symbol;
            s.value = id.ComputeHash();
        }
        return s;
    }

    // move: the place a pointer refers to after the index is added to it. Only
    // an array element moves; a pointer to a lone object stays on that object.
    static Place move(Place place, const Step &by) {
        if (place.steps.empty() || place.steps.back().kind != Step::Element) return place;
        Step &at = place.steps.back();
        const bool fromStart = at.index == Step::Constant && at.value == 0;
        if (fromStart) {
            at = by;
        } else if (at.index == Step::Constant && by.index == Step::Constant) {
            at.value += by.value;
        } else if (!(by.index == Step::Constant && by.value == 0)) {
            at.index = Step::Unknown;
            at.value = 0;
        }
        return place;
    }
    static Place blurred(Place place) {
        Step unknown{Step::Element};
        return move(std::move(place), unknown);
    }

    // placeOf: the object an lvalue names.
    Place placeOf(const clang::Expr *expr) {
        const clang::Expr *e = expr->IgnoreParens();
        if (const auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(e)) {
            Place place;
            if (const auto *var = llvm::dyn_cast<clang::VarDecl>(ref->getDecl())) {
                place.root = var->getCanonicalDecl();
                // Each declaration of a function has its own parameters.
                if (llvm::isa<clang::ParmVarDecl>(var)) place.root = var;
            }
            return place;
        }
        if (const auto *member = llvm::dyn_cast<clang::MemberExpr>(e)) {
            Place place = member->isArrow() ? targetOf(member->getBase()) : placeOf(member->getBase());
            const auto *field = llvm::dyn_cast<clang::FieldDecl>(member->getMemberDecl());
            if (!place.root || !field) return Place();
            Step s{Step::Field};
            s.field = field;
            place.steps.push_back(s);
            return place;
        }
        if (const auto *sub = llvm::dyn_cast<clang::ArraySubscriptExpr>(e)) {
            return move(targetOf(sub->getBase()), indexStep(sub->getIdx()));
        }
        if (const auto *op = llvm::dyn_cast<clang::UnaryOperator>(e)) {
            if (op->getOpcode() == clang::UO_Deref) return targetOf(op->getSubExpr());
            if (op->getOpcode() == clang::UO_Extension) return placeOf(op->getSubExpr());
        }
        return Place();
    }

    // targetOf: the object a pointer value refers to.
    Place targetOf(const clang::Expr *expr) {
        const clang::Expr *e = expr->IgnoreParens();
        if (const auto *cast = llvm::dyn_cast<clang::CastExpr>(e)) {
            const clang::Expr *sub = cast->getSubExpr();
            if (cast->getCastKind() == clang::CK_ArrayToPointerDecay ||
                cast->getCastKind() == clang::CK_LValueToRValue) {
                Place place = placeOf(sub);
                if (!place.root) return place;
                if (cast->getCastKind() == clang::CK_LValueToRValue) place.steps.push_back(target());
                place.steps.push_back(element(0));
                return place;
            }
            if (!sub->getType()->isPointerType() || !cast->getType()->isPointerType()) return Place();
            Place place = targetOf(sub);
            // A new element type changes what the index counts.
            const auto from = sub->getType()->getPointeeType().getUnqualifiedType();
            const auto to = cast->getType()->getPointeeType().getUnqualifiedType();
            if (!to->isVoidType() && !ctx_.ast.typesAreCompatible(from, to)) {
                return blurred(std::move(place));
            }
            return place;
        }
        if (const auto *op = llvm::dyn_cast<clang::UnaryOperator>(e)) {
            if (op->getOpcode() == clang::UO_AddrOf) return placeOf(op->getSubExpr());
            if (op->getOpcode() == clang::UO_Extension) return targetOf(op->getSubExpr());
            if (op->isIncrementDecrementOp()) {
                Place place = placeOf(op->getSubExpr());
                if (!place.root) return place;
                place.steps.push_back(target());
                place.steps.push_back(Step{Step::Element});
                return place;
            }
        }
        if (const auto *op = llvm::dyn_cast<clang::BinaryOperator>(e)) {
            if (op->isAdditiveOp()) {
                const bool left = op->getLHS()->getType()->isPointerType();
                const clang::Expr *index = left ? op->getRHS() : op->getLHS();
                Step by = indexStep(index);
                if (op->getOpcode() == clang::BO_Sub) {
                    if (by.index == Step::Constant) by.value = -by.value;
                    else by.index = Step::Unknown;
                }
                return move(targetOf(left ? op->getLHS() : op->getRHS()), by);
            }
        }
        return Place();
    }

    // overlap: both places can hold the same bytes. Two different index
    // expressions (a[i], a[j]) are taken as two elements; an index known only
    // inside a called function is not.
    static bool overlap(const Place &a, const Place &b) {
        if (!a.root || a.root != b.root) return false;
        const size_t shared = std::min(a.steps.size(), b.steps.size());
        for (size_t i = 0; i < shared; ++i) {
            const Step &x = a.steps[i];
            const Step &y = b.steps[i];
            if (x.kind != y.kind) return false;
            if (x.kind == Step::Field && x.field->getCanonicalDecl() != y.field->getCanonicalDecl()) {
                return x.field->getParent()->isUnion() &&
                       x.field->getParent()->getCanonicalDecl() ==
                           y.field->getParent()->getCanonicalDecl();
            }
            if (x.kind == Step::Element && x.index != Step::Unknown && y.index != Step::Unknown &&
                (x.index != y.index || x.value != y.value)) {
                return false;
            }
        }
        // The longer one is a part of the other, unless it leaves the object
        // through a pointer.
        const auto &longer = a.steps.size() > shared ? a.steps : b.steps;
        return std::none_of(longer.begin() + static_cast<std::ptrdiff_t>(shared), longer.end(),
                            [](const Step &s) { return s.kind == Step::Target; });
    }

    // sameLvalue: gcc matches two lvalues by their shape (a[0] is not *a).
    bool sameLvalue(const Access &a, const Access &b) const {
        llvm::FoldingSetNodeID left, right;
        a.site->IgnoreParens()->Profile(left, ctx_.ast, true);
        b.site->IgnoreParens()->Profile(right, ctx_.ast, true);
        return left == right;
    }

    bool conflict(const Access &a, const Access &b) const {
        // Two reads of different volatile objects are left out (STATE.md, CP
        // 8.32). An address that names no object may be either one.
        if (a.isVolatile && b.isVolatile &&
            (a.write || b.write || !a.place.root || !b.place.root)) {
            return true;
        }
        if (!a.write && !b.write) return a.isVolatile && b.isVolatile && overlap(a.place, b.place);
        // The plain case belongs to -Wsequence-point. gcc misses some once a
        // comma or a call stands between, (n++, 1) + n, so those stay here.
        if (a.direct && b.direct && !a.settled && !b.settled && sameLvalue(a, b)) return false;
        return overlap(a.place, b.place);
    }

    static std::string nameOf(const Place &place) {
        if (!place.root) return "an object reached through an address";
        std::string name = place.root->getNameAsString();
        bool pointer = false;
        for (size_t i = 0; i < place.steps.size(); ++i) {
            const Step &s = place.steps[i];
            if (s.kind == Step::Target) {
                pointer = true;
            } else if (s.kind == Step::Field) {
                if (!s.field->getIdentifier()) continue;
                name += (pointer ? "->" : ".") + s.field->getNameAsString();
                pointer = false;
            } else if (!(pointer && i + 1 < place.steps.size() &&
                         place.steps[i + 1].kind == Step::Field)) {
                const bool whole = pointer && s.index == Step::Constant && s.value == 0;
                name = whole ? "*" + name : name + "[]";
                pointer = false;
            }
        }
        return "'" + name + "'";
    }

    static std::string describe(const Access &access) {
        std::string who = "one operand";
        if (!access.direct) {
            who = "a called function";
            if (const auto *call = llvm::dyn_cast_or_null<clang::CallExpr>(access.site)) {
                if (const auto *callee = call->getDirectCallee()) {
                    who = callee->getNameAsString() + "()";
                }
            }
        }
        return who + (access.write ? " writes " : " reads ") + nameOf(access.place);
    }

    void report(const Access &first, const Access &second) {
        const auto &sm = ctx_.ast.getSourceManager();
        const auto loc = second.site->getBeginLoc();
        const auto firstLoc = sm.getExpansionLoc(first.site->getBeginLoc());
        // A C library macro is not the slice's code.
        if (spelledOutside(ctx_, loc) && spelledOutside(ctx_, first.site->getBeginLoc()) &&
            sm.getExpansionLoc(loc) == firstLoc) {
            return;
        }
        const bool isVolatile = first.isVolatile && second.isVolatile;
        const auto before = ctx_.diags.size();
        ctx_.addM25Diag(
            "T-M25-R13-2", loc,
            std::string(isVolatile ? "Two volatile accesses have no fixed order: "
                                   : "The result depends on which operand runs first: ") +
                describe(first) + " and " + describe(second) + ".",
            "Do one step per statement: store the first value in a local variable, then use that "
            "local in the next expression.");
        if (ctx_.diags.size() == before) return;
        const auto pl = sm.getPresumedLoc(firstLoc);
        if (pl.isInvalid()) return;
        ctx_.diags.back().related.push_back(
            IdentifierSite{describe(first),
                           {makeRelativeFile(pl.getFilename(), ctx_.cfg), pl.getLine(), pl.getColumn()}});
    }

    // One finding per pair of operands is enough to make the split happen.
    void compare(const Accesses &left, const Accesses &right) {
        if (!reporting_) return;
        for (const auto &a : left) {
            for (const auto &b : right) {
                if (!conflict(a, b)) continue;
                report(a, b);
                return;
            }
        }
    }
    // A store waits for the value it stores, not for a side effect beside it.
    void compareStore(const Accesses &operand, const Access &store) {
        if (!reporting_) return;
        for (const auto &a : operand) {
            if (!a.write || a.settled || !conflict(a, store)) continue;
            report(a, store);
            return;
        }
    }

    Access access(const clang::Expr *lvalue, bool write) {
        Access a;
        a.place = placeOf(lvalue);
        a.write = write;
        a.isVolatile = lvalue->getType().isVolatileQualified();
        a.site = lvalue;
        return a;
    }

    Accesses unordered(const std::vector<const clang::Expr *> &operands, unsigned depth) {
        Accesses all;
        std::vector<Accesses> each;
        for (const auto *operand : operands) {
            // A long table of constants leaves nothing to compare.
            auto found = walk(operand, depth);
            if (!found.empty()) each.push_back(std::move(found));
        }
        for (size_t right = 0; right < each.size(); ++right) {
            for (size_t left = 0; left < right; ++left) compare(each[left], each[right]);
            addAll(all, each[right]);
        }
        return all;
    }

    // A parameter the function points elsewhere no longer tells what the
    // caller passed; one that only steps along does, at an unknown index.
    void noteParameterWrite(const clang::Expr *lvalue, bool steps) {
        const auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(lvalue->IgnoreParens());
        const auto *parm = ref ? llvm::dyn_cast<clang::ParmVarDecl>(ref->getDecl()) : nullptr;
        if (parm) (steps ? stepped_ : redirected_).insert(parm);
    }

    Accesses walk(const clang::Stmt *stmt, unsigned depth) {
        Accesses out;
        if (!stmt) return out;
        const auto *e = llvm::dyn_cast<clang::Expr>(stmt);
        if (!e) {
            for (const auto *child : stmt->children()) addAll(out, walk(child, depth), true);
            return out;
        }
        if (llvm::isa<clang::UnaryExprOrTypeTraitExpr, clang::OffsetOfExpr>(e)) return out;
        if (const auto *generic = llvm::dyn_cast<clang::GenericSelectionExpr>(e)) {
            return walk(generic->getResultExpr(), depth);
        }
        if (const auto *choose = llvm::dyn_cast<clang::ChooseExpr>(e)) {
            return walk(choose->getChosenSubExpr(), depth);
        }
        if (const auto *block = llvm::dyn_cast<clang::StmtExpr>(e)) {
            return walk(block->getSubStmt(), depth);
        }
        if (llvm::isa<clang::OpaqueValueExpr>(e)) return out; // x ?: y evaluates x once, below.
        if (const auto *pick = llvm::dyn_cast<clang::BinaryConditionalOperator>(e)) {
            addAll(out, walk(pick->getCommon(), depth), true);
            addAll(out, walk(pick->getFalseExpr(), depth));
            return out;
        }
        if (const auto *pick = llvm::dyn_cast<clang::ConditionalOperator>(e)) {
            addAll(out, walk(pick->getCond(), depth), true);
            addAll(out, walk(pick->getTrueExpr(), depth));
            addAll(out, walk(pick->getFalseExpr(), depth));
            return out;
        }
        if (const auto *list = llvm::dyn_cast<clang::InitListExpr>(e)) {
            return unordered({list->inits().begin(), list->inits().end()}, depth);
        }
        if (const auto *sub = llvm::dyn_cast<clang::ArraySubscriptExpr>(e)) {
            return unordered({sub->getLHS(), sub->getRHS()}, depth);
        }
        if (const auto *va = llvm::dyn_cast<clang::VAArgExpr>(e)) {
            const auto *list = va->getSubExpr();
            out = walk(list, depth);
            Access a = access(list, true);
            if (!a.place.root) a.place = targetOf(list);
            a.direct = false; // no compiler reports two va_arg on one list
            a.site = va;
            add(out, a);
            return out;
        }
        if (const auto *op = llvm::dyn_cast<clang::BinaryOperator>(e)) {
            if (op->isLogicalOp() || op->isCommaOp()) {
                addAll(out, walk(op->getLHS(), depth), true);
                addAll(out, walk(op->getRHS(), depth));
                return out;
            }
            if (!op->isAssignmentOp()) return unordered({op->getLHS(), op->getRHS()}, depth);
            Accesses left = walk(op->getLHS(), depth);
            const Accesses right = walk(op->getRHS(), depth);
            if (op->isCompoundAssignmentOp()) add(left, access(op->getLHS(), false));
            compare(left, right);
            const Access store = access(op->getLHS(), true);
            compareStore(left, store);
            compareStore(right, store);
            noteParameterWrite(op->getLHS(), op->isCompoundAssignmentOp());
            addAll(out, left);
            addAll(out, right);
            add(out, store);
            return out;
        }
        if (const auto *op = llvm::dyn_cast<clang::UnaryOperator>(e)) {
            out = walk(op->getSubExpr(), depth);
            if (op->isIncrementDecrementOp()) {
                const Access store = access(op->getSubExpr(), true);
                compareStore(out, store);
                noteParameterWrite(op->getSubExpr(), true);
                add(out, access(op->getSubExpr(), false));
                add(out, store);
            }
            return out;
        }
        if (const auto *cast = llvm::dyn_cast<clang::CastExpr>(e)) {
            out = walk(cast->getSubExpr(), depth);
            if (cast->getCastKind() == clang::CK_LValueToRValue) {
                add(out, access(cast->getSubExpr(), false));
            }
            return out;
        }
        if (const auto *call = llvm::dyn_cast<clang::CallExpr>(e)) return walkCall(call, depth);
        for (const auto *child : e->children()) addAll(out, walk(child, depth));
        return out;
    }

    Accesses walkCall(const clang::CallExpr *call, unsigned depth) {
        Accesses out;
        if (call->isUnevaluatedBuiltinCall(ctx_.ast)) return out;
        std::vector<const clang::Expr *> operands{call->getCallee()};
        operands.insert(operands.end(), call->arg_begin(), call->arg_end());
        addAll(out, unordered(operands, depth), true);

        // The body starts after every argument, so it is compared with the
        // operands beside the call, never with the call's own arguments.
        const clang::FunctionDecl *callee = call->getDirectCallee();
        if (callee && callee->isNoReturn()) return out;
        const clang::FunctionDecl *def = nullptr;
        if (depth > 0 && callee && callee->hasBody(def)) {
            for (Access a : visibleEffects(def, depth)) {
                if (const auto *parm = llvm::dyn_cast_or_null<clang::ParmVarDecl>(a.place.root)) {
                    a.place = mapped(a.place, call, parm->getFunctionScopeIndex());
                }
                addCalled(out, a, call);
            }
            return out;
        }
        // No body to read here: the parameter types tell what it may touch.
        const auto *proto = calledType(call);
        for (unsigned i = 0; proto && i < proto->getNumParams() && i < call->getNumArgs(); ++i) {
            const auto type = proto->getParamType(i);
            if (!type->isPointerType() || type->isFunctionPointerType()) continue;
            Access a;
            a.place = targetOf(call->getArg(i));
            // &slot[i] hands over one element, an array or a pointer them all.
            const auto *arg = llvm::dyn_cast<clang::UnaryOperator>(call->getArg(i)->IgnoreParenCasts());
            if (!arg || arg->getOpcode() != clang::UO_AddrOf) a.place = blurred(std::move(a.place));
            a.write = !type->getPointeeType().isConstQualified();
            a.isVolatile = type->getPointeeType().isVolatileQualified();
            addCalled(out, a, call);
        }
        return out;
    }

    static const clang::FunctionProtoType *calledType(const clang::CallExpr *call) {
        auto type = call->getCallee()->getType();
        if (const auto *pointer = type->getAs<clang::PointerType>()) type = pointer->getPointeeType();
        return type->getAs<clang::FunctionProtoType>();
    }

    static void addCalled(Accesses &out, Access a, const clang::CallExpr *call) {
        a.direct = false;
        a.settled = true;
        a.site = call;
        add(out, a);
    }

    // mapped: a callee's place under one of its parameters, as the caller
    // names it.
    Place mapped(const Place &place, const clang::CallExpr *call, unsigned parameter) {
        if (parameter >= call->getNumArgs()) return Place();
        const clang::Expr *arg = call->getArg(parameter);
        Place base;
        size_t next = 0;
        if (place.steps.front().kind == Step::Target) {
            base = targetOf(arg);
            next = 1;
            if (base.root && next < place.steps.size() && place.steps[next].kind == Step::Element) {
                base = move(std::move(base), place.steps[next]);
                ++next;
            }
        } else {
            // A struct passed by value: only what its pointers reach is shared.
            const auto *load = llvm::dyn_cast<clang::ImplicitCastExpr>(arg->IgnoreParens());
            if (load && load->getCastKind() == clang::CK_LValueToRValue) {
                base = placeOf(load->getSubExpr());
            }
        }
        if (!base.root) return Place();
        base.steps.insert(base.steps.end(),
                          place.steps.begin() + static_cast<std::ptrdiff_t>(next), place.steps.end());
        return base;
    }

    // visibleEffects: what a call of fn reads and writes outside its own
    // locals. depth counts this function and the calls still to follow.
    const Accesses &visibleEffects(const clang::FunctionDecl *fn, unsigned depth) {
        const auto key = std::make_pair(fn, depth);
        const auto known = effects_.find(key);
        if (known != effects_.end()) return known->second;
        const bool outer = reporting_;
        reporting_ = false;
        const Accesses inside = walk(fn->getBody(), depth - 1);
        reporting_ = outer;
        Accesses visible;
        for (Access a : inside) {
            const auto *parm = llvm::dyn_cast_or_null<clang::ParmVarDecl>(a.place.root);
            const bool pointed = std::any_of(a.place.steps.begin(), a.place.steps.end(),
                                             [](const Step &s) { return s.kind == Step::Target; });
            if (a.place.root && !a.place.root->hasGlobalStorage() && !pointed) continue;
            for (auto &s : a.place.steps) {
                if (s.kind == Step::Element && s.index == Step::Symbol) {
                    s.index = Step::Unknown;
                    s.value = 0;
                }
            }
            if (a.place.root && !a.place.root->hasGlobalStorage() && (!parm || redirected_.count(parm))) {
                a.place = Place();
            }
            if (parm && stepped_.count(parm) && a.place.steps.size() > 1 &&
                a.place.steps[1].kind == Step::Element) {
                a.place.steps[1] = Step{Step::Element};
            }
            a.settled = true;
            a.direct = false;
            a.site = nullptr;
            add(visible, a);
        }
        return effects_.emplace(key, std::move(visible)).first->second;
    }

    Misra25Ctx &ctx_;
    bool reporting_ = false;
    std::set<const clang::ParmVarDecl *> stepped_, redirected_;
    std::map<std::pair<const clang::FunctionDecl *, unsigned>, Accesses> effects_;
};

static void checkR132(Misra25Ctx &ctx) { EvaluationOrderRule(ctx).run(); }

// Rule 12.5: a parameter declared as an array is a pointer, so sizeof it
// measures the pointer. The declared type is read from the parameter before
// the compiler adjusts it, through typedefs. Parentheses and casts around the
// parameter change nothing; an element, a local array, or a pointer to an
// array is measured as written.
static void checkR125(Misra25Ctx &ctx) {
    // The walk meets an initializer list's expressions twice.
    std::set<const clang::UnaryExprOrTypeTraitExpr *> seen;
    for (const clang::UnaryExprOrTypeTraitExpr *e : ctx.sizeofExprs) {
        const auto *ref =
            llvm::dyn_cast<clang::DeclRefExpr>(e->getArgumentExpr()->IgnoreParenCasts());
        const auto *param = ref ? llvm::dyn_cast<clang::ParmVarDecl>(ref->getDecl()) : nullptr;
        if (!param || !param->getOriginalType()->isArrayType()) continue;
        if (!ctx.locInSlice(e->getBeginLoc()) || !seen.insert(e).second) continue;
        ctx.addM25Diag("T-M25-R12-5", e->getBeginLoc(),
                       "sizeof measures a pointer here, not an array: parameter '" +
                           param->getNameAsString() + "' is declared as '" +
                           param->getOriginalType().getAsString() +
                           "', and an array parameter is a pointer.",
                       "Pass the length with the pointer (a t_u32 count or a t_bytes_t) and use it here.");
    }
}

static const Misra25Rule kMisra25Rules[] = {
    {
        "T-M25-D4-5",
        "Dir 4.5",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkD45,
    },
    {
        "T-M25-D4-6",
        "Dir 4.6",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkD46,
    },
    {
        "T-M25-D4-8",
        "Dir 4.8",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkD48,
    },
    {
        "T-M25-D4-13",
        "Dir 4.13",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkD413,
    },
    {
        "T-M25-D4-14",
        "Dir 4.14",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkD414,
    },
    {
        "T-M25-D4-15",
        "Dir 4.15",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkD415,
    },
    {
        "T-M25-R2-6",
        "2.6",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR26,
    },
    {
        "T-M25-R2-8",
        "2.8",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR28,
    },
    {
        "T-M25-R4-1",
        "4.1",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR41,
    },
    {
        "T-M25-R5-1",
        "5.1",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR51,
    },
    {
        "T-M25-R5-10",
        "5.10",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR510,
    },
    {
        "T-M25-R6-3",
        "6.3",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR63,
    },
    {
        "T-M25-R10-2",
        "10.2",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR102,
    },
    {
        "T-M25-R10-5",
        "10.5",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR105,
    },
    {
        "T-M25-R11-1",
        "11.1",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR111,
    },
    {
        "T-M25-R11-2",
        "11.2",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR112,
    },
    {
        "T-M25-R11-4",
        "11.4",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR114,
    },
    {
        "T-M25-R11-11",
        "11.11",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR1111,
    },
    {
        "T-M25-R12-5",
        "12.5",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR125,
    },
    {
        "T-M25-R13-2",
        "13.2",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR132,
    },
    {
        "T-M25-R14-1",
        "14.1",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR141,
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
        "T-M25-R17-12",
        "17.12",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR1712,
    },
    {
        "T-M25-R17-13",
        "17.13",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR1713,
    },
    {
        "T-M25-R18-2",
        "18.2",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR182,
    },
    {
        "T-M25-R18-3",
        "18.3",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR183,
    },
    {
        "T-M25-R18-6",
        "18.6",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR186,
    },
    {
        "T-M25-R18-9",
        "18.9",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR189,
    },
    {
        "T-M25-R19-1",
        "19.1",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR191,
    },
    {
        "T-M25-R19-3",
        "19.3",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR193,
    },
    {
        "T-M25-R20-1",
        "20.1",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR201,
    },
    {
        "T-M25-R20-2",
        "20.2",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR202,
    },
    {
        "T-M25-R20-6",
        "20.6",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR206,
    },
    {
        "T-M25-R20-8",
        "20.8",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR208,
    },
    {
        "T-M25-R20-15",
        "20.15",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR2015,
    },
    {
        "T-M25-R21-15",
        "21.15",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR2115,
    },
    {
        "T-M25-R21-18",
        "21.18",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR2118,
    },
    {
        "T-M25-R21-19",
        "21.19",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR2119,
    },
    {
        "T-M25-R21-20",
        "21.20",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR2120,
    },
    {
        "T-M25-R22-2",
        "22.2",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR222,
    },
    {
        "T-M25-R22-4",
        "22.4",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR224,
    },
    {
        "T-M25-R22-5",
        "22.5",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR225,
    },
    {
        "T-M25-R22-6",
        "22.6",
        Misra25Rule::SCOPE_ALL,
        Misra25Rule::CLAIM_MISRA,
        {"c89", "c99", "c11", "c17", nullptr},
        &checkR226,
    },
    {
        "T-L1-TAGGED-UNION",
        "19.2",
        Misra25Rule::SCOPE_TIER0,
        Misra25Rule::CLAIM_TARTARUS,
        {"c89", "c99", "c11", "c17", "c23", nullptr},
        &checkTaggedUnion,
    },
    {
        "T-M25-OS-CONFINE",
        "22.1",
        Misra25Rule::SCOPE_TIER0,
        Misra25Rule::CLAIM_TARTARUS,
        {"c89", "c99", "c11", "c17", "c23", nullptr},
        &checkOSConfine,
    },
    {
        "T-L1-C89-HEADER",
        "",
        Misra25Rule::SCOPE_TIER0,
        Misra25Rule::CLAIM_TARTARUS,
        {"c89", nullptr},
        &checkC89Headers,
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
    : PP_(pp), Cfg_(cfg), Diags_(diags), State_(std::move(state)) {
    // Watch the final token stream. Directives and comments never appear
    // here, and tokens from an included file belong to its own FileID.
    PP_.setTokenWatcher([this](const clang::Token &tok) {
        if (!State_ || tok.isOneOf(clang::tok::eof, clang::tok::eod, clang::tok::comment)) return;
        const auto &sm = PP_.getSourceManager();
        auto loc = sm.getExpansionLoc(tok.getLocation());
        if (loc.isValid()) State_->filesWithCode.insert(sm.getFileID(loc).getHashValue());
        // Keep individual spellings before concatenation and error recovery
        // (an overflowing hex escape can leave no StringLiteral in the AST).
        if (clang::tok::isStringLiteral(tok.getKind()) ||
            tok.isOneOf(clang::tok::char_constant, clang::tok::wide_char_constant,
                        clang::tok::utf8_char_constant, clang::tok::utf16_char_constant,
                        clang::tok::utf32_char_constant)) {
            auto spelling = PP_.getSpelling(tok);
            if (spelling.find('\\') != std::string::npos)
                State_->escapedLiterals.push_back({tok.getLocation(), std::move(spelling)});
        }
    });
}

// The callbacks expose truth only. False is exactly zero. For a true
// condition ask a separate Clang preprocessor whether its value equals
// one. Never inject tokens into the parser or expand macros in the live PP.
// Read from the directive keyword: Clang's expression range can start or
// end inside a macro, and can omit parentheses.
static bool conditionIsOne(clang::Preprocessor &pp, clang::SourceLocation loc,
                           unsigned counter) {
    const auto &sm = pp.getSourceManager();
    const auto &lang = pp.getLangOpts();
    auto pos = sm.getDecomposedLoc(loc);
    auto buf = sm.getBufferData(pos.first);
    clang::Lexer lex(sm.getLocForStartOfFile(pos.first), lang, buf.begin(),
                     buf.begin() + pos.second, buf.end());
    clang::Token token;
    lex.LexFromRawLexer(token); // if / elif
    const auto start = sm.getFileOffset(token.getLocation()) + token.getLength();
    auto end = start;
    bool needsMacros = false;
    for (;;) {
        lex.LexFromRawLexer(token);
        if (token.is(clang::tok::eof) || token.isAtStartOfLine()) break;
        needsMacros |= token.is(clang::tok::raw_identifier);
        end = sm.getFileOffset(token.getLocation()) + token.getLength();
    }
    // Keep physical line splices for __LINE__. Only the definitions live
    // at this point count, including definitions from included headers.
    const auto expr = buf.slice(start, end).str();
    std::string source;
    if (needsMacros) {
        for (const auto &entry : pp.macros()) {
            auto mi = pp.getMacroInfo(entry.first);
            if (!mi || mi->isBuiltinMacro()) continue;
            auto range = clang::CharSourceRange::getTokenRange(mi->getDefinitionLoc(),
                                                               mi->getDefinitionEndLoc());
            auto def = clang::Lexer::getSourceText(range, sm, lang);
            if (def.empty()) continue;
            source += "#define ";
            source += def.str();
            source += '\n';
        }
    }
    source += "#line " + std::to_string(sm.getPresumedLineNumber(loc)) + "\n";
    source += "#if (" + expr + ") == 1\n1\n#endif\n";

    clang::DiagnosticsEngine diagnostics(new clang::DiagnosticIDs, new clang::DiagnosticOptions,
                                         new clang::IgnoringDiagConsumer);
    clang::SourceManager files(diagnostics, sm.getFileManager());
    files.setMainFileID(files.createFileID(llvm::MemoryBuffer::getMemBufferCopy(source)));
    clang::HeaderSearch headers(std::make_shared<clang::HeaderSearchOptions>(), files,
                                diagnostics, lang, &pp.getTargetInfo());
    clang::TrivialModuleLoader modules;
    clang::Preprocessor replay(std::make_shared<clang::PreprocessorOptions>(), diagnostics,
                               lang, files, headers, modules);
    replay.Initialize(pp.getTargetInfo());
    replay.setCounterValue(counter);
    replay.EnterMainSourceFile();
    replay.Lex(token);
    return token.isNot(clang::tok::eof);
}

void Misra25PPCallbacks::If(clang::SourceLocation loc, clang::SourceRange,
                             ConditionValueKind value) {
    const unsigned counter = std::exchange(ConditionCounters_, 0U);
    if (!State_ || value != CVK_True || !loc.isFileID()) return;
    const auto &sm = PP_.getSourceManager();
    if (isPathInSlice(sm.getFilename(loc).str(), Cfg_) && !conditionIsOne(PP_, loc, PP_.getCounterValue() - counter)) {
        State_->nonBooleanConditions.push_back(loc);
    }
}

void Misra25PPCallbacks::Elif(clang::SourceLocation loc, clang::SourceRange range,
                               ConditionValueKind value, clang::SourceLocation) {
    If(loc, range, value);
}

// The compiler's own definitions and -D options are in no slice file; the
// manifest side of Rule 20.15 is CP 8.44.
void Misra25PPCallbacks::noteMacroDirective(const clang::Token &macroNameTok) {
    const auto loc = macroNameTok.getLocation();
    if (!State_ || loc.isInvalid() ||
        !isPathInSlice(PP_.getSourceManager().getFilename(loc).str(), Cfg_)) {
        return;
    }
    State_->macroDirectives.push_back({loc, PP_.getSpelling(macroNameTok)});
}

void Misra25PPCallbacks::MacroUndefined(const clang::Token &macroNameTok,
                                        const clang::MacroDefinition &md,
                                        const clang::MacroDirective *undef) {
    (void)md;
    (void)undef;
    noteMacroDirective(macroNameTok);
}

void Misra25PPCallbacks::MacroDefined(const clang::Token &macroNameTok,
                                      const clang::MacroDirective *md) {
    noteMacroDirective(macroNameTok);
    if (!State_ || !md) {
        return;
    }
    const clang::SourceManager &SM = PP_.getSourceManager();
    clang::SourceLocation spellLoc = SM.getSpellingLoc(macroNameTok.getLocation());
    const clang::PresumedLoc PL = sliceLoc(SM, spellLoc, Cfg_);
    if (PL.isInvalid()) {
        return;
    }
    const std::string file = PL.getFilename();
    Misra25PPState::MacroEvent ev;
    ev.loc = spellLoc;
    ev.name = PP_.getSpelling(macroNameTok);
    ev.file = makeRelativeFile(file, Cfg_);
    ev.line = PL.getLine();
    ev.column = PL.getColumn();
    if (const clang::MacroInfo *mi = md->getMacroInfo()) {
        ev.isFunctionLike = mi->isFunctionLike();
    }
    State_->macros.push_back(std::move(ev));
}

// Whether file is in one of the folders where the compiler looks for system
// headers.
static bool inSystemDir(clang::Preprocessor &pp, clang::FileEntryRef file) {
    const clang::HeaderSearch &hs = pp.getHeaderSearchInfo();
    const llvm::StringRef real = file.getFileEntry().tryGetRealPathName();
    for (auto it = hs.system_dir_begin(); it != hs.system_dir_end(); ++it) {
        if (const auto dir = it->getDirRef()) {
            const llvm::StringRef root = hs.getFileMgr().getCanonicalName(*dir);
            if (real.starts_with(root) && real.drop_front(root.size()).starts_with("/")) {
                return true;
            }
        }
    }
    return false;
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
    (void)searchPath;
    (void)relativePath;
    (void)suggestedModule;
    (void)moduleImported;
    if (!State_) {
        return;
    }
    const clang::SourceManager &SM = PP_.getSourceManager();
    clang::SourceLocation expLoc = SM.getExpansionLoc(hashLoc);
    const clang::PresumedLoc PL = sliceLoc(SM, expLoc, Cfg_);
    if (PL.isInvalid()) {
        return;
    }
    const std::string srcFile = PL.getFilename();
    if (State_->filesWithCode.count(SM.getFileID(expLoc).getHashValue())) {
        State_->lateIncludes.push_back(expLoc);
    }
    // Check both the lookup name (macro includes) and the written name
    // before path normalization. Delimiters are not part of the name.
    auto badName = [](llvm::StringRef name) {
        return name.find_first_of("'\"\\") != llvm::StringRef::npos ||
               name.contains("/*") || name.contains("//");
    };
    auto raw = clang::Lexer::getSourceText(filenameRange, SM, PP_.getLangOpts());
    if (badName(fileName) || (raw.size() >= 2 && (raw.front() == '"' || raw.front() == '<') &&
                             badName(raw.drop_front().drop_back()))) {
        State_->badHeaderNames.push_back(expLoc);
    }
    Misra25PPState::IncludeEvent ev;
    ev.header = fileName.str();
    ev.file = makeRelativeFile(srcFile, Cfg_);
    ev.line = PL.getLine();
    ev.column = PL.getColumn();
    ev.isAngled = isAngled;
    ev.isSystem = !file || clang::SrcMgr::isSystem(fileType);
    ev.found = file.has_value();
    // A path to a header of the compiler, absolute or from the slice's
    // folder, is found as a file of the user: look where the file is.
    ev.byPath = !ev.isSystem && (llvm::sys::path::is_absolute(fileName, llvm::sys::path::Style::posix) ||
                                 inSystemDir(PP_, *file));
    ev.loc = hashLoc;
    State_->includes.push_back(std::move(ev));
}

// CP 8.21: every macro written in a slice file, with the standard header its
// definition comes from, for T-M25-OS-CONFINE (EOF leaves no declaration in
// the AST, and errno is a macro over a hidden function).
void Misra25PPCallbacks::MacroExpands(const clang::Token &macroNameTok,
                                      const clang::MacroDefinition &md,
                                      clang::SourceRange range,
                                      const clang::MacroArgs *args) {
    (void)range;
    const clang::IdentifierInfo *ii = macroNameTok.getIdentifierInfo();
    const clang::MacroInfo *mi = md.getMacroInfo();
    clang::SourceLocation loc = macroNameTok.getLocation();
    if (mi && mi->isBuiltinMacro() && ii && ii->getName() == "__COUNTER__" &&
        PP_.isParsingIfOrElifDirective()) {
        ++ConditionCounters_;
    }
    if (!State_ || !ii || !mi || !loc.isFileID()) {
        return;
    }
    const clang::SourceManager &SM = PP_.getSourceManager();
    if (sliceLoc(SM, loc, Cfg_).isInvalid()) {
        return;
    }
    if (args) {
        for (unsigned i = 0; i < args->getNumMacroArguments(); ++i) {
            for (auto t = args->getUnexpArgument(i); t->isNot(clang::tok::eof); ++t) {
                if (!t->isAtStartOfLine() || !t->is(clang::tok::hash)) continue;
                auto keyword = t[1].getIdentifierInfo();
                if (!t[1].isAtStartOfLine() && keyword &&
                    keyword->getPPKeywordID() != clang::tok::pp_not_keyword) {
                    State_->argumentDirectives.push_back(t[1].getLocation());
                }
            }
        }
    }
    Misra25PPState::MacroUse use;
    use.loc = loc;
    use.name = ii->getName().str();
    use.origin = originSystemHeader(SM, mi->getDefinitionLoc(), &State_->originCache);
    // Only uses T-M25-OS-CONFINE can report are kept.
    if (use.origin.empty() && use.name != "FILE" && use.name != "EOF" && use.name != "errno") {
        return;
    }
    State_->macroUses.push_back(std::move(use));
}

// Clang drops the warnings of a system header, and any file becomes one by
// saying so (#pragma GCC system_header). Inside the slice's own files they are
// kept; every other file keeps clang's default.
void Misra25PPCallbacks::FileChanged(clang::SourceLocation loc,
                                     FileChangeReason reason,
                                     clang::SrcMgr::CharacteristicKind fileType,
                                     clang::FileID prevFile) {
    (void)reason;
    (void)fileType;
    (void)prevFile;
    const clang::SourceManager &SM = PP_.getSourceManager();
    const std::string file = SM.getFilename(SM.getExpansionLoc(loc)).str();
    PP_.getDiagnostics().setSuppressSystemWarnings(!isPathInSlice(file, Cfg_));
}

void Misra25PPCallbacks::PragmaDiagnostic(clang::SourceLocation loc,
                                          llvm::StringRef nameSpace,
                                          clang::diag::Severity mapping,
                                          llvm::StringRef group) {
    (void)nameSpace;
    (void)mapping;
    (void)group;
    pinJudgedDiagnostics(PP_.getDiagnostics(), loc);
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
      PPState_(ppState ? std::move(ppState) : std::make_shared<Misra25PPState>()) {}

bool Misra25Visitor::VisitNamedDecl(clang::NamedDecl *decl) {
    // Rule 6.3 includes unnamed bit-fields, which have no identifier.
    if (const auto *field = llvm::dyn_cast<clang::FieldDecl>(decl)) {
        if (field->isBitField()) BitFields_.push_back(field);
    }
    if (!decl->isImplicit() && decl->getIdentifier()) {
        Names_.push_back(decl);
    }
    return true;
}

bool Misra25Visitor::VisitFunctionDecl(clang::FunctionDecl *fd) {
    if (fd) {
        Functions_.push_back(fd);
    }
    return true;
}

void Misra25Visitor::runRules() {
    Misra25Ctx ctx{
        Ctx_,
        Cfg_,
        Diags_,
        CrossTU_,
        *PPState_,
        detectDialect(Ctx_.getLangOpts()),
        normalizeComplianceTier(Cfg_.compliance),
        Functions_,
        Names_,
        BitFields_,
        SizeofExprs_,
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

// kBannedFacilities is the banned-library table (CP 8.20, Q39). Every row
// with a replacement names a symbol declared in an existing, tested core/
// slice or, for setlocale, localeconv and strerror only, a mechanism with a
// verified example (CP 8.36); internal/diag/replacements.go carries the same rows (the hint
// source for docs) and replacement_test.go checks both agree. Rows without a
// replacement are the CP 7.27 gaps (internal/diag/replacement_gaps.json).
// One row per line: replacement_test.go parses this table.
static const BannedFacility kBannedFacilities[] = {
    // CP 7.27 names (isBannedLibcName before CP 8.20)
    {"gets", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.6", "t_host_read_file", "core/t_host/t_host.h", "", false},
    {"strcpy", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "", "t_sb_append_str", "core/t_sb/t_sb.h", "", false},
    {"strcat", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "", "t_sb_append_str", "core/t_sb/t_sb.h", "", false},
    {"sprintf", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.6", "t_sb_append_u32_dec", "core/t_sb/t_sb.h", "", false},
    {"vsprintf", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.6", "t_sb_append_bytes", "core/t_sb/t_sb.h", "", false},
    {"scanf", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.6", "t_str_cur_init", "core/t_str/t_str.h", "", false},
    {"fscanf", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.6", "t_str_cur_init", "core/t_str/t_str.h", "", false},
    {"sscanf", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.6", "t_str_cur_init", "core/t_str/t_str.h", "", false},
    {"vscanf", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.6", "t_str_cur_init", "core/t_str/t_str.h", "", false},
    {"vfscanf", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.6", "t_str_cur_init", "core/t_str/t_str.h", "", false},
    {"vsscanf", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.6", "t_str_cur_init", "core/t_str/t_str.h", "", false},
    {"atoi", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.7", "t_str_parse_i32", "core/t_str/t_str.h", "", false},
    {"atol", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.7", "t_str_parse_i32", "core/t_str/t_str.h", "", false},
    {"atof", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.7", "", "", "Parse decimal text with explicit range and error checks.", false},
    {"strtok", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "", "t_str_split_next", "core/t_str/t_str.h", "", false},
    {"rand", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.24", "t_prng_u32", "core/t_prng/t_prng.h", "", false},
    {"srand", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.24", "t_prng_seed", "core/t_prng/t_prng.h", "", false},
    {"system", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "", "", "", "Process spawning stays in adopted or quarantined code.", false},
    {"popen", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "", "", "", "Process spawning stays in adopted or quarantined code.", false},
    {"tmpnam", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.6", "t_os_temp_open", "core/t_os/t_os.h", "", false},
    {"mktemp", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "", "t_os_temp_open", "core/t_os/t_os.h", "", false},
    {"setjmp", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.4", "t_ctx_make", "core/t_ctx/t_ctx.h", "Return a status code up the call chain; where a whole stack has to be left, run the work in a coroutine and yield (t_ctx_coro_resume, t_ctx_coro_yield).", false},
    {"longjmp", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.4", "t_ctx_coro_yield", "core/t_ctx/t_ctx.h", "Return a status code up the call chain; where a whole stack has to be left, run the work in a coroutine and yield (t_ctx_coro_resume, t_ctx_coro_yield).", false},
    // Rule 21.9: <stdlib.h> sorting and searching
    {"qsort", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.9", "t_sort_records", "core/t_sort/t_sort.h", "", false},
    {"bsearch", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.9", "t_sort_search", "core/t_sort/t_sort.h", "", false},
    // Rule 21.10: <time.h>
    {"clock", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.10", "t_os_clock_mono", "core/t_os/t_os.h", "", false},
    {"time", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.10", "t_os_clock_real", "core/t_os/t_os.h", "", false},
    {"difftime", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.10", "t_os_clock_mono", "core/t_os/t_os.h", "Subtract two t_os clock readings.", false},
    {"mktime", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.10", "t_os_clock_real", "core/t_os/t_os.h", "Keep time as an epoch count; there is no calendar conversion.", false},
    {"strftime", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.10", "t_os_clock_real", "core/t_os/t_os.h", "Keep time as an epoch count; there is no calendar conversion.", false},
    {"localtime", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.10", "t_os_clock_real", "core/t_os/t_os.h", "Keep time as an epoch count; there is no calendar conversion.", false},
    {"gmtime", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.10", "t_os_clock_real", "core/t_os/t_os.h", "Keep time as an epoch count; there is no calendar conversion.", false},
    {"asctime", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.10", "t_os_clock_real", "core/t_os/t_os.h", "Keep time as an epoch count; there is no calendar conversion.", false},
    {"ctime", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.10", "t_os_clock_real", "core/t_os/t_os.h", "Keep time as an epoch count; there is no calendar conversion.", false},
    // Rule 21.5: <signal.h> (calls keep their CP 7.15 rule)
    {"signal", BannedFacility::FUNCTION, "T-L1-NO-SIGNAL", "21.5", "t_os_signal_watch", "core/t_os/t_os.h", "Watch the signal and poll the flag with t_os_flag_take.", false},
    {"raise", BannedFacility::FUNCTION, "T-L1-NO-SIGNAL", "21.5", "t_os_raise", "core/t_os/t_os.h", "", false},
    // Rules 21.19 and 21.20: results in storage the library owns. Tier 0 alone
    // bans the calls; a mechanism replaces three of them (Andrew, 2026-12-19).
    {"getenv", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.19", "t_host_getenv", "core/t_host/t_host.h", "Copy the value into your own buffer.", true},
    {"setlocale", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.19", "mech-explicit-state", "testdata/mechanism_ok/explicit_conventions", "Keep the conventions in a const object and pass it to each call that formats text.", true},
    {"localeconv", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.19", "mech-explicit-state", "testdata/mechanism_ok/explicit_conventions", "Keep the conventions in a const object and pass it to each call that formats text.", true},
    {"strerror", BannedFacility::FUNCTION, "T-L1-BANNED-LIBC", "21.19", "mech-explicit-state", "testdata/mechanism_ok/status_text", "Turn the status into text in a buffer the caller passes.", true},
    // Headers (T-L1-BANNED-HEADER)
    {"stdarg.h", BannedFacility::HEADER, "T-L1-BANNED-HEADER", "17.1", "t_sb_append_str", "core/t_sb/t_sb.h", "Use fixed-arity functions, or build text with t_sb appends.", false},
    {"setjmp.h", BannedFacility::HEADER, "T-L1-BANNED-HEADER", "21.4", "t_ctx_make", "core/t_ctx/t_ctx.h", "Return a status code up the call chain; where a whole stack has to be left, run the work in a coroutine and yield (t_ctx_coro_resume, t_ctx_coro_yield).", false},
    {"signal.h", BannedFacility::HEADER, "T-L1-BANNED-HEADER", "21.5", "t_os_signal_watch", "core/t_os/t_os.h", "Watch the signal and poll the flag with t_os_flag_take.", false},
    {"time.h", BannedFacility::HEADER, "T-L1-BANNED-HEADER", "21.10", "t_os_clock_mono", "core/t_os/t_os.h", "Read t_os clocks (t_os_clock_real for wall time).", false},
    {"stdio.h", BannedFacility::HEADER, "T-L1-BANNED-HEADER", "21.6", "t_host_read_file", "core/t_host/t_host.h", "Tier 0 has no stdio streams: read and write through core/t_host (t_host_read_file, t_host_out) or core/t_os handles.", true},
    // Macros (a C library may define these as macros, never calls)
    {"va_start", BannedFacility::MACRO, "T-L1-BANNED-LIBC", "17.1", "t_sb_append_str", "core/t_sb/t_sb.h", "Use fixed-arity functions, or build text with t_sb appends.", false},
    {"va_arg", BannedFacility::MACRO, "T-L1-BANNED-LIBC", "17.1", "t_sb_append_str", "core/t_sb/t_sb.h", "Use fixed-arity functions, or build text with t_sb appends.", false},
    {"va_copy", BannedFacility::MACRO, "T-L1-BANNED-LIBC", "17.1", "t_sb_append_str", "core/t_sb/t_sb.h", "Use fixed-arity functions, or build text with t_sb appends.", false},
    {"va_end", BannedFacility::MACRO, "T-L1-BANNED-LIBC", "17.1", "t_sb_append_str", "core/t_sb/t_sb.h", "Use fixed-arity functions, or build text with t_sb appends.", false},
    {"setjmp", BannedFacility::MACRO, "T-L1-BANNED-LIBC", "21.4", "t_ctx_make", "core/t_ctx/t_ctx.h", "Return a status code up the call chain; where a whole stack has to be left, run the work in a coroutine and yield (t_ctx_coro_resume, t_ctx_coro_yield).", false},
    // Rule 21.14 and Tier 0 string comparison: calls on character data
    {"memcmp", BannedFacility::CHAR_DATA, "T-L1-BANNED-LIBC", "21.14", "t_str_eq", "core/t_str/t_str.h", "Compare string views.", false},
    {"strcmp", BannedFacility::CHAR_DATA, "T-L1-BANNED-LIBC", "", "t_str_cmp", "core/t_str/t_str.h", "Compare string views.", true},
    {"strncmp", BannedFacility::CHAR_DATA, "T-L1-BANNED-LIBC", "", "t_str_cmp", "core/t_str/t_str.h", "Compare string views.", true},
};

const BannedFacility *findBannedFacility(const std::string &name, BannedFacility::Kind kind) {
    for (const BannedFacility &row : kBannedFacilities) {
        if (row.kind == kind && name == row.name) {
            return &row;
        }
    }
    return nullptr;
}

std::string bannedFacilityHint(const BannedFacility &row) {
    std::string out = row.method;
    if (row.replacement[0] != '\0') {
        if (!out.empty()) {
            out += " ";
        }
        const bool mechanism = std::strncmp(row.replacement, "mech-", 5) == 0;
        out += std::string(mechanism ? "Mechanism: " : "Replacement: ") + row.replacement +
               (mechanism ? " (docs/misra/mechanisms.md; example " : " (") + row.header + ").";
    }
    return out;
}

std::string bannedFacilityGuideline(const BannedFacility &row) {
    if (row.guideline[0] == '\0') {
        return "";
    }
    return std::string(" (MISRA C:2025 Rule ") + row.guideline + ")";
}

} // namespace tartarus

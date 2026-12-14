#include "checks_misra25.h"

#include "clang/AST/ParentMapContext.h"
#include "clang/Basic/SourceManager.h"
#include "clang/Lex/Lexer.h"
#include "clang/Lex/MacroInfo.h"

#include <iterator>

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
    if (auto *s = llvm::dyn_cast<clang::IfStmt>(stmt)) collect(s->getCond());
    else if (auto *s = llvm::dyn_cast<clang::WhileStmt>(stmt)) collect(s->getCond());
    else if (auto *s = llvm::dyn_cast<clang::DoStmt>(stmt)) collect(s->getCond());
    else if (auto *s = llvm::dyn_cast<clang::ForStmt>(stmt)) collect(s->getCond());
    else if (auto *s = llvm::dyn_cast<clang::ConditionalOperator>(stmt)) collect(s->getCond());
    else if (auto *op = llvm::dyn_cast<clang::UnaryOperator>(stmt)) {
        if (op->getOpcode() == clang::UO_LNot) collect(op->getSubExpr(), op);
    } else if (auto *op = llvm::dyn_cast<clang::BinaryOperator>(stmt)) {
        if (op->isLogicalOp()) {
            collect(op->getLHS());
            collect(op->getRHS());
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

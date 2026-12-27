#include "checks_ast.h"
#include "checks_atomics.h"
#include "checks_misra25.h"
#include "checks_pp.h"
#include "checks_state.h"
#include "source_text.h"
#include "checks_threads.h"
#include "exports.h"
#include "json_out.h"
#include "stackgraph.h"
// Tier 0 headers carry no extern "C" (CP 5.11); this C++ consumer gives
// the C core its C linkage at the include site.
extern "C" {
#include "t_cscan.h"
}

#include "clang/AST/ASTConsumer.h"
#include "clang/AST/Mangle.h"
#include "clang/AST/RecursiveASTVisitor.h"
#include "clang/Lex/Lexer.h"
#include "clang/Lex/Preprocessor.h"
#include "llvm/Support/JSON.h"
#include "clang/Frontend/CompilerInstance.h"
#include "clang/Frontend/FrontendAction.h"
#include "clang/Tooling/CommonOptionsParser.h"
#include "clang/Tooling/Tooling.h"
#include "llvm/Support/CommandLine.h"
#include "llvm/Support/FileSystem.h"
#include "llvm/Support/raw_ostream.h"

#include <algorithm>
#include <fstream>
#include <iostream>
#include <memory>
#include <set>
#include <sstream>
#include <string>
#include <vector>

namespace {

llvm::cl::OptionCategory TartarusLintCat("tartarus-lint options");

llvm::cl::opt<bool> OptAssertFixes(
    "assert-fixes", llvm::cl::desc("Identify Boolean arguments in legacy assertions"),
    llvm::cl::init(false), llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<std::string> OptMode(
    "mode",
    llvm::cl::desc("Concurrency mode: pure or concurrent"),
    llvm::cl::init("pure"),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<std::string> OptEnv(
    "env",
    llvm::cl::desc("Environment: freestanding or hosted"),
    llvm::cl::init("freestanding"),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<std::string> OptMemory(
    "memory",
    llvm::cl::desc("Memory policy: no_alloc, static or paged (explicit_allocator: adopted only)"),
    llvm::cl::init("no_alloc"),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<std::string> OptSliceDir(
    "slice-dir",
    llvm::cl::desc("Root directory of the slice being verified"),
    llvm::cl::init("."),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<std::string> OptOutDir(
    "outdir",
    llvm::cl::desc("Optional output directory for per-TU lock-order, stack-graph, and thread-create JSON files"),
    llvm::cl::init(""),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::list<std::string> OptOwnedRoots(
    "owned-root",
    llvm::cl::desc("Root of Tartarus-owned C and headers"),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::list<std::string> OptSizedTypesHeaders(
    "sized-types-header",
    llvm::cl::desc("Generated sized-type header Dir 4.6 skips (exact path, repeatable)"),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<std::string> OptSliceName(
    "slice-name",
    llvm::cl::desc("Slice name for API prefix validation"),
    llvm::cl::init(""),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<std::string> OptSliceMode(
    "slice-mode",
    llvm::cl::desc("Slice mode: greenfield or brownfield"),
    llvm::cl::init("greenfield"),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<std::string> OptHeaderFile(
    "header",
    llvm::cl::desc("Slice public header file relative path"),
    llvm::cl::init(""),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::list<std::string> OptTestFiles(
    "test-file",
    llvm::cl::desc("Test file relative path or basename (exempt from production density/pure checks)"),
    llvm::cl::ZeroOrMore,
    llvm::cl::cat(TartarusLintCat));

llvm::cl::list<std::string> OptTextFiles(
    "text-file",
    llvm::cl::desc("C text of the slice whose characters are checked (T-L1-UNICODE-BIDI, T-L1-TEXT-*; repeatable)"),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::list<std::string> OptAsmTexts(
    "asm-text",
    llvm::cl::desc("One of the --text-file files that only assembly includes, whatever its name ends with (repeatable)"),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<std::string> OptTriage(
    "triage",
    llvm::cl::desc("Manifest triage class (CP 5.12a): T-L1-OBJ-MACRO-ENUM checks tartarus_core slices"),
    llvm::cl::init(""),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<bool> OptQuarantine(
    "quarantine",
    llvm::cl::desc("Run mechanically verified foreign_quarantine thin-shell checks"),
    llvm::cl::init(false),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<unsigned> OptMaxShellLOC(
    "max-shell-loc",
    llvm::cl::desc("Maximum logical LOC across quarantine source files"),
    llvm::cl::init(150),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<unsigned> OptMaxFuncLines(
    "max-func-lines",
    llvm::cl::desc("Maximum logical lines per function in quarantine thin shells"),
    llvm::cl::init(40),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<unsigned> OptMaxComplexity(
    "max-complexity",
    llvm::cl::desc("Maximum cyclomatic complexity per function in quarantine thin shells"),
    llvm::cl::init(8),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<std::string> OptCompliance(
    "compliance",
    llvm::cl::desc("Compliance tier: tier0|tier1|tier2|tier3 (default tier0) or a"
                   " schema_version 2 compliance profile (e.g. portable, c89_lp64, c23_strict)"),
    llvm::cl::init(""),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<std::string> OptDialect(
    "dialect",
    llvm::cl::desc("Source C/C++ dialect from the manifest (e.g. c89, c99, c11, c17, c23)"),
    llvm::cl::init(""),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::list<std::string> OptTaintSanitizers(
    "taint-sanitizer", llvm::cl::desc("Validated input function (repeatable)"),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<unsigned> OptExtIdentLimit(
    "ext-ident-limit", llvm::cl::desc("Significant characters in external identifiers"),
    llvm::cl::init(31), llvm::cl::cat(TartarusLintCat));

llvm::cl::list<std::string> OptExtIdentHeaders(
    "ext-ident-header", llvm::cl::desc("Dependency public header for Rule 5.1 (repeatable)"),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::list<std::string> OptTaintHeaders(
    "taint-header", llvm::cl::desc("Resolved t_os or t_host dependency header"),
    llvm::cl::cat(TartarusLintCat));

// CP 8.21a, CP 9.16: Dir 4.13 resource pairs, from @tartarus-resource declarations.
llvm::cl::list<std::string> OptResourcePairs(
    "resource-pair",
    llvm::cl::desc("Dir 4.13: one pair, \"acquire=a,b;release=c;ok=X\" (repeatable)"),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::list<std::string> OptPublicHeaders(
    "public-header", llvm::cl::desc("A public header of the slice, relative to it (repeatable)"),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<bool> OptC89Headers(
    "c89-headers",
    llvm::cl::desc("Refuse a header C89 does not have (T-L1-C89-HEADER, CP 9.13f)"),
    llvm::cl::init(false), llvm::cl::cat(TartarusLintCat));

llvm::cl::list<std::string> OptGeneratedFiles(
    "generated-file",
    llvm::cl::desc("Relative path of a manifest generated[] output (quarantine mode only, CP 4.7)"),
    llvm::cl::cat(TartarusLintCat));

class TartarusASTConsumer : public clang::ASTConsumer {
public:
    TartarusASTConsumer(clang::ASTContext &Ctx,
                        const tartarus::LintConfig &Cfg,
                        std::vector<tartarus::LintDiagnostic> &Diags,
                        tartarus::CrossTUState &CrossTU,
                        tartarus::AtomicsCrossTU &AtomicsCross,
                        std::shared_ptr<tartarus::Misra25PPState> M25PPState,
                        std::string File, std::vector<std::string> &Judged)
        : Cfg_(Cfg),
          Diags_(Diags),
          File_(std::move(File)),
          Judged_(Judged),
          Visitor_(Ctx, Cfg, Diags, CrossTU),
          ThreadsVisitor_(Ctx, Cfg, Diags, Visitor_.lockSummaries()),
          AtomicsVisitor_(Ctx, Cfg, Diags, AtomicsCross, M25PPState->atomicVoidLocations),
          M25Visitor_(Ctx, Cfg, Diags, CrossTU, std::move(M25PPState)) {}

    void HandleTranslationUnit(clang::ASTContext &Ctx) override {
        // CP 9.13f: a struct with a member of an incomplete type has no
        // layout, and clang crashes when a rule asks for its size. The file
        // does not compile, which main reports as T-LINT-COMPILE.
        if (Ctx.getDiagnostics().hasUncompilableErrorOccurred() && hasInvalidRecord(Ctx)) {
            return;
        }
        Visitor_.TraverseDecl(Ctx.getTranslationUnitDecl());
        Visitor_.finalizeTranslationUnit();
        tartarus::runStackGraphPass(Ctx, Cfg_, Diags_);
        ThreadsVisitor_.run();
        AtomicsVisitor_.run();
        M25Visitor_.TraverseDecl(Ctx.getTranslationUnitDecl());
        M25Visitor_.runRules();
        if (!Ctx.getDiagnostics().hasUncompilableErrorOccurred()) {
            Judged_.push_back(File_);
        }
    }

private:
    static bool hasInvalidRecord(clang::ASTContext &Ctx) {
        class Finder : public clang::RecursiveASTVisitor<Finder> {
        public:
            bool found = false;
            bool VisitRecordDecl(clang::RecordDecl *Record) {
                found = found || Record->isInvalidDecl();
                return !found;
            }
        } finder;
        finder.TraverseDecl(Ctx.getTranslationUnitDecl());
        return finder.found;
    }

    const tartarus::LintConfig &Cfg_;
    std::vector<tartarus::LintDiagnostic> &Diags_;
    const std::string File_;
    std::vector<std::string> &Judged_;
    tartarus::TartarusASTVisitor Visitor_;
    tartarus::ThreadsVisitor ThreadsVisitor_;
    tartarus::AtomicsVisitor AtomicsVisitor_;
    tartarus::Misra25Visitor M25Visitor_;
};

class TartarusLintAction : public clang::ASTFrontendAction {
public:
    TartarusLintAction(const tartarus::LintConfig &Cfg,
                       std::vector<tartarus::LintDiagnostic> &Diags,
                       tartarus::CrossTUState &CrossTU,
                       tartarus::AtomicsCrossTU &AtomicsCross,
                       tartarus::Misra25Diagnostics &Diagnostics,
                       std::vector<std::string> &Judged)
        : Cfg_(Cfg), Diags_(Diags), CrossTU_(CrossTU), AtomicsCross_(AtomicsCross),
          Diagnostics_(Diagnostics), Judged_(Judged) {}

    std::unique_ptr<clang::ASTConsumer> CreateASTConsumer(
        clang::CompilerInstance &CI, llvm::StringRef InFile) override {
        auto m25PPState = std::make_shared<tartarus::Misra25PPState>();
        Diagnostics_.state = m25PPState;
        tartarus::pinJudgedDiagnostics(CI.getDiagnostics(), clang::SourceLocation());
        CI.getPreprocessor().addPPCallbacks(
            std::make_unique<tartarus::TartarusPPCallbacks>(
                CI.getPreprocessor(), Cfg_, Diags_));
        CI.getPreprocessor().addPPCallbacks(
            std::make_unique<tartarus::Misra25PPCallbacks>(
                CI.getPreprocessor(), Cfg_, Diags_, m25PPState));
        return std::make_unique<TartarusASTConsumer>(
            CI.getASTContext(), Cfg_, Diags_, CrossTU_, AtomicsCross_, std::move(m25PPState),
            InFile.str(), Judged_);
    }

private:
    const tartarus::LintConfig &Cfg_;
    std::vector<tartarus::LintDiagnostic> &Diags_;
    tartarus::CrossTUState &CrossTU_;
    tartarus::AtomicsCrossTU &AtomicsCross_;
    tartarus::Misra25Diagnostics &Diagnostics_;
    std::vector<std::string> &Judged_;
};

class TartarusActionFactory : public clang::tooling::FrontendActionFactory {
public:
    TartarusActionFactory(const tartarus::LintConfig &Cfg,
                          std::vector<tartarus::LintDiagnostic> &Diags,
                          tartarus::CrossTUState &CrossTU)
        : Cfg_(Cfg), Diags_(Diags), CrossTU_(CrossTU) {}

    tartarus::Misra25Diagnostics diagnostics;
    // CP 9.6: relaxed stores and acquiring readers of every translation unit.
    tartarus::AtomicsCrossTU atomics;
    // CP 9.13h: the files every rule has judged to the end.
    std::vector<std::string> judged;

    std::unique_ptr<clang::FrontendAction> create() override {
        return std::make_unique<TartarusLintAction>(Cfg_, Diags_, CrossTU_, atomics, diagnostics, judged);
    }

private:
    const tartarus::LintConfig &Cfg_;
    std::vector<tartarus::LintDiagnostic> &Diags_;
    tartarus::CrossTUState &CrossTU_;
};

llvm::cl::opt<bool> OptHotSymbols(
    "hot-symbols", llvm::cl::desc("Emit marked definitions and their object symbols"),
    llvm::cl::init(false), llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<bool> OptOpenCodeAsserts(
    "opencode-asserts", llvm::cl::desc("Emit source ranges of direct Tartarus assertions"),
    llvm::cl::init(false), llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<bool> OptOpenCodeConsts(
    "opencode-consts",
    llvm::cl::desc("Emit typed-constant definitions and uses for per-lane literal substitution (CP 5.12a)"),
    llvm::cl::init(false), llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<bool> OptFormalAsserts(
    "formal-asserts", llvm::cl::desc("Lower only assertion sites active in the formal translation unit"),
    llvm::cl::init(false), llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<bool> OptExports(
    "exports", llvm::cl::desc("Emit the declared functions and what a caller has to give them (CP 9.13l)"),
    llvm::cl::init(false), llvm::cl::cat(TartarusLintCat));

class FormalSkippedRanges : public clang::PPCallbacks {
public:
    explicit FormalSkippedRanges(std::vector<clang::SourceRange> &Ranges) : Ranges_(Ranges) {}

    void SourceRangeSkipped(clang::SourceRange Range, clang::SourceLocation) override {
        Ranges_.push_back(Range);
    }

private:
    std::vector<clang::SourceRange> &Ranges_;
};

class AssertSites : public clang::ASTConsumer,
                    public clang::RecursiveASTVisitor<AssertSites> {
public:
    AssertSites(llvm::json::Array &Sites, bool &Failed, bool &Parsed,
                const std::vector<clang::SourceRange> &Skipped)
        : Sites_(Sites), Failed_(Failed), Parsed_(Parsed), Skipped_(Skipped) {}

    void HandleTranslationUnit(clang::ASTContext &Context) override {
        Context_ = &Context;
        Parsed_ = true;
        TraverseDecl(Context.getTranslationUnitDecl());
        checkUnloweredTokens();
    }

    bool TraverseFunctionDecl(clang::FunctionDecl *Function) {
        const auto &SM = Context_->getSourceManager();
        const auto Loc = Function->getLocation();
        if (Function->getIdentifier() && assertionName(Function->getName()) &&
            Loc.isFileID() && SM.isWrittenInMainFile(Loc)) {
            Accounted_.insert(SM.getFileOffset(Loc));
        }
        const auto *Previous = Function_;
        Function_ = Function;
        const bool OK = clang::RecursiveASTVisitor<AssertSites>::TraverseFunctionDecl(Function);
        Function_ = Previous;
        return OK;
    }

    bool dataTraverseStmtPre(clang::Stmt *Stmt) {
        Statements_.push_back(Stmt);
        return true;
    }

    bool dataTraverseStmtPost(clang::Stmt *) {
        Statements_.pop_back();
        return true;
    }

    bool VisitDeclRefExpr(clang::DeclRefExpr *Ref) {
        const auto *Function = llvm::dyn_cast<clang::FunctionDecl>(Ref->getDecl());
        if (!Function || !Function->getIdentifier() || !assertionName(Function->getName())) {
            return true;
        }
        const auto &SM = Context_->getSourceManager();
        if (!SM.isWrittenInMainFile(SM.getExpansionLoc(Ref->getLocation()))) {
            return true;
        }
        for (auto It = Statements_.rbegin(); It != Statements_.rend(); ++It) {
            if (auto *Call = llvm::dyn_cast<clang::CallExpr>(*It)) {
                if (Call->getDirectCallee() && Call->getCallee()->IgnoreParenImpCasts() == Ref) {
                    return true;
                }
                break;
            }
        }
        llvm::errs() << Ref->getLocation().printToString(SM)
                     << ": assertion function must be called directly\n";
        Failed_ = true;
        return true;
    }

    bool VisitCallExpr(clang::CallExpr *Call) {
        const auto *Callee = Call->getDirectCallee();
        if (!Callee || !Callee->getIdentifier()) {
            return true;
        }
        const auto Kind = Callee->getName();
        if (!assertionName(Kind)) {
            return true;
        }
        const auto &SM = Context_->getSourceManager();
        const auto &Language = Context_->getLangOpts();
        const auto Begin = Call->getBeginLoc();
        if (!SM.isWrittenInMainFile(SM.getExpansionLoc(Begin))) {
            return true;
        }
        const auto Fail = [&]() {
            llvm::errs() << Begin.printToString(SM)
                         << ": assertion must be a direct statement with an editable source range\n";
            Failed_ = true;
            return true;
        };
        if (Begin.isMacroID() || Call->getEndLoc().isMacroID() || Call->getNumArgs() != 1) {
            return Fail();
        }
        const auto Open = clang::Lexer::findNextToken(Begin, SM, Language);
        const auto Semi = clang::Lexer::findNextToken(Call->getEndLoc(), SM, Language);
        if (!Open || !Open->is(clang::tok::l_paren) ||
            !Semi || !Semi->is(clang::tok::semi)) {
            return Fail();
        }
        if (!Function_ || Statements_.size() < 2 || Statements_.back() != Call) {
            return Fail();
        }
        const auto *Stmt = Statements_[Statements_.size() - 2];
        const auto *If = llvm::dyn_cast<clang::IfStmt>(Stmt);
        const auto *For = llvm::dyn_cast<clang::ForStmt>(Stmt);
        const auto *While = llvm::dyn_cast<clang::WhileStmt>(Stmt);
        const auto *Do = llvm::dyn_cast<clang::DoStmt>(Stmt);
        const bool Bare = llvm::isa<clang::CompoundStmt>(Stmt);
        if (!Bare && !(If && (If->getThen() == Call || If->getElse() == Call)) &&
            !(For && For->getBody() == Call) && !(While && While->getBody() == Call) &&
            !(Do && Do->getBody() == Call) && !llvm::isa<clang::LabelStmt>(Stmt) &&
            !llvm::isa<clang::SwitchCase>(Stmt)) {
            return Fail();
        }
        const auto Condition = clang::Lexer::getSourceText(
            clang::CharSourceRange::getCharRange(
                Open->getLocation().getLocWithOffset(1), Call->getEndLoc()),
            SM, Language);
        if (Condition.empty()) {
            return Fail();
        }
        Accounted_.insert(SM.getFileOffset(Begin));
        Sites_.push_back(llvm::json::Object{
            {"file", SM.getFilename(Begin).str()},
            {"line", SM.getSpellingLineNumber(Begin)},
            {"column", SM.getSpellingColumnNumber(Begin)},
            {"function", Function_->getNameAsString()},
            {"cond_text", Condition.str()},
            {"kind", Kind.str()},
            {"begin", SM.getFileOffset(Begin)},
            {"end", SM.getFileOffset(Semi->getLocation()) + 1},
            {"block", !Bare},
        });
        return true;
    }

private:
    void checkUnloweredTokens() {
        const auto &SM = Context_->getSourceManager();
        const auto &Language = Context_->getLangOpts();
        const auto File = SM.getMainFileID();
        clang::Lexer Raw(File, SM.getBufferOrFake(File), SM, Language);
        clang::Token Token;
        do {
            Raw.LexFromRawLexer(Token);
            if (!Token.is(clang::tok::raw_identifier) || !assertionName(Token.getRawIdentifier())) {
                continue;
            }
            const auto Loc = Token.getLocation();
            if (Accounted_.count(SM.getFileOffset(Loc)) != 0 ||
                std::any_of(Skipped_.begin(), Skipped_.end(), [&](clang::SourceRange Range) {
                    return SM.isWrittenInMainFile(Range.getBegin()) &&
                           SM.isPointWithin(Loc, Range.getBegin(), Range.getEnd());
                })) {
                continue;
            }
            const auto Next = clang::Lexer::findNextToken(Loc, SM, Language);
            if (Next && Next->is(clang::tok::l_paren)) {
                llvm::errs() << Loc.printToString(SM)
                             << ": assertion call was not visible in the parsed source\n";
                Failed_ = true;
            }
        } while (!Token.is(clang::tok::eof));
    }

    static bool assertionName(llvm::StringRef Name) {
        return Name == "t_assert" || Name == "t_hot_assert";
    }

    llvm::json::Array &Sites_;
    bool &Failed_;
    bool &Parsed_;
    const std::vector<clang::SourceRange> &Skipped_;
    clang::ASTContext *Context_ = nullptr;
    const clang::FunctionDecl *Function_ = nullptr;
    std::vector<const clang::Stmt *> Statements_;
    std::set<unsigned> Accounted_;
};

class AssertSiteAction : public clang::ASTFrontendAction {
public:
    AssertSiteAction(llvm::json::Array &Sites, bool &Failed, bool &Parsed)
        : Sites_(Sites), Failed_(Failed), Parsed_(Parsed) {}
    std::unique_ptr<clang::ASTConsumer> CreateASTConsumer(
        clang::CompilerInstance &CI, llvm::StringRef) override {
        if (OptFormalAsserts) {
            CI.getPreprocessor().addPPCallbacks(std::make_unique<FormalSkippedRanges>(Skipped_));
        }
        return std::make_unique<AssertSites>(Sites_, Failed_, Parsed_, Skipped_);
    }

private:
    llvm::json::Array &Sites_;
    bool &Failed_;
    bool &Parsed_;
    std::vector<clang::SourceRange> Skipped_;
};

// ConstFoldSites (CP 5.12a, Q2/Q5) reports what the per-lane copy needs to
// substitute literals for typed constants: every definition of a non-volatile
// const integer scalar with static storage and a literal initializer
// ("defs"), and every reference to such an object in the main file ("uses").
// An internal definition is known by the place of its name ("id"), since two
// blocks of one file may each have a constant of one name; a use names the id
// it refers to ("def"). An external definition without a value that C can
// repeat elsewhere has an empty literal, so another program's value never
// stands in for it. A use that only takes the address is marked ("addr").
// The Go side (internal/opencode/consts.go) does the substitution, so DOS
// Watcom code keeps immediate operands where a macro used to expand.
class ConstFoldSites : public clang::ASTConsumer,
                       public clang::RecursiveASTVisitor<ConstFoldSites> {
public:
    ConstFoldSites(llvm::json::Array &Defs, llvm::json::Array &Uses, bool &Parsed)
        : Defs_(Defs), Uses_(Uses), Parsed_(Parsed) {}

    void HandleTranslationUnit(clang::ASTContext &Context) override {
        Context_ = &Context;
        Parsed_ = true;
        TraverseDecl(Context.getTranslationUnitDecl());
    }

    static bool foldable(const clang::VarDecl *VD) {
        if (VD == nullptr || llvm::isa<clang::ParmVarDecl>(VD) || !VD->hasGlobalStorage()) {
            return false;
        }
        const clang::QualType T = VD->getType();
        return T.isConstQualified() && !T.isVolatileQualified() && T->isIntegerType() &&
               !T->isEnumeralType() && !T->isBooleanType();
    }

    // True for an initializer that is written with numbers, casts to an integer
    // type and arithmetic alone, so its text means the same at every use. A use
    // in another file (External is the constant's type then) may not see the
    // enumerators and typedefs of this one: no enumerator, and no typedef but
    // the constant's own.
    static bool numbersOnly(const clang::Expr *E, clang::QualType External) {
        E = E->IgnoreParenImpCasts();
        if (E->getBeginLoc().isMacroID() || E->getEndLoc().isMacroID()) {
            return false;
        }
        if (const auto *Cast = llvm::dyn_cast<clang::CStyleCastExpr>(E)) {
            const clang::QualType To = Cast->getTypeAsWritten().getUnqualifiedType();
            return To->isIntegerType() &&
                   (External.isNull() || llvm::isa<clang::BuiltinType>(To.getTypePtr()) ||
                    To.getAsString() == External.getUnqualifiedType().getAsString()) &&
                   numbersOnly(Cast->getSubExpr(), External);
        }
        if (const auto *Un = llvm::dyn_cast<clang::UnaryOperator>(E)) {
            return (Un->getOpcode() == clang::UO_Minus || Un->getOpcode() == clang::UO_Not) &&
                   numbersOnly(Un->getSubExpr(), External);
        }
        if (const auto *Bin = llvm::dyn_cast<clang::BinaryOperator>(E)) {
            return (Bin->isMultiplicativeOp() || Bin->isAdditiveOp() || Bin->isShiftOp() ||
                    Bin->isBitwiseOp()) &&
                   numbersOnly(Bin->getLHS(), External) && numbersOnly(Bin->getRHS(), External);
        }
        if (const auto *Ref = llvm::dyn_cast<clang::DeclRefExpr>(E)) {
            return External.isNull() && llvm::isa<clang::EnumConstantDecl>(Ref->getDecl());
        }
        return llvm::isa<clang::IntegerLiteral>(E);
    }

    bool VisitVarDecl(clang::VarDecl *VD) {
        const auto &SM = Context_->getSourceManager();
        if (llvm::isa<clang::ParmVarDecl>(VD) || !VD->hasGlobalStorage() ||
            VD->isThisDeclarationADefinition() == clang::VarDecl::DeclarationOnly) {
            return true;
        }
        // An included file ("mock.c") may define an external one too: known,
        // and not folded.
        const bool Here = SM.isWrittenInMainFile(SM.getExpansionLoc(VD->getLocation()));
        const bool External = VD->getFormalLinkage() == clang::Linkage::External;
        const auto Begin = VD->getBeginLoc();
        const auto Semi =
            clang::Lexer::findNextToken(VD->getEndLoc(), SM, Context_->getLangOpts());
        std::string Literal;
        if (Here && foldable(VD) && VD->hasInit() && !Begin.isMacroID() &&
            !VD->getLocation().isMacroID() && Semi && Semi->is(clang::tok::semi) &&
            aloneInItsDeclaration(VD) &&
            numbersOnly(VD->getInit(), External ? VD->getType() : clang::QualType())) {
            Literal = oneLine(VD->getInit()->getSourceRange());
            if (!Literal.empty() &&
                !llvm::isa<clang::IntegerLiteral>(VD->getInit()->IgnoreImpCasts())) {
                Literal = "(" + Literal + ")";
            }
        }
        if (Literal.empty() && !External) {
            return true;
        }
        Defs_.push_back(llvm::json::Object{
            {"file", mainFile()},
            {"name", VD->getNameAsString()},
            {"type", typeName(VD)},
            {"literal", Literal},
            {"internal", !External},
            {"id", idOf(VD)},
            {"begin", Literal.empty() ? 0U : SM.getFileOffset(Begin)},
            {"end", Literal.empty() ? 0U : SM.getFileOffset(Semi->getLocation()) + 1},
        });
        return true;
    }

    bool VisitUnaryOperator(clang::UnaryOperator *Op) {
        if (Op->getOpcode() != clang::UO_AddrOf) {
            return true;
        }
        if (const auto *Ref = llvm::dyn_cast<clang::DeclRefExpr>(Op->getSubExpr()->IgnoreParens())) {
            AddressOf_.insert(Ref);
        }
        return true;
    }

    bool VisitDeclRefExpr(clang::DeclRefExpr *Ref) {
        const auto *VD = llvm::dyn_cast<clang::VarDecl>(Ref->getDecl());
        if (!foldable(VD)) {
            return true;
        }
        const auto &SM = Context_->getSourceManager();
        const auto Loc = Ref->getLocation();
        const bool External = VD->getFormalLinkage() == clang::Linkage::External;
        if (Loc.isMacroID() || !SM.isWrittenInMainFile(Loc)) {
            // A use the substitution cannot edit, in a macro or in an included
            // file, keeps its definition alive.
            if (SM.isWrittenInMainFile(SM.getExpansionLoc(Loc)) ||
                (!External && idOf(VD) >= 0)) {
                Uses_.push_back(llvm::json::Object{
                    {"file", mainFile()},
                    {"name", VD->getNameAsString()}, {"type", typeName(VD)},
                    {"internal", !External}, {"def", External ? -1 : idOf(VD)},
                    {"macro", true}, {"begin", 0}, {"end", 0}});
            }
            return true;
        }
        Uses_.push_back(llvm::json::Object{
            {"file", mainFile()},
            {"name", VD->getNameAsString()},
            {"type", typeName(VD)},
            {"internal", !External},
            {"def", External ? -1 : idOf(VD)},
            {"addr", AddressOf_.count(Ref) != 0},
            {"begin", SM.getFileOffset(Loc)},
            {"end", SM.getFileOffset(Loc) + VD->getName().size()},
        });
        return true;
    }

private:
    // The offset of the name in the object's definition, or -1 when that is
    // not in the main file.
    std::int64_t idOf(const clang::VarDecl *VD) const {
        const auto &SM = Context_->getSourceManager();
        const auto *Def = VD->getDefinition(*Context_);
        const auto Loc = SM.getExpansionLoc((Def != nullptr ? Def : VD)->getLocation());
        return SM.isWrittenInMainFile(Loc) ? static_cast<std::int64_t>(SM.getFileOffset(Loc)) : -1;
    }

    std::string typeName(const clang::VarDecl *VD) const {
        clang::PrintingPolicy Policy(Context_->getLangOpts());
        Policy.SuppressTagKeyword = true;
        return VD->getType().getUnqualifiedType().getAsString(Policy);
    }

    // False for "static const t_u32 a = 1U, b = 2U;": the text of b's
    // declaration holds a's too.
    bool aloneInItsDeclaration(const clang::VarDecl *VD) const {
        const auto &SM = Context_->getSourceManager();
        auto Loc = VD->getBeginLoc();
        while (SM.isBeforeInTranslationUnit(Loc, VD->getLocation())) {
            const auto Next = clang::Lexer::findNextToken(Loc, SM, Context_->getLangOpts());
            if (!Next || Next->is(clang::tok::comma)) {
                return false;
            }
            Loc = Next->getLocation();
        }
        return true;
    }

    // The tokens of Range on one line and without comments: a use must not get
    // more lines than it had.
    std::string oneLine(clang::SourceRange Range) const {
        const auto &SM = Context_->getSourceManager();
        const auto &Language = Context_->getLangOpts();
        clang::Token Tok;
        if (clang::Lexer::getRawToken(Range.getBegin(), Tok, SM, Language)) {
            return std::string();
        }
        std::string Text = clang::Lexer::getSpelling(Tok, SM, Language);
        while (Tok.getLocation() != Range.getEnd()) {
            const auto Next = clang::Lexer::findNextToken(Tok.getLocation(), SM, Language);
            if (!Next || SM.isBeforeInTranslationUnit(Range.getEnd(), Next->getLocation())) {
                return std::string();
            }
            if (SM.getFileOffset(Next->getLocation()) != SM.getFileOffset(Tok.getEndLoc())) {
                Text += ' ';
            }
            Tok = *Next;
            Text += clang::Lexer::getSpelling(Tok, SM, Language);
        }
        return Text;
    }

    std::string mainFile() const {
        const auto &SM = Context_->getSourceManager();
        const auto Entry = SM.getFileEntryRefForID(SM.getMainFileID());
        return Entry ? Entry->getName().str() : std::string();
    }

    llvm::json::Array &Defs_;
    llvm::json::Array &Uses_;
    bool &Parsed_;
    clang::ASTContext *Context_ = nullptr;
    std::set<const clang::DeclRefExpr *> AddressOf_;
};

class ConstFoldAction : public clang::ASTFrontendAction {
public:
    ConstFoldAction(llvm::json::Array &Defs, llvm::json::Array &Uses, bool &Parsed)
        : Defs_(Defs), Uses_(Uses), Parsed_(Parsed) {}
    std::unique_ptr<clang::ASTConsumer> CreateASTConsumer(
        clang::CompilerInstance &, llvm::StringRef) override {
        return std::make_unique<ConstFoldSites>(Defs_, Uses_, Parsed_);
    }

private:
    llvm::json::Array &Defs_;
    llvm::json::Array &Uses_;
    bool &Parsed_;
};

class HotSymbolConsumer : public clang::ASTConsumer,
                          public clang::RecursiveASTVisitor<HotSymbolConsumer> {
public:
    HotSymbolConsumer(llvm::json::Array &Symbols, bool &Unbound)
        : Symbols_(Symbols), Unbound_(Unbound) {}

    void HandleTranslationUnit(clang::ASTContext &Ctx) override {
        Context_ = &Ctx;
        Markers_ = tartarus::findHotMarkers(Ctx.getSourceManager(), Ctx.getLangOpts());
        TraverseDecl(Ctx.getTranslationUnitDecl());
        for (const auto &[Offset, Line] : Markers_) {
            (void)Offset;
            llvm::errs() << "line " << Line
                         << ": @tartarus-hot must immediately precede an active function definition\n";
            Unbound_ = true;
        }
    }

    bool VisitFunctionDecl(clang::FunctionDecl *Decl) {
        auto &SM = Context_->getSourceManager();
        const auto Loc = SM.getExpansionLoc(Decl->getBeginLoc());
        if (Decl->isImplicit() || !Decl->isThisDeclarationADefinition() ||
            !SM.isWrittenInMainFile(Loc)) {
            return true;
        }
        const auto Marker = Markers_.find(SM.getFileOffset(Loc));
        if (Marker == Markers_.end()) {
            return true;
        }
        Markers_.erase(Marker);
        clang::ASTNameGenerator Names(*Context_);
        Symbols_.push_back(llvm::json::Object{
            {"name", Decl->getNameAsString()},
            {"symbol", Names.getName(Decl)},
            {"line", SM.getExpansionLineNumber(Loc)},
        });
        return true;
    }

private:
    llvm::json::Array &Symbols_;
    bool &Unbound_;
    std::map<unsigned, unsigned> Markers_;
    clang::ASTContext *Context_ = nullptr;
};

class HotSymbolAction : public clang::ASTFrontendAction {
public:
    HotSymbolAction(llvm::json::Array &Symbols, bool &Unbound)
        : Symbols_(Symbols), Unbound_(Unbound) {}
    std::unique_ptr<clang::ASTConsumer> CreateASTConsumer(
        clang::CompilerInstance &, llvm::StringRef) override {
        return std::make_unique<HotSymbolConsumer>(Symbols_, Unbound_);
    }

private:
    llvm::json::Array &Symbols_;
    bool &Unbound_;
};

} // namespace

int main(int argc, const char **argv) {
    auto ExpectedParser = clang::tooling::CommonOptionsParser::create(
        argc, argv, TartarusLintCat);
    if (!ExpectedParser) {
        llvm::errs() << ExpectedParser.takeError();
        return 2;
    }
    clang::tooling::CommonOptionsParser &OptionsParser = ExpectedParser.get();

    if (OptExports) {
        return tartarus::runExports(OptionsParser.getCompilations(), OptionsParser.getSourcePathList());
    }

    if (OptOpenCodeAsserts) {
        llvm::json::Array Sites;
        bool Failed = false;
        bool Parsed = false;
        class Factory : public clang::tooling::FrontendActionFactory {
        public:
            Factory(llvm::json::Array &Sites, bool &Failed, bool &Parsed)
                : Sites_(Sites), Failed_(Failed), Parsed_(Parsed) {}
            std::unique_ptr<clang::FrontendAction> create() override {
                return std::make_unique<AssertSiteAction>(Sites_, Failed_, Parsed_);
            }
        private:
            llvm::json::Array &Sites_;
            bool &Failed_;
            bool &Parsed_;
        } Actions(Sites, Failed, Parsed);
        clang::tooling::ClangTool Tool(OptionsParser.getCompilations(),
                                       OptionsParser.getSourcePathList());
        if (Tool.run(&Actions) != 0 || Failed || !Parsed) {
            return 1;
        }
        llvm::outs() << llvm::json::Value(std::move(Sites)) << '\n';
        return 0;
    }

    if (OptOpenCodeConsts) {
        llvm::json::Array Defs;
        llvm::json::Array Uses;
        bool Parsed = false;
        class Factory : public clang::tooling::FrontendActionFactory {
        public:
            Factory(llvm::json::Array &Defs, llvm::json::Array &Uses, bool &Parsed)
                : Defs_(Defs), Uses_(Uses), Parsed_(Parsed) {}
            std::unique_ptr<clang::FrontendAction> create() override {
                return std::make_unique<ConstFoldAction>(Defs_, Uses_, Parsed_);
            }
        private:
            llvm::json::Array &Defs_;
            llvm::json::Array &Uses_;
            bool &Parsed_;
        } Actions(Defs, Uses, Parsed);
        clang::tooling::ClangTool Tool(OptionsParser.getCompilations(),
                                       OptionsParser.getSourcePathList());
        if (Tool.run(&Actions) != 0 || !Parsed) {
            return 1;
        }
        llvm::outs() << llvm::json::Value(llvm::json::Object{
                            {"defs", std::move(Defs)},
                            {"uses", std::move(Uses)}})
                     << '\n';
        return 0;
    }

    if (OptHotSymbols) {
        llvm::json::Array Symbols;
        bool Unbound = false;
        class Factory : public clang::tooling::FrontendActionFactory {
        public:
            Factory(llvm::json::Array &Symbols, bool &Unbound)
                : Symbols_(Symbols), Unbound_(Unbound) {}
            std::unique_ptr<clang::FrontendAction> create() override {
                return std::make_unique<HotSymbolAction>(Symbols_, Unbound_);
            }
        private:
            llvm::json::Array &Symbols_;
            bool &Unbound_;
        } Actions(Symbols, Unbound);
        clang::tooling::ClangTool Tool(OptionsParser.getCompilations(),
                                      OptionsParser.getSourcePathList());
        if (Tool.run(&Actions) != 0 || Unbound) {
            return 2;
        }
        llvm::outs() << llvm::json::Value(std::move(Symbols)) << '\n';
        return 0;
    }

    tartarus::LintConfig cfg;
    cfg.mode = OptMode;
    cfg.env = OptEnv;
    cfg.memory = OptMemory;
    cfg.slice_dir = OptSliceDir;
    cfg.outdir = OptOutDir;
    if (!OptExtIdentLimit) {
        llvm::errs() << "--ext-ident-limit must be positive\n";
        return 2;
    }
    cfg.ext_ident_limit = OptExtIdentLimit;
    for (const auto &header : OptExtIdentHeaders) {
        cfg.ext_ident_headers.insert(tartarus::makeRelativeFile(header, cfg));
    }
    cfg.owned_roots.assign(OptOwnedRoots.begin(), OptOwnedRoots.end());
    cfg.sized_types_headers.assign(OptSizedTypesHeaders.begin(), OptSizedTypesHeaders.end());
    cfg.slice_name = OptSliceName;
    cfg.slice_mode = OptSliceMode;
    cfg.header_file = OptHeaderFile;
    cfg.quarantine = OptQuarantine;
    cfg.triage = OptTriage;
    cfg.max_shell_loc = OptMaxShellLOC;
    cfg.max_func_lines = OptMaxFuncLines;
    cfg.max_complexity = OptMaxComplexity;
    cfg.compliance = OptCompliance;
    cfg.dialect = OptDialect;
    cfg.taint_sanitizers.insert(OptTaintSanitizers.begin(), OptTaintSanitizers.end());
    cfg.taint_headers.insert(OptTaintHeaders.begin(), OptTaintHeaders.end());
    for (const std::string &text : OptResourcePairs) {
        tartarus::ResourcePair pair;
        if (!tartarus::parseResourcePair(text, pair)) {
            llvm::errs() << "tartarus-lint: malformed --resource-pair: " << text << "\n";
            return 2;
        }
        cfg.resource_pairs.push_back(pair);
    }
    cfg.public_headers.assign(OptPublicHeaders.begin(), OptPublicHeaders.end());
    cfg.assert_fixes = OptAssertFixes;
    cfg.c89_headers = OptC89Headers;
    for (const std::string &tf : OptTestFiles) {
        cfg.test_files.push_back(tf);
    }
    for (const std::string &gf : OptGeneratedFiles) {
        cfg.generated_files.push_back(gf);
    }
    cfg.text_files.assign(OptTextFiles.begin(), OptTextFiles.end());
    cfg.asm_texts.assign(OptAsmTexts.begin(), OptAsmTexts.end());

    std::vector<tartarus::LintDiagnostic> diags;
    if (cfg.quarantine) {
        auto endsWithCI = [](const std::string &s, const std::string &sfx) -> bool {
            return s.size() >= sfx.size() &&
                   s.compare(s.size() - sfx.size(), sfx.size(), sfx) == 0;
        };
        bool anyForeignDep = !cfg.generated_files.empty();
        t_u32 totalLOC = 0;
        std::string firstNonTestFile;

        for (const std::string &srcPath : OptionsParser.getSourcePathList()) {
            if (tartarus::isTestFile(srcPath, cfg) || tartarus::isGeneratedFile(srcPath, cfg)) {
                continue;
            }
            if (firstNonTestFile.empty()) {
                firstNonTestFile = tartarus::makeRelativeFile(srcPath, cfg);
            }
            std::ifstream ifs(srcPath, std::ios::binary);
            if (!ifs.is_open()) {
                continue;
            }
            std::ostringstream ss;
            ss << ifs.rdbuf();
            std::string raw = ss.str();
            t_bool isCpp = (endsWithCI(srcPath, ".cpp") ||
                            endsWithCI(srcPath, ".cc") ||
                            endsWithCI(srcPath, ".cxx"))
                               ? T_TRUE
                               : T_FALSE;
            t_cscan_result_t res;
            if (t_cscan_buffer(reinterpret_cast<const t_u8 *>(raw.data()),
                               raw.size(), isCpp, &res) == T_TRUE) {
                totalLOC += res.logical_lines;
                if (res.has_foreign_dep == T_TRUE) {
                    anyForeignDep = true;
                }
            }
        }
        if (!anyForeignDep) {
            tartarus::LintDiagnostic d;
            d.rule_id = "T-L1-QUARANTINE-UNJUSTIFIED";
            d.severity = "error";
            d.file = firstNonTestFile;
            d.line = 1;
            d.column = 1;
            d.message = "foreign_quarantine slice has no statically detected non-C89, OS, GNU, or C++ dependency.";
            d.hint = "Move pure portable C89 code to triage='tartarus_core' or 'extract_core'; quarantine is only for genuine foreign boundaries.";
            diags.push_back(d);
        }
        if (totalLOC > cfg.max_shell_loc) {
            tartarus::LintDiagnostic d;
            d.rule_id = "T-L1-QUARANTINE-LOC";
            d.severity = "error";
            d.file = firstNonTestFile;
            d.line = 1;
            d.column = 1;
            d.message = "Quarantine thin shell has " + std::to_string(totalLOC) +
                        " logical lines (cap is " + std::to_string(cfg.max_shell_loc) + ").";
            d.hint = "Extract pure logic into a Tartarus-verified C89 core slice and keep only minimal foreign adapter glue in quarantine.";
            diags.push_back(d);
        }
    }

    tartarus::CrossTUState crossTU;
    TartarusActionFactory Factory(cfg, diags, crossTU);

    // L1-clang checks the sources, but a dependency may never be included.
    // Parse its public header independently and fail if we cannot index it.
    if (!OptExtIdentHeaders.empty()) {
        const std::vector<std::string> headers(OptExtIdentHeaders.begin(), OptExtIdentHeaders.end());
        clang::tooling::ClangTool dependencies(OptionsParser.getCompilations(), headers);
        dependencies.setDiagnosticConsumer(&Factory.diagnostics);
        if (dependencies.run(&Factory) != 0) {
            tartarus::LintDiagnostic d;
            d.line = 0;
            d.column = 0;
            d.rule_id = "T-LINT-ERROR";
            d.severity = "error";
            d.message = "Cannot index dependency headers for external identifier checks.";
            d.hint = "Check that each public header compiles on the analysis include path.";
            diags.push_back(std::move(d));
        }
    }

    clang::tooling::ClangTool Tool(OptionsParser.getCompilations(),
                                   OptionsParser.getSourcePathList());
    Tool.setDiagnosticConsumer(&Factory.diagnostics);
    Factory.diagnostics.compileErrors.clear();
    Factory.judged.clear();
    const int ToolResult = Tool.run(&Factory);
    std::vector<std::string> searched;
    for (const std::string &f : cfg.text_files) {
        if (tartarus::checkSourceText(f, cfg, diags)) {
            searched.push_back(f);
        }
    }
    if (!cfg.outdir.empty()) {
        // Silence is no answer: the gate compares this list with the files it
        // asked for. A list that cannot be written is one that names none.
        std::error_code ec;
        llvm::raw_fd_ostream out(cfg.outdir + "/judged.json", ec, llvm::sys::fs::OF_Text);
        if (!ec) {
            out << llvm::json::Value(llvm::json::Object{
                {"judged", llvm::json::Array(Factory.judged)},
                {"searched", llvm::json::Array(searched)}}) << '\n';
        }
    }
    for (const auto &err : Factory.diagnostics.compileErrors) {
        tartarus::LintDiagnostic d;
        d.rule_id = "T-LINT-COMPILE";
        d.severity = "error";
        d.file = err.file.empty() ? err.file : tartarus::makeRelativeFile(err.file, cfg);
        d.line = err.line;
        d.column = err.column;
        d.message = "The file does not compile, so the lint rules did not judge all of it: " + err.message + ".";
        d.hint = "Fix the compiler error first; the lint rules then see the whole file.";
        diags.push_back(std::move(d));
    }
    if (ToolResult != 0 && Factory.diagnostics.compileErrors.empty()) {
        tartarus::LintDiagnostic d;
        d.rule_id = "T-LINT-ERROR";
        d.severity = "error";
        d.line = 0;
        d.column = 0;
        d.message = "tartarus-lint could not process every file (clang tool result " +
                    std::to_string(ToolResult) + ").";
        d.hint = "Check that every file of the slice exists and is readable.";
        diags.push_back(std::move(d));
    }
    tartarus::reportUnusedObjects(crossTU.objects, diags);
    for (auto &[name, found] : crossTU.perhaps_system) {
        if (crossTU.defined_like_system.count(name) > 0) continue;
        for (auto &one : found) diags.push_back(std::move(one));
    }
    for (auto &[one, arguments] : crossTU.perhaps_filled) {
        if (tartarus::isFilled(crossTU, arguments)) diags.push_back(std::move(one));
    }
    tartarus::reportRelaxedPublish(Factory.atomics, diags);

    if (!cfg.quarantine && !cfg.test_files.empty()) {
        for (const auto &kv : crossTU.exported_header_funcs) {
            if (crossTU.test_referenced_funcs.count(kv.first) == 0) {
                tartarus::LintDiagnostic d;
                d.rule_id = "T-L1-API-TESTED";
                d.severity = "error";
                d.file = kv.second.file;
                d.line = kv.second.line;
                d.column = kv.second.column;
                d.message = "Exported header function '" + kv.first +
                            "' is never called or referenced in slice tests.";
                d.hint = "Add at least one test directly calling '" + kv.first +
                         "' in the slice test file(s).";
                diags.push_back(d);
            }
        }
    }

    tartarus::dedupeAndSortDiagnostics(diags);
    std::cout << tartarus::serializeDiagnosticsJSON(diags);
    return std::any_of(diags.begin(), diags.end(),
                       [](const auto &d) { return d.severity == "error"; }) ? 1 : 0;
}

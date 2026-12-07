#include "checks_ast.h"
#include "checks_pp.h"
#include "json_out.h"
#include "t_cscan.h"

#include "clang/AST/ASTConsumer.h"
#include "clang/AST/Mangle.h"
#include "clang/AST/RecursiveASTVisitor.h"
#include "llvm/Support/JSON.h"
#include "clang/Frontend/CompilerInstance.h"
#include "clang/Frontend/FrontendAction.h"
#include "clang/Tooling/CommonOptionsParser.h"
#include "clang/Tooling/Tooling.h"
#include "llvm/Support/CommandLine.h"

#include <fstream>
#include <iostream>
#include <memory>
#include <sstream>
#include <string>
#include <vector>

namespace {

llvm::cl::OptionCategory TartarusLintCat("tartarus-lint options");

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
    llvm::cl::desc("Memory policy: no_alloc or explicit_allocator"),
    llvm::cl::init("no_alloc"),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::opt<std::string> OptSliceDir(
    "slice-dir",
    llvm::cl::desc("Root directory of the slice being verified"),
    llvm::cl::init("."),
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
    llvm::cl::desc("Compliance tier of a schema_version 2 manifest (CP 3.8): enables the"
                   " schema=2 provenance stamp checks"),
    llvm::cl::init(""),
    llvm::cl::cat(TartarusLintCat));

llvm::cl::list<std::string> OptGeneratedFiles(
    "generated-file",
    llvm::cl::desc("Relative path of a manifest generated[] output (quarantine mode only, CP 4.7)"),
    llvm::cl::cat(TartarusLintCat));

class TartarusASTConsumer : public clang::ASTConsumer {
public:
    TartarusASTConsumer(clang::ASTContext &Ctx,
                        const tartarus::LintConfig &Cfg,
                        std::vector<tartarus::LintDiagnostic> &Diags,
                        tartarus::CrossTUState &CrossTU)
        : Visitor_(Ctx, Cfg, Diags, CrossTU) {}

    void HandleTranslationUnit(clang::ASTContext &Ctx) override {
        Visitor_.TraverseDecl(Ctx.getTranslationUnitDecl());
        Visitor_.finalizeTranslationUnit();
    }

private:
    tartarus::TartarusASTVisitor Visitor_;
};

class TartarusLintAction : public clang::ASTFrontendAction {
public:
    TartarusLintAction(const tartarus::LintConfig &Cfg,
                       std::vector<tartarus::LintDiagnostic> &Diags,
                       tartarus::CrossTUState &CrossTU)
        : Cfg_(Cfg), Diags_(Diags), CrossTU_(CrossTU) {}

    std::unique_ptr<clang::ASTConsumer> CreateASTConsumer(
        clang::CompilerInstance &CI, llvm::StringRef InFile) override {
        (void)InFile;
        CI.getPreprocessor().addPPCallbacks(
            std::make_unique<tartarus::TartarusPPCallbacks>(
                CI.getPreprocessor(), Cfg_, Diags_));
        return std::make_unique<TartarusASTConsumer>(
            CI.getASTContext(), Cfg_, Diags_, CrossTU_);
    }

private:
    const tartarus::LintConfig &Cfg_;
    std::vector<tartarus::LintDiagnostic> &Diags_;
    tartarus::CrossTUState &CrossTU_;
};

class TartarusActionFactory : public clang::tooling::FrontendActionFactory {
public:
    TartarusActionFactory(const tartarus::LintConfig &Cfg,
                          std::vector<tartarus::LintDiagnostic> &Diags,
                          tartarus::CrossTUState &CrossTU)
        : Cfg_(Cfg), Diags_(Diags), CrossTU_(CrossTU) {}

    std::unique_ptr<clang::FrontendAction> create() override {
        return std::make_unique<TartarusLintAction>(Cfg_, Diags_, CrossTU_);
    }

private:
    const tartarus::LintConfig &Cfg_;
    std::vector<tartarus::LintDiagnostic> &Diags_;
    tartarus::CrossTUState &CrossTU_;
};

llvm::cl::opt<bool> OptHotSymbols(
    "hot-symbols", llvm::cl::desc("Emit marked definitions and their object symbols"),
    llvm::cl::init(false), llvm::cl::cat(TartarusLintCat));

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
    cfg.slice_name = OptSliceName;
    cfg.slice_mode = OptSliceMode;
    cfg.header_file = OptHeaderFile;
    cfg.quarantine = OptQuarantine;
    cfg.max_shell_loc = OptMaxShellLOC;
    cfg.max_func_lines = OptMaxFuncLines;
    cfg.max_complexity = OptMaxComplexity;
    cfg.compliance = OptCompliance;
    for (const std::string &tf : OptTestFiles) {
        cfg.test_files.push_back(tf);
    }
    for (const std::string &gf : OptGeneratedFiles) {
        cfg.generated_files.push_back(gf);
    }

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

    clang::tooling::ClangTool Tool(
        OptionsParser.getCompilations(),
        OptionsParser.getSourcePathList());

    // Suppress Clang's stderr diagnostics during AST linting so stdout remains clean JSON
    // (Clang compilation errors are reported separately by the L1-clang gate).
    tartarus::CrossTUState crossTU;
    TartarusActionFactory Factory(cfg, diags, crossTU);
    Tool.run(&Factory);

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
    return diags.empty() ? 0 : 1;
}

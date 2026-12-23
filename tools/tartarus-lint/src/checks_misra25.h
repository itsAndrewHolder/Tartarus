#ifndef TARTARUS_LINT_CHECKS_MISRA25_H
#define TARTARUS_LINT_CHECKS_MISRA25_H

#include "json_out.h"

#include "clang/AST/ASTContext.h"
#include "clang/AST/RecursiveASTVisitor.h"
#include "clang/Basic/Diagnostic.h"
#include "clang/Lex/PPCallbacks.h"
#include "clang/Lex/Preprocessor.h"

#include <memory>
#include <map>
#include <set>
#include <string>
#include <unordered_set>
#include <vector>

namespace tartarus {

struct Misra25Ctx;

// Misra25Rule describes one rule in the native MISRA C:2025 / Tartarus rule
// table (CP 8.1, D17).
//
// Scope convention (Q6):
//   - SCOPE_ALL:   active in Tiers 0-3 (every MISRA guideline rule; severity
//                  is promoted in Go under the Tier 0 GRP).
//   - SCOPE_TIER0: active only in Tier 0 (Tartarus-only rules with no MISRA
//                  number, e.g. tagged-union and OS-confinement rules).
//
// Claim & dialect convention (C23 QC / C++ users):
//   - CLAIM_MISRA:    lists only C89..C17 (never c23 or cxx*).
//   - CLAIM_TARTARUS: lists all applicable dialects including c23 / cxx17..23.
struct Misra25Rule {
    enum Scope { SCOPE_ALL, SCOPE_TIER0 };
    enum Claim { CLAIM_MISRA, CLAIM_TARTARUS };
    static constexpr size_t kMaxDialects = 9;

    const char *id;
    const char *guideline;
    Scope scope;
    Claim claim;
    const char *dialects[kMaxDialects]; // null-terminated: c89,c99,c11,c17,c23,cxx17,cxx20,cxx23
    void (*run)(Misra25Ctx &);
};

// Misra25PPState carries preprocessor events observed during preprocessing so
// AST-phase rules and PP-phase rules share one slice-filtered record.
struct Misra25PPState {
    struct MacroEvent {
        clang::SourceLocation loc;
        std::string name;
        std::string file;
        unsigned line = 0;
        unsigned column = 0;
        bool isFunctionLike = false;
    };
    struct IncludeEvent {
        std::string header;
        std::string file;
        unsigned line = 0;
        unsigned column = 0;
        bool isAngled = false;
        clang::SourceLocation loc; // the directive's '#' (CP 8.21)
        bool isSystem = true; // found on a system include path, or not at all (CP 9.13f)
        bool found = false;   // the file exists (CP 9.13f)
        bool byPath = false;  // a compiler's or system's file named by its place, not by its name (CP 9.13f)
    };
    // MacroUse is a macro written in a slice file (CP 8.21: T-M25-OS-CONFINE),
    // with the standard header its definition comes from ("" when none).
    struct MacroUse {
        clang::SourceLocation loc;
        std::string name;
        std::string origin;
    };
    // Per inclusion, even when two headers have the same basename.
    std::set<unsigned> filesWithCode;
    struct Literal {
        clang::SourceLocation loc;
        std::string spelling;
    };
    std::vector<Literal> escapedLiterals;
    std::vector<clang::SourceLocation> lateIncludes, badHeaderNames;
    std::vector<clang::SourceLocation> argumentDirectives, nonBooleanConditions;
    // Every #define and #undef a slice file writes (CP 8.27, Rule 20.15).
    // Clang refuses `defined` as a macro name before any callback, so that
    // one arrives through Misra25Diagnostics.
    struct MacroDirectiveEvent {
        clang::SourceLocation loc;
        std::string name;
    };
    std::vector<MacroDirectiveEvent> macroDirectives;
    std::vector<MacroEvent> macros;
    std::vector<IncludeEvent> includes;
    std::vector<MacroUse> macroUses;
    // Origin per declaring file for originSystemHeader (CP 8.21).
    std::map<unsigned, std::string> originCache;
    std::vector<clang::SourceLocation> pointerArithmetic;
    // QualifiedFunction (CP 8.24, Rule 17.13) is one const or volatile written
    // on a function type: where the qualifier stands, its word, and the type.
    struct QualifiedFunction {
        clang::SourceLocation loc;
        std::string qualifier;
        std::string type;
    };
    std::vector<QualifiedFunction> qualifiedFunctions;
    std::vector<clang::SourceLocation> atomicVoidLocations;
};

// Some facts exist only as compiler diagnostics: an invalid conversion is
// refused before an expression is built, and a qualifier on a function type is
// dropped while the type is built, so no syntax tree node holds it.
class Misra25Diagnostics final : public clang::DiagnosticConsumer {
public:
    // CompileError (CP 9.13f) is the first error of one translation unit.
    struct CompileError {
        std::string file; // as clang names it; empty when it has no place
        unsigned line = 0;
        unsigned column = 0;
        std::string message;
    };

    std::weak_ptr<Misra25PPState> state;
    std::vector<CompileError> compileErrors;
    void BeginSourceFile(const clang::LangOptions &langOpts,
                         const clang::Preprocessor *pp) override;
    void HandleDiagnostic(clang::DiagnosticsEngine::Level level,
                          const clang::Diagnostic &info) override;

private:
    bool unitHasError_ = false;
};

// pinJudgedDiagnostics (CP 8.24) keeps the warnings a rule is built on switched
// on from loc onward, whatever a diagnostic pragma in the code under test says.
void pinJudgedDiagnostics(clang::DiagnosticsEngine &diags, clang::SourceLocation loc);

// normalizeComplianceTier maps a manifest compliance profile or explicit tier
// flag ("tier0".."tier3", "portable", "c89_lp64", "c99_strict", "gnu11_linux",
// "cxx17_strict", etc.) to a canonical tier token. Empty defaults to "tier0".
std::string normalizeComplianceTier(const std::string &compliance);

// BannedFacility is one row of the banned-library table (CP 8.20, Q39): a
// standard library function, header or macro Tartarus rejects, the rule that
// reports it, the MISRA C:2025 guideline it serves ("" for a Tartarus-only
// ban), and its replacement: a core/ symbol and the header declaring it, which
// internal/diag/replacements.go must list identically (replacement_test.go
// checks it), or a docs/misra/mechanisms.json id and its example directory
// (three names only, CP 8.36), or "" with a method in words when the replacement is pending
// (internal/diag/replacement_gaps.json). CHAR_DATA rows are calls banned only
// when an argument is plain-char data or a string literal; tier0_only rows
// apply to Tier 0 alone.
struct BannedFacility {
    enum Kind { FUNCTION, HEADER, MACRO, CHAR_DATA };
    const char *name;
    Kind kind;
    const char *rule;
    const char *guideline;
    const char *replacement;
    const char *header;
    const char *method;
    bool tier0_only;
};

// findBannedFacility returns the table row for name of the given kind, or null.
const BannedFacility *findBannedFacility(const std::string &name, BannedFacility::Kind kind);

// bannedFacilityHint renders a row's hint: the method in words and the
// replacement symbol with its header.
std::string bannedFacilityHint(const BannedFacility &row);

// bannedFacilityGuideline renders " (MISRA C:2025 Rule N)" or "".
std::string bannedFacilityGuideline(const BannedFacility &row);

// originSystemHeader (CP 8.21) walks the include chain upward from the file
// that holds loc and returns the first header whose name, as an #include
// writes it ("stdio.h", "sys/stat.h"), is a stdio, time or OS header; "" when
// none is. FILE is declared in bits/types/FILE.h, but its origin is
// stdio.h; pid_t reached through <stdlib.h> still comes from <sys/types.h>.
// cache, keyed by file, saves the walk for names declared in the same file.
std::string originSystemHeader(const clang::SourceManager &SM, clang::SourceLocation loc,
                               std::map<unsigned, std::string> *cache = nullptr);

// isBareTierFlag returns true when compliance is one of the CLI tier aliases
// ("tier0", "tier1", "tier2", "tier3") rather than a schema_version 2 profile.
bool isBareTierFlag(const std::string &compliance);

// detectDialect classifies Clang's active LangOptions into one of:
// "c89", "c99", "c11", "c17", "c23", "cxx17", "cxx20", "cxx23".
std::string detectDialect(const clang::LangOptions &langOpts);

// ruleApplies decides whether a rule runs for the given normalized compliance
// tier and detected dialect.
bool ruleApplies(const Misra25Rule &rule,
                 const std::string &complianceTier,
                 const std::string &dialect);

// Essential type model (CP 8.22, D17), in Tartarus's own words. Every value
// belongs to one category; the category of an operand is the one it had
// before C's implicit promotions and arithmetic conversions, and an explicit
// cast gives the category of the type it names.
//   Boolean    results of comparisons, && || and !; the configured Boolean
//              typedef t_bool at any typedef depth; its constants T_TRUE and
//              T_FALSE; _Bool
//   Character  plain char objects and character constants ('a')
//   Signed     signed char, short, int, long (and their sized typedefs);
//              constants of an enum with neither tag nor typedef name
//   Unsigned   the unsigned integer types; sizeof results
//   Enum       objects and constants of an enum with a tag or typedef name
//   Floating   float, double, long double
//   Other      pointers, arrays, structs, unions, void
// Rules 10.2, 10.5 and 14.1 use it; later essential-type rules reuse it.
enum class EssentialCategory { Boolean, Character, Signed, Unsigned, Enum, Floating, Other };

struct EssentialType {
    EssentialCategory category = EssentialCategory::Other;
    const clang::EnumDecl *enumDecl = nullptr; // canonical declaration, Enum only

    bool operator==(const EssentialType &other) const {
        return category == other.category && enumDecl == other.enumDecl;
    }
    bool operator!=(const EssentialType &other) const { return !(*this == other); }
    bool isInteger() const {
        return category == EssentialCategory::Signed || category == EssentialCategory::Unsigned;
    }
};

// essentialTypeOfType classifies a declared type (typedef sugar is read for
// the Boolean typedef).
EssentialType essentialTypeOfType(clang::QualType type);

// essentialType classifies an expression by the model above.
EssentialType essentialType(const clang::Expr *expr);

// essentialCategoryName names a category for messages ("Boolean", "enum").
const char *essentialCategoryName(EssentialCategory category);

struct PointerTest {
    const clang::Expr *operand;
    const clang::UnaryOperator *negation;
};

struct DiscardedCall {
    const clang::CallExpr *call;
    const clang::Expr *outer;
};

struct Misra25Ctx {
    clang::ASTContext &ast;
    const LintConfig &cfg;
    std::vector<LintDiagnostic> &diags;
    CrossTUState &crossTU;
    const Misra25PPState &ppState;
    std::string dialect;
    std::string complianceTier;
    std::vector<const clang::FunctionDecl *> functions;
    const std::vector<const clang::NamedDecl *> &names;
    const std::vector<const clang::FieldDecl *> &bitFields;
    const std::vector<const clang::UnaryExprOrTypeTraitExpr *> &sizeofExprs;
    const std::vector<PointerTest> &pointerTests;
    const std::vector<DiscardedCall> &discardedCalls;

    bool locInSlice(clang::SourceLocation loc, bool skipTestFiles = false) const;

    // makeLintFix translates a Clang CharSourceRange into a 1-based LintFix.
    // Returns false if the range is invalid or outside the slice.
    bool makeLintFix(clang::CharSourceRange range,
                     const std::string &replacement,
                     const std::string &applicability,
                     const std::string &id,
                     LintFix &out) const;

    // makeFixFromHint translates a Clang FixItHint into a 1-based LintFix.
    bool makeFixFromHint(const clang::FixItHint &hint,
                         const std::string &applicability,
                         const std::string &id,
                         LintFix &out) const;

    void addM25Diag(const std::string &ruleId,
                    clang::SourceLocation loc,
                    const std::string &msg,
                    const std::string &hint,
                    const std::vector<LintFix> &fixes = {});
};

// Misra25PPCallbacks captures preprocessor events for the MISRA 2025 engine.
class Misra25PPCallbacks : public clang::PPCallbacks {
public:
    Misra25PPCallbacks(clang::Preprocessor &pp,
                       const LintConfig &cfg,
                       std::vector<LintDiagnostic> &diags,
                       std::shared_ptr<Misra25PPState> state);

    void MacroDefined(const clang::Token &macroNameTok,
                      const clang::MacroDirective *md) override;

    void MacroUndefined(const clang::Token &macroNameTok,
                        const clang::MacroDefinition &md,
                        const clang::MacroDirective *undef) override;

    void InclusionDirective(clang::SourceLocation hashLoc,
                            const clang::Token &includeTok,
                            llvm::StringRef fileName,
                            bool isAngled,
                            clang::CharSourceRange filenameRange,
                            clang::OptionalFileEntryRef file,
                            llvm::StringRef searchPath,
                            llvm::StringRef relativePath,
                            const clang::Module *suggestedModule,
                            bool moduleImported,
                            clang::SrcMgr::CharacteristicKind fileType) override;

    void MacroExpands(const clang::Token &macroNameTok,
                      const clang::MacroDefinition &md,
                      clang::SourceRange range,
                      const clang::MacroArgs *args) override;

    void If(clang::SourceLocation loc, clang::SourceRange condition,
            ConditionValueKind value) override;
    void Elif(clang::SourceLocation loc, clang::SourceRange condition,
              ConditionValueKind value, clang::SourceLocation ifLoc) override;

    void FileChanged(clang::SourceLocation loc,
                     FileChangeReason reason,
                     clang::SrcMgr::CharacteristicKind fileType,
                     clang::FileID prevFile) override;

    void PragmaDiagnostic(clang::SourceLocation loc,
                          llvm::StringRef nameSpace,
                          clang::diag::Severity mapping,
                          llvm::StringRef group) override;

    void EndOfMainFile() override;

private:
    void noteMacroDirective(const clang::Token &macroNameTok);

    unsigned ConditionCounters_ = 0;
    clang::Preprocessor &PP_;
    const LintConfig &Cfg_;
    std::vector<LintDiagnostic> &Diags_;
    std::shared_ptr<Misra25PPState> State_;
};

// Misra25Visitor traverses the AST once to collect declarations and dispatches
// every applicable rule in the MISRA C:2025 rule table.
class Misra25Visitor : public clang::RecursiveASTVisitor<Misra25Visitor> {
public:
    Misra25Visitor(clang::ASTContext &ctx,
                   const LintConfig &cfg,
                   std::vector<LintDiagnostic> &diags,
                   CrossTUState &crossTU,
                   std::shared_ptr<Misra25PPState> ppState);

    bool VisitNamedDecl(clang::NamedDecl *decl);
    bool VisitFunctionDecl(clang::FunctionDecl *fd);

    bool VisitStmt(clang::Stmt *stmt);
    void runRules();

private:
    void collectDiscarded(const clang::Stmt *stmt);

    clang::ASTContext &Ctx_;
    const LintConfig &Cfg_;
    std::vector<LintDiagnostic> &Diags_;
    CrossTUState &CrossTU_;
    std::shared_ptr<Misra25PPState> PPState_;
    std::vector<const clang::FunctionDecl *> Functions_;
    std::vector<const clang::NamedDecl *> Names_;
    std::vector<const clang::FieldDecl *> BitFields_;
    std::vector<const clang::UnaryExprOrTypeTraitExpr *> SizeofExprs_;
    std::vector<PointerTest> PointerTests_;
    std::vector<DiscardedCall> DiscardedCalls_;
    std::unordered_set<const clang::CallExpr *> SeenDiscardedCalls_;
};

// reportUnusedObjects (CP 8.29, Rule 2.8) runs once, after the last translation
// unit: only then is it known that nothing uses an object.
void reportUnusedObjects(const ObjectIndex &objects, std::vector<LintDiagnostic> &diags);

} // namespace tartarus

#endif // TARTARUS_LINT_CHECKS_MISRA25_H

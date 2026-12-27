#ifndef TARTARUS_LINT_CHECKS_THREADS_H
#define TARTARUS_LINT_CHECKS_THREADS_H

#include "clang/AST/ASTContext.h"
#include "clang/AST/RecursiveASTVisitor.h"

#include "concurrency.h"
#include "json_out.h"

#include <map>
#include <set>
#include <string>
#include <tuple>
#include <vector>

namespace tartarus {

// Dir 5.3 (CP 9.13): facts-only collector for OS and t_os thread-creation API
// call sites and address-taken references across all C/C++ dialects and modes.
// Policy and cross-TU reachability live in Go (internal/gates/threadcreate.go).
bool isThreadCreationApiName(const std::string &Name);

class ThreadCreateSites {
public:
    ThreadCreateSites(clang::ASTContext &Ctx, const LintConfig &Cfg);

    void record(const std::string &callerId,
                const clang::FunctionDecl *callee,
                clang::SourceLocation loc,
                const char *kind);

    void write(const std::string &tuRel,
               const std::string &sanitizedTU,
               std::vector<LintDiagnostic> &diags) const;

private:
    struct Site {
        std::string callerId;
        std::string callee;
        std::string kind;
        std::string file;
        unsigned line = 0;
        unsigned column = 0;
    };

    clang::ASTContext &Ctx_;
    const LintConfig &Cfg_;
    std::vector<Site> Sites_;
    std::set<std::tuple<std::string, std::string, std::string, std::string, unsigned, unsigned>> Seen_;
};

// C11 thread rules (MISRA C:2025 Rules 21.26 and 22.11-22.20) are active
// only on C11 and C17 dialects (never on Tier 0 C89, C99, C23, or C++).
bool threadsRulesActive(const clang::ASTContext &Ctx, const LintConfig &Cfg);

// True if QT is a C11 <threads.h> thread or synchronization object type, or an
// array of them. A record with a mutex in it is shared state like any other
// (CP 9.17): its other members need the lock.
bool isC11ThreadOrSyncType(clang::QualType QT);

// True if QT is such a type or a record or array with one in it.
bool holdsC11SyncObject(clang::QualType QT);

// True if Name is a standard C11 <threads.h> mutex or condition-variable call
// whose arguments are synchronization primitives rather than shared data.
bool isC11SyncApiCallName(const std::string &Name);

// Match a direct acquisition compared to the target's thrd_success.
// On a match, successOnTrue selects the control-flow edge that owns the lock.
const clang::CallExpr *checkedAcquisition(const clang::Expr *condition, clang::ASTContext &ctx,
                                          bool &successOnTrue);

class ThreadsVisitor : public clang::RecursiveASTVisitor<ThreadsVisitor> {
public:
    ThreadsVisitor(clang::ASTContext &Ctx,
                   const LintConfig &Cfg,
                   std::vector<LintDiagnostic> &Diags,
                   const std::map<const clang::FunctionDecl *, LockSummary> &LockSummaries);

    void run();

    bool VisitFunctionDecl(clang::FunctionDecl *FD);
    bool VisitVarDecl(clang::VarDecl *VD);
    bool VisitUnaryExprOrTypeTraitExpr(clang::UnaryExprOrTypeTraitExpr *E);
    bool VisitMemberExpr(clang::MemberExpr *ME);
    bool VisitBinaryOperator(clang::BinaryOperator *BO);
    bool VisitCStyleCastExpr(clang::CStyleCastExpr *CE);
    bool VisitCallExpr(clang::CallExpr *CE);

private:
    clang::ASTContext &Ctx_;
    const LintConfig &Cfg_;
    std::vector<LintDiagnostic> &Diags_;
    const std::map<const clang::FunctionDecl *, LockSummary> &LockSummaries_;

    std::vector<const clang::FunctionDecl *> SliceFuncs_;
    std::set<std::tuple<std::string, std::string, unsigned, unsigned>> Reported_;

    bool locInSlice(clang::SourceLocation Loc) const;
    void addDiag(const std::string &RuleID,
                 clang::SourceLocation Loc,
                 const std::string &Msg,
                 const std::string &Hint, const char *Severity = "error");

    void checkThreadLifecycleAndDestroy();
};

} // namespace tartarus

#endif // TARTARUS_LINT_CHECKS_THREADS_H

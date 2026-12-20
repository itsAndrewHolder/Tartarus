#ifndef TARTARUS_LINT_CHECKS_THREADS_H
#define TARTARUS_LINT_CHECKS_THREADS_H

#include "clang/AST/ASTContext.h"
#include "clang/AST/RecursiveASTVisitor.h"

#include "concurrency.h"
#include "json_out.h"

#include <map>
#include <string>
#include <vector>

namespace tartarus {

// C11 thread rules (MISRA C:2025 Rules 21.26 and 22.11-22.20) are active
// only on C11 and C17 dialects (never on Tier 0 C89, C99, C23, or C++).
bool threadsRulesActive(const clang::ASTContext &Ctx, const LintConfig &Cfg);

// True if QT is (or contains, through typedefs/arrays/records) a C11
// <threads.h> thread or synchronization object type.
bool isC11ThreadOrSyncType(clang::QualType QT);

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

#ifndef TARTARUS_LINT_CHECKS_AST_H
#define TARTARUS_LINT_CHECKS_AST_H

#include "clang/AST/ASTContext.h"
#include "clang/AST/RecursiveASTVisitor.h"
#include "clang/Frontend/CompilerInstance.h"

#include "json_out.h"
#include "concurrency.h"

#include <cstdint>
#include <map>
#include <set>
#include <string>
#include <vector>

namespace tartarus {

class TartarusASTVisitor : public clang::RecursiveASTVisitor<TartarusASTVisitor> {
public:
    TartarusASTVisitor(clang::ASTContext &Ctx,
                       const LintConfig &Cfg,
                       std::vector<LintDiagnostic> &Diags,
                       CrossTUState &CrossTU);

    bool VisitFunctionDecl(clang::FunctionDecl *FD);
    bool VisitVarDecl(clang::VarDecl *VD);
    bool VisitFieldDecl(clang::FieldDecl *FD);
    bool VisitRecordDecl(clang::RecordDecl *RD);
    bool VisitTypedefDecl(clang::TypedefDecl *TD);
    bool VisitEnumConstantDecl(clang::EnumConstantDecl *ECD);
    bool VisitDeclRefExpr(clang::DeclRefExpr *DRE);
    bool VisitCallExpr(clang::CallExpr *CE);
    bool VisitConditionalOperator(clang::ConditionalOperator *CO);
    bool VisitCStyleCastExpr(clang::CStyleCastExpr *CE);
    bool VisitBinaryOperator(clang::BinaryOperator *BO);
    bool VisitForStmt(clang::ForStmt *FS);
    bool VisitWhileStmt(clang::WhileStmt *WS);
    bool VisitDoStmt(clang::DoStmt *DS);
    // T-L1-U64-OPAQUE (CP 6.6)
    bool VisitMemberExpr(clang::MemberExpr *ME);
    bool VisitOffsetOfExpr(clang::OffsetOfExpr *OE);
    bool VisitExplicitCastExpr(clang::ExplicitCastExpr *CE);
    bool VisitUnaryOperator(clang::UnaryOperator *UO);
    bool VisitRecoveryExpr(clang::RecoveryExpr *RE);
    bool VisitCXXOperatorCallExpr(clang::CXXOperatorCallExpr *OC);
    bool VisitUnaryExprOrTypeTraitExpr(clang::UnaryExprOrTypeTraitExpr *E);
    bool VisitInitListExpr(clang::InitListExpr *IL);

    void finalizeTranslationUnit();
    const std::map<const clang::FunctionDecl *, LockSummary> &lockSummaries() const {
        return Summaries_;
    }

private:
    clang::ASTContext &Ctx_;
    const LintConfig &Cfg_;
    std::vector<LintDiagnostic> &Diags_;
    CrossTUState &CrossTU_;

    // Call graph across TU for T-L1-NO-RECURSION
    std::map<const clang::FunctionDecl *, std::set<const clang::FunctionDecl *>> CallGraph_;
    std::vector<const clang::FunctionDecl *> SliceFuncs_;

    // Shared variables and lock order graph for T-L1-CONCURRENT-LOCK
    std::set<const clang::VarDecl *> SharedVars_;
    std::set<const clang::DeclRefExpr *> DirectCallees_;
    LockEdges LockOrderEdges_;
    std::map<std::pair<MutexId, MutexId>, clang::SourceLocation> LockEdgeAt_; // CP 9.13h
    std::vector<LockOrderEdgeRecord> LockOrderRecords_;
    std::vector<std::string> LockOrderNotes_;
    std::map<const clang::FunctionDecl *, LockSummary> Summaries_;
    LockSummary *Building_ = nullptr;
    void buildSummaries();
    void recordLockOrderEdge(const MutexId &from, const MutexId &to,
                             const clang::FunctionDecl *fn, clang::SourceLocation loc);
    void writeLockOrderJSON();

    void noteAllocator(const clang::FunctionDecl *FD, clang::SourceLocation loc);
    void noteBooleanAssertArgument(clang::SourceLocation loc, const clang::Expr *arg,
                                   llvm::StringRef macro);
    bool locInSlice(clang::SourceLocation Loc, bool skipTestFiles = false) const;
    std::string getFileForLoc(clang::SourceLocation Loc) const;
    void addDiag(const std::string &RuleID,
                 clang::SourceLocation Loc,
                 const std::string &Msg,
                 const std::string &Hint);

    unsigned countLogicalLines(clang::SourceRange Range) const;
    unsigned computeComplexity(const clang::Stmt *S) const;
    unsigned pointerDepth(clang::QualType QT) const;
    bool containsAssertCall(const clang::Stmt *S) const;
    uint64_t sumLocalStackBytes(const clang::Stmt *S) const;
    bool hasNearbySafetyComment(clang::SourceLocation Loc) const;
    bool hasDocCommentAbove(clang::SourceLocation Loc) const;
    bool isDeclaredInTartarusRuntime(const clang::FunctionDecl *FD) const;
    void checkGotoPolicy(const clang::FunctionDecl *FD);
    bool u64RuleApplies(clang::SourceLocation Loc) const;
    void addU64Diag(clang::SourceLocation Loc, const std::string &Msg);
    void checkU64Binary(const clang::BinaryOperator *BO);
    void checkF64Binary(const clang::BinaryOperator *BO);
    void checkLoopBounds(const clang::Stmt *LoopStmt,
                         const clang::Expr *Cond,
                         const clang::Stmt *Inc,
                         const clang::Stmt *Body);
    void collectCallGraph(const clang::FunctionDecl *Caller, const clang::Stmt *S);
    void checkLockDiscipline(const clang::FunctionDecl *FD);
    void walkLockStmt(const clang::FunctionDecl *FD,
                      const clang::Stmt *S,
                      HeldLocksList &HeldLocks,
                      bool &AlwaysReturns);
    void applyLockCalls(const clang::FunctionDecl *, const clang::Stmt *, HeldLocksList &);
    const clang::Expr *atomicWordArgument(const clang::Expr *arg) const;
    bool readsAtomicWord(const clang::Stmt *S, const clang::Expr *word) const;
    void checkOrderedOperation(const clang::FunctionDecl *FD, llvm::ArrayRef<const clang::Expr *> Args,
                               const clang::Expr *Target, bool Exchange);
    bool isMutexVarDecl(const clang::VarDecl *VD) const;
    void checkExprForUnlockedShared(const clang::FunctionDecl *FD,
                                    const clang::Stmt *S,
                                    const HeldLocksList &HeldLocks);
};

} // namespace tartarus

#endif // TARTARUS_LINT_CHECKS_AST_H

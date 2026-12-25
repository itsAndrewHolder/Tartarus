#ifndef TARTARUS_LINT_CHECKS_ATOMICS_H
#define TARTARUS_LINT_CHECKS_ATOMICS_H

#include "clang/AST/ASTContext.h"
#include "clang/AST/RecursiveASTVisitor.h"

#include "json_out.h"

#include <set>
#include <string>
#include <tuple>
#include <utility>
#include <vector>

namespace tartarus {

// CP 9.6 (Q26): weak memory in v0.4.0 is handled statically plus a stated
// limitation (`tartarus audit` prints it). One classifier finds every atomic
// site (the t_atomic_u32 API, C11 <stdatomic.h> and compiler atomic builtins)
// and the memory order it names; three rules read it:
//   T-L1-ATOMIC-ORDER-EXPLICIT  a t_atomic_u32 operation names its order: no
//                               unsuffixed name, no unsuffixed forwarding
//                               wrapper, no call through a function pointer
//   T-L1-RELAXED-PUBLISH        a store or read-modify-write without release
//                               order may not follow a non-atomic write to
//                               shared data in the same function when some
//                               translation unit reads the flag with acquire
//   T-L1-MISRA-21-25            C11/C17: atomic operations use sequentially
//                               consistent order only (Rule 21.25)
enum class AtomicOrder { None, Relaxed, Acquire, Release, AcqRel, SeqCst, Unknown };

enum class AtomicKind { Init, Load, Store, Rmw, Fence, Other };

// A RELAXED-PUBLISH candidate waits until every translation unit of the slice
// has been parsed: the acquiring reader may live in another file.
struct AtomicsCrossTU {
    std::set<std::string> acquireFlags;
    std::vector<std::pair<std::string, LintDiagnostic>> relaxedStores;
};

// True for an operation of core/t_atomic on a t_atomic_u32 that names its
// memory order. False for init, which is not atomic, for an operation without
// an order, and for a function of the slice itself that only has such a name.
bool isOrderedTAtomicCall(const clang::FunctionDecl *Callee, const clang::SourceManager &SM,
                          const LintConfig &Cfg);

// True when an object of type T has an address in it. An incomplete type counts.
bool holdsPointer(clang::QualType T);

// The address that a C11 atomic operation works on when each of its orders is a
// constant acquire, release, acq_rel or seq_cst that the operation can have
// (CP 9.13l), or null: relaxed, consume, an order that is computed, atomic_init,
// which is not atomic, and an object that holds an address. Only the operation itself counts, never a
// function that has the name of one.
const clang::Expr *orderedC11Object(const clang::AtomicExpr *AE, const clang::ASTContext &Ctx);

// Report every pending relaxed store whose flag some translation unit reads
// with acquire order.
void reportRelaxedPublish(const AtomicsCrossTU &Cross, std::vector<LintDiagnostic> &Diags);

class AtomicsVisitor : public clang::RecursiveASTVisitor<AtomicsVisitor> {
public:
    AtomicsVisitor(clang::ASTContext &Ctx,
                   const LintConfig &Cfg,
                   std::vector<LintDiagnostic> &Diags,
                   AtomicsCrossTU &Cross,
                   const std::vector<clang::SourceLocation> &AtomicVoidLocations);

    void run();

    bool VisitFunctionDecl(clang::FunctionDecl *FD);
    bool VisitDeclRefExpr(clang::DeclRefExpr *DRE);
    bool VisitCallExpr(clang::CallExpr *CE);
    bool VisitMemberExpr(clang::MemberExpr *ME);
    bool VisitAtomicExpr(clang::AtomicExpr *AE);

private:
    clang::ASTContext &Ctx_;
    const LintConfig &Cfg_;
    std::vector<LintDiagnostic> &Diags_;
    AtomicsCrossTU &Cross_;
    // Owned by the translation unit's shared Misra25PPState.
    const std::vector<clang::SourceLocation> &AtomicVoidLocations_;
    bool misraActive_ = false;
    std::set<std::tuple<std::string, std::string, unsigned, unsigned, std::string>> Reported_;

    bool locInSlice(clang::SourceLocation Loc) const;
    bool makeDiag(const std::string &RuleID, clang::SourceLocation Loc,
                  const std::string &Msg, const std::string &Hint, LintDiagnostic &Out);
    void addDiag(const std::string &RuleID, clang::SourceLocation Loc,
                 const std::string &Msg, const std::string &Hint);

    void checkForwardingWrapper(const clang::FunctionDecl *FD);
    void scanPublication(const clang::FunctionDecl *FD);
    void checkSeqCst(const clang::Expr *Order, clang::SourceLocation Loc, const std::string &What);
};

} // namespace tartarus

#endif // TARTARUS_LINT_CHECKS_ATOMICS_H

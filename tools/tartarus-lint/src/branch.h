#ifndef TARTARUS_LINT_BRANCH_H
#define TARTARUS_LINT_BRANCH_H

#include "clang/AST/Expr.h"
#include "clang/AST/Stmt.h"
#include "clang/Analysis/CFG.h"
#include "llvm/Support/Casting.h"

namespace tartarus {

// lastCondition (CP 9.17) is the expression that decides where a block goes on,
// or null. CFGBlock::getLastCondition() takes the last statement of a block with
// two ways out for an expression without looking. Before an `asm goto` it can be
// any statement, and the lint crashed.
inline const clang::Expr *lastCondition(const clang::CFGBlock &Block) {
    if (Block.empty() || llvm::isa_and_nonnull<clang::AsmStmt>(Block.getTerminatorStmt())) {
        return nullptr;
    }
    const auto Last = Block.rbegin()->getAs<clang::CFGStmt>();
    return Last && llvm::isa<clang::Expr>(Last->getStmt()) ? Block.getLastCondition() : nullptr;
}

} // namespace tartarus

#endif

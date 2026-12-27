#ifndef TARTARUS_LINT_CHECKS_STATE_H
#define TARTARUS_LINT_CHECKS_STATE_H

#include "clang/AST/Decl.h"
#include "clang/Basic/SourceLocation.h"

#include <set>
#include <string>

namespace tartarus {

struct CrossTUState;
struct LintConfig;
struct Misra25Ctx;

// ownerOf says whether a function is the system's: one of its declarations is
// in a header of the system. UNKNOWN: the code declares it by hand, and another
// file of the slice may define it (CrossTUState::perhaps_system).
enum class Owner { SYSTEM, SLICE, UNKNOWN };
Owner ownerOf(const clang::FunctionDecl *fd, const LintConfig &cfg);

// isFilled says whether one of the arguments is written to, when every file is read.
bool isFilled(const CrossTUState &state, const std::set<std::string> &arguments);

// Defined in checks_misra25.cpp, beside the rule it asks about.
bool osConfineReports(Misra25Ctx &ctx, const clang::FunctionDecl *fd, clang::SourceLocation loc);

// T-L1-NONREENTRANT (CP 9.18): a function of the system that keeps hidden
// state, and a function that hands out static memory which a later call writes.
void checkNonreentrant(Misra25Ctx &ctx);

} // namespace tartarus

#endif // TARTARUS_LINT_CHECKS_STATE_H

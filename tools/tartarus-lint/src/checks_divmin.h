#ifndef TARTARUS_LINT_CHECKS_DIVMIN_H
#define TARTARUS_LINT_CHECKS_DIVMIN_H

namespace tartarus {

struct Misra25Ctx;

// T-L1-DIV-INT-MIN (CP 9.19): a division, a remainder, a negation or an absolute
// value that can overflow because the smallest number has no positive one.
void checkDivIntMin(Misra25Ctx &ctx);

} // namespace tartarus

#endif // TARTARUS_LINT_CHECKS_DIVMIN_H

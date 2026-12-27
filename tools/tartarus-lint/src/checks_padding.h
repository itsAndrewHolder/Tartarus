#ifndef TARTARUS_LINT_CHECKS_PADDING_H
#define TARTARUS_LINT_CHECKS_PADDING_H

namespace tartarus {

struct Misra25Ctx;

// T-L1-PADDING-LEAK (CP 9.17): the bytes of an object that no member holds
// leave the program, or decide whether two equal records look equal.
void checkPaddingLeak(Misra25Ctx &ctx);

// T-L1-OLD-BYTES (CP 9.17): bytes that nothing has written leave the program.
void checkOldBytes(Misra25Ctx &ctx);

} // namespace tartarus

#endif // TARTARUS_LINT_CHECKS_PADDING_H

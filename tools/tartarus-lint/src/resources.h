#ifndef TARTARUS_LINT_RESOURCES_H
#define TARTARUS_LINT_RESOURCES_H

namespace tartarus {

struct Misra25Ctx;

// T-M25-D4-13 (Dir 4.13, CP 8.21a and 9.16): what a declared acquirer hands
// out is given back once on every path, and not used afterwards.
void checkResourcePairs(Misra25Ctx &ctx);

// T-L1-RESOURCE-UNDECLARED (CP 9.16): a public header that offers a function
// which takes something back names it in a @tartarus-resource declaration.
void checkResourceNames(Misra25Ctx &ctx);

} // namespace tartarus

#endif // TARTARUS_LINT_RESOURCES_H

#ifndef TARTARUS_EXPORTS_H
#define TARTARUS_EXPORTS_H

#include "clang/Tooling/CompilationDatabase.h"

#include <string>
#include <vector>

namespace tartarus {

// runExports (CP 9.13l) prints what L5-cbmc needs to call a function with every
// input: each function that a header among paths declares ("declared"), and of
// each function that a source defines ("defined") the assertions at its start
// that speak only of its own parameters and what it does with a pointer. It
// states facts; internal/gates/everyinput.go decides. Returns the exit code.
int runExports(const clang::tooling::CompilationDatabase &Compilations,
               const std::vector<std::string> &Paths);

} // namespace tartarus

#endif

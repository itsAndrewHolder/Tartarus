#ifndef TARTARUS_LINT_STACKGRAPH_H
#define TARTARUS_LINT_STACKGRAPH_H

#include "json_out.h"

#include <cstdint>
#include <vector>

namespace clang {
class ASTContext;
}

namespace tartarus {

// CP 9.10: conservative per-call stack overhead (return address and saved
// registers) added to each function's local frame size.
static constexpr uint64_t kStackCallOverheadBytes = 32U;

// Emits <cfg.outdir>/stackgraph.<sanitized_tu>.json for the main translation
// unit: per-function frame bytes, VLA flag, direct callee ids, indirect call
// canonical signatures, and the slice's address-taken function references.
void runStackGraphPass(clang::ASTContext &ctx, const LintConfig &cfg,
                       std::vector<LintDiagnostic> &diags);

} // namespace tartarus

#endif // TARTARUS_LINT_STACKGRAPH_H

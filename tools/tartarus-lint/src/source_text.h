#pragma once

#include "json_out.h"

#include <string>
#include <vector>

namespace tartarus {

// checkSourceText (CP 9.15) asks whether a person and a compiler read the same in
// a file. The rules hold for every tier, language and kind of file, quarantine
// included:
//   T-L1-UNICODE-BIDI  no character that shows as nothing or moves other text;
//   T-L1-TEXT-UTF8     every byte belongs to a character;
//   T-L1-TEXT-ASCII    only ASCII outside comments and quoted text.
// Returns false, with a T-LINT-ERROR, for a file that it could not read.
bool checkSourceText(const std::string &AbsPath,
                     const LintConfig &Cfg,
                     std::vector<LintDiagnostic> &Diags);

} // namespace tartarus

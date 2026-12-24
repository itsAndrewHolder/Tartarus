#ifndef TARTARUS_LINT_SLICE_LOC_H
#define TARTARUS_LINT_SLICE_LOC_H

#include "json_out.h"

#include "clang/Basic/SourceManager.h"

namespace tartarus {

// sliceLoc (CP 9.13i) is the place at which a finding in the slice is shown, or
// an invalid one for code of another file. The real file decides whose code it
// is: a #line can name any file. The name that a #line gives is shown when it
// lies in the slice, as a generator's input does.
inline clang::PresumedLoc sliceLoc(const clang::SourceManager &SM, clang::SourceLocation Loc,
                                   const LintConfig &Cfg) {
    if (Loc.isInvalid() || !isPathInSlice(SM.getFilename(Loc).str(), Cfg)) {
        return clang::PresumedLoc();
    }
    const clang::PresumedLoc Shown = SM.getPresumedLoc(Loc);
    if (Shown.isValid() && isPathInSlice(Shown.getFilename(), Cfg)) {
        return Shown;
    }
    return SM.getPresumedLoc(Loc, false);
}

} // namespace tartarus

#endif

#ifndef TARTARUS_LINT_CHECKS_PP_H
#define TARTARUS_LINT_CHECKS_PP_H

#include "clang/Basic/SourceManager.h"
#include "clang/Lex/PPCallbacks.h"
#include "clang/Lex/Preprocessor.h"

#include "json_out.h"

#include <set>
#include <string>
#include <vector>

namespace tartarus {

class TartarusPPCallbacks : public clang::PPCallbacks {
public:
    TartarusPPCallbacks(clang::Preprocessor &PP,
                        const LintConfig &Cfg,
                        std::vector<LintDiagnostic> &Diags);

    void MacroDefined(const clang::Token &MacroNameTok,
                      const clang::MacroDirective *MD) override;

    void MacroUndefined(const clang::Token &MacroNameTok,
                        const clang::MacroDefinition &MD,
                        const clang::MacroDirective *Undef) override;

    void PragmaDirective(clang::SourceLocation Loc,
                         clang::PragmaIntroducerKind Introducer) override;

    void FileChanged(clang::SourceLocation Loc,
                     FileChangeReason Reason,
                     clang::SrcMgr::CharacteristicKind FileType,
                     clang::FileID PrevFID) override;

    void EndOfMainFile() override;

private:
    clang::Preprocessor &PP_;
    const LintConfig &Cfg_;
    std::vector<LintDiagnostic> &Diags_;
    std::set<std::string> SeenHeaders_;
    std::set<std::string> SeenSliceFiles_;

    void addDiag(const std::string &RuleID,
                 clang::SourceLocation Loc,
                 const std::string &Msg,
                 const std::string &Hint);
    void checkHeaderPolyglot(const std::string &AbsPath, const std::string &RelPath);
    void checkFileHygiene(const std::string &AbsPath, const std::string &RelPath);
};

} // namespace tartarus

#endif // TARTARUS_LINT_CHECKS_PP_H

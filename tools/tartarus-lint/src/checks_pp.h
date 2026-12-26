#ifndef TARTARUS_LINT_CHECKS_PP_H
#define TARTARUS_LINT_CHECKS_PP_H

#include "clang/Basic/SourceManager.h"
#include "clang/Lex/PPCallbacks.h"
#include "clang/Lex/Pragma.h"
#include "clang/Lex/Preprocessor.h"

#include "json_out.h"

#include <map>
#include <set>
#include <string>
#include <vector>

namespace tartarus {

// Maps the token immediately after each standalone hot comment to the marker line.
std::map<unsigned, unsigned> findHotMarkers(const clang::SourceManager &SM,
                                           const clang::LangOptions &Lang);

class TartarusPPCallbacks : public clang::PPCallbacks {
public:
    TartarusPPCallbacks(clang::Preprocessor &PP,
                        const LintConfig &Cfg,
                        std::vector<LintDiagnostic> &Diags);

    void MacroDefined(const clang::Token &MacroNameTok,
                      const clang::MacroDirective *MD) override;

    void FileChanged(clang::SourceLocation Loc,
                     FileChangeReason Reason,
                     clang::SrcMgr::CharacteristicKind FileType,
                     clang::FileID PrevFID) override;

    // CP 8.20: banned headers (T-L1-BANNED-HEADER) by the name as written.
    void InclusionDirective(clang::SourceLocation HashLoc,
                            const clang::Token &IncludeTok,
                            llvm::StringRef FileName,
                            bool IsAngled,
                            clang::CharSourceRange FilenameRange,
                            clang::OptionalFileEntryRef File,
                            llvm::StringRef SearchPath,
                            llvm::StringRef RelativePath,
                            const clang::Module *SuggestedModule,
                            bool ModuleImported,
                            clang::SrcMgr::CharacteristicKind FileType) override;

    // CP 8.20: banned library macros (va_start, setjmp, ...).
    void MacroExpands(const clang::Token &MacroNameTok,
                      const clang::MacroDefinition &MD,
                      clang::SourceRange Range,
                      const clang::MacroArgs *Args) override;

    // CP 9.13m: a pragma that silences a compiler and does not show in the text.
    void PragmaDirective(clang::SourceLocation Loc,
                         clang::PragmaIntroducerKind Introducer) override;

    void EndOfMainFile() override;

private:
    clang::Preprocessor &PP_;
    const LintConfig &Cfg_;
    std::vector<LintDiagnostic> &Diags_;
    std::set<std::string> SeenHeaders_;
    std::set<std::string> SeenSliceFiles_;
    // CP 9.15: every file of the slice that the preprocessor entered, whatever
    // its name ends with: also one that only a macro names (#include P_H).
    std::set<std::string> SeenTexts_;
    // CP 5.12: files under T-L1-PP-ALLOWLIST (Tier 0 slice files and
    // Tartarus-owned files outside the slice), and their valueless #defines.
    std::set<std::string> PPAllowFiles_;

    bool ppAllowlistApplies(const std::string &file) const;
    bool objMacroRuleApplies(const std::string &file) const;
    void checkDirectiveAllowlist(const std::string &AbsPath);
    void addPPDiag(const std::string &file, unsigned line, const std::string &Msg);

    void addDiag(const std::string &RuleID,
                 clang::SourceLocation Loc,
                 const std::string &Msg,
                 const std::string &Hint);
    bool checkStampV2(const std::string &content, const std::string &RelPath);
    void checkFileWithPcheck(const std::string &AbsPath,
                             const std::string &RelPath,
                             bool IsHeader);
};

} // namespace tartarus

#endif // TARTARUS_LINT_CHECKS_PP_H

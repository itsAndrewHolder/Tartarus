#include "checks_pp.h"
#include "t_pcheck.h"

#include "clang/Lex/MacroInfo.h"

#include <fstream>
#include <sstream>

namespace tartarus {

TartarusPPCallbacks::TartarusPPCallbacks(clang::Preprocessor &PP,
                                         const LintConfig &Cfg,
                                         std::vector<LintDiagnostic> &Diags)
    : PP_(PP), Cfg_(Cfg), Diags_(Diags) {}

void TartarusPPCallbacks::addDiag(const std::string &RuleID,
                                  clang::SourceLocation Loc,
                                  const std::string &Msg,
                                  const std::string &Hint) {
    clang::SourceManager &SM = PP_.getSourceManager();
    clang::PresumedLoc PL = SM.getPresumedLoc(SM.getSpellingLoc(Loc));
    if (PL.isInvalid()) {
        return;
    }
    std::string file = PL.getFilename();
    if (!isPathInSlice(file, Cfg_)) {
        return;
    }
    LintDiagnostic d;
    d.rule_id = RuleID;
    d.severity = "error";
    d.file = makeRelativeFile(file, Cfg_);
    d.line = PL.getLine();
    d.column = PL.getColumn();
    d.message = Msg;
    d.hint = Hint;
    Diags_.push_back(d);
}

void TartarusPPCallbacks::MacroDefined(const clang::Token &MacroNameTok,
                                       const clang::MacroDirective *MD) {
    if (Cfg_.quarantine || !MD) {
        return;
    }
    const clang::MacroInfo *MI = MD->getMacroInfo();
    if (!MI) {
        return;
    }
    clang::SourceManager &SM = PP_.getSourceManager();
    clang::SourceLocation Loc = MD->getLocation();
    std::string file = SM.getFilename(SM.getSpellingLoc(Loc)).str();
    if (!isPathInSlice(file, Cfg_)) {
        return;
    }

    std::string name = MacroNameTok.getIdentifierInfo()
                           ? MacroNameTok.getIdentifierInfo()->getName().str()
                           : "<macro>";
    if (MI->isFunctionLike()) {
        addDiag("T-L1-NO-FN-MACRO", Loc,
                "Function-like macro '" + name + "' is forbidden in Tartarus C89 slices.",
                "Replace with a typed static/public C89 function or use T_ASSERT / T_STATIC_ASSERT.");
        return;
    }
    for (const clang::Token &Tok : MI->tokens()) {
        if (Tok.is(clang::tok::hash) || Tok.is(clang::tok::hashhash)) {
            addDiag("T-L1-NO-FN-MACRO", Loc,
                    "Preprocessor stringification/token-pasting in macro '" + name + "' is forbidden.",
                    "Use plain C89 functions or simple constant literals instead.");
            return;
        }
    }
}

void TartarusPPCallbacks::FileChanged(clang::SourceLocation Loc,
                                      FileChangeReason Reason,
                                      clang::SrcMgr::CharacteristicKind FileType,
                                      clang::FileID PrevFID) {
    (void)FileType;
    (void)PrevFID;
    if (Reason != EnterFile) {
        return;
    }
    clang::SourceManager &SM = PP_.getSourceManager();
    clang::SourceLocation SpellLoc = SM.getSpellingLoc(Loc);
    std::string file = SM.getFilename(SpellLoc).str();
    if (file.empty()) {
        return;
    }

    // Detect #include <signal.h> initiated from inside --slice-dir.
    if (!Cfg_.quarantine && file.size() >= 8 && file.substr(file.size() - 8) == "signal.h") {
        clang::FileID FID = SM.getFileID(SpellLoc);
        clang::SourceLocation IncLoc = SM.getIncludeLoc(FID);
        if (IncLoc.isValid()) {
            std::string incFile = SM.getFilename(SM.getSpellingLoc(IncLoc)).str();
            if (isPathInSlice(incFile, Cfg_)) {
                addDiag("T-L1-NO-SIGNAL", IncLoc,
                        "Including <signal.h> is forbidden under Tartarus Layer 1 rules.",
                        "Use explicit error returns and deterministic control flow instead of signals.");
            }
        }
    }

    if (isPathInSlice(file, Cfg_)) {
        if (file.size() >= 2 &&
            (file.substr(file.size() - 2) == ".c" || file.substr(file.size() - 2) == ".h")) {
            SeenSliceFiles_.insert(file);
        }
        if (!isTestFile(file, Cfg_) && file.size() >= 2 &&
            file.substr(file.size() - 2) == ".h") {
            SeenHeaders_.insert(file);
        }
    }
}

void TartarusPPCallbacks::checkFileWithPcheck(const std::string &AbsPath,
                                              const std::string &RelPath,
                                              bool IsHeader) {
    std::ifstream ifs(AbsPath, std::ios::binary);
    if (!ifs.is_open()) {
        return;
    }
    std::ostringstream ss;
    ss << ifs.rdbuf();
    std::string content = ss.str();

    std::vector<t_pcheck_finding_t> findings(256);
    t_pcheck_summary_t summary;
    t_i32 rc = t_pcheck_scan_file(
        reinterpret_cast<const t_u8 *>(content.data()),
        static_cast<t_u32>(content.size()),
        IsHeader ? T_TRUE : T_FALSE,
        findings.data(),
        static_cast<t_u32>(findings.size()),
        &summary);
    if (rc != static_cast<t_i32>(T_PCHECK_OK)) {
        return;
    }

    for (t_u32 i = 0; i < summary.finding_count; ++i) {
        const t_pcheck_finding_t &f = findings[i];
        if (Cfg_.quarantine) {
            if (f.kind != static_cast<t_u32>(T_PCHECK_KIND_HEADER_GUARD) &&
                f.kind != static_cast<t_u32>(T_PCHECK_KIND_HEADER_EXTERN_C) &&
                f.kind != static_cast<t_u32>(T_PCHECK_KIND_PRAGMA_ONCE)) {
                continue;
            }
        }
        LintDiagnostic d;
        d.severity = "error";
        d.file = RelPath;
        d.line = f.line;
        d.column = f.column;

        switch (f.kind) {
        case T_PCHECK_KIND_PROVENANCE_STAMP:
            d.rule_id = "T-L1-PROVENANCE-STAMP";
            d.message = "File is missing required Tartarus provenance stamp on line 1.";
            d.hint = "Add line 1: /* @tartarus-file version=0.3.0 schema=1 env=" +
                     Cfg_.env + " mem=" + Cfg_.memory + " */";
            break;
        case T_PCHECK_KIND_LINE_LEN:
            d.rule_id = "T-L1-LINE-LEN";
            d.message = "Line exceeds 100-column limit (" +
                        std::to_string(f.value) + " columns).";
            d.hint = "Wrap expressions, declarations, or string literals to <= 100 columns.";
            break;
        case T_PCHECK_KIND_PRAGMA_PACK:
            d.rule_id = "T-L1-NO-BITFIELD-PACK";
            d.message = "#pragma pack is forbidden; structs must rely on natural portable alignment.";
            d.hint = "Order struct fields from largest to smallest alignment instead of packing.";
            break;
        case T_PCHECK_KIND_PRAGMA_ONCE:
            d.rule_id = "T-L1-HEADER-POLYGLOT";
            d.message = "Header uses #pragma once, which is not strict C89.";
            d.hint = "Use #ifndef GUARD_H / #define GUARD_H / #endif include guards.";
            break;
        case T_PCHECK_KIND_UNDEF:
            d.rule_id = "T-L1-NO-FN-MACRO";
            d.message = "#undef is forbidden in Tartarus C89 slices.";
            d.hint = "Remove #undef and avoid redefining preprocessor symbols.";
            break;
        case T_PCHECK_KIND_HEADER_GUARD:
            d.rule_id = "T-L1-HEADER-POLYGLOT";
            d.message = "Header is missing standard #ifndef / #define / #endif include guards.";
            d.hint = "Wrap header contents in #ifndef HEADER_H / #define HEADER_H ... #endif.";
            break;
        case T_PCHECK_KIND_HEADER_EXTERN_C:
            d.rule_id = "T-L1-HEADER-POLYGLOT";
            d.message = "Header is missing #ifdef __cplusplus extern \"C\" polyglot guards.";
            d.hint = "Add #ifdef __cplusplus extern \"C\" { #endif around C declarations.";
            break;
        default:
            continue;
        }
        Diags_.push_back(d);
    }
}

void TartarusPPCallbacks::EndOfMainFile() {
    if (Cfg_.quarantine) {
        for (const std::string &hdr : SeenHeaders_) {
            checkFileWithPcheck(hdr, makeRelativeFile(hdr, Cfg_), true);
        }
        return;
    }
    for (const std::string &sf : SeenSliceFiles_) {
        bool isHdr = (SeenHeaders_.count(sf) > 0);
        checkFileWithPcheck(sf, makeRelativeFile(sf, Cfg_), isHdr);
    }
}

} // namespace tartarus

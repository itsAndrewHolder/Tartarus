#include "checks_pp.h"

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

void TartarusPPCallbacks::MacroUndefined(const clang::Token &MacroNameTok,
                                         const clang::MacroDefinition &MD,
                                         const clang::MacroDirective *Undef) {
    (void)MD;
    if (Cfg_.quarantine) {
        return;
    }
    clang::SourceLocation Loc = Undef ? Undef->getLocation() : MacroNameTok.getLocation();
    std::string name = MacroNameTok.getIdentifierInfo()
                           ? MacroNameTok.getIdentifierInfo()->getName().str()
                           : "<macro>";
    addDiag("T-L1-NO-FN-MACRO", Loc,
            "#undef '" + name + "' is forbidden in Tartarus C89 slices.",
            "Remove #undef and avoid redefining preprocessor symbols.");
}

void TartarusPPCallbacks::PragmaDirective(clang::SourceLocation Loc,
                                          clang::PragmaIntroducerKind Introducer) {
    (void)Introducer;
    if (Cfg_.quarantine) {
        return;
    }
    clang::SourceManager &SM = PP_.getSourceManager();
    clang::SourceLocation SpellLoc = SM.getSpellingLoc(Loc);
    std::string file = SM.getFilename(SpellLoc).str();
    if (!isPathInSlice(file, Cfg_)) {
        return;
    }
    bool invalid = false;
    const char *buf = SM.getCharacterData(SpellLoc, &invalid);
    if (!invalid && buf) {
        std::string snippet(buf, 32);
        // Check text around #pragma location for "pack" or "once"
        clang::FileID FID = SM.getFileID(SpellLoc);
        unsigned line = SM.getSpellingLineNumber(SpellLoc);
        llvm::StringRef fileBuf = SM.getBufferData(FID, &invalid);
        if (!invalid) {
            std::istringstream iss(fileBuf.str());
            std::string curLine;
            unsigned cur = 0;
            while (std::getline(iss, curLine)) {
                ++cur;
                if (cur == line) {
                    if (curLine.find("pack") != std::string::npos) {
                        addDiag("T-L1-NO-BITFIELD-PACK", Loc,
                                "#pragma pack is forbidden; structs must rely on natural portable alignment.",
                                "Order struct fields from largest to smallest alignment instead of packing.");
                    } else if (curLine.find("once") != std::string::npos) {
                        addDiag("T-L1-HEADER-POLYGLOT", Loc,
                                "#pragma once is non-C89; use standard #ifndef / #define include guards.",
                                "Replace #pragma once with #ifndef NAME_H / #define NAME_H / #endif.");
                    }
                    break;
                }
            }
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

void TartarusPPCallbacks::checkHeaderPolyglot(const std::string &AbsPath,
                                              const std::string &RelPath) {
    std::ifstream ifs(AbsPath);
    if (!ifs.is_open()) {
        return;
    }
    std::ostringstream ss;
    ss << ifs.rdbuf();
    std::string content = ss.str();

    auto emit = [&](unsigned line, const std::string &msg, const std::string &hint) {
        LintDiagnostic d;
        d.rule_id = "T-L1-HEADER-POLYGLOT";
        d.severity = "error";
        d.file = RelPath;
        d.line = line;
        d.column = 1;
        d.message = msg;
        d.hint = hint;
        Diags_.push_back(d);
    };

    if (content.find("#pragma once") != std::string::npos) {
        emit(1, "Header uses #pragma once, which is not strict C89.",
             "Use #ifndef GUARD_H / #define GUARD_H / #endif include guards.");
    }
    if (content.find("#ifndef") == std::string::npos ||
        content.find("#define") == std::string::npos ||
        content.find("#endif") == std::string::npos) {
        emit(1, "Header is missing standard #ifndef / #define / #endif include guards.",
             "Wrap header contents in #ifndef HEADER_H / #define HEADER_H ... #endif.");
    }
    if (content.find("__cplusplus") == std::string::npos ||
        content.find("extern \"C\"") == std::string::npos) {
        emit(1, "Header is missing #ifdef __cplusplus extern \"C\" polyglot guards.",
             "Add #ifdef __cplusplus extern \"C\" { #endif around C declarations.");
    }
}

void TartarusPPCallbacks::checkFileHygiene(const std::string &AbsPath,
                                           const std::string &RelPath) {
    std::ifstream ifs(AbsPath);
    if (!ifs.is_open()) {
        return;
    }
    std::string line;
    unsigned lineNo = 0;
    while (std::getline(ifs, line)) {
        ++lineNo;
        if (!line.empty() && line.back() == '\r') {
            line.pop_back();
        }
        if (lineNo == 1) {
            bool hasStamp = line.rfind("/* @tartarus-file ", 0) == 0 &&
                            line.find("version=") != std::string::npos &&
                            line.find("schema=") != std::string::npos &&
                            line.find("env=") != std::string::npos &&
                            line.find("mem=") != std::string::npos &&
                            line.find("*/") != std::string::npos;
            if (!hasStamp) {
                LintDiagnostic d;
                d.rule_id = "T-L1-PROVENANCE-STAMP";
                d.severity = "error";
                d.file = RelPath;
                d.line = 1;
                d.column = 1;
                d.message = "File is missing required Tartarus provenance stamp on line 1.";
                d.hint = "Add line 1: /* @tartarus-file version=0.2.0 schema=1 env=" +
                         Cfg_.env + " mem=" + Cfg_.memory + " */";
                Diags_.push_back(d);
            }
        }
        if (line.size() > 100) {
            LintDiagnostic d;
            d.rule_id = "T-L1-LINE-LEN";
            d.severity = "error";
            d.file = RelPath;
            d.line = lineNo;
            d.column = 101;
            d.message = "Line exceeds 100-column limit (" +
                        std::to_string(line.size()) + " columns).";
            d.hint = "Wrap expressions, declarations, or string literals to <= 100 columns.";
            Diags_.push_back(d);
        }
    }
}

void TartarusPPCallbacks::EndOfMainFile() {
    for (const std::string &hdr : SeenHeaders_) {
        checkHeaderPolyglot(hdr, makeRelativeFile(hdr, Cfg_));
    }
    if (!Cfg_.quarantine) {
        for (const std::string &sf : SeenSliceFiles_) {
            checkFileHygiene(sf, makeRelativeFile(sf, Cfg_));
        }
    }
}

} // namespace tartarus

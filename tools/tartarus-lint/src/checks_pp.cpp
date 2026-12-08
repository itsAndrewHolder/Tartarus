#include "checks_pp.h"
// Tier 0 headers carry no extern "C" (CP 5.11); this C++ consumer gives
// the C core its C linkage at the include site.
extern "C" {
#include "t_pcheck.h"
}

#include "clang/Lex/MacroInfo.h"
#include "clang/Lex/Lexer.h"

#include <fstream>
#include <sstream>

namespace tartarus {

std::map<unsigned, unsigned> findHotMarkers(const clang::SourceManager &SM,
                                           const clang::LangOptions &Lang) {
    const auto File = SM.getMainFileID();
    const auto Buffer = SM.getBufferOrFake(File);
    const llvm::StringRef Text = Buffer.getBuffer();
    clang::Lexer Lex(File, Buffer, SM, Lang);
    Lex.SetCommentRetentionState(true);
    std::map<unsigned, unsigned> Markers;
    unsigned MarkerLine = 0;
    clang::Token Tok;
    do {
        Lex.LexFromRawLexer(Tok);
        const unsigned Offset = SM.getFileOffset(Tok.getLocation());
        if (MarkerLine != 0) {
            Markers.emplace(Offset, MarkerLine);
            MarkerLine = 0;
        }
        if (Tok.isNot(clang::tok::comment)) {
            continue;
        }
        auto Comment = Text.substr(Offset, Tok.getLength());
        if (Comment.consume_front("/*")) {
            if (!Comment.consume_back("*/")) {
                continue;
            }
        } else if (!Comment.consume_front("//")) {
            continue;
        }
        if (Comment.trim() != "@tartarus-hot") {
            continue;
        }
        const size_t Newline = Text.take_front(Offset).rfind('\n');
        if (Text.slice(Newline == llvm::StringRef::npos ? 0 : Newline + 1, Offset).trim().empty()) {
            MarkerLine = SM.getSpellingLineNumber(Tok.getLocation());
        }
    } while (Tok.isNot(clang::tok::eof));
    return Markers;
}

TartarusPPCallbacks::TartarusPPCallbacks(clang::Preprocessor &PP,
                                         const LintConfig &Cfg,
                                         std::vector<LintDiagnostic> &Diags)
    : PP_(PP), Cfg_(Cfg), Diags_(Diags) {}

void TartarusPPCallbacks::addDiag(const std::string &RuleID,
                                  clang::SourceLocation Loc,
                                  const std::string &Msg,
                                  const std::string &Hint) {
    clang::SourceManager &SM = PP_.getSourceManager();
    const auto SpellLoc = SM.getSpellingLoc(Loc);
    const bool OwnedMacro = RuleID == "T-L1-NO-FN-MACRO";
    const auto PL = SM.getPresumedLoc(SpellLoc, !OwnedMacro);
    if (PL.isInvalid()) {
        return;
    }
    const std::string file = PL.getFilename();
    if (OwnedMacro ? !isTartarusOwnedPath(file, Cfg_) : !isPathInSlice(file, Cfg_)) {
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
    if (!MD) {
        return;
    }
    const clang::MacroInfo *MI = MD->getMacroInfo();
    if (!MI) {
        return;
    }
    clang::SourceManager &SM = PP_.getSourceManager();
    clang::SourceLocation Loc = MD->getLocation();
    std::string file = SM.getFilename(SM.getSpellingLoc(Loc)).str();
    if (SM.isInSystemHeader(Loc) || !isTartarusOwnedPath(file, Cfg_)) {
        return;
    }

    std::string name = MacroNameTok.getIdentifierInfo()
                           ? MacroNameTok.getIdentifierInfo()->getName().str()
                           : "<macro>";
    if (MI->isFunctionLike()) {
        addDiag("T-L1-NO-FN-MACRO", Loc,
                "Function-like macro '" + name + "' is forbidden in Tartarus C89 slices.",
                "Use a C89 function (asserts: t_assert).");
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

    if (!Cfg_.quarantine && (Cfg_.compliance.empty() || Cfg_.compliance == "portable") &&
        llvm::StringRef(file).ends_with("/assert.h")) {
        addDiag("T-L1-ASSERT-FORM", SM.getIncludeLoc(SM.getFileID(SpellLoc)),
                "Tier 0 source includes <assert.h>.",
                "Include tartarus.h and use t_assert(condition).");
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

namespace {

std::string spanText(const std::string &content, const t_pcheck_span_t &sp) {
    return content.substr(sp.offset, sp.length);
}

bool blankText(const std::string &s) {
    return s.find_first_not_of(" \t") == std::string::npos;
}

} // namespace

// checkStampV2 (CP 3.8) checks line 1 of a file in a schema_version 2 slice.
// A missing, malformed or schema=1 stamp is T-L1-PROVENANCE-STAMP; a stamp
// whose compliance disagrees with the manifest, or a non-portable stamp with
// an empty reason, is T-STAMP-TIER-MISMATCH. Returns true when the stamp
// parsed (whatever its verdict).
bool TartarusPPCallbacks::checkStampV2(const std::string &content, const std::string &RelPath) {
    const bool manifestPortable = (Cfg_.compliance == "portable");
    std::string want = "/* @tartarus-file version=<v> schema=2 env=" + Cfg_.env + " mem=" +
                       Cfg_.memory + " compliance=";
    want += manifestPortable ? std::string("portable */")
                             : "non_portable profile=" + Cfg_.compliance + " reason=<why> */";

    t_pcheck_stamp_t st;
    t_i32 rc = t_pcheck_parse_stamp(reinterpret_cast<const t_u8 *>(content.data()),
                                    static_cast<t_u32>(content.size()), &st);
    LintDiagnostic d;
    d.severity = "error";
    d.file = RelPath;
    d.line = 1;
    d.column = 1;
    if (rc != static_cast<t_i32>(T_PCHECK_STAMP_OK)) {
        d.rule_id = "T-L1-PROVENANCE-STAMP";
        d.message = (rc == static_cast<t_i32>(T_PCHECK_STAMP_MISSING))
                        ? "File is missing required Tartarus provenance stamp on line 1."
                        : "Line 1 Tartarus provenance stamp is malformed.";
        d.hint = "Write line 1 as: " + want + " (or run 'tartarus fix --apply').";
        Diags_.push_back(d);
        return false;
    }
    if (st.schema == 1U) {
        d.rule_id = "T-L1-PROVENANCE-STAMP";
        d.message = "File carries a schema=1 provenance stamp, but tartarus.json is schema_version 2.";
        d.hint = "run tartarus upgrade (or write line 1 as: " + want + ")";
        Diags_.push_back(d);
        // Not a v2 stamp, so it gets no line-length exemption.
        return false;
    }
    const bool stampPortable = (st.kind == static_cast<t_u32>(T_PCHECK_STAMP_KIND_PORTABLE));
    // Every applicable verdict is reported in one message, so an author
    // fixes the stamp in one round trip.
    std::string why;
    auto add = [&why](const std::string &s) { why += (why.empty() ? "" : "; ") + s; };
    if (manifestPortable && !stampPortable) {
        add("stamp declares compliance=non_portable, but tartarus.json declares portable");
    } else if (!manifestPortable && stampPortable) {
        add("stamp declares compliance=portable, but tartarus.json declares " + Cfg_.compliance);
    } else if (!stampPortable && spanText(content, st.profile) != Cfg_.compliance) {
        add("stamp profile=" + spanText(content, st.profile) + " differs from tartarus.json compliance " +
            Cfg_.compliance);
    }
    if (!stampPortable && blankText(spanText(content, st.reason))) {
        add("non-portable stamp has an empty reason");
    }
    if (!why.empty()) {
        d.rule_id = "T-STAMP-TIER-MISMATCH";
        d.message = "Provenance stamp disagrees with the manifest: " + why + ".";
        d.hint = "Write line 1 as: " + want;
        Diags_.push_back(d);
    }
    return true;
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

    // CP 3.8: a schema_version 2 manifest checks the schema=2 stamp instead of
    // the schema=1 presence test, and a parsed stamp line is exempt from the
    // 100-column limit (a non-portable stamp carries a free-text reason).
    const bool v2Stamps = !Cfg_.quarantine && !Cfg_.compliance.empty();
    bool stampParsed = false;
    if (v2Stamps) {
        stampParsed = checkStampV2(content, RelPath);
    }

    for (t_u32 i = 0; i < summary.finding_count; ++i) {
        const t_pcheck_finding_t &f = findings[i];
        if (v2Stamps && f.kind == static_cast<t_u32>(T_PCHECK_KIND_PROVENANCE_STAMP)) {
            continue;
        }
        if (stampParsed && f.kind == static_cast<t_u32>(T_PCHECK_KIND_LINE_LEN) && f.line == 1U) {
            continue;
        }
        if (Cfg_.quarantine) {
            if (f.kind != static_cast<t_u32>(T_PCHECK_KIND_HEADER_GUARD) &&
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
            // CP 5.11 (Q44): only a Tier 0 header must be free of extern "C";
            // brownfield legacy headers and higher tiers keep their guards.
            if (Cfg_.quarantine || Cfg_.slice_mode == "brownfield" ||
                !(Cfg_.compliance.empty() || Cfg_.compliance == "portable")) {
                continue;
            }
            d.rule_id = "T-L1-HEADER-POLYGLOT";
            d.message = "Tier 0 headers carry no extern \"C\"; use the generated .hpp";
            d.hint = "Delete the #ifdef __cplusplus extern \"C\" block; C++ consumers include the "
                     "<slice>.hpp that tartarus export generates.";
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

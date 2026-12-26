#include "checks_pp.h"
#include "source_text.h"
#include "slice_loc.h"
#include "checks_misra25.h"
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
    const bool OwnedMacro = RuleID == "T-L1-NO-FN-MACRO" || RuleID == "T-L1-PP-ALLOWLIST";
    const auto PL = OwnedMacro ? SM.getPresumedLoc(SpellLoc, false) : sliceLoc(SM, SpellLoc, Cfg_);
    if (PL.isInvalid()) {
        return;
    }
    const std::string file = PL.getFilename();
    if (OwnedMacro && !isTartarusOwnedPath(file, Cfg_)) {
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

// isKeptObjectMacro (CP 5.12a) is the whole allow-list of T-L1-OBJ-MACRO-ENUM:
// the feature-test macro the lane adapter owns and the four LEON3 MMIO macros
// (an MMIO lvalue can never be an enum), which retire at CP 12.15.
static bool isKeptObjectMacro(const std::string &name) {
    return name == "_POSIX_C_SOURCE" || name == "APBUART0_BASE" || name == "APBUART_DATA" ||
           name == "APBUART_STATUS" || name == "APBUART_CTRL";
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
    // CP 5.12a (GM obj-constants Q6): Tier 0 keeps no object-like constant.
    // A valued macro on a Tartarus-owned root or in a tartarus_core slice is
    // an error unless it is one of the five kept names; the include guard is
    // valueless and never reaches here with a body.
    if (!MI->tokens().empty() && objMacroRuleApplies(file) && !isKeptObjectMacro(name)) {
        addDiag("T-L1-OBJ-MACRO-ENUM", Loc,
                "Object-like macro constant '" + name +
                    "' is forbidden in Tier 0 C; make it an anonymous enum (fits the lane's int) "
                    "or a typed const object (wider or unsigned values).",
                "Counts, sizes, discriminants and values in [-32768, 32767]: enum { " + name +
                    " = <literal> }; (no cast in the initializer; cast to t_u32 at an unsigned use "
                    "site). Wider/unsigned: header 'extern const t_u32 " + name +
                    ";' plus a .c definition, or block/file 'static const t_u32'. Floats and 64-bit "
                    "values: t_const; X-macro tables: tartarus gen table. See 'tartarus explain "
                    "T-L1-OBJ-MACRO-ENUM'.");
    }
    if (!ppAllowlistApplies(file)) {
        return;
    }
    // CP 5.12 (Q44): an object-like constant's body holds only literals, other
    // constants (macros or UPPER_CASE enumerators), casts to Tartarus
    // typedefs, parentheses and operators. It never names an object or a
    // function, and never uses `defined`. Valueless defines are checked by
    // the whole-file guard matcher, which knows the guard name.
    const auto Toks = MI->tokens();
    bool SawParen = false;
    for (size_t i = 0; i < Toks.size(); ++i) {
        const clang::Token &Tok = Toks[i];
        if (Tok.is(clang::tok::l_paren)) {
            SawParen = true;
            continue;
        }
        const clang::IdentifierInfo *II = Tok.getIdentifierInfo();
        if (II == nullptr || Tok.isLiteral()) {
            continue;
        }
        const llvm::StringRef Id = II->getName();
        std::string Why;
        if (Id == "defined") {
            Why = "uses 'defined'";
        } else if (Tok.is(clang::tok::kw_unsigned) || Tok.is(clang::tok::kw_signed) ||
                   Tok.is(clang::tok::kw_int) || Tok.is(clang::tok::kw_long) ||
                   Tok.is(clang::tok::kw_short) || Tok.is(clang::tok::kw_char) ||
                   Tok.is(clang::tok::kw_const) || Tok.is(clang::tok::kw_volatile) ||
                   Tok.is(clang::tok::kw_void) || Tok.is(clang::tok::kw_float) ||
                   Tok.is(clang::tok::kw_double)) {
            continue;
        } else if (Tok.isNot(clang::tok::identifier)) {
            Why = "uses the keyword '" + Id.str() + "'";
        } else if (II->hasMacroDefinition() ||
                   Id.find_first_not_of("ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_") == llvm::StringRef::npos) {
            continue;
        } else {
            // A cast is "( [qualifiers] t_name [*|qualifiers]... )" followed by
            // its operand; "(t_count)" at the end of the body or before
            // another ")" is a parenthesised object, not a cast.
            size_t Close = i + 1;
            while (Close < Toks.size() &&
                   (Toks[Close].is(clang::tok::star) || Toks[Close].is(clang::tok::kw_const) ||
                    Toks[Close].is(clang::tok::kw_volatile))) {
                ++Close;
            }
            size_t Open = i;
            while (Open > 0 && (Toks[Open - 1].is(clang::tok::kw_const) ||
                                Toks[Open - 1].is(clang::tok::kw_volatile))) {
                --Open;
            }
            const bool IsCast = SawParen && Id.starts_with("t_") && Open > 0 &&
                Toks[Open - 1].is(clang::tok::l_paren) && Close < Toks.size() &&
                Toks[Close].is(clang::tok::r_paren) && Close + 1 < Toks.size() &&
                Toks[Close + 1].isNot(clang::tok::r_paren);
            if (IsCast) {
                continue;
            }
            Why = "names the object or function '" + Id.str() + "'";
        }
        addDiag("T-L1-PP-ALLOWLIST", Loc,
                "Object-like macro '" + name + "' " + Why +
                    "; a Tier 0 constant body holds only literals, constants, casts and parentheses.",
                "Call the function or use the object directly, or make the value an enum or "
                "const object (CP 5.12a).");
        return;
    }
}

// objMacroRuleApplies (CP 5.12a) scopes T-L1-OBJ-MACRO-ENUM: every file under a
// Tartarus-owned root (include/, core/, arch/, examples/, tools/, the export
// templates) and, inside the slice, only a tartarus_core slice. Exemption is
// by triage class (extract_core, foreign_quarantine, adopted), never by path.
bool TartarusPPCallbacks::objMacroRuleApplies(const std::string &file) const {
    const bool CoreTriage = Cfg_.triage.empty() || Cfg_.triage == "tartarus_core";
    if (isPathInSlice(file, Cfg_)) {
        return !Cfg_.quarantine && CoreTriage;
    }
    // Shared roots an exempt slice includes stay Tartarus-owned and checked.
    return isTartarusOwnedPath(file, Cfg_);
}

// ppAllowlistApplies (CP 5.12) scopes T-L1-PP-ALLOWLIST: a Tier 0 slice's own
// files (greenfield, portable or schema 1, not quarantined) and every
// Tartarus-owned file outside the slice (include/, arch/, core/, examples/,
// the export templates). Brownfield, quarantine and higher-tier slices keep
// their own headers; system headers are never checked.
bool TartarusPPCallbacks::ppAllowlistApplies(const std::string &file) const {
    if (isPathInSlice(file, Cfg_)) {
        return !Cfg_.quarantine && Cfg_.slice_mode == "greenfield" &&
               normalizeComplianceTier(Cfg_.compliance) == "tier0";
    }
    return isTartarusOwnedPath(file, Cfg_);
}

void TartarusPPCallbacks::addPPDiag(const std::string &file, unsigned line, const std::string &Msg) {
    LintDiagnostic d;
    d.rule_id = "T-L1-PP-ALLOWLIST";
    d.severity = "error";
    d.file = makeRelativeFile(file, Cfg_);
    d.line = line;
    d.column = 1;
    d.message = Msg;
    d.hint = "Tier 0 keeps only #include, one whole-file include guard per header and object-like "
             "constants; see 'tartarus guide' (Why Tier 0 has no preprocessor variants) for the "
             "mechanism that replaces each variant.";
    Diags_.push_back(d);
}

// checkDirectiveAllowlist (CP 5.12) is the default-deny directive dispatcher
// and the whole-file include-guard matcher. Every directive is rejected unless
// it is #include, an object-like #define, or -- in a header -- the guard:
// #ifndef G as the first non-comment line, #define G with an empty body right
// after it, and the matching #endif as the last non-comment line, with no
// other conditional in the file. _Pragma is rejected wherever it appears.
void TartarusPPCallbacks::checkDirectiveAllowlist(const std::string &AbsPath) {
    clang::SourceManager &SM = PP_.getSourceManager();
    auto FE = SM.getFileManager().getOptionalFileRef(AbsPath);
    if (!FE) {
        return;
    }
    const clang::FileID FID = SM.getOrCreateFileID(*FE, clang::SrcMgr::C_User);
    const auto Buffer = SM.getBufferOrFake(FID);
    clang::Lexer Lex(FID, Buffer, SM, PP_.getLangOpts());
    Lex.SetCommentRetentionState(false);

    struct Directive {
        std::string name;  // "" for a null directive
        std::string arg;   // first identifier after the name
        bool argEndsLine;  // nothing follows arg on the line
        unsigned line;
    };
    std::vector<Directive> Dirs;
    unsigned FirstTokLine = 0;
    unsigned LastDirIndexAtEnd = 0;
    bool LastTokIsDirective = false;
    clang::Token Tok;
    Lex.LexFromRawLexer(Tok);
    while (Tok.isNot(clang::tok::eof)) {
        const unsigned Line = SM.getSpellingLineNumber(Tok.getLocation());
        if (FirstTokLine == 0) {
            FirstTokLine = Line;
        }
        if (Tok.is(clang::tok::hash) && Tok.isAtStartOfLine()) {
            Directive D{"", "", true, Line};
            Lex.LexFromRawLexer(Tok);
            if (Tok.isNot(clang::tok::eof) && !Tok.isAtStartOfLine()) {
                if (Tok.is(clang::tok::raw_identifier)) {
                    D.name = Tok.getRawIdentifier().str();
                } else {
                    D.name = "?";
                }
                Lex.LexFromRawLexer(Tok);
                if (Tok.isNot(clang::tok::eof) && !Tok.isAtStartOfLine()) {
                    if (Tok.is(clang::tok::raw_identifier)) {
                        D.arg = Tok.getRawIdentifier().str();
                    }
                    Lex.LexFromRawLexer(Tok);
                    D.argEndsLine = Tok.is(clang::tok::eof) || Tok.isAtStartOfLine();
                }
                while (Tok.isNot(clang::tok::eof) && !Tok.isAtStartOfLine()) {
                    if (Tok.is(clang::tok::raw_identifier) && Tok.getRawIdentifier() == "_Pragma") {
                        addPPDiag(AbsPath, SM.getSpellingLineNumber(Tok.getLocation()),
                                  "_Pragma is outside the Tier 0 preprocessor allow-list.");
                    }
                    Lex.LexFromRawLexer(Tok);
                }
            }
            Dirs.push_back(D);
            LastTokIsDirective = true;
            LastDirIndexAtEnd = static_cast<unsigned>(Dirs.size());
            continue;
        }
        if (Tok.is(clang::tok::raw_identifier) && Tok.getRawIdentifier() == "_Pragma") {
            addPPDiag(AbsPath, Line, "_Pragma is outside the Tier 0 preprocessor allow-list.");
        }
        LastTokIsDirective = false;
        Lex.LexFromRawLexer(Tok);
    }

    // The whole-file guard: first token is #ifndef G, then #define G with an
    // empty body, and the last token of the file closes it with #endif.
    const bool IsHeader = llvm::StringRef(AbsPath).ends_with(".h");
    size_t GuardOpen = Dirs.size(), GuardDefine = Dirs.size(), GuardClose = Dirs.size();
    if (IsHeader && Dirs.size() >= 3 && Dirs[0].name == "ifndef" && Dirs[0].line == FirstTokLine &&
        !Dirs[0].arg.empty() && Dirs[0].argEndsLine && Dirs[1].name == "define" &&
        Dirs[1].arg == Dirs[0].arg && Dirs[1].argEndsLine && LastTokIsDirective &&
        LastDirIndexAtEnd == Dirs.size() && Dirs.back().name == "endif") {
        GuardOpen = 0;
        GuardDefine = 1;
        GuardClose = Dirs.size() - 1;
    }
    for (size_t i = 0; i < Dirs.size(); ++i) {
        const Directive &D = Dirs[i];
        if (i == GuardOpen || i == GuardDefine || i == GuardClose || D.name == "include") {
            continue;
        }
        if (D.name == "define") {
            if (D.arg.empty() || !D.argEndsLine) {
                continue; // a valued macro: MacroDefined checks its body
            }
            addPPDiag(AbsPath, D.line,
                      "Valueless #define " + D.arg +
                          " is not the file's include guard; Tier 0 has no flag macros.");
            continue;
        }
        std::string Msg;
        if (D.name.empty()) {
            Msg = "Null directive '#' is outside the Tier 0 preprocessor allow-list.";
        } else if (IsHeader && (D.name == "ifndef" || D.name == "endif") && GuardOpen == Dirs.size()) {
            Msg = "#" + D.name + " does not form the whole-file include guard (#ifndef G first, "
                  "#define G next, #endif last, no other conditional).";
        } else {
            Msg = "#" + D.name + " is outside the Tier 0 preprocessor allow-list (only #include, "
                  "one whole-file include guard and object-like constants).";
        }
        addPPDiag(AbsPath, D.line, Msg);
    }
}

void TartarusPPCallbacks::InclusionDirective(clang::SourceLocation HashLoc,
                                             const clang::Token &IncludeTok,
                                             llvm::StringRef FileName,
                                             bool IsAngled,
                                             clang::CharSourceRange FilenameRange,
                                             clang::OptionalFileEntryRef File,
                                             llvm::StringRef SearchPath,
                                             llvm::StringRef RelativePath,
                                             const clang::Module *SuggestedModule,
                                             bool ModuleImported,
                                             clang::SrcMgr::CharacteristicKind FileType) {
    (void)IncludeTok;
    (void)FilenameRange;
    (void)File;
    (void)SearchPath;
    (void)RelativePath;
    (void)SuggestedModule;
    (void)ModuleImported;
    // A quoted include of a slice's own header named like a standard one is
    // not the standard header; addDiag keeps only directives in the slice.
    if (Cfg_.quarantine || (!IsAngled && FileType == clang::SrcMgr::C_User)) {
        return;
    }
    const BannedFacility *B = findBannedFacility(FileName.str(), BannedFacility::HEADER);
    if (!B || (B->tier0_only && normalizeComplianceTier(Cfg_.compliance) != "tier0")) {
        return;
    }
    addDiag(B->rule, HashLoc,
            "Including <" + FileName.str() + "> is forbidden" + bannedFacilityGuideline(*B) + ".",
            bannedFacilityHint(*B));
}

void TartarusPPCallbacks::MacroExpands(const clang::Token &MacroNameTok,
                                       const clang::MacroDefinition &MD,
                                       clang::SourceRange Range,
                                       const clang::MacroArgs *Args) {
    (void)MD;
    (void)Range;
    (void)Args;
    if (Cfg_.quarantine) {
        return;
    }
    const clang::IdentifierInfo *II = MacroNameTok.getIdentifierInfo();
    if (!II) {
        return;
    }
    const BannedFacility *B = findBannedFacility(II->getName().str(), BannedFacility::MACRO);
    if (!B) {
        return;
    }
    addDiag(B->rule, MacroNameTok.getLocation(),
            "Library facility '" + II->getName().str() + "' is forbidden" + bannedFacilityGuideline(*B) + ".",
            bannedFacilityHint(*B));
}

void TartarusPPCallbacks::FileChanged(clang::SourceLocation Loc,
                                      FileChangeReason Reason,
                                      clang::SrcMgr::CharacteristicKind FileType,
                                      clang::FileID PrevFID) {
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
    if (FileType == clang::SrcMgr::C_User && ppAllowlistApplies(file)) {
        PPAllowFiles_.insert(file);
    }

    if (!Cfg_.quarantine && normalizeComplianceTier(Cfg_.compliance) == "tier0" &&
        llvm::StringRef(file).ends_with("/assert.h")) {
        addDiag("T-L1-ASSERT-FORM", SM.getIncludeLoc(SM.getFileID(SpellLoc)),
                "Tier 0 source includes <assert.h>.",
                "Include tartarus.h and use t_assert(condition).");
    }

    if (isPathInSlice(file, Cfg_)) {
        SeenTexts_.insert(file);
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
// whose mem= differs from the manifest's memory is T-L1-PROVENANCE-STAMP
// (CP 7.1); one whose compliance disagrees with the manifest, or a
// non-portable stamp with an empty reason, is T-STAMP-TIER-MISMATCH. Returns true when the stamp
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
    // CP 7.1: the stamp's mem= must name the manifest's storage policy.
    if (spanText(content, st.mem) != Cfg_.memory) {
        LintDiagnostic md = d;
        md.rule_id = "T-L1-PROVENANCE-STAMP";
        md.message = "Provenance stamp declares mem=" + spanText(content, st.mem) +
                     ", but tartarus.json declares memory " + Cfg_.memory + ".";
        md.hint = "Write line 1 as: " + want + " (or run 'tartarus fix --apply').";
        Diags_.push_back(md);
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
    // Bare CLI tier flags (tier0..tier3, CP 8.1) do not name a schema=2
    // profile and keep the schema=1 check.
    const bool v2Stamps =
        !Cfg_.quarantine && !Cfg_.compliance.empty() && !isBareTierFlag(Cfg_.compliance);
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
                normalizeComplianceTier(Cfg_.compliance) != "tier0") {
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

// silences reports whether the words of a #pragma are those of one that switches a
// diagnostic off: the list of pragmaMarkerRe in internal/gates/nosuppress.go.
static bool silences(const std::vector<std::string> &Words) {
    if (Words.empty()) {
        return false;
    }
    if (Words[0] == "warning") {
        return true;
    }
    return Words.size() > 1 &&
           (((Words[0] == "GCC" || Words[0] == "clang") &&
             (Words[1] == "diagnostic" || Words[1] == "system_header")) ||
            (Words[0] == "clang" && Words[1] == "attribute"));
}

// PragmaDirective (CP 9.13m): L1-no-suppress reads the text, which does not show a
// _Pragma that a macro pastes together, nor a directive spelled with trigraphs. The
// preprocessor reports each pragma that takes effect, so the hidden ones fail here.
// What a pasted _Pragma says does not matter: nobody who reads the slice sees it.
void TartarusPPCallbacks::PragmaDirective(clang::SourceLocation Loc,
                                          clang::PragmaIntroducerKind Introducer) {
    const clang::SourceManager &SM = PP_.getSourceManager();
    const clang::SourceLocation Shown = SM.getExpansionLoc(Loc);
    if (Cfg_.quarantine || Loc.isInvalid() ||
        !isPathInSlice(SM.getFilename(Shown).str(), Cfg_)) {
        return;
    }
    if (Introducer != clang::PIK_HashPragma) {
        const clang::SourceLocation Spelled = SM.getSpellingLoc(Loc);
        const llvm::StringRef Name =
            Introducer == clang::PIK__Pragma ? "_Pragma" : "__pragma";
        if (SM.isWrittenInScratchSpace(Spelled) ||
            !llvm::StringRef(SM.getCharacterData(Spelled)).starts_with(Name)) {
            addDiag("T-L1-SUPPRESSION", Shown,
                    "The preprocessor puts a " + Name.str() + " together here that the text does not show.",
                    "Remove the macro that builds it, and fix the code.");
        }
        return;
    }
    const auto Place = SM.getDecomposedLoc(Shown);
    const llvm::StringRef Text = SM.getBufferData(Place.first);
    clang::Lexer Lex(SM.getLocForStartOfFile(Place.first), PP_.getLangOpts(), Text.begin(),
                     Text.begin() + Place.second, Text.end());
    std::vector<std::string> Words;
    bool Hidden = false;
    clang::Token Tok;
    // The hash, the word pragma, and the two words that say what it does.
    for (unsigned i = 0; i < 4U; ++i) {
        Lex.LexFromRawLexer(Tok);
        if (Tok.is(clang::tok::eof) || (i > 0U && Tok.isAtStartOfLine())) {
            break;
        }
        Hidden = Hidden || Tok.needsCleaning();
        if (i > 1U) {
            Words.push_back(PP_.getSpelling(Tok));
        }
    }
    if (Hidden && silences(Words)) {
        addDiag("T-L1-SUPPRESSION", Shown,
                "A #pragma that silences a compiler is spelled so that the text does not show it.",
                "Remove the #pragma, and fix the code.");
    }
}

void TartarusPPCallbacks::EndOfMainFile() {
    for (const std::string &f : PPAllowFiles_) {
        checkDirectiveAllowlist(f);
    }
    for (const std::string &f : SeenTexts_) {
        checkSourceText(f, Cfg_, Diags_);
    }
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

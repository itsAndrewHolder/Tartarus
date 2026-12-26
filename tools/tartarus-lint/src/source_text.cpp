#include "source_text.h"
// Tier 0 headers carry no extern "C" (CP 5.11); this C++ consumer gives
// the C core its C linkage at the include site.
extern "C" {
#include "t_pcheck.h"
}

#include "clang/Basic/CharInfo.h"
#include "clang/Basic/LangOptions.h"
#include "clang/Lex/Lexer.h"
#include "llvm/ADT/STLExtras.h"
#include "llvm/ADT/StringSwitch.h"
#include "llvm/Support/ConvertUTF.h"
#include "llvm/Support/MemoryBuffer.h"
#include "llvm/Support/Path.h"

#include <algorithm>
#include <cstdio>
#include <iterator>
#include <limits>

namespace tartarus {

namespace {

// Findings of one rule in one file. The last one says that the search stopped
// there; once these are gone, the next run shows the rest.
constexpr unsigned kMaxPerFile = 256;

constexpr const char *kMovesText = ": an editor may show this line in another order than the compiler reads it.";
constexpr const char *kNewLine = ": some programs begin a new line here and others do not.";
constexpr const char *kControl = ": a terminal obeys it and an editor may show nothing, and the compiler reads it.";
constexpr const char *kNothing = ": an editor shows nothing here, and the compiler reads it.";
constexpr const char *kForm = ": it only asks for another form of the character before it, and most programs show nothing.";

// The refused characters that a person may meet, by their Unicode names (the
// controls by their usual ones), and what each one does to a reader. The first
// row that holds a character counts; the rows of more than one name a kind.
struct HiddenCharacter {
    t_u32 first;
    const char *name;
    const char *effect;
    t_u32 last = 0; // 0 for a row of one character
};
constexpr HiddenCharacter kHiddenCharacters[] = {
    {0x0000, "NULL", kControl},
    {0x0008, "BACKSPACE", kControl},
    {0x000B, "LINE TABULATION", kNewLine},
    {0x000C, "FORM FEED", kNewLine},
    {0x000D, "CARRIAGE RETURN", kNewLine},
    {0x001B, "ESCAPE", kControl},
    {0x007F, "DELETE", kControl},
    {0x0085, "NEXT LINE", kNewLine},
    {0x00AD, "SOFT HYPHEN", kNothing},
    {0x034F, "COMBINING GRAPHEME JOINER", kNothing},
    {0x061C, "ARABIC LETTER MARK", kMovesText},
    {0x115F, "HANGUL CHOSEONG FILLER", kNothing},
    {0x1160, "HANGUL JUNGSEONG FILLER", kNothing},
    {0x17B4, "KHMER VOWEL INHERENT AQ", kNothing},
    {0x17B5, "KHMER VOWEL INHERENT AA", kNothing},
    {0x180E, "MONGOLIAN VOWEL SEPARATOR", kNothing},
    {0x180B, "MONGOLIAN FREE VARIATION SELECTOR", kForm, 0x180F},
    {0x200B, "ZERO WIDTH SPACE", kNothing},
    {0x200C, "ZERO WIDTH NON-JOINER", kNothing},
    {0x200D, "ZERO WIDTH JOINER", kNothing},
    {0x200E, "LEFT-TO-RIGHT MARK", kMovesText},
    {0x200F, "RIGHT-TO-LEFT MARK", kMovesText},
    {0x2028, "LINE SEPARATOR", kNewLine},
    {0x2029, "PARAGRAPH SEPARATOR", kNewLine},
    {0x202A, "LEFT-TO-RIGHT EMBEDDING", kMovesText},
    {0x202B, "RIGHT-TO-LEFT EMBEDDING", kMovesText},
    {0x202C, "POP DIRECTIONAL FORMATTING", kMovesText},
    {0x202D, "LEFT-TO-RIGHT OVERRIDE", kMovesText},
    {0x202E, "RIGHT-TO-LEFT OVERRIDE", kMovesText},
    {0x2060, "WORD JOINER", kNothing},
    {0x2061, "FUNCTION APPLICATION", kNothing},
    {0x2062, "INVISIBLE TIMES", kNothing},
    {0x2063, "INVISIBLE SEPARATOR", kNothing},
    {0x2064, "INVISIBLE PLUS", kNothing},
    {0x2066, "LEFT-TO-RIGHT ISOLATE", kMovesText},
    {0x2067, "RIGHT-TO-LEFT ISOLATE", kMovesText},
    {0x2068, "FIRST STRONG ISOLATE", kMovesText},
    {0x2069, "POP DIRECTIONAL ISOLATE", kMovesText},
    {0x3164, "HANGUL FILLER", kNothing},
    {0xFE0F, "VARIATION SELECTOR-16", kForm},
    {0xFE00, "VARIATION SELECTOR", kForm, 0xFE0E},
    {0xFEFF, "ZERO WIDTH NO-BREAK SPACE", kNothing},
    {0xFFA0, "HALFWIDTH HANGUL FILLER", kNothing},
    {0xFFF9, "INTERLINEAR ANNOTATION ANCHOR", kNothing},
    {0xFFFA, "INTERLINEAR ANNOTATION SEPARATOR", kNothing},
    {0xFFFB, "INTERLINEAR ANNOTATION TERMINATOR", kNothing},
    {0x1BCA0, "SHORTHAND FORMAT CONTROL", kNothing, 0x1BCA3},
    {0x1D173, "MUSICAL SYMBOL FORMAT CONTROL", kNothing, 0x1D17A},
    {0xE0001, "LANGUAGE TAG", kNothing},
    {0xE0020, "TAG CHARACTER", kNothing, 0xE007F},
    {0xE0100, "VARIATION SELECTOR", kForm, 0xE01EF},
};

// U+202E, the way Unicode writes a code point.
std::string codePoint(t_u32 Point) {
    char Code[16];
    std::snprintf(Code, sizeof Code, "U+%04X", static_cast<unsigned>(Point));
    return Code;
}

// \342\200\256, the way a C string spells the bytes of a character.
std::string spelledBytes(t_u32 Point) {
    char Utf8[UNI_MAX_UTF8_BYTES_PER_CODE_POINT];
    char *End = Utf8;
    std::string Out;
    if (llvm::ConvertCodePointToUTF8(Point, End)) {
        for (const char *Byte = Utf8; Byte != End; ++Byte) {
            char Octal[8];
            std::snprintf(Octal, sizeof Octal, "\\%03o", static_cast<unsigned>(static_cast<unsigned char>(*Byte)));
            Out += Octal;
        }
    }
    return Out;
}

LintDiagnostic hiddenCharacter(t_u32 Point) {
    const auto *Known = std::find_if(std::begin(kHiddenCharacters), std::end(kHiddenCharacters),
                                     [Point](const HiddenCharacter &C) {
                                         return Point >= C.first && Point <= std::max(C.first, C.last);
                                     });
    const bool Named = Known != std::end(kHiddenCharacters);
    const char *Effect = Named ? Known->effect : (Point < 0xA0U ? kControl : kNothing);
    LintDiagnostic d;
    d.rule_id = "T-L1-UNICODE-BIDI";
    d.message = "Hidden character " + codePoint(Point) + (Named ? std::string(" ") + Known->name : "") + Effect;
    d.hint = "Delete the character, or say in visible ASCII text what it is for. A string that needs it spells its bytes: \"" +
             spelledBytes(Point) + "\".";
    return d;
}

LintDiagnostic badBytes() {
    LintDiagnostic d;
    d.rule_id = "T-L1-TEXT-UTF8";
    d.message = "The bytes here are no UTF-8, so each editor may show another character.";
    d.hint = "Save the file as UTF-8. A string that needs these bytes spells them, as in \"\\351\".";
    return d;
}

LintDiagnostic foreignCharacter(t_u32 Point) {
    LintDiagnostic d;
    d.rule_id = "T-L1-TEXT-ASCII";
    d.message = "Character " + codePoint(Point) + " stands outside comments and quoted text, where only ASCII is read as it looks.";
    d.hint = "Write the name, number or sign in plain ASCII: other scripts have letters and spaces that look the same.";
    return d;
}

// The line and the byte column of a place, asked for in rising order.
class Places {
public:
    explicit Places(llvm::StringRef Text) : Text_(Text) {}
    void put(LintDiagnostic &d, size_t Offset) {
        for (; At_ < Offset; ++At_) {
            if (Text_[At_] == '\n') {
                ++Line_;
                Start_ = At_ + 1;
            }
        }
        d.line = Line_;
        d.column = static_cast<unsigned>(Offset - Start_ + 1);
    }

private:
    llvm::StringRef Text_;
    size_t At_ = 0;
    size_t Start_ = 0;
    unsigned Line_ = 1;
};

bool isAscii(char C) { return static_cast<unsigned char>(C) < 0x80U; }

// The stretches of a C or C++ text outside comments and quoted text, as the
// compiler's own lexer splits it, also where the preprocessor skips it. A line
// comment counts in C89 as well: an oracle may hold one. (The one text that C89
// reads otherwise, a division right before a block comment, can use a name but
// not declare it, and the declaration has a finding.)
std::vector<std::pair<size_t, size_t>> plainStretches(llvm::StringRef Text, bool Cxx, bool RawStrings, bool Trigraphs) {
    clang::LangOptions Lang;
    Lang.LineComment = true;
    Lang.Trigraphs = Trigraphs;
    Lang.C99 = Lang.C11 = Lang.C17 = Lang.C23 = !Cxx; // C23 and C++14: 1'000 is one number
    Lang.CPlusPlus = Lang.CPlusPlus11 = Lang.CPlusPlus14 = Lang.CPlusPlus17 = Cxx;
    Lang.Char8 = Cxx;
    Lang.RawStringLiterals = Cxx || RawStrings;
    clang::Lexer Lex(clang::SourceLocation::getFromRawEncoding(1), Lang, Text.begin(), Text.begin(), Text.end());
    Lex.SetCommentRetentionState(true);
    std::vector<std::pair<size_t, size_t>> Plain;
    size_t From = 0;
    clang::Token Tok;
    for (bool Last = false; !Last;) {
        Last = Lex.LexFromRawLexer(Tok) || Tok.is(clang::tok::eof);
        const size_t End = static_cast<size_t>(Lex.getBufferLocation() - Text.begin());
        const size_t Begin = End - Tok.getLength();
        if (Tok.is(clang::tok::comment)) {
            Plain.emplace_back(From, Begin);
            From = End;
        } else if (Tok.isOneOf(clang::tok::char_constant, clang::tok::wide_char_constant,
                               clang::tok::utf8_char_constant, clang::tok::utf16_char_constant,
                               clang::tok::utf32_char_constant) ||
                   clang::tok::isStringLiteral(Tok.getKind())) {
            Plain.emplace_back(From, Begin);
            From = Begin + Text.slice(Begin, End).find_last_of("\"'") + 1; // C++: "5"_km ends with a name
        }
    }
    Plain.emplace_back(From, Text.size());
    return Plain;
}

// The same for an assembly text. Each assembler has its own sign for a comment;
// what stands behind one of them, or behind a quote, counts as text.
std::vector<std::pair<size_t, size_t>> plainAsmStretches(llvm::StringRef Text) {
    std::vector<std::pair<size_t, size_t>> Plain;
    size_t From = 0;
    while (From < Text.size()) {
        const size_t Sign = Text.find_first_of("#;@!|\"'/", From);
        const bool Block = Text.substr(Sign).starts_with("/*");
        const size_t Stop = Block ? Text.find("*/", Sign + 2) : Text.find('\n', Sign);
        Plain.emplace_back(From, std::min(Sign, Text.size()));
        From = Stop == llvm::StringRef::npos ? Text.size() : Stop + (Block ? 2 : 1);
    }
    return Plain;
}

void checkPlainAscii(llvm::StringRef Text, const std::string &AbsPath, const std::string &RelPath,
                     const LintConfig &Cfg, std::vector<LintDiagnostic> &Diags) {
    const llvm::StringRef Ext = llvm::sys::path::extension(RelPath);
    const llvm::StringRef Tier = Cfg.compliance;
    const bool Asm = llvm::StringSwitch<bool>(Ext).Cases(".S", ".s", ".asm", true).Default(false) ||
                     llvm::is_contained(Cfg.asm_texts, AbsPath);
    const bool Cxx = llvm::StringSwitch<bool>(Ext)
                         .Cases(".cpp", ".cc", ".cxx", ".hpp", ".hh", ".hxx", true)
                         .Default(Tier.contains("xx") || Tier.contains("++"));
    const bool Gnu = Tier.starts_with("gnu") || Cfg.quarantine;
    const bool Trigraphs = !Cxx && !Gnu && !Tier.starts_with("c23"); // where the compiler still knows them
    const size_t Mark = Text.starts_with("\xEF\xBB\xBF") ? 3 : 0; // the byte order mark
    Places Where(Text);
    unsigned Found = 0;
    for (const auto &[Begin, End] : Asm ? plainAsmStretches(Text) : plainStretches(Text, Cxx, Gnu, Trigraphs)) {
        for (size_t i = std::max(Begin, Mark); i < End; ++i) {
            if (isAscii(Text[i])) {
                continue;
            }
            const auto *Byte = reinterpret_cast<const llvm::UTF8 *>(Text.begin() + i);
            llvm::UTF32 Point = 0;
            if (llvm::convertUTF8Sequence(&Byte, reinterpret_cast<const llvm::UTF8 *>(Text.end()), &Point,
                                          llvm::strictConversion) != llvm::conversionOK) {
                continue; // T-L1-TEXT-UTF8 has it
            }
            LintDiagnostic d = foreignCharacter(Point);
            d.severity = "error";
            d.file = RelPath;
            Where.put(d, i);
            if (++Found == kMaxPerFile) {
                d.message += " The search of this file stops here, after " + std::to_string(Found) + " of them.";
            }
            Diags.push_back(std::move(d));
            if (Found == kMaxPerFile) {
                return;
            }
            // One finding for a name, however many of its letters are foreign.
            while (i + 1 < End && (!isAscii(Text[i + 1]) || clang::isAsciiIdentifierContinue(Text[i + 1]))) {
                ++i;
            }
        }
    }
}

} // namespace

bool checkSourceText(const std::string &AbsPath, const LintConfig &Cfg,
                     std::vector<LintDiagnostic> &Diags) {
    const std::string RelPath = makeRelativeFile(AbsPath, Cfg);
    const auto Buffer = llvm::MemoryBuffer::getFile(AbsPath);
    if (!Buffer || (*Buffer)->getBufferSize() > std::numeric_limits<t_u32>::max()) {
        LintDiagnostic d;
        d.rule_id = "T-LINT-ERROR";
        d.severity = "error";
        d.file = RelPath;
        d.line = 0;
        d.column = 0;
        d.message = "tartarus-lint could not check the characters of this file.";
        d.hint = "Check that the file exists, is readable and is smaller than 4 GiB.";
        Diags.push_back(std::move(d));
        return false;
    }
    const llvm::StringRef Text = (*Buffer)->getBuffer();
    // The search begins at the start of the text each time, which costs nothing
    // for a file without a finding and is the reason for kMaxPerFile.
    t_u32 Line = 0U;
    t_u32 Column = 0U;
    for (unsigned n = 1; n <= kMaxPerFile; ++n) {
        const t_i32 Answer = t_pcheck_find_bidi(reinterpret_cast<const t_u8 *>(Text.data()),
                                                static_cast<t_u32>(Text.size()), &Line, &Column);
        if (Answer == T_PCHECK_OK) {
            break;
        }
        if (Answer == T_PCHECK_ERR_ARG) {
            return false; // cannot happen; the gate then says that the file was not searched
        }
        LintDiagnostic d = Answer == T_PCHECK_ERR_UTF8 ? badBytes()
                           : hiddenCharacter(Answer == T_PCHECK_ERR_NUL ? 0U : static_cast<t_u32>(Answer));
        if (n == kMaxPerFile) {
            d.message += " The search of this file stops here, after " + std::to_string(n) + " of them.";
        }
        d.severity = "error";
        d.file = RelPath;
        d.line = Line;
        d.column = Column;
        Diags.push_back(std::move(d));
    }
    checkPlainAscii(Text, AbsPath, RelPath, Cfg, Diags);
    return true;
}

} // namespace tartarus

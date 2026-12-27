// T-L1-PADDING-LEAK and T-L1-OLD-BYTES (CP 9.17): bytes that hold whatever the
// memory held before, and that leave the program.
//
// For each object of a function the check knows two sets of bits. "gaps" are
// bits that no member holds: between two members, behind the last one, beside
// a bit-field, behind the member of a union that was set last. "unset" are
// bits of members and elements that nothing has written yet. A store removes
// what it writes, a memset() of the whole object removes both, and a copy of a
// whole structure brings the gaps back, because C does not say what a copy
// does with them. The sets follow the control flow graph; where two ways meet,
// a bit that is old on one of them is old.
//
// A finding needs a place where the bytes are used as bytes: a system call
// that sends them, a function that is given "const t_u8 *" and a length or a
// view, a loop that reads them one by one to compare or to hash them, or a
// copy into a buffer that the caller gets back. A copy from one structure to
// another is none of these.
//
// A static function is summed up first: which bytes behind its parameters it
// sends, and which it clears. The finding stands where the function is called.
#include "checks_padding.h"

#include "branch.h"
#include "checks_misra25.h"
#include "json_out.h"

#include "clang/AST/ASTContext.h"
#include "clang/AST/Decl.h"
#include "clang/AST/DeclCXX.h"
#include "clang/AST/Expr.h"
#include "clang/AST/ExprCXX.h"
#include "clang/AST/RecordLayout.h"
#include "clang/AST/Stmt.h"
#include "clang/Analysis/CFG.h"
#include "llvm/Support/Casting.h"

#include <algorithm>
#include <cctype>
#include <cstdint>
#include <iterator>
#include <map>
#include <optional>
#include <set>
#include <string>
#include <tuple>
#include <utility>
#include <vector>

namespace tartarus {
namespace {

using clang::CallExpr;
using clang::Expr;
using clang::FunctionDecl;
using clang::QualType;
using clang::Stmt;
using clang::VarDecl;
using llvm::dyn_cast;
using llvm::dyn_cast_or_null;
using llvm::isa;

constexpr uint64_t kFar = uint64_t{1} << 40; // the end of an object of unknown size, in bits
constexpr uint64_t kElements = 64;           // so many elements of an array are told apart
constexpr uint64_t kParts = 4096;            // and so many gaps in all its elements, however deep the array is
constexpr size_t kPlaceCap = 8;              // a pointer with more targets is not known
constexpr unsigned kVisitCap = 64;           // rounds for one block of the graph

// A product of sizes that ends at the end of everything instead of at zero.
uint64_t product(uint64_t a, uint64_t b) { return b != 0 && a > kFar / b ? kFar : a * b; }

// Bits of one object: ranges [first, second), sorted and apart.
class Bits {
  public:
    std::vector<std::pair<uint64_t, uint64_t>> parts;

    bool empty() const { return parts.empty(); }
    bool operator==(const Bits &o) const { return parts == o.parts; }
    bool operator!=(const Bits &o) const { return parts != o.parts; }

    void add(uint64_t from, uint64_t to) {
        if (from >= to) return;
        std::vector<std::pair<uint64_t, uint64_t>> out;
        for (const auto &r : parts) {
            if (r.second < from || r.first > to) {
                out.push_back(r);
                continue;
            }
            from = std::min(from, r.first);
            to = std::max(to, r.second);
        }
        out.emplace_back(from, to);
        std::sort(out.begin(), out.end());
        parts = std::move(out);
    }

    void add(const Bits &o) {
        if (o.parts.empty()) return;
        std::vector<std::pair<uint64_t, uint64_t>> all, out;
        std::merge(parts.begin(), parts.end(), o.parts.begin(), o.parts.end(), std::back_inserter(all));
        for (const auto &r : all) {
            if (!out.empty() && r.first <= out.back().second) out.back().second = std::max(out.back().second, r.second);
            else out.push_back(r);
        }
        parts = std::move(out);
    }

    void drop(uint64_t from, uint64_t to) {
        if (from >= to) return;
        std::vector<std::pair<uint64_t, uint64_t>> out;
        for (const auto &r : parts) {
            if (r.first < std::min(from, r.second)) out.emplace_back(r.first, std::min(from, r.second));
            if (std::max(to, r.first) < r.second) out.emplace_back(std::max(to, r.first), r.second);
        }
        parts = std::move(out);
    }

    void drop(const Bits &o) {
        for (const auto &r : o.parts) drop(r.first, r.second);
    }

    // The bits in [from, to), moved so that from becomes at.
    Bits cut(uint64_t from, uint64_t to, uint64_t at) const {
        Bits out;
        for (const auto &r : parts) {
            const uint64_t a = std::max(from, r.first), b = std::min(to, r.second);
            if (a < b) out.add(a - from + at, b >= kFar ? kFar : b - from + at);
        }
        return out;
    }
};

// What an object may still hold from before.
struct Old {
    Bits gaps, unset;

    bool operator==(const Old &o) const { return gaps == o.gaps && unset == o.unset; }
    void add(const Old &o) {
        gaps.add(o.gaps);
        unset.add(o.unset);
    }
    void drop(uint64_t from, uint64_t to) {
        gaps.drop(from, to);
        unset.drop(from, to);
    }
    Old cut(uint64_t from, uint64_t to, uint64_t at) const { return {gaps.cut(from, to, at), unset.cut(from, to, at)}; }
};

// A place in an object. "v<n>" is a variable, "e<n>" what an expression made,
// "*<object>+<bit>" what the pointer stored there pointed to at first.
struct Place {
    std::string object;
    uint64_t at = 0;
    bool exact = true;   // else: somewhere from at on
    uint64_t stride = 0; // not 0: at, or that many bits further once or more
    uint64_t count = 0;  // how many elements the index can name; 0: not known
    bool some = false;   // the index ends at a number that this function does not know
    bool one = false;    // the index is one number that this function does not know
    uint64_t leap = 0;   // bits from one round of the loop to the next, when it steps over elements
    uint64_t begin = 0, end = 0; // the array that it stands in; 0: none is known

    // No right program goes further from here.
    uint64_t top() const { return end != 0 ? end : kFar; }
    auto key() const { return std::tie(object, at, exact, stride, count, some, one, leap, begin, end); }
    bool operator<(const Place &o) const { return key() < o.key(); }
    bool operator==(const Place &o) const { return key() == o.key(); }
};
using Places = std::set<Place>;
using Spot = std::pair<std::string, uint64_t>; // an object and a bit in it

struct Info {
    QualType type;              // of the object; null when it is not known
    const VarDecl *var = nullptr;
    int param = -1;             // it lies behind this parameter
    int64_t member = -1;        // the pointer is this member (its bit) of the parameter
    bool behind = false;
    bool bytes = false;         // behind a pointer to bytes, or to void
    bool local = false;         // made by this function
    bool leaves = false;        // a buffer that the caller hands in to be filled
    std::string spoken;
};

struct State {
    std::map<std::string, Old> old;
    std::map<Spot, Places> points;
    std::map<Spot, uint64_t> numbers;
    std::map<const VarDecl *, Places> carries; // holds a byte that was read from a gap
    std::map<Places, uint64_t> either;         // one of these places was zeroed, that many bits

    bool operator==(const State &o) const {
        return old == o.old && points == o.points && numbers == o.numbers && carries == o.carries && either == o.either;
    }

    // The object gets other gaps.
    void soiled(const std::string &object) {
        for (auto it = either.begin(); it != either.end();) {
            const bool in = std::any_of(it->first.begin(), it->first.end(), [&](const Place &place) { return place.object == object; });
            it = in ? either.erase(it) : std::next(it);
        }
    }
};

struct Length {
    std::optional<uint64_t> bits;
    int param = -1; // the parameter that holds it, in bytes
};

// A static function sends what lies behind a parameter.
struct Send {
    int param = -1;
    int64_t member = -1;
    uint64_t from = 0, end = 0;
    Length length;
    std::string to;

    auto key() const { return std::tie(param, member, from, end, length.bits, length.param, to); }
    bool operator<(const Send &o) const { return key() < o.key(); }
};

// It copies the bytes behind one parameter to where another one points.
using Copy = std::pair<int, int>;

struct Summary {
    std::set<Send> sends;
    std::set<Copy> copies;
    std::map<int, Bits> stays;    // of the gaps behind a parameter: those that are left
    std::map<int, Bits> comes;    // gaps that the function itself makes
    std::map<int, Bits> touches;  // what it may write behind a parameter
    std::set<int> views;          // it may write where a pointer in this parameter points
    bool wild = false;            // it may write in a place that is not followed
};

// ---- names -----------------------------------------------------------------

struct SystemSink {
    const char *name;
    int data, length, times; // the arguments; times: -1 when the length is one number
};

// Functions of the C library and of the system that send, keep or compare the
// bytes that they are given.
const SystemSink kSystemSinks[] = {
    {"write", 1, 2, -1},          {"pwrite", 1, 2, -1},         {"pwrite64", 1, 2, -1},
    {"send", 1, 2, -1},           {"sendto", 1, 2, -1},         {"fwrite", 0, 1, 2},
    {"fwrite_unlocked", 0, 1, 2}, {"mq_send", 1, 2, -1},        {"mq_timedsend", 1, 2, -1},
    {"setxattr", 2, 3, -1},       {"lsetxattr", 2, 3, -1},      {"fsetxattr", 2, 3, -1},
    {"copy_to_user", 1, 2, -1},   {"_copy_to_user", 1, 2, -1},  {"copy_to_user_nofault", 1, 2, -1},
    {"nla_put", 3, 2, -1},        {"kernel_write", 1, 2, -1},   {"WriteFile", 1, 2, -1},
    {"memcmp", 0, 2, -1},         {"memcmp", 1, 2, -1},         {"bcmp", 0, 2, -1},
    {"bcmp", 1, 2, -1},           {"timingsafe_bcmp", 0, 2, -1}, {"timingsafe_bcmp", 1, 2, -1},
    {"timingsafe_memcmp", 0, 2, -1}, {"timingsafe_memcmp", 1, 2, -1},
    {"consttime_memequal", 0, 2, -1}, {"consttime_memequal", 1, 2, -1},
    {"memmem", 0, 1, -1},         {"memmem", 2, 3, -1},         {"memchr", 0, 2, -1},
};

// Those that are given a list of buffers.
const std::map<std::string, int> kListSinks = {
    {"writev", 1}, {"pwritev", 1}, {"pwritev2", 1}, {"sendmsg", 1}, {"sendmmsg", 1}, {"vmsplice", 1}, {"WSASend", 1},
};

struct Filler {
    const char *name;
    int data, length, times;
    bool text; // it stops behind the text; else its result says how far it came
};

const Filler kFillers[] = {
    {"read", 1, 2, -1, false},      {"pread", 1, 2, -1, false},    {"recv", 1, 2, -1, false},
    {"recvfrom", 1, 2, -1, false},  {"fread", 0, 1, 2, false},     {"readlink", 1, 2, -1, false},
    {"mq_receive", 1, 2, -1, false}, {"snprintf", 0, 1, -1, true}, {"vsnprintf", 0, 1, -1, true},
    {"sprintf", 0, -1, -1, true},   {"vsprintf", 0, -1, -1, true}, {"strcpy", 0, -1, -1, true},
    {"stpcpy", 0, -1, -1, true},    {"strcat", 0, -1, -1, true},   {"strlcpy", 0, 2, -1, true},
    {"strlcat", 0, 2, -1, true},    {"fgets", 0, 1, -1, true},     {"strerror_r", 1, 2, -1, true},
    {"getcwd", 0, 1, -1, true},     {"gethostname", 0, 1, -1, true}, {"strftime", 0, 1, -1, true},
    {"inet_ntop", 2, 3, -1, true},
};

std::vector<std::string> wordsOf(const std::string &name) {
    std::vector<std::string> out(1);
    for (size_t i = 0; i < name.size(); ++i) {
        const auto c = static_cast<unsigned char>(name[i]);
        const bool starts = std::isupper(c) && i > 0 && std::islower(static_cast<unsigned char>(name[i - 1]));
        if ((c == '_' || starts) && !out.back().empty()) out.emplace_back();
        if (c != '_') out.back() += static_cast<char>(std::tolower(c));
    }
    return out;
}

bool saysOneOf(const std::string &name, const std::set<std::string> &verbs) {
    for (const auto &word : wordsOf(name)) {
        if (verbs.count(word)) return true;
    }
    return false;
}

// "const void *" says less than "const t_u8 *": the bytes can also go to
// another place in memory. The name of the function tells.
bool saysOut(const std::string &name) {
    static const std::set<std::string> verbs = {
        "write", "send",   "emit",     "output", "out",  "print", "dump",    "log",       "save",    "publish", "post",
        "tx",    "upload", "transmit", "export", "hash", "crc",   "crc16",   "crc32",     "crc64",   "checksum", "digest",
        "mac",   "hmac",   "sign",     "sha1",   "md5",  "sha256", "sha512", "encrypt",   "encode",  "compress", "cmp",
        "equal", "eq",     "compare",  "reply",  "respond", "broadcast", "fnv", "fnv1a",  "siphash", "murmur",   "adler32",
        "persist", "flush", "serialize", "serialise", "sendto", "blake2", "blake3", "xxhash", "same", "memequal"};
    return saysOneOf(name, verbs);
}

std::string baseName(std::string name) {
    for (const char *prefix : {"__builtin___", "__builtin_", "__"}) {
        if (name.compare(0, std::string(prefix).size(), prefix) == 0) {
            name = name.substr(std::string(prefix).size());
            break;
        }
    }
    if (name.size() > 4 && name.compare(name.size() - 4, 4, "_chk") == 0) name.resize(name.size() - 4);
    return name;
}

// ---- types -----------------------------------------------------------------

bool isBytes(QualType pointee) {
    if (pointee.isNull()) return false;
    const QualType bare = pointee.getCanonicalType().getUnqualifiedType();
    if (bare->isAnyCharacterType()) return !bare->isWideCharType() && !bare->isChar16Type() && !bare->isChar32Type();
    return bare->isStdByteType();
}

bool pointsToBytes(QualType type, bool toConst) {
    if (type.isNull() || !type->isPointerType()) return false;
    const QualType pointee = type->getPointeeType();
    return isBytes(pointee) && pointee.isConstQualified() == toConst;
}

bool isNumber(QualType type) {
    return !type.isNull() && type->isIntegerType() && !type->isEnumeralType() && !type->isBooleanType();
}

// A view: one pointer to bytes, and one or two numbers. Returns the pointer.
const clang::FieldDecl *viewPointer(QualType type) {
    const auto *record = type.isNull() ? nullptr : type->getAsRecordDecl();
    if (!record || !record->isCompleteDefinition() || record->isUnion()) return nullptr;
    const clang::FieldDecl *found = nullptr;
    unsigned numbers = 0, fields = 0;
    for (const auto *field : record->fields()) {
        ++fields;
        if (field->getType()->isPointerType() && isBytes(field->getType()->getPointeeType())) {
            if (found) return nullptr;
            found = field;
        } else if (isNumber(field->getType()) || field->getType()->isEnumeralType()) {
            ++numbers;
        } else {
            return nullptr;
        }
    }
    return found && numbers > 0 && fields <= 3 ? found : nullptr;
}

struct Fill {
    bool known = false;
    uint64_t size = 0;
    Bits gaps;   // bits that a value does not fill for certain
    Bits nobody; // bits that no member holds at all
};

const char *const kPadding = "T-L1-PADDING-LEAK";
const char *const kUnset = "T-L1-OLD-BYTES";

struct Shared {
    Misra25Ctx &ctx;
    const std::string rule; // the one of the two that this run reports
    std::map<const clang::Type *, Fill> fills;
    std::map<const FunctionDecl *, Summary> sums;
    std::set<const FunctionDecl *> busy, called, addressed;
    std::set<const VarDecl *> remade; // static objects that some function sets as a whole
    std::set<unsigned> said;

    void say(const char *id, clang::SourceLocation loc, const std::string &message, const std::string &hint) {
        if (!said.insert(ctx.ast.getSourceManager().getExpansionLoc(loc).getRawEncoding()).second) return;
        if (rule == id) ctx.addM25Diag(id, loc, message, hint);
    }

    Shared(Misra25Ctx &context, const char *wanted) : ctx(context), rule(wanted) {}

    bool sized(QualType type) const {
        return !type.isNull() && !type->isDependentType() && !type->isUndeducedType() && !type->isIncompleteType() && !type->isFunctionType() &&
               !type->isVariablyModifiedType() && !type->isSizelessType() && !type->isVoidType();
    }

    // sure: filled whichever member of a union is set; some: filled by one of them.
    void fillInto(QualType type, uint64_t at, Bits &sure, Bits &some) {
        const auto &ast = ctx.ast;
        type = type.getCanonicalType().getUnqualifiedType();
        if (const auto *atomic = type->getAs<clang::AtomicType>()) return fillInto(atomic->getValueType(), at, sure, some);
        if (const auto *array = ast.getAsConstantArrayType(type)) {
            const uint64_t count = array->getSize().getLimitedValue(kFar);
            const Fill &one = fillOf(array->getElementType());
            if (!one.known || count == 0) return;
            const uint64_t each = std::max<uint64_t>(1, kParts / std::max<uint64_t>(1, one.gaps.parts.size()));
            const uint64_t full = one.gaps.empty() ? 0 : std::min({count, kElements, each});
            for (uint64_t k = 0; k < full; ++k) {
                Bits here, there;
                here.add(at + k * one.size, at + (k + 1) * one.size);
                there = here;
                here.drop(one.gaps.cut(0, one.size, at + k * one.size));
                there.drop(one.nobody.cut(0, one.size, at + k * one.size));
                sure.add(here);
                some.add(there);
            }
            sure.add(at + full * one.size, at + product(count, one.size));
            some.add(at + full * one.size, at + product(count, one.size));
            return;
        }
        if (const auto *record = type->getAsRecordDecl()) {
            record = record->getDefinition();
            if (!record || record->isInvalidDecl()) return;
            const clang::ASTRecordLayout &layout = ast.getASTRecordLayout(record);
            if (const auto *cxx = dyn_cast<clang::CXXRecordDecl>(record)) {
                if (cxx->isDynamicClass()) {
                    sure.add(at, at + ast.getTypeSize(ast.VoidPtrTy));
                    some.add(at, at + ast.getTypeSize(ast.VoidPtrTy));
                }
                for (const auto &base : cxx->bases()) {
                    const auto *parent = base.getType()->getAsCXXRecordDecl();
                    if (!parent || base.isVirtual() || parent->isEmpty()) continue;
                    fillInto(base.getType(), at + static_cast<uint64_t>(ast.toBits(layout.getBaseClassOffset(parent))), sure, some);
                }
            }
            bool first = true;
            Bits common;
            for (const auto *field : record->fields()) {
                const uint64_t from = at + layout.getFieldOffset(field->getFieldIndex());
                Bits all, any;
                if (field->isBitField()) {
                    if (field->isUnnamedBitField()) continue;
                    all.add(from, from + field->getBitWidthValue());
                    any = all;
                } else if (sized(field->getType())) {
                    fillInto(field->getType(), from, all, any);
                }
                some.add(any);
                if (!record->isUnion()) {
                    sure.add(all);
                    continue;
                }
                if (first) {
                    common = all;
                } else {
                    Bits rest = common;
                    rest.drop(all);
                    common.drop(rest);
                }
                first = false;
            }
            sure.add(common);
            return;
        }
        uint64_t size = ast.getTypeSize(type);
        if (const auto *pair = type->getAs<clang::ComplexType>()) {
            const uint64_t half = size / 2;
            fillInto(pair->getElementType(), at, sure, some);
            fillInto(pair->getElementType(), at + half, sure, some);
            return;
        }
        if (type->isRealFloatingType() && &ast.getFloatTypeSemantics(type) == &llvm::APFloat::x87DoubleExtended()) size = 80;
        sure.add(at, at + size);
        some.add(at, at + size);
    }

    const Fill &fillOf(QualType type) {
        static const Fill none;
        if (type.isNull()) return none;
        type = type.getCanonicalType().getUnqualifiedType();
        auto it = fills.find(type.getTypePtr());
        if (it != fills.end()) return it->second;
        Fill fill;
        if (sized(type)) {
            fill.known = true;
            fill.size = ctx.ast.getTypeSize(type);
            Bits sure, some;
            fillInto(type, 0, sure, some);
            fill.gaps.add(0, fill.size);
            fill.nobody = fill.gaps;
            fill.gaps.drop(sure);
            fill.nobody.drop(some);
        }
        return fills[type.getTypePtr()] = fill;
    }
};

// ---- the walk over one function ----------------------------------------------

class Flow {
  public:
    // dirty: what lies behind a parameter is old at first. A static function is
    // walked twice, and only the clean walk reports.
    Flow(Shared &all, const FunctionDecl *fd, bool startsDirty, bool isDeferred)
        : shared(all), ctx(all.ctx), func(fd), dirty(startsDirty), deferred(isDeferred) {}

    void run(Summary &out) {
        scan(func->getBody(), {});
        clang::CFG::BuildOptions opts;
        opts.setAllAlwaysAdd();
        auto graph = clang::CFG::buildCFG(func, func->getBody(), &ctx.ast, opts);
        if (!graph) return;
        std::map<const clang::CFGBlock *, State> entry;
        // The first time tells what the loops write; a loop is taken to run.
        for (int time = 0; time < 2; ++time) settle(*graph, entry);
        sum = &out;
        for (const clang::CFGBlock *block : *graph) {
            auto it = entry.find(block);
            if (it != entry.end()) through(*block, it->second, [](const clang::CFGBlock *, const State &) {});
        }
        auto last = entry.find(&graph->getExit());
        if (last == entry.end()) return;
        for (const auto &[object, old] : last->second.old) {
            const auto it = infos.find(object);
            if (it == infos.end() || it->second.param < 0 || it->second.member >= 0) continue;
            (dirty ? out.stays : out.comes)[it->second.param] = old.gaps;
        }
    }

  private:
    void settle(const clang::CFG &graph, std::map<const clang::CFGBlock *, State> &entry) {
        std::map<const clang::CFGBlock *, unsigned> visits;
        std::vector<const clang::CFGBlock *> work = {&graph.getEntry()};
        entry.clear();
        entry[&graph.getEntry()] = State();
        while (!work.empty()) {
            const clang::CFGBlock *block = work.back();
            work.pop_back();
            if (++visits[block] > kVisitCap) continue;
            through(*block, entry[block], [&](const clang::CFGBlock *next, const State &with) {
                auto it = entry.find(next);
                if (it == entry.end()) {
                    entry[next] = with;
                    work.push_back(next);
                    return;
                }
                State both = it->second;
                join(both, with);
                if (both == it->second) return;
                it->second = both;
                if (std::find(work.begin(), work.end(), next) == work.end()) work.push_back(next);
            });
        }
    }

    Shared &shared;
    Misra25Ctx &ctx;
    const FunctionDecl *func;
    const bool dirty, deferred;
    Summary *sum = nullptr; // set for the last round, the only one that reports
    State state;
    std::map<std::string, Info> infos;
    std::map<const VarDecl *, unsigned> varNumbers;
    std::map<const Expr *, unsigned> exprNumbers;
    std::map<const Stmt *, std::vector<const Stmt *>> looped;       // the loops around a statement
    std::map<const Stmt *, const Stmt *> heads;                     // a loop, or a part of its condition
    std::map<const Stmt *, std::set<std::tuple<std::string, uint64_t, uint64_t, bool>>> cleared; // what a loop writes
    const Stmt *current = nullptr;
    struct Bound {
        const Expr *end = nullptr;
        bool reaches = false; // i <= end
    };
    std::map<std::pair<const Stmt *, const VarDecl *>, Bound> bounds; // where a loop ends its index
    std::map<const Stmt *, std::map<const VarDecl *, const Expr *>> steps; // i += n at the end of a round
    std::set<const VarDecl *> changed;                              // variables that get a new value or whose address is taken
    std::map<const VarDecl *, std::vector<const Expr *>> varTests;  // what a variable is compared with
    std::map<const Expr *, std::vector<const Expr *>> callTests;    // what a call's result is compared with
    std::map<const Expr *, const VarDecl *> resultIn;               // the variable that takes a call's result

    // ---- facts about the text of the function ------------------------------

    static const VarDecl *varOf(const Expr *expr) {
        const auto *ref = expr ? dyn_cast<clang::DeclRefExpr>(expr->IgnoreParenCasts()) : nullptr;
        return ref ? dyn_cast<VarDecl>(ref->getDecl()) : nullptr;
    }

    void boundsIn(const Expr *cond, const Stmt *loop) {
        const auto *test = cond ? dyn_cast<clang::BinaryOperator>(cond->IgnoreParenCasts()) : nullptr;
        if (!test) return;
        if (test->getOpcode() == clang::BO_LAnd) {
            boundsIn(test->getLHS(), loop);
            boundsIn(test->getRHS(), loop);
            return;
        }
        const auto op = test->getOpcode();
        const VarDecl *var = varOf(test->getLHS());
        if (!var || (op != clang::BO_LT && op != clang::BO_LE && op != clang::BO_NE)) return;
        const Bound bound{test->getRHS(), op == clang::BO_LE};
        // Of two ends, i < n && i < 8, the one that is a number says more.
        auto it = bounds.emplace(std::make_pair(loop, var), bound).first;
        if (!constant(it->second.end)) it->second = bound;
    }

    // How far the loops around it let an index run.
    void limitIndex(Place &place, const Expr *index) {
        const VarDecl *var = varOf(index);
        const auto around = looped.find(index);
        place.one = var && var->hasLocalStorage() && !changed.count(var);
        if (!var || around == looped.end()) return;
        for (const Stmt *loop : around->second) {
            const auto by = steps[loop].find(var);
            const auto n = by != steps[loop].end() ? number(by->second) : std::nullopt;
            if (n && *n > 1) place.leap = product(*n, place.stride);
        }
        for (auto loop = around->second.rbegin(); loop != around->second.rend(); ++loop) {
            const auto it = bounds.find({*loop, var});
            if (it == bounds.end()) continue;
            if (const auto end = number(it->second.end)) {
                const uint64_t count = *end + (it->second.reaches ? 1 : 0);
                if (place.count == 0 || count < place.count) place.count = count;
                return;
            }
            // An end that is compared with the size elsewhere can be the size.
            const VarDecl *end = varOf(it->second.end);
            const std::vector<const Expr *> tests = end ? varTests[end] : std::vector<const Expr *>();
            place.some = place.count != 0 && std::none_of(tests.begin(), tests.end(), [&](const Expr *test) {
                const auto n = number(test);
                return test != it->second.end && n && *n >= place.count;
            });
            return;
        }
    }

    void headsIn(const Expr *cond, const Stmt *loop) {
        const auto *op = cond ? dyn_cast<clang::BinaryOperator>(cond->IgnoreParenCasts()) : nullptr;
        if (!op || !op->isLogicalOp()) return;
        heads[op] = loop;
        headsIn(op->getLHS(), loop);
        headsIn(op->getRHS(), loop);
    }

    static bool isLoop(const Stmt *stmt) {
        return isa<clang::ForStmt>(stmt) || isa<clang::WhileStmt>(stmt) || isa<clang::DoStmt>(stmt) || isa<clang::CXXForRangeStmt>(stmt);
    }

    void scan(const Stmt *stmt, std::vector<const Stmt *> loops) {
        if (!stmt) return;
        if (!loops.empty()) looped[stmt] = loops;
        if (isLoop(stmt)) {
            const Expr *cond = nullptr;
            if (const auto *loop = dyn_cast<clang::ForStmt>(stmt)) cond = loop->getCond();
            if (const auto *loop = dyn_cast<clang::WhileStmt>(stmt)) cond = loop->getCond();
            if (const auto *loop = dyn_cast<clang::DoStmt>(stmt)) cond = loop->getCond();
            boundsIn(cond, stmt);
            headsIn(cond, stmt);
            if (const auto *loop = dyn_cast<clang::ForStmt>(stmt)) {
                const auto *add = loop->getInc() ? dyn_cast<clang::BinaryOperator>(loop->getInc()->IgnoreParens()) : nullptr;
                const VarDecl *var = add && add->getOpcode() == clang::BO_AddAssign ? varOf(add->getLHS()) : nullptr;
                if (var) steps[stmt][var] = add->getRHS();
            }
            heads[stmt] = stmt;
            loops.push_back(stmt);
        }
        if (const auto *op = dyn_cast<clang::UnaryOperator>(stmt)) {
            if (op->isIncrementDecrementOp() || op->getOpcode() == clang::UO_AddrOf) changed.insert(varOf(op->getSubExpr()));
        }
        if (const auto *op = dyn_cast<clang::BinaryOperator>(stmt)) {
            if (op->isAssignmentOp()) changed.insert(varOf(op->getLHS()));
            if (op->isComparisonOp()) {
                for (const auto &[a, b] : {std::pair(op->getLHS(), op->getRHS()), std::pair(op->getRHS(), op->getLHS())}) {
                    if (const VarDecl *var = varOf(a)) varTests[var].push_back(b);
                    const Expr *bare = a->IgnoreParenCasts();
                    if (const auto *set = dyn_cast<clang::BinaryOperator>(bare)) {
                        if (set->getOpcode() == clang::BO_Assign) {
                            if (const VarDecl *var = varOf(set->getLHS())) varTests[var].push_back(b);
                        }
                    }
                    if (isa<CallExpr>(bare)) callTests[bare].push_back(b);
                }
            }
            if (op->getOpcode() == clang::BO_Assign) {
                if (const VarDecl *var = varOf(op->getLHS())) resultIn[op->getRHS()->IgnoreParenCasts()] = var;
            }
        }
        if (const auto *decl = dyn_cast<clang::DeclStmt>(stmt)) {
            for (const auto *one : decl->decls()) {
                const auto *var = dyn_cast<VarDecl>(one);
                if (var && var->getInit()) resultIn[var->getInit()->IgnoreParenCasts()] = var;
            }
        }
        for (const Stmt *child : stmt->children()) scan(child, loops);
    }

    // ---- objects -------------------------------------------------------------

    std::string objectOf(const VarDecl *var) {
        const std::string name = "v" + std::to_string(varNumbers.emplace(var, varNumbers.size()).first->second);
        if (!infos.count(name)) {
            Info info;
            info.type = var->getType().getNonReferenceType();
            info.var = var;
            info.local = var->isLocalVarDecl() && !var->isStaticLocal();
            info.spoken = "'" + var->getNameAsString() + "'";
            infos[name] = info;
        }
        return name;
    }

    std::string objectOf(const Expr *expr, QualType type, const std::string &spoken) {
        const std::string name = "e" + std::to_string(exprNumbers.emplace(expr, exprNumbers.size()).first->second);
        if (!infos.count(name)) {
            Info info;
            info.type = type;
            info.local = true;
            info.spoken = spoken;
            infos[name] = info;
        }
        return name;
    }

    int paramOf(const VarDecl *var) const {
        const auto *param = dyn_cast_or_null<clang::ParmVarDecl>(var);
        if (!param) return -1;
        for (unsigned i = 0; i < func->getNumParams(); ++i) {
            if (func->getParamDecl(i) == param) return static_cast<int>(i);
        }
        return -1;
    }

    // The object that the pointer at a spot pointed to when the function began.
    std::string behind(const Spot &spot, bool exact, QualType pointee) {
        const std::string name = "*" + spot.first + "+" + (exact ? std::to_string(spot.second) : std::string("?"));
        if (infos.count(name)) return name;
        const Info from = infos[spot.first];
        Info info;
        info.behind = true;
        info.bytes = isBytes(pointee) || pointee->isVoidType();
        if (!info.bytes) info.type = pointee;
        const int param = paramOf(from.var);
        if (param >= 0) {
            const bool view = viewPointer(from.type) != nullptr;
            if (from.type->isPointerType() || from.var->getType()->isReferenceType()) info.param = param;
            else if (view && exact) {
                info.param = param;
                info.member = static_cast<int64_t>(spot.second);
            }
            info.leaves = info.bytes && isBytes(pointee) && !pointee.isConstQualified() && (from.type->isPointerType() || view);
        } else if (from.param >= 0 && from.member < 0 && viewPointer(from.type)) {
            info.leaves = isBytes(pointee) && !pointee.isConstQualified();
        }
        info.spoken = from.behind || from.spoken.empty() ? "the object" : "what " + from.spoken + " points to";
        infos[name] = info;
        return name;
    }

    // What an object holds from before when the function begins.
    Old initial(const std::string &object) {
        Old old;
        const auto it = infos.find(object);
        if (it == infos.end()) return old;
        const Info &info = it->second;
        if (info.behind) {
            if (info.param >= 0 && !dirty) return old;
            if (info.bytes) {
                if (info.param >= 0) old.gaps.add(0, kFar);
                return old;
            }
            old.gaps = shared.fillOf(info.type).gaps;
            return old;
        }
        if (!info.var || info.local) return old;
        const bool param = isa<clang::ParmVarDecl>(info.var);
        if (param || shared.remade.count(info.var->getCanonicalDecl())) old.gaps = shared.fillOf(info.type).gaps;
        return old;
    }

    Old &oldOf(const std::string &object) {
        auto it = state.old.find(object);
        if (it == state.old.end()) it = state.old.emplace(object, initial(object)).first;
        return it->second;
    }

    void join(State &to, const State &from) {
        for (const auto &[object, old] : from.old) {
            auto it = to.old.find(object);
            if (it == to.old.end()) it = to.old.emplace(object, initial(object)).first;
            it->second.add(old);
        }
        for (auto &[object, old] : to.old) {
            if (!from.old.count(object)) old.add(initial(object));
        }
        const auto first = [](const Spot &spot) {
            Place place;
            place.object = "*" + spot.first + "+" + std::to_string(spot.second);
            return place;
        };
        for (const auto &[spot, places] : from.points) {
            auto it = to.points.find(spot);
            if (it == to.points.end()) it = to.points.emplace(spot, Places{first(spot)}).first;
            it->second.insert(places.begin(), places.end());
            limit(it->second);
        }
        for (auto &[spot, places] : to.points) {
            if (!from.points.count(spot)) places.insert(first(spot));
        }
        for (auto it = to.numbers.begin(); it != to.numbers.end();) {
            auto other = from.numbers.find(it->first);
            if (other == from.numbers.end() || other->second != it->second) it = to.numbers.erase(it);
            else ++it;
        }
        for (const auto &[var, places] : from.carries) to.carries[var].insert(places.begin(), places.end());
        for (auto it = to.either.begin(); it != to.either.end();) {
            const auto other = from.either.find(it->first);
            if (other != from.either.end()) it->second = std::min(it->second, other->second);
            it = other == from.either.end() ? to.either.erase(it) : std::next(it);
        }
    }

    static void limit(Places &places) {
        if (places.size() <= kPlaceCap) return;
        // Too many to follow: from now on it can be anything.
        Place unknown;
        unknown.object = "?";
        places = {unknown};
    }

    // ---- numbers -------------------------------------------------------------

    std::optional<uint64_t> constant(const Expr *expr) const {
        if (!expr || expr->isValueDependent() || expr->isTypeDependent() || !expr->getType()->isIntegralOrEnumerationType())
            return std::nullopt;
        Expr::EvalResult result;
        if (!expr->EvaluateAsInt(result, ctx.ast)) return std::nullopt;
        const llvm::APSInt value = result.Val.getInt();
        if (value.isNegative() || value.getActiveBits() > 62) return std::nullopt;
        return value.getZExtValue();
    }

    std::optional<uint64_t> number(const Expr *expr) {
        if (!expr) return std::nullopt;
        if (auto known = constant(expr)) return known;
        expr = expr->IgnoreParens();
        if (const auto *cast = dyn_cast<clang::CastExpr>(expr)) {
            if (cast->getCastKind() != clang::CK_LValueToRValue) {
                return cast->getSubExpr()->getType()->isIntegralOrEnumerationType() ? number(cast->getSubExpr()) : std::nullopt;
            }
            const Places from = lvalue(cast->getSubExpr());
            if (from.size() != 1 || !from.begin()->exact || from.begin()->stride != 0) return std::nullopt;
            auto it = state.numbers.find({from.begin()->object, from.begin()->at});
            return it == state.numbers.end() ? std::nullopt : std::optional<uint64_t>(it->second);
        }
        if (const auto *op = dyn_cast<clang::BinaryOperator>(expr)) {
            if (op->getOpcode() != clang::BO_Add && op->getOpcode() != clang::BO_Sub && op->getOpcode() != clang::BO_Mul)
                return std::nullopt;
            const auto a = number(op->getLHS()), b = number(op->getRHS());
            if (!a || !b || *a > (uint64_t{1} << 31) || *b > (uint64_t{1} << 31)) return std::nullopt;
            if (op->getOpcode() == clang::BO_Add) return *a + *b;
            if (op->getOpcode() == clang::BO_Mul) return *a * *b;
            return *a >= *b ? std::optional<uint64_t>(*a - *b) : std::nullopt;
        }
        return std::nullopt;
    }

    Length lengthOf(const Expr *expr) {
        Length length;
        if (auto bytes = number(expr)) {
            length.bits = product(*bytes, 8);
            return length;
        }
        length.param = paramOf(varOf(expr));
        return length;
    }

    // ---- places --------------------------------------------------------------

    static Places blurred(Places places) {
        Places out;
        for (Place place : places) {
            place.exact = false;
            place.stride = 0;
            place.count = 0;
            place.at = place.begin;
            out.insert(place);
        }
        return out;
    }

    // The places of element index of an array of elements of that many bits.
    Places element(const Places &base, const Expr *index, uint64_t bits, uint64_t extent) {
        const auto known = number(index);
        Places out;
        for (Place place : base) {
            if (!place.exact) {
                out.insert(place);
            } else if (known) {
                place.at = std::min(place.at + product(*known, bits), kFar);
                out.insert(place);
            } else if (place.stride != 0 || bits == 0) {
                place.exact = false;
                place.stride = 0;
                out.insert(place);
            } else {
                place.stride = bits;
                place.count = extent;
                limitIndex(place, index);
                out.insert(place);
            }
        }
        return out;
    }

    uint64_t sizeOf(QualType type) { return shared.fillOf(type).size; }

    // How many elements the array has that decays to this pointer; 0: not known.
    uint64_t extentOf(const Expr *pointer) const {
        const auto *cast = dyn_cast<clang::CastExpr>(pointer->IgnoreParens());
        if (!cast || cast->getCastKind() != clang::CK_ArrayToPointerDecay) return 0;
        const auto *array = ctx.ast.getAsConstantArrayType(cast->getSubExpr()->getType());
        return array ? array->getSize().getLimitedValue(kFar) : 0;
    }

    Places load(const Places &from, QualType pointee) {
        Places out;
        for (const Place &place : from) {
            if (place.object == "?") continue;
            const bool exact = place.exact && place.stride == 0;
            const Spot spot{place.object, exact ? place.at : 0};
            const std::string first = behind(spot, exact, pointee);
            auto it = state.points.find(spot);
            if (exact && it != state.points.end()) {
                out.insert(it->second.begin(), it->second.end());
                continue;
            }
            Place place2;
            place2.object = first;
            out.insert(place2);
        }
        limit(out);
        return out;
    }

    static const Expr *plain(const Expr *expr) {
        while (true) {
            expr = expr->IgnoreParens();
            if (const auto *e = dyn_cast<clang::ExprWithCleanups>(expr)) expr = e->getSubExpr();
            else if (const auto *e = dyn_cast<clang::MaterializeTemporaryExpr>(expr)) expr = e->getSubExpr();
            else if (const auto *e = dyn_cast<clang::CXXBindTemporaryExpr>(expr)) expr = e->getSubExpr();
            else if (const auto *e = dyn_cast<clang::ConstantExpr>(expr)) expr = e->getSubExpr();
            else return expr;
        }
    }

    Places lvalue(const Expr *expr) {
        expr = plain(expr);
        if (const auto *ref = dyn_cast<clang::DeclRefExpr>(expr)) {
            const auto *var = dyn_cast<VarDecl>(ref->getDecl());
            if (!var) return {};
            Place place;
            place.object = objectOf(var);
            if (var->getType()->isReferenceType()) return load({place}, var->getType()->getPointeeType());
            return {place};
        }
        if (const auto *member = dyn_cast<clang::MemberExpr>(expr)) {
            const auto *field = dyn_cast<clang::FieldDecl>(member->getMemberDecl());
            if (!field || field->getParent()->isDependentContext()) return {};
            Places out;
            const uint64_t offset = ctx.ast.getFieldOffset(field);
            for (Place place : member->isArrow() ? pointer(member->getBase()) : lvalue(member->getBase())) {
                if (place.exact) {
                    place.at += offset;
                    place.begin = place.end = 0;
                }
                out.insert(place);
            }
            return out;
        }
        if (const auto *sub = dyn_cast<clang::ArraySubscriptExpr>(expr)) {
            return element(pointer(sub->getBase()), sub->getIdx(), sizeOf(sub->getType()), extentOf(sub->getBase()));
        }
        if (const auto *op = dyn_cast<clang::UnaryOperator>(expr)) {
            if (op->getOpcode() == clang::UO_Deref) return pointer(op->getSubExpr());
            if (op->getOpcode() == clang::UO_Extension) return lvalue(op->getSubExpr());
            if (op->getOpcode() == clang::UO_PreInc || op->getOpcode() == clang::UO_PreDec) return lvalue(op->getSubExpr());
            return {};
        }
        if (const auto *cast = dyn_cast<clang::CastExpr>(expr)) return lvalue(cast->getSubExpr());
        if (const auto *op = dyn_cast<clang::BinaryOperator>(expr)) {
            if (op->getOpcode() == clang::BO_Comma) return lvalue(op->getRHS());
            if (op->isAssignmentOp()) return lvalue(op->getLHS());
            return {};
        }
        if (const auto *cond = dyn_cast<clang::AbstractConditionalOperator>(expr)) {
            Places out = lvalue(cond->getTrueExpr());
            const Places other = lvalue(cond->getFalseExpr());
            out.insert(other.begin(), other.end());
            return out;
        }
        if (isa<clang::CompoundLiteralExpr>(expr) || (isa<CallExpr>(expr) && expr->getType()->isRecordType())) {
            Place place;
            place.object = objectOf(expr, expr->getType(), "the object");
            return {place};
        }
        return {};
    }

    // The first element of an array that stands at these places.
    Places inArray(const Places &places, QualType type) {
        const uint64_t size = type->isConstantArrayType() ? sizeOf(type) : 0;
        Places out;
        for (Place place : places) {
            if (place.exact && (size == 0 || (place.stride != 0 && place.count == 0))) {
                place.begin = place.end = 0;
            } else if (place.exact) {
                place.begin = place.at;
                place.end = place.at + (place.stride == 0 ? 0 : product(place.count - 1, place.stride)) + size;
            }
            out.insert(place);
        }
        return out;
    }

    // The type of an object that was only bytes until a pointer to a record named it.
    void adopt(const Places &places, QualType pointer) {
        if (pointer.isNull() || !pointer->isPointerType()) return;
        const QualType pointee = pointer->getPointeeType();
        if (!pointee->isRecordType() || !shared.sized(pointee)) return;
        for (const Place &place : places) {
            auto it = infos.find(place.object);
            if (it != infos.end() && it->second.type.isNull() && !it->second.behind && place.exact && place.at == 0)
                it->second.type = pointee;
        }
    }

    // A user's own bzero(int, int) has the name of a function that takes a pointer.
    static bool pointing(const Expr *expr) { return !expr->getType()->getPointeeType().isNull(); }

    Places pointer(const Expr *expr) {
        expr = plain(expr);
        if (const auto *cast = dyn_cast<clang::CastExpr>(expr)) {
            const Expr *sub = cast->getSubExpr();
            switch (cast->getCastKind()) {
            case clang::CK_ArrayToPointerDecay: return inArray(lvalue(sub), sub->getType());
            case clang::CK_LValueToRValue:
                if (!pointing(cast)) return {};
                return load(lvalue(sub), cast->getType()->getPointeeType());
            case clang::CK_NullToPointer:
            case clang::CK_IntegralToPointer:
            case clang::CK_FunctionToPointerDecay: return {};
            default: break;
            }
            if (!sub->getType()->isPointerType()) return sub->isGLValue() ? lvalue(sub) : Places();
            const Places out = pointer(sub);
            adopt(out, cast->getType());
            return out;
        }
        if (const auto *op = dyn_cast<clang::UnaryOperator>(expr)) {
            if (op->getOpcode() == clang::UO_AddrOf) return lvalue(op->getSubExpr());
            if (op->isIncrementDecrementOp() && !pointing(op)) return {};
            if (op->isIncrementDecrementOp()) return blurred(load(lvalue(op->getSubExpr()), op->getType()->getPointeeType()));
            if (op->getOpcode() == clang::UO_Extension) return pointer(op->getSubExpr());
            return {};
        }
        if (const auto *op = dyn_cast<clang::BinaryOperator>(expr)) {
            if (op->getOpcode() == clang::BO_Assign) return pointer(op->getRHS());
            if (op->getOpcode() == clang::BO_Comma) return pointer(op->getRHS());
            if (!pointing(op)) return {};
            if (op->isCompoundAssignmentOp()) return blurred(load(lvalue(op->getLHS()), op->getType()->getPointeeType()));
            if (op->getOpcode() != clang::BO_Add && op->getOpcode() != clang::BO_Sub) return {};
            const bool left = op->getLHS()->getType()->isPointerType() || op->getLHS()->getType()->isArrayType();
            const Expr *base = left ? op->getLHS() : op->getRHS(), *index = left ? op->getRHS() : op->getLHS();
            if (op->getOpcode() == clang::BO_Sub) return number(index) == std::optional<uint64_t>(0) ? pointer(base) : blurred(pointer(base));
            const QualType pointee = op->getType()->getPointeeType();
            return element(pointer(base), index, pointee->isVoidType() ? 8 : sizeOf(pointee), extentOf(base));
        }
        if (const auto *cond = dyn_cast<clang::AbstractConditionalOperator>(expr)) {
            Places out = pointer(cond->getTrueExpr());
            const Places other = pointer(cond->getFalseExpr());
            out.insert(other.begin(), other.end());
            return out;
        }
        if (const auto *call = dyn_cast<CallExpr>(expr)) {
            const std::string name = baseName(calleeName(call));
            static const std::set<std::string> same = {"memcpy", "memmove", "memset", "strcpy", "strncpy", "strcat", "launder"};
            if (same.count(name) && call->getNumArgs() > 0) return pointer(call->getArg(0));
            const QualType pointee = call->getType()->isPointerType() ? call->getType()->getPointeeType() : QualType();
            Place place;
            place.object = objectOf(expr, pointee.isNull() || isBytes(pointee) || pointee->isVoidType() ? QualType() : pointee,
                                    "what " + calleeName(call) + "() gave back");
            return {place};
        }
        return {};
    }

    static std::string calleeName(const CallExpr *call) {
        if (const auto *fd = call->getDirectCallee()) return fd->getNameAsString();
        const Expr *callee = call->getCallee()->IgnoreParenCasts();
        if (const auto *op = dyn_cast<clang::UnaryOperator>(callee)) callee = op->getSubExpr()->IgnoreParenCasts();
        if (const auto *member = dyn_cast<clang::MemberExpr>(callee)) return member->getMemberDecl()->getNameAsString();
        if (const auto *ref = dyn_cast<clang::DeclRefExpr>(callee)) return ref->getDecl()->getNameAsString();
        return "";
    }

    // ---- values of structures --------------------------------------------------

    struct Value {
        Old old;
        std::map<uint64_t, Places> points;
        std::map<uint64_t, uint64_t> numbers;
    };

    Value unknownValue(QualType type) {
        Value out;
        out.old.gaps = shared.fillOf(type).gaps;
        return out;
    }

    Value take(const Places &from, QualType type) {
        const uint64_t size = sizeOf(type);
        if (from.empty()) return unknownValue(type);
        Value out;
        for (const Place &place : from) {
            if (place.object == "?") return unknownValue(type);
            const Old &old = oldOf(place.object);
            if (!place.exact) {
                out.old.add(unknownValue(type).old);
                continue;
            }
            const uint64_t times = place.stride == 0 ? 1 : std::min(place.count == 0 ? kElements : place.count, kElements);
            for (uint64_t k = 0; k < times; ++k) {
                const uint64_t at = place.at + k * place.stride;
                out.old.add(old.cut(at, at + size, 0));
            }
            if (from.size() != 1 || place.stride != 0) continue;
            for (const auto &[spot, places] : state.points) {
                if (spot.first == place.object && spot.second >= place.at && spot.second < place.at + size)
                    out.points[spot.second - place.at] = places;
            }
            for (const auto &[spot, value] : state.numbers) {
                if (spot.first == place.object && spot.second >= place.at && spot.second < place.at + size)
                    out.numbers[spot.second - place.at] = value;
            }
        }
        return out;
    }

    Value wholeOf(const Expr *expr, QualType type) {
        expr = plain(expr);
        if (const auto *cast = dyn_cast<clang::CastExpr>(expr)) {
            if (cast->getCastKind() == clang::CK_LValueToRValue) return take(lvalue(cast->getSubExpr()), type);
            return wholeOf(cast->getSubExpr(), type);
        }
        if (const auto *made = dyn_cast<clang::CXXConstructExpr>(expr)) {
            if (made->getNumArgs() == 1 && made->getConstructor()->isCopyOrMoveConstructor()) return wholeOf(made->getArg(0), type);
            return unknownValue(type);
        }
        if (const auto *list = dyn_cast<clang::InitListExpr>(expr)) {
            Value out;
            listInto(list, type, 0, out);
            return out;
        }
        if (const auto *literal = dyn_cast<clang::CompoundLiteralExpr>(expr)) {
            return expr->isGLValue() ? take(lvalue(expr), type) : wholeOf(literal->getInitializer(), type);
        }
        if (const auto *cond = dyn_cast<clang::AbstractConditionalOperator>(expr)) {
            Value out = wholeOf(cond->getTrueExpr(), type);
            out.old.add(wholeOf(cond->getFalseExpr(), type).old);
            out.points.clear();
            out.numbers.clear();
            return out;
        }
        if (const auto *op = dyn_cast<clang::BinaryOperator>(expr)) {
            if (op->getOpcode() == clang::BO_Comma) return wholeOf(op->getRHS(), type);
            if (op->getOpcode() == clang::BO_Assign) return take(lvalue(op->getLHS()), type);
        }
        if (isa<clang::StringLiteral>(expr)) return Value();
        if (isa<CallExpr>(expr) && type->isRecordType()) return take(lvalue(expr), type);
        if (expr->isGLValue()) return take(lvalue(expr), type);
        return unknownValue(type);
    }

    // An initialiser list sets every member, and says nothing about the bits
    // between them. What it leaves out is set like a static object, gaps too.
    // The empty list of C23 does that for the whole object.
    void listInto(const clang::InitListExpr *list, QualType type, uint64_t at, Value &out) {
        if (list->isSyntacticForm() && list->getSemanticForm()) list = list->getSemanticForm();
        const auto *written = list->isSemanticForm() && list->getSyntacticForm() ? list->getSyntacticForm() : list;
        if (written->getNumInits() == 0 && ctx.dialect == "c23") return;
        const auto part = [&](const Expr *init, QualType of, uint64_t bit) {
            if (!init || isa<clang::ImplicitValueInitExpr>(init) || isa<clang::NoInitExpr>(init)) return;
            const Expr *bare = plain(init);
            if (const auto *inner = dyn_cast<clang::InitListExpr>(bare)) {
                if (of->isRecordType() || of->isArrayType()) {
                    listInto(inner, of, bit, out);
                    return;
                }
                if (inner->getNumInits() == 1) bare = inner->getInit(0);
            }
            if (of->isRecordType() || of->isArrayType()) {
                const Value value = wholeOf(bare, of);
                out.old.add(value.old.cut(0, kFar, bit));
                for (const auto &[k, places] : value.points) out.points[bit + k] = places;
                for (const auto &[k, n] : value.numbers) out.numbers[bit + k] = n;
                return;
            }
            out.old.gaps.add(shared.fillOf(of).gaps.cut(0, kFar, bit));
            if (of->isPointerType()) out.points[bit] = pointer(bare);
            else if (auto n = number(bare)) out.numbers[bit] = *n;
        };
        if (const auto *array = ctx.ast.getAsConstantArrayType(type)) {
            const uint64_t size = sizeOf(array->getElementType());
            for (unsigned i = 0; i < list->getNumInits() && i < kElements; ++i) part(list->getInit(i), array->getElementType(), at + i * size);
            return;
        }
        const auto *record = type->getAsRecordDecl();
        if (!record || !record->isCompleteDefinition() || isDynamic(record)) return;
        Bits own;
        own.add(at, at + sizeOf(type));
        if (record->isUnion()) {
            const auto *field = list->getInitializedFieldInUnion();
            if (!field) return;
            if (list->getNumInits() > 0) part(list->getInit(0), field->getType(), at);
            own.drop(at, at + sizeOf(field->getType()));
            out.old.gaps.add(own);
            return;
        }
        unsigned next = 0;
        if (const auto *cxx = dyn_cast<clang::CXXRecordDecl>(record)) next = cxx->getNumBases();
        if (next != 0) {
            out.old.gaps.add(shared.fillOf(type).gaps.cut(0, kFar, at));
            return;
        }
        for (const auto *field : record->fields()) {
            const uint64_t bit = at + ctx.ast.getFieldOffset(field);
            if (field->isUnnamedBitField()) continue;
            own.drop(bit, bit + (field->isBitField() ? field->getBitWidthValue() : sizeOf(field->getType())));
            if (next < list->getNumInits() && !field->isBitField()) part(list->getInit(next), field->getType(), bit);
            ++next;
        }
        out.old.gaps.add(own);
    }

    static bool isDynamic(const clang::RecordDecl *record) {
        const auto *cxx = dyn_cast<clang::CXXRecordDecl>(record);
        return cxx && cxx->isDynamicClass();
    }

    void forget(const std::string &object, uint64_t from, uint64_t to) {
        for (auto it = state.points.lower_bound({object, from}); it != state.points.end() && it->first.first == object && it->first.second < to;)
            it = state.points.erase(it);
        for (auto it = state.numbers.lower_bound({object, from}); it != state.numbers.end() && it->first.first == object && it->first.second < to;)
            it = state.numbers.erase(it);
    }

    void setValue(const std::string &object, uint64_t at, uint64_t size, const Value &value) {
        forget(object, at, at + size);
        for (const auto &[bit, places] : value.points) state.points[{object, at + bit}] = places;
        for (const auto &[bit, n] : value.numbers) state.numbers[{object, at + bit}] = n;
    }

    // ---- what a statement does -------------------------------------------------

    void declare(const VarDecl *var) {
        if (var->isStaticLocal() || !var->isLocalVarDecl()) return;
        const QualType type = var->getType();
        const std::string object = objectOf(var);
        const Expr *init = var->getInit();
        if (type->isReferenceType()) {
            if (init) state.points[{object, 0}] = lvalue(init);
            return;
        }
        state.carries.erase(var);
        const Fill &fill = shared.fillOf(type);
        if (!fill.known) return;
        if (init) {
            const auto *made = dyn_cast<clang::CXXConstructExpr>(plain(init));
            if (made && made->getNumArgs() == 0 && made->getConstructor()->isTrivial()) init = nullptr;
        }
        Old old;
        forget(object, 0, kFar);
        if (!init) {
            old.gaps = fill.gaps;
            uint64_t end = fill.size;
            // Only the first elements of an array of structures are told apart.
            if (const auto *array = ctx.ast.getAsConstantArrayType(type)) {
                const uint64_t one = sizeOf(array->getElementType());
                if (!fill.gaps.empty() && one != 0) end = std::min(end, one * kElements);
            }
            old.unset.add(0, end);
            old.unset.drop(fill.gaps);
        } else if (type->isRecordType() || type->isArrayType() || type->isAnyComplexType()) {
            const Value value = wholeOf(init, type);
            old = value.old;
            setValue(object, 0, fill.size, value);
        } else {
            old.gaps = fill.gaps;
            Place place;
            place.object = object;
            keep(place, type, init, true);
        }
        state.old[object] = old;
    }

    // A pointer, a number or a byte is stored in a place that is known.
    void keep(const Place &place, QualType type, const Expr *value, bool strong) {
        const Spot spot{place.object, place.at};
        if (type->isPointerType()) {
            Places to = pointer(value);
            adopt(to, type);
            // One step further round after round: no longer a known place.
            const auto was = state.points.find(spot);
            if (was != state.points.end() && looped.count(value)) {
                Places kept;
                for (const Place &one : to) {
                    const bool moved = std::any_of(was->second.begin(), was->second.end(), [&](const Place &old) {
                        return old.object == one.object && !(old == one);
                    });
                    const Places next = moved ? blurred({one}) : Places{one};
                    kept.insert(next.begin(), next.end());
                }
                to = kept;
            }
            if (!strong) to.insert(state.points[spot].begin(), state.points[spot].end());
            limit(to);
            state.points[spot] = to;
            return;
        }
        const auto n = strong && type->isIntegralOrEnumerationType() ? number(value) : std::nullopt;
        if (n) state.numbers[spot] = *n;
        else state.numbers.erase(spot);
    }

    // What the function may write for its caller goes into its summary.
    void touch(const std::string &object, uint64_t from, uint64_t to) {
        if (!sum) return;
        const auto it = infos.find(object);
        if (it == infos.end() || it->second.param < 0) sum->wild = sum->wild || object[0] != 'v';
        else if (it->second.member >= 0) sum->views.insert(it->second.param);
        else sum->touches[it->second.param].add(from, to);
    }

    // A place that is not followed: a write to it can be a write to anything.
    bool lost(const Place &place) {
        if (place.object != "?") return false;
        if (sum) sum->wild = true;
        return true;
    }

    // The objects that a function can come to from these places.
    std::set<std::string> reached(const Places &from) const {
        std::set<std::string> out;
        std::vector<std::string> work;
        for (const Place &place : from) work.push_back(place.object);
        const size_t first = work.size();
        for (size_t i = 0; i < work.size() && i < kElements; ++i) {
            for (const auto &[spot, places] : state.points) {
                if (spot.first != work[i]) continue;
                for (const Place &place : places) {
                    if (place.object != "?" && out.insert(place.object).second) work.push_back(place.object);
                }
            }
        }
        for (size_t i = 0; i < first; ++i) out.erase(work[i]);
        return out;
    }

    // What an argument lets a function write that is not seen, or not followed.
    void mayReach(const Expr *arg) {
        const QualType type = arg->getType();
        Places from;
        if (type->isPointerType()) {
            from = pointer(arg);
        } else if (type->isRecordType()) {
            from = lvalue(viewBehind(arg));
            for (const Place &place : viewOf(arg).data) {
                if (place.object != "?") drop(place.object, place.exact ? place.at : 0, kFar, false, false);
            }
        }
        for (const std::string &object : reached(from)) {
            drop(object, 0, kFar, false, false);
            forget(object, 0, kFar);
        }
    }

    // Bits that a statement writes. A loop is taken to run, so behind it they
    // are written; of the gaps only what goes over the whole object counts.
    void drop(const std::string &object, uint64_t from, uint64_t to, bool gaps, bool whole) {
        touch(object, from, to);
        Old &old = oldOf(object);
        old.unset.drop(from, to);
        if (gaps) old.gaps.drop(from, to);
        const auto it = looped.find(current);
        if (it == looped.end()) return;
        for (const Stmt *loop : it->second) cleared[loop].insert({object, from, to, gaps && whole});
    }

    void drop(const std::string &object, const Bits &bits, bool gaps, bool whole) {
        for (const auto &r : bits.parts) drop(object, r.first, r.second, gaps, whole);
    }

    // The gaps and the unset bits that a store of those bits removes.
    void written(const Place &place, uint64_t width, const Bits &filled, bool bytes, bool inLoop, bool single) {
        if (!place.exact) return drop(place.object, place.at, place.top(), bytes && inLoop, true);
        if (place.stride == 0) return drop(place.object, filled.cut(0, width, place.at), single, false);
        // The rest can stay as it was.
        if ((place.some || place.one || place.leap > width) && place.count != 1 && !oldOf(place.object).unset.empty()) return;
        const bool all = inLoop || place.count == 1;
        if (place.stride == width || place.count == 0 || place.count > kElements) {
            const uint64_t end = place.count == 0 ? place.top() : place.at + product(place.count, place.stride);
            return drop(place.object, place.at, end, bytes && all, true);
        }
        for (uint64_t k = 0; k < place.count; ++k)
            drop(place.object, filled.cut(0, width, place.at + k * place.stride), all && single, true);
    }

    void store(const Expr *left, const Expr *right, clang::SourceLocation loc) {
        const QualType type = left->getType();
        const Places to = lvalue(left);
        const bool inLoop = looped.count(left) != 0;
        const bool single = to.size() == 1;
        if (type->isRecordType() || type->isAnyComplexType()) {
            const Fill fill = shared.fillOf(type);
            const Value value = wholeOf(right, type);
            for (const Place &place : to) {
                if (lost(place)) continue;
                state.soiled(place.object);
                Old &old = oldOf(place.object);
                if (single && place.exact && place.stride == 0) {
                    Bits stay = old.gaps.cut(place.at, place.at + fill.size, 0);
                    Bits real = stay;
                    real.drop(fill.nobody);
                    stay.drop(real);
                    touch(place.object, place.at, place.at + fill.size);
                    old.drop(place.at, place.at + fill.size);
                    old.gaps.add(stay.cut(0, fill.size, place.at));
                    old.add(value.old.cut(0, fill.size, place.at));
                    setValue(place.object, place.at, fill.size, value);
                    continue;
                }
                const uint64_t times = place.stride == 0 ? 1 : std::min(place.count == 0 ? kElements : place.count, kElements);
                for (uint64_t k = 0; k < times && place.exact; ++k)
                    old.gaps.add(value.old.gaps.cut(0, fill.size, place.at + k * place.stride));
                if (!place.exact) old.gaps.add(value.old.gaps);
                touch(place.object, place.at, kFar);
                old.unset.drop(place.at, place.stride == 0 && place.exact ? place.at + fill.size
                                         : place.count == 0             ? place.top()
                                                                        : place.at + product(place.count, place.stride));
            }
            return;
        }
        uint64_t width = sizeOf(type);
        if (width == 0) return;
        Bits filled;
        filled.add(0, width);
        filled.drop(shared.fillOf(type).gaps);
        if (const auto *field = left->getSourceBitField()) {
            width = field->getBitWidthValue();
            filled = Bits();
            filled.add(0, width);
        }
        const Places carried = isBytes(type) ? carriedFrom(right) : Places();
        const VarDecl *var = varOf(left);
        const bool scalar = var && !var->getType()->isReferenceType();
        if (scalar) {
            if (carried.empty()) state.carries.erase(var);
            else state.carries[var] = carried;
        } else if (!carried.empty()) {
            // One byte at a known place, or as many as the loop has rounds.
            if (single && to.begin()->exact && to.begin()->stride == 0) return copyBytes(to, carried, 8, loc, "this copy");
            Places from;
            for (Place place : carried) {
                place.count = 0;
                from.insert(place);
            }
            copyBytes(to, from, std::nullopt, loc, "this copy");
            return;
        }
        for (const Place &place : to) {
            if (lost(place)) continue;
            written(place, width, filled, isBytes(type), inLoop, single);
            if (place.exact && place.stride == 0) {
                if (!type->isPointerType() || single) forget(place.object, place.at, place.at + width);
                keep(place, type, right, single);
            } else {
                forget(place.object, place.at, kFar);
            }
        }
    }

    // The places in a gap that a byte was read from; none when it holds a value.
    Places carriedFrom(const Expr *expr) {
        expr = plain(expr);
        if (const auto *cast = dyn_cast<clang::CastExpr>(expr)) {
            const Expr *sub = cast->getSubExpr();
            if (cast->getCastKind() != clang::CK_LValueToRValue) return sub->getType()->isIntegralOrEnumerationType() ? carriedFrom(sub) : Places();
            if (!isBytes(sub->getType())) {
                const VarDecl *var = varOf(sub);
                auto it = var ? state.carries.find(var) : state.carries.end();
                return it == state.carries.end() ? Places() : it->second;
            }
            if (const auto *ref = dyn_cast<clang::DeclRefExpr>(sub->IgnoreParens())) {
                const auto *var = dyn_cast<VarDecl>(ref->getDecl());
                auto it = var ? state.carries.find(var) : state.carries.end();
                if (it != state.carries.end()) return it->second;
            }
            Places out;
            for (const Place &place : lvalue(sub)) {
                if (place.object != "?" && !hits(place, 8, oldOf(place.object).gaps).empty()) out.insert(place);
            }
            return out;
        }
        if (const auto *cond = dyn_cast<clang::AbstractConditionalOperator>(expr)) {
            Places out = carriedFrom(cond->getTrueExpr());
            const Places other = carriedFrom(cond->getFalseExpr());
            out.insert(other.begin(), other.end());
            return out;
        }
        return {};
    }

    // Those of the bits that so many bits from the place on can touch.
    static Bits hits(const Place &place, std::optional<uint64_t> width, const Bits &bits) {
        if (!place.exact) return bits.cut(place.at, place.top(), place.at);
        if (place.stride == 0) return bits.cut(place.at, width ? std::min(place.at + *width, kFar) : place.top(), place.at);
        Bits out;
        const uint64_t times = std::min(place.count == 0 ? kElements * 64 : place.count, kElements * 64);
        if (width && *width == place.stride) {
            const uint64_t end = place.count == 0 ? place.top() : place.at + product(place.count, place.stride);
            return bits.cut(place.at, end, place.at);
        }
        if (!width) return bits.cut(place.at, place.top(), place.at);
        for (uint64_t k = 0; k < times && k < kElements; ++k) {
            const uint64_t at = place.at + k * place.stride;
            out.add(bits.cut(at, at + *width, at));
        }
        return out;
    }

    // The bytes behind a parameter: not known here, the caller knows them.
    bool symbolic(const std::string &object) const {
        const auto it = infos.find(object);
        return dirty && it != infos.end() && it->second.param >= 0 && (it->second.bytes || deferred);
    }

    // Bytes are copied one by one, gaps and all.
    void copyBytes(const Places &to, const Places &from, std::optional<uint64_t> bits, clang::SourceLocation loc, const std::string &how) {
        for (const Place &target : to) {
            if (lost(target)) continue;
            state.soiled(target.object);
            const Info info = infos[target.object];
            Old arrives;
            bool caller = false;
            for (const Place &source : from) {
                if (source.object == "?") continue;
                if (symbolic(source.object)) {
                    const Info behindParam = infos[source.object];
                    if (info.param >= 0 && info.member < 0 && behindParam.member < 0 && sum) sum->copies.insert({info.param, behindParam.param});
                    caller = true;
                    continue;
                }
                const uint64_t end = bits && source.exact ? source.at + *bits : source.top();
                arrives.add(oldOf(source.object).cut(source.at, end, target.exact ? target.at : 0));
            }
            Old &old = oldOf(target.object);
            const bool strong = to.size() == 1 && target.exact && target.stride == 0;
            if (strong && bits) drop(target.object, target.at, target.at + *bits, true, false);
            else if (!target.some || old.unset.empty()) drop(target.object, target.at, target.top(), false, false);
            if (!strong || !bits) arrives.unset = Bits();
            old.add(arrives);
            if (strong && bits) forget(target.object, target.at, target.at + *bits);
            if (caller || arrives.gaps.empty() || !info.leaves || deferred) continue;
            for (const Place &source : from) {
                Length length;
                length.bits = bits;
                if (leak({source}, length, loc, how, true)) break;
            }
        }
    }

    // ---- findings --------------------------------------------------------------

    static std::string bytesOf(const Bits &bits) {
        const uint64_t first = bits.parts.front().first / 8, last = (bits.parts.front().second - 1) / 8;
        if (bits.parts.front().second >= kFar) return "bytes from " + std::to_string(first) + " on";
        if (first == last) return "byte " + std::to_string(first);
        return "bytes " + std::to_string(first) + " to " + std::to_string(last);
    }

    int lengthBeside(int param) const {
        const auto next = static_cast<unsigned>(param + 1);
        return next < func->getNumParams() && isNumber(func->getParamDecl(next)->getType()) ? param + 1 : -1;
    }

    // The bytes from these places on leave. Returns whether that is a finding.
    bool leak(const Places &from, const Length &length, clang::SourceLocation loc, const std::string &to, bool copied = false) {
        for (const Place &place : from) {
            if (place.object == "?" || !infos.count(place.object)) continue;
            const Info info = infos[place.object];
            Old &old = oldOf(place.object);
            const Fill &fill = shared.fillOf(info.type);
            Bits gaps = hits(place, length.bits, old.gaps);
            Bits unset = hits(place, length.bits, old.unset);
            // p points to one of two objects and was zeroed: so is what it sends.
            if (const auto zeroed = state.either.find(from); zeroed != state.either.end()) gaps.drop(place.at, std::min(place.at + zeroed->second, kFar));
            if (fill.known) {
                Bits values = unset;
                values.drop(fill.gaps);
                Bits between = unset;
                between.drop(values);
                gaps.add(between);
                unset = values;
            }
            if (!gaps.empty() && symbolic(place.object)) {
                if (!sum) continue;
                Send send;
                send.param = info.param;
                send.member = info.member;
                send.from = place.exact ? place.at : place.begin;
                send.end = place.end;
                send.length = length;
                if (place.stride != 0 || !place.exact) { // p[i], or *p behind ++p
                    send.length = Length();
                    if (place.exact && place.count != 0) send.length.bits = product(place.count, place.stride);
                }
                if (!send.length.bits && send.length.param < 0 && info.member < 0) send.length.param = lengthBeside(info.param);
                send.to = to;
                sum->sends.insert(send);
                continue;
            }
            if (deferred && dirty) continue; // the clean walk reports what the function does itself
            if (!gaps.empty()) {
                if (!sum) return true;
                const std::string what = "the bytes of " + info.spoken + (copied ? " go by " + to + " into a buffer that the caller gets back" : " go to " + to);
                shared.say(kPadding, loc,
                               what + ", and " + bytesOf(gaps) +
                                   (info.type.isNull() ? " of it came from between the members of a structure"
                                                       : " of it belong to no member of " + spelled(info.type)) +
                                   ": they hold whatever the memory held before, so old data leaves, and two equal "
                                   "values can look different",
                               "Write every member on its own, in a byte order that you choose, and compare and hash "
                               "member by member. Where the bytes of the whole object are needed, zero it with "
                               "t_secure_zero() (memset() outside Tier 0) before its members are set, and set them one "
                               "by one: an initialiser and an assignment of a whole structure bring old bytes back.");
                return true;
            }
            if (!unset.empty() && info.local && length.bits && place.exact) {
                if (!sum) return true;
                shared.say(kUnset, loc,
                               "the bytes of " + info.spoken + (copied ? " go by " : " go to ") + to + ", but there is a way through this function on which nothing has written " + bytesOf(unset) +
                                   " of it: old data of this program leaves with them",
                               "Send only as many bytes as were written (keep the count that the filling call gives "
                               "back), or give the whole object a value first.");
                return true;
            }
        }
        return false;
    }

    std::string spelled(QualType type) const {
        clang::PrintingPolicy policy(ctx.ast.getLangOpts());
        policy.SuppressTagKeyword = false;
        return "'" + type.getUnqualifiedType().getAsString(policy) + "'";
    }

    // ---- calls -------------------------------------------------------------------

    struct View {
        Places data;
        Length length;
    };

    View viewAt(const Places &objects, QualType type) {
        View out;
        const auto *field = viewPointer(type);
        if (!field) return out;
        const uint64_t offset = ctx.ast.getFieldOffset(field);
        Places spots;
        for (Place place : objects) {
            if (!place.exact || place.object == "?") return out;
            place.at += offset;
            spots.insert(place);
        }
        out.data = load(spots, field->getType()->getPointeeType());
        for (const auto *other : field->getParent()->fields()) {
            if (other == field || objects.size() != 1 || out.length.bits || !isNumber(other->getType())) continue;
            const auto it = state.numbers.find({objects.begin()->object, objects.begin()->at + ctx.ast.getFieldOffset(other)});
            if (it != state.numbers.end()) out.length.bits = product(it->second, 8);
        }
        return out;
    }

    // A view that is given by value.
    static const Expr *viewBehind(const Expr *arg) {
        const Expr *bare = plain(arg);
        if (const auto *made = dyn_cast<clang::CXXConstructExpr>(bare)) {
            if (made->getNumArgs() == 1) bare = plain(made->getArg(0));
        }
        while (const auto *cast = dyn_cast<clang::CastExpr>(bare)) bare = plain(cast->getSubExpr());
        return bare;
    }

    View viewOf(const Expr *arg) {
        const Places from = lvalue(viewBehind(arg));
        if (!from.empty()) return viewAt(from, arg->getType());
        View out;
        const auto *field = viewPointer(arg->getType());
        const Value value = wholeOf(arg, arg->getType());
        if (!field) return out;
        const auto it = value.points.find(ctx.ast.getFieldOffset(field));
        if (it != value.points.end()) out.data = it->second;
        for (const auto &[bit, n] : value.numbers) out.length.bits = product(n, 8);
        return out;
    }

    // Whether T-L1-NO-MEMCMP-STRUCT already names this call.
    static bool namedByMemcmp(const CallExpr *call) {
        for (unsigned i = 0; i < call->getNumArgs() && i < 2; ++i) {
            const QualType type = call->getArg(i)->IgnoreParenCasts()->getType();
            if (type->isPointerType() && type->getPointeeType()->isRecordType()) return true;
        }
        return false;
    }

    void zero(const Expr *target, const Expr *length) {
        const Places to = pointer(target);
        const auto bytes = number(length);
        const bool strong = to.size() == 1;
        if (!strong && std::all_of(to.begin(), to.end(), [](const Place &place) { return place.exact && place.stride == 0 && place.object != "?"; }))
            state.either[to] = bytes ? product(*bytes, 8) : kFar;
        for (const Place &place : to) {
            if (lost(place)) continue;
            const bool inLoop = looped.count(current) != 0;
            if (!place.exact) {
                drop(place.object, 0, kFar, strong && inLoop, true);
            } else if (place.stride == 0) {
                drop(place.object, place.at, bytes ? place.at + product(*bytes, 8) : kFar, strong, false);
            } else {
                for (uint64_t k = 0; k < kElements && (place.count == 0 || k < place.count); ++k) {
                    const uint64_t at = place.at + k * place.stride;
                    drop(place.object, at, at + (bytes ? product(*bytes, 8) : place.stride), strong && inLoop, true);
                }
            }
            forget(place.object, place.exact ? place.at : 0, kFar);
        }
    }

    // read() and its like fill as much as their result says, snprintf() and its
    // like as far as the text goes.
    void fill(const Filler &how, const CallExpr *call) {
        const auto arg = [&](int i) { return i >= 0 && static_cast<unsigned>(i) < call->getNumArgs() ? call->getArg(static_cast<unsigned>(i)) : nullptr; };
        if (!arg(how.data)) return;
        auto bytes = number(arg(how.length));
        if (bytes && how.times >= 0) {
            const auto items = number(arg(how.times));
            bytes = items ? std::optional<uint64_t>(product(*bytes, *items)) : std::nullopt;
        }
        uint64_t sure = 0;
        const uint64_t item = how.times >= 0 ? number(arg(how.length)).value_or(1) : 1; // fread() counts items
        if (!how.text) {
            std::vector<const Expr *> tests = callTests[call];
            const auto it = resultIn.find(call);
            if (it != resultIn.end()) tests.insert(tests.end(), varTests[it->second].begin(), varTests[it->second].end());
            for (const Expr *test : tests) {
                const auto n = number(test);
                sure = n || test->isIntegerConstantExpr(ctx.ast) ? std::max(sure, product(product(n.value_or(0), item), 8)) : kFar;
                if (sure >= kFar) break;
            }
        }
        for (const Place &place : pointer(arg(how.data))) {
            if (lost(place)) continue;
            forget(place.object, place.exact ? place.at : 0, kFar);
            if (!place.exact || place.stride != 0 || !infos[place.object].local) {
                drop(place.object, 0, kFar, false, false);
                continue;
            }
            if (!how.text) {
                drop(place.object, place.at, std::min(place.at + sure, kFar), sure != 0, false);
                continue;
            }
            // The text and its end fill all bytes at most; that they fill the
            // last one is what nobody can count on.
            const uint64_t size = sizeOf(infos[place.object].type);
            const uint64_t end = bytes ? std::min(place.at + product(*bytes, 8), size == 0 ? kFar : size) : size;
            const auto *text = how.length < 0 && arg(1) ? dyn_cast<clang::StringLiteral>(arg(1)->IgnoreParenCasts()) : nullptr;
            if (text) drop(place.object, place.at, place.at + (text->getByteLength() + 1) * 8, true, false);
            else drop(place.object, place.at, end >= 8 ? end - 8 : 0, false, false);
        }
    }

    // A function that is not seen, or is of the library: what it is given to
    // write in is written.
    void mayWrite(const CallExpr *call, const clang::FunctionProtoType *proto) {
        for (unsigned i = 0; i < call->getNumArgs(); ++i) {
            const Expr *arg = call->getArg(i);
            QualType type = proto && i < proto->getNumParams() ? proto->getParamType(i) : arg->getType();
            mayReach(arg);
            Places to;
            if (type->isReferenceType() && !type->getPointeeType().isConstQualified()) to = lvalue(arg);
            else if (type->isPointerType() && !type->getPointeeType().isConstQualified()) to = pointer(arg);
            if (to.empty()) continue;
            const Expr *bare = arg->IgnoreParenCasts();
            const auto *address = dyn_cast<clang::UnaryOperator>(bare);
            uint64_t width = kFar;
            const auto next = i + 1 < call->getNumArgs() && isNumber(call->getArg(i + 1)->getType()) ? number(call->getArg(i + 1)) : std::nullopt;
            if (address && address->getOpcode() == clang::UO_AddrOf && !isa<clang::ArraySubscriptExpr>(address->getSubExpr()->IgnoreParens()))
                width = sizeOf(address->getSubExpr()->getType());
            if (next && isBytes(type->getPointeeType())) width = product(*next, 8);
            if (width == 0) width = kFar;
            for (const Place &place : to) {
                if (lost(place)) continue;
                const uint64_t from = place.exact ? place.at : 0;
                const uint64_t end = place.exact && place.stride == 0 ? std::min(place.at + width, kFar) : kFar;
                drop(place.object, from, end, false, false);
                forget(place.object, from, end);
                // Bytes that were filled as bytes are filled without a gap.
                const Info &info = infos[place.object];
                if (isBytes(type->getPointeeType()) && to.size() == 1 && info.local && shared.fillOf(info.type).gaps.empty())
                    drop(place.object, from, end, true, false);
            }
        }
    }

    // The types of its parameters say what a function that is not seen does
    // with bytes: "const t_u8 *" and a length, or a view, are bytes to use.
    void bySignature(const CallExpr *call, const clang::FunctionProtoType *proto, const std::string &name) {
        if (!proto) return;
        const unsigned count = std::min(proto->getNumParams(), call->getNumArgs());
        const auto type = [&](unsigned i) { return proto->getParamType(i); };
        bool fills = false;
        int target = -1;
        for (unsigned i = 0; i < count; ++i) {
            if (type(i)->isFunctionPointerType()) return; // it asks a function of the caller, member by member
            const bool raw = pointsToBytes(type(i), false) || (type(i)->isVoidPointerType() && !type(i)->getPointeeType().isConstQualified());
            if (raw && target < 0 && i + 1 < count) target = static_cast<int>(i);
            fills = fills || raw;
        }
        const std::string shown = name.empty() ? "the function behind a pointer" : name + "()";
        const bool out = saysOut(name);
        const auto *made = viewPointer(call->getType());
        for (unsigned i = 0; i < count; ++i) {
            const Expr *arg = call->getArg(i);
            if (viewPointer(type(i))) {
                const View view = viewOf(arg);
                if (viewPointer(type(i))->getType()->getPointeeType().isConstQualified() || out) leak(view.data, view.length, call->getBeginLoc(), shown);
                continue;
            }
            if (type(i)->isPointerType() && type(i)->getPointeeType().isConstQualified() && viewPointer(type(i)->getPointeeType())) {
                const View view = viewAt(pointer(arg), type(i)->getPointeeType());
                leak(view.data, view.length, call->getBeginLoc(), shown);
                continue;
            }
            const bool bytes = pointsToBytes(type(i), true);
            const bool any = type(i)->isVoidPointerType() && type(i)->getPointeeType().isConstQualified();
            if (!bytes && !any) continue;
            unsigned at = i + 1;
            while (at < count && type(at) == type(i)) ++at; // two texts of one length
            const bool range = at > i + 1 && bytes && (at >= count || !isNumber(type(at)));
            if (!range && (at >= count || !isNumber(type(at)))) continue;
            const Length length = range ? Length() : lengthOf(call->getArg(at));
            const Places from = pointer(arg);
            if (made) {
                // A view is made of them; it still points to the same bytes.
                const std::string object = objectOf(plain(call), call->getType(), "the view");
                state.points[{object, ctx.ast.getFieldOffset(made)}] = from;
                for (const auto *field : made->getParent()->fields()) {
                    if (field != made && isNumber(field->getType()) && length.bits)
                        state.numbers[{object, ctx.ast.getFieldOffset(field)}] = *length.bits / 8;
                }
                return;
            }
            if (fills && !out) {
                if (target >= 0) copyBytes(pointer(call->getArg(static_cast<unsigned>(target))), from, length.bits, call->getBeginLoc(), shown);
                continue;
            }
            if (bytes || out) leak(from, length, call->getBeginLoc(), shown);
        }
    }

    Places argument(const Expr *arg, QualType type) {
        return type->isReferenceType() ? lvalue(arg) : pointer(arg);
    }

    void apply(const FunctionDecl *callee, const Summary &with, const CallExpr *call) {
        const std::string shown = callee->getNameAsString() + "()";
        const auto valid = [&](int i) { return i >= 0 && static_cast<unsigned>(i) < call->getNumArgs() && static_cast<unsigned>(i) < callee->getNumParams(); };
        for (const Send &send : with.sends) {
            if (!valid(send.param)) continue;
            const Expr *arg = call->getArg(static_cast<unsigned>(send.param));
            Length length = send.length;
            Places from;
            if (send.member >= 0) {
                const View view = viewOf(arg);
                from = view.data;
                if (!length.bits) length = view.length;
            } else {
                from = argument(arg, callee->getParamDecl(static_cast<unsigned>(send.param))->getType());
                if (!length.bits && valid(length.param)) length = lengthOf(call->getArg(static_cast<unsigned>(length.param)));
            }
            Places moved;
            for (Place place : from) {
                if (send.end != 0 && place.exact && place.stride == 0) {
                    place.begin = place.at + send.from;
                    place.end = place.at + send.end;
                }
                if (place.exact) place.at += send.from;
                moved.insert(place);
            }
            leak(moved, length, call->getBeginLoc(), shown);
        }
        for (const Copy &copy : with.copies) {
            if (!valid(copy.first) || !valid(copy.second)) continue;
            copyBytes(argument(call->getArg(static_cast<unsigned>(copy.first)), callee->getParamDecl(static_cast<unsigned>(copy.first))->getType()),
                      argument(call->getArg(static_cast<unsigned>(copy.second)), callee->getParamDecl(static_cast<unsigned>(copy.second))->getType()),
                      std::nullopt, call->getBeginLoc(), shown);
        }
        for (unsigned i = 0; i < callee->getNumParams() && i < call->getNumArgs(); ++i) {
            const QualType type = callee->getParamDecl(i)->getType();
            if (!type->isPointerType() && !type->isReferenceType()) continue;
            if (type->getPointeeType().isConstQualified()) continue;
            const auto stays = with.stays.find(static_cast<int>(i)), comes = with.comes.find(static_cast<int>(i));
            const Places to = argument(call->getArg(i), type);
            for (const Place &place : to) {
                if (place.object == "?" || !place.exact) continue;
                const uint64_t size = type->getPointeeType()->isRecordType() ? sizeOf(type->getPointeeType()) : kFar;
                if (stays != with.stays.end() && to.size() == 1) {
                    const uint64_t times = place.stride == 0 ? 1 : std::min(place.count == 0 ? kElements : place.count, kElements);
                    for (uint64_t k = 0; k < times; ++k) {
                        const uint64_t at = place.at + k * place.stride;
                        Bits gone = oldOf(place.object).gaps.cut(at, std::min(at + size, kFar), 0);
                        gone.drop(stays->second);
                        drop(place.object, gone.cut(0, kFar, at), true, place.stride != 0);
                    }
                }
                if (comes == with.comes.end() || comes->second.empty()) continue;
                oldOf(place.object).gaps.add(comes->second.cut(0, kFar, place.at));
                if (infos[place.object].leaves && !deferred) leak({place}, Length(), call->getBeginLoc(), shown, true);
            }
        }
    }

    // writev(), sendmsg(): the buffers stand in a list, the list in a header.
    void throughList(const Places &from, const std::string &name, clang::SourceLocation loc, int depth) {
        const uint64_t word = ctx.ast.getTypeSize(ctx.ast.VoidPtrTy);
        for (const Place &place : from) {
            const auto it = infos.find(place.object);
            if (it == infos.end() || it->second.type.isNull()) continue;
            const QualType type = ctx.ast.getBaseElementType(it->second.type);
            const auto *record = type->getAsRecordDecl();
            if (!record) continue;
            const std::string tag = record->getNameAsString();
            const bool list = tag == "iovec" || tag == "_WSABUF" || tag == "WSABUF" || tag == "kvec";
            std::vector<std::pair<Spot, Places>> found;
            for (const auto &entry : state.points) {
                if (entry.first.first == place.object) found.push_back(entry);
            }
            for (const auto &[spot, places] : found) {
                if (!list) {
                    if (depth < 2) throughList(places, name, loc, depth + 1);
                    continue;
                }
                Length length;
                for (const uint64_t at : {spot.second + word, spot.second >= word ? spot.second - word : kFar}) {
                    const auto n = state.numbers.find({spot.first, at});
                    if (n != state.numbers.end() && !length.bits) length.bits = product(n->second, 8);
                }
                leak(places, length, loc, name + "()");
            }
        }
    }

    void results(const CallExpr *call, const std::string &name) {
        const QualType type = call->getType();
        if (type->isRecordType()) {
            const std::string object = objectOf(plain(call), type, "the result of " + name + "()");
            forget(object, 0, kFar);
            state.old[object] = unknownValue(type).old;
            return;
        }
        if (!type->isPointerType()) return;
        static const std::set<std::string> raw = {"malloc", "aligned_alloc", "memalign", "valloc", "alloca", "kmalloc", "reallocarray", "realloc"};
        const Places made = pointer(call);
        if (made.size() != 1 || made.begin()->object[0] != 'e') return;
        const std::string object = made.begin()->object;
        forget(object, 0, kFar);
        Old old;
        const Info &info = infos[object];
        if (raw.count(name)) {
            const auto bytes = call->getNumArgs() == 0 ? std::nullopt : number(call->getArg(call->getNumArgs() - 1));
            old.unset.add(0, bytes ? product(*bytes, 8) : kFar);
        } else if (name != "calloc" && !info.type.isNull()) { // calloc() clears the gaps too
            old.gaps = shared.fillOf(info.type).gaps;
        }
        state.old[object] = old;
    }

    void called(const CallExpr *call);

    void readBytes(const Expr *expr, clang::SourceLocation loc, const std::string &how) {
        const Places from = carriedFrom(expr);
        if (from.empty()) return;
        Length length;
        length.bits = 8;
        leak(from, length, loc, how);
    }

    void transfer(const Stmt *stmt) {
        current = stmt;
        if (const auto *decl = dyn_cast<clang::DeclStmt>(stmt)) {
            for (const auto *one : decl->decls()) {
                if (const auto *var = dyn_cast<VarDecl>(one)) declare(var);
            }
            return;
        }
        if (const auto *op = dyn_cast<clang::BinaryOperator>(stmt)) {
            if (op->isTypeDependent()) return;
            if (op->getOpcode() == clang::BO_Assign) return store(op->getLHS(), op->getRHS(), op->getOperatorLoc());
            if (op->isCompoundAssignmentOp()) {
                readBytes(op->getRHS(), op->getOperatorLoc(), "a calculation");
                change(op->getLHS());
                return;
            }
            if (op->isLogicalOp() || op->getOpcode() == clang::BO_Comma) return;
            const std::string how = op->isComparisonOp() ? "a comparison" : "a calculation";
            readBytes(op->getLHS(), op->getOperatorLoc(), how);
            readBytes(op->getRHS(), op->getOperatorLoc(), how);
            return;
        }
        if (const auto *op = dyn_cast<clang::UnaryOperator>(stmt)) {
            if (op->isIncrementDecrementOp()) change(op->getSubExpr());
            return;
        }
        if (const auto *swap = dyn_cast<clang::AtomicExpr>(stmt)) return exchanged(swap);
        if (const auto *call = dyn_cast<CallExpr>(stmt)) return called(call);
        if (const auto *literal = dyn_cast<clang::CompoundLiteralExpr>(stmt)) {
            if (!literal->isGLValue() || literal->isFileScope() || !shared.sized(literal->getType())) return;
            const std::string object = objectOf(literal, literal->getType(), "the object");
            const Value value = wholeOf(literal->getInitializer(), literal->getType());
            setValue(object, 0, sizeOf(literal->getType()), value);
            state.old[object] = value.old;
        }
    }

    // p++, p += n, i++: what it was is not known any more.
    void change(const Expr *what) {
        for (const Place &place : lvalue(what)) {
            if (place.object == "?") continue;
            if (!place.exact || place.stride != 0) {
                forget(place.object, place.exact ? place.at : 0, kFar);
                continue;
            }
            const Spot spot{place.object, place.at};
            if (what->getType()->isPointerType()) state.points[spot] = blurred(load({place}, what->getType()->getPointeeType()));
            else state.numbers.erase(spot);
        }
        if (const VarDecl *var = varOf(what)) state.carries.erase(var);
    }

    // A compare-and-exchange compares every byte of the object.
    void exchanged(const clang::AtomicExpr *swap) {
        if (!swap->isCmpXChg() || !sum || (deferred && dirty)) return;
        QualType type = swap->getValueType().getCanonicalType().getUnqualifiedType();
        if (const auto *atomic = type->getAs<clang::AtomicType>()) type = atomic->getValueType();
        const Fill &fill = shared.fillOf(type);
        if (!type->isRecordType() || fill.gaps.empty()) return;
        shared.say(kPadding, swap->getBeginLoc(),
                       "the exchange compares the bytes of a " + spelled(type) + ", and " + bytesOf(fill.gaps) +
                           " of it belong to no member: they hold whatever the memory held before, so two equal values "
                           "can look different and the exchange fails",
                       "Give the type no gap (put members of one size side by side and name the rest as a member that "
                       "is always 0), or exchange a number that all members are packed into.");
    }

    // ---- the graph ------------------------------------------------------------------

    // The pointer that is null when the condition has this answer.
    static const Expr *nullWhen(const Expr *cond, bool answer) {
        while (cond) {
            cond = cond->IgnoreParenImpCasts();
            const auto *op = dyn_cast<clang::UnaryOperator>(cond);
            if (!op || op->getOpcode() != clang::UO_LNot) break;
            cond = op->getSubExpr();
            answer = !answer;
        }
        if (!cond) return nullptr;
        if (cond->getType()->isPointerType()) return answer ? nullptr : cond;
        const auto *op = dyn_cast<clang::BinaryOperator>(cond);
        if (!op || !op->isEqualityOp() || (op->getOpcode() == clang::BO_EQ) != answer) return nullptr;
        const Expr *a = op->getLHS(), *b = op->getRHS();
        const auto null = [](const Expr *e) {
            const Expr *bare = e->IgnoreParenCasts();
            const auto *zero = dyn_cast<clang::IntegerLiteral>(bare);
            return (zero && zero->getValue() == 0) || isa<clang::CXXNullPtrLiteralExpr>(bare) || isa<clang::GNUNullExpr>(bare);
        };
        if (a->getType()->isPointerType() && null(b)) return a;
        if (b->getType()->isPointerType() && null(a)) return b;
        return nullptr;
    }

    template <typename F> void through(const clang::CFGBlock &block, const State &from, F enter) {
        state = from;
        for (const auto &element : block) {
            if (const auto each = element.getAs<clang::CFGStmt>()) transfer(each->getStmt());
        }
        const State after = state;
        const Stmt *term = block.getTerminatorStmt();
        const auto head = heads.find(term);
        const Expr *tested = lastCondition(block);
        if (!tested) tested = dyn_cast_or_null<Expr>(block.getTerminatorCondition());
        unsigned index = 0;
        for (const clang::CFGBlock *next : block.succs()) {
            const bool answer = index++ == 0;
            if (!next) continue;
            state = after;
            if (block.succ_size() == 2 && !answer && head != heads.end()) {
                for (const auto &[object, a, b, gaps] : cleared[head->second]) {
                    Old &old = oldOf(object);
                    old.unset.drop(a, b);
                    if (gaps) old.gaps.drop(a, b);
                }
            }
            if (block.succ_size() == 2 && !(term && isa<clang::SwitchStmt>(term))) {
                if (const Expr *null = tested ? nullWhen(tested, answer) : nullptr) {
                    for (const Place &place : pointer(null)) {
                        // There is no object on this way.
                        const auto it = infos.find(place.object);
                        if (it != infos.end() && (it->second.behind || !it->second.var)) state.old[place.object] = Old();
                    }
                }
            }
            enter(next, state);
        }
    }
};

const Summary &summaryOf(Shared &shared, const FunctionDecl *fd) {
    const FunctionDecl *key = fd->getCanonicalDecl();
    auto it = shared.sums.find(key);
    if (it != shared.sums.end()) return it->second;
    shared.busy.insert(key);
    Summary sum;
    const bool deferred = !fd->isExternallyVisible() && shared.called.count(key) != 0 && shared.addressed.count(key) == 0;
    Flow(shared, fd, true, deferred).run(sum);
    if (deferred) Flow(shared, fd, false, true).run(sum);
    shared.busy.erase(key);
    return shared.sums[key] = sum;
}

void Flow::called(const CallExpr *call) {
    if (call->isTypeDependent()) return;
    if (const auto *op = dyn_cast<clang::CXXOperatorCallExpr>(call)) {
        if (op->getOperator() == clang::OO_Equal && op->getNumArgs() == 2 && op->getArg(0)->getType()->isRecordType()) {
            const auto *method = dyn_cast_or_null<clang::CXXMethodDecl>(op->getDirectCallee());
            if (method && (method->isDefaulted() || method->isTrivial())) store(op->getArg(0), op->getArg(1), op->getOperatorLoc());
        }
        return;
    }
    const FunctionDecl *fd = call->getDirectCallee();
    const std::string full = calleeName(call), name = baseName(full);
    const auto loc = call->getBeginLoc();
    const auto arg = [&](int i) { return i >= 0 && static_cast<unsigned>(i) < call->getNumArgs() ? call->getArg(static_cast<unsigned>(i)) : nullptr; };
    QualType type = fd ? fd->getType() : call->getCallee()->getType();
    if (type->isPointerType()) type = type->getPointeeType();
    const auto *proto = type->getAs<clang::FunctionProtoType>();

    results(call, name);
    if ((name == "memset" || name == "memset_explicit" || name == "explicit_memset") && arg(2)) return zero(arg(0), arg(2));
    // By their whole names: "clear" in the name of another function can mean one bit.
    static const std::set<std::string> zeroing = {"t_secure_zero", "bzero", "explicit_bzero", "memzero_explicit", "SecureZeroMemory",
                                                  "RtlSecureZeroMemory", "RtlZeroMemory"};
    if (zeroing.count(name) && arg(1)) return zero(arg(0), arg(1));
    if (name == "memset_s" && arg(3)) return zero(arg(0), arg(3));
    if ((name == "memcpy" || name == "memmove" || name == "mempcpy") && arg(2)) return copyBytes(pointer(arg(0)), pointer(arg(1)), lengthOf(arg(2)).bits, loc, full + "()");
    if (name == "memcpy_s" && arg(3)) return copyBytes(pointer(arg(0)), pointer(arg(2)), lengthOf(arg(3)).bits, loc, full + "()");
    if (name == "bcopy" && arg(2)) return copyBytes(pointer(arg(1)), pointer(arg(0)), lengthOf(arg(2)).bits, loc, full + "()");

    for (unsigned i = 0; i < call->getNumArgs(); ++i) {
        if (call->getArg(i)->getType()->isIntegralOrEnumerationType()) readBytes(call->getArg(i), loc, full + "()");
    }
    bool known = false;
    for (const SystemSink &sink : kSystemSinks) {
        if (name != sink.name || !arg(sink.data) || !arg(sink.length)) continue;
        known = true;
        if (!arg(sink.data)->getType()->isPointerType() || (name == "memcmp" && full == "memcmp" && namedByMemcmp(call))) continue;
        Length length = lengthOf(arg(sink.length));
        if (sink.times >= 0) {
            const auto items = number(arg(sink.times));
            if (items && length.bits) length.bits = product(*length.bits, *items);
            else length = Length();
        }
        leak(pointer(arg(sink.data)), length, loc, full + "()");
    }
    if (isa<clang::CXXMemberCallExpr>(call) && (name == "write" || name == "sputn") && arg(1) && arg(0)->getType()->isPointerType()) {
        known = true;
        leak(pointer(arg(0)), lengthOf(arg(1)), loc, full + "()");
    }
    const auto list = kListSinks.find(name);
    if (list != kListSinks.end() && arg(list->second)) {
        throughList(pointer(arg(list->second)), full, loc, 0);
        known = true;
    }
    if (known) return mayWrite(call, proto);
    for (const Filler &how : kFillers) {
        if (name == how.name) return fill(how, call);
    }
    const auto &sm = ctx.ast.getSourceManager();
    const FunctionDecl *body = nullptr;
    const bool system = fd && (sm.isInSystemHeader(fd->getLocation()) || (fd->getBuiltinID() != 0 && !fd->hasBody()));
    if (fd && !system && fd->hasBody(body) && !body->isDependentContext() && shared.busy.count(fd->getCanonicalDecl()) == 0) {
        const Summary with = summaryOf(shared, body);
        apply(body, with, call);
        for (unsigned i = 0; i < call->getNumArgs() && proto && i < proto->getNumParams(); ++i) {
            const QualType one = proto->getParamType(i);
            if (with.wild || with.views.count(static_cast<int>(i))) mayReach(call->getArg(i));
            if (!(one->isPointerType() || one->isReferenceType()) || one->getPointeeType().isConstQualified()) continue;
            const Places to = argument(call->getArg(i), one);
            const auto touched = with.touches.find(static_cast<int>(i));
            for (const Place &place : to) {
                if (lost(place)) continue;
                forget(place.object, place.exact ? place.at : 0, kFar);
                if (with.wild || to.size() != 1 || !place.exact || place.stride != 0)
                    drop(place.object, place.exact ? place.at : 0, kFar, false, false);
                else if (touched != with.touches.end()) drop(place.object, touched->second.cut(0, kFar, place.at), false, false);
            }
        }
        return;
    }
    if (!system) bySignature(call, proto, full);
    mayWrite(call, proto);
}

// Static functions that something else than a call names, and static objects
// that are assigned as a whole.
void survey(Shared &shared, const Stmt *stmt, bool callee) {
    if (!stmt) return;
    if (const auto *ref = dyn_cast<clang::DeclRefExpr>(stmt)) {
        if (const auto *fd = dyn_cast<FunctionDecl>(ref->getDecl())) (callee ? shared.called : shared.addressed).insert(fd->getCanonicalDecl());
        return;
    }
    if (const auto *op = dyn_cast<clang::BinaryOperator>(stmt)) {
        if (op->getOpcode() == clang::BO_Assign && op->getLHS()->getType()->isRecordType()) {
            const Expr *base = op->getLHS()->IgnoreParens();
            while (true) {
                if (const auto *member = dyn_cast<clang::MemberExpr>(base); member && !member->isArrow()) base = member->getBase()->IgnoreParens();
                else if (const auto *sub = dyn_cast<clang::ArraySubscriptExpr>(base)) base = sub->getBase()->IgnoreParenImpCasts();
                else break;
            }
            const auto *ref = dyn_cast<clang::DeclRefExpr>(base);
            const auto *var = ref ? dyn_cast<VarDecl>(ref->getDecl()) : nullptr;
            if (var && var->hasGlobalStorage()) shared.remade.insert(var->getCanonicalDecl());
        }
    }
    if (const auto *call = dyn_cast<CallExpr>(stmt)) {
        survey(shared, call->getCallee()->IgnoreParenImpCasts(), true);
        for (const Expr *arg : call->arguments()) survey(shared, arg, false);
        return;
    }
    for (const Stmt *child : stmt->children()) survey(shared, child, false);
}

void check(Misra25Ctx &ctx, const char *rule) {
    Shared shared(ctx, rule);
    std::vector<const FunctionDecl *> own;
    for (const FunctionDecl *fd : ctx.functions) {
        if (!fd->doesThisDeclarationHaveABody() || fd->isDependentContext() || fd->isInvalidDecl()) continue;
        survey(shared, fd->getBody(), false);
        if (ctx.locInSlice(fd->getLocation(), true)) own.push_back(fd);
    }
    for (const clang::Decl *decl : ctx.ast.getTranslationUnitDecl()->decls()) {
        const auto *var = dyn_cast<VarDecl>(decl);
        if (var && var->getInit()) survey(shared, var->getInit(), false);
    }
    for (const FunctionDecl *fd : own) summaryOf(shared, fd);
}

} // namespace

void checkPaddingLeak(Misra25Ctx &ctx) { check(ctx, kPadding); }

void checkOldBytes(Misra25Ctx &ctx) { check(ctx, kUnset); }

} // namespace tartarus

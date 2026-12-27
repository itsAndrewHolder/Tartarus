// Dir 4.13 (CP 8.21a, CP 9.16): the resource pairs that headers declare with
// @tartarus-resource. One walk over the control flow graph of each function,
// path by path: a state is what is held, what was given back and what is
// known about the status variables. Four findings: a resource can reach the
// end of its function still held, it is given back twice, it is used after it
// was given back, or its handle is lost while it is held.
//
// A function with a body in the same file is summed up first: what it takes
// for its caller, and what it gives back. So a pin that a static helper took
// is followed in the function that called the helper.
//
// Values are compared by their text ("{3}" is variable 3, "(*{3}).fd" a member
// behind a pointer). A text with "?" is not known; such a resource matches any
// release of its pair, so what cannot be told apart is not reported.
//
// The pairs of the system and of C11 (CP 9.17) stand in a table here, because
// their headers declare nothing. A header of the slice cannot make them milder.
#include "resources.h"

#include "branch.h"
#include "checks_misra25.h"
#include "checks_threads.h"
#include "json_out.h"

#include "clang/AST/ASTContext.h"
#include "clang/AST/Decl.h"
#include "clang/AST/Expr.h"
#include "clang/AST/Stmt.h"
#include "clang/Analysis/CFG.h"
#include "llvm/Support/Casting.h"

#include <algorithm>
#include <cstdint>
#include <map>
#include <optional>
#include <set>
#include <string>
#include <tuple>
#include <vector>

namespace tartarus {
namespace {

using clang::CallExpr;
using clang::Expr;
using clang::FunctionDecl;
using clang::QualType;
using clang::Stmt;
using clang::VarDecl;

// How the two calls of a pair are tied together.
enum class Kind {
    Handle, // the acquirer writes or returns a value, the releaser is given it
    Object, // the object behind a pointer is the resource (an open store)
    Lock,   // the running function holds the object behind a pointer
    Key,    // a value that both calls are given (a page number)
    Whole,  // nothing names it: one resource for the program
};

// Which results of a call say that it took (or gave back) the resource.
// A call, ordered by where it stands: the order of addresses differs from run to run.
struct Site {
    const CallExpr *call = nullptr;

    Site(const CallExpr *at = nullptr) : call(at) {}
    operator const CallExpr *() const { return call; }
    const CallExpr *operator->() const { return call; }
    bool operator<(const Site &o) const {
        const auto at = [](const CallExpr *c) { return c ? c->getExprLoc().getRawEncoding() : 0U; };
        return std::make_pair(at(call), call) < std::make_pair(at(o.call), o.call);
    }
};

struct Result {
    bool always = true;
    bool pointer = false; // a returned pointer: not null
    bool number = false;  // a returned handle: a negative number is a failure
    std::set<int64_t> values;
    std::set<int64_t> never; // always, but for these: what a helper returns for "nothing"

    auto key() const { return std::tie(always, pointer, number, values, never); }
    bool operator<(const Result &o) const { return key() < o.key(); }
    bool operator==(const Result &o) const { return key() == o.key(); }
};

struct Rel {
    enum Op { EQ, NE, LT, LE, GT, GE } op;
    int64_t value;
};

bool holds(int64_t a, const Rel &rel) {
    switch (rel.op) {
    case Rel::EQ: return a == rel.value;
    case Rel::NE: return a != rel.value;
    case Rel::LT: return a < rel.value;
    case Rel::LE: return a <= rel.value;
    case Rel::GT: return a > rel.value;
    case Rel::GE: return a >= rel.value;
    }
    return true;
}

// Whether a call whose result satisfies rel can have succeeded.
bool canSucceed(const Result &res, const Rel &rel) {
    if (res.pointer) return rel.op != Rel::EQ; // null, or MAP_FAILED and its like
    if (res.number) {
        switch (rel.op) {
        case Rel::EQ: return rel.value >= 0;
        case Rel::LT: return rel.value > 0;
        case Rel::LE: return rel.value >= 0;
        default: return true;
        }
    }
    if (res.always) return rel.op != Rel::EQ || res.never.count(rel.value) == 0;
    return std::any_of(res.values.begin(), res.values.end(),
                       [&rel](int64_t v) { return holds(v, rel); });
}

// What is known about a variable that holds a number, a status or a pointer.
struct Fact {
    std::optional<std::string> is;  // "#<number>" or "&<object>"
    std::set<std::string> isNot;

    auto key() const { return std::tie(is, isNot); }
    bool operator<(const Fact &o) const { return key() < o.key(); }
    bool operator==(const Fact &o) const { return key() == o.key(); }
    bool empty() const { return !is && isNot.empty(); }
};

// A call whose result tells whether the resource changed hands, and the places
// that hold this result.
struct Cond {
    Site call;
    std::set<std::string> ties;
    Result result;

    auto key() const { return std::tie(call, ties, result); }
    bool operator<(const Cond &o) const { return key() < o.key(); }
    bool operator==(const Cond &o) const { return key() == o.key(); }
};

struct Held {
    unsigned pair = 0;
    Site call;
    std::set<std::string> names;    // the places of the handle, or the one identity
    std::set<std::string> lent;     // pointers that are good while it is held
    std::vector<Cond> conds;        // it is held when each of them says so
    std::string home;               // Key with an object: what has to outlive it
    bool loose = false;             // its name changed in a loop, or an element's index is not known
    std::string moved;              // "", "ret" or "away"
    std::vector<Cond> unless;       // "away": it stays here when this call failed
    std::string part;               // "ret": the member of the result that it is

    auto key() const { return std::tie(pair, call, names, lent, conds, home, loose, moved, unless, part); }
    bool operator<(const Held &o) const { return key() < o.key(); }
    bool operator==(const Held &o) const { return key() == o.key(); }
};

struct Given {
    unsigned pair = 0;
    Site call;
    std::set<std::string> names;
    std::vector<Cond> conds;
    bool borrowed = false; // the function had not taken it: its caller had

    auto key() const { return std::tie(pair, call, names, conds, borrowed); }
    bool operator<(const Given &o) const { return key() < o.key(); }
    bool operator==(const Given &o) const { return key() == o.key(); }
};

struct Dead { // a lent pointer whose resource was given back
    unsigned pair = 0;
    Site call;
    std::string name;

    auto key() const { return std::tie(pair, call, name); }
    bool operator<(const Dead &o) const { return key() < o.key(); }
    bool operator==(const Dead &o) const { return key() == o.key(); }
};

struct State {
    std::set<Held> held;
    std::set<Given> given;
    std::set<Dead> dead;
    std::set<unsigned> swept; // pairs of which everything was given back at once
    std::set<std::pair<unsigned, std::set<std::string>>> tried; // the release was called and failed
    std::map<const VarDecl *, Fact> facts;
    // A variable that holds the same value as another one, by the other's name.
    std::map<const VarDecl *, std::string> same;
    // The comparison whose answer a variable holds: failed = (r != OK).
    std::map<const VarDecl *, const Expr *> means;
    // Until the end of a statement: the side that c ? a : b took, and the
    // answers of the conditions in it.
    std::map<const Expr *, const Expr *> sides;
    std::map<const Expr *, bool> truths;
    // The conditions on this path that ask something else than whether a call
    // worked. many: too many paths to tell them apart.
    std::set<std::pair<const Stmt *, bool>> asked;
    bool many = false;
    // The result, once a return statement was passed.
    bool returned = false;
    Fact ret;
    std::string retPlace;
    const CallExpr *retCall = nullptr;

    auto key() const {
        return std::tie(held, given, dead, swept, tried, facts, same, means, sides, truths, asked, many, returned, ret, retPlace,
                        retCall);
    }
    bool operator<(const State &o) const { return key() < o.key(); }
};

// How one function of a pair is called.
struct Shape {
    Kind kind = Kind::Whole;
    std::vector<unsigned> out; // Handle: the parameters it is written through
    bool returns = false;      // Handle: it is the result
    int arg = -1;              // the handle given back, the object or the key
    int where = -1;            // Key: the container
    int home = -1;             // Key: the object that has to outlive it
    bool byAddress = false;    // Handle: the releaser is given its address
    std::vector<unsigned> lends; // parameters that a lent pointer is written through
    bool lendsResult = false;
    Result result;
};

// What a function with a body does for its caller. In the names "{p}" of a
// parameter stands for the argument.
struct Taken {
    unsigned pair = 0;
    std::string how; // "ret", "at" (a place of the caller's) or "id"
    std::set<std::string> names;
    auto key() const { return std::tie(pair, how, names); }
    bool operator<(const Taken &o) const { return key() < o.key(); }
};
struct Back {
    unsigned pair = 0;
    std::set<std::string> names;
    auto key() const { return std::tie(pair, names); }
    bool operator<(const Back &o) const { return key() < o.key(); }
    bool operator==(const Back &o) const { return key() == o.key(); }
};
struct Summary {
    std::map<Taken, Result> takes;
    std::set<Back> mayGive;
    std::set<Back> mustGive;
    // What is not given back although nothing but a failed call stopped the
    // function from doing it, and the results with which it ends then.
    std::map<Back, Result> stays;
    std::set<unsigned> maySweep, mustSweep; // pairs of which everything is given back
    bool operator==(const Summary &o) const {
        return std::equal(takes.begin(), takes.end(), o.takes.begin(), o.takes.end(),
                          [](const auto &a, const auto &b) {
                              return a.first.key() == b.first.key() && a.second == b.second;
                          }) &&
               mayGive == o.mayGive && mustGive == o.mustGive && stays == o.stays && maySweep == o.maySweep &&
               mustSweep == o.mustSweep;
    }
};

// What the system and C11 hand out, by the names of the calls. fopen() and
// malloc() are not here: L1-clang-tidy and the sanitizers follow them. "#0" is
// the first parameter, and in ok= the number 0: these headers name neither.
struct SystemPair {
    const char *fields;
    bool result;
};
const SystemPair kSystemPairs[] = {
    {"acquire=open,open64,openat,openat64,creat,creat64,dup,socket,accept,accept4,mkstemp,mkostemp,shm_open,"
     "memfd_create,posix_openpt,epoll_create,epoll_create1,eventfd,timerfd_create,inotify_init,inotify_init1;"
     "release=close;keeps=fdopen:#0,fdopendir:#0,pthread_create:#3,thrd_create:#2",
     true},
    {"acquire=mmap,mmap64;release=munmap;ok=#0;keeps=pthread_create:#3,thrd_create:#2", true}, // one that failed took nothing back; close() always does
    {"acquire=opendir,fdopendir;release=closedir;keeps=pthread_create:#3,thrd_create:#2", true},
    {"acquire=popen;release=pclose;keeps=pthread_create:#3,thrd_create:#2", true},
    {"acquire=pthread_mutex_lock,pthread_mutex_trylock,pthread_mutex_timedlock,pthread_mutex_clocklock;"
     "release=pthread_mutex_unlock;lock=#0;ok=#0",
     false},
    {"acquire=pthread_rwlock_rdlock,pthread_rwlock_tryrdlock,pthread_rwlock_timedrdlock,pthread_rwlock_wrlock,"
     "pthread_rwlock_trywrlock,pthread_rwlock_timedwrlock;release=pthread_rwlock_unlock;lock=#0;ok=#0",
     false},
    {"acquire=pthread_spin_lock,pthread_spin_trylock;release=pthread_spin_unlock;lock=#0;ok=#0", false},
    {"acquire=mtx_lock,mtx_trylock,mtx_timedlock;release=mtx_unlock;lock=#0;ok=#0", false},
};

// The name of a resource that the program has once.
const char *const kWhole = "whole";

bool unknown(const std::string &text) { return text.find('?') != std::string::npos; }

bool contains(const std::vector<std::string> &list, const std::string &name) {
    return std::find(list.begin(), list.end(), name) != list.end();
}

void replaceAll(std::string &text, const std::string &from, const std::string &to) {
    for (size_t at = text.find(from); at != std::string::npos; at = text.find(from, at + to.size()))
        text.replace(at, from.size(), to);
}

std::string behind(const std::string &pointer) {
    if (!pointer.empty() && pointer[0] == '&') return pointer.substr(1);
    return "(*" + pointer + ")";
}

class Walk {
    static constexpr size_t kFactCap = 200;  // paths of a block before their facts are dropped
    static constexpr size_t kPathCap = 4000; // before the function is called too tangled

    Misra25Ctx &ctx;
    std::vector<ResourcePair> pairs;
    size_t declared = 0; // so many of them come from headers, the rest from the table
    std::map<std::string, const FunctionDecl *> decls;
    std::map<std::string, int64_t> enumerators;
    std::map<std::string, const clang::EnumDecl *> enumOf;
    std::map<std::pair<unsigned, std::string>, std::optional<Shape>> takeShapes, giveShapes;
    std::map<const FunctionDecl *, Summary> summaries;
    // The parameters whose value, or what they point to, a function with a body
    // stores where it outlives the call.
    std::map<const FunctionDecl *, std::set<unsigned>> keeps;

    std::map<const VarDecl *, unsigned> numbers;
    std::vector<const VarDecl *> vars;

    // Of the function at hand.
    const FunctionDecl *func = nullptr;
    // Where the result of a call goes. Not listed: an argument or a condition.
    struct Goes {
        enum { Dropped, Returned, Place } to = Dropped;
        const Expr *place = nullptr; // Place: this one, or the one named text
        std::string text;
        std::string part;            // the member of it
        const void *owner = nullptr; // the assignment or the variable
    };
    std::map<const CallExpr *, Goes> goes;
    std::set<const CallExpr *> reckoned;  // the result is only a part of a sum
    std::set<const VarDecl *> callVars;   // variables that are given a call's result
    std::map<const CallExpr *, unsigned> tempNames;
    bool tracks = false;                  // whether state.asked is needed
    std::map<const Stmt *, std::pair<const Expr *, const Expr *>> sideOf; // a side of c ? a : b
    std::set<const Stmt *> statements;                                   // those that end one
    // What a local pointer points to, when it is always a part of one object:
    // its place, with "?" for an index. Empty: more than one.
    std::map<const VarDecl *, std::string> pointsInto;
    State state;
    std::vector<State> forks; // other ways in which the call at hand can end
    bool reporting = false;
    bool tangled = false;
    std::set<std::tuple<std::string, const void *>> said;

  public:
    Walk(Misra25Ctx &context, const std::vector<ResourcePair> &all) : ctx(context), pairs(all) {
        const clang::TranslationUnitDecl *tu = ctx.ast.getTranslationUnitDecl();
        collectDecls(tu);
        addSystemPairs();
        for (unsigned p = 0; p < pairs.size(); ++p) {
            for (const auto &name : pairs[p].acquire) shapeOf(p, name, true);
            for (const auto &name : pairs[p].release) shapeOf(p, name, false);
        }
    }

    bool hasPairs() const { return !pairs.empty(); }

    void run() {
        std::vector<const FunctionDecl *> todo;
        for (const auto *fd : ctx.functions) {
            if (fd && fd->isThisDeclarationADefinition() && !fd->isDependentContext() && fd->getBody())
                todo.push_back(fd);
        }
        for (bool changed = true; changed;) {
            changed = false;
            for (const auto *fd : todo) {
                auto &kept = keeps[fd->getCanonicalDecl()];
                const size_t before = kept.size();
                Copies copies;
                for (size_t size = 1, last = 0; size != last;) {
                    last = size;
                    findCopies(fd, fd->getBody(), copies);
                    size = 1;
                    for (const auto &[var, from] : copies) size += from.size();
                }
                findKept(fd, fd->getBody(), copies, kept);
                changed = changed || kept.size() != before;
            }
        }
        // Helpers call helpers: sum up until nothing changes. The depth of
        // calls bounds the rounds; one that does not settle is a finding.
        std::set<const FunctionDecl *> unsettled;
        for (size_t round = 0; round <= todo.size() + 1 && round < 64; ++round) {
            unsettled.clear();
            for (const auto *fd : todo) {
                if (!relevant(fd->getBody())) continue;
                Summary next = walk(fd);
                Summary &old = summaries[fd->getCanonicalDecl()];
                if (!(next == old)) {
                    old = next;
                    unsettled.insert(fd);
                }
            }
            if (unsettled.empty()) break;
        }
        reporting = true;
        for (const auto *fd : todo) {
            if (!ctx.locInSlice(fd->getLocation(), true) || !relevant(fd->getBody())) continue;
            walk(fd);
            if (unsettled.count(fd)) sayTangled("the functions that " + fd->getNameAsString() + "() calls are too deep to follow its resources");
        }
        checkDeclarations();
        checkKeepers();
    }

  private:
    // ---- declarations -----------------------------------------------------

    // The table's pairs of which this file sees a call. A function with such a
    // name and a body is the program's own.
    void addSystemPairs() {
        const auto own = [&](const std::string &name) {
            auto it = decls.find(name);
            return it != decls.end() && it->second->getDefinition() != nullptr;
        };
        std::vector<ResourcePair> system;
        for (const SystemPair &row : kSystemPairs) {
            ResourcePair pair;
            if (!parseResourcePair(row.fields, pair)) continue;
            pair.result = row.result;
            // Rules 22.16 and 22.17 follow C11's locks where they hold, and in a
            // concurrent slice T-L1-CONCURRENT-LOCK follows them from C11 on.
            if (contains(pair.release, "mtx_unlock") &&
                (threadsRulesActive(ctx.ast, ctx.cfg) || (ctx.cfg.mode == "concurrent" && ctx.ast.getLangOpts().C11)))
                continue;
            pair.acquire.erase(std::remove_if(pair.acquire.begin(), pair.acquire.end(), own), pair.acquire.end());
            const auto seen = [&](const std::string &name) { return decls.count(name) != 0; };
            if (own(pair.release.front()) ||
                (std::none_of(pair.acquire.begin(), pair.acquire.end(), seen) && !seen(pair.release.front())))
                continue;
            // A header can name one more function that takes such a thing back.
            // The rest of what it says about a call of the system does not count.
            for (ResourcePair &other : pairs) {
                const auto same = [&](const std::string &name) { return contains(pair.acquire, name); };
                if (std::none_of(other.acquire.begin(), other.acquire.end(), same)) continue;
                for (const auto &name : other.release) {
                    if (!contains(pair.release, name)) pair.release.push_back(name);
                }
                other.acquire.erase(std::remove_if(other.acquire.begin(), other.acquire.end(), same), other.acquire.end());
                other.optional.erase(std::remove_if(other.optional.begin(), other.optional.end(), same), other.optional.end());
                if (other.acquire.empty()) other.release.clear();
            }
            system.push_back(std::move(pair));
        }
        // Nor can it say that a function of the system keeps what it is given.
        const auto &sm = ctx.ast.getSourceManager();
        for (ResourcePair &pair : pairs) {
            pair.keeps.erase(std::remove_if(pair.keeps.begin(), pair.keeps.end(), [&](const std::string &text) {
                auto fd = decls.find(text.substr(0, text.find(':')));
                return fd != decls.end() && sm.isInSystemHeader(sm.getExpansionLoc(fd->second->getLocation()));
            }), pair.keeps.end());
        }
        declared = pairs.size();
        pairs.insert(pairs.end(), system.begin(), system.end());
    }

    void collectDecls(const clang::DeclContext *dc) {
        if (!dc) return;
        for (const clang::Decl *decl : dc->decls()) {
            if (const auto *link = llvm::dyn_cast<clang::LinkageSpecDecl>(decl)) collectDecls(link);
            if (const auto *fd = llvm::dyn_cast<FunctionDecl>(decl)) decls.emplace(fd->getNameAsString(), fd);
            if (const auto *en = llvm::dyn_cast<clang::EnumDecl>(decl)) {
                for (const auto *c : en->enumerators()) {
                    enumerators[c->getNameAsString()] = c->getInitVal().getExtValue();
                    enumOf[c->getNameAsString()] = en->getCanonicalDecl();
                }
            }
        }
    }

    static int paramNamed(const FunctionDecl *fd, const std::string &name) {
        if (!name.empty() && name[0] == '#') {
            const int at = std::stoi(name.substr(1));
            return static_cast<unsigned>(at) < fd->getNumParams() ? at : -1;
        }
        for (unsigned i = 0; i < fd->getNumParams(); ++i) {
            if (fd->getParamDecl(i)->getNameAsString() == name) return static_cast<int>(i);
        }
        return -1;
    }

    static QualType bare(QualType type) { return type.getCanonicalType().getUnqualifiedType(); }

    // The type as it is written: t_os_fd_t and t_u32 are the same number.
    std::string written(QualType type) const {
        return type.getUnqualifiedType().getAsString(ctx.ast.getPrintingPolicy());
    }

    bool sameWritten(QualType a, QualType b) const { return written(a) == written(b); }

    // The results that mean success: the names of ok= that belong to the
    // function's own status type, else the enumerator with the value 0.
    Result resultOf(const ResourcePair &pair, const FunctionDecl *fd) const {
        Result res;
        const QualType type = bare(fd->getReturnType());
        if (type->isVoidType()) return res;
        const auto *en = type->getAs<clang::EnumType>();
        for (const auto &name : pair.ok) {
            if (name[0] == '#') {
                if (!en && type->isIntegerType()) res.values.insert(std::stoll(name.substr(1)));
                continue;
            }
            auto value = enumerators.find(name);
            if (value == enumerators.end()) continue;
            auto owner = enumOf.find(name);
            if (en && owner->second != en->getDecl()->getCanonicalDecl()) continue;
            if (!en && !type->isIntegerType()) continue;
            res.values.insert(value->second);
        }
        if (res.values.empty() && en) res.values.insert(0);
        if (!res.values.empty()) {
            res.always = false;
        } else if (type->isPointerType()) {
            res.always = false;
            res.pointer = true;
        }
        return res;
    }

    // The parameters of taker that share a pointer type with one of giver.
    static int sharedPointer(const FunctionDecl *taker, const FunctionDecl *giver, bool inTaker) {
        for (unsigned g = 0; g < giver->getNumParams(); ++g) {
            const QualType want = giver->getParamDecl(g)->getType();
            if (!want->isPointerType()) continue;
            for (unsigned t = 0; t < taker->getNumParams(); ++t) {
                const QualType have = taker->getParamDecl(t)->getType();
                if (have->isPointerType() && bare(have->getPointeeType()) == bare(want->getPointeeType()))
                    return static_cast<int>(inTaker ? t : g);
            }
        }
        return -1;
    }

    const std::optional<Shape> &shapeOf(unsigned p, const std::string &name, bool take) {
        auto &cache = take ? takeShapes : giveShapes;
        auto it = cache.find({p, name});
        if (it != cache.end()) return it->second;
        std::optional<Shape> shape;
        auto fd = decls.find(name);
        if (fd != decls.end()) shape = findShape(pairs[p], fd->second, take);
        return cache[{p, name}] = shape;
    }

    // Every partner that this file declares; the first that fits decides.
    std::vector<const FunctionDecl *> partners(const ResourcePair &pair, bool take) const {
        std::vector<const FunctionDecl *> out;
        for (const auto &name : take ? pair.release : pair.acquire) {
            auto it = decls.find(name);
            if (it != decls.end()) out.push_back(it->second);
        }
        return out;
    }

    std::optional<Shape> findShape(const ResourcePair &pair, const FunctionDecl *fd, bool take) {
        Shape shape;
        shape.result = resultOf(pair, fd);
        if (pair.result) {
            const QualType type = take ? fd->getReturnType() : fd->getNumParams() > 0 ? fd->getParamDecl(0)->getType() : QualType();
            if (type.isNull() || !(type->isPointerType() || type->isSignedIntegerType())) return std::nullopt;
            shape.kind = Kind::Handle;
            shape.arg = 0;
            shape.returns = true;
            if (!take) return shape;
            shape.result = Result();
            shape.result.always = false;
            shape.result.pointer = type->isPointerType();
            shape.result.number = !shape.result.pointer;
            return shape;
        }
        if (!pair.lock.empty() || (!pair.object.empty() && pair.key.empty())) {
            const std::string &name = pair.lock.empty() ? pair.object : pair.lock;
            shape.kind = pair.lock.empty() ? Kind::Object : Kind::Lock;
            shape.arg = paramNamed(fd, name);
            if (shape.arg < 0) {
                // A releaser of one resource for the whole program is given nothing.
                if (take || fd->getNumParams() != 0) return std::nullopt;
            }
            if (take) lending(fd, shape);
            return shape;
        }
        const auto others = partners(pair, take);
        if (!pair.key.empty()) {
            shape.kind = Kind::Key;
            shape.arg = paramNamed(fd, pair.key);
            if (shape.arg < 0) return std::nullopt;
            if (take && !pair.object.empty()) {
                shape.home = paramNamed(fd, pair.object);
                if (shape.home < 0) return std::nullopt;
            }
            for (const auto *other : others) {
                shape.where = take ? sharedPointer(fd, other, true) : sharedPointer(other, fd, false);
                if (shape.where >= 0) break;
            }
            if (take) lending(fd, shape);
            return shape;
        }
        if (others.empty()) return std::nullopt;
        for (const auto *other : others) {
            if (handleShape(take ? fd : other, take ? other : fd, take, shape)) {
                if (take) lending(fd, shape);
                return shape;
            }
        }
        for (const auto *other : others) {
            const int at = take ? sharedPointer(fd, other, true) : sharedPointer(other, fd, false);
            if (at < 0) continue;
            shape.kind = Kind::Object;
            shape.arg = at;
            if (take) lending(fd, shape);
            return shape;
        }
        // One type with two spellings, when only one parameter can be meant.
        std::vector<Shape> found;
        for (const auto *other : others) {
            Shape next = shape;
            if (handleShape(take ? fd : other, take ? other : fd, take, next, false)) found.push_back(next);
        }
        if (found.size() == 1 && found.front().out.size() < 2) {
            if (take) lending(fd, found.front());
            return found.front();
        }
        // One resource for the whole program: its releaser is given nothing.
        const auto bare = [](const FunctionDecl *f) { return f->getNumParams() == 0; };
        if (take ? std::none_of(others.begin(), others.end(), bare) : !bare(fd)) return std::nullopt;
        shape.kind = Kind::Whole;
        return shape;
    }

    // taker hands out a value that giver takes: through an out-parameter, or
    // as its result. spelled: the two write its type the same way.
    bool handleShape(const FunctionDecl *taker, const FunctionDecl *giver, bool take, Shape &shape, bool spelled = true) {
        const auto same = [&](QualType a, QualType b) { return spelled ? sameWritten(a, b) : bare(a) == bare(b); };
        for (unsigned g = 0; g < giver->getNumParams(); ++g) {
            const QualType given = giver->getParamDecl(g)->getType();
            std::vector<unsigned> out;
            for (unsigned t = 0; t < taker->getNumParams(); ++t) {
                const QualType type = taker->getParamDecl(t)->getType();
                if (type->isPointerType() && !type->getPointeeType().isConstQualified() &&
                    same(type->getPointeeType(), given))
                    out.push_back(t);
            }
            const QualType result = taker->getReturnType();
            const bool returns =
                out.empty() && !result->isVoidType() &&
                (same(result, given) ||
                 (result->isPointerType() && given->isPointerType() &&
                  (bare(result->getPointeeType()) == bare(given->getPointeeType()) ||
                   given->getPointeeType()->isVoidType())));
            if (out.empty() && !returns) continue;
            // A pointer that both are given is the object, not a handle.
            if (returns && given->isPointerType() && sharedPointer(taker, giver, false) == static_cast<int>(g)) continue;
            shape.kind = Kind::Handle;
            shape.arg = static_cast<int>(g);
            shape.out = out;
            shape.returns = returns;
            if (take && returns) {
                shape.result = Result();
                if (result->isPointerType()) {
                    shape.result.always = false;
                    shape.result.pointer = true;
                } else if (result->isSignedIntegerType()) {
                    shape.result.always = false;
                    shape.result.number = true;
                }
            }
            return true;
        }
        return false;
    }

    // The pointers that are good only while the resource is held: written
    // through a T **, or returned beside a lock.
    void lending(const FunctionDecl *fd, Shape &shape) const {
        for (unsigned i = 0; i < fd->getNumParams(); ++i) {
            const QualType type = fd->getParamDecl(i)->getType();
            if (type->isPointerType() && type->getPointeeType()->isPointerType() &&
                std::find(shape.out.begin(), shape.out.end(), i) == shape.out.end())
                shape.lends.push_back(i);
        }
        shape.lendsResult = shape.kind != Kind::Handle && fd->getReturnType()->isPointerType();
    }

    // ---- what a function stores -------------------------------------------

    // The variable that expr is, is part of, or reads through.
    static const VarDecl *baseOf(const Expr *expr) {
        using namespace clang;
        while (expr) {
            expr = expr->IgnoreParenCasts();
            if (const auto *un = llvm::dyn_cast<UnaryOperator>(expr); un && (un->getOpcode() == UO_Deref || un->getOpcode() == UO_AddrOf))
                expr = un->getSubExpr();
            else if (const auto *sub = llvm::dyn_cast<ArraySubscriptExpr>(expr)) expr = sub->getBase();
            else if (const auto *member = llvm::dyn_cast<MemberExpr>(expr)) expr = member->getBase();
            else break;
        }
        return expr ? varOf(expr) : nullptr;
    }

    // The parameters whose value a variable holds, itself or in a part.
    using Copies = std::map<const VarDecl *, std::set<unsigned>>;

    static std::set<unsigned> copiedFrom(const FunctionDecl *fd, const Expr *expr, const Copies &copies) {
        const VarDecl *var = baseOf(expr);
        const auto *param = llvm::dyn_cast_or_null<clang::ParmVarDecl>(var);
        std::set<unsigned> from;
        if (param && param->getDeclContext() == fd) from.insert(param->getFunctionScopeIndex());
        auto known = copies.find(var);
        if (known != copies.end()) from.insert(known->second.begin(), known->second.end());
        return from;
    }

    static void findCopies(const FunctionDecl *fd, const Stmt *stmt, Copies &copies) {
        if (!stmt) return;
        if (const auto *op = llvm::dyn_cast<clang::BinaryOperator>(stmt); op && op->getOpcode() == clang::BO_Assign && !outlives(op->getLHS())) {
            const VarDecl *to = baseOf(op->getLHS());
            const auto from = copiedFrom(fd, op->getRHS(), copies);
            if (to && !from.empty()) copies[to].insert(from.begin(), from.end());
        }
        if (const auto *decl = llvm::dyn_cast<clang::DeclStmt>(stmt)) {
            for (const clang::Decl *d : decl->decls()) {
                const auto *var = llvm::dyn_cast<VarDecl>(d);
                if (!var || !var->hasInit() || !var->hasLocalStorage()) continue;
                const Expr *init = var->getInit();
                std::vector<const Expr *> parts = {init};
                if (const auto *list = llvm::dyn_cast<clang::InitListExpr>(init->IgnoreParenCasts())) parts.assign(list->inits().begin(), list->inits().end());
                for (const Expr *part : parts) {
                    const auto from = copiedFrom(fd, part, copies);
                    if (!from.empty()) copies[var].insert(from.begin(), from.end());
                }
            }
        }
        for (const Stmt *child : stmt->children()) findCopies(fd, child, copies);
    }

    // Whether what is written to place is still there after the function.
    static bool outlives(const Expr *place) {
        using namespace clang;
        for (;;) {
            place = place->IgnoreParenCasts();
            if (const auto *member = llvm::dyn_cast<MemberExpr>(place); member && !member->isArrow()) {
                place = member->getBase();
            } else if (const auto *sub = llvm::dyn_cast<ArraySubscriptExpr>(place);
                       sub && sub->getBase()->IgnoreParenImpCasts()->getType()->isArrayType()) {
                place = sub->getBase();
            } else {
                break;
            }
        }
        const VarDecl *var = varOf(place);
        return !var || !var->hasLocalStorage();
    }

    // Whether a header says that fd stores its parameter i for longer.
    bool declaredKeeper(const FunctionDecl *fd, unsigned i) const {
        if (i >= fd->getNumParams()) return false;
        const std::string name = fd->getNameAsString() + ":";
        auto known = decls.find(fd->getNameAsString());
        const FunctionDecl *header = known != decls.end() ? known->second : fd;
        return std::any_of(pairs.begin(), pairs.end(), [&](const ResourcePair &pair) {
            return contains(pair.keeps, name + fd->getParamDecl(i)->getNameAsString()) ||
                   contains(pair.keeps, name + "#" + std::to_string(i)) ||
                   (i < header->getNumParams() &&
                    contains(pair.keeps, name + header->getParamDecl(i)->getNameAsString()));
        });
    }

    void findKept(const FunctionDecl *fd, const Stmt *stmt, const Copies &copies, std::set<unsigned> &kept) const {
        if (!stmt) return;
        if (const auto *op = llvm::dyn_cast<clang::BinaryOperator>(stmt); op && op->getOpcode() == clang::BO_Assign && outlives(op->getLHS())) {
            const auto from = copiedFrom(fd, op->getRHS(), copies);
            kept.insert(from.begin(), from.end());
        }
        if (const auto *call = llvm::dyn_cast<CallExpr>(stmt)) {
            if (const FunctionDecl *callee = target(call)) {
                auto known = keeps.find(callee->getCanonicalDecl());
                for (unsigned i = 0; i < call->getNumArgs(); ++i) {
                    if (!declaredKeeper(callee, i) && (known == keeps.end() || !known->second.count(i))) continue;
                    const auto from = copiedFrom(fd, call->getArg(i), copies);
                    kept.insert(from.begin(), from.end());
                }
            }
        }
        for (const Stmt *child : stmt->children()) findKept(fd, child, copies, kept);
    }

    // ---- values as text ---------------------------------------------------

    std::string token(const VarDecl *var) {
        auto [it, fresh] = numbers.try_emplace(var, static_cast<unsigned>(vars.size()));
        if (fresh) vars.push_back(var);
        return "{" + std::to_string(it->second) + "}";
    }

    // The variable a text begins with, when nothing is dereferenced before it.
    const VarDecl *rootOf(const std::string &text) const {
        if (text.empty() || text[0] != '{') return nullptr;
        return vars[std::stoul(text.substr(1))];
    }

    // Whether the text names a part of an object that ends with the function.
    bool isLocal(const std::string &text) const {
        const VarDecl *var = rootOf(text);
        return var && var->hasLocalStorage();
    }

    static const VarDecl *varOf(const Expr *expr) {
        if (!expr) return nullptr;
        const auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(expr->IgnoreParenCasts());
        return ref ? llvm::dyn_cast<VarDecl>(ref->getDecl()) : nullptr;
    }

    // c ? a : b is the side that this path took, ({ a; b; }) is b.
    const Expr *chosen(const Expr *expr) const {
        while (expr) {
            const Expr *bare = expr->IgnoreParenCasts();
            auto side = state.sides.find(bare);
            if (side != state.sides.end()) expr = side->second;
            else if (const Expr *last = lastOf(bare)) expr = last;
            else break;
        }
        return expr;
    }

    static const Expr *lastOf(const Expr *expr) {
        const auto *block = llvm::dyn_cast<clang::StmtExpr>(expr);
        if (!block || block->getSubStmt()->body_empty()) return nullptr;
        return llvm::dyn_cast<Expr>(block->getSubStmt()->body_back());
    }

    // The answer of a condition that this path has passed in the same statement.
    std::optional<bool> truthOf(const Expr *expr) const {
        using namespace clang;
        expr = expr->IgnoreParenCasts();
        if (const auto *un = llvm::dyn_cast<UnaryOperator>(expr); un && un->getOpcode() == UO_LNot) {
            auto sub = truthOf(un->getSubExpr());
            return sub ? std::optional<bool>(!*sub) : sub;
        }
        if (const auto *op = llvm::dyn_cast<BinaryOperator>(expr); op && op->isLogicalOp()) {
            const bool both = op->getOpcode() == BO_LAnd;
            auto left = truthOf(op->getLHS());
            if (left && *left != both) return left;
            auto right = truthOf(op->getRHS());
            if (right && *right != both) return right;
            return left && right ? right : std::nullopt;
        }
        auto known = state.truths.find(expr);
        return known == state.truths.end() ? std::nullopt : std::optional<bool>(known->second);
    }

    // The part of a condition that is still open: b in a && b once a is true.
    const Expr *openPart(const Expr *expr) const {
        for (;;) {
            expr = chosen(expr)->IgnoreParenCasts();
            const auto *op = llvm::dyn_cast<clang::BinaryOperator>(expr);
            if (!op || !op->isLogicalOp() || !truthOf(op->getLHS())) return expr;
            expr = op->getRHS();
        }
    }

    // The function that is called, also through a constant pointer to it.
    static const FunctionDecl *target(const CallExpr *call) {
        if (const FunctionDecl *callee = call->getDirectCallee()) return callee;
        const Expr *expr = call->getCallee()->IgnoreParenCasts();
        if (const auto *un = llvm::dyn_cast<clang::UnaryOperator>(expr); un && un->getOpcode() == clang::UO_Deref)
            expr = un->getSubExpr();
        const VarDecl *var = varOf(expr);
        if (!var || !var->getType().isConstQualified()) return nullptr;
        const Expr *init = var->getAnyInitializer();
        if (!init) return nullptr;
        init = init->IgnoreParenCasts();
        if (const auto *un = llvm::dyn_cast<clang::UnaryOperator>(init); un && un->getOpcode() == clang::UO_AddrOf)
            init = un->getSubExpr()->IgnoreParenCasts();
        const auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(init);
        return ref ? llvm::dyn_cast<FunctionDecl>(ref->getDecl()) : nullptr;
    }

    // The place that a pointer is counted from: p in p + 1, w.rec in w.rec[2].
    // Empty when it is none that can be told apart from others.
    std::string pointerPlace(const Expr *expr) {
        using namespace clang;
        while (expr) {
            expr = expr->IgnoreParenCasts();
            if (const auto *op = llvm::dyn_cast<BinaryOperator>(expr); op && op->isAdditiveOp())
                expr = op->getLHS()->getType()->isPointerType() ? op->getLHS() : op->getRHS();
            else if (const auto *un = llvm::dyn_cast<UnaryOperator>(expr); un && un->isIncrementDecrementOp())
                expr = un->getSubExpr();
            else break;
        }
        if (!expr || !expr->getType()->isPointerType()) return "";
        if (const VarDecl *var = varOf(expr)) return token(var);
        if (!llvm::isa<clang::MemberExpr, clang::ArraySubscriptExpr>(expr)) return "";
        const std::string place = placeOf(expr);
        return unknown(place) || inexact(place) || !isLocal(place) ? std::string() : place;
    }

    // The variable that stands for all that hold the same value.
    const VarDecl *canon(const VarDecl *var) const {
        auto known = state.same.find(var);
        return known == state.same.end() ? var : rootOf(known->second);
    }

    std::string tempName(const CallExpr *call) {
        return "=" + std::to_string(tempNames.try_emplace(call, static_cast<unsigned>(tempNames.size())).first->second);
    }

    std::optional<int64_t> constant(const Expr *expr) const {
        expr = chosen(expr);
        if (!expr || expr->isValueDependent()) return std::nullopt;
        if (expr->getType()->isPointerType()) {
            if (expr->isNullPointerConstant(ctx.ast, Expr::NPC_ValueDependentIsNotNull)) return 0;
            // (void *)-1, and (int *)MAP_FAILED around it.
            const auto *cast = llvm::dyn_cast<clang::CastExpr>(expr->IgnoreParenImpCasts());
            const QualType from = cast ? cast->getSubExpr()->getType() : QualType();
            if (from.isNull() || !(from->isIntegerType() || from->isPointerType())) return std::nullopt;
            return constant(cast->getSubExpr());
        }
        if (!expr->getType()->isIntegralOrEnumerationType()) return std::nullopt;
        Expr::EvalResult res;
        if (!expr->EvaluateAsInt(res, ctx.ast, Expr::SE_NoSideEffects)) return std::nullopt;
        const llvm::APSInt &value = res.Val.getInt();
        if (value.getSignificantBits() > 64) return std::nullopt;
        return value.isSigned() ? value.getSExtValue() : static_cast<int64_t>(value.getZExtValue());
    }

    std::string valueOf(const Expr *expr) {
        expr = chosen(expr);
        if (!expr) return "?";
        if (auto number = constant(expr)) return "#" + std::to_string(*number);
        expr = expr->IgnoreParenCasts();
        if (expr->isLValue() || expr->getType()->isArrayType()) {
            const std::string place = placeOf(expr);
            if (expr->getType()->isArrayType()) return "&" + place;
            // A pointer known to point at a whole local object is that address.
            if (const VarDecl *copy = varOf(expr)) {
                const VarDecl *var = canon(copy);
                auto fact = state.facts.find(var);
                if (fact != state.facts.end() && fact->second.is && var->getType()->isPointerType())
                    return *fact->second.is;
                if (var != copy) return token(var);
            }
            return place;
        }
        if (const auto *un = llvm::dyn_cast<clang::UnaryOperator>(expr)) {
            if (un->getOpcode() == clang::UO_AddrOf) return "&" + placeOf(un->getSubExpr());
            return "?";
        }
        if (const auto *call = llvm::dyn_cast<CallExpr>(expr)) {
            if (tempNames.count(call)) {
                const std::string temp = tempName(call);
                for (const auto &h : state.held) {
                    if (h.names.count(temp)) return temp;
                }
            }
            const FunctionDecl *callee = target(call);
            if (!callee) return "?";
            std::string text = callee->getNameAsString() + "(";
            for (const Expr *arg : call->arguments()) text += valueOf(arg) + ",";
            return text + ")";
        }
        if (const auto *op = llvm::dyn_cast<clang::BinaryOperator>(expr)) {
            if (op->isAssignmentOp()) return valueOf(op->getLHS());
            if (op->getOpcode() == clang::BO_Comma) return valueOf(op->getRHS());
            return "(" + valueOf(op->getLHS()) + op->getOpcodeStr().str() + valueOf(op->getRHS()) + ")";
        }
        if (const auto *member = llvm::dyn_cast<clang::MemberExpr>(expr)) return placeOf(member);
        return "?";
    }

    std::string placeOf(const Expr *expr) {
        if (!expr) return "?";
        expr = expr->IgnoreParenCasts();
        if (const auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(expr)) {
            if (const auto *var = llvm::dyn_cast<VarDecl>(ref->getDecl())) return token(var);
            return ref->getDecl()->getNameAsString();
        }
        if (const auto *un = llvm::dyn_cast<clang::UnaryOperator>(expr)) {
            if (un->getOpcode() == clang::UO_Deref) return behind(valueOf(un->getSubExpr()));
            return "?";
        }
        if (const auto *member = llvm::dyn_cast<clang::MemberExpr>(expr)) {
            const std::string base =
                member->isArrow() ? behind(valueOf(member->getBase())) : placeOf(member->getBase());
            return base + "." + member->getMemberDecl()->getNameAsString();
        }
        if (const auto *sub = llvm::dyn_cast<clang::ArraySubscriptExpr>(expr)) {
            return behind(valueOf(sub->getBase())) + "[" + valueOf(sub->getIdx()) + "]";
        }
        return "?";
    }

    // The place whose address the argument is.
    std::string pointee(const Expr *arg) { return behind(valueOf(arg)); }

    // ---- reports ----------------------------------------------------------

    std::string spoken(const std::set<std::string> &names) const {
        std::string text = names.empty() ? std::string() : *names.begin();
        const size_t bar = text.find('|');
        if (bar != std::string::npos) text = text.substr(bar + 1);
        if (unknown(text) || text == kWhole || text[0] == '=') return "";
        for (size_t at = text.find('{'); at != std::string::npos; at = text.find('{', at)) {
            const size_t end = text.find('}', at);
            const std::string name = vars[std::stoul(text.substr(at + 1))]->getNameAsString();
            text.replace(at, end - at + 1, name);
            at += name.size();
        }
        for (size_t at = text.find("(*"); at != std::string::npos; at = text.find("(*", at + 1)) {
            const size_t end = text.find(").", at);
            if (end == std::string::npos || text.find("(*", at + 1) < end) continue;
            text.replace(end, 2, "->");
            text.erase(at, 2);
            at = 0;
        }
        for (size_t at = text.find('#'); at != std::string::npos; at = text.find('#', at)) text.erase(at, 1);
        replaceAll(text, ",)", ")");
        return text;
    }

    void say(const char *what, const void *about, clang::SourceLocation loc, const std::string &message,
             const std::string &hint) {
        if (!reporting || !said.insert({what, about}).second) return;
        if (ctx.dialect != "c23") return ctx.addM25Diag("T-M25-D4-13", loc, message, hint);
        std::string text = message;
        replaceAll(text, " (Dir 4.13)", "");
        ctx.addM25Diag("T-L1-RESOURCE-FLOW", loc, text, hint);
    }

    static std::string calleeName(const CallExpr *call) {
        const FunctionDecl *callee = target(call);
        return callee ? callee->getNameAsString() : std::string("the function it calls");
    }

    std::string titled(unsigned p, const std::set<std::string> &names, const CallExpr *call) const {
        const std::string name = spoken(names);
        const char *noun = pairs[p].lock.empty() && pairs[p].key.empty() ? "handle" : "hold on";
        return name.empty() ? "what " + calleeName(call) + "() took"
                            : std::string(noun) + " '" + name + "' from " + calleeName(call) + "()";
    }

    std::string releasers(unsigned p) const {
        std::string text;
        for (const auto &name : pairs[p].release) text += (text.empty() ? "" : "() or ") + name;
        return text + "()";
    }

    void sayLeak(const Held &h, bool afterFailure) {
        if (!h.home.empty()) {
            say("leak", h.call, h.call->getExprLoc(),
                "'" + spoken({h.home}) + "', which " + calleeName(h.call) + "() keeps in use, ends with " +
                    func->getNameAsString() + "() on some path without " + releasers(h.pair) + " (Dir 4.13)",
                "Give it static storage, or call " + releasers(h.pair) + " on every path before the function ends.");
            return;
        }
        say("leak", h.call, h.call->getExprLoc(),
            titled(h.pair, h.names, h.call) + " can reach the end of " + func->getNameAsString() +
                "() still open on some path" +
                (afterFailure ? ", although the function reports a failure there" : "") +
                "; release it with " + releasers(h.pair) +
                " on every path, or hand it to the caller (Dir 4.13)",
            pairs[h.pair].lock.empty() && pairs[h.pair].key.empty()
                ? "Release the handle on every path, error paths included, or hand it to the "
                  "caller through an out-parameter or the return value. A function that stores it "
                  "for longer says so in its header: @tartarus-resource keeps=<function>:<parameter>."
                : "Release it on every path, error paths included. A function that takes it for its "
                  "caller is itself an acquirer: name it in a @tartarus-resource declaration.");
    }

    void sayLost(const Held &h, clang::SourceLocation loc) {
        say("lost", h.call, loc,
            titled(h.pair, h.names, h.call) + " is overwritten in " + func->getNameAsString() +
                "() while it is still open, so nothing can release it any more (Dir 4.13)",
            "Release the old one first, or keep each in a variable of its own.");
    }

    void sayTwice(unsigned p, const Given &first, const CallExpr *again) {
        const std::string name = spoken(first.names);
        say("twice", again, again->getExprLoc(),
            (name.empty() ? std::string("the same resource") : "'" + name + "'") + " is given to " +
                calleeName(again) + "() a second time on some path; " + calleeName(first.call) +
                "() took it back on line " +
                std::to_string(ctx.ast.getSourceManager().getExpansionLineNumber(first.call->getExprLoc())) +
                " already (Dir 4.13)",
            "Release each resource once. A second release can take away one that somebody else holds.");
        (void)p;
    }

    void sayTangled(const std::string &what) {
        say("tangled", func, func->getLocation(), what + " (Dir 4.13)",
            "Split the function, so that each part takes and gives back one resource.");
    }

    void sayAfter(const std::string &name, const CallExpr *release, const Expr *use) {
        say("after", use, use->getExprLoc(),
            "'" + spoken({name}) + "' is used after " + calleeName(release) + "() took it back on line " +
                std::to_string(ctx.ast.getSourceManager().getExpansionLineNumber(release->getExprLoc())) +
                " on some path (Dir 4.13)",
            "Move the use before the release, or acquire the resource again first.");
    }

    // ---- the state --------------------------------------------------------

    template <typename T, typename F> static void rewrite(std::set<T> &items, F change) {
        std::set<T> kept;
        for (T item : items) {
            if (change(item)) kept.insert(std::move(item));
        }
        items.swap(kept);
    }

    // The name id after place, which it mentions, got another value: an index
    // is not known any more, and with any other mention the whole name is not.
    static std::string withoutIndex(std::string id, const std::string &place) {
        for (size_t at = id.find(place); at != std::string::npos; at = id.find(place)) {
            const size_t open = id.rfind('[', at), close = id.find(']', at);
            if (open == std::string::npos || close == std::string::npos || id.find(']', open) != close) return "?";
            id.replace(open + 1, close - open - 1, "?");
        }
        return id;
    }

    static bool partOf(const std::string &name, const std::string &place) {
        return name.size() > place.size() && name.compare(0, place.size(), place) == 0 &&
               (name[place.size()] == '.' || name[place.size()] == '[');
    }

    // The value of a variable, where text reads it: not its own place.
    static void renameValue(std::string &text, const std::string &from, const std::string &to) {
        for (size_t at = text.find(from, 1); at != std::string::npos; at = text.find(from, at + 1)) {
            if (text[at - 1] == '&') continue;
            text.replace(at, from.size(), to);
        }
    }

    static bool mentions(const Stmt *stmt, const VarDecl *var) {
        if (!stmt) return false;
        if (const auto *ref = llvm::dyn_cast<clang::DeclRefExpr>(stmt); ref && ref->getDecl() == var) return true;
        for (const Stmt *child : stmt->children()) {
            if (mentions(child, var)) return true;
        }
        return false;
    }

    // Values as they are copied: what is read, and the place it goes to.
    using Moves = std::vector<std::pair<std::string, std::string>>;

    // A variable gets another value. One that holds its old value too takes its
    // place in every name.
    void revalue(const VarDecl *var, Moves *moves = nullptr) {
        const std::string old = token(var);
        state.same.erase(var);
        for (auto it = state.means.begin(); it != state.means.end();)
            it = it->first == var || mentions(it->second, var) ? state.means.erase(it) : std::next(it);
        const VarDecl *heir = nullptr;
        for (const auto &[copy, text] : state.same) {
            if (text == old && (!heir || numbers.at(copy) < numbers.at(heir))) heir = copy;
        }
        auto fact = state.facts.find(var);
        if (heir) {
            const std::string name = token(heir);
            state.same.erase(heir);
            for (auto &[copy, text] : state.same) {
                if (text == old) text = name;
            }
            if (fact != state.facts.end()) state.facts[heir] = fact->second;
            const auto change = [&](std::set<std::string> &names) {
                std::set<std::string> next;
                for (std::string text : names) {
                    renameValue(text, old, name);
                    next.insert(std::move(text));
                }
                names.swap(next);
            };
            rewrite(state.held, [&](Held &h) { change(h.names); return true; });
            rewrite(state.given, [&](Given &g) { change(g.names); return true; });
            if (moves) {
                for (auto &[value, place] : *moves) {
                    if (value == old) value = name;
                    else renameValue(value, old, name);
                }
            }
        }
        state.facts.erase(var);
    }

    // The names under which a resource is known, too, after the moves.
    static std::set<std::string> copiesOf(const std::set<std::string> &names, const Moves &moves) {
        std::set<std::string> more;
        for (const auto &[value, place] : moves) {
            for (const auto &name : names) {
                if (name == value) more.insert(place);
                else if (partOf(name, value)) more.insert(place + name.substr(value.size()));
            }
        }
        return more;
    }

    static void forgetTies(std::vector<Cond> &conds, const std::string &place) {
        for (auto &cond : conds) {
            for (auto it = cond.ties.begin(); it != cond.ties.end();)
                it = *it == place || partOf(*it, place) ? cond.ties.erase(it) : std::next(it);
        }
    }

    static void moveTies(std::vector<Cond> &conds, const std::string &place, const Moves &moves) {
        for (auto &cond : conds) {
            const auto more = copiesOf(cond.ties, moves);
            std::vector<Cond> one = {cond};
            forgetTies(one, place);
            cond = one.front();
            cond.ties.insert(more.begin(), more.end());
        }
    }

    // Whether the value that owner is given comes from the call that took h,
    // which has recorded it already.
    bool ownedBy(const std::vector<Cond> &conds, const void *owner) const {
        return owner && std::any_of(conds.begin(), conds.end(), [&](const Cond &cond) {
            auto to = goes.find(cond.call);
            return to != goes.end() && to->second.owner == owner;
        });
    }

    // The place text gets another value, by owner. moves: what it is given.
    // lender: a pointer that this value is counted from.
    void overwritten(const std::string &place, const void *owner, clang::SourceLocation loc, Moves moves = {},
                     const std::string &lender = std::string()) {
        const VarDecl *var = rootOf(place);
        const bool whole = var && place == token(var);
        if (whole) revalue(var, &moves);
        else forgetMeans(place);
        rewrite(state.held, [&](Held &h) {
            if (ownedBy(h.conds, owner)) return true;
            const auto more = copiesOf(h.names, moves);
            const bool lends = !lender.empty() && h.lent.count(lender) != 0;
            moveTies(h.conds, place, moves);
            if (!ownedBy(h.unless, owner)) moveTies(h.unless, place, moves);
            for (auto it = h.lent.begin(); it != h.lent.end();)
                it = *it == place || partOf(*it, place) ? h.lent.erase(it) : std::next(it);
            if (lends && isLocal(place)) h.lent.insert(place);
            if (h.moved == "ret") return true;
            if (kindOf(h.pair) == Kind::Handle) {
                const bool named = !h.names.empty();
                std::set<std::string> names;
                for (const auto &name : h.names) {
                    if (name == place || partOf(name, place)) continue;
                    if (name.find(place) == std::string::npos) {
                        names.insert(name);
                        continue;
                    }
                    // all[i] when i moves on; what p->file was when p does.
                    const std::string left = withoutIndex(name, place);
                    if (left == "?") {
                        h.moved = "away";
                    } else {
                        names.insert(left);
                        h.loose = true;
                    }
                }
                for (const auto &name : more) {
                    if (unknown(name)) h.moved = "away";
                    names.insert(name);
                    if (inexact(name)) h.loose = true;
                }
                h.names.swap(names);
                if (h.names.empty() && named && h.moved.empty()) {
                    if (!h.loose && !optional(h)) {
                        Held lost = h;
                        lost.names = {place};
                        sayLost(lost, loc);
                    }
                    return false;
                }
            } else if (h.moved.empty()) {
                std::string id = *h.names.begin();
                // slot->thread stays pool->slots[?].thread when slot moves on.
                auto into = whole ? pointsInto.find(var) : pointsInto.end();
                if (into != pointsInto.end() && !into->second.empty() && id.compare(0, place.size() + 3, behind(place)) == 0) {
                    h.names = {into->second + id.substr(place.size() + 3)};
                    h.loose = true;
                    return true;
                }
                if (id.find(place) != std::string::npos && !(id == place)) {
                    h.names = {withoutIndex(id, place)};
                    h.loose = true;
                }
            }
            return true;
        });
        rewrite(state.given, [&](Given &g) {
            if (ownedBy(g.conds, owner)) return true;
            const auto more = copiesOf(g.names, moves);
            moveTies(g.conds, place, moves);
            for (auto it = g.names.begin(); it != g.names.end();)
                it = it->find(place) != std::string::npos ? g.names.erase(it) : std::next(it);
            if (kindOf(g.pair) == Kind::Handle) g.names.insert(more.begin(), more.end());
            return !g.names.empty();
        });
        std::set<Dead> copies;
        rewrite(state.dead, [&](Dead &d) {
            if (d.name == lender && isLocal(place)) copies.insert(Dead{d.pair, d.call, place});
            return d.name != place && !partOf(d.name, place);
        });
        state.dead.insert(copies.begin(), copies.end());
    }

    // A comparison that reads something of this place is not known any more.
    void forgetMeans(const std::string &place) {
        for (size_t at = place.find('{'); at != std::string::npos; at = place.find('{', at + 1)) {
            const VarDecl *var = vars[std::stoul(place.substr(at + 1))];
            for (auto it = state.means.begin(); it != state.means.end();)
                it = mentions(it->second, var) ? state.means.erase(it) : std::next(it);
        }
    }

    // An element whose index is not a number.
    static bool inexact(const std::string &name) {
        for (size_t at = name.find('['); at != std::string::npos; at = name.find('[', at + 1)) {
            if (name[at + 1] != '#') return true;
        }
        return false;
    }

    Kind kindOf(unsigned p) {
        if (pairs[p].result) return Kind::Handle;
        if (!pairs[p].lock.empty()) return Kind::Lock;
        if (!pairs[p].key.empty()) return Kind::Key;
        if (!pairs[p].object.empty()) return Kind::Object;
        for (const auto &name : pairs[p].acquire) {
            if (const auto &shape = shapeOf(p, name, true)) return shape->kind;
        }
        return Kind::Whole;
    }

    bool optional(const Held &h) const { return contains(pairs[h.pair].optional, calleeName(h.call)); }

    std::string placeText(const Goes &to) { return (to.place ? placeOf(to.place) : to.text) + to.part; }

    // The call's result, as a condition of what it took or gave back.
    Cond condOf(const CallExpr *call, const Result &result) {
        Cond cond;
        cond.call = call;
        cond.result = result;
        auto to = goes.find(call);
        if (to != goes.end() && to->second.to == Goes::Place) cond.ties = {placeText(to->second)};
        return cond;
    }

    void take(Held h) {
        if (h.moved.empty() && kindOf(h.pair) == Kind::Handle) {
            rewrite(state.held, [&](Held &old) {
                if (!old.moved.empty() || old.loose || kindOf(old.pair) != Kind::Handle) return true;
                const Held before = old;
                for (const auto &name : h.names) old.names.erase(name);
                if (!old.names.empty() || before.names.empty()) return true;
                if (!optional(before)) sayLost(before, h.call->getExprLoc());
                return false;
            });
        }
        // What the caller held was given back and is taken again for it: a lock
        // that is let go for a moment.
        const bool again = kindOf(h.pair) != Kind::Handle &&
                           std::any_of(state.given.begin(), state.given.end(), [&h](const Given &g) {
                               return g.borrowed && g.pair == h.pair && g.names == h.names;
                           });
        rewrite(state.given, [&h](Given &g) {
            return std::none_of(h.names.begin(), h.names.end(),
                                [&g](const std::string &n) { return g.names.count(n) != 0; });
        });
        rewrite(state.dead, [&h](Dead &d) { return h.lent.count(d.name) == 0; });
        if (!again) state.held.insert(std::move(h));
    }

    // Where a handle goes that is written to place.
    void settle(Held &h, const std::string &place) {
        h.names = {place};
        h.loose = inexact(place);
        if (unknown(place)) h.moved = "away";
    }

    // A handle that is the result of a call, or a part of it.
    void settleResult(Held &h, const CallExpr *call, const std::string &part) {
        auto to = goes.find(call);
        if (to == goes.end()) {
            // An argument of another call, a part of a condition.
            if (reckoned.count(call)) h.moved = "away";
            else h.names = {tempName(call) + part};
        } else if (to->second.to == Goes::Place) {
            settle(h, placeText(to->second) + part);
        } else if (to->second.to == Goes::Returned) {
            h.moved = "ret";
            h.part = to->second.part + part;
        }
    }

    std::string identity(const Shape &shape, const CallExpr *call) {
        auto arg = [call](int i) { return i >= 0 && static_cast<unsigned>(i) < call->getNumArgs() ? call->getArg(i) : nullptr; };
        if (shape.kind == Kind::Key)
            return (shape.where < 0 ? std::string() : pointee(arg(shape.where))) + "|" + valueOf(arg(shape.arg));
        if (shape.kind == Kind::Whole) return kWhole;
        if (shape.arg < 0) return "";
        return pointee(arg(shape.arg));
    }

    void lend(Held &h, const Shape &shape, const CallExpr *call) {
        for (unsigned i : shape.lends) {
            if (i >= call->getNumArgs()) continue;
            const std::string place = pointee(call->getArg(i));
            if (isLocal(place) && !unknown(place)) h.lent.insert(place);
        }
        if (shape.lendsResult) {
            for (const auto &tie : condOf(call, Result()).ties) {
                if (isLocal(tie) && !unknown(tie)) h.lent.insert(tie);
            }
        }
    }

    void takeDeclared(unsigned p, const Shape &shape, const CallExpr *call) {
        Held h;
        h.pair = p;
        h.call = call;
        h.conds = {condOf(call, shape.result)};
        lend(h, shape, call);
        if (shape.kind != Kind::Handle) {
            h.names = {identity(shape, call)};
            if (shape.home >= 0 && static_cast<unsigned>(shape.home) < call->getNumArgs()) {
                h.home = pointee(call->getArg(shape.home));
                // A second watch of the same signal takes the place of the first.
                rewrite(state.held, [&h](Held &old) { return old.pair != h.pair || old.names != h.names; });
            }
            take(h);
            return;
        }
        if (shape.returns) {
            settleResult(h, call, "");
            take(h);
            return;
        }
        for (unsigned i : shape.out) {
            if (i >= call->getNumArgs() || constant(call->getArg(i))) continue;
            Held each = h;
            settle(each, pointee(call->getArg(i)));
            take(each);
        }
    }

    // The resource that a release with this name gives back.
    enum class Match { None, Vague, Exact };
    std::pair<std::set<Held>::iterator, Match> match(unsigned p, const std::string &name) {
        const Kind kind = kindOf(p);
        const auto matches = [&](const Held &h) { return h.pair == p && h.moved != "ret" && h.names.count(name); };
        auto best = state.held.end();
        for (auto it = state.held.begin(); it != state.held.end(); ++it) {
            if (matches(*it) && (best == state.held.end() || later(it->call, best->call))) best = it;
        }
        if (best != state.held.end()) return {best, Match::Exact};
        {
            // Nothing has exactly this name. What cannot be told apart from
            // it counts as given back.
            const bool vague = unknown(name) || (kind == Kind::Key && !plain(name)) || name.empty();
            const auto blurred = [&](const std::string &held) {
                const bool array = held.find('[') != std::string::npos && rootOf(held) && rootOf(held) == rootOf(name) &&
                                   (inexact(held) || inexact(name) || name.find('[') == std::string::npos);
                return unknown(held) || array || (kind == Kind::Key && !plain(held));
            };
            for (auto it = state.held.begin(); it != state.held.end(); ++it) {
                if (it->pair != p || !it->moved.empty()) continue;
                if (!vague && std::none_of(it->names.begin(), it->names.end(), blurred)) continue;
                if (best == state.held.end() || later(it->call, best->call)) best = it;
            }
        }
        return {best, best == state.held.end() ? Match::None : Match::Vague};
    }

    // Gives back the resource with this name. must: on every path of the call.
    void give(unsigned p, const std::string &name, const CallExpr *call, const Result &result, bool must) {
        const auto matches = [&](const Held &h) { return h.pair == p && h.moved != "ret" && h.names.count(name); };
        const auto best = match(p, name).first;
        if (best != state.held.end()) {
            const Held gone = *best;
            state.held.erase(best);
            const bool still = std::any_of(state.held.begin(), state.held.end(), matches);
            if (!still) {
                for (const auto &lent : gone.lent) state.dead.insert(Dead{p, call, lent});
                if (must && !gone.loose && !unknown(name) && !name.empty() && !optional(gone))
                    state.given.insert(Given{p, call, gone.names, {condOf(call, result)}, false});
            }
            return;
        }
        if (unknown(name) || name.empty() || name[0] == '#' || inexact(name)) return;
        for (const auto &old : state.given) {
            if (old.pair != p || !old.names.count(name)) continue;
            const bool setting = !pairs[p].key.empty() && !pairs[p].object.empty();
            if (must && !setting && !contains(pairs[p].after, calleeName(call))) sayTwice(p, old, call);
            return;
        }
        // Who took it is not known here: it may be one that need not be given back.
        if (must && pairs[p].optional.empty())
            state.given.insert(Given{p, call, {name}, {condOf(call, result)}, true});
    }

    // Gives back everything of a pair. A status that nobody looks at does not
    // say that it did: t_os_halt() only returns when it failed.
    void sweep(unsigned p, const CallExpr *call, bool must) {
        auto to = goes.find(call);
        const FunctionDecl *callee = target(call);
        const bool sure = must && (!callee || callee->getReturnType()->isVoidType() || to == goes.end() ||
                                   to->second.to != Goes::Dropped);
        const Result result = callee && contains(pairs[p].release_all, callee->getNameAsString())
                                  ? resultOf(pairs[p], callee) : Result();
        for (const auto &h : std::set<Held>(state.held)) {
            if (h.pair != p || h.moved == "ret") continue;
            state.held.erase(h);
            for (const auto &lent : h.lent) state.dead.insert(Dead{p, call, lent});
            if (sure && !h.loose && h.moved.empty() && !h.names.empty() && !optional(h) &&
                std::none_of(h.names.begin(), h.names.end(), unknown))
                state.given.insert(Given{p, call, h.names, {condOf(call, result)}, false});
        }
        if (must) state.swept.insert(p);
    }

    // The release of an object gives back what is kept in it: its open file,
    // its threads.
    void giveInside(const std::string &object) {
        if (unknown(object) || object.empty()) return;
        rewrite(state.held, [&object](Held &h) {
            return std::none_of(h.names.begin(), h.names.end(), [&object](const std::string &name) {
                return name.size() > object.size() && name.compare(0, object.size(), object) == 0 &&
                       (name[object.size()] == '.' || name[object.size()] == '[');
            });
        });
    }

    bool later(const CallExpr *a, const CallExpr *b) const {
        return ctx.ast.getSourceManager().isBeforeInTranslationUnit(b->getExprLoc(), a->getExprLoc());
    }

    // A key that is one unchanged variable or number, so two of them differ.
    static bool plain(const std::string &id) {
        const std::string key = id.substr(id.find('|') + 1);
        return !key.empty() && (key[0] == '#' || (key[0] == '{' && key.find('}') == key.size() - 1));
    }

    std::string inCaller(std::string text, const FunctionDecl *callee, const CallExpr *call) {
        const FunctionDecl *def = callee->getDefinition();
        if (!def) def = callee;
        for (unsigned i = 0; i < def->getNumParams(); ++i) {
            const std::string param = token(def->getParamDecl(i));
            if (text.find(param) == std::string::npos) continue;
            const std::string arg = i < call->getNumArgs() ? valueOf(call->getArg(i)) : "?";
            // Two steps, so that a name inside the argument is not replaced again.
            replaceAll(text, "(*" + param + ")", "<D" + std::to_string(i) + ">");
            replaceAll(text, param, "<V" + std::to_string(i) + ">");
            later_.push_back({"<D" + std::to_string(i) + ">", behind(arg)});
            later_.push_back({"<V" + std::to_string(i) + ">", arg});
        }
        for (const auto &[from, to] : later_) replaceAll(text, from, to);
        later_.clear();
        // A variable of the callee itself says nothing here.
        for (size_t at = text.find('{'); at != std::string::npos; at = text.find('{', at + 1)) {
            const VarDecl *var = vars[std::stoul(text.substr(at + 1))];
            if (var->hasLocalStorage() && var->getDeclContext() == def) return "?";
        }
        return text;
    }
    std::vector<std::pair<std::string, std::string>> later_;

    void applySummary(const FunctionDecl *callee, const Summary &sum, const CallExpr *call) {
        std::set<Back> stay;
        for (const auto &[back, result] : sum.stays) {
            for (const auto &name : back.names) {
                const std::string here = inCaller(name, callee, call);
                if (std::any_of(state.held.begin(), state.held.end(), [&, p = back.pair](const Held &h) {
                        return h.pair == p && h.moved.empty() && h.names.count(here);
                    }))
                    stay.insert(back);
            }
        }
        if (!stay.empty()) {
            const State before = state;
            apply(callee, sum, call, stay);
            forks.push_back(state);
            state = before;
        }
        apply(callee, sum, call, {});
    }

    // stay: what this run of the callee does not give back, because a call failed.
    void apply(const FunctionDecl *callee, const Summary &sum, const CallExpr *call, const std::set<Back> &stay) {
        for (unsigned p : sum.maySweep) sweep(p, call, sum.mustSweep.count(p) != 0);
        for (const auto &back : sum.mayGive) {
            for (const auto &name : back.names) {
                const std::string here = inCaller(name, callee, call);
                if (!stay.count(back)) {
                    if (std::any_of(pairs[back.pair].release.begin(), pairs[back.pair].release.end(),
                                    [&](const std::string &release) { return elsewhere(back.pair, release, here); }))
                        continue;
                    give(back.pair, here, call, Result(), sum.mustGive.count(back) != 0);
                    continue;
                }
                rewrite(state.held, [&](Held &h) {
                    if (h.pair == back.pair && h.names.count(here)) h.conds.push_back(condOf(call, sum.stays.at(back)));
                    return true;
                });
            }
        }
        for (const auto &[taken, result] : sum.takes) {
            Held h;
            h.pair = taken.pair;
            h.call = call;
            h.conds = {condOf(call, result)};
            const std::string first = taken.names.empty() ? std::string() : *taken.names.begin();
            if (taken.how == "ret" && kindOf(h.pair) == Kind::Key) {
                // The helper returns the key; its container is in first.
                settleResult(h, call, "");
                const std::string key = h.names.empty() ? std::string("?") : *h.names.begin();
                h.names = {inCaller(first, callee, call) + "|" + key};
            } else if (taken.how == "ret") {
                settleResult(h, call, first);
            } else if (taken.how == "id") {
                for (const auto &name : taken.names) h.names.insert(inCaller(name, callee, call));
                if (h.names.empty()) h.names.insert("?");
            } else {
                for (const auto &name : taken.names) {
                    const std::string place = inCaller(name, callee, call);
                    if (place.find("(*#") != std::string::npos) continue; // no place was given for it
                    Held each = h;
                    settle(each, place);
                    h.names.insert(each.names.begin(), each.names.end());
                    h.loose = h.loose || each.loose;
                    if (!each.moved.empty()) h.moved = each.moved;
                }
                if (h.names.empty()) continue;
            }
            take(h);
        }
    }

    // The value named text is stored where it outlives the function. A handle
    // that is stored in a place keeps this place as a name instead: named.
    void handOver(const std::string &text, const std::string &to, bool named = false, const std::vector<Cond> &unless = {}) {
        if (text.empty() || unknown(text)) return;
        rewrite(state.held, [&](Held &h) {
            if (!h.moved.empty()) return true;
            const Kind kind = kindOf(h.pair);
            if (kind == Kind::Handle && named) return true;
            for (const auto &name : h.names) {
                const std::string own = kind == Kind::Key ? name.substr(name.find('|') + 1) : name;
                if (kind != Kind::Handle && kind != Kind::Key && !(kind == Kind::Object && isLocal(name))) continue;
                if (kind == Kind::Key && to == "out") continue;
                if (own != text && !partOf(own, text)) continue;
                h.moved = to == "out" ? "away" : to;
                h.unless = unless;
                if (to == "ret") h.part = own.substr(text.size());
                break;
            }
            return true;
        });
    }

    // ---- statements -------------------------------------------------------

    void called(const CallExpr *call) {
        const FunctionDecl *callee = target(call);
        uses(call, callee);
        // What an earlier run of this call took has nothing to do with its result now.
        const auto earlier = [call](std::vector<Cond> &conds) {
            for (auto &cond : conds) {
                if (cond.call != call) continue;
                cond.call = nullptr;
                cond.ties.clear();
            }
        };
        rewrite(state.held, [&](Held &h) { earlier(h.conds); earlier(h.unless); return true; });
        rewrite(state.given, [&](Given &g) { earlier(g.conds); return true; });
        // What the callee may write through a pointer is not known any more.
        for (unsigned i = 0; i < call->getNumArgs(); ++i) {
            const QualType type = call->getArg(i)->getType();
            if (!type->isPointerType() || type->getPointeeType().isConstQualified()) continue;
            const std::string place = pointee(call->getArg(i));
            const VarDecl *var = rootOf(place);
            rewrite(state.held, [&](Held &h) { forgetTies(h.conds, place); forgetTies(h.unless, place); return true; });
            if (!var) continue;
            if (place == token(var)) revalue(var);
            else forgetMeans(place);
            rewrite(state.dead, [&place](Dead &d) { return d.name != place; });
            rewrite(state.given, [&](Given &g) { return kindOf(g.pair) != Kind::Handle || !g.names.count(place); });
        }
        if (!callee) {
            forgetShared();
            throughPointer(call);
            return;
        }
        const std::string name = callee->getNameAsString();
        bool known = false;
        for (unsigned p = 0; p < pairs.size(); ++p) {
            if (contains(pairs[p].release_all, name)) {
                known = true;
                sweep(p, call, true);
            }
            if (contains(pairs[p].release, name)) {
                known = true;
                const auto &shape = shapeOf(p, name, false);
                if (!shape) continue;
                const std::string value = handed(*shape, call);
                if (elsewhere(p, name, value)) continue;
                released(p, *shape, call, true);
            }
        }
        for (unsigned p = 0; p < pairs.size(); ++p) {
            if (!contains(pairs[p].acquire, name)) continue;
            known = true;
            if (const auto &shape = shapeOf(p, name, true)) takeDeclared(p, *shape, call);
        }
        if (!known) forgetShared();
        // fdopendir() opens a directory and keeps the file that it is given.
        const auto stores = keeps.find(callee->getCanonicalDecl());
        for (unsigned i = 0; i < call->getNumArgs(); ++i) {
            if (!declaredKeeper(callee, i) && (known || stores == keeps.end() || !stores->second.count(i))) continue;
            const std::string value = valueOf(call->getArg(i));
            const auto unless = refusal(callee, call);
            handOver(value, "away", false, unless);
            if (call->getArg(i)->getType()->isPointerType()) handOver(behind(value), "away", false, unless);
        }
        auto sum = summaries.find(callee->getCanonicalDecl());
        if (sum != summaries.end()) {
            const Summary copy = sum->second;
            if (known) giveBeside(callee, copy, call);
            else applySummary(callee, copy, call);
        }
    }

    // For a function that a header declares, the declaration counts. Its body
    // counts where it gives back something of another pair: what the caller
    // holds, or the same thing under the other pair's name. drop_fd(), declared
    // with make_fd(), closes: what open() gave is closed, and close() after it
    // is one too many. What the body takes is the declared resource itself.
    void giveBeside(const FunctionDecl *callee, const Summary &sum, const CallExpr *call) {
        const std::string name = callee->getNameAsString();
        Summary rest;
        std::vector<Given> also;
        for (const auto &back : sum.mayGive) {
            const ResourcePair &pair = pairs[back.pair];
            if (contains(pair.release, name) || contains(pair.release_all, name) || contains(pair.acquire, name)) continue;
            for (const auto &text : back.names) {
                const std::string here = inCaller(text, callee, call);
                if (match(back.pair, here).second == Match::Exact) {
                    rest.mayGive.insert(back);
                    if (sum.mustGive.count(back)) rest.mustGive.insert(back);
                    if (auto stays = sum.stays.find(back); stays != sum.stays.end()) rest.stays.insert(*stays);
                } else if (sum.mustGive.count(back)) {
                    for (const auto &g : state.given) {
                        if (g.call == call && g.pair != back.pair && g.names.count(here))
                            also.push_back(Given{back.pair, call, {here}, g.conds, false});
                    }
                }
            }
        }
        applySummary(callee, rest, call);
        state.given.insert(also.begin(), also.end());
    }

    // A function of the system that did not work keeps nothing: the file that
    // fdopen() was given is still open, the thread was not started.
    std::vector<Cond> refusal(const FunctionDecl *callee, const CallExpr *call) {
        const std::string name = callee->getNameAsString();
        Result worked;
        worked.always = false;
        if (name == "fdopen" || name == "fdopendir") worked.pointer = true;
        else if (name == "pthread_create" || name == "thrd_create") worked.values = {0};
        else return {};
        return {condOf(call, worked)};
    }

    // Whether another pair with this release holds what is given back here, and
    // this one does not. close() takes back what open() gave, and what a
    // function of a header opened; one of the two pairs is the system's.
    bool elsewhere(unsigned p, const std::string &release, const std::string &value) {
        const Match here = match(p, value).second;
        for (unsigned q = 0; q < pairs.size(); ++q) {
            if (q == p || (q < declared && p < declared) || !contains(pairs[q].release, release)) continue;
            const Match there = match(q, value).second;
            // Where nothing tells them apart, the first of the two reports.
            if (there > here || (there == here && q < p && there != Match::None)) return true;
        }
        return false;
    }

    std::string handed(const Shape &shape, const CallExpr *call) {
        if (shape.kind != Kind::Handle) return identity(shape, call);
        return static_cast<unsigned>(shape.arg) < call->getNumArgs() ? valueOf(call->getArg(shape.arg)) : std::string();
    }

    void released(unsigned p, const Shape &shape, const CallExpr *call, bool must) {
        if (shape.kind != Kind::Handle) {
            const std::string object = identity(shape, call);
            give(p, object, call, shape.result, must);
            if (shape.kind == Kind::Object) giveInside(object);
        } else if (static_cast<unsigned>(shape.arg) < call->getNumArgs()) {
            give(p, valueOf(call->getArg(shape.arg)), call, shape.result, must);
        }
    }

    // A call through a pointer may be the release, if it has the same type.
    void throughPointer(const CallExpr *call) {
        const QualType pointer = call->getCallee()->IgnoreParens()->getType();
        const QualType type = pointer->isPointerType() ? pointer->getPointeeType() : pointer;
        for (unsigned p = 0; p < pairs.size(); ++p) {
            for (const auto &name : pairs[p].release) {
                auto fd = decls.find(name);
                if (fd == decls.end() || bare(fd->second->getType()) != bare(type)) continue;
                if (const auto &shape = shapeOf(p, name, false)) released(p, *shape, call, false);
                break;
            }
        }
    }

    // Any other function may take again what the whole program shares.
    void forgetShared() {
        rewrite(state.given, [&](Given &g) {
            return std::none_of(g.names.begin(), g.names.end(), [&](const std::string &name) {
                const VarDecl *var = rootOf(name.substr(name.find('|') + 1));
                return name == kWhole || (var && !var->hasLocalStorage());
            });
        });
    }

    // A handle that was given back, handed to a function of the same header;
    // a lent pointer handed to any function.
    void uses(const CallExpr *call, const FunctionDecl *callee) {
        const auto &sm = ctx.ast.getSourceManager();
        for (const Expr *arg : call->arguments()) {
            deref(arg, callee);
            if (!callee || arg->getType()->isPointerType()) continue;
            const std::string name = callee->getNameAsString();
            const std::string value = valueOf(arg);
            for (const auto &g : state.given) {
                const ResourcePair &pair = pairs[g.pair];
                if (kindOf(g.pair) != Kind::Handle || !g.names.count(value)) continue;
                if (contains(pair.after, name) || contains(pair.release, name) || contains(pair.release_all, name)) continue;
                auto releaser = decls.find(pair.release.front());
                if (releaser == decls.end() ||
                    sm.getFileID(sm.getExpansionLoc(releaser->second->getLocation())) !=
                        sm.getFileID(sm.getExpansionLoc(callee->getCanonicalDecl()->getLocation())))
                    continue;
                sayAfter(value, g.call, arg);
            }
        }
    }

    // Reads or writes through a pointer, or a call that is given it.
    void deref(const Expr *pointer, const FunctionDecl *callee = nullptr) {
        if (state.dead.empty() && state.given.empty()) return;
        const std::string place = pointerPlace(pointer);
        // The handle can be the pointer: what mmap() and opendir() gave.
        const std::string name = callee ? callee->getNameAsString() : std::string();
        for (const auto &g : state.given) {
            const ResourcePair &pair = pairs[g.pair];
            if (place.empty() || kindOf(g.pair) != Kind::Handle || !g.names.count(place)) continue;
            if (contains(pair.after, name) || contains(pair.release, name) || contains(pair.release_all, name)) continue;
            sayAfter(place, g.call, pointer);
        }
        for (const auto &d : state.dead) {
            if (!place.empty() && d.name == place) sayAfter(d.name, d.call, pointer);
        }
    }

    // The members and elements that a list in braces gives values to.
    static std::vector<std::pair<std::string, const Expr *>> partsOf(const clang::InitListExpr *list) {
        std::vector<std::pair<std::string, const Expr *>> parts;
        if (list->isSyntacticForm() && list->getSemanticForm()) list = list->getSemanticForm();
        if (const auto *record = list->getType()->getAs<clang::RecordType>()) {
            const clang::RecordDecl *decl = record->getDecl();
            if (decl->isUnion()) {
                if (const auto *field = list->getInitializedFieldInUnion(); field && list->getNumInits() > 0)
                    parts.emplace_back("." + field->getNameAsString(), list->getInit(0));
                return parts;
            }
            unsigned i = 0;
            for (const auto *field : decl->fields()) {
                if (field->isUnnamedBitField()) continue;
                if (i >= list->getNumInits()) break;
                parts.emplace_back("." + field->getNameAsString(), list->getInit(i++));
            }
        } else if (list->getType()->isArrayType()) {
            for (unsigned i = 0; i < list->getNumInits(); ++i) parts.emplace_back("[#" + std::to_string(i) + "]", list->getInit(i));
        }
        return parts;
    }

    // The list of (T){ ... } or { ... }.
    static const clang::InitListExpr *listOf(const Expr *expr) {
        expr = expr->IgnoreParenCasts();
        if (const auto *literal = llvm::dyn_cast<clang::CompoundLiteralExpr>(expr)) expr = literal->getInitializer()->IgnoreParenCasts();
        return llvm::dyn_cast<clang::InitListExpr>(expr);
    }

    void movesOf(const std::string &place, const Expr *value, Moves &moves) {
        value = chosen(value);
        if (!value) return;
        if (const auto *list = listOf(value)) {
            for (const auto &[part, init] : partsOf(list)) movesOf(place + part, init, moves);
            return;
        }
        if (llvm::isa<CallExpr>(value->IgnoreParenCasts())) return;
        const std::string text = valueOf(value);
        if (!unknown(text)) moves.emplace_back(text, place);
    }

    static bool isTest(const Expr *expr) {
        using namespace clang;
        expr = expr->IgnoreParenCasts();
        if (const auto *un = llvm::dyn_cast<UnaryOperator>(expr)) return un->getOpcode() == UO_LNot;
        const auto *op = llvm::dyn_cast<BinaryOperator>(expr);
        return op && op->isComparisonOp();
    }

    bool scalar(QualType type) const {
        return (type->isIntegralOrEnumerationType() || type->isPointerType()) && !type.isVolatileQualified();
    }

    // place = value, from an assignment or an initializer.
    void assigned(const std::string &place, const VarDecl *var, const Expr *rhs, const void *owner,
                  clang::SourceLocation loc) {
        rhs = chosen(rhs);
        Moves moves;
        movesOf(place, rhs, moves);
        const std::string value = moves.size() == 1 && moves.front().second == place ? moves.front().first : "?";
        if (value == place) return;
        std::optional<Fact> fact;
        const VarDecl *from = varOf(rhs);
        const Expr *open = openPart(rhs);
        const Expr *test = isTest(open) ? open : nullptr;
        if (value != "?" && (value[0] == '#' || (value[0] == '&' && value.find('[') == std::string::npos))) {
            fact.emplace();
            fact->is = value;
        } else if (auto truth = truthOf(rhs)) {
            fact.emplace();
            fact->is = *truth ? "#1" : "#0";
        } else if (from) {
            auto it = state.facts.find(canon(from));
            if (it != state.facts.end()) fact = it->second;
            auto known = state.means.find(canon(from));
            if (known != state.means.end()) test = known->second;
        }
        overwritten(place, owner, loc, moves, pointerPlace(rhs));
        if (!isLocal(place)) {
            std::string to = "away";
            for (unsigned i = 0; i < func->getNumParams(); ++i) {
                if (place == behind(token(func->getParamDecl(i)))) to = "out";
            }
            for (const auto &move : moves) handOver(move.first, to, true);
        }
        if (!var) return;
        // Both hold the same value from here on.
        const VarDecl *root = rootOf(value);
        if (from && root && root != var && value == token(root) && root->hasLocalStorage() && var->hasLocalStorage() &&
            scalar(var->getType()) && scalar(from->getType()) &&
            ctx.ast.getTypeSize(var->getType()) >= ctx.ast.getTypeSize(from->getType())) {
            state.same[var] = value;
            return;
        }
        if (fact && !fact->empty()) state.facts[var] = *fact;
        if (test && var->hasLocalStorage() && !mentions(test, var)) state.means[var] = test;
    }

    void transfer(const Stmt *stmt) {
        using namespace clang;
        if (auto side = sideOf.find(stmt); side != sideOf.end()) state.sides[side->second.first] = side->second.second;
        if (const auto *call = llvm::dyn_cast<CallExpr>(stmt)) {
            called(call);
        } else if (const auto *ret = llvm::dyn_cast<ReturnStmt>(stmt)) {
            passReturn(ret->getRetValue());
        } else if (const auto *decl = llvm::dyn_cast<DeclStmt>(stmt)) {
            for (const Decl *d : decl->decls()) {
                const auto *var = llvm::dyn_cast<VarDecl>(d);
                if (!var || !var->hasLocalStorage()) continue;
                if (var->hasInit()) assigned(token(var), var, var->getInit(), var, var->getLocation());
                else overwritten(token(var), nullptr, var->getLocation());
            }
        } else if (const auto *op = llvm::dyn_cast<BinaryOperator>(stmt)) {
            if (op->getOpcode() == BO_Assign)
                assigned(placeOf(op->getLHS()), varOf(op->getLHS()), op->getRHS(), op, op->getOperatorLoc());
            else if (op->isCompoundAssignmentOp())
                overwritten(placeOf(op->getLHS()), nullptr, op->getOperatorLoc());
        } else if (const auto *un = llvm::dyn_cast<UnaryOperator>(stmt)) {
            if (un->isIncrementDecrementOp()) overwritten(placeOf(un->getSubExpr()), nullptr, un->getOperatorLoc());
            if (un->getOpcode() == UO_Deref) deref(un->getSubExpr());
        } else if (const auto *member = llvm::dyn_cast<MemberExpr>(stmt)) {
            if (member->isArrow()) deref(member->getBase());
        } else if (const auto *sub = llvm::dyn_cast<ArraySubscriptExpr>(stmt)) {
            deref(sub->getBase());
        }
    }

    void passReturn(const Expr *value) {
        state.returned = true;
        value = chosen(value);
        if (!value) return;
        state.retCall = llvm::dyn_cast<CallExpr>(value->IgnoreParenCasts());
        if (state.retCall) return;
        if (listOf(value)) {
            Moves moves;
            movesOf("", value, moves);
            for (const auto &[text, part] : moves) {
                handOver(text, "ret");
                rewrite(state.held, [&, text = text, part = part](Held &h) {
                    if (h.moved == "ret" && h.names.count(text)) h.part = part + h.part;
                    return true;
                });
            }
            return;
        }
        handOver(valueOf(value), "ret");
        deref(value);
        if (const VarDecl *var = varOf(value)) {
            state.retPlace = token(var);
            auto fact = state.facts.find(canon(var));
            if (fact != state.facts.end()) state.ret = fact->second;
        } else if (auto number = constant(value)) {
            state.ret.is = "#" + std::to_string(*number);
        } else if (auto truth = truthOf(value)) {
            state.ret.is = *truth ? "#1" : "#0";
        } else {
            const std::string text = valueOf(value);
            if (text[0] == '&') state.ret.isNot.insert("#0");
        }
    }

    // ---- conditions -------------------------------------------------------

    static Rel::Op turned(Rel::Op op) {
        switch (op) {
        case Rel::EQ: return Rel::NE;
        case Rel::NE: return Rel::EQ;
        case Rel::LT: return Rel::GE;
        case Rel::LE: return Rel::GT;
        case Rel::GT: return Rel::LE;
        case Rel::GE: return Rel::LT;
        }
        return op;
    }

    static Rel::Op mirrored(Rel::Op op) {
        switch (op) {
        case Rel::LT: return Rel::GT;
        case Rel::LE: return Rel::GE;
        case Rel::GT: return Rel::LT;
        case Rel::GE: return Rel::LE;
        default: return op;
        }
    }

    // The edge on which tested is truth. False: no run takes it.
    bool edge(const Expr *tested, bool truth, State &next) {
        using namespace clang;
        if (!tested) return true;
        const Expr *expr = chosen(tested)->IgnoreParenCasts();
        while (const auto *un = llvm::dyn_cast<UnaryOperator>(expr)) {
            if (un->getOpcode() != UO_LNot) break;
            expr = chosen(un->getSubExpr())->IgnoreParenCasts();
            truth = !truth;
        }
        if (auto number = constant(expr)) return (*number != 0) == truth;
        Rel rel{Rel::NE, 0};
        std::string address;
        const Expr *subject = expr;
        if (const auto *cmp = llvm::dyn_cast<BinaryOperator>(expr); cmp && cmp->isComparisonOp()) {
            switch (cmp->getOpcode()) {
            case BO_EQ: rel.op = Rel::EQ; break;
            case BO_NE: rel.op = Rel::NE; break;
            case BO_LT: rel.op = Rel::LT; break;
            case BO_LE: rel.op = Rel::LE; break;
            case BO_GT: rel.op = Rel::GT; break;
            case BO_GE: rel.op = Rel::GE; break;
            default: return true;
            }
            auto right = constant(cmp->getRHS());
            auto left = constant(cmp->getLHS());
            if (left && right) return holds(*left, Rel{rel.op, *right}) == truth;
            if (right) {
                subject = cmp->getLHS();
                rel.value = *right;
            } else if (left) {
                subject = cmp->getRHS();
                rel.value = *left;
                rel.op = mirrored(rel.op);
            } else {
                if (rel.op != Rel::EQ && rel.op != Rel::NE) return true;
                const std::string text = valueOf(cmp->getRHS());
                if (text[0] != '&' || unknown(text)) return true;
                subject = cmp->getLHS();
                address = text;
            }
        } else if (const auto *op = llvm::dyn_cast<BinaryOperator>(expr); op && !op->isAssignmentOp()) {
            if (auto known = truthOf(expr)) return *known == truth;
            const Expr *open = openPart(expr);
            return open == expr || edge(open, truth, next);
        }
        if (!truth) rel.op = turned(rel.op);
        return compare(subject, rel, address, next);
    }

    // The value, without the assignment that stores it: (p = f()) is p.
    static const Expr *assignedTo(const Expr *expr) {
        using namespace clang;
        for (;;) {
            expr = expr->IgnoreParenCasts();
            const auto *op = llvm::dyn_cast<BinaryOperator>(expr);
            if (!op || op->getOpcode() != BO_Assign) return expr;
            expr = op->getLHS();
        }
    }

    // What a comparison with a number says about a value that is 0 or 1.
    static std::optional<bool> asTruth(const Rel &rel) {
        if (rel.value != 0 && rel.value != 1) return std::nullopt;
        if (rel.op == Rel::EQ) return rel.value == 1;
        if (rel.op == Rel::NE) return rel.value == 0;
        return std::nullopt;
    }

    // From here on subject is in rel to its value, or to an address.
    bool compare(const Expr *subject, const Rel &rel, const std::string &address, State &next) {
        subject = assignedTo(subject);
        const VarDecl *var = varOf(subject);
        if (var && !learn(canon(var), rel, address, next)) return false;
        if (!address.empty()) return true;
        if (auto truth = asTruth(rel)) {
            auto known = var ? state.means.find(canon(var)) : state.means.end();
            const Expr *test = known != state.means.end() ? known->second : isTest(subject) ? subject : nullptr;
            if (test && !edge(test, *truth, next)) return false;
        }
        const auto *call = llvm::dyn_cast<CallExpr>(subject);
        std::set<std::string> places;
        if (!call) places.insert(valueOf(subject));
        if (!call && subject->isLValue()) places.insert(placeOf(subject));
        const auto named = [&places](const std::set<std::string> &names) {
            return std::any_of(names.begin(), names.end(), [&places](const std::string &n) { return places.count(n) != 0; });
        };
        const auto passes = [&](std::vector<Cond> &conds) {
            for (auto &cond : conds) {
                if (!(call && cond.call == call) && !named(cond.ties)) continue;
                if (!canSucceed(cond.result, rel)) return false;
                auto &values = cond.result.values;
                for (auto it = values.begin(); it != values.end();) it = holds(*it, rel) ? std::next(it) : values.erase(it);
            }
            return true;
        };
        Result anyNumber;
        anyNumber.always = false;
        anyNumber.number = true;
        const std::string lent = pointerPlace(subject);
        const bool none = subject->getType()->isSignedIntegerType() ? !canSucceed(anyNumber, rel) : rel.op == Rel::EQ;
        rewrite(next.held, [&](Held &h) {
            if (!passes(h.conds)) return false;
            if (!h.unless.empty() && !passes(h.unless)) {
                h.unless.clear();
                if (!h.names.empty()) h.moved.clear();
            }
            // A handle that equals a constant is the mark for "none".
            if (kindOf(h.pair) == Kind::Handle && none && named(h.names)) return false;
            // The pointer that comes with it is null: nothing was taken.
            return !(rel.op == Rel::EQ && rel.value == 0 && !lent.empty() && h.lent.count(lent));
        });
        rewrite(next.given, [&](Given &g) {
            const bool worked = passes(g.conds);
            if (!worked && g.borrowed) next.tried.insert({g.pair, g.names});
            return worked;
        });
        return true;
    }

    // The way from a switch to one of its cases, or past all of them.
    bool way(const clang::SwitchStmt *choice, const clang::CFGBlock *to, State &next) {
        const clang::Stmt *label = to->getLabel();
        const Expr *subject = chosen(choice->getCond());
        const auto number = constant(subject);
        bool other = true, open = true;
        const auto one = [&](const Rel &rel) {
            open = open && (number ? holds(*number, rel) : compare(subject, rel, "", next));
        };
        for (const clang::SwitchCase *each = choice->getSwitchCaseList(); each; each = each->getNextSwitchCase()) {
            const auto *value = llvm::dyn_cast<clang::CaseStmt>(each);
            if (!value || value != label) continue;
            other = false;
            const auto low = constant(value->getLHS());
            const auto high = value->getRHS() ? constant(value->getRHS()) : low;
            if (!low || !high) continue;
            if (*low == *high) {
                one(Rel{Rel::EQ, *low});
            } else {
                one(Rel{Rel::GE, *low});
                one(Rel{Rel::LE, *high});
            }
        }
        for (const clang::SwitchCase *each = choice->getSwitchCaseList(); each && other; each = each->getNextSwitchCase()) {
            const auto *value = llvm::dyn_cast<clang::CaseStmt>(each);
            if (!value || value->getRHS()) continue;
            if (const auto known = constant(value->getLHS())) one(Rel{Rel::NE, *known});
        }
        return open;
    }

    // Whether a condition asks only if a call worked.
    bool asksStatus(const Expr *expr) const {
        using namespace clang;
        expr = expr->IgnoreParenCasts();
        while (const auto *un = llvm::dyn_cast<UnaryOperator>(expr)) {
            if (un->getOpcode() != UO_LNot) break;
            expr = un->getSubExpr()->IgnoreParenCasts();
        }
        if (const auto *cmp = llvm::dyn_cast<BinaryOperator>(expr); cmp && cmp->isComparisonOp()) {
            if (constant(cmp->getRHS())) expr = cmp->getLHS()->IgnoreParenCasts();
            else if (constant(cmp->getLHS())) expr = cmp->getRHS()->IgnoreParenCasts();
            else return false;
        }
        expr = assignedTo(expr);
        const VarDecl *var = varOf(expr);
        if (var) {
            auto known = state.means.find(canon(var));
            if (known != state.means.end()) return asksStatus(known->second);
        }
        if (!llvm::isa<CallExpr>(expr) && !(var && callVars.count(var))) return false;
        const auto *en = expr->getType()->getAs<EnumType>();
        return en && std::any_of(pairs.begin(), pairs.end(), [&](const ResourcePair &pair) {
            return std::any_of(pair.ok.begin(), pair.ok.end(), [&](const std::string &name) {
                auto owner = enumOf.find(name);
                return owner != enumOf.end() && owner->second == en->getDecl()->getCanonicalDecl();
            });
        });
    }

    static bool learn(const VarDecl *var, const Rel &rel, const std::string &address, State &next) {
        if (!var->hasLocalStorage()) return true;
        const std::string value = address.empty() ? "#" + std::to_string(rel.value) : address;
        Fact fact;
        auto it = next.facts.find(var);
        if (it != next.facts.end()) fact = it->second;
        if (fact.is) {
            if (*fact.is == value) return rel.op != Rel::NE && rel.op != Rel::LT && rel.op != Rel::GT;
            const bool numbers = (*fact.is)[0] == '#' && value[0] == '#';
            if (numbers) return holds(std::stoll(fact.is->substr(1)), rel);
            return rel.op != Rel::EQ; // two objects, or an object and null
        }
        if (rel.op == Rel::EQ) {
            if (fact.isNot.count(value)) return false;
            fact.isNot.clear();
            fact.is = value;
        } else if (rel.op == Rel::NE) {
            fact.isNot.insert(value);
        } else {
            return true;
        }
        next.facts[var] = fact;
        return true;
    }

    // ---- one function -----------------------------------------------------

    bool relevant(const Stmt *stmt) const {
        if (!stmt) return false;
        if (const auto *call = llvm::dyn_cast<CallExpr>(stmt)) {
            if (const FunctionDecl *callee = target(call)) {
                const std::string name = callee->getNameAsString();
                for (const auto &pair : pairs) {
                    if (contains(pair.acquire, name) || contains(pair.release, name) || contains(pair.release_all, name))
                        return true;
                }
                auto sum = summaries.find(callee->getCanonicalDecl());
                if (sum != summaries.end() && !(sum->second == Summary())) return true;
            }
        }
        for (const Stmt *child : stmt->children()) {
            if (relevant(child)) return true;
        }
        return false;
    }

    void pointed(const VarDecl *var, const Expr *value) {
        if (!var || !var->hasLocalStorage() || !var->getType()->isPointerType() || constant(value)) return;
        std::string text = valueOf(value);
        text = text.size() > 1 && text[0] == '&' ? text.substr(1) : std::string();
        for (size_t at = text.find('['); at != std::string::npos; at = text.find('[', at + 1)) {
            size_t end = at + 1;
            for (int depth = 1; end < text.size() && depth > 0; ++end) depth += text[end] == '[' ? 1 : text[end] == ']' ? -1 : 0;
            text.replace(at + 1, end - at - 2, "?");
        }
        auto [it, fresh] = pointsInto.try_emplace(var, text);
        if (!fresh && it->second != text) it->second.clear();
    }

    // Notes where the results of the calls go whose value expr can have.
    void land(const Expr *expr, const Goes &to) {
        using namespace clang;
        if (!expr) return;
        expr = expr->IgnoreParenCasts();
        if (const Expr *last = lastOf(expr)) return land(last, to);
        if (const auto *either = llvm::dyn_cast<ConditionalOperator>(expr)) {
            land(either->getTrueExpr(), to);
            land(either->getFalseExpr(), to);
        } else if (const auto *or_ = llvm::dyn_cast<BinaryConditionalOperator>(expr)) {
            land(or_->getCommon(), to);
            land(or_->getFalseExpr(), to);
        } else if (const auto *op = llvm::dyn_cast<BinaryOperator>(expr); op && op->getOpcode() == BO_Comma) {
            land(op->getRHS(), to);
        } else if (const auto *list = listOf(expr)) {
            for (const auto &[part, init] : partsOf(list)) {
                Goes each = to;
                each.part += part;
                land(init, each);
            }
        } else if (const auto *call = llvm::dyn_cast<CallExpr>(expr)) {
            goes[call] = to;
            if (const VarDecl *var = to.place ? varOf(to.place) : static_cast<const VarDecl *>(nullptr)) callVars.insert(var);
        }
    }

    void collect(const Stmt *stmt, bool statement) {
        using namespace clang;
        if (!stmt) return;
        if (statement || llvm::isa<DeclStmt>(stmt) || llvm::isa<ReturnStmt>(stmt)) statements.insert(stmt);
        if (const auto *either = llvm::dyn_cast<ConditionalOperator>(stmt)) {
            for (const Expr *side : {either->getTrueExpr(), either->getFalseExpr()}) sideOf[side->IgnoreParens()] = {either, side};
        }
        if (const auto *expr = llvm::dyn_cast<Expr>(stmt); expr && statement) land(expr, Goes());
        if (const auto *op = llvm::dyn_cast<BinaryOperator>(stmt)) {
            if (op->getOpcode() == BO_Comma) land(op->getLHS(), Goes());
            if (op->isAdditiveOp()) {
                for (const Expr *side : {op->getLHS(), op->getRHS()}) {
                    if (const auto *call = llvm::dyn_cast<CallExpr>(side->IgnoreParenCasts())) reckoned.insert(call);
                }
            }
            if (op->getOpcode() == BO_Assign) {
                Goes to;
                to.to = Goes::Place;
                to.place = op->getLHS();
                to.owner = op;
                land(op->getRHS(), to);
                pointed(varOf(op->getLHS()), op->getRHS());
            }
        }
        if (const auto *decl = llvm::dyn_cast<DeclStmt>(stmt)) {
            for (const Decl *d : decl->decls()) {
                const auto *var = llvm::dyn_cast<VarDecl>(d);
                if (!var || !var->hasInit()) continue;
                Goes to;
                to.to = Goes::Place;
                to.text = token(var);
                to.owner = var;
                land(var->getInit(), to);
                if (llvm::isa<CallExpr>(var->getInit()->IgnoreParenCasts())) callVars.insert(var);
                pointed(var, var->getInit());
            }
        }
        if (const auto *ret = llvm::dyn_cast<ReturnStmt>(stmt); ret && ret->getRetValue()) {
            Goes to;
            to.to = Goes::Returned;
            to.owner = ret;
            land(ret->getRetValue(), to);
        }
        if (const auto *value = llvm::dyn_cast<StmtExpr>(stmt)) {
            for (const Stmt *child : value->getSubStmt()->body()) collect(child, child != value->getSubStmt()->body_back());
            return;
        }
        for (const Stmt *child : stmt->children()) collect(child, isStatement(stmt, child));
    }

    // Whether child stands in stmt for itself, not for its value.
    static bool isStatement(const Stmt *stmt, const Stmt *child) {
        using namespace clang;
        if (llvm::isa<CompoundStmt>(stmt) || llvm::isa<LabelStmt>(stmt)) return true;
        if (const auto *s = llvm::dyn_cast<IfStmt>(stmt)) return child == s->getThen() || child == s->getElse();
        if (const auto *s = llvm::dyn_cast<ForStmt>(stmt)) return child == s->getInit() || child == s->getInc() || child == s->getBody();
        if (const auto *s = llvm::dyn_cast<WhileStmt>(stmt)) return child == s->getBody();
        if (const auto *s = llvm::dyn_cast<DoStmt>(stmt)) return child == s->getBody();
        if (const auto *s = llvm::dyn_cast<SwitchStmt>(stmt)) return child == s->getBody();
        if (const auto *s = llvm::dyn_cast<SwitchCase>(stmt)) return child == s->getSubStmt();
        return false;
    }

    Summary walk(const FunctionDecl *fd) {
        using namespace clang;
        func = fd;
        goes.clear();
        reckoned.clear();
        callVars.clear();
        tempNames.clear();
        pointsInto.clear();
        sideOf.clear();
        statements.clear();
        said.clear();
        tangled = false;
        state = State();
        collect(fd->getBody(), false);
        tracks = false;
        for (unsigned p = 0; p < pairs.size() && !reporting; ++p) tracks = tracks || callsRelease(fd->getBody(), p);
        CFG::BuildOptions opts;
        opts.setAllAlwaysAdd();
        auto graph = CFG::buildCFG(fd, fd->getBody(), &ctx.ast, opts);
        if (!graph) return Summary();
        std::map<const CFGBlock *, std::set<State>> seen;
        std::vector<std::pair<const CFGBlock *, State>> work;
        auto enter = [&](const CFGBlock *block, State next) {
            auto &here = seen[block];
            if (here.size() >= kFactCap) {
                next.facts.clear();
                next.means.clear();
                next.asked.clear();
                next.many = true;
            }
            if (here.size() >= kPathCap) {
                tangled = true;
                return;
            }
            if (here.insert(next).second) work.emplace_back(block, std::move(next));
        };
        enter(&graph->getEntry(), State());
        while (!work.empty()) {
            auto [block, now] = std::move(work.back());
            work.pop_back();
            std::vector<State> ways = {std::move(now)};
            for (const auto &element : *block) {
                const auto each = element.getAs<CFGStmt>();
                if (!each) continue;
                const Stmt *stmt = each->getStmt();
                for (size_t i = 0, count = ways.size(); i < count; ++i) {
                    state = std::move(ways[i]);
                    transfer(stmt);
                    ways[i] = std::move(state);
                    for (auto &fork : forks) ways.push_back(std::move(fork));
                    forks.clear();
                }
                if (!statements.count(stmt)) continue;
                for (auto &way : ways) {
                    way.sides.clear();
                    way.truths.clear();
                }
            }
            // exit(), abort(): the program ends, nothing is left to give back.
            if (block->hasNoReturnElement()) continue;
            const Stmt *term = block->getTerminatorStmt();
            // A short-circuit operand's block tests only that operand.
            const Expr *tested = lastCondition(*block);
            if (!tested) tested = llvm::dyn_cast_or_null<Expr>(block->getTerminatorCondition());
            for (const State &after : ways) {
                state = after;
                unsigned index = 0;
                for (const CFGBlock *next : block->succs()) {
                    const bool truth = index++ == 0;
                    if (!next) continue;
                    State out = after;
                    if (const auto *choice = llvm::dyn_cast_or_null<SwitchStmt>(term)) {
                        if (!way(choice, next, out)) continue;
                        if (tracks && !asksStatus(choice->getCond())) out.asked.insert({next->getLabel(), true});
                    } else if (block->succ_size() == 2) {
                        if (!edge(tested, truth, out)) continue;
                        if (tested) {
                            const Expr *bare = tested->IgnoreParenCasts();
                            bool answer = truth;
                            while (const auto *un = llvm::dyn_cast<UnaryOperator>(bare)) {
                                if (un->getOpcode() != UO_LNot) break;
                                bare = un->getSubExpr()->IgnoreParenCasts();
                                answer = !answer;
                            }
                            out.truths[bare] = answer;
                            if (tracks && !constant(tested) && !asksStatus(tested)) out.asked.insert({bare, answer});
                        }
                    }
                    // An if or a loop has its answer; && || and ?: are still parts of one.
                    if (term && !llvm::isa<Expr>(term)) {
                        out.sides.clear();
                        out.truths.clear();
                    }
                    enter(next, std::move(out));
                }
            }
        }
        if (tangled) sayTangled("the paths of " + fd->getNameAsString() + "() are too many to follow its resources");
        return finish(seen[&graph->getExit()]);
    }

    // What the paths that reach the end leave behind.
    Summary finish(const std::set<State> &ends) {
        Summary sum;
        const std::string own = func->getNameAsString();
        std::vector<std::pair<const State *, std::set<Back>>> paths;
        for (const State &end : ends) {
            std::set<Back> back;
            for (const auto &g : end.given) {
                if (!g.borrowed) continue;
                const auto names = inParams(g.names);
                if (!names.empty()) back.insert(Back{g.pair, names});
            }
            sum.mayGive.insert(back.begin(), back.end());
            sum.maySweep.insert(end.swept.begin(), end.swept.end());
            const bool first = paths.empty();
            if (first) sum.mustGive = back, sum.mustSweep = end.swept;
            for (auto it = sum.mustGive.begin(); it != sum.mustGive.end();)
                it = back.count(*it) ? std::next(it) : sum.mustGive.erase(it);
            for (auto it = sum.mustSweep.begin(); it != sum.mustSweep.end();)
                it = end.swept.count(*it) ? std::next(it) : sum.mustSweep.erase(it);
            paths.emplace_back(&end, std::move(back));
            for (const auto &h : end.held) leave(h, end, own, sum);
        }
        // The numbers that the function returns when it hands out nothing.
        for (auto &[taken, result] : sum.takes) {
            if (taken.how != "ret" || !result.always) continue;
            for (const State &end : ends) {
                const bool out = std::any_of(end.held.begin(), end.held.end(), [p = taken.pair](const Held &h) {
                    return h.pair == p && h.moved == "ret";
                });
                if (!out && end.ret.is && (*end.ret.is)[0] == '#') result.never.insert(std::stoll(end.ret.is->substr(1)));
            }
            for (const State &end : ends) {
                for (const auto &h : end.held) {
                    if (h.pair == taken.pair && h.moved == "ret" && end.ret.is && (*end.ret.is)[0] == '#')
                        result.never.erase(std::stoll(end.ret.is->substr(1)));
                }
            }
        }
        for (const auto &back : sum.mayGive) {
            if (sum.mustGive.count(back)) continue;
            for (const auto &[end, gave] : paths) {
                if (end->many || gave.count(back) || end->swept.count(back.pair)) continue;
                if (std::any_of(end->tried.begin(), end->tried.end(), [&](const auto &tried) {
                        return tried.first == back.pair && inParams(tried.second) == back.names;
                    }))
                    continue;
                const bool failed = std::any_of(paths.begin(), paths.end(), [&, end = end](const auto &other) {
                    const auto &all = other.first->asked;
                    return !other.first->many && other.second.count(back) &&
                           std::includes(all.begin(), all.end(), end->asked.begin(), end->asked.end());
                });
                if (!failed) continue;
                const Result result = resultAt(*end);
                auto [it, fresh] = sum.stays.try_emplace(back, result);
                if (!fresh) join(it->second, result);
            }
        }
        return sum;
    }

    // The names that the caller can follow: they begin at a parameter or at
    // something that the whole file shares.
    std::set<std::string> inParams(const std::set<std::string> &names) const {
        std::set<std::string> kept;
        for (const auto &name : names) {
            if (name == kWhole || (name.find('{') != std::string::npos && begins(name, true))) kept.insert(name);
        }
        return kept;
    }

    // Whether every variable in name is a parameter, or (shared) lasts.
    bool begins(const std::string &name, bool shared) const {
        for (size_t at = name.find('{'); at != std::string::npos; at = name.find('{', at + 1)) {
            const VarDecl *var = vars[std::stoul(name.substr(at + 1))];
            const auto *param = llvm::dyn_cast<clang::ParmVarDecl>(var);
            if (!(param && param->getDeclContext() == func) && !(shared && !var->hasLocalStorage())) return false;
        }
        return true;
    }

    // Whether the function reports a failure on this path; it is one of the
    // acquirers of a pair with a status.
    bool reportsFailure(const State &end, const std::string &own) {
        for (unsigned p = 0; p < pairs.size(); ++p) {
            if (!contains(pairs[p].acquire, own)) continue;
            const auto &shape = shapeOf(p, own, true);
            if (!shape || shape->result.always || shape->result.number) return false;
            const auto &ok = shape->result;
            if (end.ret.is && (*end.ret.is)[0] == '#') {
                const int64_t value = std::stoll(end.ret.is->substr(1));
                return ok.pointer ? value == 0 : ok.values.count(value) == 0;
            }
            if (ok.pointer || ok.values.empty()) return false;
            return std::all_of(ok.values.begin(), ok.values.end(), [&end](int64_t v) {
                return end.ret.isNot.count("#" + std::to_string(v)) != 0;
            });
        }
        return false;
    }

    // The results with which the function ends on this path.
    Result resultAt(const State &end) const {
        Result res;
        const QualType type = func->getReturnType();
        if (end.ret.is && (*end.ret.is)[0] == '#' && !type->isPointerType()) {
            res.always = false;
            res.values.insert(std::stoll(end.ret.is->substr(1)));
        } else if (type->isPointerType() && end.ret.isNot.count("#0")) {
            res.always = false;
            res.pointer = true;
        } else if (const auto *en = type->getAs<clang::EnumType>(); en && !end.ret.isNot.empty()) {
            for (const auto *each : en->getDecl()->enumerators()) {
                const int64_t value = each->getInitVal().getExtValue();
                if (!end.ret.isNot.count("#" + std::to_string(value))) res.values.insert(value);
            }
            res.always = res.values.empty();
        }
        return res;
    }

    // The same for a path on which h is held: its condition can say more.
    Result endsWith(const Held &h, const State &end) const {
        if (!end.ret.is) {
            for (const auto &cond : h.conds) {
                if ((!end.retPlace.empty() && cond.ties.count(end.retPlace)) || (end.retCall && end.retCall == cond.call))
                    return cond.result;
            }
        }
        return resultAt(end);
    }

    static void join(Result &old, const Result &result) {
        if (old == result) return;
        if (old.always || result.always || old.pointer != result.pointer || old.number != result.number) {
            old = Result();
            return;
        }
        old.values.insert(result.values.begin(), result.values.end());
    }

    void addTaken(Summary &sum, const Taken &taken, const Result &result) {
        auto [it, fresh] = sum.takes.try_emplace(taken, result);
        if (!fresh) join(it->second, result);
    }

    bool declaredAcquirer(const std::string &name) const {
        return std::any_of(pairs.begin(), pairs.end(),
                           [&name](const ResourcePair &pair) { return contains(pair.acquire, name); });
    }

    // A resource that is held at the end of a path.
    void leave(const Held &h, const State &end, const std::string &own, Summary &sum) {
        const Kind kind = kindOf(h.pair);
        const bool acquirer = declaredAcquirer(own);
        const bool failed = acquirer && reportsFailure(end, own);
        if (h.moved == "away") return;
        if (h.moved == "ret") {
            std::set<std::string> names;
            if (kind == Kind::Key) names.insert(keptContainer(h));
            else if (!h.part.empty()) names.insert(h.part);
            addTaken(sum, Taken{h.pair, "ret", names}, resultMoved(h, end));
            if (!acquirer && !optional(h)) offers(h, own);
            return;
        }
        if (kind == Kind::Handle) {
            // It is kept in a place that is still there after the function.
            std::set<std::string> at;
            bool lasts = false, direct = false;
            for (const auto &name : h.names) {
                if (isLocal(name) || name[0] == '=') continue;
                lasts = true;
                if (unknown(name) || name.find('{') == std::string::npos || !begins(name, false)) continue;
                at.insert(name);
                for (unsigned i = 0; i < func->getNumParams(); ++i) direct = direct || name == behind(token(func->getParamDecl(i)));
            }
            if (!at.empty()) {
                addTaken(sum, Taken{h.pair, "at", at}, endsWith(h, end));
                if (failed && !optional(h)) sayLeak(h, true);
                if (!acquirer && direct && !optional(h)) offers(h, own);
            }
            if (lasts) {
                if (at.empty() && h.moved.empty() && endsHere(h)) sayLeak(h, false);
                return;
            }
        }
        if (optional(h)) return;
        const bool lasting = kind == Kind::Whole ||
                             (kind == Kind::Object && !h.names.empty() && !isLocal(*h.names.begin()));
        if (h.loose && callsRelease(func->getBody(), h.pair)) return;
        if (kind == Kind::Handle && element(h) && releasesByIndex(func->getBody(), h.pair)) return;
        // A signal watched for the whole program: its flag outlives the function.
        if (!h.home.empty() && !isLocal(h.home)) return;
        if (acquirer) {
            if (failed) sayLeak(h, true);
            else if (kind == Kind::Handle || (kind == Kind::Object && !lasting)) sayLeak(h, false);
            else if (!lasting && !belongs(h, own)) sayLeak(h, false);
            return;
        }
        if (lasting) {
            if (endsHere(h)) sayLeak(h, false);
            return;
        }
        if (kind == Kind::Lock || kind == Kind::Key) {
            // A helper of this file takes it for its caller, who is looked at.
            if (!func->isExternallyVisible() && calledHere(func)) {
                std::set<std::string> names = inParams(h.names);
                if (names.empty()) names.insert(container(h));
                addTaken(sum, Taken{h.pair, "id", names}, endsWith(h, end));
                return;
            }
        }
        sayLeak(h, false);
    }

    // What the whole program shares ends with main(), unless a function that
    // this file does not show may have given it back.
    bool endsHere(const Held &h) const {
        std::set<const FunctionDecl *> seen;
        return func->isMain() && !optional(h) && !callsUnseen(func->getBody(), seen);
    }

    bool callsUnseen(const Stmt *stmt, std::set<const FunctionDecl *> &seen) const {
        if (!stmt) return false;
        if (const auto *call = llvm::dyn_cast<CallExpr>(stmt)) {
            const FunctionDecl *callee = target(call);
            if (!callee) return true;
            const std::string name = callee->getNameAsString();
            const bool declared = std::any_of(pairs.begin(), pairs.end(), [&name](const ResourcePair &pair) {
                return contains(pair.acquire, name) || contains(pair.release, name) || contains(pair.release_all, name);
            });
            const auto &sm = ctx.ast.getSourceManager();
            const FunctionDecl *def = callee->getDefinition();
            if (!declared && def && seen.insert(def).second && callsUnseen(def->getBody(), seen)) return true;
            // A header that declares its pairs has said which of its functions take something back.
            const auto speaks = [&](const FunctionDecl *fd) {
                const auto file = sm.getFileID(sm.getExpansionLoc(fd->getLocation()));
                return std::any_of(pairs.begin(), pairs.end(), [&](const ResourcePair &pair) {
                    auto named = pair.release.empty() ? decls.end() : decls.find(pair.release.front());
                    return named != decls.end() && sm.getFileID(sm.getExpansionLoc(named->second->getLocation())) == file;
                });
            };
            if (!declared && !def && !callee->getBuiltinID() && !sm.isInSystemHeader(sm.getExpansionLoc(callee->getLocation())) &&
                !speaks(callee->getCanonicalDecl()))
                return true;
        }
        for (const Stmt *child : stmt->children()) {
            if (callsUnseen(child, seen)) return true;
        }
        return false;
    }

    // Whether a lock or a hold is a part of what the acquirer own hands out:
    // the one that takes that back gives this back, too.
    bool belongs(const Held &h, const std::string &own) const {
        if (contains(pairs[h.pair].acquire, own)) return true;
        bool seen = false;
        for (const auto &pair : pairs) {
            if (!contains(pair.acquire, own)) continue;
            for (const auto &name : pair.release) {
                if (contains(pairs[h.pair].release, name)) return true;
                auto fd = decls.find(name);
                const FunctionDecl *def = fd == decls.end() ? nullptr : fd->second->getDefinition();
                if (!def) continue;
                seen = true;
                if (callsRelease(def->getBody(), h.pair)) return true;
            }
        }
        if (seen) return false;
        // The releaser is in another file. It cannot reach what this file keeps to itself.
        return std::none_of(h.names.begin(), h.names.end(), [&](const std::string &name) {
            const VarDecl *var = rootOf(name.substr(name.find('|') + 1));
            return var && !var->hasLocalStorage() && !var->isExternallyVisible();
        });
    }

    static bool element(const Held &h) {
        return std::any_of(h.names.begin(), h.names.end(),
                           [](const std::string &name) { return name.find('[') != std::string::npos; });
    }

    // Whether a release is given an element or a member that is not known by
    // its name alone, so that it can be any.
    bool releasesByIndex(const Stmt *stmt, unsigned p) const {
        if (!stmt) return false;
        if (const auto *call = llvm::dyn_cast<CallExpr>(stmt); call && callsRelease(call, p)) {
            const FunctionDecl *callee = target(call);
            if (!callee || !contains(pairs[p].release, callee->getNameAsString())) return true;
            for (const Expr *arg : call->arguments()) {
                if (!exactPlace(arg)) return true;
            }
        }
        for (const Stmt *child : stmt->children()) {
            if (releasesByIndex(child, p)) return true;
        }
        return false;
    }

    bool exactPlace(const Expr *expr) const {
        using namespace clang;
        for (;;) {
            expr = expr->IgnoreParenCasts();
            if (const auto *member = llvm::dyn_cast<MemberExpr>(expr); member && !member->isArrow()) {
                expr = member->getBase();
            } else if (const auto *sub = llvm::dyn_cast<ArraySubscriptExpr>(expr)) {
                if (!constant(sub->getIdx()) || !sub->getBase()->IgnoreParenImpCasts()->getType()->isArrayType()) return false;
                expr = sub->getBase();
            } else {
                return !llvm::isa<UnaryOperator>(expr) && !llvm::isa<MemberExpr>(expr);
            }
        }
    }

    // For a key that the function returns.
    std::string keptContainer(const Held &h) const {
        const std::string id = container(h);
        return id.substr(0, id.find('|'));
    }

    // The key belongs to the helper, its container to the caller.
    std::string container(const Held &h) const {
        if (h.names.empty()) return "?";
        const std::string id = *h.names.begin();
        const size_t bar = id.find('|');
        if (bar == std::string::npos) return "?";
        const auto kept = inParams({id.substr(0, bar)});
        return (kept.empty() ? std::string("?") : *kept.begin()) + "|?";
    }

    // The same for a resource that is the result itself, or comes with it.
    Result resultMoved(const Held &h, const State &end) const {
        for (const auto &cond : h.conds) {
            if ((end.retCall && cond.call == end.retCall) || (!end.retPlace.empty() && cond.ties.count(end.retPlace)))
                return cond.result;
        }
        return Result();
    }

    bool callsRelease(const Stmt *stmt, unsigned p) const {
        if (!stmt) return false;
        if (const auto *call = llvm::dyn_cast<CallExpr>(stmt)) {
            if (const FunctionDecl *callee = target(call)) {
                if (contains(pairs[p].release, callee->getNameAsString())) return true;
                auto sum = summaries.find(callee->getCanonicalDecl());
                if (sum != summaries.end() &&
                    std::any_of(sum->second.mayGive.begin(), sum->second.mayGive.end(),
                                [p](const Back &back) { return back.pair == p; }))
                    return true;
            }
        }
        for (const Stmt *child : stmt->children()) {
            if (callsRelease(child, p)) return true;
        }
        return false;
    }

    static bool callsFunction(const Stmt *stmt, const FunctionDecl *fd) {
        if (!stmt) return false;
        if (const auto *call = llvm::dyn_cast<CallExpr>(stmt)) {
            const FunctionDecl *callee = target(call);
            if (callee && callee->getCanonicalDecl() == fd->getCanonicalDecl()) return true;
        }
        for (const Stmt *child : stmt->children()) {
            if (callsFunction(child, fd)) return true;
        }
        return false;
    }

    bool calledHere(const FunctionDecl *fd) const {
        return std::any_of(ctx.functions.begin(), ctx.functions.end(), [fd](const FunctionDecl *other) {
            return other && other->isThisDeclarationADefinition() && callsFunction(other->getBody(), fd);
        });
    }

    // ---- the declarations themselves --------------------------------------

    bool inPublicHeader(const FunctionDecl *fd) const { return isPublicHeader(ctx, fd->getLocation()); }

    // A public function hands out a declared resource and no header says so.
    void offers(const Held &h, const std::string &own) {
        if (!reporting) return;
        const FunctionDecl *decl = nullptr;
        for (const auto *redecl : func->redecls()) {
            if (inPublicHeader(redecl)) decl = redecl;
        }
        if (!decl || !said.insert({"offers", func}).second) return;
        ctx.addM25Diag("T-L1-RESOURCE-UNDECLARED", decl->getLocation(),
                       own + "() hands its caller what " + calleeName(h.call) +
                           "() took, and no header declares it as an acquirer",
                       "Write it above the function: @tartarus-resource acquire=" + own +
                           " release=" + pairs[h.pair].release.front() +
                           " ok=<the status that means success>.");
    }

    // A declaration that does not fit its functions would check nothing.
    void checkDeclarations() {
        for (unsigned p = 0; p < pairs.size(); ++p) {
            const ResourcePair &pair = pairs[p];
            for (const bool take : {true, false}) {
                for (const auto &name : take ? pair.acquire : pair.release) {
                    auto fd = decls.find(name);
                    if (fd == decls.end() || !inPublicHeader(fd->second)) continue;
                    std::string why;
                    if (!shapeOf(p, name, take)) {
                        why = pair.key.empty() && pair.lock.empty() && pair.object.empty()
                                  ? "nothing that one function hands out is what the other takes back"
                                  : "it has no parameter '" + (pair.key + pair.lock + pair.object) + "'";
                        if (partners(pair, take).empty()) why = "no included header declares its partner";
                    }
                    for (const auto &ok : pair.ok) {
                        if (ok[0] == '#') {
                            const QualType type = bare(fd->second->getReturnType());
                            if (type->getAs<clang::EnumType>()) {
                                why = "it returns an enumeration, so ok= takes a name and not " + ok.substr(1);
                            }
                        } else if (!enumerators.count(ok)) {
                            why = "no enumerator is named '" + ok + "'";
                        }
                    }
                    if (why.empty()) continue;
                    ctx.addM25Diag("T-L1-RESOURCE-UNDECLARED", fd->second->getLocation(),
                                   "the @tartarus-resource declaration of " + name + "() does not fit it: " + why,
                                   "Name the parameter that ties the two calls together with key=, lock= or "
                                   "object=, and the status that means success with ok=.");
                }
            }
        }
    }

    // A function that is said to store what it is given, and does not, would hide leaks.
    void checkKeepers() {
        for (const ResourcePair &pair : pairs) {
            for (const auto &item : pair.keeps) {
                const size_t colon = item.find(':');
                const std::string name = item.substr(0, colon), param = item.substr(colon + 1);
                auto fd = decls.find(name);
                if (fd == decls.end() || !inPublicHeader(fd->second)) continue;
                const int at = paramNamed(fd->second, param);
                auto known = keeps.find(fd->second->getCanonicalDecl());
                std::string wrong;
                if (at < 0) wrong = name + "() has no parameter " + param;
                else if (known != keeps.end() && !known->second.count(static_cast<unsigned>(at)))
                    wrong = "the body of " + name + "() stores neither " + param + " nor what it points to";
                if (wrong.empty()) continue;
                ctx.addM25Diag("T-L1-RESOURCE-UNDECLARED", fd->second->getLocation(),
                               "the @tartarus-resource declaration of " + name + "() does not fit it: " + wrong,
                               "keeps=<function>:<parameter> is for a parameter that the function stores for "
                               "longer than the call. Correct it or take it out.");
            }
        }
    }

  public:
    static bool isPublicHeader(const Misra25Ctx &context, clang::SourceLocation loc) {
        const auto &sm = context.ast.getSourceManager();
        const std::string file = sm.getFilename(sm.getExpansionLoc(loc)).str();
        if (file.empty() || !isPathInSlice(file, context.cfg)) return false;
        return contains(context.cfg.public_headers, makeRelativeFile(file, context.cfg));
    }
};

std::vector<std::string> words(const std::string &name) {
    std::vector<std::string> out(1);
    for (char c : name) {
        if (c == '_') out.emplace_back();
        else out.back() += c;
    }
    return out;
}

const std::set<std::string> &takesBack() {
    static const std::set<std::string> verbs = {"close",  "free", "unlock", "leave",   "unpin", "release",
                                                "rewind", "join", "fini",   "destroy", "deinit"};
    return verbs;
}

// Verbs whose "un" gives something back; "pack" and "escape" are not among them.
const std::set<std::string> &undone() {
    static const std::set<std::string> verbs = {"lock", "pin", "map", "watch", "mask", "mount", "register", "subscribe",
                                                "hold", "ref", "bind", "reserve", "park", "freeze", "link", "load"};
    return verbs;
}

// Verbs that also mean something else: they count when the header offers the
// other half of the pair under the same prefix.
const std::map<std::string, std::set<std::string>> &otherHalf() {
    static const std::map<std::string, std::set<std::string>> halves = {
        {"stop", {"start"}},
        {"commit", {"reserve"}},
        {"restore", {"save"}},
        {"detach", {"attach"}},
        {"shutdown", {"init", "start"}},
        {"dispose", {"create", "new", "init"}},
        {"term", {"init"}},
        {"uninit", {"init"}},
        {"give", {"take"}},
        {"drop", {"take", "hold"}},
        {"exit", {"enter"}},
        {"resume", {"suspend"}},
        // Outside Tier 0 a join can be one of texts or paths.
        {"join", {"start", "create", "spawn", "fork", "launch", "run"}},
    };
    return halves;
}

} // namespace

void checkResourcePairs(Misra25Ctx &ctx) {
    Walk walk(ctx, ctx.cfg.resource_pairs);
    if (walk.hasPairs()) walk.run();
}

void checkResourceNames(Misra25Ctx &ctx) {
    std::set<std::string> named, offered;
    for (const auto &pair : ctx.cfg.resource_pairs) {
        for (const auto *list : {&pair.acquire, &pair.release, &pair.release_all}) named.insert(list->begin(), list->end());
    }
    std::vector<const FunctionDecl *> found;
    for (const clang::Decl *decl : ctx.ast.getTranslationUnitDecl()->decls()) {
        const auto *fd = llvm::dyn_cast<FunctionDecl>(decl);
        if (!fd || !fd->isExternallyVisible() || !Walk::isPublicHeader(ctx, fd->getLocation())) continue;
        offered.insert(fd->getNameAsString());
        found.push_back(fd);
    }
    for (const auto *fd : found) {
        const std::string name = fd->getNameAsString();
        if (named.count(name)) continue;
        auto parts = words(name);
        // x_close_all takes back what x_close does.
        static const std::set<std::string> amounts = {"all", "every", "both", "unused", "now"};
        std::string plain = name;
        while (parts.size() > 1 && amounts.count(parts.back())) {
            plain.resize(plain.size() - parts.back().size() - 1);
            parts.pop_back();
        }
        const std::string &last = parts.back();
        const std::string stem = plain.substr(0, plain.size() - last.size());
        // A memory order: x_store_release.
        if (last == "release" && parts.size() > 1 && (parts[parts.size() - 2] == "store" || parts[parts.size() - 2] == "fence"))
            continue;
        std::string partner;
        bool takes = takesBack().count(last) != 0;
        if (last == "join" && ctx.complianceTier != "tier0") takes = false;
        auto half = otherHalf().find(last);
        if (!takes && half != otherHalf().end()) {
            for (const auto &verb : half->second) {
                if (offered.count(stem + verb)) partner = stem + verb;
            }
        }
        // x_unmap beside x_map, x_unlock_irq beside x_lock_irq.
        for (size_t i = parts.size() > 1 ? parts.size() - 2 : 0; i < parts.size() && !takes && partner.empty(); ++i) {
            if (parts[i].compare(0, 2, "un") != 0 || !undone().count(parts[i].substr(2))) continue;
            std::string other;
            for (size_t j = 0; j < parts.size(); ++j) other += (j ? "_" : "") + (j == i ? parts[j].substr(2) : parts[j]);
            if (offered.count(other)) partner = other;
        }
        if (!takes && partner.empty()) continue;
        ctx.addM25Diag("T-L1-RESOURCE-UNDECLARED", fd->getLocation(),
                       name + "() takes something back" + (partner.empty() ? "" : " that " + partner + "() hands out") +
                           ", but no @tartarus-resource declaration names it",
                       "Declare the pair in a comment of this header: @tartarus-resource acquire=" +
                           (partner.empty() ? std::string("<function>") : partner) + " release=" + name +
                           " ok=<the status that means success>. A function that takes nothing back gets a name that does not say so.");
    }
}

} // namespace tartarus

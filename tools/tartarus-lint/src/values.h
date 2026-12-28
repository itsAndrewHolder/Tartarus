#ifndef TARTARUS_LINT_VALUES_H
#define TARTARUS_LINT_VALUES_H

#include <cstddef>
#include <functional>
#include <map>
#include <memory>
#include <optional>
#include <set>
#include <unordered_map>
#include <utility>
#include <vector>

#include "clang/AST/ASTContext.h"
#include "clang/AST/Decl.h"
#include "clang/AST/Expr.h"
#include "clang/AST/Stmt.h"
#include "clang/Analysis/CFG.h"

namespace tartarus {

// Values (CP 9.19) walks the paths through a function and says which numbers an
// integer can hold where it is used. It knows what the types say, what the
// conditions on the path say, and what simple assignments give:
//
//   if ((d == -1) && (n == MIN)) { return 0; }
//   q = n / d;          two ways lead here: d is not -1, or n is not MIN
//
// Where it does not know, every number of the type is possible. So a check that
// looks for a bad value never misses one because the walk gave up: a long
// function, a deep expression or a loop costs knowledge, not a finding.
//
// The walk is made for one kind of computer at a time: with an int of 16 bits
// -x overflows for a t_i16, and with one of 32 bits it does not.

using Wide = __int128;

// Machine is what the types of C measure on one kind of computer.
struct Machine {
    unsigned int_bits, long_bits, pointer_bits;
    bool any_type = false; // a pointer to one type may lead to an object of another (-fno-strict-aliasing)
};

// Whole is an integer type on a machine; bits is 0 for anything else.
struct Whole {
    unsigned bits = 0;
    bool is_signed = false;
    bool exact = false; // _BitInt(N): it is not promoted to int
    Wide min() const;
    Wide max() const;
    Wide ones() const { return is_signed ? -1 : max(); } // all bits set
    bool operator==(const Whole &o) const { return bits == o.bits && is_signed == o.is_signed; }
};

// Numbers are the values that something can have: all from lo to hi, perhaps
// without zero, and perhaps without the one whose bits are all set (-1, or the
// greatest number of an unsigned type). There is none when lo > hi.
struct Numbers {
    Wide lo = 0, hi = -1;
    bool no_zero = false, no_ones = false;
    bool none() const { return lo > hi; }
    bool one() const { return lo == hi; }
    bool has(Wide number, const Whole &type) const;
    bool within(const Numbers &o) const { return lo >= o.lo && hi <= o.hi && (no_zero || !o.no_zero) && (no_ones || !o.no_ones); }
    bool operator==(const Numbers &o) const { return lo == o.lo && hi == o.hi && no_zero == o.no_zero && no_ones == o.no_ones; }
};

class Values {
  public:
    // Slice answers what only the caller knows about a function.
    struct Slice {
        std::function<const clang::FunctionDecl *(const clang::FunctionDecl *)> body; // its definition in this file, or null
        std::function<bool(const clang::FunctionDecl *)> foreign; // the system's or the runtime's: it changes only what it is given
    };

    // State is one way to a statement: what it says about each name that is
    // followed.
    struct State {
        std::vector<Numbers> known;
        bool operator==(const State &o) const { return known == o.known; }
    };

    Values(const clang::ASTContext &ast, const Machine &machine, Slice slice);
    ~Values();

    // possible says whether a question about a statement is answered with yes on
    // one of the ways that lead to it. 'about' are the expressions it looks at.
    using Asked = std::function<bool(const State &)>;
    bool possible(const clang::FunctionDecl *fd, const clang::Stmt *at, const std::vector<const clang::Expr *> &about, const Asked &asked);

    // The same for an expression outside of a function.
    bool possible(const Asked &asked);

    // What an expression can be in a state, and the type it has on this machine:
    // before the conversion that the operator around it asks for.
    Numbers of(const clang::Expr *expr, const State &state);
    Whole type(const clang::Expr *expr);
    Whole type(clang::QualType type) const;
    Whole promoted(Whole type) const;
    Whole common(Whole a, Whole b) const; // the type in which an operator works on both
    static Numbers converted(const Numbers &from, const Whole &source, const Whole &target);
    static Numbers all(const Whole &type) { return {type.min(), type.max(), false, false}; }

    // operand takes away what does not show in the source: parentheses and the
    // conversions that the compiler has put in.
    static const clang::Expr *operand(const clang::Expr *expr);

    // statements calls back for each statement that a function can run, the
    // expressions inside an expression too.
    void statements(const clang::FunctionDecl *fd, const std::function<void(const clang::Stmt *)> &each);
    static void inside(const clang::Stmt *stmt, const std::function<void(const clang::Stmt *)> &each);

  private:
    using States = std::vector<State>;
    struct Split;
    struct Place;
    struct Named;
    struct Outcome;
    struct Called;
    struct Function;
    struct Run;
    struct Door;
    struct Literal {
        Wide value;
        Whole type;
    };
    struct Question {
        const Asked &ask;
        std::set<int> names; // all names in it, and
        std::set<int> keys;  // those that make up its numbers
    };
    enum class Found { NO, YES, UNKNOWN };

    const clang::ASTContext &ast_;
    const Machine machine_;
    const Slice slice_;
    std::map<const clang::FunctionDecl *, std::unique_ptr<Function>> functions_;
    std::map<const clang::FunctionDecl *, std::map<std::vector<Wide>, std::optional<std::vector<Outcome>>>> outcomes_;
    std::map<const clang::CXXRecordDecl *, bool> tells_;
    std::unordered_map<const clang::Stmt *, bool> drips_;
    std::set<const clang::FunctionDecl *> followed_; // the calls that the walk is inside of
    std::unordered_map<const clang::Expr *, Whole> types_;
    std::vector<const clang::Expr *> tables_; // the constants that are being read
    Run *run_ = nullptr;
    unsigned asked_ = 0;    // how deep comesBack() is in calls
    unsigned fuel_ = 0;     // what one statement may still cost
    std::size_t steps_ = 0; // what one question may still cost

    Function &function(const clang::FunctionDecl *fd);
    void survey(Function &f);
    void show(Function &f, const clang::Stmt *stmt, bool used);
    bool tells(clang::QualType type);
    bool tells(const clang::CXXConstructorDecl *made);
    Place placeOf(const Function &f, const clang::Expr *expr) const;
    bool spell(const Function &f, const clang::Expr *expr, llvm::FoldingSetNodeID &id, Named *named, unsigned &parts) const;
    int nameOf(Function &f, const clang::Expr *expr);
    void namesIn(Function &f, const clang::Stmt *stmt, std::set<int> &out);
    void keysIn(Function &f, const clang::Expr *expr, std::set<int> &out);
    bool hits(const Place &store, const Place &read) const;
    static bool hands(const clang::CallExpr *call);
    Called called(const clang::CallExpr *call) const;
    Called dropped(const clang::CXXDestructorDecl *fd) const;
    bool quiet(const clang::CallExpr *call);
    bool quiet(const Called &to);
    bool drips(const clang::Stmt *stmt);
    bool comesBack(const Called &to);
    std::set<int> relevant(const Function &f, std::set<int> from, bool conditions) const;
    Found walk(Run &run, const clang::Stmt *at, const Question *question, States *ends);
    static bool covers(const State &wide, const State &narrow);
    static void widen(const Run &run, State &old, const State &next);
    static bool enter(const Run &run, Door &door, State state, const std::vector<std::size_t> &asked);
    void leave(const clang::CFGBlock &block, States states, const std::function<void(const clang::CFGBlock *, States)> &enter);

    Whole typeOf(const clang::Expr *expr);
    std::optional<Literal> literal(const clang::IntegerLiteral *number);
    std::optional<Numbers> constant(const clang::Expr *expr);
    bool elements(const clang::Expr *place, std::vector<const clang::Expr *> &out, bool &zero) const;
    Numbers binary(clang::BinaryOperatorKind op, const clang::Expr *lhs, const clang::Expr *rhs, const State &state);
    Numbers make(const clang::Expr *expr, const Whole &is, const State &state);
    Numbers answer(const clang::CallExpr *call, const Whole &is);
    bool steady(const clang::Expr *expr) const;
    static const clang::Expr *givenOnce(const Function &f, const clang::VarDecl *var);
    const clang::Expr *copied(const clang::Expr *expr) const;
    int slot(const clang::Expr *expr);

    Split split(const clang::Expr *cond, States in);
    void compare(const clang::BinaryOperator *op, const State &state, Split &out);
    bool limit(const clang::Expr *expr, const Numbers &allowed, State &state);
    bool limitAs(const clang::Expr *expr, const Numbers &allowed, const Whole &type, State &state);
    bool apart(clang::BinaryOperatorKind kind, const clang::Expr *lhs, const clang::Expr *rhs, const Whole &is, State &state);
    void shifted(const clang::Expr *less, const clang::Expr *more, bool equal, State &state);
    static bool truth(const clang::Expr *expr);
    static void join(State &into, const State &other);
    static void trim(States &states);

    void step(States &states, const clang::Stmt *stmt);
    void assign(States &states, const void *key, const Place &to, int name, const clang::Expr *value);
    void change(State &state, const void *key, const Place &to, int name, const Numbers &value) const;
    void forget(States &states) const;
    void call(States &states, const clang::CallExpr *call);
    const std::vector<Outcome> *follow(const clang::FunctionDecl *fd, std::vector<Numbers> given);
};

} // namespace tartarus

#endif

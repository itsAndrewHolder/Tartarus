#ifndef TARTARUS_LINT_WAYS_H
#define TARTARUS_LINT_WAYS_H

#include <cstdint>
#include <map>
#include <optional>
#include <set>
#include <tuple>
#include <utility>
#include <vector>

#include "clang/AST/ASTContext.h"
#include "clang/AST/Decl.h"
#include "clang/AST/Expr.h"
#include "clang/AST/ParentMap.h"
#include "clang/AST/Stmt.h"
#include "clang/Analysis/CFG.h"
#include "llvm/ADT/FoldingSet.h"

namespace tartarus {

// Ways (CP 9.18) walks the paths through one function and says whether a
// statement can be reached without a guard. A guard is one way out of a
// condition. It can be about one entry of a table: then it holds for the index
// or the pointer that names the entry, until that one changes.
//
//   for (i = 0U; i < 4U; ++i) { if (slots[i].owner == owner) { break; } }
//   if (i == 4U) { return NULL; }
//   slots[i].uses = 1U;
//
// The last line is reached only behind the guard: the way out at the end of the
// loop leaves i at 4, and the second condition ends that path. So the walk keeps
// what the conditions say about the locals that they compare.
class Ways {
  public:
    using Name = llvm::FoldingSetNodeID; // an index or a pointer that names an entry
    using Names = std::set<Name>;

    // Edge is the way out of a block where its condition holds (side 1) or does
    // not (side 0), or one way out of a switch (kCase and up, in the order of the
    // graph). Without names the guard holds until the function returns.
    static constexpr int kCase = 2;
    struct Edge {
        const clang::CFGBlock *by;
        int side;
        Names names;
    };

    // Goal says which of the names have to be the guarded ones. ANY: rows[i][j] is
    // behind a guard on i. EVERY: no name got another value since the guard.
    enum Goal { ANY, EVERY };

    Ways(const clang::ASTContext &ast, const clang::CFG &cfg, const clang::ParentMap &parents);

    // open says whether a path leads to a statement without one of the guards. It
    // starts behind the statement 'from', or at the top of the function.
    bool open(const clang::Stmt *from, const clang::Stmt *to, const Names &names, const std::vector<Edge> &guards, Goal goal,
              const std::set<clang::CFGBlock *> &deciders);

    // Marks are the statements that keep the next call away. One of 'given' (a
    // value that nobody knows) is none when the test reads it afterwards:
    // taken = a; if (taken == 1U).
    struct Marks {
        std::set<const clang::Stmt *> all, given;
        const clang::Stmt *read = nullptr; // where the test reads the state
    };

    // unmarked says whether a path takes a guard, writes, hands the memory out and
    // ends without a mark. Without a guard it is every path.
    bool unmarked(const Edge *guard, const Marks &marks, const clang::Stmt *write, const clang::Stmt *handout, const Names &handed,
                  const std::set<clang::CFGBlock *> &deciders);

    // What names the entry that a condition reads, the one that a statement
    // writes to, and the one that it hands out.
    Names entryRead(const clang::Expr *expr, int depth = 0);
    Names entryWritten(const clang::Stmt *stmt);
    Names entryHanded(const clang::Stmt *stmt);
    Names localsOf(const clang::Expr *expr);

    // sameEntry says whether a statement changes the entry that is read there.
    // busy[1] is surely another one than busy[0] (NO), busy[i + 1U] is not known to
    // be busy[i] (UNKNOWN).
    enum Same { NO, UNKNOWN, YES };
    Same sameEntry(const clang::Stmt *change, const clang::Expr *read);

    // wide takes away the parentheses and the casts that keep the value. One to
    // a type that holds every number up to 'most' keeps it too.
    const clang::Expr *wide(const clang::Expr *expr, std::int64_t most = -1) const;

  private:
    struct Fact { // what a condition says about a local: i < 4U
        const clang::VarDecl *var;
        clang::BinaryOperatorKind op;
        std::optional<std::int64_t> number; // the other side, or
        const clang::Expr *with;            // what stands there when it is no number
    };
    struct Bound { // a local and what it is compared with
        const clang::VarDecl *var;
        std::optional<std::int64_t> number;
        Name with;
        bool natural;                            // the local is never below zero
        std::set<const clang::ValueDecl *> made; // what the other side is made of
    };
    struct Source { // one value that a local gets
        const clang::VarDecl *var;
        const clang::Expr *value;
        Names names;
        std::set<const clang::VarDecl *> locals;
    };
    struct State {
        std::uint64_t held = 0;
        std::vector<int> from;            // for each name: the source that its local has its value from, or -1
        std::vector<unsigned char> known; // for each bound: which of less, equal and more are possible
        const clang::Expr *arm = nullptr; // the side of the last ?: that gave an address
        unsigned done = 0;                // what unmarked() has met on this path
        bool operator<(const State &o) const { return std::tie(held, from, known, arm, done) < std::tie(o.held, o.from, o.known, o.arm, o.done); }
    };
    struct Named {
        Name name;
        const clang::VarDecl *var; // the local, when the name is one
        std::set<const clang::VarDecl *> locals;
    };

    struct Spot {
        const clang::CFGBlock *block;
        unsigned at;
    };

    const clang::ASTContext &ast_;
    const clang::CFG &cfg_;
    const clang::ParentMap &parents_;
    std::map<const clang::Stmt *, Spot> spots_;               // the elements of the blocks
    std::map<Name, std::set<const clang::VarDecl *>> inside_; // the locals of each name
    std::map<Name, const clang::VarDecl *> plain_;            // the names that are a local
    std::map<const clang::Stmt *, const clang::ConditionalOperator *> arms_; // both sides of each ?:
    std::vector<Source> sources_;
    std::set<const clang::VarDecl *> shown_; // locals that something else can change: a stored address, a lambda
    std::vector<Named> names_;
    std::vector<Bound> bounds_;

    static const clang::VarDecl *localOf(const clang::Expr *expr);
    static void localsIn(const clang::Stmt *stmt, std::set<const clang::VarDecl *> &out);
    static void partsOf(const clang::Stmt *stmt, std::set<const clang::ValueDecl *> &out);
    std::optional<std::int64_t> number(const clang::Expr *expr) const;
    void survey(const clang::Stmt *stmt);
    void source(const clang::VarDecl *var, const clang::Expr *value);
    void name(const clang::Expr *expr, Names &out);
    void index(const clang::Expr *expr, Names &out);
    void place(const clang::Expr *expr, Names &out);
    void value(const clang::Expr *expr, Names &out);
    void arguments(const clang::Stmt *call, Names &out, bool numbers);
    Name nameOf(const clang::VarDecl *var);
    const clang::Expr *taken(const State &state, const clang::Expr *expr) const;
    bool handsNothing(const State &state, const clang::Stmt *stmt) const;
    std::optional<Spot> spotOf(const clang::Stmt *stmt) const;
    void track(const Names &names, const std::vector<Edge> &guards);
    void trackBounds(const Names &names, const std::set<clang::CFGBlock *> &deciders);
    void bound(const clang::VarDecl *var, const Fact &fact);
    std::optional<Fact> factOf(const clang::Expr *cond, bool holds) const;
    static unsigned char possible(const Bound &bound, const Fact &fact);
    unsigned char anything(const Bound &bound) const;
    bool pass(State &state, const clang::Expr *cond, bool holds) const;
    void hold(State &state, const Names &names) const;
    void run(State &state, const clang::Stmt *stmt, bool top) const;
    void changeShown(State &state, const clang::Expr *through) const;
    void change(State &state, const clang::ValueDecl *decl, const clang::Expr *value, int step) const;
    std::optional<bool> walk(const clang::Stmt *from, const clang::Stmt *to, const Names &names, const std::vector<Edge> &guards, Goal goal) const;
    std::optional<bool> walkUnmarked(const Edge *guard, const Marks &marks, const std::map<const clang::Stmt *, Names> &entries,
                                     const clang::Stmt *write, const clang::Stmt *handout, const Names &handed) const;
    Names entryChanged(const clang::Stmt *stmt);
    Names alsoNamed(Names names) const;
    std::optional<std::vector<std::int64_t>> rowsOf(const clang::Expr *expr) const;
    State top() const;
    bool isNull(const State &state, const Names &names) const;
    bool heldAt(const State &state, const Names &names, Goal goal) const;
};

} // namespace tartarus

#endif

// T-L1-NONREENTRANT (CP 9.18): state that a function keeps where its caller
// cannot see it. A second call, from a callback, another thread or an interrupt,
// changes what the first caller still works with.
//
// Part one is a table: the functions of C and POSIX that keep a result, a place
// or a setting of their own (hidden_state_gen.h, written from the table in
// internal/diag/reentrant.go). A call is a finding, and so is their address.
//
// Part two needs no names. A function of the slice hands out static memory (it
// returns the address, stores it behind a parameter, or puts it into a structure
// that the caller gets), and the same call writes to that memory. That is right
// only where the write is guarded by state that the function keeps for it:
//   - a slot that is marked as taken before it is handed out,
//   - an object that is set up once,
//   - an index into the memory that only goes forward, and does not come round,
//   - an entry that the caller names: by its index, by a key that stands in it, or
//     by a number for which a switch picks one of several.
// A static buffer of bytes or numbers that is handed out is a finding without a
// write too: every caller gets the same one to write to.
//
// Whether a function of another file writes to what it gets is known when that
// file is read (CrossTUState::fills).
//
// A function that only its own file calls has the finding itself when it writes
// over what it handed out. What it hands out without a write is judged in the
// function that others can call.
#include "checks_state.h"

#include "branch.h"
#include "ways.h"
#include "checks_misra25.h"
#include "json_out.h"

#include "clang/AST/ASTContext.h"
#include "clang/AST/Decl.h"
#include "clang/AST/DeclCXX.h"
#include "clang/AST/Expr.h"
#include "clang/AST/ExprCXX.h"
#include "clang/AST/ParentMap.h"
#include "clang/AST/RecursiveASTVisitor.h"
#include "clang/AST/Stmt.h"
#include "clang/Analysis/Analyses/CFGReachabilityAnalysis.h"
#include "clang/Analysis/Analyses/Dominators.h"
#include "clang/Analysis/CFG.h"
#include "clang/Analysis/CFGStmtMap.h"
#include "llvm/ADT/FoldingSet.h"
#include "llvm/Support/Casting.h"

#include <algorithm>
#include <cctype>
#include <cstdint>
#include <map>
#include <memory>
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
using llvm::cast;
using llvm::dyn_cast;
using llvm::dyn_cast_or_null;
using llvm::isa;

const char *const kRule = "T-L1-NONREENTRANT";

enum class Keeps { RESULT, PLACE, SETTING };

struct HiddenState {
    const char *name;
    const char *header;
    Keeps keeps;
    int null_arg; // the state is hidden only when this argument is null; -1: always
    const char *hint;
};

#include "hidden_state_gen.h"

const HiddenState *findHiddenState(const std::string &name) {
    static const std::map<std::string, const HiddenState *> rows = [] {
        std::map<std::string, const HiddenState *> out;
        for (const HiddenState &row : kHiddenState) out.emplace(row.name, &row);
        return out;
    }();
    const auto it = rows.find(name);
    return it == rows.end() ? nullptr : it->second;
}

const char *keptText(Keeps keeps) {
    switch (keeps) {
    case Keeps::RESULT: return "keeps its result in memory of its own, and the next call writes over it";
    case Keeps::PLACE: return "remembers between calls where it was, in one place that all callers share";
    case Keeps::SETTING: return "changes a setting that the whole program shares";
    }
    return "";
}

// ---------------------------------------------------------------------------
// Part one: the functions of the system
// ---------------------------------------------------------------------------

struct NameUse {
    const clang::DeclRefExpr *ref;
    const CallExpr *call;   // null: the address is taken
    const FunctionDecl *in; // null: outside of every function
};

class NameUses : public clang::RecursiveASTVisitor<NameUses> {
  public:
    std::vector<NameUse> uses;

    bool TraverseUnaryExprOrTypeTraitExpr(clang::UnaryExprOrTypeTraitExpr *) { return true; } // not evaluated
    bool TraverseDecltypeTypeLoc(clang::DecltypeTypeLoc) { return true; }

    bool TraverseDecl(clang::Decl *decl) {
        const FunctionDecl *const before = in_;
        if (const auto *fd = dyn_cast_or_null<FunctionDecl>(decl)) in_ = fd;
        const bool goOn = RecursiveASTVisitor::TraverseDecl(decl);
        in_ = before;
        return goOn;
    }

    bool TraverseLambdaExpr(clang::LambdaExpr *lambda) {
        const FunctionDecl *const before = in_;
        in_ = lambda->getCallOperator();
        const bool goOn = RecursiveASTVisitor::TraverseLambdaExpr(lambda);
        in_ = before;
        return goOn;
    }

    bool VisitCallExpr(CallExpr *call) {
        const Expr *named = call->getCallee()->IgnoreParenImpCasts();
        while (const auto *op = dyn_cast<clang::UnaryOperator>(named)) named = op->getSubExpr()->IgnoreParenImpCasts(); // (*f)(x)
        if (const auto *ref = dyn_cast<clang::DeclRefExpr>(named)) {
            called_.insert(ref);
            uses.push_back({ref, call, in_});
        }
        return true;
    }

    bool VisitDeclRefExpr(clang::DeclRefExpr *ref) {
        if (isa<FunctionDecl>(ref->getDecl()) && called_.count(ref) == 0) uses.push_back({ref, nullptr, in_});
        return true;
    }

  private:
    std::set<const clang::DeclRefExpr *> called_;
    const FunctionDecl *in_ = nullptr;
};

// NullFlow says whether a null pointer gets into an argument: one that stands
// there, one side of ?:, or a local that has it on some path of the function.
//
//   mbstate_t *p = NULL; mbrlen(s, n, p);
//   if (p == NULL) { mbrlen(s, n, p); }
//
// A parameter that is only handed on says nothing: that is up to the caller.
class NullFlow {
  public:
    NullFlow(clang::ASTContext &ast, const FunctionDecl *fd) : ast_(ast) {
        const Stmt *body = fd && fd->doesThisDeclarationHaveABody() && !fd->isDependentContext() ? fd->getBody() : nullptr;
        if (!body) return;
        clang::CFG::BuildOptions options;
        options.AddImplicitDtors = false;
        cfg_ = clang::CFG::buildCFG(fd, const_cast<Stmt *>(body), &ast, options);
        if (!cfg_) return;
        parents_ = std::make_unique<clang::ParentMap>(const_cast<Stmt *>(body));
        for (const clang::CFGBlock *block : *cfg_) {
            for (const clang::CFGElement &element : *block) {
                if (const auto one = element.getAs<clang::CFGStmt>()) elements_.insert(one->getStmt());
            }
        }
        // mbstate_t *p = NULL, *q = p; is two elements, which only the graph knows.
        for (const auto &split : cfg_->synthetic_stmts()) {
            for (const clang::Decl *one : split.first->decls()) splits_[one] = split.first;
        }
    }

    bool reaches(const Expr *arg) {
        const Expr *expr = bare(arg);
        if (isNull(expr)) return true;
        if (const auto *either = dyn_cast<clang::ConditionalOperator>(expr)) return reaches(either->getTrueExpr()) || reaches(either->getFalseExpr());
        if (const auto *either = dyn_cast<clang::BinaryConditionalOperator>(expr)) return reaches(either->getFalseExpr()); // p ?: q
        if (const auto *op = dyn_cast<clang::BinaryOperator>(expr); op && (op->getOpcode() == clang::BO_Comma || op->getOpcode() == clang::BO_Assign)) return reaches(op->getRHS());
        const auto *use = dyn_cast<clang::DeclRefExpr>(expr);
        const VarDecl *var = use ? localOf(use) : nullptr;
        if (!var || !cfg_) return false;
        const auto [it, fresh] = known_.emplace(use, false); // each use is walked once
        if (fresh) known_[use] = walk(var, use);
        return known_[use];
    }

  private:
    clang::ASTContext &ast_;
    std::unique_ptr<clang::CFG> cfg_;
    std::unique_ptr<clang::ParentMap> parents_;
    std::set<const Stmt *> elements_;
    std::map<const clang::Decl *, const Stmt *> splits_; // the element of a name that is declared with others
    std::map<const clang::DeclRefExpr *, bool> known_;

    static const Expr *bare(const Expr *expr) {
        for (const Expr *last = nullptr; last != expr;) {
            last = expr;
            expr = expr->IgnoreParenCasts();
            if (const auto *full = dyn_cast<clang::FullExpr>(expr)) expr = full->getSubExpr();
        }
        return expr;
    }

    static const VarDecl *localOf(const Expr *expr) {
        const auto *ref = dyn_cast<clang::DeclRefExpr>(bare(expr));
        const auto *var = ref ? dyn_cast<VarDecl>(ref->getDecl()) : nullptr;
        return var && !var->hasGlobalStorage() && var->getType()->isPointerType() ? var->getCanonicalDecl() : nullptr;
    }

    bool isNull(const Expr *expr) const {
        if (const auto *list = dyn_cast<clang::InitListExpr>(expr)) return list->getNumInits() == 0; // p = {}
        if (expr->isValueDependent()) return false;
        if (expr->isNullPointerConstant(ast_, Expr::NPC_ValueDependentIsNotNull) != Expr::NPCK_NotNull) return true;
        Expr::EvalResult result;
        return expr->getType()->isPointerType() && expr->EvaluateAsRValue(result, ast_) && result.Val.isLValue() && result.Val.isNullPointer();
    }

    // The way out of a condition on which the local is null: 1 when it holds, 0
    // when it does not, -1 when it says nothing about the local.
    int nullSide(const Expr *cond, const VarDecl *var) const {
        cond = bare(cond);
        if (const auto *op = dyn_cast<clang::UnaryOperator>(cond); op && op->getOpcode() == clang::UO_LNot) {
            const int side = nullSide(op->getSubExpr(), var);
            return side < 0 ? side : 1 - side;
        }
        if (const auto *op = dyn_cast<clang::BinaryOperator>(cond)) {
            if (op->getOpcode() == clang::BO_Assign) return nullSide(op->getLHS(), var); // while ((p = next()))
            if (!op->isEqualityOp()) return -1;
            const bool left = isNull(bare(op->getRHS()));
            if (!left && !isNull(bare(op->getLHS()))) return -1;
            const int side = nullSide(left ? op->getLHS() : op->getRHS(), var);
            return side < 0 || op->getOpcode() == clang::BO_NE ? side : 1 - side;
        }
        return localOf(cond) == var ? 0 : -1;
    }

    // after says what a statement leaves in the local; null stays as it was where
    // it does not touch it. A part that is an element itself had its turn.
    void after(const Stmt *stmt, const VarDecl *var, bool &null) {
        if (!stmt || isa<clang::LambdaExpr>(stmt)) return;
        for (const Stmt *child : stmt->children()) {
            if (child && elements_.count(child) == 0) after(child, var, null);
        }
        if (const auto *decl = dyn_cast<clang::DeclStmt>(stmt)) {
            for (const clang::Decl *one : decl->decls()) {
                const auto *own = dyn_cast<VarDecl>(one);
                if (own && own->getCanonicalDecl() == var) null = own->getInit() && reaches(own->getInit());
            }
        } else if (const auto *op = dyn_cast<clang::BinaryOperator>(stmt); op && op->isAssignmentOp() && localOf(op->getLHS()) == var) {
            null = op->getOpcode() == clang::BO_Assign && reaches(op->getRHS());
        } else if (const auto *op = dyn_cast<clang::UnaryOperator>(stmt); op && (op->isIncrementDecrementOp() || op->getOpcode() == clang::UO_AddrOf) && localOf(op->getSubExpr()) == var) {
            null = false; // somebody else may set it
        }
    }

    const Stmt *elementOf(const Stmt *stmt) const {
        const Stmt *part = nullptr;
        while (stmt && elements_.count(stmt) == 0) {
            const auto *decl = dyn_cast<clang::DeclStmt>(stmt);
            for (const auto &one : splits_) {
                const auto *var = decl ? dyn_cast<VarDecl>(one.first) : nullptr;
                if (var && var->getInit() == part && part) return one.second;
            }
            part = stmt;
            stmt = parents_->getParent(stmt);
        }
        return stmt;
    }

    bool walk(const VarDecl *var, const Stmt *use) {
        use = elementOf(use);
        if (!use) return false;
        std::set<std::pair<const clang::CFGBlock *, bool>> met;
        std::vector<std::pair<const clang::CFGBlock *, bool>> todo = {{&cfg_->getEntry(), false}};
        while (!todo.empty()) {
            auto [block, null] = todo.back();
            todo.pop_back();
            if (!met.insert({block, null}).second) continue;
            for (const clang::CFGElement &element : *block) {
                const auto one = element.getAs<clang::CFGStmt>();
                if (!one) continue;
                if (one->getStmt() == use && null) return true;
                after(one->getStmt(), var, null);
            }
            const Expr *cond = block->succ_size() == 2 && !llvm::isa_and_nonnull<clang::SwitchStmt>(block->getTerminatorStmt()) ? lastCondition(*block) : nullptr;
            const int side = cond ? nullSide(cond, var) : -1;
            int way = 1; // the first way out is the one where the condition holds
            for (const auto &next : block->succs()) {
                if (const clang::CFGBlock *to = next.getReachableBlock()) todo.push_back({to, side < 0 ? null : side == way});
                --way;
            }
        }
        return false;
    }
};

std::string systemName(const FunctionDecl *fd) {
    if (!fd->getIdentifier()) return "";
    if (isa<clang::CXXMethodDecl>(fd)) return fd->getQualifiedNameAsString(); // std::locale::global
    llvm::StringRef name = fd->getName();
    if (!name.consume_front("__builtin_")) name.consume_front("__xpg_"); // basename() of <libgen.h>
    return name.str();
}

// namedAlready says whether another rule refuses the use itself, in this tier.
bool namedAlready(Misra25Ctx &ctx, const FunctionDecl *fd, clang::SourceLocation loc) {
    const std::string name = fd->getNameAsString();
    const BannedFacility *row = findBannedFacility(name, BannedFacility::FUNCTION);
    if (row && (!row->tier0_only || ctx.complianceTier == "tier0")) return true;
    return osConfineReports(ctx, fd, loc);
}

void checkNames(Misra25Ctx &ctx) {
    NameUses found;
    found.TraverseDecl(ctx.ast.getTranslationUnitDecl());
    std::map<const FunctionDecl *, NullFlow> flows;
    for (const NameUse &use : found.uses) {
        const auto *fd = dyn_cast<FunctionDecl>(use.ref->getDecl());
        if (!fd || !ctx.locInSlice(use.ref->getLocation())) continue;
        const std::string name = systemName(fd);
        const HiddenState *row = name.empty() ? nullptr : findHiddenState(name);
        if (!row) continue;
        const bool sometimes = row->null_arg >= 0;
        if (sometimes && use.call) { // through a pointer nobody sees what a call passes
            if (static_cast<unsigned>(row->null_arg) >= use.call->getNumArgs()) continue;
            const Expr *arg = use.call->getArg(static_cast<unsigned>(row->null_arg));
            if (arg->isPRValue() && arg->isInstantiationDependent()) continue;
            if (arg->IgnoreParenCasts()->isNullPointerConstant(ctx.ast, Expr::NPC_ValueDependentIsNotNull) == Expr::NPCK_NotNull &&
                arg->isNullPointerConstant(ctx.ast, Expr::NPC_ValueDependentIsNotNull) == Expr::NPCK_NotNull &&
                !flows.try_emplace(use.in, ctx.ast, use.in).first->second.reaches(arg)) {
                continue;
            }
        }
        const Owner owner = ownerOf(fd, ctx.cfg);
        if (owner == Owner::SLICE || namedAlready(ctx, fd, use.ref->getLocation())) continue;
        std::string text;
        if (use.call) text = "'" + name + "' " + (sometimes ? "with a null pointer for its state " : "") + keptText(row->keeps) + ".";
        else text = "The address of '" + name + "' is taken: " + (sometimes ? "with a null pointer for its state it " : "it ") + keptText(row->keeps) + ".";
        const clang::SourceLocation loc = use.call ? use.call->getBeginLoc() : use.ref->getBeginLoc();
        const size_t before = ctx.diags.size();
        ctx.addM25Diag(kRule, loc, text, row->hint);
        if (owner == Owner::UNKNOWN && ctx.diags.size() > before) {
            // Another file of the slice may define it: decided when all are read.
            ctx.crossTU.perhaps_system[name].push_back(std::move(ctx.diags.back()));
            ctx.diags.pop_back();
        }
    }
}

// ---------------------------------------------------------------------------
// Part two: static memory that a function of the slice hands out
// ---------------------------------------------------------------------------

using Statics = std::set<const VarDecl *>;

constexpr int kNoParam = -2;
constexpr int kThis = -1;
constexpr size_t kPathCap = 4;
constexpr size_t kTargetCap = 128;
constexpr int kRounds = 64;

// Target is one thing that a pointer may point to: a part of an object, or
// something that a parameter of the function leads to.
struct Target {
    const VarDecl *var = nullptr;
    const clang::CompoundLiteralExpr *literal = nullptr; // an object without a name
    int param = kNoParam;
    std::vector<const clang::FieldDecl *> path;
    Statics index;        // static state that chose the element
    bool chosen = false;  // the caller names the entry, a row or a structure
    bool fixed = true;    // the same place in every call
    bool round = false;   // the index comes round again (a mask, a remainder)
    std::int64_t span = INT64_MAX; // after so many steps: 16 for at & 15U
    bool deep = false;    // read from memory behind the parameter

    auto key() const { return std::tie(var, literal, param, path, index, chosen, fixed, round, span, deep); }
    bool operator<(const Target &o) const { return key() < o.key(); }

    bool sameObject(const Target &o) const { return var == o.var && literal == o.literal && param == o.param; }

    bool overlaps(const Target &o) const {
        if (!sameObject(o)) return false;
        for (size_t i = 0; i < std::min(path.size(), o.path.size()); ++i) {
            if (path[i] != o.path[i]) return false;
        }
        return true;
    }
};

using Targets = std::set<Target>;

// tooMany: a pointer had more targets than are kept. The check says so then.
bool tooMany = false;

void merge(Targets &to, const Targets &from) {
    for (const Target &one : from) {
        if (to.size() >= kTargetCap && to.count(one) == 0) {
            tooMany = true;
            return;
        }
        to.insert(one);
    }
}

struct Handout {
    Targets what;
    const Stmt *at = nullptr;
    clang::SourceLocation loc;
    QualType type;
    int param = kNoParam; // kNoParam: returned
};

struct Write {
    Targets what;
    const Stmt *at = nullptr;
    bool counts = false; // goes on from what was there: ++n, n += 2U
    std::string perhaps; // the argument of a function that only another file can judge
};

// Spoil is what a function writes to without a guard, for those that call it.
struct Spoil {
    Target what;
    bool counts;
    std::string perhaps;
    bool operator<(const Spoil &o) const { return std::tie(what, counts, perhaps) < std::tie(o.what, o.counts, o.perhaps); }
};

// StateChange is one write to state that a condition may rest on: static memory,
// or what a parameter points to.
struct StateChange {
    Target place;
    const Stmt *at;
    enum Kind { SET, CLEAR, FORWARD, CALL } kind; // CLEAR: a constant
    std::optional<std::int64_t> value;            // the constant, when it is a number or null
    bool operator<(const StateChange &o) const { return std::tie(place, at, kind, value) < std::tie(o.place, o.at, o.kind, o.value); }
};

// Graph is the control flow of one function, made when a finding needs it.
struct Graph {
    std::unique_ptr<clang::CFG> cfg;
    std::unique_ptr<clang::ParentMap> parents;
    std::unique_ptr<clang::CFGStmtMap> blocks;
    std::unique_ptr<clang::ControlDependencyCalculator> control;
    std::unique_ptr<clang::CFGReverseBlockReachabilityAnalysis> reach;
    std::map<const Stmt *, unsigned> order; // the place of a statement in its block
    std::unique_ptr<Ways> ways;
};

struct Unit {
    const FunctionDecl *fd = nullptr;
    const Stmt *body = nullptr;
    std::map<const VarDecl *, std::vector<const Expr *>> sources; // what is assigned to each local; null: not known
    std::vector<Handout> handouts;
    std::vector<Write> writes;
    std::set<StateChange> changes;
    Statics reads;                              // static state it reads, with the functions it calls
    std::set<const VarDecl *> tainted;          // locals with a value from a parameter
    std::map<const VarDecl *, Statics> derived; // locals with a value from static state
    std::set<Unit *> callees;
    bool storesInput = false;                   // keeps a value of a parameter in static memory
    bool comesRound = false;                    // returns an index that comes round again
    Targets result;                             // what the summary says it returns
    std::map<int, Targets> given;               // what it stores behind a parameter
    std::set<Spoil> spoils;                     // static objects it writes without a guard
    std::map<int, std::set<Spoil>> fills;       // parameters it writes through without one (what is not used)
    std::unique_ptr<Graph> graph;
    bool drawn = false;
    enum Owned { NOT, BY_KEY, NEW };            // whose an entry is that the function hands out: the caller's by
    std::map<const VarDecl *, Owned> owned;     // the key it gives, or one that nobody has yet
};

bool isStatic(const VarDecl *var) { return var && var->hasGlobalStorage(); }

class Handing {
  public:
    explicit Handing(Misra25Ctx &ctx) : ctx_(ctx) {}

    void run() {
        gather();
        if (units_.empty()) return;
        bool any = false;
        for (const auto &unit : units_) any = any || unit->fd != nullptr;
        if (!any) return;
        // First what points where, then who writes to it without a guard: a guard
        // is judged when all that it rests on is known.
        tooMany = false;
        bool steady = settle();
        settled_ = true;
        steady = settle() && steady;
        if (!steady) {
            ctx_.addM25Diag(kRule, units_.front()->fd->getLocation(),
                            "The functions of this file call each other in too many ways to see what static memory they hand out.",
                            "Split the file, or let the caller pass the memory.");
        }
        const auto first = static_cast<std::ptrdiff_t>(ctx_.diags.size());
        for (Unit *unit : calleesFirst()) report(*unit);
        if (tooMany) {
            ctx_.addM25Diag(kRule, units_.front()->fd->getLocation(),
                            "A pointer in this file can lead to so many objects that the check cannot tell which static memory is handed out.",
                            "Split the file, or let the caller pass the memory.");
        }
        std::sort(ctx_.diags.begin() + first, ctx_.diags.end(), [](const LintDiagnostic &a, const LintDiagnostic &b) {
            return std::tie(a.file, a.line, a.column, a.message) < std::tie(b.file, b.line, b.column, b.message);
        });
        tellOthers();
    }

  private:
    Misra25Ctx &ctx_;
    std::vector<std::unique_ptr<Unit>> units_;
    std::map<const FunctionDecl *, Unit *> byDecl_;
    std::vector<const VarDecl *> files_;
    std::map<const VarDecl *, Targets> env_; // what a variable, or a pointer inside it, may point to
    std::set<const FunctionDecl *> addressed_;
    std::set<const FunctionDecl *> lambdas_;
    std::set<std::pair<unsigned, const void *>> said_;
    std::map<const Unit *, std::set<const void *>> reported_; // the objects with a finding in each function
    Unit *unit_ = nullptr;
    std::set<const VarDecl *> seen_; // the locals that comesRound has followed
    bool changed_ = false;
    bool settled_ = false;

    bool settle() {
        for (int round = 0; round < kRounds; ++round) {
            changed_ = false;
            for (const VarDecl *var : files_) {
                if (var->getInit()) keep(env_[canonical(var)], var->getType()->isReferenceType() ? place(var->getInit()) : value(var->getInit()));
            }
            if (round % 2 == 0) {
                for (auto unit = units_.begin(); unit != units_.end(); ++unit) follow(**unit);
            } else {
                for (auto unit = units_.rbegin(); unit != units_.rend(); ++unit) follow(**unit);
            }
            if (!changed_) return true;
        }
        return false;
    }

    void follow(Unit &unit) {
        unit_ = &unit;
        unit.handouts.clear();
        unit.writes.clear();
        unit.changes.clear();
        walk(unit.body);
        if (const auto *ctor = dyn_cast<clang::CXXConstructorDecl>(unit.fd)) initializers(ctor);
        sumUp(unit);
    }

    // calleesFirst puts a function behind those that it calls.
    std::vector<Unit *> calleesFirst() const {
        std::vector<Unit *> out;
        std::set<Unit *> met;
        for (const auto &unit : units_) {
            std::vector<std::pair<Unit *, bool>> todo = {{unit.get(), false}};
            while (!todo.empty()) {
                const auto [one, done] = todo.back();
                todo.pop_back();
                if (done) {
                    out.push_back(one);
                } else if (met.insert(one).second) {
                    todo.push_back({one, true});
                    for (Unit *callee : one->callees) todo.push_back({callee, false});
                }
            }
        }
        return out;
    }

    // fillKey names one argument of a function in every file.
    static std::string fillKey(const FunctionDecl *fd, unsigned at) {
        return fd->getQualifiedNameAsString() + "/" + std::to_string(fd->getNumParams()) + "#" + std::to_string(at);
    }

    // tellOthers says of each function that other files can call which arguments
    // it writes to.
    void tellOthers() {
        for (const auto &unit : units_) {
            if (!unit->fd->isExternallyVisible()) continue;
            for (unsigned i = 0; i < unit->fd->getNumParams(); ++i) {
                auto &to = ctx_.crossTU.fills[fillKey(unit->fd, i)];
                const auto it = unit->fills.find(static_cast<int>(i));
                if (it == unit->fills.end()) continue;
                for (const Spoil &one : it->second) {
                    if (!one.counts) to.insert(one.perhaps);
                }
            }
        }
    }

    static const VarDecl *canonical(const VarDecl *var) { return var->getCanonicalDecl(); }

    void keep(Targets &to, const Targets &from) {
        const size_t before = to.size();
        merge(to, from);
        changed_ = changed_ || to.size() != before;
    }

    template <typename T> void note(std::set<T> &to, const T &one) { changed_ = to.insert(one).second || changed_; }

    // --- the functions -----------------------------------------------------

    void add(const FunctionDecl *fd) {
        if (!fd || !fd->hasBody() || fd->isDependentContext() || fd->isInvalidDecl()) return;
        const FunctionDecl *with = fd->getDefinition();
        if (!with || !with->getBody() || byDecl_.count(with->getCanonicalDecl())) return;
        auto unit = std::make_unique<Unit>();
        unit->fd = with;
        unit->body = with->getBody();
        collectSources(unit->body, unit->sources);
        byDecl_[with->getCanonicalDecl()] = unit.get();
        units_.push_back(std::move(unit));
        survey(with->getBody(), false);
    }

    static const VarDecl *localOf(const Expr *expr) {
        const auto *ref = dyn_cast<clang::DeclRefExpr>(expr->IgnoreParenImpCasts());
        const auto *var = ref ? dyn_cast<VarDecl>(ref->getDecl()) : nullptr;
        return var && !isStatic(var) ? canonical(var) : nullptr;
    }

    static void collectSources(const Stmt *stmt, std::map<const VarDecl *, std::vector<const Expr *>> &out) {
        if (!stmt || isa<clang::LambdaExpr>(stmt)) return;
        if (const auto *decl = dyn_cast<clang::DeclStmt>(stmt)) {
            for (const clang::Decl *one : decl->decls()) {
                const auto *var = dyn_cast<VarDecl>(one);
                if (var && !isStatic(var) && var->getInit()) out[canonical(var)].push_back(var->getInit());
            }
        } else if (const auto *op = dyn_cast<clang::BinaryOperator>(stmt); op && op->isAssignmentOp()) {
            if (const VarDecl *var = localOf(op->getLHS())) out[var].push_back(op->isCompoundAssignmentOp() ? op : op->getRHS());
        } else if (const auto *op = dyn_cast<clang::UnaryOperator>(stmt)) {
            const VarDecl *var = op->isIncrementDecrementOp() || op->getOpcode() == clang::UO_AddrOf ? localOf(op->getSubExpr()) : nullptr;
            if (var) out[var].push_back(op->isIncrementDecrementOp() ? op : nullptr);
        }
        for (const Stmt *child : stmt->children()) collectSources(child, out);
    }

    // The one value that a local ever gets, or null.
    const Expr *onlySource(const VarDecl *var) const {
        if (!unit_) return nullptr;
        const auto it = unit_->sources.find(canonical(var));
        return it != unit_->sources.end() && it->second.size() == 1 ? it->second.front() : nullptr;
    }

    // survey finds the lambdas of a body and the functions that are named
    // without being called.
    void survey(const Stmt *stmt, bool callee) {
        if (!stmt) return;
        if (const auto *ref = dyn_cast<clang::DeclRefExpr>(stmt)) {
            const auto *fd = dyn_cast<FunctionDecl>(ref->getDecl());
            if (fd && !callee) addressed_.insert(fd->getCanonicalDecl());
            return;
        }
        if (const auto *lambda = dyn_cast<clang::LambdaExpr>(stmt)) {
            lambdas_.insert(lambda->getCallOperator()->getCanonicalDecl());
            for (const Expr *init : lambda->capture_inits()) survey(init, false);
            add(lambda->getCallOperator());
            return;
        }
        if (const auto *cast = dyn_cast<clang::CastExpr>(stmt); cast && cast->getCastKind() == clang::CK_UserDefinedConversion) {
            const auto *method = dyn_cast_or_null<clang::CXXConversionDecl>(cast->getConversionFunction());
            if (method && method->getParent()->isLambda()) addressed_.insert(method->getParent()->getLambdaCallOperator()->getCanonicalDecl());
        }
        if (const auto *call = dyn_cast<CallExpr>(stmt)) {
            survey(call->getCallee()->IgnoreParenImpCasts(), true);
            for (const Expr *arg : call->arguments()) survey(arg, false);
            return;
        }
        for (const Stmt *child : stmt->children()) survey(child, false);
    }

    void variables(const clang::DeclContext *in) {
        for (const clang::Decl *decl : in->decls()) {
            if (const auto *var = dyn_cast<VarDecl>(decl)) {
                if (var->getInit() && !var->getType()->isDependentType() && !var->isInvalidDecl()) {
                    files_.push_back(var);
                    survey(var->getInit(), false);
                }
            } else if (isa<clang::LinkageSpecDecl, clang::NamespaceDecl, clang::CXXRecordDecl>(decl)) {
                const auto &sm = ctx_.ast.getSourceManager();
                if (!sm.isInSystemHeader(decl->getLocation())) variables(llvm::cast<clang::DeclContext>(decl));
            }
        }
    }

    void gather() {
        const auto &sm = ctx_.ast.getSourceManager();
        for (const FunctionDecl *fd : ctx_.functions) {
            if (fd->doesThisDeclarationHaveABody() && !sm.isInSystemHeader(fd->getLocation())) add(fd);
        }
        variables(ctx_.ast.getTranslationUnitDecl());
    }

    Unit *unitOf(const FunctionDecl *fd) const {
        if (!fd) return nullptr;
        const auto it = byDecl_.find(fd->getCanonicalDecl());
        return it == byDecl_.end() ? nullptr : it->second;
    }

    bool isOpen(const Unit &unit) const { // others can call it
        const FunctionDecl *fd = unit.fd->getCanonicalDecl();
        if (addressed_.count(fd)) return true;
        return lambdas_.count(fd) == 0 && unit.fd->isExternallyVisible();
    }

    // --- where a pointer points --------------------------------------------

    static bool isConstObject(QualType type) {
        while (const auto *array = type->getAsArrayTypeUnsafe()) type = array->getElementType();
        return type.isConstQualified();
    }

    int paramOf(const VarDecl *var) const {
        const auto *param = dyn_cast<clang::ParmVarDecl>(var);
        if (!param || !unit_) return kNoParam;
        for (unsigned i = 0; i < unit_->fd->getNumParams(); ++i) {
            if (unit_->fd->getParamDecl(i) == param) return static_cast<int>(i);
        }
        return kNoParam;
    }

    Targets held(const VarDecl *var) { // what the value of a variable points to
        Targets out;
        const int param = paramOf(var);
        if (param != kNoParam) {
            Target one;
            one.param = param;
            out.insert(one);
        }
        const auto it = env_.find(canonical(var));
        if (it != env_.end()) merge(out, it->second);
        return out;
    }

    Targets behind(const Targets &from) { // the pointers stored there
        Targets out;
        for (const Target &one : from) {
            if (one.param != kNoParam) {
                Target next = one;
                next.path.clear();
                next.fixed = true;
                next.round = false;
                next.span = INT64_MAX;
                next.chosen = false;
                next.deep = true;
                out.insert(next);
            } else if (one.var) {
                merge(out, held(one.var));
            } else if (one.literal) {
                merge(out, value(one.literal->getInitializer()));
            }
        }
        return out;
    }

    static Targets inside(Targets from, const clang::FieldDecl *field) {
        Targets out;
        for (Target one : from) {
            if (one.path.size() < kPathCap) one.path.push_back(field);
            out.insert(one);
        }
        return out;
    }

    bool isConstant(const Expr *expr) const {
        Expr::EvalResult result;
        return !expr->isValueDependent() && expr->EvaluateAsInt(result, ctx_.ast);
    }

    // ~7U and its like, which round down to a multiple.
    bool roundsDown(const Expr *expr) const {
        Expr::EvalResult result;
        return !expr->isValueDependent() && expr->EvaluateAsInt(result, ctx_.ast) && (~result.Val.getInt()).isMask();
    }

    // Two constants that make x / 8U * 8U.
    bool sameNumber(const Expr *a, const Expr *b) const {
        Expr::EvalResult one, other;
        return !a->isValueDependent() && !b->isValueDependent() && a->EvaluateAsInt(one, ctx_.ast) && b->EvaluateAsInt(other, ctx_.ast) &&
               llvm::APSInt::isSameValue(one.Val.getInt(), other.Val.getInt());
    }

    // rounded is the number that an expression rounds to a multiple, or null.
    const Expr *rounded(const Expr *expr) const {
        const auto *op = dyn_cast<clang::BinaryOperator>(expr->IgnoreParenCasts());
        if (!op) return nullptr;
        for (const bool left : {true, false}) {
            const Expr *with = left ? op->getLHS() : op->getRHS(), *other = left ? op->getRHS() : op->getLHS();
            if (op->getOpcode() == clang::BO_And && roundsDown(other)) return with;
            const auto *part = dyn_cast<clang::BinaryOperator>(with->IgnoreParenCasts());
            if (op->getOpcode() == clang::BO_Mul && part && part->getOpcode() == clang::BO_Div && sameNumber(part->getRHS(), other)) return part->getLHS();
        }
        return nullptr;
    }

    // namedByCaller: a parameter, a member of what one points to, or one of them
    // and a constant. A mask or a remainder brings two callers to one entry.
    bool namedByCaller(const Expr *expr, int depth = 0) {
        if (!expr || !unit_ || depth > 4) return false;
        expr = expr->IgnoreParenCasts();
        if (const auto *op = dyn_cast<clang::BinaryOperator>(expr)) {
            if (!op->isAdditiveOp() || isConstant(op->getLHS()) == isConstant(op->getRHS())) return false;
            return namedByCaller(isConstant(op->getLHS()) ? op->getRHS() : op->getLHS(), depth + 1);
        }
        if (const auto *member = dyn_cast<clang::MemberExpr>(expr)) {
            return isa<clang::FieldDecl>(member->getMemberDecl()) && namedByCaller(member->getBase(), depth + 1);
        }
        if (const auto *op = dyn_cast<clang::UnaryOperator>(expr)) return op->getOpcode() == clang::UO_Deref && namedByCaller(op->getSubExpr(), depth + 1);
        if (isa<clang::CXXThisExpr>(expr)) return true;
        const auto *ref = dyn_cast<clang::DeclRefExpr>(expr);
        const auto *var = ref ? dyn_cast<VarDecl>(ref->getDecl()) : nullptr;
        if (!var || isStatic(var)) return false;
        if (paramOf(var) != kNoParam) return unit_->sources.count(canonical(var)) == 0;
        return namedByCaller(onlySource(var), depth + 1) || (depth == 0 && translated(var));
    }

    // translated says whether a local is a number that stands for one of the
    // caller's: case 1U: i = 0U; break; case 2U: i = 1U; break. Two numbers of
    // the caller never give one.
    bool translated(const VarDecl *var) {
        const auto it = unit_->sources.find(canonical(var));
        if (it == unit_->sources.end() || it->second.size() < 2) return false;
        std::set<std::int64_t> met;
        for (const Expr *one : it->second) {
            Expr::EvalResult result;
            if (!one || one->isValueDependent() || !one->EvaluateAsRValue(result, ctx_.ast)) return false;
            const auto value = number(result.Val);
            if (!value || !met.insert(*value).second) return false;
        }
        const Graph *graph = graphOf(*unit_);
        return graph && std::all_of(it->second.begin(), it->second.end(), [&](const Expr *one) { return onlyFor(*graph, one); });
    }

    static bool narrow(QualType type, const clang::ASTContext &ast) { return type->isIntegerType() && ast.getTypeSize(type) < 32; }

    // Whether a cast cuts off a part of the state that it reads.
    bool cuts(const clang::CastExpr *cast) {
        if (cast->getCastKind() != clang::CK_IntegralCast || !narrow(cast->getType(), ctx_.ast)) return false;
        for (const VarDecl *one : readsOf(cast->getSubExpr())) {
            const QualType type = elementOf(one->getType());
            if (!type->isIntegerType() || ctx_.ast.getTypeSize(type) > ctx_.ast.getTypeSize(cast->getType())) return true;
        }
        return false;
    }

    // comesRound says whether an index made from static state starts again: a
    // mask, a remainder, or a number of 8 or 16 bits. Without 'small' such a
    // number does not count by itself: a condition can stop it at its end.
    bool comesRound(const Stmt *stmt, int depth = 0, bool small = true) {
        if (depth == 0) seen_.clear();
        if (!stmt || !unit_ || isa<clang::UnaryExprOrTypeTraitExpr>(stmt) || isa<clang::LambdaExpr>(stmt)) return false;
        if (depth > 256) return true; // too deep to say that it does not
        if (const auto *op = dyn_cast<clang::BinaryOperator>(stmt)) {
            if (const Expr *inner = rounded(op)) return comesRound(inner, depth + 1, small);
            switch (op->getOpcode()) {
            case clang::BO_And: case clang::BO_Rem: case clang::BO_Div: case clang::BO_Shr: case clang::BO_Xor:
            case clang::BO_AndAssign: case clang::BO_RemAssign: case clang::BO_DivAssign: case clang::BO_ShrAssign: case clang::BO_XorAssign:
                if (!readsOf(op).empty()) return true;
                break;
            default: break;
            }
        }
        if (const auto *cast = dyn_cast<clang::CastExpr>(stmt)) {
            if (small ? cast->getCastKind() == clang::CK_IntegralCast && narrow(cast->getType(), ctx_.ast) && !readsOf(cast->getSubExpr()).empty() : cuts(cast)) return true;
        }
        if (const auto *ref = dyn_cast<clang::DeclRefExpr>(stmt)) {
            const auto *var = dyn_cast<VarDecl>(ref->getDecl());
            if (!var) return false;
            if (isStatic(var)) return small && narrow(var->getType(), ctx_.ast) && !isConstObject(var->getType());
            const auto it = unit_->sources.find(canonical(var));
            if (it == unit_->sources.end() || !seen_.insert(canonical(var)).second) return false; // once is enough, and ++i leads back to i
            return std::any_of(it->second.begin(), it->second.end(), [&](const Expr *one) { return one != stmt && comesRound(one, depth + 1, small); });
        }
        if (const auto *call = dyn_cast<CallExpr>(stmt)) {
            const Unit *unit = unitOf(call->getDirectCallee());
            if (unit && unit->comesRound) return true;
        }
        for (const Stmt *child : stmt->children()) {
            if (comesRound(child, depth + 1, small)) return true;
        }
        return false;
    }

    Targets element(const Targets &from, const Expr *index, QualType type) {
        const bool chosen = (type->isRecordType() || type->isArrayType()) && namedByCaller(index);
        const Statics state = readsOf(index);
        const bool fixed = isConstant(index), round = !state.empty() && comesRound(index);
        const std::int64_t span = round ? spanOf(index) : INT64_MAX;
        Targets out;
        for (Target one : from) {
            one.index.insert(state.begin(), state.end());
            one.chosen = one.chosen || chosen;
            one.fixed = one.fixed && fixed;
            one.round = one.round || round;
            one.span = std::min(one.span, span);
            out.insert(one);
        }
        return out;
    }

    // spanOf is the number of steps after which an index comes round, 0 when it
    // is not known. A number of 8 or 16 bits has none here: a condition can stop
    // it before its end.
    std::int64_t spanOf(const Stmt *stmt, int depth = 0) {
        if (!stmt || isa<clang::UnaryExprOrTypeTraitExpr>(stmt) || isa<clang::LambdaExpr>(stmt)) return INT64_MAX;
        if (depth > 32) return 0;
        std::int64_t out = INT64_MAX;
        if (const auto *op = dyn_cast<clang::BinaryOperator>(stmt)) {
            if (const Expr *inner = rounded(op)) return spanOf(inner, depth + 1);
            const auto with = known(op->getRHS()), other = known(op->getLHS());
            switch (op->getOpcode()) {
            case clang::BO_Rem:
                if (!readsOf(op).empty()) out = with && *with > 0 ? *with : 0;
                break;
            case clang::BO_And: {
                const std::int64_t mask = with ? *with : other ? *other : -1;
                if (!readsOf(op).empty()) out = mask >= 0 && mask < INT64_MAX && (mask & (mask + 1)) == 0 ? mask + 1 : 0;
                break;
            }
            case clang::BO_Div: case clang::BO_Shr: case clang::BO_Xor:
            case clang::BO_AndAssign: case clang::BO_RemAssign: case clang::BO_DivAssign: case clang::BO_ShrAssign: case clang::BO_XorAssign:
                if (!readsOf(op).empty()) return 0;
                break;
            default: break;
            }
        }
        if (const auto *cast = dyn_cast<clang::CastExpr>(stmt); cast && cuts(cast)) {
            out = std::int64_t{1} << (ctx_.ast.getTypeSize(cast->getType()) - (cast->getType()->isSignedIntegerOrEnumerationType() ? 1U : 0U));
        }
        if (const auto *ref = dyn_cast<clang::DeclRefExpr>(stmt)) {
            const auto *var = dyn_cast<VarDecl>(ref->getDecl());
            if (!unit_ || !var || isStatic(var)) return out;
            const auto it = unit_->sources.find(canonical(var));
            if (it == unit_->sources.end()) return out;
            for (const Expr *one : it->second) {
                if (one != stmt) out = std::min(out, spanOf(one, depth + 8));
            }
            return out;
        }
        if (const auto *call = dyn_cast<CallExpr>(stmt)) {
            const Unit *unit = unitOf(call->getDirectCallee());
            if (unit && unit->comesRound) return 0;
        }
        for (const Stmt *child : stmt->children()) out = std::min(out, spanOf(child, depth + 1));
        return out;
    }

    Targets of(const VarDecl *var) {
        Target one;
        one.var = canonical(var);
        return {one};
    }

    // place is where the object that an expression names lies.
    Targets place(const Expr *expr) {
        if (!expr) return {};
        expr = expr->IgnoreParens();
        if (const auto *ref = dyn_cast<clang::DeclRefExpr>(expr)) {
            const auto *var = dyn_cast<VarDecl>(ref->getDecl());
            if (!var) return {};
            return var->getType()->isReferenceType() ? held(var) : of(var);
        }
        if (const auto *member = dyn_cast<clang::MemberExpr>(expr)) {
            if (const auto *var = dyn_cast<VarDecl>(member->getMemberDecl())) return of(var);
            const auto *field = dyn_cast<clang::FieldDecl>(member->getMemberDecl());
            if (!field) return {};
            const Targets base = member->isArrow() ? value(member->getBase()) : place(member->getBase());
            const Targets out = inside(base, field);
            return field->getType()->isReferenceType() ? behind(out) : out;
        }
        if (const auto *sub = dyn_cast<clang::ArraySubscriptExpr>(expr)) return element(value(sub->getBase()), sub->getIdx(), sub->getType());
        if (const auto *op = dyn_cast<clang::UnaryOperator>(expr)) {
            if (op->getOpcode() == clang::UO_Deref) return value(op->getSubExpr());
            if (op->isIncrementDecrementOp() || op->getOpcode() == clang::UO_Extension) return place(op->getSubExpr());
            return {};
        }
        if (const auto *op = dyn_cast<clang::BinaryOperator>(expr)) {
            if (op->isAssignmentOp()) return place(op->getLHS());
            return op->getOpcode() == clang::BO_Comma ? place(op->getRHS()) : Targets{};
        }
        if (const auto *cond = dyn_cast<clang::AbstractConditionalOperator>(expr)) {
            Targets out = place(cond->getTrueExpr());
            merge(out, place(cond->getFalseExpr()));
            return out;
        }
        if (const auto *literal = dyn_cast<clang::CompoundLiteralExpr>(expr)) {
            Target one;
            one.literal = literal;
            return {one};
        }
        if (const auto *cast = dyn_cast<clang::CastExpr>(expr)) return place(cast->getSubExpr());
        if (const auto *opaque = dyn_cast<clang::OpaqueValueExpr>(expr)) return place(opaque->getSourceExpr());
        if (const auto *cleanup = dyn_cast<clang::FullExpr>(expr)) return place(cleanup->getSubExpr());
        if (const auto *selection = dyn_cast<clang::GenericSelectionExpr>(expr)) {
            return selection->isResultDependent() ? Targets{} : place(selection->getResultExpr());
        }
        if (const auto *call = dyn_cast<CallExpr>(expr)) return result(call); // a reference
        return {};
    }

    static bool plainRecord(QualType type) {
        const auto *record = type->getAsCXXRecordDecl();
        return !record || !record->hasDefinition() || record->isTriviallyCopyable();
    }

    // value is what the value of an expression points to: a pointer, or the
    // pointers in a structure.
    Targets value(const Expr *expr) {
        if (!expr || expr->isInstantiationDependent()) return {};
        expr = expr->IgnoreParens();
        const QualType type = expr->getType();
        if (type->isVoidType() && !isa<CallExpr>(expr)) return {};
        if (const auto *cast = dyn_cast<clang::CastExpr>(expr)) {
            switch (cast->getCastKind()) {
            case clang::CK_LValueToRValue: {
                const Expr *from = cast->getSubExpr()->IgnoreParens();
                if (const auto *ref = dyn_cast<clang::DeclRefExpr>(from)) {
                    const auto *var = dyn_cast<VarDecl>(ref->getDecl());
                    if (var && !var->getType()->isReferenceType()) return held(var);
                }
                return behind(place(from));
            }
            case clang::CK_ArrayToPointerDecay: return place(cast->getSubExpr());
            case clang::CK_FunctionToPointerDecay: return {};
            default: return value(cast->getSubExpr());
            }
        }
        if (expr->isGLValue() && !isa<CallExpr>(expr)) return behind(place(expr)); // a structure as a whole
        if (const auto *op = dyn_cast<clang::UnaryOperator>(expr)) {
            if (op->getOpcode() == clang::UO_AddrOf) return place(op->getSubExpr());
            if (op->isIncrementDecrementOp()) return shifted(value(op->getSubExpr()));
            if (op->getOpcode() == clang::UO_Extension) return value(op->getSubExpr());
            return {};
        }
        if (const auto *op = dyn_cast<clang::BinaryOperator>(expr)) {
            if (op->getOpcode() == clang::BO_Comma || op->getOpcode() == clang::BO_Assign) return value(op->getRHS());
            if (op->isCompoundAssignmentOp()) return type->isPointerType() ? behind(place(op->getLHS())) : Targets{};
            if (!op->isAdditiveOp() || !type->isPointerType()) return {};
            const bool left = op->getLHS()->getType()->isPointerType();
            return element(value(left ? op->getLHS() : op->getRHS()), left ? op->getRHS() : op->getLHS(), type->getPointeeType());
        }
        if (const auto *cond = dyn_cast<clang::AbstractConditionalOperator>(expr)) {
            Targets out = value(cond->getTrueExpr());
            merge(out, value(cond->getFalseExpr()));
            return out;
        }
        if (const auto *list = dyn_cast<clang::InitListExpr>(expr)) {
            const clang::InitListExpr *full = list->isSemanticForm() || !list->getSemanticForm() ? list : list->getSemanticForm();
            Targets out;
            for (const Expr *one : full->inits()) merge(out, one && one->isGLValue() ? place(one) : value(one));
            return out;
        }
        if (const auto *literal = dyn_cast<clang::CompoundLiteralExpr>(expr)) return value(literal->getInitializer());
        if (const auto *made = dyn_cast<clang::CXXConstructExpr>(expr)) {
            Targets out;
            if (!plainRecord(type)) return out;
            for (const Expr *arg : made->arguments()) {
                merge(out, arg->isGLValue() ? behind(place(arg)) : value(arg));
            }
            return out;
        }
        if (isa<clang::CXXThisExpr>(expr)) {
            Target one;
            one.param = kThis;
            return {one};
        }
        if (const auto *temporary = dyn_cast<clang::MaterializeTemporaryExpr>(expr)) return value(temporary->getSubExpr());
        if (const auto *bound = dyn_cast<clang::CXXBindTemporaryExpr>(expr)) return value(bound->getSubExpr());
        if (const auto *cleanup = dyn_cast<clang::FullExpr>(expr)) return value(cleanup->getSubExpr());
        if (const auto *opaque = dyn_cast<clang::OpaqueValueExpr>(expr)) return value(opaque->getSourceExpr());
        if (const auto *selection = dyn_cast<clang::GenericSelectionExpr>(expr)) {
            return selection->isResultDependent() ? Targets{} : value(selection->getResultExpr());
        }
        if (const auto *block = dyn_cast<clang::StmtExpr>(expr)) {
            const auto *body = block->getSubStmt();
            const auto *last = body->body_empty() ? nullptr : dyn_cast<Expr>(body->body_back());
            return last ? value(last) : Targets{};
        }
        if (const auto *atomic = dyn_cast<clang::AtomicExpr>(expr)) return type->isPointerType() ? behind(value(atomic->getPtr())) : Targets{};
        if (const auto *call = dyn_cast<CallExpr>(expr)) {
            Targets out = result(call);
            return expr->isGLValue() && !type->isPointerType() ? behind(out) : out;
        }
        return {};
    }

    static Targets shifted(const Targets &from) {
        Targets out;
        for (Target one : from) {
            one.fixed = false;
            out.insert(one);
        }
        return out;
    }

    // --- calls ---------------------------------------------------------------

    // The expression for one parameter of the callee.
    static const Expr *argument(const CallExpr *call, const FunctionDecl *fd, int param) {
        const bool onOperator = isa<clang::CXXOperatorCallExpr>(call) && llvm::isa_and_nonnull<clang::CXXMethodDecl>(fd);
        if (param == kThis) {
            if (const auto *member = dyn_cast<clang::CXXMemberCallExpr>(call)) return member->getImplicitObjectArgument();
            return onOperator && call->getNumArgs() > 0 ? call->getArg(0) : nullptr;
        }
        const unsigned at = static_cast<unsigned>(param) + (onOperator ? 1U : 0U);
        return at < call->getNumArgs() ? call->getArg(at) : nullptr;
    }

    // What an argument lets the callee reach.
    Targets reached(const Expr *arg) {
        if (!arg) return {};
        return arg->isGLValue() ? place(arg) : value(arg);
    }

    static bool returnsItsArgument(const std::string &name) {
        static const std::set<std::string> names = {
            "memcpy", "memmove", "memset", "strcpy", "strncpy", "strcat", "strncat", "stpcpy", "stpncpy", "strchr", "strrchr", "strstr",
            "strpbrk", "memchr", "memrchr", "mempcpy", "inet_ntop", "strerror_r", "asctime_r", "ctime_r", "gmtime_r", "localtime_r",
            "getcwd", "fgets", "realpath", "strsep", "gcvt", "ctermid", "tmpnam", "wcscpy", "wcsncpy", "wcscat", "wcsncat", "wmemcpy",
            "wmemset", "wmemmove", "wcschr", "wcsrchr", "wcsstr", "fgetws", "if_indextoname", "ether_ntoa_r", "strncasecmp"};
        llvm::StringRef plain(name);
        plain.consume_front("__builtin_");
        plain.consume_front("__");
        plain.consume_back("_chk");
        return names.count(plain.str()) > 0;
    }

    bool isSystem(const FunctionDecl *fd) const {
        const auto &sm = ctx_.ast.getSourceManager();
        return fd && (fd->getBuiltinID() != 0 || fd->getLocation().isInvalid() || sm.isInSystemHeader(sm.getExpansionLoc(fd->getLocation())));
    }

    Targets result(const CallExpr *call) {
        const FunctionDecl *fd = call->getDirectCallee();
        Targets out;
        if (const Unit *unit = unitOf(fd)) {
            const bool named = isNamed(call);
            for (const Target &one : unit->result) {
                if (one.param == kNoParam) {
                    Target next = one;
                    next.chosen = one.chosen && named; // entry(0U) is one for everybody
                    for (const Expr *arg : call->arguments()) { // entry(at): the place is chosen by static state
                        if (!one.chosen || named || !arg->getType()->isIntegerType()) continue;
                        const Statics state = readsOf(arg);
                        next.index.insert(state.begin(), state.end());
                        if (state.empty() || !comesRound(arg)) continue;
                        next.round = true;
                        next.span = std::min(next.span, spanOf(arg));
                    }
                    out.insert(next);
                    continue;
                }
                const Targets from = reached(argument(call, fd, one.param));
                merge(out, one.deep ? behind(from) : from);
            }
            return out;
        }
        if (!isSystem(fd)) return out;
        const QualType type = call->getCallReturnType(ctx_.ast);
        if (!type->isPointerType() && !type->isReferenceType() && !type->isRecordType()) return out;
        const auto *method = dyn_cast<clang::CXXMethodDecl>(fd);
        if (method && !method->isStatic()) { // s.c_str(), v.data(), v[0]
            if (method->getOverloadedOperator() == clang::OO_Equal || type->isPointerType() || type->isReferenceType()) {
                return shifted(reached(argument(call, fd, kThis)));
            }
            return out;
        }
        if (fd->getIdentifier() && returnsItsArgument(fd->getName().str())) {
            for (const Expr *arg : call->arguments()) {
                if (arg->getType()->isPointerType() && !arg->getType()->getPointeeType().isConstQualified()) merge(out, value(arg));
            }
        }
        return out;
    }

    // --- what an expression rests on -----------------------------------------

    Statics readsOf(const Stmt *stmt) {
        Statics out;
        collectReads(stmt, out);
        return out;
    }

    void collectReads(const Stmt *stmt, Statics &out) {
        if (!stmt || isa<clang::UnaryExprOrTypeTraitExpr>(stmt) || isa<clang::LambdaExpr>(stmt)) return;
        const VarDecl *var = nullptr;
        if (const auto *ref = dyn_cast<clang::DeclRefExpr>(stmt)) var = dyn_cast<VarDecl>(ref->getDecl());
        if (const auto *member = dyn_cast<clang::MemberExpr>(stmt)) var = dyn_cast<VarDecl>(member->getMemberDecl());
        if (var) {
            if (isStatic(var)) {
                if (!isConstObject(var->getType())) out.insert(canonical(var));
            } else if (unit_) {
                const auto it = unit_->derived.find(canonical(var));
                if (it != unit_->derived.end()) out.insert(it->second.begin(), it->second.end());
                for (const Target &one : held(var)) { // p->used, with p into a static table
                    if (one.var && isStatic(one.var) && !isConstObject(one.var->getType())) out.insert(one.var);
                }
            }
        }
        if (const auto *call = dyn_cast<CallExpr>(stmt)) {
            if (const Unit *unit = unitOf(call->getDirectCallee())) out.insert(unit->reads.begin(), unit->reads.end());
        }
        for (const Stmt *child : stmt->children()) collectReads(child, out);
    }

    bool fromCaller(const Stmt *stmt) const {
        if (!stmt || isa<clang::UnaryExprOrTypeTraitExpr>(stmt) || isa<clang::LambdaExpr>(stmt)) return false;
        if (isa<clang::CXXThisExpr>(stmt)) return true;
        if (const auto *ref = dyn_cast<clang::DeclRefExpr>(stmt)) {
            const auto *var = dyn_cast<VarDecl>(ref->getDecl());
            return var && !isStatic(var) && (paramOf(var) != kNoParam || unit_->tainted.count(canonical(var)) > 0);
        }
        for (const Stmt *child : stmt->children()) {
            if (fromCaller(child)) return true;
        }
        return false;
    }

    // --- the walk over a body --------------------------------------------------

    void walk(const Stmt *stmt) {
        if (!stmt || isa<clang::LambdaExpr>(stmt) || isa<clang::UnaryExprOrTypeTraitExpr>(stmt)) return;
        for (const Stmt *child : stmt->children()) walk(child);
        if (const auto *decl = dyn_cast<clang::DeclStmt>(stmt)) {
            for (const clang::Decl *one : decl->decls()) {
                if (const auto *var = dyn_cast<VarDecl>(one)) declare(var);
            }
        } else if (const auto *op = dyn_cast<clang::BinaryOperator>(stmt)) {
            if (op->isAssignmentOp()) assign(op->getLHS(), op->getRHS(), op, op->isCompoundAssignmentOp());
        } else if (const auto *op = dyn_cast<clang::UnaryOperator>(stmt)) {
            if (op->isIncrementDecrementOp()) assign(op->getSubExpr(), nullptr, op, true);
        } else if (const auto *call = dyn_cast<CallExpr>(stmt)) {
            invoke(call);
        } else if (const auto *back = dyn_cast<clang::ReturnStmt>(stmt)) {
            const Expr *what = back->getRetValue();
            if (!what || !unit_) return;
            const QualType type = unit_->fd->getReturnType();
            const Targets out = type->isReferenceType() ? place(what) : value(what);
            if (!out.empty()) unit_->handouts.push_back({out, back, back->getBeginLoc(), type, kNoParam});
            for (const VarDecl *one : readsOf(what)) note(unit_->reads, one);
            if (!unit_->comesRound && comesRound(what)) unit_->comesRound = changed_ = true;
        }
        if (const auto *expr = dyn_cast<Expr>(stmt); expr && (isa<clang::DeclRefExpr>(expr) || isa<CallExpr>(expr)) && unit_) {
            for (const VarDecl *one : readsOf(expr)) note(unit_->reads, one);
        }
    }

    void declare(const VarDecl *var) {
        if (!var->getInit() || var->isInvalidDecl() || var->getType()->isDependentType()) return;
        keep(env_[canonical(var)], var->getType()->isReferenceType() ? place(var->getInit()) : value(var->getInit()));
        if (!isStatic(var)) derive(var, var->getInit());
    }

    void derive(const VarDecl *var, const Expr *from) {
        for (const VarDecl *one : readsOf(from)) note(unit_->derived[canonical(var)], one);
        if (fromCaller(from)) note(unit_->tainted, canonical(var));
    }

    void initializers(const clang::CXXConstructorDecl *ctor) {
        for (const auto *init : ctor->inits()) {
            if (!init->isAnyMemberInitializer() || !init->getInit()) continue;
            const Expr *what = init->getInit();
            const Targets out = init->getAnyMember()->getType()->isReferenceType() ? place(what) : value(what);
            if (!out.empty()) unit_->handouts.push_back({out, what, init->getSourceLocation(), init->getAnyMember()->getType(), kThis});
        }
    }

    // x = x + e, x += e and ++x keep what was there and go on from it. A mask,
    // a remainder and a constant do not.
    bool goesOn(const Expr *left, const Expr *right, const Stmt *at) {
        if (const auto *op = dyn_cast<clang::UnaryOperator>(at)) return op->isIncrementOp();
        if (const auto *op = dyn_cast<clang::CompoundAssignOperator>(at)) return op->getOpcode() == clang::BO_AddAssign;
        const Targets to = place(left);
        if (to.size() != 1 || !to.begin()->var) return false;
        return isSum(right, to.begin()->var, 0);
    }

    bool isSum(const Expr *expr, const VarDecl *var, int depth) {
        expr = expr->IgnoreParenCasts();
        if (const Expr *inner = depth < 4 ? rounded(expr) : nullptr) return isSum(inner, var, depth + 1);
        const auto *op = dyn_cast<clang::BinaryOperator>(expr);
        if (op && op->getOpcode() == clang::BO_Add) {
            const Statics left = readsOf(op->getLHS()), right = readsOf(op->getRHS());
            return left.count(var) > 0 || right.count(var) > 0;
        }
        const auto *ref = dyn_cast<clang::DeclRefExpr>(expr);
        const auto *local = ref ? dyn_cast<VarDecl>(ref->getDecl()) : nullptr;
        return depth < 4 && local && !isStatic(local) && local->getInit() && isSum(local->getInit(), var, depth + 1);
    }

    void changesState(const Targets &to, const Stmt *at, StateChange::Kind kind, bool caller, std::optional<std::int64_t> value = {}) {
        for (const Target &one : to) {
            if (one.param != kNoParam ? one.deep : !one.var || !isStatic(one.var)) continue;
            unit_->changes.insert({one, at, kind, value});
            if (caller && one.param == kNoParam && !unit_->storesInput) unit_->storesInput = changed_ = true;
        }
    }

    static std::optional<std::int64_t> number(const clang::APValue &value) {
        if (value.isInt() && (value.getInt().isSigned() ? value.getInt().getSignificantBits() <= 64 : value.getInt().getActiveBits() < 64)) return value.getInt().getExtValue();
        if (value.isLValue() && value.isNullPointer()) return 0;
        return {};
    }

    void assign(const Expr *left, const Expr *right, const Stmt *at, bool compound) {
        const Targets to = place(left);
        if (right && !compound) {
            const Targets what = value(right);
            if (!what.empty()) store(to, what, at, left->getType());
            const Expr *base = left->IgnoreParenImpCasts();
            while (true) {
                if (const auto *member = dyn_cast<clang::MemberExpr>(base); member && !member->isArrow()) base = member->getBase()->IgnoreParenImpCasts();
                else if (const auto *sub = dyn_cast<clang::ArraySubscriptExpr>(base)) base = sub->getBase()->IgnoreParenImpCasts();
                else break;
            }
            const auto *ref = dyn_cast<clang::DeclRefExpr>(base);
            const auto *var = ref ? dyn_cast<VarDecl>(ref->getDecl()) : nullptr;
            if (var && !isStatic(var)) derive(var, right);
        } else if (right) {
            const auto *ref = dyn_cast<clang::DeclRefExpr>(left->IgnoreParenImpCasts());
            const auto *var = ref ? dyn_cast<VarDecl>(ref->getDecl()) : nullptr;
            if (var && !isStatic(var)) derive(var, right);
        }
        const bool caller = right && fromCaller(right);
        const bool on = goesOn(left, right, at);
        Expr::EvalResult result;
        const bool constant = right && !compound && !right->isValueDependent() && right->EvaluateAsRValue(result, ctx_.ast);
        changesState(to, at, on ? StateChange::FORWARD : constant ? StateChange::CLEAR : StateChange::SET, caller,
                     constant ? number(result.Val) : std::nullopt);
        if (!isLock(left->getType())) wrote(to, at, (compound || on) && !caller);
    }

    void wrote(const Targets &to, const Stmt *at, bool counts = false, const std::string &perhaps = "") {
        Targets out;
        for (const Target &one : to) {
            if (one.param != kNoParam ? !one.deep : one.literal || isStatic(one.var)) out.insert(one);
        }
        if (!out.empty()) unit_->writes.push_back({out, at, counts, perhaps});
    }

    void store(const Targets &to, const Targets &what, const Stmt *at, QualType type) {
        for (const Target &one : to) {
            if (one.var) keep(env_[one.var], what);
            if (one.param == kNoParam) continue;
            const auto *expr = dyn_cast<Expr>(at);
            unit_->handouts.push_back({what, at, expr ? expr->getExprLoc() : at->getBeginLoc(), type, one.param});
        }
    }

    // Whether a type lets somebody who gets it write to what it points to.
    static bool writable(QualType type, int depth = 0) {
        if (type->isPointerType() || type->isReferenceType()) {
            const QualType to = type->getPointeeType();
            return !to.isConstQualified() && !to->isFunctionType();
        }
        const auto *record = type->getAsRecordDecl();
        if (!record || !record->getDefinition()) return false;
        if (depth > 8) return true; // too deep to say that nothing in it can be written
        for (const auto *field : record->getDefinition()->fields()) {
            if (writable(field->getType(), depth + 1)) return true;
        }
        return false;
    }

    static bool hasConstTwin(const clang::CXXMethodDecl *method) {
        for (const auto *one : method->getParent()->lookup(method->getDeclName())) {
            const auto *other = dyn_cast<clang::CXXMethodDecl>(one);
            if (other && other != method && other->isConst()) return true;
        }
        return false;
    }

    void invoke(const CallExpr *call) {
        const FunctionDecl *fd = call->getDirectCallee();
        if (Unit *unit = unitOf(fd)) {
            unit_->callees.insert(unit);
            const bool open = isOpen(*unit);
            for (const auto &[param, what] : unit->given) {
                const Targets to = reached(argument(call, fd, param));
                Targets own, lent; // memory of the callee, and what this call brings
                for (const Target &one : what) {
                    if (one.param == kNoParam) own.insert(one);
                    else merge(lent, one.deep ? behind(reached(argument(call, fd, one.param))) : reached(argument(call, fd, one.param)));
                }
                for (const Target &one : to) {
                    if (one.var) {
                        keep(env_[one.var], own);
                        keep(env_[one.var], lent);
                    }
                    if (one.param == kNoParam) continue;
                    // A function that others can call has the finding itself.
                    if (!open && !own.empty()) unit_->handouts.push_back({own, call, call->getExprLoc(), handedType(unit, param), one.param});
                    if (!lent.empty()) unit_->handouts.push_back({lent, call, call->getExprLoc(), handedType(unit, param), one.param});
                }
            }
            for (const auto &[param, how] : unit->fills) {
                const Targets to = reached(argument(call, fd, param));
                for (const Spoil &one : how) wrote(to, call, one.counts, one.perhaps);
            }
            for (const Spoil &one : unit->spoils) unit_->writes.push_back({{one.what}, call, one.counts, one.perhaps});
            for (const VarDecl *one : Statics(unit->reads)) note(unit_->reads, one);
            for (const StateChange &one : std::set<StateChange>(unit->changes)) { // a copy: it may call itself
                if (one.place.param == kNoParam) {
                    unit_->changes.insert({one.place, call, one.kind, one.value});
                    continue;
                }
                Targets to;
                for (Target in : reached(argument(call, fd, one.place.param))) {
                    for (const auto *field : one.place.path) {
                        if (in.path.size() < kPathCap) in.path.push_back(field);
                    }
                    to.insert(in);
                }
                changesState(to, call, one.kind, false, one.value);
            }
            return;
        }
        const bool system = isSystem(fd);
        const auto *method = dyn_cast_or_null<clang::CXXMethodDecl>(fd);
        const std::string name = fd && fd->getIdentifier() ? fd->getName().str() : "";
        if (system && call->getNumArgs() >= 2 && (llvm::StringRef(name).contains("memcpy") || llvm::StringRef(name).contains("memmove"))) {
            const Targets what = behind(value(call->getArg(1)));
            if (!what.empty()) store(value(call->getArg(0)), what, call, call->getArg(0)->getType());
        }
        bool caller = false;
        for (const Expr *arg : call->arguments()) caller = caller || fromCaller(arg);
        if (method && !method->isStatic()) {
            const Targets on = reached(argument(call, fd, kThis));
            if (method->getOverloadedOperator() == clang::OO_Equal && call->getNumArgs() == 2) {
                const Expr *right = call->getArg(1);
                const Targets what = plainRecord(call->getArg(0)->getType()) ? (right->isGLValue() ? behind(place(right)) : value(right)) : Targets{};
                if (!what.empty()) store(on, what, call, call->getArg(0)->getType());
                wrote(on, call);
                changesState(on, call, StateChange::SET, caller);
            } else if (!method->isConst() && !isLock(ctx_.ast.getRecordType(method->getParent()))) {
                changesState(on, call, StateChange::CALL, caller);
                if (system && !hasConstTwin(method)) wrote(on, call);
            }
        }
        const auto *type = call->getCallee()->getType()->getPointeeOrArrayElementType()->getAs<clang::FunctionProtoType>();
        const unsigned shift = isa<clang::CXXOperatorCallExpr>(call) && method ? 1U : 0U;
        for (unsigned i = shift; i < call->getNumArgs(); ++i) {
            const Expr *arg = call->getArg(i);
            const QualType as = type && i - shift < type->getNumParams() ? type->getParamType(i - shift) : arg->getType();
            if (!writable(as)) continue;
            const Targets to = reached(arg);
            changesState(to, call, StateChange::CALL, caller);
            const QualType pointee = arg->IgnoreParenCasts()->getType()->isPointerType() ? arg->IgnoreParenCasts()->getType()->getPointeeType()
                                                                                        : arg->IgnoreParenCasts()->getType();
            if (isLock(pointee) || isLock(as->isPointerType() ? as->getPointeeType() : as)) continue;
            if (system || !fd) {
                if (system || caller || pointsToScalar(as)) wrote(to, call);
                continue;
            }
            // Its own file says what a function of another file does with it. Where
            // no file of the slice does, it is taken to fill bytes, and a whole
            // object that it gets something to fill with ('?').
            wrote(to, call, false, (caller || pointsToScalar(as) ? "?" : "") + fillKey(fd, i - shift));
        }
    }

    // isLock: a lock or an atomic number of the system, of the harness or of
    // another slice. A type of the slice itself is none, whatever its name is:
    // block_t.
    bool isLock(QualType type) const {
        if (type.isNull() || type.getCanonicalType()->isAtomicType()) return !type.isNull();
        while (const auto *named = type->getAs<clang::TypedefType>()) {
            if (isLockName(named->getDecl())) return true;
            type = named->desugar();
        }
        return type->getAsTagDecl() && isLockName(type->getAsTagDecl());
    }

    bool isLockName(const clang::NamedDecl *decl) const {
        static const std::set<std::string> words = {"mutex", "spinlock", "rwlock", "atomic", "mtx", "once", "sem", "semaphore", "cond", "cnd", "condition", "barrier", "latch"};
        if (!decl->getIdentifier() || ctx_.locInSlice(decl->getLocation())) return false;
        std::string word;
        for (const char c : decl->getName().str() + "_") {
            if (std::isalnum(static_cast<unsigned char>(c)) != 0) {
                word += static_cast<char>(std::tolower(static_cast<unsigned char>(c)));
            } else {
                if (words.count(word) > 0) return true;
                word.clear();
            }
        }
        return false;
    }

    static bool pointsToScalar(QualType type) {
        if (const auto *record = type->getAsRecordDecl()) {
            for (const auto *field : record->fields()) {
                if (field->getType()->isPointerType() && pointsToScalar(field->getType())) return true;
            }
            return false;
        }
        return type->isPointerType() && type->getPointeeType()->isScalarType() && !type->getPointeeType()->isPointerType();
    }

    static QualType handedType(const Unit *unit, int param) {
        if (param == kThis || static_cast<unsigned>(param) >= unit->fd->getNumParams()) return unit->fd->getReturnType();
        const QualType type = unit->fd->getParamDecl(static_cast<unsigned>(param))->getType();
        return type->isPointerType() || type->isReferenceType() ? type->getPointeeType() : type;
    }

    // --- guards ----------------------------------------------------------------

    Graph *graphOf(Unit &unit) {
        if (unit.drawn) return unit.graph.get();
        unit.drawn = true;
        auto out = std::make_unique<Graph>();
        clang::CFG::BuildOptions options;
        options.AddImplicitDtors = false;
        out->cfg = clang::CFG::buildCFG(unit.fd, const_cast<Stmt *>(unit.body), &ctx_.ast, options);
        if (!out->cfg) return nullptr;
        out->parents = std::make_unique<clang::ParentMap>(const_cast<Stmt *>(unit.body));
        out->blocks.reset(clang::CFGStmtMap::Build(out->cfg.get(), out->parents.get()));
        if (!out->blocks) return nullptr;
        out->control = std::make_unique<clang::ControlDependencyCalculator>(out->cfg.get());
        out->reach = std::make_unique<clang::CFGReverseBlockReachabilityAnalysis>(*out->cfg);
        for (const clang::CFGBlock *block : *out->cfg) {
            unsigned at = 0;
            for (const clang::CFGElement &element : *block) {
                if (const auto one = element.getAs<clang::CFGStmt>()) out->order[one->getStmt()] = ++at;
            }
        }
        out->ways = std::make_unique<Ways>(ctx_.ast, *out->cfg, *out->parents);
        unit.graph = std::move(out);
        return unit.graph.get();
    }

    static clang::CFGBlock *blockOf(const Graph &graph, const Stmt *stmt) {
        return const_cast<clang::CFGBlock *>(graph.blocks->getBlock(const_cast<Stmt *>(stmt)));
    }

    static unsigned orderOf(const Graph &graph, const Stmt *stmt) {
        while (stmt) {
            const auto it = graph.order.find(stmt);
            if (it != graph.order.end()) return it->second;
            stmt = graph.parents->getParent(stmt);
        }
        return ~0U;
    }

    static std::set<clang::CFGBlock *> deciders(const Graph &graph, clang::CFGBlock *block) {
        std::set<clang::CFGBlock *> out;
        std::vector<clang::CFGBlock *> todo = {block};
        while (!todo.empty()) {
            clang::CFGBlock *one = todo.back();
            todo.pop_back();
            for (clang::CFGBlock *by : graph.control->getControlDependencies(one)) {
                if (out.insert(by).second) todo.push_back(by);
            }
        }
        return out;
    }

    static bool isPartOf(const Graph &graph, const Stmt *part, const Stmt *whole) {
        while (part && part != whole) part = graph.parents->getParent(part);
        return part != nullptr;
    }

    static bool follows(Graph &graph, const Stmt *first, const Stmt *then) {
        const clang::CFGBlock *a = blockOf(graph, first), *b = blockOf(graph, then);
        if (!a || !b) return false;
        if (a == b) return orderOf(graph, first) < orderOf(graph, then);
        return graph.reach->isReachable(a, b);
    }

    // Whether the function gives the state back itself: a lock and its unlock,
    // or a flag that is set and cleared again.
    static bool givenBack(const Unit &unit, Graph &graph, const VarDecl *state) {
        for (const StateChange &then : unit.changes) {
            if (then.place.var != state || (then.kind != StateChange::CLEAR && then.kind != StateChange::CALL)) continue;
            if (comesLater(unit, graph, then)) return true;
        }
        return false;
    }

    // Whether a change comes after another one of the same object.
    static bool comesLater(const Unit &unit, Graph &graph, const StateChange &then) {
        for (const StateChange &first : unit.changes) {
            if (first.at != then.at && first.place.sameObject(then.place) && meet(first.place, then.place) && follows(graph, first.at, then.at)) return true;
        }
        return false;
    }

    static bool meet(const Target &a, const Target &b) { return a.overlaps(b); }

    // --- conditions on one place -------------------------------------------------

    // Test is a condition that compares one place with a number.
    struct Test {
        Target place;
        clang::BinaryOperatorKind op;
        std::int64_t with;
        bool isUnsigned;
        const Expr *read = nullptr; // where the function reads the place

        bool passes(std::int64_t value) const {
            if (op == clang::BO_EQ) return value == with;
            if (op == clang::BO_NE) return value != with;
            if (isUnsigned) return compare(static_cast<std::uint64_t>(value), static_cast<std::uint64_t>(with));
            return compare(value, with);
        }

        template <typename T> bool compare(T a, T b) const {
            switch (op) {
            case clang::BO_LT: return a < b;
            case clang::BO_LE: return a <= b;
            case clang::BO_GT: return a > b;
            case clang::BO_GE: return a >= b;
            default: return false;
            }
        }
    };

    static const Expr *plain(const Expr *expr) {
        for (const Expr *last = nullptr; last != expr;) {
            last = expr;
            expr = expr->IgnoreParenCasts();
            if (const auto *full = dyn_cast<clang::FullExpr>(expr)) expr = full->getSubExpr();
        }
        return expr;
    }

    // The one place that an expression reads: static memory, or what a parameter
    // points to.
    std::optional<Target> readPlace(const Expr *expr, int depth = 0) {
        if (!expr || depth > 4) return {};
        expr = plain(expr);
        if (const VarDecl *var = localOf(expr); var && paramOf(var) == kNoParam) return readPlace(onlySource(var), depth + 1);
        if (isa<CallExpr>(expr)) return {};
        const Targets at = place(expr);
        if (at.empty()) return {};
        const Target &one = *at.begin();
        if (one.param != kNoParam ? one.deep : !one.var || !isStatic(one.var)) return {};
        for (const Target &other : at) {
            if (!other.sameObject(one) || other.path != one.path || other.deep) return {};
        }
        return one;
    }

    std::optional<Test> testOf(const Expr *cond) {
        cond = plain(cond);
        if (const auto *op = dyn_cast<clang::UnaryOperator>(cond); op && op->getOpcode() == clang::UO_LNot) {
            auto out = testOf(op->getSubExpr());
            if (out) out->op = clang::BinaryOperator::negateComparisonOp(out->op);
            return out;
        }
        const auto *op = dyn_cast<clang::BinaryOperator>(cond);
        if (!op || !op->isComparisonOp()) {
            const auto at = readPlace(cond);
            return at ? std::optional<Test>({*at, clang::BO_NE, 0, false, readAt(cond)}) : std::nullopt;
        }
        for (const bool left : {true, false}) {
            const Expr *read = left ? op->getLHS() : op->getRHS(), *with = left ? op->getRHS() : op->getLHS();
            Expr::EvalResult result;
            if (with->isValueDependent() || !with->EvaluateAsRValue(result, ctx_.ast)) continue;
            const auto value = number(result.Val);
            const auto at = value ? readPlace(read) : std::nullopt;
            if (!at || op->getOpcode() == clang::BO_Cmp) return {};
            return Test{*at, left ? op->getOpcode() : clang::BinaryOperator::reverseComparisonOp(op->getOpcode()), *value,
                        read->getType()->isUnsignedIntegerOrEnumerationType(), readAt(read)};
        }
        return {};
    }

    // readAt is where the value of an expression comes from: was = taken; reads
    // it there, and not where 'was' is compared.
    const Expr *readAt(const Expr *expr) {
        for (int depth = 0; expr && depth < 5; ++depth) {
            expr = plain(expr);
            const VarDecl *var = localOf(expr);
            const Expr *from = var && paramOf(var) == kNoParam ? onlySource(var) : nullptr;
            if (!from) break;
            expr = from;
        }
        return expr;
    }

    // sideOf is 1 when a block is reached only where the condition of 'by' holds,
    // 0 only where it does not, and -1 when the condition does not say.
    static int sideOf(const clang::CFGBlock *by, const clang::CFGBlock *at) {
        if (by->succ_size() != 2 || llvm::isa_and_nonnull<clang::SwitchStmt>(by->getTerminatorStmt())) return -1;
        const bool yes = leadsTo(by->succ_begin()->getReachableBlock(), at, by), no = leadsTo((by->succ_begin() + 1)->getReachableBlock(), at, by);
        return yes == no ? -1 : yes ? 1 : 0;
    }

    static bool leadsTo(const clang::CFGBlock *from, const clang::CFGBlock *to, const clang::CFGBlock *without) {
        std::set<const clang::CFGBlock *> met = {without, nullptr};
        std::vector<const clang::CFGBlock *> todo = {from};
        while (!todo.empty()) {
            const clang::CFGBlock *one = todo.back();
            todo.pop_back();
            if (!met.insert(one).second) continue;
            if (one == to) return true;
            for (const auto &next : one->succs()) todo.push_back(next.getReachableBlock());
        }
        return false;
    }

    // stops says whether a test keeps the next call from the write: the function
    // changes the place so that the test turns out the other way, and does not
    // turn it back before it hands the memory out.
    static bool stops(const Unit &unit, Graph &graph, const Test &test, bool side, const Stmt *write, const Stmt *out, std::set<const Stmt *> &marks) {
        for (const StateChange &one : unit.changes) {
            if (!meet(one.place, test.place)) continue;
            const bool together = one.at == write || follows(graph, write, one.at) || follows(graph, one.at, write);
            // busy[0] = 1U marks nothing for a test of busy[i], nor the other way round.
            if (one.place.fixed != test.place.fixed && one.kind != StateChange::CALL) continue;
            const Ways::Same same = graph.ways->sameEntry(one.at, test.read);
            if (same == Ways::NO) continue;
            bool marked = false;
            switch (one.kind) {
            case StateChange::SET: marked = true; break;
            case StateChange::FORWARD: marked = test.op == (side ? clang::BO_EQ : clang::BO_NE); break; // it passes the number once
            case StateChange::CALL:
                if (comesLater(unit, graph, one)) return false;
                marked = true;
                break;
            case StateChange::CLEAR:
                if (!one.value ? comesLater(unit, graph, one)
                               : test.passes(*one.value) == side && (comesLater(unit, graph, one) || one.at == out || follows(graph, one.at, out))) {
                    return false;
                }
                marked = !one.value || test.passes(*one.value) != side;
                break;
            }
            if (marked && together && same == Ways::YES) marks.insert(one.at);
        }
        return !marks.empty();
    }

    // Whether another function sets the state back because it got new input, as
    // one that marks a cache as old does. A value with which the test still keeps
    // the write away does not: slot->used = 1U.
    bool outdated(const Unit &unit, const VarDecl *state, const Test *test = nullptr, bool side = true) const {
        for (const auto &other : units_) {
            if (other.get() == &unit || !other->storesInput) continue;
            for (const StateChange &one : other->changes) {
                if (one.place.var != state || one.kind != StateChange::CLEAR) continue;
                if (!test || !one.value || !meet(one.place, test->place) || test->passes(*one.value) == side) return true;
            }
        }
        return false;
    }

    static bool goesForwardOnly(const Unit &unit, const VarDecl *state) {
        bool any = false;
        for (const StateChange &one : unit.changes) {
            if (one.place.var != state) continue;
            if (one.kind != StateChange::FORWARD) return false;
            any = true;
        }
        return any;
    }

    // How far one change moves a number, or nothing when it is not known.
    std::optional<std::int64_t> step(const Stmt *change) const {
        if (isa<clang::UnaryOperator>(change)) return 1;
        const auto *op = dyn_cast<clang::BinaryOperator>(change);
        if (!op) return {};
        const Expr *by = op->getRHS();
        if (!op->isCompoundAssignmentOp()) {
            const auto *sum = dyn_cast<clang::BinaryOperator>(by->IgnoreParenCasts());
            if (!sum || sum->getOpcode() != clang::BO_Add || isConstant(sum->getLHS()) == isConstant(sum->getRHS())) return {};
            by = isConstant(sum->getLHS()) ? sum->getLHS() : sum->getRHS();
        }
        Expr::EvalResult result;
        if (by->isValueDependent() || !by->EvaluateAsRValue(result, ctx_.ast)) return {};
        return number(result.Val);
    }

    std::optional<std::int64_t> known(const Expr *expr) const {
        Expr::EvalResult result;
        if (!expr || expr->isValueDependent() || !expr->EvaluateAsRValue(result, ctx_.ast)) return {};
        return number(result.Val);
    }

    // The amount that a change adds to a number; null for ++.
    static const Expr *amountOf(const Stmt *change, const VarDecl *state) {
        const auto *op = dyn_cast<clang::BinaryOperator>(change);
        if (!op || op->isCompoundAssignmentOp()) return op ? op->getRHS() : nullptr;
        const auto *sum = dyn_cast<clang::BinaryOperator>(op->getRHS()->IgnoreParenCasts());
        if (!sum || sum->getOpcode() != clang::BO_Add) return op;
        const auto *left = dyn_cast<clang::DeclRefExpr>(sum->getLHS()->IgnoreParenCasts());
        const auto *var = left ? dyn_cast<VarDecl>(left->getDecl()) : nullptr;
        return var && canonical(var) == state ? sum->getRHS() : sum->getLHS();
    }

    // Every condition of a function with two ways out.
    static std::vector<const clang::CFGBlock *> conditions(const Graph &graph) {
        std::vector<const clang::CFGBlock *> out;
        for (const clang::CFGBlock *one : *graph.cfg) {
            if (one->succ_size() == 2 && !llvm::isa_and_nonnull<clang::SwitchStmt>(one->getTerminatorStmt()) && lastCondition(*one)) out.push_back(one);
        }
        return out;
    }

    static std::int64_t most(QualType type, const clang::ASTContext &ast) {
        const auto bits = ast.getTypeSize(type) - (type->isSignedIntegerOrEnumerationType() ? 1U : 0U);
        return bits < 63U ? (std::int64_t{1} << bits) - 1 : INT64_MAX;
    }

    // within says whether an amount is known to be no smaller than zero, or no
    // larger than a limit, on every way to a change: by its type, or because a
    // condition says so.
    bool within(const Graph &graph, const Expr *amount, const Stmt *change, bool upper, std::int64_t limit) {
        amount = graph.ways->wide(amount);
        const QualType type = amount->getType();
        if (upper ? most(type, ctx_.ast) <= limit : type->isUnsignedIntegerOrEnumerationType()) return true;
        const Ways::Names names = graph.ways->localsOf(amount);
        std::vector<Ways::Edge> guards;
        for (const clang::CFGBlock *by : conditions(graph)) {
            const auto *op = dyn_cast<clang::BinaryOperator>(plain(lastCondition(*by)));
            if (!op || !op->isComparisonOp() || op->getOpcode() == clang::BO_Cmp) continue;
            for (const bool left : {true, false}) {
                const auto with = known(left ? op->getRHS() : op->getLHS());
                if (!with || *with < -1 || !sameValue(graph.ways->wide(left ? op->getLHS() : op->getRHS()), amount)) continue;
                const auto way = left ? op->getOpcode() : clang::BinaryOperator::reverseComparisonOp(op->getOpcode());
                for (const int side : {1, 0}) {
                    const auto kind = side == 1 ? way : clang::BinaryOperator::negateComparisonOp(way);
                    const bool under = kind == clang::BO_LT || kind == clang::BO_LE || kind == clang::BO_EQ;
                    const bool natural = op->getLHS()->getType()->isUnsignedIntegerOrEnumerationType();
                    const bool fits = upper     ? under && *with - (kind == clang::BO_LT ? 1 : 0) <= limit
                                      : natural ? under && *with <= INT32_MAX
                                                : (kind == clang::BO_GT) || ((kind == clang::BO_GE || kind == clang::BO_EQ) && *with >= 0);
                    if (fits) guards.push_back({by, side, names});
                }
            }
        }
        return !guards.empty() && !graph.ways->open(nullptr, change, names, guards, Ways::EVERY, deciders(graph, blockOf(graph, change)));
    }

    bool sameValue(const Expr *a, const Expr *b) const {
        if (a->HasSideEffects(ctx_.ast) || b->HasSideEffects(ctx_.ast)) return false;
        llvm::FoldingSetNodeID one, other;
        a->Profile(one, ctx_.ast, true);
        b->Profile(other, ctx_.ast, true);
        return one == other;
    }

    // roomFor is LEN where LEN - at >= n, or at + n <= LEN, holds and at moves by
    // that n, so that it never gets past LEN. at < n says nothing about it: the
    // caller can ask for more than the number can count. Neither does a sum that
    // wraps, or an n below zero.
    std::optional<std::int64_t> roomFor(const Graph &graph, const Ways::Edge &edge, const clang::BinaryOperator *op, const VarDecl *state, const Stmt *change) {
        const std::int64_t end = most(state->getType(), ctx_.ast);
        const Expr *by = amountOf(change, state);
        const Ways &ways = *graph.ways;
        const auto kind = edge.side == 1 ? op->getOpcode() : clang::BinaryOperator::negateComparisonOp(op->getOpcode());
        const bool natural = op->getLHS()->getType()->isUnsignedIntegerOrEnumerationType();
        for (const bool left : {true, false}) {
            const Expr *side = left ? op->getLHS() : op->getRHS(), *with = left ? op->getRHS() : op->getLHS(), *asked = nullptr;
            const auto *room = dyn_cast<clang::BinaryOperator>(side->IgnoreParenCasts());
            const auto isState = [&](const Expr *e) { return isa<clang::DeclRefExpr>(ways.wide(e)) && readsOf(e).count(state) > 0; };
            const auto way = left ? kind : clang::BinaryOperator::reverseComparisonOp(kind);
            std::optional<std::int64_t> length;
            bool sum = false;
            if (room && room->getOpcode() == clang::BO_Sub && (way == clang::BO_GE || way == clang::BO_GT) && isState(room->getRHS())) {
                length = known(room->getLHS());
                asked = with;
            } else if (room && room->getOpcode() == clang::BO_Add && (way == clang::BO_LE || way == clang::BO_LT)) {
                const bool first = isState(room->getLHS());
                if (!first && !isState(room->getRHS())) continue;
                length = known(with);
                asked = first ? room->getRHS() : room->getLHS();
                sum = true;
            }
            if (!asked || !length || *length < 0 || *length > end || ways.wide(side, sum ? -1 : *length) != room) continue;
            const auto need = known(asked);
            if (need) {
                const auto moves = by ? known(by) : std::optional<std::int64_t>(1);
                if (moves && *moves >= 0 && *moves <= *need) return length;
                continue;
            }
            if (!by || !sameValue(ways.wide(by, *length), ways.wide(asked))) continue;
            if ((sum || !natural) && !within(graph, asked, change, false, 0)) continue;
            if (sum && natural && !within(graph, asked, change, true, most(room->getType(), ctx_.ast) - end)) continue;
            const Ways::Names names = graph.ways->localsOf(asked);
            const auto before = deciders(graph, blockOf(graph, change));
            if (!graph.ways->open(nullptr, change, names, {{edge.by, edge.side, names}}, Ways::EVERY, before)) return length;
        }
        return {};
    }

    // endOf is the number of steps that a condition leaves to a number which only
    // goes forward: every change is behind it, once each time, and all of them
    // together still fit. Without a value the number can start again at zero.
    std::optional<std::int64_t> endOf(const Unit &unit, const Graph &graph, const Ways::Edge &edge, const VarDecl *state) {
        const Expr *cond = lastCondition(*edge.by);
        const auto *op = dyn_cast<clang::BinaryOperator>(plain(cond));
        if (!op || !op->isComparisonOp() || op->getOpcode() == clang::BO_Cmp || comesRound(cond, 0, false) || !state->getType()->isIntegerType()) return {};
        const auto test = testOf(cond);
        const std::int64_t end = most(state->getType(), ctx_.ast);
        std::int64_t out = 0;
        std::optional<std::int64_t> all = 0; // the steps of all changes together
        bool several = false;
        for (const StateChange &one : unit.changes) {
            const auto moves = one.place.var == state ? step(one.at) : std::optional<std::int64_t>(0);
            all = all && moves && *moves >= 0 && *moves <= end - *all ? std::optional<std::int64_t>(*all + *moves) : std::nullopt;
        }
        for (const StateChange &one : unit.changes) {
            if (one.place.var != state) continue;
            clang::CFGBlock *where = blockOf(graph, one.at);
            if (!where || graph.ways->open(nullptr, one.at, {}, {edge}, Ways::ANY, deciders(graph, where))) return {};
            for (const StateChange &other : unit.changes) { // at += n; at += n; or a loop
                if (other.place.var != state) continue;
                clang::CFGBlock *then = blockOf(graph, other.at);
                if (then && !graph.ways->open(one.at, other.at, {}, {edge}, Ways::ANY, deciders(graph, then))) continue;
                if (!then || other.at == one.at || !test || !all) return {};
                several = true;
            }
            std::optional<std::int64_t> count;
            if (!test) { // the room that is left against what the caller asks for
                count = roomFor(graph, edge, op, state, one.at);
            } else if (const auto moves = several ? all : step(one.at); moves && *moves >= 1 && *moves <= end && test->place.var == state) {
                const auto kind = edge.side == 1 ? test->op : clang::BinaryOperator::negateComparisonOp(test->op);
                if ((kind == clang::BO_NE && *moves == 1) || kind == clang::BO_LT) count = test->with;
                if (kind == clang::BO_LE && test->with < INT64_MAX) count = test->with + 1;
                if (count && (*count < 0 || (kind == clang::BO_NE ? *count > end : *count - 1 > end - *moves))) count.reset();
            }
            if (!count) return {};
            out = std::max(out, *count);
        }
        return out;
    }

    // --- memory that the caller names --------------------------------------------

    // equalSide is 1 when a condition holds for two equal things, 0 when it
    // holds for two that differ, and -1 when it compares nothing. first and
    // second are the two.
    int equalSide(const Expr *cond, const Expr *&first, const Expr *&second) const {
        cond = plain(cond);
        if (const auto *op = dyn_cast<clang::UnaryOperator>(cond); op && op->getOpcode() == clang::UO_LNot) {
            const int inner = equalSide(op->getSubExpr(), first, second);
            return inner < 0 ? inner : 1 - inner;
        }
        const auto *op = dyn_cast<clang::BinaryOperator>(cond);
        const bool equality = op && op->isEqualityOp();
        const auto *call = dyn_cast<CallExpr>(equality ? plain(op->getLHS()) : cond);
        if (call && call->getNumArgs() >= 2 && call->getDirectCallee() && call->getDirectCallee()->getIdentifier()) {
            std::int64_t with = 0;
            if (equality) {
                Expr::EvalResult result;
                if (op->getRHS()->isValueDependent() || !op->getRHS()->EvaluateAsRValue(result, ctx_.ast)) return -1;
                const auto value = number(result.Val);
                if (!value) return -1;
                with = *value;
            }
            first = call->getArg(0);
            second = call->getArg(1);
            static const std::set<std::string> zero = {"strcmp", "strncmp", "memcmp", "strcasecmp", "strncasecmp", "wcscmp", "wcsncmp", "wmemcmp"};
            llvm::StringRef name = call->getDirectCallee()->getName();
            name.consume_front("__builtin_");
            // A function of the user's own is believed by its name: name_cmp()
            // gives 0 for two equal things, name_is() does not.
            const bool system = isSystem(call->getDirectCallee());
            const bool ordered = system || name.contains_insensitive("cmp") || name.contains_insensitive("compare") || name.contains_insensitive("diff");
            if ((system && zero.count(name.str()) == 0) || (ordered && equality && with != 0)) return -1;
            const bool holds = !equality ? true : (op->getOpcode() == clang::BO_EQ) == (with != 0); // the call gives something else than 0
            return holds != ordered ? 1 : 0;
        }
        if (!equality) return -1;
        first = op->getLHS();
        second = op->getRHS();
        return op->getOpcode() == clang::BO_EQ ? 1 : 0;
    }

    // What names the entry that a condition tests: nothing for a single object.
    Ways::Names namesIn(const Graph &graph, const Target &tested, const Expr *cond) const {
        const bool one = tested.fixed && !(tested.var && tested.var->getType()->isArrayType());
        return one ? Ways::Names{} : graph.ways->entryRead(cond);
    }

    // keyOf is the way out of a condition on which a key of the entry is the one
    // that the caller gives: slot->owner == owner. The key stands in the entry
    // itself, or in a table beside it at the same index.
    std::optional<Ways::Edge> keyOf(const Graph &graph, const clang::CFGBlock *by, const Target &what) {
        const Expr *first = nullptr, *second = nullptr;
        const int equal = equalSide(lastCondition(*by), first, second);
        if (equal < 0) return {};
        for (const bool left : {true, false}) {
            const Expr *key = left ? first : second, *with = left ? second : first;
            if (!namedByCaller(with)) continue;
            Targets keys = place(plain(key));
            if (key->getType()->isPointerType()) merge(keys, value(key));
            for (const Target &one : keys) {
                const bool own = one.sameObject(what);
                if (own ? one.path.empty() : !one.var || !isStatic(one.var) || one.fixed) continue;
                const Ways::Names names = namesIn(graph, one, key);
                if (one.fixed) return Ways::Edge{by, equal, names};
                const bool together = std::any_of(one.index.begin(), one.index.end(), [&](const VarDecl *var) { return what.index.count(var) > 0; });
                if (!names.empty() || own || together) return Ways::Edge{by, equal, names};
            }
        }
        return {};
    }

    // onlyBehind says whether a function names an object nowhere but behind the
    // guards and in the conditions on the way there. An object that has its key
    // tested before a write, and that everybody gets, is not.
    static bool onlyBehind(const Unit &unit, const Graph &graph, const std::vector<Ways::Edge> &guards, const std::set<clang::CFGBlock *> &before, const VarDecl *var) {
        std::vector<const Stmt *> all, tested;
        uses(unit.body, var, all);
        for (clang::CFGBlock *one : before) uses(lastCondition(*one), var, tested);
        return !all.empty() && std::all_of(all.begin(), all.end(), [&](const Stmt *one) {
            if (std::find(tested.begin(), tested.end(), one) != tested.end()) return true;
            clang::CFGBlock *where = blockOf(graph, one);
            return where && !graph.ways->open(nullptr, one, graph.ways->entryWritten(one), guards, Ways::ANY, deciders(graph, where));
        });
    }

    // onlyFor says whether a statement is reached only for one number that the
    // caller gives: a case of a switch, or a branch behind which == 2U.
    bool onlyFor(const Graph &graph, const Stmt *stmt) {
        const clang::CFGBlock *at = blockOf(graph, stmt);
        if (!at) return false;
        for (clang::CFGBlock *by : deciders(graph, const_cast<clang::CFGBlock *>(at))) {
            if (const auto *choice = dyn_cast_or_null<clang::SwitchStmt>(by->getTerminatorStmt())) {
                if (!namedByCaller(choice->getCond(), 1)) continue;
                bool others = false;
                for (const auto &next : by->succs()) {
                    const clang::CFGBlock *to = next.getReachableBlock();
                    if (to && !llvm::isa_and_nonnull<clang::CaseStmt>(to->getLabel()) && leadsTo(to, at, by)) others = true;
                }
                if (!others) return true;
                continue;
            }
            const Expr *cond = lastCondition(*by), *first = nullptr, *second = nullptr;
            const int equal = cond && !isa<CallExpr>(plain(cond)) ? equalSide(cond, first, second) : -1;
            if (equal < 0 || sideOf(by, at) != equal) continue;
            if ((namedByCaller(first, 1) && isConstant(second)) || (namedByCaller(second, 1) && isConstant(first))) return true;
        }
        return false;
    }

    // Every place of the body that names an object.
    static void uses(const Stmt *stmt, const VarDecl *var, std::vector<const Stmt *> &out) {
        if (!stmt) return;
        const auto *ref = dyn_cast<clang::DeclRefExpr>(stmt);
        const auto *named = ref ? dyn_cast<VarDecl>(ref->getDecl()) : nullptr;
        if (named && canonical(named) == var) out.push_back(stmt);
        for (const Stmt *child : stmt->children()) uses(child, var, out);
    }

    // chosenByNumber finds the objects of a function that gives each number its
    // own: case 0U: return &uart0; case 1U: return &uart1. One object alone is
    // no choice.
    std::set<const VarDecl *> chosenByNumber(Unit &unit) {
        std::set<const VarDecl *> all, out;
        for (const Handout &handout : unit.handouts) {
            for (const Target &what : handout.what) {
                if (what.var && what.path.empty() && (what.var->getType()->isRecordType() || what.var->getType()->isArrayType())) all.insert(what.var);
            }
        }
        Graph *graph = all.size() < 2 ? nullptr : graphOf(unit);
        if (!graph) return out;
        unit_ = &unit;
        for (const VarDecl *var : all) {
            std::vector<const Stmt *> at;
            uses(unit.body, var, at);
            if (!at.empty() && std::all_of(at.begin(), at.end(), [&](const Stmt *one) { return onlyFor(*graph, one); })) out.insert(var);
        }
        return out.size() < 2 ? std::set<const VarDecl *>{} : out;
    }

    // asksForNull: p = find(owner); if (p != NULL). What the helper hands out is
    // judged by 'owned', and that there is something says nothing more.
    bool asksForNull(const Expr *cond, const Target &what) {
        cond = plain(cond);
        if (const auto *op = dyn_cast<clang::UnaryOperator>(cond); op && op->getOpcode() == clang::UO_LNot) return asksForNull(op->getSubExpr(), what);
        if (const auto *op = dyn_cast<clang::BinaryOperator>(cond); op && op->isEqualityOp()) {
            return asksForNull(known(op->getRHS()) == std::optional<std::int64_t>(0) ? op->getLHS() : op->getRHS(), what);
        }
        if (!cond->getType()->isPointerType() || (!isa<CallExpr>(cond) && !localOf(cond))) return false;
        const Targets to = value(cond);
        return std::any_of(to.begin(), to.end(), [&](const Target &one) { return one.sameObject(what); });
    }

    // comparesPlace: a condition that compares static state with something that is
    // no constant: i < count, slot->round != round. It is a mark only when the
    // function makes the two equal: slot->round = round. Then marks holds these
    // assignments, and side is the way out where they differ. A helper of the
    // slice can set it too: mark(&slot->round). What a function that is not known
    // does there the condition does not say.
    bool comparesPlace(const Unit &unit, const Graph &graph, const Expr *cond, std::set<const Stmt *> &marks, int &side, Target &tested) {
        cond = plain(cond);
        const auto *op = dyn_cast<clang::BinaryOperator>(cond);
        if (!op || !op->isComparisonOp()) return false;
        bool met = false, called = false;
        for (const bool left : {true, false}) {
            const Expr *with = left ? op->getRHS() : op->getLHS();
            const Expr *own = left ? op->getLHS() : op->getRHS();
            const auto place = readPlace(own);
            if (!place) continue;
            met = true;
            for (const StateChange &one : unit.changes) {
                if (!op->isEqualityOp() || !meet(one.place, *place)) continue;
                called = called || one.kind == StateChange::CALL;
                if (one.place.fixed != place->fixed || graph.ways->sameEntry(one.at, readAt(own)) != Ways::YES) continue;
                const auto *set = dyn_cast<clang::BinaryOperator>(one.at);
                const bool same = set && set->getOpcode() == clang::BO_Assign && sameValue(graph.ways->wide(set->getRHS()), graph.ways->wide(with));
                if (!same && !(isa<CallExpr>(one.at) && one.kind == StateChange::SET)) continue; // a helper gave it a value
                marks.insert(one.at);
                tested = *place;
                side = op->getOpcode() == clang::BO_NE ? 1 : 0;
            }
        }
        return met && !(called && marks.empty());
    }

    // placesIn collects where an expression reads static state, also through the
    // locals that it uses.
    void placesIn(const Stmt *stmt, std::vector<const Expr *> &out, int depth = 0) {
        if (!stmt || depth > 32 || isa<clang::UnaryExprOrTypeTraitExpr>(stmt) || isa<clang::LambdaExpr>(stmt)) return;
        const auto *expr = dyn_cast<Expr>(stmt);
        if (expr && expr->isGLValue() && !isa<clang::ParenExpr, clang::CastExpr, CallExpr>(expr)) {
            const Targets at = place(expr);
            if (std::any_of(at.begin(), at.end(), [](const Target &one) { return one.var && isStatic(one.var); })) {
                out.push_back(expr);
                return;
            }
            const VarDecl *var = localOf(expr);
            const auto it = var ? unit_->sources.find(canonical(var)) : unit_->sources.end();
            if (it != unit_->sources.end()) {
                for (const Expr *from : it->second) placesIn(from, out, depth + 8);
            }
        }
        for (const Stmt *child : stmt->children()) placesIn(child, out, depth + 1);
    }

    // marksFor are the changes of a state that can answer a condition which the
    // check cannot read. When it sees which entry the condition reads, it is only
    // the changes of that one.
    std::set<const Stmt *> marksFor(const Unit &unit, Graph &graph, const VarDecl *state, const Expr *cond) {
        std::vector<const Expr *> places;
        placesIn(cond, places);
        std::set<const Stmt *> out;
        for (const StateChange &one : unit.changes) {
            if (one.place.var != state) continue;
            bool seen = false, same = false;
            for (const Expr *read : places) {
                for (const Target &at : place(read)) {
                    if (at.var != state) continue;
                    seen = true;
                    same = same || (meet(one.place, at) && graph.ways->sameEntry(one.at, read) == Ways::YES);
                }
            }
            if (same || !seen) out.insert(one.at);
        }
        return out;
    }

    // guarded says whether one write is right because of state that the function
    // keeps for the memory it hands out: no path leads there past all of the
    // conditions on that state. Without 'named' a key that the caller gives is
    // not enough.
    bool guarded(Unit &unit, const Stmt *write, const Target &what, const Stmt *handout, bool named = true) {
        Graph *drawn = unit.changes.empty() && !named ? nullptr : graphOf(unit);
        if (!drawn) return false;
        Graph &graph = *drawn;
        Ways &ways = *graph.ways;
        unit_ = &unit;
        clang::CFGBlock *at = blockOf(graph, write);
        clang::CFGBlock *out = blockOf(graph, handout);
        if (!at || !out) return false;
        const auto before = deciders(graph, at), around = deciders(graph, out);
        const auto all = conditions(graph);
        const Ways::Names handed = ways.entryHanded(handout);
        std::vector<Ways::Edge> kept, late, keys; // late: marks that hold where the memory is handed out
        for (const VarDecl *state : what.index) {
            if (!goesForwardOnly(unit, state)) continue;
            std::set<const Stmt *> steps;
            for (const StateChange &one : unit.changes) {
                if (one.place.var == state) steps.insert(one.at);
            }
            if (ways.unmarked(nullptr, {steps, {}, nullptr}, write, handout, handed, around)) continue; // it stands still on some path
            if (!what.round) return true;
            for (const clang::CFGBlock *by : all) { // it comes round, unless the function stops at the end
                if (readsOf(lastCondition(*by)).count(state) == 0) continue;
                for (const int side : {1, 0}) {
                    const auto count = endOf(unit, graph, {by, side, {}}, state);
                    if (count && *count <= what.span) kept.push_back({by, side, {}});
                }
            }
        }
        Ways::Names names = ways.entryWritten(write);
        if (write == handout) names.insert(handed.begin(), handed.end());
        // Whether the memory is handed out nowhere but behind a condition.
        const auto inside = [&](const Ways::Edge &edge) {
            return around.count(const_cast<clang::CFGBlock *>(edge.by)) > 0 || !ways.open(nullptr, handout, handed, {edge}, Ways::ANY, around);
        };
        // mark keeps the way out of a condition on which nobody has the memory yet.
        const auto mark = [&](const Test &test, bool side, const Ways::Edge &edge) {
            // The memory is no mark for itself: buf[0] == 0U.
            if (test.place.sameObject(what) && test.place.path.empty() && !whole(what)->isAnyPointerType()) return;
            Ways::Marks marks, last;
            for (const StateChange &one : unit.changes) {
                if (one.kind == StateChange::SET && !isPartOf(graph, one.at, test.read)) marks.given.insert(one.at);
            }
            marks.read = last.read = test.read;
            last.given = marks.given;
            const bool now = stops(unit, graph, test, side, write, handout, marks.all) && !ways.unmarked(&edge, marks, write, handout, handed, around);
            const bool then = stops(unit, graph, test, side, handout, handout, last.all) && !ways.unmarked(&edge, last, handout, handout, handed, around);
            if ((!now && !then) || (test.place.var && outdated(unit, test.place.var, &test, side) && !inside(edge))) return;
            if (now) kept.push_back(edge);
            if (then) late.push_back(edge);
        };
        for (const clang::CFGBlock *by : *graph.cfg) { // switch (slot->used) { case 0U:
            const auto *choice = dyn_cast_or_null<clang::SwitchStmt>(by->getTerminatorStmt());
            const auto place = choice ? readPlace(choice->getCond()) : std::nullopt;
            int side = Ways::kCase;
            for (const auto &next : by->succs()) {
                const clang::CFGBlock *to = next.getReachableBlock();
                const auto *label = to ? dyn_cast_or_null<clang::CaseStmt>(to->getLabel()) : nullptr;
                const auto with = label && !label->getRHS() ? known(label->getLHS()) : std::nullopt;
                if (place && with) mark({*place, clang::BO_EQ, *with, false, readAt(choice->getCond())}, true, {by, side, namesIn(graph, *place, choice->getCond())});
                ++side;
            }
        }
        std::vector<Ways::Edge> asked; // conditions that do not say which way out is the right one
        std::set<std::pair<const clang::CFGBlock *, int>> shut_; // the ways out of them behind which no mark is set
        for (const clang::CFGBlock *by : all) {
            const Expr *cond = lastCondition(*by);
            if (const auto key = named ? keyOf(graph, by, what) : std::nullopt) keys.push_back(*key);
            if (const auto test = testOf(cond)) {
                for (const int side : {1, 0}) mark(*test, side == 1, {by, side, namesIn(graph, test->place, cond)});
                continue;
            }
            if (fromCaller(cond) || asksForNull(cond, what)) continue;
            std::set<const Stmt *> marks;
            Target tested;
            int differ = 0;
            if (comparesPlace(unit, graph, cond, marks, differ, tested)) {
                const Ways::Edge edge = {by, differ, namesIn(graph, tested, cond)};
                if (!marks.empty() && !ways.unmarked(&edge, {marks, {}, nullptr}, write, handout, handed, around)) kept.push_back(edge);
                continue;
            }
            for (const VarDecl *state : readsOf(cond)) {
                if (state == what.var && what.path.empty() && !state->getType()->isAnyPointerType() && !holdsMark(state)) continue;
                bool changes = false;
                for (const StateChange &one : unit.changes) changes = changes || one.place.var == state;
                if (!changes || goesForwardOnly(unit, state) || givenBack(unit, graph, state)) continue;
                const Ways::Edge edge = {by, 1, names.empty() ? Ways::Names{} : ways.entryRead(cond)};
                if (outdated(unit, state) && !inside(edge) && !inside({by, 0, edge.names})) continue;
                const auto marks = marksFor(unit, graph, state, cond);
                bool any = false;
                for (const int side : {1, 0}) {
                    const Ways::Edge way = {by, side, edge.names};
                    const bool keeps = asked.size() < 4U && !marks.empty() && !ways.unmarked(&way, {marks, {}, nullptr}, write, handout, handed, around);
                    if (!keeps) shut_.insert({by, side});
                    any = any || keeps;
                }
                if (any) asked.push_back(edge);
                break;
            }
        }
        const auto shut = [&](const Stmt *to, const Ways::Names &of, const std::vector<Ways::Edge> &guards, const std::set<clang::CFGBlock *> &by) {
            return !guards.empty() && !ways.open(nullptr, to, of, guards, Ways::ANY, by);
        };
        // Of a condition that calls a function, one way out can be the right one,
        // not both: if (taken(&mark) || force).
        // More than four of them are too many to try, and only the first ones count.
        const size_t open = std::min<size_t>(asked.size(), 4U);
        for (size_t choice = 0; choice < (size_t{1} << open); ++choice) {
            std::vector<Ways::Edge> guards = kept;
            for (size_t i = 0; i < open; ++i) {
                guards.push_back(asked[i]);
                guards.back().side = static_cast<int>((choice >> i) & 1U);
                if (shut_.count({guards.back().by, guards.back().side}) > 0) guards.pop_back();
            }
            if (shut(write, names, guards, before)) return true;
            if (keys.empty()) continue;
            guards.insert(guards.end(), keys.begin(), keys.end());
            if (!shut(write, names, guards, before)) continue;
            if (write == handout) return true;
            guards.insert(guards.end(), late.begin(), late.end());
            if (shut(handout, handed, guards, around)) return true;
            if (what.var && !what.var->getType()->isArrayType() && onlyBehind(unit, graph, guards, before, canonical(what.var))) return true;
        }
        return false;
    }

    // The type of the object that a target is in.
    QualType whole(const Target &one) const {
        if (one.literal) return one.literal->getType();
        if (one.var) return one.var->getType();
        if (one.param == kThis || static_cast<unsigned>(one.param) >= unit_->fd->getNumParams()) return ctx_.ast.VoidTy;
        const QualType type = unit_->fd->getParamDecl(static_cast<unsigned>(one.param))->getType();
        return type->isPointerType() || type->isReferenceType() ? type->getPointeeType() : type;
    }

    // A structure, or a table of them, can carry its own mark (slot->used).
    static bool holdsMark(const VarDecl *var) {
        QualType type = var->getType();
        while (const auto *array = type->getAsArrayTypeUnsafe()) type = array->getElementType();
        return type->isRecordType();
    }

    // --- findings ----------------------------------------------------------------

    static QualType elementOf(QualType type) {
        while (const auto *array = type->getAsArrayTypeUnsafe()) type = array->getElementType();
        return type;
    }

    static QualType typeOf(const Target &one) {
        if (!one.path.empty()) return one.path.back()->getType();
        return one.var ? one.var->getType() : one.literal->getType();
    }

    static bool changeable(const Target &one) {
        if (one.param != kNoParam || (!one.var && !one.literal)) return false;
        if (one.var && !isStatic(one.var)) return false;
        if (one.literal && !one.literal->isFileScope()) return false;
        const QualType whole = one.var ? one.var->getType() : one.literal->getType();
        if (isConstObject(whole) || (one.var && one.var->isConstexpr())) return false;
        if (one.var && whole.isVolatileQualified() && one.var->hasExternalStorage()) return false; // a device
        return !isConstObject(typeOf(one));
    }

    // One buffer of bytes or numbers, for everybody to write to: the same place in
    // every call, or one that static state picks.
    static bool openBuffer(const Target &one, QualType as) {
        const QualType type = typeOf(one);
        if (!type->isArrayType() || !elementOf(type)->isScalarType() || elementOf(type)->isPointerType()) return false;
        if (!one.fixed && one.index.empty()) return false;
        const QualType to = as->isReferenceType() ? as->getPointeeType() : as;
        return writable(as) && (pointsToScalar(to) || to->isVoidPointerType());
    }

    // sumUp keeps what callers of the function need to know.
    void sumUp(Unit &unit) {
        const std::set<const VarDecl *> chosen = chosenByNumber(unit);
        for (const Handout &one : unit.handouts) {
            Targets what;
            for (Target each : one.what) {
                each.chosen = each.chosen || chosen.count(each.var) > 0;
                what.insert(each);
            }
            keep(one.param == kNoParam ? unit.result : unit.given[one.param], what);
        }
        if (!settled_) return;
        for (const Write &write : unit.writes) {
            for (const Target &what : write.what) {
                std::set<Spoil> &to = what.param == kNoParam ? unit.spoils : unit.fills[what.param];
                const Spoil one = {what.param == kNoParam ? what : Target{}, write.counts, write.perhaps};
                if (to.count(one) == 0 && !guarded(unit, write.at, what, write.at)) note(to, one);
            }
        }
    }

    // Whether every place that names a buffer is behind a guard: p = NULL;
    // if (room) { p = &buf[at]; } return p; hands it out only where there is room.
    bool takenGuarded(Unit &unit, const Target &what, const Stmt *handout) {
        std::vector<const Stmt *> at;
        if (what.var) uses(unit.body, canonical(what.var), at);
        return !at.empty() && std::all_of(at.begin(), at.end(), [&](const Stmt *one) { return guarded(unit, one, what, handout); });
    }

    // pointerIn is the pointer that a statement hands out, or writes through:
    // p->val = 1U.
    static const Expr *pointerIn(const Stmt *stmt, bool write) {
        const Expr *expr = nullptr;
        if (const auto *back = dyn_cast<clang::ReturnStmt>(stmt)) return back->getRetValue();
        if (const auto *op = dyn_cast<clang::BinaryOperator>(stmt); op && op->isAssignmentOp()) expr = write ? op->getLHS() : op->getRHS();
        if (const auto *one = dyn_cast<clang::UnaryOperator>(stmt); one && one->isIncrementDecrementOp()) expr = one->getSubExpr();
        while (write && expr) {
            expr = expr->IgnoreParenCasts();
            if (expr->getType()->isPointerType()) return expr;
            const auto *member = dyn_cast<clang::MemberExpr>(expr);
            const auto *row = dyn_cast<clang::ArraySubscriptExpr>(expr);
            const auto *of = dyn_cast<clang::UnaryOperator>(expr);
            expr = member ? member->getBase() : row ? row->getBase() : of && of->getOpcode() == clang::UO_Deref ? of->getSubExpr() : nullptr;
        }
        return expr;
    }

    // takenOnce: p = spare; spare = NULL; return p; gives an object to one caller,
    // until something puts it back. Every path has to clear the pointer.
    bool takenOnce(Unit &unit, const Expr *pointer, const Stmt *at, const Stmt *handout) {
        Graph *graph = pointer && pointer->getType()->isPointerType() ? graphOf(unit) : nullptr;
        if (!graph) return false;
        unit_ = &unit;
        const auto from = readPlace(pointer);
        const auto given = readPlace(pointerIn(handout, false));
        clang::CFGBlock *out = blockOf(*graph, handout);
        if (!from || !out) return false;
        // Clearing a second pointer to the same object keeps nobody from the first.
        if (given && !meet(*given, *from) && (at == handout || !takenOnce(unit, pointerIn(handout, false), handout, handout))) return false;
        Ways::Marks marks;
        for (const StateChange &one : unit.changes) {
            if (!meet(one.place, *from)) continue;
            const bool cleared = one.kind == StateChange::CLEAR && one.value == std::optional<std::int64_t>(0);
            if (!cleared || graph->ways->sameEntry(one.at, readAt(pointer)) != Ways::YES) return false;
            marks.all.insert(one.at);
        }
        return !marks.all.empty() && !graph->ways->unmarked(nullptr, marks, at, handout, {}, deciders(*graph, out));
    }

    // owned says whose an entry is that a function hands out, when every way out
    // agrees: slot = find(owner), slot = take().
    Unit::Owned owned(Unit &unit, const VarDecl *var) {
        const auto [it, fresh] = unit.owned.emplace(var, Unit::NOT); // a function that calls itself owns nothing
        if (!fresh) return it->second;
        Unit *const before = unit_;
        Unit::Owned out = Unit::NOT;
        for (const Handout &handout : unit.handouts) {
            for (const Target &what : handout.what) {
                if (what.var != var) continue;
                unit_ = &unit;
                const Unit::Owned one = handout.param != kNoParam                                             ? Unit::NOT
                                        : guarded(unit, handout.at, what, handout.at, false)                  ? Unit::NEW
                                        : takenOnce(unit, pointerIn(handout.at, false), handout.at, handout.at) ? Unit::NEW
                                        : guarded(unit, handout.at, what, handout.at)                         ? Unit::BY_KEY
                                                                                                              : handedOn(unit, handout, what);
                unit_ = before;
                if (one == Unit::NOT) return Unit::NOT;
                out = out == Unit::BY_KEY ? out : one;
            }
        }
        return unit.owned[var] = out;
    }

    // handedOn is the same for a pointer that comes from such a function.
    Unit::Owned handedOn(Unit &unit, const Handout &handout, const Target &what) {
        const auto *back = dyn_cast<clang::ReturnStmt>(handout.at);
        const auto *op = dyn_cast<clang::BinaryOperator>(handout.at);
        const Expr *expr = back ? back->getRetValue() : op && op->isAssignmentOp() ? op->getRHS() : nullptr;
        unit_ = &unit;
        return expr && what.var ? comesFrom(unit, expr, what.var, 0) : Unit::NOT;
    }

    Unit::Owned comesFrom(Unit &unit, const Expr *expr, const VarDecl *what, int depth) {
        if (!expr || depth > 4) return Unit::NOT;
        expr = plain(expr);
        if (const auto *call = dyn_cast<CallExpr>(expr)) {
            Unit *callee = const_cast<Unit *>(unitOf(call->getDirectCallee()));
            const Unit::Owned out = callee && callee != &unit ? owned(*callee, what) : Unit::NOT;
            unit_ = &unit;
            return out == Unit::BY_KEY && !isNamed(call) ? Unit::NOT : out;
        }
        const VarDecl *var = localOf(expr);
        const auto it = var ? unit.sources.find(var) : unit.sources.end();
        if (it == unit.sources.end()) return Unit::NOT;
        Unit::Owned out = Unit::NOT;
        for (const Expr *one : it->second) {
            const Targets to = one ? value(one) : Targets{}; // NULL and other objects say nothing about this one
            if (one && std::none_of(to.begin(), to.end(), [&](const Target &t) { return t.var == what; })) continue;
            const Unit::Owned from = comesFrom(unit, one, what, depth + 1);
            if (from == Unit::NOT) return from;
            out = out == Unit::BY_KEY ? out : from;
        }
        return out;
    }

    // fromOwner says whether a value is made of what a function gave that hands
    // the object to one caller at a time: p = take(); q = &p[1].
    bool fromOwner(Unit &unit, const Stmt *stmt, const VarDecl *what, std::set<const VarDecl *> &met) {
        if (!stmt) return false;
        if (const auto *call = dyn_cast<CallExpr>(stmt)) {
            Unit *callee = const_cast<Unit *>(unitOf(call->getDirectCallee()));
            const bool gives = callee && callee != &unit && owned(*callee, what) != Unit::NOT;
            unit_ = &unit;
            if (gives) return true;
        }
        const VarDecl *var = isa<clang::DeclRefExpr>(stmt) ? localOf(cast<Expr>(stmt)) : nullptr;
        if (const auto it = var ? unit.sources.find(var) : unit.sources.end(); it != unit.sources.end() && met.insert(var).second) {
            if (std::any_of(it->second.begin(), it->second.end(), [&](const Expr *one) { return fromOwner(unit, one, what, met); })) return true;
        }
        return std::any_of(stmt->child_begin(), stmt->child_end(), [&](const Stmt *child) { return fromOwner(unit, child, what, met); });
    }

    bool fromOwner(Unit &unit, const Stmt *stmt, const VarDecl *what) {
        std::set<const VarDecl *> met;
        return fromOwner(unit, stmt, what, met);
    }

    static bool clears(const Unit &unit, const Stmt *at) {
        return std::any_of(unit.changes.begin(), unit.changes.end(), [&](const StateChange &one) { return one.at == at && one.kind == StateChange::CLEAR; });
    }

    // beside says whether a function writes to an object by its own name, although
    // another function gives it to one caller at a time: buf[0] = 1; return take();
    // Behind p = take(); if (p != NULL) the object is its own, by every name.
    bool beside(Unit &unit, const Handout &handout, const Target &what) {
        // pool[k].used = 0U; return take(); gives another entry back. In a table of
        // records only pool[0].val = a is asked, the same entry in every call.
        const bool table = what.var && what.var->getType()->isArrayType() && !elementOf(what.var->getType())->isScalarType();
        if (!what.var) return false;
        Graph *graph = graphOf(unit);
        if (!graph) return false;
        std::vector<Ways::Edge> guards;
        for (const clang::CFGBlock *by : conditions(*graph)) {
            const Expr *cond = plain(lastCondition(*by)), *first = nullptr, *second = nullptr;
            if (!fromOwner(unit, cond, what.var)) continue;
            int side = 1;
            for (const auto *op = dyn_cast<clang::UnaryOperator>(cond); op && op->getOpcode() == clang::UO_LNot; op = dyn_cast<clang::UnaryOperator>(cond)) {
                cond = plain(op->getSubExpr());
                side = 1 - side;
            }
            if (const int equal = equalSide(cond, first, second); equal >= 0) {
                if (known(first) != std::optional<std::int64_t>(0) && known(second) != std::optional<std::int64_t>(0)) continue;
                side = side == 1 ? 1 - equal : equal;
            }
            guards.push_back({by, side, {}});
        }
        for (const Write &write : unit.writes) {
            if (write.counts || !write.perhaps.empty()) continue;
            const auto *call = dyn_cast<CallExpr>(write.at);
            const Expr *through = call ? nullptr : pointerIn(write.at, true);
            if (call ? fromOwner(unit, call, what.var) : through && fromOwner(unit, through, what.var)) continue;
            for (const Target &one : write.what) {
                if (!one.overlaps(what) || (table && (!one.fixed || clears(unit, write.at))) || guarded(unit, write.at, one, handout.at)) continue;
                clang::CFGBlock *at = blockOf(*graph, write.at);
                if (at && !guards.empty() && !graph->ways->open(nullptr, write.at, {}, guards, Ways::ANY, deciders(*graph, at))) continue;
                return true;
            }
        }
        return false;
    }

    // Whether a call gives something that its own caller chose.
    bool isNamed(const CallExpr *call) {
        const auto *member = dyn_cast<clang::CXXMemberCallExpr>(call);
        return (member && namedByCaller(member->getImplicitObjectArgument())) ||
               std::any_of(call->arg_begin(), call->arg_end(), [this](const Expr *arg) { return namedByCaller(arg); });
    }

    // report keeps the objects for which the function has a finding. One that
    // only its own file calls has a finding where it writes over what it handed
    // out: two results that are in use at once are one there too. The function
    // that hands such memory on has none for it.
    void report(Unit &unit) {
        auto &found = reported_[&unit];
        if (!ctx_.locInSlice(unit.fd->getLocation(), true)) return;
        const bool others = isOpen(unit);
        const std::set<const VarDecl *> chosen = chosenByNumber(unit);
        unit_ = &unit;
        for (const Handout &handout : unit.handouts) {
            for (const Target &what : handout.what) {
                if (!changeable(what) || what.chosen || chosen.count(what.var) > 0) continue;
                if (handedOn(unit, handout, what) != Unit::NOT) {
                    if (!beside(unit, handout, what)) continue;
                    say(unit, handout, what, true, {});
                    found.insert(objectOf(what));
                    continue;
                }
                bool again = false, below = false;
                std::set<std::string> perhaps;
                for (const Write &write : unit.writes) {
                    for (const Target &one : write.what) {
                        if (again || !one.overlaps(what)) continue;
                        if (write.counts && !(typeOf(what)->isScalarType() && one.path == what.path)) continue; // how often it was used
                        if (reportedBelow(write.at, what)) below = true;
                        else if (guarded(unit, write.at, one, handout.at) || takenOnce(unit, pointerIn(write.at, true), write.at, handout.at)) continue;
                        else if (write.perhaps.empty()) again = true;
                        else perhaps.insert(write.perhaps);
                    }
                }
                const bool open = !again && !below && others && openBuffer(what, handout.type) && !guarded(unit, handout.at, what, handout.at) &&
                                  !takenGuarded(unit, what, handout.at) && !takenOnce(unit, pointerIn(handout.at, false), handout.at, handout.at);
                if (!again && !open && perhaps.empty()) {
                    if (below) found.insert(objectOf(what)); // the next one up has none for it either
                    continue;
                }
                say(unit, handout, what, !open, again || open ? std::set<std::string>{} : perhaps);
                found.insert(objectOf(what));
            }
        }
    }

    // Whether the write is one of a function that has the finding itself.
    bool reportedBelow(const Stmt *write, const Target &what) const {
        const auto *call = dyn_cast<CallExpr>(write);
        const auto it = reported_.find(call ? unitOf(call->getDirectCallee()) : nullptr);
        return it != reported_.end() && it->second.count(objectOf(what)) > 0;
    }

    static const void *objectOf(const Target &one) {
        return one.var ? static_cast<const void *>(one.var) : static_cast<const void *>(one.literal);
    }

    void say(const Unit &unit, const Handout &handout, const Target &what, bool again, const std::set<std::string> &perhaps) {
        if (!said_.insert({handout.loc.getRawEncoding(), objectOf(what)}).second) return;
        const std::string who = lambdas_.count(unit.fd->getCanonicalDecl()) ? "This lambda" : "'" + unit.fd->getNameAsString() + "'";
        const std::string name = what.var ? "'" + what.var->getNameAsString() + "'" : "a static object without a name";
        const std::string text = again ? who + " hands out " + name + ", static memory that the next call writes over while the first caller still uses it."
                                       : who + " hands out " + name + ", one static buffer that every caller gets to write to.";
        const size_t before = ctx_.diags.size();
        ctx_.addM25Diag(kRule, handout.loc, text, what.round ? std::string(kStaticHint) + kRoundHint : std::string(kStaticHint));
        if (perhaps.empty() || ctx_.diags.size() == before) return;
        ctx_.crossTU.perhaps_filled.push_back({std::move(ctx_.diags.back()), perhaps});
        ctx_.diags.pop_back();
    }

    static constexpr const char *kStaticHint =
        "Let the caller pass the memory and its size, or return the value itself. A table that never changes is 'static const'. "
        "A pool marks a slot as taken before it hands it out.";
    static constexpr const char *kRoundHint =
        " An index that starts again at zero gives the first place away twice: count in 32 bits, and stop at the end of the memory.";
};

} // namespace

Owner ownerOf(const FunctionDecl *fd, const LintConfig &cfg) {
    const clang::SourceManager &sm = fd->getASTContext().getSourceManager();
    for (const FunctionDecl *one : fd->redecls()) {
        if (one->getLocation().isInvalid() || sm.isInSystemHeader(sm.getExpansionLoc(one->getLocation()))) return Owner::SYSTEM;
    }
    if (fd->hasBody() || !fd->isExternC()) return Owner::SLICE;
    for (const FunctionDecl *one : fd->redecls()) { // a function of a dependency
        if (!isPathInSlice(sm.getFilename(sm.getExpansionLoc(one->getLocation())).str(), cfg)) return Owner::SLICE;
    }
    return Owner::UNKNOWN;
}

bool isFilled(const CrossTUState &state, const std::set<std::string> &arguments) {
    std::set<std::string> met;
    std::vector<std::string> todo(arguments.begin(), arguments.end());
    while (!todo.empty()) {
        const std::string one = todo.back();
        todo.pop_back();
        if (one.empty()) return true;
        if (!met.insert(one).second) continue;
        const bool taken = one[0] == '?';
        const auto it = state.fills.find(taken ? one.substr(1) : one);
        if (it != state.fills.end()) todo.insert(todo.end(), it->second.begin(), it->second.end());
        else if (taken) return true;
    }
    return false;
}

void checkNonreentrant(Misra25Ctx &ctx) {
    if (ctx.cfg.quarantine) return;
    checkNames(ctx);
    Handing(ctx).run();
}

} // namespace tartarus

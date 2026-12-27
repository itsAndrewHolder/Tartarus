#include "ways.h"

#include <algorithm>
#include <climits>
#include <utility>

#include "branch.h"
#include "clang/AST/ExprCXX.h"
#include "clang/AST/StmtCXX.h"
#include "clang/Basic/SourceManager.h"
#include "llvm/Support/Casting.h"

namespace tartarus {

using clang::BinaryOperator;
using clang::CallExpr;
using clang::DeclRefExpr;
using clang::Expr;
using clang::Stmt;
using clang::UnaryOperator;
using clang::VarDecl;
using llvm::dyn_cast;
using llvm::dyn_cast_or_null;
using llvm::isa;

namespace {

constexpr unsigned char kLess = 1, kEqual = 2, kMore = 4, kAll = 7;
constexpr size_t kNames = 60;     // one bit each; the first one is for a guard without a name
constexpr size_t kBounds = 12;
constexpr size_t kStates = 20000; // more than this, and the walk knows less of the locals

const Expr *bare(const Expr *expr) {
    for (const Expr *last = nullptr; last != expr;) {
        last = expr;
        expr = expr->IgnoreParenCasts();
        if (const auto *full = dyn_cast<clang::FullExpr>(expr)) expr = full->getSubExpr();
        if (const auto *made = dyn_cast<clang::MaterializeTemporaryExpr>(expr)) expr = made->getSubExpr();
    }
    return expr;
}

} // namespace

Ways::Ways(const clang::ASTContext &ast, const clang::CFG &cfg, const clang::ParentMap &parents) : ast_(ast), cfg_(cfg), parents_(parents) {
    for (const clang::CFGBlock *block : cfg_) {
        unsigned at = 0;
        for (const clang::CFGElement &element : *block) {
            if (const auto one = element.getAs<clang::CFGStmt>()) spots_.emplace(one->getStmt(), Spot{block, ++at});
        }
    }
    // A declaration of two names is two elements of the graph.
    for (const auto &split : cfg_.synthetic_stmts()) {
        const auto one = spots_.find(split.first);
        if (one == spots_.end()) continue;
        const Spot spot = one->second;
        const auto [it, fresh] = spots_.emplace(split.second, spot);
        if (!fresh && it->second.block == spot.block && spot.at < it->second.at) it->second = spot;
    }
    for (const clang::CFGBlock *block : cfg_) {
        for (const clang::CFGElement &element : *block) {
            if (const auto one = element.getAs<clang::CFGStmt>()) survey(one->getStmt());
        }
    }
}

const VarDecl *Ways::localOf(const Expr *expr) {
    const auto *ref = dyn_cast<DeclRefExpr>(expr);
    const auto *var = ref ? dyn_cast<VarDecl>(ref->getDecl()) : nullptr;
    return var && !var->hasGlobalStorage() ? var->getCanonicalDecl() : nullptr;
}

void Ways::localsIn(const Stmt *stmt, std::set<const VarDecl *> &out) {
    if (!stmt || isa<clang::UnaryExprOrTypeTraitExpr>(stmt)) return;
    if (const auto *expr = dyn_cast<Expr>(stmt)) {
        if (const VarDecl *var = localOf(expr)) out.insert(var);
    }
    for (const Stmt *child : stmt->children()) localsIn(child, out);
}

// Everything that has a name in an expression: variables and members.
void Ways::partsOf(const Stmt *stmt, std::set<const clang::ValueDecl *> &out) {
    if (!stmt) return;
    if (const auto *ref = dyn_cast<DeclRefExpr>(stmt)) out.insert(llvm::cast<clang::ValueDecl>(ref->getDecl()->getCanonicalDecl()));
    if (const auto *member = dyn_cast<clang::MemberExpr>(stmt)) out.insert(member->getMemberDecl());
    for (const Stmt *child : stmt->children()) partsOf(child, out);
}

std::optional<std::int64_t> Ways::number(const Expr *expr) const {
    Expr::EvalResult result;
    if (!expr || expr->isValueDependent() || expr->isTypeDependent() || !expr->EvaluateAsRValue(result, ast_)) return {};
    if (result.Val.isInt()) {
        const llvm::APSInt &is = result.Val.getInt();
        if (is.isSigned() ? is.getSignificantBits() <= 64 : is.getActiveBits() < 64) return is.getExtValue();
    }
    if (result.Val.isLValue() && result.Val.isNullPointer()) return 0;
    return {};
}

const Expr *Ways::wide(const Expr *expr, std::int64_t most) const {
    while (true) {
        expr = expr->IgnoreParens();
        const auto *cast = dyn_cast<clang::CastExpr>(expr);
        if (!cast) return expr;
        const Expr *from = cast->getSubExpr();
        if (cast->getCastKind() == clang::CK_IntegralCast) {
            const auto to = ast_.getTypeSize(cast->getType());
            const auto bits = to - (cast->getType()->isSignedIntegerOrEnumerationType() ? 1U : 0U);
            if (to < ast_.getTypeSize(from->getType()) && (most < 0 || (bits < 63U && most >> bits != 0))) return expr;
        } else if (cast->getCastKind() != clang::CK_LValueToRValue && cast->getCastKind() != clang::CK_NoOp) {
            return expr;
        }
        expr = from;
    }
}

// --- names -----------------------------------------------------------------------

Ways::Name Ways::nameOf(const VarDecl *var) {
    Name out;
    out.AddInteger(1U);
    out.AddPointer(var);
    inside_[out].insert(var);
    plain_[out] = var;
    return out;
}

// name keeps an expression as a name when it has a local in it: i, i - 1U.
void Ways::name(const Expr *expr, Names &out) {
    if (const VarDecl *var = localOf(expr)) {
        out.insert(nameOf(var));
        return;
    }
    std::set<const VarDecl *> locals;
    localsIn(expr, locals);
    if (locals.empty()) return;
    Name one;
    one.AddInteger(2U);
    expr->Profile(one, ast_, true);
    inside_[one].insert(locals.begin(), locals.end());
    out.insert(one);
}

void Ways::index(const Expr *expr, Names &out) { name(wide(expr), out); }

// place collects what names the entry of an object: owned[i].used, p->used.
void Ways::place(const Expr *expr, Names &out) {
    expr = bare(expr);
    if (const VarDecl *var = localOf(expr)) {
        if (var->getType()->isReferenceType()) out.insert(nameOf(var));
    } else if (const auto *member = dyn_cast<clang::MemberExpr>(expr)) {
        member->isArrow() ? value(member->getBase(), out) : place(member->getBase(), out);
    } else if (const auto *row = dyn_cast<clang::ArraySubscriptExpr>(expr)) {
        const Expr *base = bare(row->getBase());
        if (!base->getType()->isArrayType() && !row->getType()->isScalarType() && number(row->getIdx()) != std::optional<std::int64_t>(0)) {
            name(expr, out); // the entry p[1] is not the entry *p
            return;
        }
        value(row->getBase(), out);
        if (base->getType()->isArrayType()) index(row->getIdx(), out);
    } else if (const auto *op = dyn_cast<UnaryOperator>(expr)) {
        if (op->getOpcode() == clang::UO_Deref) value(op->getSubExpr(), out);
    } else if (const auto *set = dyn_cast<BinaryOperator>(expr)) {
        if (set->isAssignmentOp()) place(set->getLHS(), out);
    } else if (const auto *own = dyn_cast<clang::CXXOperatorCallExpr>(expr); own && own->getOperator() == clang::OO_Subscript && own->getNumArgs() == 2) {
        place(own->getArg(0), out);
        index(own->getArg(1), out);
    } else if (isa<CallExpr>(expr)) {
        arguments(expr, out, true);
    }
}

// value collects what names the entry that an address leads to. A pointer that
// is read from an entry leads somewhere else: p->next.
void Ways::value(const Expr *expr, Names &out) {
    expr = bare(expr);
    if (expr->getType()->isArrayType()) {
        place(expr, out);
    } else if (const VarDecl *var = localOf(expr)) {
        if (var->getType()->isReferenceType() && !expr->getType()->isScalarType()) place(expr, out);
        else out.insert(nameOf(var));
    } else if (const auto *op = dyn_cast<UnaryOperator>(expr)) {
        if (op->getOpcode() == clang::UO_AddrOf) place(op->getSubExpr(), out);
    } else if (const auto *sum = dyn_cast<BinaryOperator>(expr)) {
        if (sum->isAssignmentOp()) {
            value(sum->getLHS(), out);
        } else if (sum->isAdditiveOp() && sum->getType()->isPointerType()) {
            const bool left = sum->getLHS()->getType()->isPointerType();
            const Expr *base = bare(left ? sum->getLHS() : sum->getRHS());
            if (!base->getType()->isArrayType() && !sum->getType()->getPointeeType()->isScalarType()) {
                name(expr, out);
                return;
            }
            value(base, out);
            if (base->getType()->isArrayType()) index(left ? sum->getRHS() : sum->getLHS(), out);
        } else if (sum->getType()->isIntegerType()) {
            index(expr, out);
        }
    } else if (const auto *either = dyn_cast<clang::ConditionalOperator>(expr)) {
        value(either->getTrueExpr(), out);
        value(either->getFalseExpr(), out);
    } else if (isa<CallExpr>(expr)) {
        arguments(expr, out, true);
    }
}

void Ways::arguments(const Stmt *stmt, Names &out, bool numbers) {
    const auto *call = llvm::cast<CallExpr>(stmt);
    if (const auto *member = dyn_cast<clang::CXXMemberCallExpr>(call)) {
        const Expr *object = member->getImplicitObjectArgument();
        if (object) object->getType()->isPointerType() ? value(object, out) : place(object, out);
    }
    for (const Expr *one : call->arguments()) {
        const Expr *arg = bare(one);
        if (one->getType()->isPointerType() || arg->getType()->isArrayType()) value(one, out);
        else if (one->isGLValue()) place(one, out);
        else if (numbers && one->getType()->isIntegerType()) index(one, out);
    }
}

Ways::Names Ways::entryRead(const Expr *expr, int depth) {
    Names out;
    if (!expr || depth > 8) return out;
    expr = bare(expr);
    const auto all = [&](const Expr *one) {
        const Names more = entryRead(one, depth + 1);
        out.insert(more.begin(), more.end());
    };
    if (const VarDecl *var = localOf(expr)) {
        if (expr->getType()->isPointerType() || var->getType()->isReferenceType()) return {nameOf(var)};
        const Source *only = nullptr;
        size_t count = 0;
        for (const Source &one : sources_) {
            if (one.var == var) only = &one, ++count;
        }
        if (count == 1 && only->value) all(only->value);
    } else if (const auto *op = dyn_cast<BinaryOperator>(expr)) {
        all(op->getLHS());
        if (!op->isAssignmentOp()) all(op->getRHS());
    } else if (const auto *one = dyn_cast<UnaryOperator>(expr); one && one->getOpcode() != clang::UO_Deref && one->getOpcode() != clang::UO_AddrOf) {
        all(one->getSubExpr());
    } else if (isa<CallExpr>(expr)) {
        arguments(expr, out, false);
    } else if (expr->getType()->isPointerType() && !expr->isGLValue()) {
        value(expr, out);
    } else {
        place(expr, out);
    }
    return out;
}

Ways::Names Ways::entryWritten(const Stmt *stmt) {
    Names out;
    const auto *expr = dyn_cast<Expr>(stmt);
    if (!expr) return entryHanded(stmt);
    if (const auto *op = dyn_cast<BinaryOperator>(expr); op && op->isAssignmentOp()) {
        place(op->getLHS(), out);
    } else if (const auto *one = dyn_cast<UnaryOperator>(expr); one && one->isIncrementDecrementOp()) {
        place(one->getSubExpr(), out);
    } else if (isa<CallExpr>(expr)) {
        arguments(expr, out, true);
    } else { // the name of an object: up to the whole place that it stands in
        for (const Stmt *up = parents_.getParent(expr); up; up = parents_.getParent(up)) {
            const auto *more = dyn_cast<Expr>(up);
            const auto *sum = dyn_cast<BinaryOperator>(up);
            const auto *op = dyn_cast<UnaryOperator>(up);
            const auto *row = dyn_cast<clang::ArraySubscriptExpr>(up);
            const bool part = isa<clang::CastExpr, clang::ParenExpr, clang::MemberExpr>(up) || (row && row->getBase() == expr) ||
                              (sum && sum->isAdditiveOp() && sum->getType()->isPointerType()) ||
                              (op && (op->getOpcode() == clang::UO_AddrOf || op->getOpcode() == clang::UO_Deref));
            if (!more || !part) break;
            expr = more;
        }
        expr->getType()->isPointerType() && !expr->isGLValue() ? value(expr, out) : place(expr, out);
    }
    return out;
}

// entryChanged is what names the entry that a statement or a helper changes. The
// numbers that a helper gets say nothing about it.
Ways::Names Ways::entryChanged(const Stmt *stmt) {
    if (!isa<CallExpr>(stmt)) return entryWritten(stmt);
    Names out;
    arguments(stmt, out, false);
    return out;
}

// alsoNamed adds what the locals among the names were made from: s = &slots[i].
Ways::Names Ways::alsoNamed(Names names) const {
    for (size_t before = 0; before != names.size();) {
        before = names.size();
        for (const Source &from : sources_) {
            const bool met = std::any_of(names.begin(), names.end(), [&](const Name &one) {
                const auto it = plain_.find(one);
                return it != plain_.end() && it->second == from.var;
            });
            if (met) names.insert(from.names.begin(), from.names.end());
        }
    }
    return names;
}

// rowsOf are the numbers in the way to a place: 1 and 2 for grid[1][2].used.
std::optional<std::vector<std::int64_t>> Ways::rowsOf(const Expr *expr) const {
    std::vector<std::int64_t> out;
    while (expr) {
        expr = bare(expr);
        if (const auto *row = dyn_cast<clang::ArraySubscriptExpr>(expr)) {
            const auto at = number(row->getIdx());
            if (!at || !bare(row->getBase())->getType()->isArrayType()) return {};
            out.push_back(*at);
            expr = row->getBase();
        } else if (const auto *member = dyn_cast<clang::MemberExpr>(expr); member && !member->isArrow()) {
            expr = member->getBase();
        } else {
            const auto *ref = dyn_cast<DeclRefExpr>(expr);
            return ref && !ref->getType()->isPointerType() ? std::optional(out) : std::nullopt;
        }
    }
    return {};
}

Ways::Same Ways::sameEntry(const Stmt *change, const Expr *read) {
    if (!change || !read) return YES;
    std::vector<const Expr *> places;
    if (const auto *op = dyn_cast<BinaryOperator>(change); op && op->isAssignmentOp()) places = {op->getLHS()};
    else if (const auto *one = dyn_cast<UnaryOperator>(change); one && one->isIncrementDecrementOp()) places = {one->getSubExpr()};
    else if (const auto *call = dyn_cast<CallExpr>(change)) {
        for (const Expr *arg : call->arguments()) {
            const auto *of = dyn_cast<UnaryOperator>(bare(arg));
            if (of && of->getOpcode() == clang::UO_AddrOf) places.push_back(of->getSubExpr());
        }
    }
    const auto with = rowsOf(read);
    if (with && !places.empty() && std::all_of(places.begin(), places.end(), [&](const Expr *one) {
            const auto rows = rowsOf(one);
            return rows && rows->size() == with->size() && *rows != *with;
        })) {
        return NO;
    }
    const Names own = alsoNamed(entryChanged(change)), other = alsoNamed(entryRead(read));
    if (own.empty() || other.empty()) return YES;
    return std::any_of(own.begin(), own.end(), [&](const Name &one) { return other.count(one) > 0; }) ? YES : UNKNOWN;
}

Ways::Names Ways::entryHanded(const Stmt *stmt) {
    Names out;
    const Expr *expr = nullptr;
    if (const auto *back = dyn_cast<clang::ReturnStmt>(stmt)) {
        expr = back->getRetValue();
    } else if (const auto *op = dyn_cast<BinaryOperator>(stmt); op && op->isAssignmentOp()) {
        expr = op->getRHS();
    } else if (const auto *decl = dyn_cast<clang::DeclStmt>(stmt)) {
        for (const clang::Decl *one : decl->decls()) {
            const auto *var = dyn_cast<VarDecl>(one);
            if (var && var->getInit()) var->getType()->isReferenceType() ? place(var->getInit(), out) : value(var->getInit(), out);
        }
    } else if (isa<CallExpr>(stmt)) {
        arguments(stmt, out, true);
    }
    if (expr) expr->isGLValue() ? place(expr, out) : value(expr, out);
    return out;
}

Ways::Names Ways::localsOf(const Expr *expr) {
    std::set<const VarDecl *> locals;
    localsIn(expr, locals);
    Names out;
    for (const VarDecl *var : locals) out.insert(nameOf(var));
    return out;
}

// --- what the function does to its locals --------------------------------------

void Ways::source(const VarDecl *var, const Expr *from) {
    if (const auto *either = from ? dyn_cast<clang::ConditionalOperator>(bare(from)) : nullptr; either && either->getType()->isPointerType()) {
        source(var, either->getTrueExpr());
        source(var, either->getFalseExpr());
        return;
    }
    Source one = {var, from, {}, {}};
    if (from) {
        if (var->getType()->isReferenceType()) place(from, one.names);
        else if (var->getType()->isPointerType() || var->getType()->isIntegerType()) value(from, one.names);
        localsIn(from, one.locals);
    }
    sources_.push_back(std::move(one));
}

void Ways::survey(const Stmt *stmt) {
    if (!stmt) return;
    if (const auto *lambda = dyn_cast<clang::LambdaExpr>(stmt)) {
        for (const clang::LambdaCapture &one : lambda->captures()) {
            const auto *var = one.capturesVariable() ? dyn_cast<VarDecl>(one.getCapturedVar()) : nullptr;
            if (var && !var->hasGlobalStorage() && one.getCaptureKind() == clang::LCK_ByRef) shown_.insert(var->getCanonicalDecl());
        }
        return;
    }
    if (const auto *op = dyn_cast<UnaryOperator>(stmt); op && op->getOpcode() == clang::UO_AddrOf) {
        const VarDecl *var = localOf(op->getSubExpr()->IgnoreParenImpCasts());
        if (var && !var->getType()->isReferenceType()) shown_.insert(var);
    }
    if (const auto *decl = dyn_cast<clang::DeclStmt>(stmt)) { // t_u32 &other = i;
        for (const clang::Decl *one : decl->decls()) {
            const auto *var = dyn_cast<VarDecl>(one);
            const VarDecl *of = var && var->getInit() && var->getType()->isReferenceType() ? localOf(bare(var->getInit())) : nullptr;
            if (of && !of->getType()->isReferenceType()) shown_.insert(of);
        }
    }
    if (const auto *either = dyn_cast<clang::ConditionalOperator>(stmt); either && either->getType()->isPointerType()) {
        arms_[either->getTrueExpr()->IgnoreParens()] = either;
        arms_[either->getFalseExpr()->IgnoreParens()] = either;
    }
    if (const auto *decl = dyn_cast<clang::DeclStmt>(stmt)) {
        for (const clang::Decl *one : decl->decls()) {
            const auto *var = dyn_cast<VarDecl>(one);
            if (var && !var->hasGlobalStorage() && var->getInit()) source(var->getCanonicalDecl(), var->getInit());
        }
    } else if (const auto *op = dyn_cast<BinaryOperator>(stmt); op && op->isAssignmentOp()) {
        if (const VarDecl *var = localOf(op->getLHS()->IgnoreParenImpCasts())) source(var, op->isCompoundAssignmentOp() ? nullptr : op->getRHS());
    } else if (const auto *one = dyn_cast<UnaryOperator>(stmt); one && one->isIncrementDecrementOp()) {
        if (const VarDecl *var = localOf(one->getSubExpr()->IgnoreParenImpCasts())) source(var, nullptr);
    }
    for (const Stmt *child : stmt->children()) {
        if (child && spots_.count(child) == 0) survey(child);
    }
}

// --- the walk --------------------------------------------------------------------

std::optional<Ways::Spot> Ways::spotOf(const Stmt *stmt) const {
    for (; stmt; stmt = parents_.getParent(stmt)) {
        const auto it = spots_.find(stmt);
        if (it != spots_.end()) return it->second;
    }
    return {};
}

// taken is the side of a ?: that this path went, or the expression itself.
const Expr *Ways::taken(const State &state, const Expr *expr) const {
    const auto *either = expr ? dyn_cast<clang::ConditionalOperator>(bare(expr)) : nullptr;
    if (!either || !state.arm || arms_.at(state.arm) != either) return expr;
    return state.arm == either->getTrueExpr()->IgnoreParens() ? either->getTrueExpr() : either->getFalseExpr();
}

// handsNothing: return (i < 4U) ? &slots[i] : NULL; on the path to NULL.
bool Ways::handsNothing(const State &state, const Stmt *stmt) const {
    const auto *back = dyn_cast<clang::ReturnStmt>(stmt);
    const auto *op = dyn_cast<BinaryOperator>(stmt);
    const Expr *expr = back ? back->getRetValue() : op && op->isAssignmentOp() ? op->getRHS() : nullptr;
    const Expr *one = taken(state, expr);
    return one && one != expr && number(one) == std::optional<std::int64_t>(0);
}

std::optional<Ways::Fact> Ways::factOf(const Expr *cond, bool holds) const {
    cond = bare(cond);
    if (const auto *op = dyn_cast<UnaryOperator>(cond); op && op->getOpcode() == clang::UO_LNot) return factOf(op->getSubExpr(), !holds);
    const auto the = [&](const Expr *expr) {
        expr = wide(expr);
        const auto *set = dyn_cast<BinaryOperator>(expr); // while ((p = next()) != NULL)
        return localOf(set && set->getOpcode() == clang::BO_Assign ? wide(set->getLHS()) : expr);
    };
    const auto *op = dyn_cast<BinaryOperator>(cond);
    if (!op || !op->isComparisonOp() || op->getOpcode() == clang::BO_Cmp) {
        const VarDecl *var = the(cond);
        return var ? std::optional<Fact>({var, holds ? clang::BO_NE : clang::BO_EQ, 0, nullptr}) : std::nullopt;
    }
    for (const bool left : {true, false}) {
        const Expr *with = left ? op->getRHS() : op->getLHS();
        const VarDecl *var = the(left ? op->getLHS() : op->getRHS());
        if (!var || localOf(wide(with)) == var) continue;
        const auto way = left ? op->getOpcode() : BinaryOperator::reverseComparisonOp(op->getOpcode());
        return Fact{var, holds ? way : BinaryOperator::negateComparisonOp(way), number(with), bare(with)};
    }
    return {};
}

unsigned char Ways::anything(const Bound &one) const {
    return one.natural && one.number == std::optional<std::int64_t>(0) ? static_cast<unsigned char>(kEqual | kMore) : kAll;
}

// possible says how a local can stand to a bound when a condition holds.
unsigned char Ways::possible(const Bound &bound, const Fact &fact) {
    const auto when = [](bool less, bool equal, bool more) {
        return static_cast<unsigned char>((less ? kLess : 0) | (equal ? kEqual : 0) | (more ? kMore : 0));
    };
    if (!bound.number || !fact.number) {
        switch (fact.op) {
        case clang::BO_LT: return kLess;
        case clang::BO_LE: return kLess | kEqual;
        case clang::BO_GT: return kMore;
        case clang::BO_GE: return kMore | kEqual;
        case clang::BO_EQ: return kEqual;
        default: return kLess | kMore;
        }
    }
    const std::int64_t at = *bound.number, with = *fact.number;
    switch (fact.op) {
    case clang::BO_LT: return when(true, at < with, at < with - 1);
    case clang::BO_LE: return when(true, at <= with, at < with);
    case clang::BO_GT: return when(at > with + 1, at > with, true);
    case clang::BO_GE: return when(at > with, at >= with, true);
    case clang::BO_EQ: return when(with < at, with == at, with > at);
    default: return at == with ? kLess | kMore : kAll;
    }
}

void Ways::bound(const VarDecl *var, const Fact &fact) {
    if (bounds_.size() >= kBounds || (fact.number && (*fact.number <= INT64_MIN + 2 || *fact.number >= INT64_MAX - 2))) return;
    Bound one = {var, fact.number, {}, var->getType()->isPointerType() || var->getType()->isUnsignedIntegerOrEnumerationType(), {}};
    if (!fact.number) {
        fact.with->Profile(one.with, ast_, true);
        partsOf(fact.with, one.made);
    }
    for (const Bound &other : bounds_) {
        if (other.var == var && other.number == one.number && other.with == one.with) return;
    }
    bounds_.push_back(std::move(one));
}

void Ways::track(const Names &names, const std::vector<Edge> &guards) {
    names_.clear();
    const auto add = [&](const Names &more) {
        for (const Name &one : more) {
            if (names_.size() >= kNames || std::any_of(names_.begin(), names_.end(), [&](const Named &n) { return n.name == one; })) continue;
            const auto it = plain_.find(one);
            names_.push_back({one, it == plain_.end() ? nullptr : it->second, inside_[one]});
        }
    };
    add(names);
    for (const Edge &edge : guards) add(edge.names);
    for (size_t i = 0; i < names_.size(); ++i) {
        const VarDecl *var = names_[i].var;
        for (const Source &from : sources_) {
            if (var && from.var == var) add(from.names);
        }
    }
}

void Ways::trackBounds(const Names &names, const std::set<clang::CFGBlock *> &deciders) {
    bounds_.clear();
    std::set<const VarDecl *> wanted;
    for (const Named &one : names_) wanted.insert(one.locals.begin(), one.locals.end());
    std::vector<Fact> facts;
    for (const clang::CFGBlock *block : cfg_) {
        const Expr *cond = block->succ_size() == 2 ? lastCondition(*block) : nullptr;
        const auto fact = cond ? factOf(cond, true) : std::nullopt;
        if (!fact) continue;
        facts.push_back(*fact);
        if (deciders.count(const_cast<clang::CFGBlock *>(block)) > 0) wanted.insert(fact->var);
    }
    for (const Named &one : names_) { // a null pointer names no entry
        if (one.var && one.var->getType()->isPointerType() && names.count(one.name) > 0) bound(one.var, {one.var, clang::BO_EQ, 0, nullptr});
    }
    for (const Fact &fact : facts) {
        if (wanted.count(fact.var) > 0) bound(fact.var, fact);
    }
    // at = i: what is known of i is known of at.
    for (size_t i = 0; i < bounds_.size(); ++i) {
        for (const Source &from : sources_) {
            const VarDecl *other = from.var == bounds_[i].var && from.value ? localOf(wide(from.value)) : nullptr;
            if (!other || bounds_.size() >= kBounds) continue;
            Bound copy = bounds_[i];
            copy.var = other;
            copy.natural = other->getType()->isPointerType() || other->getType()->isUnsignedIntegerOrEnumerationType();
            const bool met = std::any_of(bounds_.begin(), bounds_.end(), [&](const Bound &b) { return b.var == other && b.number == copy.number && b.with == copy.with; });
            if (!met) bounds_.push_back(std::move(copy));
        }
    }
}

// hold puts a guard in force, for every name of the entry: s = &pool[i].
void Ways::hold(State &state, const Names &names) const {
    if (names.empty()) state.held |= 1U;
    const auto bit = [&](const Name &name) {
        const auto it = std::find_if(names_.begin(), names_.end(), [&](const Named &n) { return n.name == name; });
        return it == names_.end() ? std::uint64_t{0} : std::uint64_t{2} << (it - names_.begin());
    };
    for (const Name &one : names) state.held |= bit(one);
    for (bool more = true; more;) {
        const std::uint64_t before = state.held;
        for (size_t i = 0; i < names_.size(); ++i) {
            if (state.from[i] < 0) continue;
            std::uint64_t other = 0;
            for (const Name &one : sources_[static_cast<size_t>(state.from[i])].names) other |= bit(one);
            const std::uint64_t own = std::uint64_t{2} << i;
            if ((state.held & own) != 0) state.held |= other;
            if ((state.held & other) != 0) state.held |= own;
        }
        more = state.held != before;
    }
}

// change gives a local another value: step 1 or -1 for ++ and --, 2 or -2 for
// a larger number, 0 for a value of its own. Without a value nobody knows it.
void Ways::change(State &state, const clang::ValueDecl *decl, const Expr *from, int step) const {
    int source = -1;
    std::uint64_t given = 0;
    from = taken(state, from);
    if (from) {
        const auto it = std::find_if(sources_.begin(), sources_.end(), [&](const Source &s) { return s.value == from && s.var == decl; });
        if (it != sources_.end()) {
            source = static_cast<int>(it - sources_.begin());
            for (size_t i = 0; i < names_.size(); ++i) {
                if (it->names.count(names_[i].name) > 0) given |= state.held & (std::uint64_t{2} << i);
            }
        }
    }
    const VarDecl *other = from ? localOf(wide(from)) : nullptr;
    const auto value = from ? number(from) : std::nullopt;
    const Expr *address = from ? bare(from) : nullptr;
    const auto *op = dyn_cast_or_null<UnaryOperator>(address);
    const bool lives = address && (address->getType()->isArrayType() || (op && op->getOpcode() == clang::UO_AddrOf)); // not null
    std::vector<unsigned char> known = state.known;
    for (size_t i = 0; i < bounds_.size(); ++i) {
        const Bound &one = bounds_[i];
        const unsigned char was = state.known[i];
        if (one.var != decl) {
            if (one.made.count(decl) > 0) known[i] = anything(one);
            continue;
        }
        unsigned now = 0;
        if (step > 0) {
            now = ((was & kLess) != 0 ? (step == 1 ? kLess | kEqual : kAll) : 0) | ((was & (kEqual | kMore)) != 0 ? kMore : 0);
        } else if (step < 0) {
            now = ((was & kMore) != 0 ? (step == -1 ? kMore | kEqual : kAll) : 0) | ((was & (kEqual | kLess)) != 0 ? (one.natural ? kLess | kMore : kLess) : 0);
        } else if (value && one.number) {
            now = *value < *one.number ? kLess : *value == *one.number ? kEqual : kMore;
        } else if (lives && one.number == std::optional<std::int64_t>(0)) {
            now = kMore;
        } else if (value == std::optional<std::int64_t>(0) && one.natural && !one.number) {
            now = kLess | kEqual;
        } else {
            now = kAll;
            for (size_t j = 0; j < bounds_.size(); ++j) {
                if (other && bounds_[j].var == other && bounds_[j].number == one.number && bounds_[j].with == one.with) now = state.known[j];
            }
        }
        known[i] = static_cast<unsigned char>(now & anything(one));
    }
    state.known = std::move(known);
    for (size_t i = 0; i < names_.size(); ++i) {
        const auto *var = dyn_cast<VarDecl>(decl);
        if (names_[i].locals.count(var) > 0) state.held &= ~(std::uint64_t{2} << i);
        if (state.from[i] >= 0 && sources_[static_cast<size_t>(state.from[i])].locals.count(var) > 0) state.from[i] = -1;
        if (names_[i].var != var || !var) continue;
        state.from[i] = source >= 0 && sources_[static_cast<size_t>(source)].locals.count(var) == 0 ? source : -1;
        if (given != 0) state.held |= std::uint64_t{2} << i;
    }
}

// changeShown: *q = 0U; or a call can change every local whose address went
// somewhere. A pointer to bytes can lead to a local of any type, one to int also
// to an unsigned int.
void Ways::changeShown(State &state, const Expr *through) const {
    const auto one = [&](clang::QualType type) {
        type = type.getCanonicalType().getUnqualifiedType();
        return type->isSignedIntegerType() && !type->isBooleanType() ? ast_.getCorrespondingUnsignedType(type) : type;
    };
    for (const VarDecl *var : shown_) {
        if (!through || through->getType()->isAnyCharacterType() || through->getType()->isStdByteType() ||
            ast_.hasSameUnqualifiedType(one(through->getType()), one(var->getType()))) {
            change(state, var, nullptr, 0);
        }
    }
}

void Ways::run(State &state, const Stmt *stmt, bool top) const {
    if (!stmt || isa<clang::LambdaExpr>(stmt) || isa<clang::UnaryExprOrTypeTraitExpr>(stmt) || (!top && spots_.count(stmt) > 0)) return;
    for (const Stmt *child : stmt->children()) run(state, child, false);
    if (arms_.count(stmt) > 0) state.arm = llvm::cast<Expr>(stmt);
    const auto target = [](const Expr *expr) -> const clang::ValueDecl * {
        expr = expr->IgnoreParenImpCasts();
        if (const auto *ref = dyn_cast<DeclRefExpr>(expr)) return llvm::cast<clang::ValueDecl>(ref->getDecl()->getCanonicalDecl());
        const auto *member = dyn_cast<clang::MemberExpr>(expr);
        return member ? member->getMemberDecl() : nullptr;
    };
    if (const auto *decl = dyn_cast<clang::DeclStmt>(stmt)) {
        for (const clang::Decl *one : decl->decls()) {
            const auto *var = dyn_cast<VarDecl>(one);
            if (var && !var->hasGlobalStorage()) change(state, var->getCanonicalDecl(), var->getInit(), 0);
        }
    } else if (const auto *op = dyn_cast<BinaryOperator>(stmt); op && op->isAssignmentOp()) {
        const clang::ValueDecl *to = target(op->getLHS());
        const auto *own = dyn_cast_or_null<VarDecl>(to);
        if (!own || own->getType()->isReferenceType()) changeShown(state, op->getLHS());
        if (!to) return;
        const Expr *by = op->isCompoundAssignmentOp() ? op->getRHS() : nullptr;
        auto way = op->getOpcode();
        if (const auto *sum = dyn_cast<BinaryOperator>(bare(op->getRHS())); !by && sum && sum->isAdditiveOp() && target(wide(sum->getLHS())) == to) {
            by = sum->getRHS();
            way = sum->getOpcode() == clang::BO_Add ? clang::BO_AddAssign : clang::BO_SubAssign;
        }
        const auto far = by ? number(by) : std::nullopt;
        if (far && *far > 0 && (way == clang::BO_AddAssign || way == clang::BO_SubAssign)) {
            const int step = *far == 1 ? 1 : 2;
            change(state, to, nullptr, way == clang::BO_AddAssign ? step : -step);
        } else {
            change(state, to, op->isCompoundAssignmentOp() ? nullptr : op->getRHS(), 0);
        }
    } else if (const auto *one = dyn_cast<UnaryOperator>(stmt)) {
        const bool counts = one->isIncrementDecrementOp();
        const clang::ValueDecl *to = counts || one->getOpcode() == clang::UO_AddrOf ? target(one->getSubExpr()) : nullptr;
        if (counts && (!to || to->getType()->isReferenceType())) changeShown(state, one->getSubExpr());
        // The address of a reference is the address of the entry.
        const VarDecl *var = counts ? nullptr : localOf(one->getSubExpr()->IgnoreParenImpCasts());
        if (to && (counts || (var && !var->getType()->isReferenceType()))) change(state, to, nullptr, !counts ? 0 : one->isIncrementOp() ? 1 : -1);
    } else if (const auto *call = dyn_cast<CallExpr>(stmt)) { // f(int &i)
        const clang::FunctionDecl *fd = call->getDirectCallee();
        changeShown(state, nullptr);
        const auto &sm = ast_.getSourceManager();
        const bool system = fd && (fd->getBuiltinID() != 0 || fd->getLocation().isInvalid() || sm.isInSystemHeader(sm.getExpansionLoc(fd->getLocation())));
        for (size_t i = 0; i < bounds_.size() && !system; ++i) { // i == count, and the call changes count
            const auto &made = bounds_[i].made;
            const bool shared = std::any_of(made.begin(), made.end(), [](const clang::ValueDecl *part) {
                const auto *var = dyn_cast<VarDecl>(part);
                return var ? var->hasGlobalStorage() && !var->getType().isConstQualified() : isa<clang::FieldDecl>(part);
            });
            if (shared) state.known[i] = anything(bounds_[i]);
        }
        const unsigned skip = isa<clang::CXXOperatorCallExpr>(call) && dyn_cast_or_null<clang::CXXMethodDecl>(fd) ? 1U : 0U;
        for (unsigned i = skip; fd && i < call->getNumArgs() && i - skip < fd->getNumParams(); ++i) {
            const clang::QualType type = fd->getParamDecl(i - skip)->getType();
            const VarDecl *var = type->isReferenceType() && !type->getPointeeType().isConstQualified() ? localOf(bare(call->getArg(i))) : nullptr;
            if (var) change(state, var, nullptr, 0);
        }
    }
}

// pass takes a way out of a condition. It is false when what is known of the
// locals says that nothing gets there.
bool Ways::pass(State &state, const Expr *cond, bool holds) const {
    const auto fact = factOf(cond, holds);
    if (!fact) return true;
    Name with;
    if (!fact->number) fact->with->Profile(with, ast_, true);
    for (size_t i = 0; i < bounds_.size(); ++i) {
        if (bounds_[i].var != fact->var || bounds_[i].number.has_value() != fact->number.has_value() || (!fact->number && !(bounds_[i].with == with))) continue;
        state.known[i] &= possible(bounds_[i], *fact);
        if (state.known[i] == 0) return false;
    }
    return true;
}

Ways::State Ways::top() const {
    State out;
    out.from.assign(names_.size(), -1);
    for (const Bound &one : bounds_) out.known.push_back(anything(one));
    return out;
}

// isNull says whether the pointer that names an entry is null on this path.
bool Ways::isNull(const State &state, const Names &names) const {
    for (size_t i = 0; i < names_.size(); ++i) {
        if (!names_[i].var || !names_[i].var->getType()->isPointerType() || names.count(names_[i].name) == 0) continue;
        for (size_t j = 0; j < bounds_.size(); ++j) {
            if (bounds_[j].var == names_[i].var && bounds_[j].number == std::optional<std::int64_t>(0) && state.known[j] == kEqual) return true;
        }
    }
    return false;
}

bool Ways::heldAt(const State &state, const Names &names, Goal goal) const {
    if ((state.held & 1U) != 0) return true;
    size_t met = 0, held = 0;
    for (size_t i = 0; i < names_.size(); ++i) {
        if (names.count(names_[i].name) == 0) continue;
        ++met;
        if ((state.held & (std::uint64_t{2} << i)) != 0) ++held;
    }
    return goal == ANY ? held > 0 || isNull(state, names) : !names.empty() && held == names.size() && met == names.size();
}

std::optional<bool> Ways::walk(const Stmt *from, const Stmt *to, const Names &names, const std::vector<Edge> &guards, Goal goal) const {
    const auto end = spotOf(to), begin = from ? spotOf(from) : std::optional<Spot>({&cfg_.getEntry(), 0});
    if (!end || !begin) return true;
    struct Step {
        const clang::CFGBlock *block;
        unsigned behind;
        State state;
    };
    std::set<std::pair<const clang::CFGBlock *, State>> met;
    std::vector<Step> todo = {{begin->block, begin->at, top()}};
    while (!todo.empty()) {
        Step step = std::move(todo.back());
        todo.pop_back();
        unsigned at = 0;
        for (const clang::CFGElement &element : *step.block) {
            const auto one = element.getAs<clang::CFGStmt>();
            if (!one || ++at <= step.behind) continue;
            if (step.block == end->block && at == end->at && !handsNothing(step.state, to) && !heldAt(step.state, names, goal)) return true;
            run(step.state, one->getStmt(), true);
        }
        const bool choice = llvm::isa_and_nonnull<clang::SwitchStmt>(step.block->getTerminatorStmt());
        const Expr *cond = step.block->succ_size() == 2 && !choice ? lastCondition(*step.block) : nullptr;
        int side = choice ? kCase : 1;
        for (const auto &way : step.block->succs()) {
            const clang::CFGBlock *next = way.getReachableBlock();
            State state = step.state;
            const bool can = next && (!cond || pass(state, cond, side == 1));
            for (const Edge &guard : guards) {
                if (can && (cond || choice) && guard.by == step.block && guard.side == side) hold(state, guard.names);
            }
            side = choice ? side + 1 : 0;
            // Behind a guard without a name nothing is open any more.
            if (!can || (state.held & 1U) != 0 || !met.emplace(next, state).second) continue;
            if (met.size() > kStates) return {};
            todo.push_back({next, 0, std::move(state)});
        }
    }
    return false;
}

std::optional<bool> Ways::walkUnmarked(const Edge *guard, const Marks &marks, const std::map<const Stmt *, Names> &entries, const Stmt *write,
                                       const Stmt *handout, const Names &handed) const {
    constexpr unsigned kPassed = 1, kWrote = 2, kHanded = 4, kGiven = 8;
    const auto wrote = spotOf(write), out = spotOf(handout), read = spotOf(marks.read);
    if (!wrote || !out) return true;
    std::multimap<std::pair<const clang::CFGBlock *, unsigned>, const Stmt *> spots;
    for (const Stmt *one : marks.all) {
        if (const auto spot = spotOf(one)) spots.insert({{spot->block, spot->at}, one});
    }
    const bool named = guard && !guard->names.empty();
    State first = top();
    first.done = guard ? 0U : kPassed;
    std::set<std::pair<const clang::CFGBlock *, State>> met;
    std::vector<std::pair<const clang::CFGBlock *, State>> todo = {{&cfg_.getEntry(), first}};
    while (!todo.empty()) {
        auto [block, state] = std::move(todo.back());
        todo.pop_back();
        unsigned at = 0;
        bool marked = false;
        for (const clang::CFGElement &element : *block) {
            const auto one = element.getAs<clang::CFGStmt>();
            if (!one) continue;
            ++at;
            if (block == wrote->block && at == wrote->at) state.done |= kWrote;
            if (block == out->block && at == out->at && !handsNothing(state, handout) && !isNull(state, handed)) state.done |= kHanded;
            if (read && block == read->block && at == read->at) state.done &= ~kGiven;
            const auto here = spots.equal_range({block, at});
            for (auto mark = here.first; mark != here.second; ++mark) {
                const bool passed = (state.done & kPassed) != 0;
                const Names &entry = entries.at(mark->second);
                if (!passed && read && marks.given.count(mark->second) > 0) {
                    state.done |= kGiven;
                } else if (!passed || !named || entry.empty() || heldAt(state, entry, ANY)) { // the index can have moved on: ++i; busy[i] = 1U;
                    marked = true;
                }
            }
            run(state, one->getStmt(), true);
        }
        if (marked) continue;
        if (block == &cfg_.getExit() && (state.done & ~kGiven) == (kPassed | kWrote | kHanded)) return true;
        const bool choice = llvm::isa_and_nonnull<clang::SwitchStmt>(block->getTerminatorStmt());
        const Expr *cond = block->succ_size() == 2 && !choice ? lastCondition(*block) : nullptr;
        int side = choice ? kCase : 1;
        for (const auto &way : block->succs()) {
            const clang::CFGBlock *next = way.getReachableBlock();
            State then = state;
            const bool can = next && (!cond || pass(then, cond, side == 1));
            if (guard && guard->by == block && guard->side == side) {
                then.done |= kPassed;
                if (named) hold(then, guard->names);
            }
            side = choice ? side + 1 : 0;
            if (!can || (then.done & (kPassed | kGiven)) == (kPassed | kGiven) || !met.emplace(next, then).second) continue;
            if (met.size() > kStates) return {};
            todo.emplace_back(next, std::move(then));
        }
    }
    return false;
}

bool Ways::unmarked(const Edge *guard, const Marks &marks, const Stmt *write, const Stmt *handout, const Names &handed,
                    const std::set<clang::CFGBlock *> &deciders) {
    std::map<const Stmt *, Names> entries;
    Names all = handed;
    for (const Stmt *one : marks.all) {
        const Names &entry = entries[one] = entryChanged(one);
        all.insert(entry.begin(), entry.end());
    }
    track(all, guard ? std::vector<Edge>{*guard} : std::vector<Edge>{});
    trackBounds(handed, deciders);
    auto out = walkUnmarked(guard, marks, entries, write, handout, handed);
    if (!out) {
        bounds_.clear();
        out = walkUnmarked(guard, marks, entries, write, handout, handed);
    }
    return !out || *out;
}

bool Ways::open(const Stmt *from, const Stmt *to, const Names &names, const std::vector<Edge> &guards, Goal goal,
                const std::set<clang::CFGBlock *> &deciders) {
    track(names, guards);
    trackBounds(names, deciders);
    auto out = walk(from, to, names, guards, goal);
    // Too many paths: first without the numbers that only a condition on the way
    // compares, then without any.
    if (!out) {
        trackBounds(names, {});
        out = walk(from, to, names, guards, goal);
    }
    if (!out) {
        bounds_.clear();
        out = walk(from, to, names, guards, goal);
    }
    return !out || *out;
}

} // namespace tartarus

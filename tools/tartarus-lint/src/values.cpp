#include "values.h"

#include <algorithm>
#include <cstdint>
#include <iterator>
#include <string>

#include "branch.h"
#include "clang/AST/DeclCXX.h"
#include "clang/AST/DeclTemplate.h"
#include "clang/AST/ExprConcepts.h"
#include "clang/AST/ExprCXX.h"
#include "clang/AST/StmtCXX.h"
#include "clang/Analysis/CFG.h"
#include "clang/Basic/Builtins.h"
#include "clang/Basic/SourceManager.h"
#include "clang/Lex/Lexer.h"
#include "llvm/ADT/FoldingSet.h"
#include "llvm/Support/Casting.h"

namespace tartarus {

using clang::BinaryOperator;
using clang::CallExpr;
using clang::DeclRefExpr;
using clang::Expr;
using clang::FieldDecl;
using clang::FunctionDecl;
using clang::QualType;
using clang::Stmt;
using clang::UnaryOperator;
using clang::ValueDecl;
using clang::VarDecl;
using llvm::dyn_cast;
using llvm::dyn_cast_or_null;
using llvm::isa;

namespace {

// Each limit costs knowledge when it is met, never a finding.
constexpr unsigned kWidest = 120;               // a type of 128 bits is taken for one of this many
constexpr unsigned kFuel = 6000;                // expressions looked at for one statement
constexpr std::size_t kSteps = 1500000;         // the same for one question,
constexpr std::size_t kAllSteps = 30000000;     // and for all questions about one function
constexpr std::size_t kNear = 24, kFar = 60;    // names that are followed
constexpr std::size_t kSplit = 16;              // ways that one condition may give
constexpr std::size_t kBins = 24, kInBin = 6;   // ways that a block is entered in, see Door
constexpr std::size_t kEnds = 12, kGiven = 8;   // ways out of a call that is followed, and kinds of arguments
constexpr std::size_t kCallee = 80, kDepth = 3; // blocks of such a function, and calls inside calls
constexpr unsigned kDeep = 64;                  // calls inside calls that comesBack() looks into
constexpr unsigned kSpelled = 40;               // parts of an expression that has a name of its own
constexpr std::size_t kTable = 4096;            // elements of a constant table

Wide power(unsigned bits) { return static_cast<Wide>(1) << bits; }

Wide wide(const llvm::APSInt &number) {
    if (number.isSigned() ? number.getSignificantBits() <= 64 : number.getActiveBits() <= 63) return number.getExtValue();
    if (!number.isSigned() || !number.isNegative()) {
        return number.getActiveBits() <= 64 ? static_cast<Wide>(number.getZExtValue()) : power(kWidest);
    }
    return -power(kWidest);
}

// filled is the greatest number with as many bits as this one.
Wide filled(Wide number) {
    Wide out = 0;
    while (out < number) out = out * 2 + 1;
    return out;
}

Numbers only(Wide number) { return {number, number, false, false}; }

// inherited is the step from an object, or from a pointer to it, to one of its base classes.
const clang::ImplicitCastExpr *inherited(const Expr *expr) {
    const auto *cast = dyn_cast<clang::ImplicitCastExpr>(expr);
    const bool is = cast && (cast->getCastKind() == clang::CK_UncheckedDerivedToBase || cast->getCastKind() == clang::CK_DerivedToBase);
    return is ? cast : nullptr;
}

// itself is the thing that a name stands for; this->kUnit names a static member.
const ValueDecl *itself(const Expr *expr) {
    if (const auto *ref = dyn_cast<DeclRefExpr>(expr)) return ref->getDecl();
    const auto *member = dyn_cast<clang::MemberExpr>(expr);
    return member ? dyn_cast<VarDecl>(member->getMemberDecl()) : nullptr;
}

const Stmt *skipped(const Stmt *stmt) {
    if (const auto *ref = dyn_cast<DeclRefExpr>(stmt)) { // auto [x, y] = p; x is a member of what was made there
        const auto *binding = dyn_cast<clang::BindingDecl>(ref->getDecl());
        return binding ? binding->getBinding() : nullptr;
    }
    if (const auto *full = dyn_cast<clang::FullExpr>(stmt)) return full->getSubExpr();
    if (const auto *made = dyn_cast<clang::MaterializeTemporaryExpr>(stmt)) return made->getSubExpr();
    if (const auto *bound = dyn_cast<clang::CXXBindTemporaryExpr>(stmt)) return bound->getSubExpr();
    if (const auto *subst = dyn_cast<clang::SubstNonTypeTemplateParmExpr>(stmt)) return subst->getReplacement();
    if (const auto *argument = dyn_cast<clang::CXXDefaultArgExpr>(stmt)) return argument->getExpr();
    if (const auto *member = dyn_cast<clang::CXXDefaultInitExpr>(stmt)) return member->getExpr();
    if (const auto *generic = dyn_cast<clang::GenericSelectionExpr>(stmt)) return generic->isResultDependent() ? nullptr : generic->getResultExpr();
    if (const auto *choose = dyn_cast<clang::ChooseExpr>(stmt)) return choose->isConditionDependent() ? nullptr : choose->getChosenSubExpr();
    if (const auto *opaque = dyn_cast<clang::OpaqueValueExpr>(stmt)) return opaque->getSourceExpr();
    if (const auto *list = dyn_cast<clang::InitListExpr>(stmt)) {
        return list->getNumInits() == 1 && list->getType()->isScalarType() ? list->getInit(0) : nullptr;
    }
    if (const auto *un = dyn_cast<UnaryOperator>(stmt)) return un->getOpcode() == clang::UO_Extension ? un->getSubExpr() : nullptr;
    if (const auto *call = dyn_cast<CallExpr>(stmt)) {
        const unsigned id = call->getBuiltinCallee();
        const bool expect = id == clang::Builtin::BI__builtin_expect || id == clang::Builtin::BI__builtin_expect_with_probability;
        return expect && call->getNumArgs() > 0 ? call->getArg(0) : nullptr;
    }
    return nullptr;
}

// isFixed says whether an object keeps its value for as long as it lives.
bool isFixed(const VarDecl *var) {
    const QualType type = var->getType();
    const auto *record = type->getBaseElementTypeUnsafe()->getAsCXXRecordDecl();
    return type.isConstQualified() && !type.isVolatileQualified() && !(record && record->hasDefinition() && record->hasMutableFields());
}

bool isNumber(QualType type) { return !type.isNull() && !type->isDependentType() && type->isIntegralOrEnumerationType(); }

// plainCopy says that C++ calls a function only to copy: a = b and S a = b of a
// struct that C has too. It is null for everything else.
const clang::CXXOperatorCallExpr *plainCopy(const Stmt *stmt) {
    const auto *call = dyn_cast<clang::CXXOperatorCallExpr>(stmt);
    const auto *method = call ? dyn_cast_or_null<clang::CXXMethodDecl>(call->getDirectCallee()) : nullptr;
    return method && method->isTrivial() && (method->isCopyAssignmentOperator() || method->isMoveAssignmentOperator()) ? call : nullptr;
}

const clang::CXXConstructExpr *copyMade(const Stmt *stmt) {
    const auto *made = dyn_cast<clang::CXXConstructExpr>(stmt);
    return made && made->getConstructor()->isTrivial() ? made : nullptr;
}

// wholeCondition is what an if, a loop or a switch asks, with all its && and ||.
const Expr *wholeCondition(const Stmt *stmt) {
    if (const auto *one = dyn_cast_or_null<clang::IfStmt>(stmt)) return one->getCond();
    if (const auto *one = dyn_cast_or_null<clang::WhileStmt>(stmt)) return one->getCond();
    if (const auto *one = dyn_cast_or_null<clang::DoStmt>(stmt)) return one->getCond();
    if (const auto *one = dyn_cast_or_null<clang::ForStmt>(stmt)) return one->getCond();
    if (const auto *one = dyn_cast_or_null<clang::SwitchStmt>(stmt)) return one->getCond();
    return nullptr;
}

} // namespace

// --- types and sets of numbers -----------------------------------------------------

Wide Whole::max() const { return bits == 0 ? 0 : power(std::min(bits, kWidest) - (is_signed ? 1U : 0U)) - 1; }
Wide Whole::min() const { return bits == 0 || !is_signed ? 0 : -power(std::min(bits, kWidest) - 1U); }

bool Numbers::has(Wide number, const Whole &type) const {
    return number >= lo && number <= hi && !(no_zero && number == 0) && !(no_ones && number == type.ones());
}

namespace {

// tidy draws the ends in where one of them is the number that is left out.
Numbers tidy(Numbers n, const Whole &type) {
    for (int round = 0; round < 2; ++round) {
        if (n.lo <= n.hi && !n.has(n.lo, type)) ++n.lo;
        if (n.lo <= n.hi && !n.has(n.hi, type)) --n.hi;
    }
    if (n.lo > 0 || n.hi < 0) n.no_zero = true;
    if (n.lo > type.ones() || n.hi < type.ones()) n.no_ones = true;
    return n;
}

Numbers either(const Numbers &a, const Numbers &b) {
    if (a.none()) return b;
    if (b.none()) return a;
    return {std::min(a.lo, b.lo), std::max(a.hi, b.hi), a.no_zero && b.no_zero, a.no_ones && b.no_ones};
}

Numbers both(const Numbers &a, const Numbers &b, const Whole &type) {
    return tidy({std::max(a.lo, b.lo), std::min(a.hi, b.hi), a.no_zero || b.no_zero, a.no_ones || b.no_ones}, type);
}

// fit is what stays of a result in its type. A signed one that does not fit has
// no value at all, and an unsigned one starts again at zero.
Numbers fit(Wide lo, Wide hi, const Whole &type) {
    if (lo >= type.min() && hi <= type.max()) return tidy({lo, hi, false, false}, type);
    if (type.is_signed) {
        lo = std::max(lo, type.min());
        hi = std::min(hi, type.max());
        return lo <= hi ? tidy({lo, hi, false, false}, type) : Values::all(type);
    }
    return Values::converted({lo, hi, false, false}, {kWidest, true, false}, type);
}

} // namespace

Numbers Values::converted(const Numbers &from, const Whole &source, const Whole &target) {
    if (from.none() || source.bits == 0 || target.bits == 0) return all(target);
    if (from.lo >= target.min() && from.hi <= target.max()) {
        const bool same = source.is_signed ? target.is_signed : source.bits == target.bits && !target.is_signed;
        return tidy({from.lo, from.hi, from.no_zero, same && from.no_ones}, target);
    }
    Numbers out = all(target);
    if (target.bits < kWidest && from.hi - from.lo < power(target.bits)) {
        const Wide turn = power(target.bits);
        const auto wrapped = [&](Wide number) {
            number %= turn;
            if (number < 0) number += turn;
            return number > target.max() ? number - turn : number;
        };
        const Wide lo = wrapped(from.lo), hi = wrapped(from.hi);
        if (lo <= hi) out = {lo, hi, false, false};
    }
    out.no_zero = from.no_zero && source.bits <= target.bits;
    out.no_ones = from.no_ones && (source.bits == target.bits || (source.is_signed && source.bits < target.bits));
    return tidy(out, target);
}

Whole Values::type(QualType type) const {
    if (type.isNull() || type->isDependentType()) return {};
    if (const auto *atomic = type->getAs<clang::AtomicType>()) return this->type(atomic->getValueType());
    // The name says it where the lane's own header would choose another type.
    struct Sized {
        const char *name;
        unsigned bits; // 0: as wide as a pointer
        bool is_signed;
    };
    static const Sized kSized[] = {
        {"t_i8", 8, true},       {"t_u8", 8, false},       {"t_i16", 16, true},     {"t_u16", 16, false},    {"t_i32", 32, true},
        {"t_u32", 32, false},    {"int8_t", 8, true},      {"uint8_t", 8, false},   {"int16_t", 16, true},   {"uint16_t", 16, false},
        {"int32_t", 32, true},   {"uint32_t", 32, false},  {"int64_t", 64, true},   {"uint64_t", 64, false}, {"intmax_t", 64, true},
        {"uintmax_t", 64, false}, {"size_t", 0, false},    {"uintptr_t", 0, false}, {"ssize_t", 0, true},    {"ptrdiff_t", 0, true},
        {"intptr_t", 0, true},
    };
    for (QualType sugar = type;;) {
        const auto *named = sugar->getAs<clang::TypedefType>();
        if (!named) break;
        for (const Sized &one : kSized) {
            if (named->getDecl()->getName() == one.name && isNumber(type)) return {one.bits != 0 ? one.bits : machine_.pointer_bits, one.is_signed};
        }
        sugar = named->getDecl()->getUnderlyingType();
    }
    QualType plain = type.getCanonicalType().getUnqualifiedType();
    if (const auto *kind = plain->getAs<clang::EnumType>()) {
        plain = kind->getDecl()->getIntegerType();
        return plain.isNull() ? Whole{} : this->type(plain);
    }
    if (const auto *exact = plain->getAs<clang::BitIntType>()) return {exact->getNumBits(), exact->isSigned(), true};
    const auto *built = plain->getAs<clang::BuiltinType>();
    if (!built || !built->isInteger()) return {};
    switch (built->getKind()) {
    case clang::BuiltinType::Bool: return {1, false};
    case clang::BuiltinType::Int: return {machine_.int_bits, true};
    case clang::BuiltinType::UInt: return {machine_.int_bits, false};
    case clang::BuiltinType::Long: return {machine_.long_bits, true};
    case clang::BuiltinType::ULong: return {machine_.long_bits, false};
    default: return {static_cast<unsigned>(ast_.getTypeSize(plain)), built->isSignedInteger()};
    }
}

Whole Values::promoted(Whole type) const {
    if (type.bits == 0 || type.exact || type.bits >= machine_.int_bits) return type;
    return {machine_.int_bits, true};
}

Whole Values::common(Whole a, Whole b) const {
    a = promoted(a);
    b = promoted(b);
    if (a.bits == 0 || b.bits == 0) return {};
    if (a.bits != b.bits) return a.bits > b.bits ? a : b;
    return {a.bits, a.is_signed && b.is_signed, a.exact && b.exact};
}

const Expr *Values::operand(const Expr *expr) {
    while (expr) {
        if (const auto *paren = dyn_cast<clang::ParenExpr>(expr)) {
            expr = paren->getSubExpr();
            continue;
        }
        if (const auto *cast = dyn_cast<clang::ImplicitCastExpr>(expr)) {
            const auto kind = cast->getCastKind();
            if (kind != clang::CK_LValueToRValue && kind != clang::CK_NoOp && kind != clang::CK_IntegralCast) return expr;
            expr = cast->getSubExpr();
            continue;
        }
        const auto *inner = dyn_cast_or_null<Expr>(skipped(expr));
        if (!inner) return expr;
        expr = inner;
    }
    return expr;
}

Whole Values::type(const Expr *expr) {
    expr = operand(expr);
    const auto it = types_.find(expr);
    if (it != types_.end()) return it->second;
    const Whole out = typeOf(expr);
    types_[expr] = out;
    return out;
}

Whole Values::typeOf(const Expr *expr) {
    const QualType said = expr->getType();
    if (!isNumber(said)) return said->isAtomicType() ? type(said) : Whole{};
    if (const auto *cast = dyn_cast<clang::ExplicitCastExpr>(expr)) return type(cast->getTypeAsWritten().getNonReferenceType());
    if (isa<clang::UnaryExprOrTypeTraitExpr>(expr)) return {machine_.pointer_bits, false};
    if (const auto *number = dyn_cast<clang::IntegerLiteral>(expr)) {
        if (said->isBitIntType()) return type(said);
        if (const auto limit = literal(number)) return limit->type;
        const Wide value = wide(llvm::APSInt(number->getValue(), !said->isSignedIntegerType()));
        const auto kind = said->castAs<clang::BuiltinType>()->getKind();
        const bool is_signed = said->isSignedIntegerType();
        if (ast_.getTypeSize(said) > 64) return type(said);
        // 1L stays a long, and 40000 is one where an int has 16 bits.
        std::vector<unsigned> sizes{machine_.int_bits, machine_.long_bits, 64U};
        if (kind == clang::BuiltinType::LongLong || kind == clang::BuiltinType::ULongLong) sizes = {64U};
        else if (ast_.getTypeSize(said) == 64 && value <= power(31) - 1) sizes.erase(sizes.begin());
        for (const unsigned bits : sizes) {
            if (value <= Whole{bits, is_signed}.max()) return {bits, is_signed};
        }
        return {64U, is_signed};
    }
    if (const auto *member = dyn_cast<clang::MemberExpr>(expr)) {
        const auto *field = dyn_cast<FieldDecl>(member->getMemberDecl());
        if (field && field->isBitField() && !field->getBitWidth()->isValueDependent()) {
            Whole out = type(said);
            const unsigned width = field->getBitWidthValue();
            if (width != 0 && width < out.bits) out.bits = width;
            return out;
        }
    }
    if (const auto *un = dyn_cast<UnaryOperator>(expr)) {
        switch (un->getOpcode()) {
        case clang::UO_Plus: case clang::UO_Minus: case clang::UO_Not: return promoted(type(un->getSubExpr()));
        case clang::UO_LNot: return ast_.getLangOpts().CPlusPlus ? Whole{1, false} : Whole{machine_.int_bits, true};
        case clang::UO_PreInc: case clang::UO_PreDec: case clang::UO_PostInc: case clang::UO_PostDec: return type(un->getSubExpr());
        default: return type(said);
        }
    }
    if (const auto *op = dyn_cast<BinaryOperator>(expr)) {
        if (op->isAssignmentOp()) return type(op->getLHS());
        if (op->isCommaOp()) return type(op->getRHS());
        if (op->isComparisonOp() || op->isLogicalOp()) return ast_.getLangOpts().CPlusPlus ? Whole{1, false} : Whole{machine_.int_bits, true};
        const Whole lhs = type(op->getLHS());
        if (op->isShiftOp()) return promoted(lhs);
        const Whole both = common(lhs, type(op->getRHS()));
        return both.bits != 0 ? both : Whole{machine_.pointer_bits, true}; // the distance of two pointers
    }
    if (const auto *which = dyn_cast<clang::AbstractConditionalOperator>(expr)) {
        const Whole both = common(type(which->getTrueExpr()), type(which->getFalseExpr()));
        return both.bits != 0 ? both : type(said);
    }
    return type(said);
}

// --- one function and the names in it ------------------------------------------------

// Place is something that is read or written: a variable, a member, an element.
struct Values::Place {
    QualType type;
    std::set<const FieldDecl *> fields; // the members on the way
    const FieldDecl *last = nullptr;    // the last of them
    const VarDecl *root = nullptr;      // a local that nothing else can change; null for all other memory
    const VarDecl *by = nullptr;        // the reference that it is read through
    const VarDecl *table = nullptr;     // of table[3] with a number written there,
    Wide row = 0;                       // and that number
    bool whole = false;                 // that local itself
    bool shared = false;                // it is in a union
};

struct Values::Named {
    const VarDecl *var = nullptr; // when the name is a variable
    Whole type;
    std::vector<Place> reads;
};

struct Values::Function {
    const FunctionDecl *fd = nullptr;
    std::unique_ptr<clang::CFG> cfg;
    std::set<const VarDecl *> shown; // locals that something else can change: a stored address, a reference, a lambda
    std::map<llvm::FoldingSetNodeID, int> index;
    std::unordered_map<const Expr *, int> name_of;
    std::vector<Named> names;
    int result = -1;                                 // stands for what the function returns
    std::vector<std::pair<int, std::set<int>>> gives; // a name, and the names its new value is made of
    std::vector<std::set<int>> groups;               // names that one condition speaks of
    std::vector<int> decides;                        // names in the conditions that a way depends on, in their order
    std::map<const Stmt *, std::set<int>> arguments; // names in the arguments of a call
    std::vector<Wide> marks;                         // numbers that conditions compare with
    std::map<const VarDecl *, const Expr *> written; // and the value, when there is one write only
    std::vector<const CallExpr *> calls;
    std::vector<const clang::CXXDestructorDecl *> drops; // objects whose life ends in it
    std::map<const Stmt *, const Expr *> within;         // && and || with a temporary object somewhere in the condition around them
    bool told = false;   // something else learns the address of *this
    bool writes = false; // memory that its caller can see, or it does something unknown
    int quiet = 0;       // 0: not asked yet, 1: yes, -1: no
    int back = 0;        // the same for comesBack()
    std::size_t spent = 0;
};

// Split is what a condition makes of the ways to it.
struct Values::Split {
    States yes, no;
};

// Outcome is one way through a call: what is then known of its arguments, and
// what it returns.
struct Values::Outcome {
    std::vector<Numbers> given;
    Numbers value;
};

// Run is one walk: the names that it follows.
struct Values::Run {
    Function &f;
    std::vector<int> slots;                       // for each name its place in a state, or -1
    std::vector<int> names;                       // and back
    std::map<const void *, std::vector<int>> hit; // what each write changes
    State any;                                    // nothing is known
    State start;                                  // what is known at the top

    Run(Function &function, const std::set<int> &followed) : f(function), slots(function.names.size(), -1) {
        for (const int name : followed) {
            slots[static_cast<std::size_t>(name)] = static_cast<int>(names.size());
            names.push_back(name);
            any.known.push_back(all(f.names[static_cast<std::size_t>(name)].type));
        }
        start = any;
    }
    int slot(int name) const { return name >= 0 && static_cast<std::size_t>(name) < slots.size() ? slots[static_cast<std::size_t>(name)] : -1; }
    const Named &at(std::size_t slot) const { return f.names[static_cast<std::size_t>(names[slot])]; }
};

Values::Values(const clang::ASTContext &ast, const Machine &machine, Slice slice) : ast_(ast), machine_(machine), slice_(std::move(slice)) {}
Values::~Values() = default;

Values::Function &Values::function(const FunctionDecl *fd) {
    std::unique_ptr<Function> &out = functions_[fd];
    if (out) return *out;
    out = std::make_unique<Function>();
    out->fd = fd;
    clang::CFG::BuildOptions options;
    options.setAllAlwaysAdd();
    options.PruneTriviallyFalseEdges = false;
    options.AddInitializers = true;
    options.AddCXXDefaultInitExprInCtors = true;
    options.AddCXXDefaultInitExprInAggregates = true;
    options.AddImplicitDtors = true; // and what a cleanup attribute names
    out->cfg = clang::CFG::buildCFG(fd, fd->getBody(), const_cast<clang::ASTContext *>(&ast_), options);
    if (out->cfg) survey(*out);
    return *out;
}

// show finds the locals whose address is kept, or that have a second name: a
// call or a pointer can change those. 'used' says that the value of a place is
// read or written right there, so that nothing else learns of it.
void Values::show(Function &f, const Stmt *stmt, bool used) {
    if (!stmt || isa<clang::UnaryExprOrTypeTraitExpr>(stmt)) return;
    if (const auto *ref = dyn_cast<DeclRefExpr>(stmt)) {
        const auto *var = dyn_cast<VarDecl>(ref->getDecl());
        if (var && (!used || tells(var->getType()))) f.shown.insert(var->getCanonicalDecl());
        return show(f, skipped(ref), used);
    }
    if (isa<clang::CXXThisExpr, clang::CXXDependentScopeMemberExpr, clang::UnresolvedMemberExpr>(stmt)) f.told = true;
    if (const auto *lambda = dyn_cast<clang::LambdaExpr>(stmt)) {
        for (const clang::LambdaCapture &one : lambda->captures()) {
            if (!one.capturesVariable() || one.getCaptureKind() != clang::LCK_ByRef) continue;
            const auto *binding = dyn_cast<clang::BindingDecl>(one.getCapturedVar());
            const auto *var = dyn_cast_or_null<VarDecl>(binding ? binding->getDecomposedDecl() : one.getCapturedVar());
            if (var) f.shown.insert(var->getCanonicalDecl());
        }
        for (const Expr *init : lambda->capture_inits()) {
            if (init) show(f, init, false);
        }
        return;
    }
    if (const auto *member = dyn_cast<clang::MemberExpr>(stmt)) {
        if (used && isa<clang::CXXThisExpr>(member->getBase()->IgnoreParenImpCasts())) return;
        return show(f, member->getBase(), member->isArrow() ? false : used);
    }
    if (const auto *element = dyn_cast<clang::ArraySubscriptExpr>(stmt)) {
        const Expr *base = element->getBase()->IgnoreParens();
        const auto *decay = dyn_cast<clang::ImplicitCastExpr>(base);
        const bool array = decay && decay->getCastKind() == clang::CK_ArrayToPointerDecay;
        show(f, array ? decay->getSubExpr() : base, array && used);
        return show(f, element->getIdx(), false);
    }
    // Assembly writes to its outputs, and may not write to an input.
    if (const auto *assembly = dyn_cast<clang::AsmStmt>(stmt)) {
        for (unsigned i = 0; i < assembly->getNumOutputs(); ++i) show(f, assembly->getOutputExpr(i), false);
        for (unsigned i = 0; i < assembly->getNumInputs(); ++i) show(f, assembly->getInputExpr(i), true);
        return;
    }
    if (const auto *copy = plainCopy(stmt)) {
        show(f, copy->getArg(0), used);
        return show(f, copy->getArg(1), true);
    }
    // In C++ (note(), n) and (c ? n : m) are n itself, which is read here.
    if (const auto *cast = dyn_cast<clang::CastExpr>(stmt); cast && cast->getCastKind() == clang::CK_LValueToRValue) {
        const Expr *from = cast->getSubExpr()->IgnoreParens();
        while (const auto *op = dyn_cast<BinaryOperator>(from)) {
            if (op->getOpcode() != clang::BO_Comma) break;
            show(f, op->getLHS(), true);
            from = op->getRHS()->IgnoreParens();
        }
        if (const auto *either = dyn_cast<clang::ConditionalOperator>(from)) {
            show(f, either->getCond(), false);
            show(f, either->getTrueExpr(), true);
            return show(f, either->getFalseExpr(), true);
        }
        return show(f, from, true);
    }
    // The value of a statement is dropped. In C++ f(++n) can hand on n itself.
    bool children = !isa<Expr, clang::DeclStmt, clang::ReturnStmt>(stmt);
    const bool here = used || !ast_.getLangOpts().CPlusPlus;
    if (isa<clang::ParenExpr>(stmt)) children = used;
    if (const auto *cast = dyn_cast<clang::CastExpr>(stmt)) {
        // A place behind a cast that somebody wrote has no name here: static_cast<int &>(n) = 5.
        children = isa<clang::ImplicitCastExpr>(cast) && (cast->getCastKind() == clang::CK_NoOp || inherited(cast)) && used;
    }
    if (const auto *un = dyn_cast<UnaryOperator>(stmt)) children = un->isIncrementDecrementOp() && here;
    if (const auto *op = dyn_cast<BinaryOperator>(stmt)) {
        if (op->isAssignmentOp()) {
            show(f, op->getLHS(), here);
            return show(f, op->getRHS(), false);
        }
    }
    if (copyMade(stmt)) children = true;
    for (const Stmt *child : stmt->children()) show(f, child, children);
}

// tells says whether an object of this type can hand on its own address while it
// is made: struct S { int a; int &r = a; }, or a constructor that keeps 'this'.
// Then a write can come from elsewhere although no expression shows the object.
bool Values::tells(QualType type) {
    const auto *record = type->getBaseElementTypeUnsafe()->getAsCXXRecordDecl();
    record = record ? record->getDefinition() : nullptr;
    if (!record) return false;
    const auto [at, fresh] = tells_.emplace(record, false);
    if (!fresh) return at->second;
    bool out = false;
    for (const clang::CXXBaseSpecifier &base : record->bases()) out = out || tells(base.getType());
    for (const FieldDecl *field : record->fields()) {
        Function first;
        show(first, field->getInClassInitializer(), false);
        out = out || first.told || tells(field->getType());
    }
    std::vector<const clang::Decl *> ways; // to make one; of a template also those that somebody wrote for one type
    for (const clang::Decl *decl : record->decls()) {
        const auto *many = dyn_cast<clang::FunctionTemplateDecl>(decl);
        if (many) ways.insert(ways.end(), many->spec_begin(), many->spec_end());
        while (many && !many->isMemberSpecialization() && many->getInstantiatedFromMemberTemplate()) many = many->getInstantiatedFromMemberTemplate();
        ways.push_back(many ? many->getTemplatedDecl() : decl);
    }
    const bool library = record->isInStdNamespace(); // a std::pair tells nobody of itself
    for (const clang::Decl *way : ways) {
        const auto *made = dyn_cast<clang::CXXConstructorDecl>(way);
        out = out || (made && !library && tells(made));
    }
    return tells_[record] = out;
}

bool Values::tells(const clang::CXXConstructorDecl *made) {
    if (made->isDeleted() || !made->isUserProvided() || made->isInheritingConstructor()) return false; // the base is asked itself
    const FunctionDecl *with = nullptr;
    const FunctionDecl *pattern = made->hasBody(with) ? nullptr : made->getTemplateInstantiationPattern();
    if (!with && (!pattern || !pattern->hasBody(with))) return true; // nobody can see what it does
    Function f;
    for (const clang::CXXCtorInitializer *init : llvm::cast<clang::CXXConstructorDecl>(with)->inits()) show(f, init->getInit(), false);
    show(f, with->getBody(), false);
    return f.told;
}

Values::Place Values::placeOf(const Function &f, const Expr *expr) const {
    Place out;
    out.type = expr->getType();
    out.whole = true;
    const auto *lead = dyn_cast<UnaryOperator>(operand(expr));
    const auto *element = dyn_cast<clang::ArraySubscriptExpr>(operand(expr));
    const auto *row = element ? dyn_cast<clang::IntegerLiteral>(operand(element->getIdx())) : nullptr;
    if (row || (lead && lead->getOpcode() == clang::UO_Deref)) { // *a is a[0]
        const auto *decay = dyn_cast<clang::ImplicitCastExpr>((row ? element->getBase() : lead->getSubExpr())->IgnoreParens());
        const auto *ref = decay ? dyn_cast<DeclRefExpr>(decay->getSubExpr()->IgnoreParens()) : nullptr;
        out.table = ref ? dyn_cast<VarDecl>(ref->getDecl()) : nullptr;
        out.row = row ? wide(llvm::APSInt(row->getValue(), true)) : 0;
    }
    bool lent = false; // through a member that is a reference: any memory
    const Expr *at = operand(expr);
    while (inherited(at)) at = operand(inherited(at)->getSubExpr()); // s = t with the operator of a base class
    for (; at; out.whole = false) {
        if (const auto *ref = dyn_cast<DeclRefExpr>(at)) {
            const auto *var = dyn_cast<VarDecl>(ref->getDecl());
            if (var && (lent || var->getType()->isReferenceType())) out.by = var->getCanonicalDecl();
            const bool own = var && !out.by && !var->hasGlobalStorage() && var->getParentFunctionOrMethod() == static_cast<const clang::DeclContext *>(f.fd);
            // The address of a const object lets nobody change it.
            if (own && (!f.shown.count(var->getCanonicalDecl()) || isFixed(var))) out.root = var->getCanonicalDecl();
            return out;
        }
        if (const auto *member = dyn_cast<clang::MemberExpr>(at)) {
            const auto *field = dyn_cast<FieldDecl>(member->getMemberDecl());
            if (!field) break;
            field = field->getCanonicalDecl();
            lent = lent || field->getType()->isReferenceType();
            if (!lent) {
                out.fields.insert(field);
                if (!out.last) out.last = field;
                if (field->getParent()->isUnion()) out.shared = true;
            }
            if (member->isArrow()) break;
            at = operand(member->getBase());
            while (inherited(at)) at = operand(inherited(at)->getSubExpr());
            continue;
        }
        const auto *element = dyn_cast<clang::ArraySubscriptExpr>(at);
        const auto *decay = element ? dyn_cast<clang::ImplicitCastExpr>(element->getBase()->IgnoreParens()) : nullptr;
        if (!decay || decay->getCastKind() != clang::CK_ArrayToPointerDecay) break;
        at = operand(decay->getSubExpr());
    }
    out.whole = false;
    return out;
}

// hits says whether a write to one place can change what is read from another.
bool Values::hits(const Place &store, const Place &read) const {
    if (store.root != read.root) return false;
    if (store.table && store.table == read.table && store.row != read.row) return false; // a[1] is not a[0]
    if (store.whole || store.shared || read.shared) return true;
    if (store.last && !read.fields.empty()) return read.fields.count(store.last) != 0;
    const QualType to = store.type.getCanonicalType().getUnqualifiedType(), from = read.type.getCanonicalType().getUnqualifiedType();
    if (machine_.any_type || !to->isScalarType() || to->isAnyCharacterType() || from->isAnyCharacterType()) return true;
    if (isNumber(to) && isNumber(from)) return ast_.getTypeSize(to) == ast_.getTypeSize(from);
    return to->isPointerType() == from->isPointerType();
}

// spell writes an expression down in one way, so that two of them with the same
// value have the same name. It refuses what is not the same twice: a call has a
// name for this one call, and something volatile or atomic has none.
bool Values::spell(const Function &f, const Expr *expr, llvm::FoldingSetNodeID &id, Named *named, unsigned &parts) const {
    expr = operand(expr);
    while (const auto *cast = inherited(expr)) { // an object can have two bases of one type
        for (const clang::CXXBaseSpecifier *base : cast->path()) {
            id.AddInteger(12U);
            id.AddPointer(base->getType().getCanonicalType().getAsOpaquePtr());
        }
        expr = operand(cast->getSubExpr());
    }
    if (const auto *decay = dyn_cast<clang::ImplicitCastExpr>(expr)) {
        if (decay->getCastKind() == clang::CK_ArrayToPointerDecay) expr = operand(decay->getSubExpr());
    }
    if (++parts > kSpelled) return false;
    if (const auto *call = dyn_cast<CallExpr>(expr)) {
        id.AddInteger(9U);
        id.AddPointer(call);
        return true;
    }
    if (isa<clang::CXXThisExpr>(expr)) {
        id.AddInteger(8U);
        return true;
    }
    if (const auto *number = dyn_cast<clang::IntegerLiteral>(expr)) {
        id.AddInteger(4U);
        id.AddPointer(number->getType().getCanonicalType().getAsOpaquePtr()); // b - 1U is not b - 1
        number->getValue().Profile(id);
        return true;
    }
    if (const auto *letter = dyn_cast<clang::CharacterLiteral>(expr)) {
        id.AddInteger(10U);
        id.AddPointer(letter->getType().getCanonicalType().getAsOpaquePtr());
        id.AddInteger(letter->getValue());
        return true;
    }
    if (const auto *op = dyn_cast<BinaryOperator>(expr)) {
        if (op->isAssignmentOp() || op->isCommaOp()) return false;
        id.AddInteger(6U);
        id.AddInteger(static_cast<unsigned>(op->getOpcode()));
        return spell(f, op->getLHS(), id, named, parts) && spell(f, op->getRHS(), id, named, parts);
    }
    if (const auto *cast = dyn_cast<clang::ExplicitCastExpr>(expr)) {
        if (!isNumber(cast->getType()) || !isNumber(cast->getSubExpr()->getType())) return false;
        id.AddInteger(7U);
        id.AddPointer(cast->getTypeAsWritten().getUnqualifiedType().getAsOpaquePtr());
        return spell(f, cast->getSubExpr(), id, named, parts);
    }
    if (const auto *un = dyn_cast<UnaryOperator>(expr); un && un->getOpcode() != clang::UO_Deref) {
        if (un->isIncrementDecrementOp() || un->getOpcode() == clang::UO_AddrOf) return false;
        id.AddInteger(5U);
        id.AddInteger(static_cast<unsigned>(un->getOpcode()));
        return spell(f, un->getSubExpr(), id, named, parts);
    }
    if (expr->getType().isVolatileQualified() || expr->getType()->isAtomicType()) return false;
    const auto row = [&id](std::uint64_t number) { // *p is p[0], p->d is p[0].d, and p[1U] is p[1]
        id.AddInteger(11U);
        id.AddInteger(number);
    };
    bool fixed = false; // an object that never changes
    if (const ValueDecl *value = itself(expr)) {
        if (!isa<VarDecl, clang::EnumConstantDecl>(value)) return false;
        id.AddInteger(1U);
        id.AddPointer(value->getCanonicalDecl());
        const auto *var = dyn_cast<VarDecl>(value);
        fixed = !var || (var->hasGlobalStorage() && isFixed(var));
        if (var && named && named->reads.empty() && !named->var) named->var = var->getCanonicalDecl();
    } else if (const auto *member = dyn_cast<clang::MemberExpr>(expr)) {
        const auto *field = dyn_cast<FieldDecl>(member->getMemberDecl());
        if (!field) return false;
        id.AddInteger(2U);
        id.AddPointer(field->getCanonicalDecl());
        if (member->isArrow()) {
            id.AddInteger(3U);
            row(0);
        }
        if (!spell(f, member->getBase(), id, named, parts)) return false;
    } else if (const auto *element = dyn_cast<clang::ArraySubscriptExpr>(expr)) {
        id.AddInteger(3U);
        const auto *number = dyn_cast<clang::IntegerLiteral>(operand(element->getIdx()));
        if (number) row(number->getValue().getLimitedValue());
        if ((!number && !spell(f, element->getIdx(), id, named, parts)) || !spell(f, element->getBase(), id, named, parts)) return false;
    } else if (const auto *lead = dyn_cast<UnaryOperator>(expr)) {
        id.AddInteger(3U);
        row(0);
        if (!spell(f, lead->getSubExpr(), id, named, parts)) return false;
    } else {
        return false;
    }
    if (named && !fixed && expr->getType()->isScalarType()) named->reads.push_back(placeOf(f, expr));
    return true;
}

int Values::nameOf(Function &f, const Expr *expr) {
    expr = operand(expr);
    const auto it = f.name_of.find(expr);
    if (it != f.name_of.end()) return it->second;
    int out = -1;
    const Whole is = type(expr);
    llvm::FoldingSetNodeID id;
    Named named;
    unsigned parts = 0;
    // An atomic object can change between two looks at it, so it has no name.
    if (is.bits != 0 && isNumber(expr->getType()) && spell(f, expr, id, &named, parts) && (!named.reads.empty() || named.var || isa<CallExpr>(expr))) {
        const auto [at, fresh] = f.index.emplace(id, static_cast<int>(f.names.size()));
        out = at->second;
        if (fresh) {
            if (!isa<DeclRefExpr>(expr)) named.var = nullptr;
            named.type = is;
            f.names.push_back(std::move(named));
        }
    }
    f.name_of[expr] = out;
    return out;
}

void Values::namesIn(Function &f, const Stmt *stmt, std::set<int> &out) {
    inside(stmt, [&](const Stmt *part) {
        const auto *expr = dyn_cast<Expr>(part);
        const int name = expr && isNumber(expr->getType()) ? nameOf(f, expr) : -1;
        if (name >= 0) out.insert(name);
    });
}

// keysIn collects the names that make up a value: a[i] and d in a[i] / d, not i.
void Values::keysIn(Function &f, const Expr *expr, std::set<int> &out) {
    expr = operand(expr);
    const int name = isNumber(expr->getType()) ? nameOf(f, expr) : -1;
    if (name >= 0) out.insert(name);
    if (!isa<BinaryOperator, UnaryOperator, clang::CastExpr, clang::AbstractConditionalOperator>(expr)) return;
    if (const auto *un = dyn_cast<UnaryOperator>(expr); un && !isNumber(un->getSubExpr()->getType())) return;
    for (const Stmt *child : expr->children()) {
        if (const auto *part = dyn_cast_or_null<Expr>(child)) keysIn(f, part, out);
    }
}

void Values::inside(const Stmt *stmt, const std::function<void(const Stmt *)> &each) {
    if (!stmt || isa<clang::UnaryExprOrTypeTraitExpr, clang::CXXNoexceptExpr, clang::LambdaExpr, clang::RequiresExpr>(stmt)) return;
    if (const auto *type = dyn_cast<clang::CXXTypeidExpr>(stmt); type && !type->isPotentiallyEvaluated()) return;
    each(stmt);
    if (isa<clang::GenericSelectionExpr, clang::ChooseExpr, clang::CXXDefaultArgExpr, clang::CXXDefaultInitExpr>(stmt)) return inside(skipped(stmt), each);
    for (const Stmt *child : stmt->children()) inside(child, each);
}

void Values::survey(Function &f) {
    show(f, f.fd->getBody(), false);
    if (const auto *ctor = dyn_cast<clang::CXXConstructorDecl>(f.fd)) {
        for (const clang::CXXCtorInitializer *init : ctor->inits()) show(f, init->getInit(), false);
    }
    f.result = static_cast<int>(f.names.size());
    f.names.emplace_back();
    f.names.back().type = type(f.fd->getReturnType().getNonReferenceType());
    const auto mark = [&](const Expr *expr) {
        const std::optional<Numbers> number = constant(expr);
        if (!number || !number->one()) return;
        for (int by = -1; by <= 1; ++by) f.marks.push_back(number->lo + by);
    };
    const auto give = [&](int name, const Expr *value) {
        if (name < 0) return;
        std::set<int> from;
        namesIn(f, value, from);
        f.gives.emplace_back(name, std::move(from));
    };
    const auto store = [&](const Expr *place, const Expr *value) {
        const Place to = placeOf(f, place);
        if (!to.root) f.writes = true;
        const auto *ref = dyn_cast<DeclRefExpr>(operand(place));
        const auto *var = ref ? dyn_cast<VarDecl>(ref->getDecl()) : nullptr;
        if (!var) return;
        const auto [at, fresh] = f.written.emplace(var->getCanonicalDecl(), value);
        if (!fresh) at->second = nullptr;
    };
    std::vector<std::pair<const VarDecl *, std::set<int>>> copies;
    for (const clang::CFGBlock *block : *f.cfg) {
        for (const clang::CFGElement &element : *block) {
            if (const auto drop = element.getAs<clang::CFGImplicitDtor>()) {
                const auto *fd = drop->getDestructorDecl(const_cast<clang::ASTContext &>(ast_));
                if (fd && !fd->isTrivial()) f.drops.push_back(fd);
            }
            if (element.getAs<clang::CFGCleanupFunction>()) f.writes = true;
            const auto one = element.getAs<clang::CFGStmt>();
            if (!one) continue;
            const Stmt *stmt = one->getStmt();
            if (const auto *made = dyn_cast<clang::CXXBindTemporaryExpr>(stmt)) f.drops.push_back(made->getTemporary()->getDestructor());
            if (const auto *op = dyn_cast<BinaryOperator>(stmt)) {
                if (op->isComparisonOp()) {
                    std::set<int> group;
                    namesIn(f, op, group);
                    f.groups.push_back(std::move(group));
                    mark(op->getLHS());
                    mark(op->getRHS());
                } else if (op->isAssignmentOp()) {
                    const int name = nameOf(f, op->getLHS());
                    store(op->getLHS(), op->getOpcode() == clang::BO_Assign ? op->getRHS() : nullptr);
                    give(name, op->getRHS());
                    const auto *ref = dyn_cast<DeclRefExpr>(operand(op->getLHS()));
                    if (const auto *var = ref ? dyn_cast<VarDecl>(ref->getDecl()) : nullptr; var && name >= 0) {
                        copies.emplace_back(var, f.gives.back().second);
                        copies.back().second.insert(name);
                    }
                }
            } else if (const auto *un = dyn_cast<UnaryOperator>(stmt)) {
                if (un->isIncrementDecrementOp()) {
                    store(un->getSubExpr(), nullptr);
                    nameOf(f, un->getSubExpr());
                }
            } else if (const auto *decl = dyn_cast<clang::DeclStmt>(stmt)) {
                for (const clang::Decl *each : decl->decls()) {
                    const auto *var = dyn_cast<VarDecl>(each);
                    if (!var || !isNumber(var->getType()) || !var->getInit()) continue;
                    llvm::FoldingSetNodeID id;
                    id.AddInteger(1U);
                    id.AddPointer(var->getCanonicalDecl());
                    Named named;
                    named.var = var->getCanonicalDecl();
                    named.type = type(var->getType());
                    Place place;
                    place.type = var->getType();
                    place.whole = true;
                    if (!var->hasGlobalStorage() && (!f.shown.count(named.var) || isFixed(var))) place.root = named.var;
                    if (!var->hasGlobalStorage() || !isFixed(var)) named.reads.push_back(place);
                    if (var->getType().isVolatileQualified()) continue;
                    const auto [at, fresh] = f.index.emplace(id, static_cast<int>(f.names.size()));
                    if (fresh) f.names.push_back(std::move(named));
                    give(at->second, var->getInit());
                    copies.emplace_back(var, f.gives.back().second);
                    copies.back().second.insert(at->second);
                }
            } else if (const auto *back = dyn_cast<clang::ReturnStmt>(stmt)) {
                if (back->getRetValue()) give(f.result, back->getRetValue());
            } else if (const auto *copy = plainCopy(stmt)) {
                store(copy->getArg(0), copy->getArg(1));
            } else if (const auto *call = dyn_cast<CallExpr>(stmt)) {
                std::set<int> &group = f.arguments[call];
                for (const Expr *argument : call->arguments()) namesIn(f, argument, group);
                std::set<int> with = group;
                const int name = nameOf(f, call);
                if (name >= 0) with.insert(name);
                f.groups.push_back(std::move(with));
                f.calls.push_back(call);
            } else if (isa<clang::AsmStmt, clang::CXXNewExpr, clang::CXXDeleteExpr, clang::CXXThrowExpr, clang::CXXConstructExpr>(stmt) && !copyMade(stmt)) {
                f.writes = true;
            }
        }
        if (llvm::isa_and_nonnull<clang::AsmStmt>(block->getTerminatorStmt())) f.writes = true; // asm goto
        if (const Expr *whole = wholeCondition(block->getTerminatorStmt())) {
            std::vector<const Stmt *> parts;
            bool made = false;
            inside(whole, [&](const Stmt *part) {
                const auto *op = dyn_cast<BinaryOperator>(part);
                if (op && op->isLogicalOp()) parts.push_back(op);
                made = made || isa<clang::CXXBindTemporaryExpr>(part);
            });
            for (const Stmt *part : parts) {
                if (made) f.within[part] = whole;
            }
        }
        const Expr *cond = lastCondition(*block);
        if (!cond || block->succ_size() < 2) continue;
        std::set<int> group;
        namesIn(f, cond, group);
        for (const int name : group) {
            if (std::find(f.decides.begin(), f.decides.end(), name) == f.decides.end()) f.decides.push_back(name);
        }
        f.groups.push_back(std::move(group));
        if (const auto *many = dyn_cast_or_null<clang::SwitchStmt>(block->getTerminatorStmt())) {
            for (const clang::SwitchCase *one = many->getSwitchCaseList(); one; one = one->getNextSwitchCase()) {
                if (const auto *with = dyn_cast<clang::CaseStmt>(one)) mark(with->getLHS());
            }
        }
    }
    // A condition on a copy speaks of the original too, see copied().
    for (auto &[var, group] : copies) {
        if (givenOnce(f, var)) f.groups.push_back(std::move(group));
    }
    for (Wide number = -1; number <= 1; ++number) f.marks.push_back(number);
    std::sort(f.marks.begin(), f.marks.end());
    f.marks.erase(std::unique(f.marks.begin(), f.marks.end()), f.marks.end());
}

// hands says whether a call is given something to write to, or a function to call.
bool Values::hands(const CallExpr *call) {
    const auto *method = dyn_cast_or_null<clang::CXXMethodDecl>(call->getDirectCallee());
    if (method && !method->isStatic() && !method->isConst()) return true;
    return std::any_of(call->arg_begin(), call->arg_end(), [](const Expr *argument) {
        const QualType type = argument->getType();
        if (type->isRecordType()) return true;
        QualType to = type->getPointeeType();
        if (argument->isGLValue()) to = type; // bound to a reference
        if (to.isNull()) return false;
        return !to.isConstQualified() || !(to->isArithmeticType() || to->isVoidType());
    });
}

// Called is what a call runs. 'fd' is null when that is open: a pointer, or a
// virtual member of an object that can be of another class. 'body' is null when
// nobody can look into it. A call operator has its object before the arguments.
struct Values::Called {
    const FunctionDecl *fd = nullptr, *body = nullptr;
    unsigned first = 0; // the argument that belongs to the first parameter
};

Values::Called Values::called(const CallExpr *call) const {
    Called out;
    out.fd = call->getDirectCallee();
    if (const auto *method = dyn_cast_or_null<clang::CXXMethodDecl>(out.fd)) {
        const bool written = !isa<clang::CXXOperatorCallExpr>(call); // f.operator()(n), not f(n)
        const auto *member = dyn_cast<clang::MemberExpr>(call->getCallee()->IgnoreParens());
        if (!written && !method->isExplicitObjectMemberFunction()) out.first = 1U;
        const Expr *object = !written ? call->getArg(0) : member ? member->getBase() : nullptr;
        const bool named = written && member && !member->performsVirtualDispatch(ast_.getLangOpts()); // b.base::f(n)
        if (method->isVirtual() && !named) out.fd = object ? method->getDevirtualizedMethod(object, false) : nullptr;
    }
    if (out.fd) out.body = slice_.body(out.fd);
    return out;
}

// quiet says that a call changes nothing its caller can see.
bool Values::quiet(const CallExpr *call) {
    const Called to = called(call);
    return (to.fd && slice_.foreign(to.fd) && !hands(call)) || quiet(to);
}

bool Values::quiet(const Called &to) {
    if (!to.body) return false;
    Function &f = function(to.body);
    if (f.quiet == 0) {
        f.quiet = -1; // for a function that calls itself
        const bool still = f.cfg && !f.writes && std::all_of(f.calls.begin(), f.calls.end(), [&](const CallExpr *one) { return quiet(one); }) &&
                           std::all_of(f.drops.begin(), f.drops.end(), [&](const clang::CXXDestructorDecl *one) { return quiet(dropped(one)); });
        f.quiet = still ? 1 : -1;
    }
    return f.quiet == 1;
}

Values::Called Values::dropped(const clang::CXXDestructorDecl *fd) const {
    Called out;
    out.fd = fd;
    out.body = slice_.body(fd);
    return out;
}

// drips says whether an expression makes a temporary object whose destructor
// changes something: if (guard(n).ok() && g > 0) knows nothing of g behind it.
bool Values::drips(const Stmt *stmt) {
    const auto [at, fresh] = drips_.emplace(stmt, false);
    if (!fresh) return at->second;
    bool out = false;
    inside(stmt, [&](const Stmt *part) {
        const auto *made = dyn_cast<clang::CXXBindTemporaryExpr>(part);
        out = out || (made && !quiet(dropped(made->getTemporary()->getDestructor())));
    });
    return drips_[stmt] = out;
}

// comesBack says whether what stands after a call can run. C89 has no way to
// declare that it cannot: fail() { note(); for (;;) {} }.
bool Values::comesBack(const Called &to) {
    if (!to.fd || to.fd->isNoReturn()) return !to.fd;
    if (!to.body) return !to.fd->getIdentifier() || to.fd->getName() != "t_assert_fail";
    Function &f = function(to.body);
    if (f.back == 0 && f.cfg && asked_ < kDeep) {
        f.back = 1; // for a function that calls itself
        Run run(f, {});
        States ends;
        const std::size_t steps = std::exchange(steps_, kSteps);
        const unsigned fuel = fuel_;
        ++asked_;
        const Found found = walk(run, nullptr, nullptr, &ends);
        --asked_;
        steps_ = steps;
        fuel_ = fuel;
        f.back = found == Found::NO && ends.empty() ? -1 : 1;
    }
    return f.back != -1;
}

// relevant adds the names that a value comes from, or that a condition speaks of
// together with it, the nearest ones first.
std::set<int> Values::relevant(const Function &f, std::set<int> from, bool conditions) const {
    const std::size_t most = conditions ? kFar : kNear;
    for (std::size_t before = 0; before != from.size() && from.size() < most;) {
        before = from.size();
        std::set<int> more;
        for (const auto &[name, made] : f.gives) {
            if (from.count(name)) more.insert(made.begin(), made.end());
        }
        for (const std::set<int> &group : f.groups) {
            if (std::any_of(group.begin(), group.end(), [&](int one) { return from.count(one) != 0; })) more.insert(group.begin(), group.end());
        }
        for (const int name : more) {
            if (from.size() < most) from.insert(name);
        }
        if (!conditions || before != from.size()) continue;
        for (const int name : f.decides) { // a flag that was set beside a condition
            if (from.size() < most) from.insert(name);
        }
        conditions = false;
    }
    return from;
}

// --- what an expression can be -----------------------------------------------------------

std::optional<Values::Literal> Values::literal(const clang::IntegerLiteral *number) {
    // INT_MAX is written as the number of the computer that the check runs on.
    enum Kind { INT, LONG, POINTER, SIZE };
    static const std::pair<const char *, Kind> kLimits[] = {
        {"__INT_MAX__", INT},         {"INT_MAX", INT},        {"INT_MIN", INT},        {"__LONG_MAX__", LONG},   {"LONG_MAX", LONG},
        {"LONG_MIN", LONG},           {"PTRDIFF_MAX", POINTER}, {"PTRDIFF_MIN", POINTER}, {"INTPTR_MAX", POINTER}, {"INTPTR_MIN", POINTER},
        {"__PTRDIFF_MAX__", POINTER}, {"__INTPTR_MAX__", POINTER}, {"SSIZE_MAX", POINTER}, {"SIZE_MAX", SIZE},   {"__SIZE_MAX__", SIZE},
        {"UINTPTR_MAX", SIZE},        {"__UINTPTR_MAX__", SIZE},
    };
    const Wide value = wide(llvm::APSInt(number->getValue(), !number->getType()->isSignedIntegerType()));
    const clang::SourceManager &sm = ast_.getSourceManager();
    for (clang::SourceLocation at = number->getLocation(); at.isMacroID(); at = sm.getImmediateMacroCallerLoc(at)) {
        const llvm::StringRef name = clang::Lexer::getImmediateMacroName(at, sm, ast_.getLangOpts());
        for (const auto &[limit, kind] : kLimits) {
            if (name != limit) continue;
            const Whole here{kind == INT ? 32U : 64U, kind != SIZE}; // the check runs on LP64
            if (value != here.max()) break;
            const Whole there{kind == INT ? machine_.int_bits : kind == LONG ? machine_.long_bits : machine_.pointer_bits, kind != SIZE};
            return Literal{there.max(), there};
        }
    }
    return {};
}

// constant is the value of an expression that is the same everywhere.
std::optional<Numbers> Values::constant(const Expr *expr) {
    Run *const outer = std::exchange(run_, nullptr);
    const unsigned fuel = std::exchange(fuel_, kFuel);
    const Whole is = type(expr);
    std::optional<Numbers> out;
    if (is.bits != 0) out = of(expr, State{});
    run_ = outer;
    fuel_ = fuel;
    if (out && *out == all(is)) out.reset();
    return out;
}

// elements collects what a place in a constant table can hold.
bool Values::elements(const Expr *place, std::vector<const Expr *> &out, bool &zero) const {
    place = operand(place);
    if (const ValueDecl *value = itself(place)) {
        const auto *var = dyn_cast<VarDecl>(value);
        // A parameter's default value is only what some callers mean.
        const Expr *init = var && isFixed(var) && !isa<clang::ParmVarDecl>(var) ? var->getAnyInitializer() : nullptr;
        if (!init || init->isValueDependent()) return false;
        out.push_back(init);
        return true;
    }
    std::vector<const Expr *> from;
    const auto *member = dyn_cast<clang::MemberExpr>(place);
    const auto *element = dyn_cast<clang::ArraySubscriptExpr>(place);
    if (member && member->isArrow()) return false;
    if (element) {
        const auto *decay = dyn_cast<clang::ImplicitCastExpr>(element->getBase()->IgnoreParens());
        if (!decay || decay->getCastKind() != clang::CK_ArrayToPointerDecay || !elements(decay->getSubExpr(), from, zero)) return false;
    } else if (!member || !elements(member->getBase(), from, zero)) {
        return false;
    }
    for (const Expr *one : from) {
        const auto *list = dyn_cast<clang::InitListExpr>(one->IgnoreParenImpCasts());
        if (!list || out.size() + list->getNumInits() > kTable) return false;
        if (member) {
            const auto *field = dyn_cast<FieldDecl>(member->getMemberDecl());
            if (!field || field->getParent()->isUnion()) return false;
            const auto *record = dyn_cast<clang::CXXRecordDecl>(field->getParent());
            unsigned at = record ? record->getNumBases() : 0; // the bases come first, and a member without a name has no value
            for (const FieldDecl *each : field->getParent()->fields()) {
                if (each->getCanonicalDecl() == field->getCanonicalDecl()) break;
                if (!each->isUnnamedBitField()) ++at;
            }
            if (at >= list->getNumInits()) return false;
            out.push_back(list->getInit(at));
            continue;
        }
        if (list->hasArrayFiller()) zero = true;
        for (const Expr *each : list->inits()) out.push_back(each);
    }
    return std::none_of(out.begin(), out.end(), [](const Expr *one) { return one == nullptr; });
}

// steady says whether an expression has the same value all through a function.
bool Values::steady(const Expr *expr) const {
    bool out = run_ != nullptr;
    inside(expr, [&](const Stmt *part) {
        if (isa<CallExpr, clang::MemberExpr, clang::ArraySubscriptExpr>(part)) out = false;
        if (const auto *un = dyn_cast<UnaryOperator>(part)) out = out && un->getOpcode() != clang::UO_Deref && !un->isIncrementDecrementOp();
        if (const auto *op = dyn_cast<BinaryOperator>(part)) out = out && !op->isAssignmentOp();
        const auto *ref = dyn_cast<DeclRefExpr>(part);
        const auto *var = ref ? dyn_cast<VarDecl>(ref->getDecl()) : nullptr;
        if (ref && isa<clang::BindingDecl>(ref->getDecl())) out = false;
        if (!out || !var) return;
        const bool param = isa<clang::ParmVarDecl>(var) && !run_->f.written.count(var->getCanonicalDecl());
        out = (param || isFixed(var)) && placeOf(run_->f, ref).root && !var->getType().isVolatileQualified();
    });
    return out;
}

// givenOnce is the only value that a local ever gets: where it is made, or in
// one assignment, as C89 often has it. Null when there are more, or none.
const Expr *Values::givenOnce(const Function &f, const VarDecl *var) {
    const auto it = f.written.find(var->getCanonicalDecl());
    if (it == f.written.end() || isFixed(var)) return var->getInit();
    if (var->getInit() || var->isExceptionVariable() || !it->second) return nullptr;
    // In a loop such a value can be the one of the round before. A parameter
    // that nothing writes to has the same one in each round, a constant has not.
    bool same = true;
    inside(it->second, [&](const Stmt *part) {
        const auto *ref = dyn_cast<DeclRefExpr>(part);
        same = same && (!ref || isa<clang::ParmVarDecl, clang::EnumConstantDecl>(ref->getDecl()));
    });
    return same ? it->second : nullptr;
}

// copied is what a local was made from, when neither has changed since.
const Expr *Values::copied(const Expr *expr) const {
    const auto *ref = dyn_cast<DeclRefExpr>(expr);
    const auto *var = ref ? dyn_cast<VarDecl>(ref->getDecl()) : nullptr;
    if (!run_ || !var || isa<clang::ParmVarDecl>(var) || !var->isLocalVarDecl() || var->hasGlobalStorage()) return nullptr;
    const Expr *init = var->getType().isVolatileQualified() ? nullptr : givenOnce(run_->f, var);
    if (!init || init->isValueDependent() || !isNumber(init->getType())) return nullptr;
    return placeOf(run_->f, ref).root && steady(init) ? init : nullptr;
}

int Values::slot(const Expr *expr) {
    return run_ ? run_->slot(nameOf(run_->f, expr)) : -1;
}

Numbers Values::of(const Expr *expr, const State &state) {
    expr = operand(expr);
    const Whole is = type(expr);
    if (is.bits == 0 || fuel_ == 0) return all(is);
    --fuel_;
    if (steps_ > 0) --steps_;
    const Numbers made = make(expr, is, state);
    const int at = slot(expr);
    return at < 0 ? made : both(made, state.known[static_cast<std::size_t>(at)], is);
}

// make is the value by the parts of the expression alone.
Numbers Values::make(const Expr *expr, const Whole &is, const State &state) {
    if (const auto *number = dyn_cast<clang::IntegerLiteral>(expr)) {
        if (const auto limit = literal(number)) return only(limit->value);
        return only(wide(llvm::APSInt(number->getValue(), !number->getType()->isSignedIntegerType())));
    }
    if (const auto *letter = dyn_cast<clang::CharacterLiteral>(expr)) return fit(letter->getValue(), letter->getValue(), is);
    if (const auto *yes = dyn_cast<clang::CXXBoolLiteralExpr>(expr)) return only(yes->getValue() ? 1 : 0);
    if (const auto *size = dyn_cast<clang::UnaryExprOrTypeTraitExpr>(expr)) {
        Expr::EvalResult result;
        if (size->isValueDependent() || !size->EvaluateAsInt(result, ast_)) return all(is);
        // Every size that a machine can give to it: a pointer has 2, 4 or 8 bytes.
        const Wide here = wide(result.Val.getInt());
        if (machine_.int_bits == 32 && machine_.long_bits == 64) return fit(here, here, is);
        return fit(here < 4 ? here : here / 4, here * 2, is);
    }
    if (const auto *ref = dyn_cast<DeclRefExpr>(expr)) {
        if (const auto *one = dyn_cast<clang::EnumConstantDecl>(ref->getDecl())) return only(wide(one->getInitVal()));
    }
    if (isa<DeclRefExpr, clang::MemberExpr, clang::ArraySubscriptExpr>(expr)) {
        const auto *ref = dyn_cast<DeclRefExpr>(expr);
        const auto *var = ref ? dyn_cast<VarDecl>(ref->getDecl()) : nullptr;
        if (const Expr *from = var && !isFixed(var) ? copied(expr) : nullptr) return converted(of(from, state), type(from), is);
        std::vector<const Expr *> values;
        bool zero = false;
        const bool open = std::any_of(tables_.begin(), tables_.end(), [&](const Expr *one) { return one == expr; });
        if (open || !elements(expr, values, zero)) return all(is);
        tables_.push_back(expr); // const int a = a;
        Numbers out;
        if (zero) out = only(0);
        for (const Expr *one : values) {
            // const int e = d; is still d when nothing writes to d.
            Run *const outer = run_;
            if (!steady(one)) run_ = nullptr;
            out = either(out, converted(run_ ? of(one, state) : of(one, State{}), type(one), is));
            run_ = outer;
        }
        tables_.pop_back();
        return out.none() ? all(is) : tidy(out, is);
    }
    if (const auto *cast = dyn_cast<clang::CastExpr>(expr)) {
        const Expr *from = cast->getSubExpr();
        switch (cast->getCastKind()) {
        case clang::CK_NoOp: case clang::CK_IntegralCast: case clang::CK_LValueToRValue: case clang::CK_IntegralToBoolean:
            return type(from).bits == 0 ? all(is) : converted(of(from, state), type(from), is);
        case clang::CK_BooleanToSignedIntegral: return tidy({-1, 0, false, false}, is);
        default: return all(is);
        }
    }
    if (const auto *un = dyn_cast<UnaryOperator>(expr)) {
        const Expr *from = un->getSubExpr();
        const Whole was = type(from);
        if (was.bits == 0) return un->getOpcode() == clang::UO_LNot ? tidy({0, 1, false, false}, is) : all(is);
        const Numbers n = converted(of(from, state), was, is);
        switch (un->getOpcode()) {
        case clang::UO_Plus: return n;
        case clang::UO_Minus: {
            Numbers out = fit(-n.hi, -n.lo, is);
            out.no_zero |= n.no_zero;
            return tidy(out, is);
        }
        case clang::UO_Not: {
            const Wide top = is.ones();
            return tidy({top - n.hi, top - n.lo, n.no_ones, n.no_zero}, is);
        }
        case clang::UO_PreInc: case clang::UO_PreDec: return n;
        case clang::UO_PostInc: return fit(n.lo - 1, n.hi - 1, is); // the variable has its new value by now
        case clang::UO_PostDec: return fit(n.lo + 1, n.hi + 1, is);
        case clang::UO_LNot: {
            const Numbers from_all = of(from, state);
            if (!from_all.has(0, was)) return only(0);
            return from_all.one() ? only(1) : tidy({0, 1, false, false}, is);
        }
        default: return all(is);
        }
    }
    if (const auto *op = dyn_cast<BinaryOperator>(expr)) {
        if (op->isAssignmentOp()) return of(op->getLHS(), state);
        if (op->isCommaOp()) return of(op->getRHS(), state);
        if (!op->isComparisonOp() && !op->isLogicalOp()) return binary(op->getOpcode(), op->getLHS(), op->getRHS(), state);
        const Split ways = split(op, {state});
        if (ways.yes.empty() != ways.no.empty()) return only(ways.no.empty() ? 1 : 0);
        return tidy({0, 1, false, false}, is);
    }
    if (const auto *which = dyn_cast<clang::AbstractConditionalOperator>(expr)) {
        const Split ways = split(which->getCond(), {state});
        Numbers out;
        for (const auto &[arm, to] : {std::make_pair(which->getTrueExpr(), &ways.yes), std::make_pair(which->getFalseExpr(), &ways.no)}) {
            if (to->empty()) continue;
            State one = to->front(); // together, so that each arm is looked at once
            for (const State &other : *to) join(one, other);
            out = either(out, converted(of(arm, one), type(arm), is));
        }
        return out.none() ? all(is) : tidy(out, is);
    }
    if (const auto *block = dyn_cast<clang::StmtExpr>(expr)) {
        const auto *last = block->getSubStmt()->body_empty() ? nullptr : dyn_cast<Expr>(block->getSubStmt()->body_back());
        return last ? converted(of(last, state), type(last), is) : all(is);
    }
    if (const auto *call = dyn_cast<CallExpr>(expr)) return answer(call, is);
    return all(is);
}

// answer is what a call can return when nobody follows it.
Numbers Values::answer(const CallExpr *call, const Whole &is) {
    const FunctionDecl *fd = call->getDirectCallee();
    if (!fd) return all(is);
    if (const auto *method = dyn_cast<clang::CXXMethodDecl>(fd)) {
        const auto *of = dyn_cast<clang::ClassTemplateSpecializationDecl>(method->getParent());
        if (of && of->isInStdNamespace() && of->getName() == "numeric_limits" && of->getTemplateArgs().size() == 1 && fd->getIdentifier()) {
            const Whole what = type(of->getTemplateArgs()[0].getAsType());
            if (what.bits != 0 && fd->getName() == "max") return only(what.max());
            if (what.bits != 0 && (fd->getName() == "min" || fd->getName() == "lowest")) return only(what.min());
        }
    }
    const llvm::StringRef name = fd->getIdentifier() ? fd->getName() : "";
    if (name == "t_nondet_bool") return tidy({0, 1, false, false}, is);
    const bool foreign = slice_.foreign(fd);
    const bool absolute = foreign && (name == "abs" || name == "labs" || name == "llabs" || name == "imaxabs" || name == "__builtin_abs" ||
                                      name == "__builtin_labs" || name == "__builtin_llabs");
    if (absolute) return tidy({0, is.max(), false, false}, is);
    switch (call->getBuiltinCallee()) {
    case clang::Builtin::BI__builtin_popcount: case clang::Builtin::BI__builtin_popcountl: case clang::Builtin::BI__builtin_popcountll:
    case clang::Builtin::BI__builtin_clz: case clang::Builtin::BI__builtin_clzl: case clang::Builtin::BI__builtin_clzll:
    case clang::Builtin::BI__builtin_ctz: case clang::Builtin::BI__builtin_ctzl: case clang::Builtin::BI__builtin_ctzll:
    case clang::Builtin::BI__builtin_ffs: case clang::Builtin::BI__builtin_ffsl: case clang::Builtin::BI__builtin_ffsll:
    case clang::Builtin::BI__builtin_parity: case clang::Builtin::BI__builtin_parityl: case clang::Builtin::BI__builtin_parityll:
        return tidy({0, 64, false, false}, is); // a number of bits
    default: break;
    }
    Expr::EvalResult result;
    if (!call->isValueDependent() && fd->isConstexpr() && call->EvaluateAsInt(result, ast_)) {
        const Wide value = wide(result.Val.getInt());
        return fit(value, value, is);
    }
    return all(is);
}

Numbers Values::binary(clang::BinaryOperatorKind op, const Expr *lhs, const Expr *rhs, const State &state) {
    if (BinaryOperator::isCompoundAssignmentOp(op)) op = BinaryOperator::getOpForCompoundAssignment(op);
    const Whole left = type(lhs), right = type(rhs);
    const bool shift = BinaryOperator::isShiftOp(op);
    if (left.bits == 0 || right.bits == 0) return all(shift ? promoted(left) : Whole{machine_.pointer_bits, true});
    const Whole is = shift ? promoted(left) : common(left, right);
    const Numbers a = converted(of(lhs, state), left, is);
    const Numbers b = shift ? of(rhs, state) : converted(of(rhs, state), right, is);
    const Wide size = std::max({a.hi, -a.lo, static_cast<Wide>(0)}), by = std::max({b.hi, -b.lo, static_cast<Wide>(0)});
    switch (op) {
    case clang::BO_Add: return fit(a.lo + b.lo, a.hi + b.hi, is);
    case clang::BO_Sub: return fit(a.lo - b.hi, a.hi - b.lo, is);
    case clang::BO_Mul: {
        if (size != 0 && by > power(kWidest) / size) return all(is);
        const auto ends = std::minmax({a.lo * b.lo, a.lo * b.hi, a.hi * b.lo, a.hi * b.hi});
        return fit(ends.first, ends.second, is);
    }
    case clang::BO_Div: {
        Numbers out; // zero divides nothing, and on each side of it the ends give the ends
        for (const auto &[from, to] : {std::make_pair(b.lo, std::min(b.hi, static_cast<Wide>(-1))), std::make_pair(std::max(b.lo, static_cast<Wide>(1)), b.hi)}) {
            if (from > to) continue;
            const auto ends = std::minmax({a.lo / from, a.lo / to, a.hi / from, a.hi / to});
            out = either(out, fit(ends.first, ends.second, is));
        }
        return out.none() ? all(is) : tidy(out, is);
    }
    case clang::BO_Rem:
        if (by == 0) return all(is);
        return tidy({a.lo < 0 ? std::max(a.lo, 1 - by) : 0, a.hi > 0 ? std::min(a.hi, by - 1) : 0, false, false}, is);
    case clang::BO_And: {
        Numbers out = all(is);
        if (a.lo >= 0 && b.lo >= 0) out = {0, std::min(a.hi, b.hi), false, false};
        else if (a.lo >= 0 || b.lo >= 0) out = {0, a.lo >= 0 ? a.hi : b.hi, false, false};
        out.no_ones = !a.has(is.ones(), is) || !b.has(is.ones(), is);
        return tidy(out, is);
    }
    case clang::BO_Or: {
        Numbers out = all(is);
        out.hi = a.hi < 0 || b.hi < 0 ? -1 : filled(std::max(a.hi, b.hi));
        // No bit gets lost: it is not below a negative side, and it has all bits of the other one.
        if (a.lo >= 0 && b.lo >= 0) out.lo = std::max(a.lo, b.lo);
        else if (a.lo >= 0 || b.lo >= 0) out.lo = std::max(std::min(a.lo, b.lo), is.min() + std::max(a.lo, b.lo));
        else out.lo = std::min(a.lo, b.lo);
        out.no_zero = !a.has(0, is) || !b.has(0, is);
        return tidy(out, is);
    }
    case clang::BO_Xor: return a.lo >= 0 && b.lo >= 0 ? tidy({0, filled(std::max(a.hi, b.hi)), false, false}, is) : all(is);
    case clang::BO_Shl: case clang::BO_Shr: {
        const Wide most = std::min(is.bits, kWidest) - 1U;
        const unsigned from = static_cast<unsigned>(std::clamp(b.lo, static_cast<Wide>(0), most));
        const unsigned to = static_cast<unsigned>(std::clamp(b.hi, static_cast<Wide>(0), most));
        if (op == clang::BO_Shr) return tidy({std::min(a.lo >> from, a.lo >> to), std::max(a.hi >> from, a.hi >> to), false, false}, is);
        Numbers out = all(is);
        if (a.lo >= 0 && a.hi <= (is.max() >> to)) out = {a.lo << from, a.hi << to, false, false};
        out.no_ones = from >= 1U || !a.has(is.ones(), is); // the lowest bit is clear, or it is a itself
        return tidy(out, is);
    }
    default: return all(is);
    }
}

// --- what a condition says ------------------------------------------------------------------

bool Values::truth(const Expr *expr) {
    expr = operand(expr);
    if (const auto *op = dyn_cast<BinaryOperator>(expr)) return op->isComparisonOp() || op->isLogicalOp();
    const auto *cast = dyn_cast<clang::ExplicitCastExpr>(expr); // (t_bool)(d > 0) is 0 or 1 in every type
    if (cast && isNumber(cast->getType()) && isNumber(cast->getSubExpr()->getType())) return truth(cast->getSubExpr());
    const auto *un = dyn_cast<UnaryOperator>(expr);
    return un && un->getOpcode() == clang::UO_LNot;
}

void Values::join(State &into, const State &other) {
    for (std::size_t i = 0; i < into.known.size(); ++i) into.known[i] = either(into.known[i], other.known[i]);
}

void Values::trim(States &states) {
    States out;
    for (State &one : states) {
        if (std::find(out.begin(), out.end(), one) != out.end()) continue;
        if (out.size() < kSplit) out.push_back(std::move(one));
        else join(out.back(), one);
    }
    states = std::move(out);
}

Values::Split Values::split(const Expr *cond, States in) {
    Split out;
    cond = operand(cond);
    if (const auto *cast = dyn_cast<clang::CastExpr>(cond); cast && cast->getCastKind() == clang::CK_IntegralToBoolean) cond = operand(cast->getSubExpr());
    if (in.empty()) return out;
    if (fuel_ == 0) return {in, in};
    --fuel_;
    const auto add = [](States &to, States &&more) {
        to.insert(to.end(), std::make_move_iterator(more.begin()), std::make_move_iterator(more.end()));
        trim(to);
    };
    if (const auto *un = dyn_cast<UnaryOperator>(cond); un && un->getOpcode() == clang::UO_LNot) {
        out = split(un->getSubExpr(), std::move(in));
        std::swap(out.yes, out.no);
        return out;
    }
    if (const auto *cast = dyn_cast<clang::ExplicitCastExpr>(cond); cast && truth(cast->getSubExpr())) return split(cast->getSubExpr(), std::move(in));
    if (const auto *op = dyn_cast<BinaryOperator>(cond)) {
        const Expr *lhs = op->getLHS(), *rhs = op->getRHS();
        const auto kind = op->getOpcode();
        if (kind == clang::BO_Comma) return split(rhs, std::move(in));
        const bool truths = truth(lhs) && truth(rhs);
        if (kind == clang::BO_LAnd || (kind == clang::BO_And && truths)) {
            Split first = split(lhs, std::move(in));
            Split then = split(rhs, std::move(first.yes));
            add(first.no, std::move(then.no));
            return {std::move(then.yes), std::move(first.no)};
        }
        if (kind == clang::BO_LOr || (kind == clang::BO_Or && truths)) {
            Split first = split(lhs, std::move(in));
            Split then = split(rhs, std::move(first.no));
            add(first.yes, std::move(then.yes));
            return {std::move(first.yes), std::move(then.no)};
        }
        if (op->isEqualityOp() && truth(lhs) != truth(rhs)) { // (n > 0) == T_TRUE
            const std::optional<Numbers> with = constant(truth(lhs) ? rhs : lhs);
            if (with && with->one() && (with->lo == 0 || with->lo == 1)) {
                out = split(truth(lhs) ? lhs : rhs, std::move(in));
                if ((with->lo == 0) == (kind == clang::BO_EQ)) std::swap(out.yes, out.no);
                return out;
            }
        }
        if (op->isComparisonOp()) {
            for (const State &state : in) compare(op, state, out);
            trim(out.yes);
            trim(out.no);
            return out;
        }
    }
    if (const auto *which = dyn_cast<clang::ConditionalOperator>(cond)) {
        Split ways = split(which->getCond(), std::move(in));
        out = split(which->getTrueExpr(), std::move(ways.yes));
        Split other = split(which->getFalseExpr(), std::move(ways.no));
        add(out.yes, std::move(other.yes));
        add(out.no, std::move(other.no));
        return out;
    }
    const Whole is = type(cond);
    if (is.bits == 0) return {in, in};
    for (const State &state : in) {
        State yes = state, no = state;
        Numbers some = all(is);
        some.no_zero = true;
        if (limit(cond, tidy(some, is), yes)) out.yes.push_back(std::move(yes));
        if (limit(cond, only(0), no)) out.no.push_back(std::move(no));
    }
    return out;
}

void Values::compare(const BinaryOperator *op, const State &state, Split &out) {
    const Expr *lhs = op->getLHS(), *rhs = op->getRHS();
    const Whole left = type(lhs), right = type(rhs), is = common(left, right);
    if (is.bits == 0 || op->getOpcode() == clang::BO_Cmp) {
        out.yes.push_back(state);
        out.no.push_back(state);
        return;
    }
    const Numbers a = converted(of(lhs, state), left, is), b = converted(of(rhs, state), right, is);
    const auto take = [&](clang::BinaryOperatorKind kind, States &to) {
        const auto keep = [&](const Numbers &first, const Numbers &second) {
            State one = state;
            if (!limitAs(lhs, first, is, one) || !limitAs(rhs, second, is, one)) return;
            if (kind == clang::BO_LT || kind == clang::BO_LE) shifted(lhs, rhs, kind == clang::BO_LE, one);
            if (kind == clang::BO_GT || kind == clang::BO_GE) shifted(rhs, lhs, kind == clang::BO_GE, one);
            if (!apart(kind, lhs, rhs, is, one)) return;
            to.push_back(std::move(one));
        };
        const Numbers any = all(is);
        switch (kind) {
        case clang::BO_LT: return keep({is.min(), b.hi - 1, false, false}, {a.lo + 1, is.max(), false, false});
        case clang::BO_LE: return keep({is.min(), b.hi, false, false}, {a.lo, is.max(), false, false});
        case clang::BO_GT: return keep({b.lo + 1, is.max(), false, false}, {is.min(), a.hi - 1, false, false});
        case clang::BO_GE: return keep({b.lo, is.max(), false, false}, {is.min(), a.hi, false, false});
        case clang::BO_EQ: return keep(b, a);
        default: break;
        }
        if (!a.one() && !b.one()) return keep(any, any);
        const bool swap = !b.one(); // 5 != x
        const Wide number = swap ? a.lo : b.lo;
        const Numbers &from = swap ? b : a;
        const auto part = [&](const Numbers &some) { swap ? keep(any, some) : keep(some, any); };
        if (number == 0) return part({is.min(), is.max(), true, false});
        if (number == is.ones()) return part({is.min(), is.max(), false, true});
        if (number > from.lo) part({is.min(), number - 1, false, false});
        if (number < from.hi) part({number + 1, is.max(), false, false});
    };
    take(op->getOpcode(), out.yes);
    take(BinaryOperator::negateComparisonOp(op->getOpcode()), out.no);
}

// limitAs takes what is known of an expression after its conversion to another
// type back to the expression itself.
bool Values::limitAs(const Expr *expr, const Numbers &allowed, const Whole &type, State &state) {
    const Whole was = this->type(expr);
    if (was.bits == 0) return true;
    if (was == type) return limit(expr, allowed, state);
    const Numbers now = of(expr, state);
    Numbers out{was.min(), was.max(), false, false};
    if (now.lo >= type.min() && now.hi <= type.max()) { // each value is still the same
        out.lo = std::max(out.lo, allowed.lo);
        out.hi = std::min(out.hi, allowed.hi);
        out.no_zero = allowed.no_zero;
        out.no_ones = allowed.no_ones && was.is_signed && type.is_signed;
        return limit(expr, out, state);
    }
    out.no_zero = allowed.no_zero || allowed.lo > 0 || allowed.hi < 0;
    out.no_ones = !allowed.has(type.ones(), type);
    if (type.bits < was.bits) return limit(expr, out, state); // cut off, 0 stays 0 and all bits set stay that
    const Wide turn = power(std::min(type.bits, kWidest));
    if (was.is_signed) { // (unsigned)n: a negative number is a great one now
        if (allowed.hi <= was.max()) out = {std::max(allowed.lo, static_cast<Wide>(0)), allowed.hi, out.no_zero, true};
        else if (allowed.lo > was.max()) out = {std::max(was.min(), allowed.lo - turn), std::min(allowed.hi - turn, static_cast<Wide>(-1)), true, out.no_ones};
    } else { // (int)n: a great number is a negative one now
        if (allowed.lo >= 0) out = {allowed.lo, std::min(allowed.hi, type.max()), out.no_zero, out.no_ones};
        else if (allowed.hi < 0) out = {allowed.lo + turn, allowed.hi + turn, true, out.no_ones};
    }
    return limit(expr, out, state);
}

// limit keeps only the values in 'allowed', in the names that an expression is
// made of too. It answers no when there is no such value: nobody comes this way.
bool Values::limit(const Expr *expr, const Numbers &allowed, State &state) {
    expr = operand(expr);
    const Whole is = type(expr);
    const Numbers now = both(of(expr, state), allowed, is);
    if (now.none()) return false;
    if (fuel_ == 0) return true;
    const int at = slot(expr);
    if (at >= 0) state.known[static_cast<std::size_t>(at)] = now;
    const auto moved = [&](const Expr *from, Wide by) { // from + by is in 'now'
        if (is.is_signed) return limitAs(from, fit(now.lo - by, now.hi - by, is), is, state);
        const Numbers back = Values::converted({now.lo - by, now.hi - by, false, false}, {kWidest, true, false}, is);
        return limitAs(from, back, is, state);
    };
    if (const auto *cast = dyn_cast<clang::ExplicitCastExpr>(expr)) {
        const bool plain = cast->getCastKind() == clang::CK_NoOp || cast->getCastKind() == clang::CK_IntegralCast;
        return !plain || type(cast->getSubExpr()).bits == 0 || limitAs(cast->getSubExpr(), now, is, state);
    }
    if (const auto *un = dyn_cast<UnaryOperator>(expr)) {
        const Expr *from = un->getSubExpr();
        if (type(from).bits == 0) return true;
        switch (un->getOpcode()) {
        case clang::UO_Plus: return limitAs(from, now, is, state);
        case clang::UO_Minus: return !is.is_signed || limitAs(from, fit(-now.hi, -now.lo, is), is, state);
        case clang::UO_Not: return limitAs(from, tidy({is.ones() - now.hi, is.ones() - now.lo, now.no_ones, now.no_zero}, is), is, state);
        case clang::UO_PreInc: case clang::UO_PreDec: return limit(from, now, state);
        case clang::UO_PostInc: return moved(from, -1);
        case clang::UO_PostDec: return moved(from, 1);
        default: return true;
        }
    }
    if (const Expr *from = copied(expr)) return limitAs(from, now, is, state); // what is known of a copy holds for the original
    const auto *op = dyn_cast<BinaryOperator>(expr);
    if (!op) return true;
    const Expr *lhs = op->getLHS(), *rhs = op->getRHS();
    if (op->isAssignmentOp()) return limit(lhs, now, state);
    if (op->isCommaOp()) return limit(rhs, now, state);
    const Whole left = type(lhs), right = type(rhs);
    if (left.bits == 0 || right.bits == 0) return true;
    const auto fixed = [&](const Expr *part) -> std::optional<Wide> {
        const Numbers n = converted(of(part, state), type(part), op->isShiftOp() ? type(part) : is);
        return n.one() ? std::optional<Wide>(n.lo) : std::nullopt;
    };
    const std::optional<Wide> first = fixed(lhs), second = fixed(rhs);
    switch (op->getOpcode()) {
    case clang::BO_Add:
        if (second) return moved(lhs, *second);
        return !first || moved(rhs, *first);
    case clang::BO_Sub:
        if (second) return moved(lhs, -*second);
        return !first || !is.is_signed || limitAs(rhs, fit(*first - now.hi, *first - now.lo, is), is, state);
    case clang::BO_Shr:
        if (!second || *second < 0 || *second >= is.bits || now.lo < 0 || of(lhs, state).lo < 0 || now.hi > (is.max() >> static_cast<unsigned>(*second))) return true;
        return limitAs(lhs, tidy({now.lo << static_cast<unsigned>(*second), ((now.hi + 1) << static_cast<unsigned>(*second)) - 1, false, false}, is), is, state);
    case clang::BO_And: {
        // x & 0x80000000U asks for the sign. A mask of all high bits asks whether
        // a number is below the first of them.
        const std::optional<Wide> mask = second ? second : first;
        const Expr *from = second ? lhs : rhs;
        if (!mask || is.bits >= kWidest) return true;
        const Wide bits = *mask < 0 ? *mask + power(is.bits) : *mask, low = bits & -bits;
        if (bits == 0 || bits + low != power(is.bits)) return true;
        if (now.hi == 0 && now.lo == 0) return limitAs(from, tidy({0, low - 1, false, false}, is), is, state);
        if (now.has(0, is) || low != power(is.bits - 1U)) return true;
        return limitAs(from, is.is_signed ? tidy({is.min(), -1, false, false}, is) : tidy({low, is.max(), false, false}, is), is, state);
    }
    default: return true;
    }
}

// apart: from a < b follows that b - a is at least 1 and a - b at most -1.
bool Values::apart(clang::BinaryOperatorKind kind, const Expr *lhs, const Expr *rhs, const Whole &is, State &state) {
    if (!run_) return true;
    for (const bool turned : {false, true}) {
        llvm::FoldingSetNodeID id;
        id.AddInteger(6U);
        id.AddInteger(static_cast<unsigned>(clang::BO_Sub));
        unsigned parts = 0;
        if (!spell(run_->f, turned ? rhs : lhs, id, nullptr, parts) || !spell(run_->f, turned ? lhs : rhs, id, nullptr, parts)) return true;
        const auto it = run_->f.index.find(id);
        const int at = it == run_->f.index.end() ? -1 : run_->slot(it->second);
        if (at < 0 || !(run_->at(static_cast<std::size_t>(at)).type == is)) continue;
        const bool less = turned ? kind == clang::BO_GT || kind == clang::BO_GE : kind == clang::BO_LT || kind == clang::BO_LE;
        const bool equal = kind == clang::BO_LE || kind == clang::BO_GE || kind == clang::BO_EQ;
        Numbers some = all(is);
        some.no_zero = !equal;
        if (kind == clang::BO_EQ) some = only(0);
        else if (kind != clang::BO_NE && !less) some.lo = std::max(some.lo, static_cast<Wide>(0));
        else if (kind != clang::BO_NE && is.is_signed) some.hi = 0; // an unsigned one starts again at the top
        Numbers &known = state.known[static_cast<std::size_t>(at)];
        known = both(known, tidy(some, is), is);
        if (known.none()) return false;
    }
    return true;
}

// shifted: from m < (C >> k) follows that m << k is less than C.
void Values::shifted(const Expr *less, const Expr *more, bool equal, State &state) {
    const auto *right = dyn_cast<BinaryOperator>(operand(more));
    if (!run_ || !right || right->getOpcode() != clang::BO_Shr || of(less, state).lo < 0) return;
    const std::optional<Numbers> from = constant(right->getLHS());
    if (!from || !from->one() || from->lo <= 0) return;
    llvm::FoldingSetNodeID id;
    id.AddInteger(6U);
    id.AddInteger(static_cast<unsigned>(clang::BO_Shl));
    unsigned parts = 0;
    if (!spell(run_->f, less, id, nullptr, parts) || !spell(run_->f, right->getRHS(), id, nullptr, parts)) return;
    const auto it = run_->f.index.find(id);
    const int at = it == run_->f.index.end() ? -1 : run_->slot(it->second);
    if (at < 0) return;
    Numbers &known = state.known[static_cast<std::size_t>(at)];
    const Numbers now = both(known, {0, equal ? from->lo : from->lo - 1, false, false}, run_->at(static_cast<std::size_t>(at)).type);
    if (!now.none()) known = now;
}

// --- the walk ---------------------------------------------------------------------------------

// change gives a name its new value and forgets what the write can reach.
void Values::change(State &state, const void *key, const Place &to, int name, const Numbers &value) const {
    auto [it, fresh] = run_->hit.try_emplace(key);
    if (fresh && !to.type.isNull()) { // a return writes to no place
        for (std::size_t i = 0; i < run_->names.size(); ++i) {
            const std::vector<Place> &reads = run_->at(i).reads;
            if (std::any_of(reads.begin(), reads.end(), [&](const Place &read) { return hits(to, read); })) it->second.push_back(static_cast<int>(i));
        }
    }
    for (const int i : it->second) state.known[static_cast<std::size_t>(i)] = run_->any.known[static_cast<std::size_t>(i)];
    const int at = run_->slot(name);
    if (at >= 0) state.known[static_cast<std::size_t>(at)] = value;
}

// forget: something unknown was called. It can write to all memory but not to
// the locals that nobody else knows.
void Values::forget(States &states) const {
    for (std::size_t i = 0; i < run_->names.size(); ++i) {
        const std::vector<Place> &reads = run_->at(i).reads;
        if (std::none_of(reads.begin(), reads.end(), [](const Place &read) { return read.root == nullptr; })) continue;
        for (State &state : states) state.known[i] = run_->any.known[i];
    }
}

void Values::assign(States &states, const void *key, const Place &to, int name, const Expr *value) {
    if (run_->slot(name) < 0) {
        for (State &state : states) change(state, key, to, -1, {});
        return;
    }
    const Whole is = run_->f.names[static_cast<std::size_t>(name)].type;
    const Expr *from = operand(value);
    States out;
    const auto *which = dyn_cast<clang::ConditionalOperator>(from);
    if (which || truth(from)) {
        // Each side stays a way of its own: 'bad' is true where d is -1.
        Split ways = split(which ? which->getCond() : from, std::move(states));
        for (const bool yes : {true, false}) {
            States &some = yes ? ways.yes : ways.no;
            if (which) {
                if (!some.empty()) assign(some, key, to, name, yes ? which->getTrueExpr() : which->getFalseExpr());
            } else {
                for (State &state : some) change(state, key, to, name, converted(only(yes ? 1 : 0), {machine_.int_bits, true, false}, is));
            }
            out.insert(out.end(), some.begin(), some.end());
        }
        trim(out);
        states = std::move(out);
        return;
    }
    for (State &state : states) {
        const Numbers next = type(from).bits == 0 ? all(is) : converted(of(from, state), type(from), is);
        change(state, key, to, name, next);
    }
}

void Values::step(States &states, const Stmt *stmt) {
    fuel_ = kFuel;
    if (const auto *op = dyn_cast<BinaryOperator>(stmt); op && op->isAssignmentOp()) {
        const Place to = placeOf(run_->f, op->getLHS());
        const int name = nameOf(run_->f, op->getLHS());
        if (op->getOpcode() == clang::BO_Assign) return assign(states, op, to, name, op->getRHS());
        const Whole is = type(op->getLHS());
        const bool counts = is.bits != 0 && type(op->getRHS()).bits != 0;
        for (State &state : states) {
            Whole in = common(is, type(op->getRHS()));
            if (op->isShiftAssignOp()) in = promoted(is);
            change(state, op, to, name, counts ? converted(binary(op->getOpcode(), op->getLHS(), op->getRHS(), state), in, is) : all(is));
        }
        return;
    }
    if (const auto *un = dyn_cast<UnaryOperator>(stmt); un && un->isIncrementDecrementOp()) {
        const Place to = placeOf(run_->f, un->getSubExpr());
        const Whole is = type(un->getSubExpr());
        const Wide by = un->isIncrementOp() ? 1 : -1;
        for (State &state : states) {
            const Numbers now = of(un->getSubExpr(), state);
            change(state, un, to, nameOf(run_->f, un->getSubExpr()), is.bits == 1 ? all(is) : fit(now.lo + by, now.hi + by, is));
        }
        return;
    }
    if (const auto *decl = dyn_cast<clang::DeclStmt>(stmt)) {
        for (const clang::Decl *one : decl->decls()) {
            const auto *var = dyn_cast<VarDecl>(one);
            if (!var || var->hasGlobalStorage()) continue;
            const auto renamed = [&](const VarDecl *by) { // it names something else now
                for (std::size_t i = 0; i < run_->names.size(); ++i) {
                    const std::vector<Place> &reads = run_->at(i).reads;
                    if (std::none_of(reads.begin(), reads.end(), [&](const Place &read) { return read.by == by; })) continue;
                    for (State &state : states) state.known[i] = run_->any.known[i];
                }
            };
            if (const auto *many = dyn_cast<clang::DecompositionDecl>(var)) {
                for (const clang::BindingDecl *part : many->bindings()) {
                    if (part->getHoldingVar()) renamed(part->getHoldingVar()->getCanonicalDecl());
                }
            }
            if (var->getType()->isReferenceType() || !var->getType()->isScalarType()) renamed(var->getCanonicalDecl());
            if (var->getType()->isReferenceType()) continue;
            Place to;
            to.type = var->getType();
            to.whole = true;
            if (run_->f.shown.count(var->getCanonicalDecl()) == 0 || isFixed(var)) to.root = var->getCanonicalDecl();
            llvm::FoldingSetNodeID id;
            id.AddInteger(1U);
            id.AddPointer(var->getCanonicalDecl());
            const auto it = run_->f.index.find(id);
            const int name = it == run_->f.index.end() ? -1 : it->second;
            if (var->getInit() && isNumber(var->getType())) {
                assign(states, var, to, name, var->getInit());
                continue;
            }
            for (State &state : states) change(state, var, to, name, all(type(var->getType())));
        }
        return;
    }
    if (const auto *back = dyn_cast<clang::ReturnStmt>(stmt)) {
        if (back->getRetValue()) assign(states, back, Place{}, run_->f.result, back->getRetValue());
        return;
    }
    if (const auto *copy = plainCopy(stmt)) return assign(states, copy, placeOf(run_->f, copy->getArg(0)), -1, copy->getArg(1));
    if (isa<CallExpr>(stmt)) return call(states, dyn_cast<CallExpr>(stmt));
    if (isa<clang::CXXThrowExpr>(stmt)) return states.clear(); // the handlers start with nothing
    if (copyMade(stmt)) return;
    if (isa<clang::AsmStmt, clang::CXXNewExpr, clang::CXXDeleteExpr, clang::CXXConstructExpr>(stmt)) forget(states);
}

void Values::call(States &states, const CallExpr *call) {
    const Called to = called(call);
    const FunctionDecl *const fd = to.fd, *const body = to.body;
    const llvm::StringRef name = fd && fd->getIdentifier() ? fd->getName() : "";
    // Each of these comes back only when its argument is true.
    if (!body && call->getNumArgs() == 1 && (name == "t_assert" || name == "t_hot_assert" || name == "t_assume" || name == "__CPROVER_assume")) {
        states = split(call->getArg(0), std::move(states)).yes;
        return;
    }
    if (!comesBack(to)) return states.clear();
    const int self = slot(call);
    const auto said = run_->f.arguments.find(call);
    const bool matters = self >= 0 || (said != run_->f.arguments.end() && std::any_of(said->second.begin(), said->second.end(), [&](int one) {
                             return run_->slot(one) >= 0;
                         }));
    const bool still = quiet(call);
    const unsigned count = call->getNumArgs() - std::min(call->getNumArgs(), to.first);
    const auto argument = [&](unsigned i) { return call->getArg(i + to.first); };
    States out;
    for (const State &state : states) {
        const std::vector<Outcome> *ends = nullptr;
        if (body && matters) {
            std::vector<Numbers> given;
            for (unsigned i = 0; i < count && i < body->getNumParams(); ++i) {
                const Whole into = type(body->getParamDecl(i)->getType().getNonReferenceType()), from = type(argument(i));
                given.push_back(into.bits == 0 ? Numbers{0, 0, false, false} : converted(of(argument(i), state), from, into));
            }
            ends = follow(body, std::move(given));
        }
        if (!ends) {
            States one{state};
            if (!still) forget(one);
            if (self >= 0) one[0].known[static_cast<std::size_t>(self)] = answer(call, type(call));
            out.push_back(std::move(one[0]));
            continue;
        }
        for (const Outcome &end : *ends) {
            States one{state};
            bool open = true;
            for (unsigned i = 0; open && i < end.given.size(); ++i) {
                const Whole into = type(body->getParamDecl(i)->getType().getNonReferenceType());
                if (into.bits != 0 && type(argument(i)).bits != 0) open = limitAs(argument(i), end.given[i], into, one[0]);
            }
            if (!open) continue;
            if (!still) forget(one);
            if (self >= 0) one[0].known[static_cast<std::size_t>(self)] = end.value;
            out.push_back(std::move(one[0]));
        }
    }
    trim(out);
    states = std::move(out);
}

// follow walks through a function that is called with these arguments, and says
// how it can end: ok(n, d) returns 1 only when d is not -1. Null when it does not
// follow the call.
const std::vector<Values::Outcome> *Values::follow(const FunctionDecl *fd, std::vector<Numbers> given) {
    if (followed_.count(fd) || followed_.size() >= kDepth || fd->isVariadic() || given.size() != fd->getNumParams()) return nullptr;
    Function &f = function(fd);
    if (!f.cfg || f.cfg->getNumBlockIDs() > kCallee) return nullptr;
    auto &all_ends = outcomes_[fd];
    const auto key = [](const std::vector<Numbers> &numbers) {
        std::vector<Wide> out;
        for (const Numbers &n : numbers) out.insert(out.end(), {n.lo, n.hi, n.no_zero ? 1 : 0, n.no_ones ? 1 : 0});
        return out;
    };
    auto it = all_ends.find(key(given));
    if (it == all_ends.end() && all_ends.size() >= kGiven) {
        for (std::size_t i = 0; i < given.size(); ++i) given[i] = all(type(fd->getParamDecl(static_cast<unsigned>(i))->getType().getNonReferenceType()));
        it = all_ends.find(key(given));
    }
    if (it != all_ends.end()) return it->second ? &*it->second : nullptr;
    std::set<int> names{f.result};
    std::vector<int> params;
    for (const clang::ParmVarDecl *param : fd->parameters()) {
        llvm::FoldingSetNodeID id;
        id.AddInteger(1U);
        id.AddPointer(param->getCanonicalDecl());
        const auto at = f.index.find(id);
        params.push_back(at == f.index.end() || type(param->getType().getNonReferenceType()).bits == 0 ? -1 : at->second);
        if (params.back() >= 0) names.insert(params.back());
    }
    Run run(f, relevant(f, std::move(names), true));
    for (std::size_t i = 0; i < params.size(); ++i) {
        const int at = run.slot(params[i]);
        if (at >= 0) run.start.known[static_cast<std::size_t>(at)] = given[i];
    }
    followed_.insert(fd);
    States ends;
    const Found found = walk(run, nullptr, nullptr, &ends);
    followed_.erase(fd);
    auto &kept = all_ends[key(given)];
    if (found == Found::UNKNOWN) return nullptr;
    kept.emplace();
    for (const State &end : ends) {
        Outcome one;
        for (std::size_t i = 0; i < params.size(); ++i) {
            const clang::ParmVarDecl *param = fd->getParamDecl(static_cast<unsigned>(i));
            const int at = run.slot(params[i]);
            const bool same = f.written.count(param->getCanonicalDecl()) == 0 && f.shown.count(param->getCanonicalDecl()) == 0;
            one.given.push_back(at >= 0 && same ? end.known[static_cast<std::size_t>(at)] : all(type(param->getType().getNonReferenceType())));
        }
        one.value = end.known[static_cast<std::size_t>(run.slot(f.result))];
        const auto again = std::find_if(kept->begin(), kept->end(), [&](const Outcome &o) { return o.given == one.given && o.value == one.value; });
        if (again != kept->end()) continue;
        if (kept->size() < kEnds) {
            kept->push_back(std::move(one));
            continue;
        }
        Outcome &last = kept->back();
        for (std::size_t i = 0; i < one.given.size(); ++i) last.given[i] = either(last.given[i], one.given[i]);
        last.value = either(last.value, one.value);
    }
    return &*kept;
}

// covers says whether one state allows all that another one does.
bool Values::covers(const State &wide, const State &narrow) {
    for (std::size_t i = 0; i < wide.known.size(); ++i) {
        if (!narrow.known[i].within(wide.known[i])) return false;
    }
    return true;
}

// Door is a block of the graph and the ways in which it is entered. Ways that
// agree on what the question asks about share a bin. A bin that is full keeps
// one way that stands for all of them: a counter in a loop ends there, and what
// is known of the divisor stays. When there are too many bins, one way stands
// for everything.
struct Values::Door {
    struct Bin {
        States ways;
        std::size_t done = 0; // those that have been walked on
        bool full = false;    // the last one stands for all
    };
    std::vector<Bin> bins;
    bool full = false; // the last bin stands for all
};

// widen lets a number grow in a few steps only: up to the next one that a
// condition compares with, and then to the end of its type.
void Values::widen(const Run &run, State &old, const State &next) {
    const std::vector<Wide> &marks = run.f.marks;
    for (std::size_t i = 0; i < old.known.size(); ++i) {
        const Whole &is = run.at(i).type;
        Numbers now = either(old.known[i], next.known[i]);
        if (now.lo < old.known[i].lo) {
            const auto at = std::upper_bound(marks.begin(), marks.end(), now.lo);
            now.lo = at == marks.begin() ? is.min() : std::max(is.min(), *std::prev(at));
        }
        if (now.hi > old.known[i].hi) {
            const auto at = std::lower_bound(marks.begin(), marks.end(), now.hi);
            now.hi = at == marks.end() ? is.max() : std::min(is.max(), *at);
        }
        old.known[i] = now;
    }
}

bool Values::enter(const Run &run, Door &door, State state, const std::vector<std::size_t> &asked) {
    const auto alike = [&](const Door::Bin &bin) {
        return std::all_of(asked.begin(), asked.end(), [&](std::size_t i) { return bin.ways.back().known[i] == state.known[i]; });
    };
    const auto add = [&](Door::Bin &bin, std::size_t most) {
        if (std::any_of(bin.ways.begin(), bin.ways.end(), [&](const State &way) { return covers(way, state); })) return false;
        if (bin.full) {
            widen(run, bin.ways.back(), state);
            bin.done = std::min(bin.done, bin.ways.size() - 1U);
            return true;
        }
        if (bin.ways.size() >= most) {
            for (const State &way : bin.ways) join(state, way);
            bin.full = true;
        }
        bin.ways.push_back(std::move(state));
        return true;
    };
    if (door.full) return add(door.bins.back(), 1);
    for (Door::Bin &bin : door.bins) {
        if (alike(bin)) return add(bin, kInBin);
    }
    if (door.bins.size() >= kBins) {
        for (const Door::Bin &bin : door.bins) {
            for (const State &way : bin.ways) join(state, way);
        }
        door.full = true;
    }
    door.bins.emplace_back();
    door.bins.back().full = door.full;
    door.bins.back().ways.push_back(std::move(state));
    return true;
}

// leave gives the states at the end of a block to the blocks behind it.
void Values::leave(const clang::CFGBlock &block, States states, const std::function<void(const clang::CFGBlock *, States)> &enter) {
    std::vector<const clang::CFGBlock *> next;
    // The temporary objects of a condition end with it. After the left side of
    // && and || the condition goes on in one of the two directions.
    const Stmt *const last = block.getTerminatorStmt();
    const auto *joins = dyn_cast_or_null<BinaryOperator>(last);
    const auto around = run_->f.within.find(last);
    const Expr *const whole = around != run_->f.within.end() ? around->second : wholeCondition(last);
    const bool drip = whole && !run_->f.drops.empty() && drips(whole);
    const auto to = [&](const clang::CFGBlock *one, States some) {
        const bool on = joins && next.size() == 2U && one == next[joins->getOpcode() == clang::BO_LAnd ? 0U : 1U];
        if (drip && !on) forget(some);
        enter(one, std::move(some));
    };
    for (const clang::CFGBlock::AdjacentBlock &one : block.succs()) {
        next.push_back(one.getReachableBlock() ? one.getReachableBlock() : one.getPossiblyUnreachableBlock());
    }
    fuel_ = kFuel;
    const Expr *cond = lastCondition(block);
    const auto *asks = dyn_cast_or_null<clang::IfStmt>(block.getTerminatorStmt());
    if (asks && asks->isConsteval()) cond = nullptr; // it has no condition
    if (llvm::isa_and_nonnull<clang::AsmStmt>(block.getTerminatorStmt())) forget(states); // asm goto
    const auto *many = dyn_cast_or_null<clang::SwitchStmt>(block.getTerminatorStmt());
    if (many && cond) {
        const Whole was = type(cond), is = promoted(was);
        const auto label = [&](const Expr *expr) -> std::optional<Wide> { // case -1: of an unsigned number is its greatest one
            const std::optional<Numbers> number = expr ? constant(expr) : std::nullopt;
            const Numbers out = number && number->one() ? converted(*number, type(expr), is) : all(is);
            return out.one() ? std::optional<Wide>(out.lo) : std::nullopt;
        };
        for (const clang::CFGBlock *one : next) {
            if (!one) continue;
            const auto *with = dyn_cast_or_null<clang::CaseStmt>(one->getLabel());
            States some;
            for (State state : states) {
                bool open = true;
                if (was.bits != 0 && with) {
                    const auto from = label(with->getLHS()), upto = with->getRHS() ? label(with->getRHS()) : from;
                    if (from && upto && *from <= *upto) open = limitAs(cond, tidy({*from, *upto, false, false}, is), is, state);
                } else if (was.bits != 0) {
                    std::vector<std::pair<Wide, Wide>> taken; // case 1 ... 5: is one of GNU
                    for (const clang::SwitchCase *other = many->getSwitchCaseList(); other; other = other->getNextSwitchCase()) {
                        const auto *value = dyn_cast<clang::CaseStmt>(other);
                        const auto first = value ? label(value->getLHS()) : std::nullopt;
                        const auto last = value && value->getRHS() ? label(value->getRHS()) : first;
                        if (first && last && *first <= *last) taken.emplace_back(*first, *last);
                    }
                    std::sort(taken.begin(), taken.end());
                    Numbers rest = converted(of(cond, state), was, is);
                    for (const auto &[first, last] : taken) {
                        if (first <= 0 && last >= 0) rest.no_zero = true;
                        if (first <= is.ones() && last >= is.ones()) rest.no_ones = true;
                        if (first <= rest.lo && last >= rest.lo) rest.lo = last + 1;
                    }
                    for (auto at = taken.rbegin(); at != taken.rend(); ++at) {
                        if (at->first <= rest.hi && at->second >= rest.hi) rest.hi = at->first - 1;
                    }
                    open = !rest.none() && limitAs(cond, tidy(rest, is), is, state);
                }
                if (open) some.push_back(std::move(state));
            }
            to(one, std::move(some));
        }
        return;
    }
    if (cond && next.size() == 2U) {
        Split ways = split(cond, std::move(states));
        if (next[0]) to(next[0], std::move(ways.yes));
        if (next[1]) to(next[1], std::move(ways.no));
        return;
    }
    for (const clang::CFGBlock *one : next) {
        if (one) to(one, states);
    }
}

// walk follows every way through a function. With a question it stops at the
// first yes, and without one it collects the ways that come back.
Values::Found Values::walk(Run &run, const Stmt *at, const Question *question, States *ends) {
    struct Inside { // the walk around this one goes on afterwards
        Run *&now;
        Run *const outer;
        ~Inside() { now = outer; }
    } const inside{run_, std::exchange(run_, &run)};
    const clang::CFG &cfg = *run.f.cfg;
    std::vector<Door> doors(cfg.getNumBlockIDs());
    std::vector<const clang::CFGBlock *> blocks(cfg.getNumBlockIDs());
    for (const clang::CFGBlock *block : cfg) blocks[block->getBlockID()] = block;
    std::set<unsigned, std::greater<unsigned>> open; // the graph counts from its end
    std::vector<std::size_t> asked;
    for (std::size_t i = 0; i < run.names.size(); ++i) {
        if (question && question->keys.count(run.names[i])) asked.push_back(i);
    }
    const auto to = [&](const clang::CFGBlock *block, States states) {
        for (State &state : states) {
            if (enter(run, doors[block->getBlockID()], std::move(state), asked)) open.insert(block->getBlockID());
        }
    };
    to(&cfg.getEntry(), {run.start});
    for (const clang::CFGBlock *block : cfg) {
        if (llvm::isa_and_nonnull<clang::CXXTryStmt>(block->getTerminatorStmt())) to(block, {run.any}); // any call can lead to a handler
    }
    while (!open.empty()) {
        const clang::CFGBlock &block = *blocks[*open.begin()];
        open.erase(open.begin());
        Door &door = doors[block.getBlockID()];
        States fresh;
        for (Door::Bin &bin : door.bins) {
            fresh.insert(fresh.end(), bin.ways.begin() + static_cast<std::ptrdiff_t>(bin.done), bin.ways.end());
            bin.done = bin.ways.size();
        }
        if (&block == &cfg.getExit()) {
            if (ends) ends->insert(ends->end(), fresh.begin(), fresh.end());
            continue;
        }
        for (State &state : fresh) {
            States states{std::move(state)};
            for (const clang::CFGElement &element : block) {
                const auto one = element.getAs<clang::CFGStmt>();
                if (!one) {
                    const auto drop = element.getAs<clang::CFGImplicitDtor>();
                    const auto *fd = drop ? drop->getDestructorDecl(const_cast<clang::ASTContext &>(ast_)) : nullptr;
                    if (fd && !fd->isTrivial()) {
                        const Called ended = dropped(fd);
                        if (!comesBack(ended)) states.clear();
                        if (!quiet(ended)) forget(states);
                    }
                    if (element.getAs<clang::CFGCleanupFunction>()) forget(states);
                    if (states.empty()) break;
                    continue;
                }
                if (one->getStmt() == at) {
                    for (const State &way : states) {
                        fuel_ = kFuel;
                        if (question->ask(way)) return Found::YES;
                    }
                }
                step(states, one->getStmt());
                if (!run.f.drops.empty() && drips(one->getStmt())) forget(states);
                const std::size_t cost = states.size() * (run.names.size() / 8U + 1U);
                if (steps_ <= cost) return Found::UNKNOWN;
                steps_ -= cost;
                if (states.empty()) break;
            }
            if (!states.empty() && !block.hasNoReturnElement()) leave(block, std::move(states), to);
        }
    }
    return Found::NO;
}

bool Values::possible(const Asked &asked) {
    Run *const outer = std::exchange(run_, nullptr);
    fuel_ = kFuel;
    steps_ = kSteps;
    const bool out = asked(State{});
    run_ = outer;
    return out;
}

bool Values::possible(const FunctionDecl *fd, const Stmt *at, const std::vector<const Expr *> &about, const Asked &asked) {
    if (!possible(asked)) return false; // the types alone rule it out
    Function &f = function(fd);
    if (!f.cfg) return true;
    Question question{asked, {}, {}};
    for (const Expr *expr : about) {
        namesIn(f, expr, question.names);
        keysIn(f, expr, question.keys);
    }
    // More names cost more. Most guards speak of the operands alone.
    std::set<int> before;
    for (int round = 0; round < 3; ++round) {
        const std::set<int> names = round == 0 ? question.names : relevant(f, question.names, round == 2);
        if (round != 0 && names == before) continue;
        before = names;
        Run run(f, names);
        steps_ = f.spent >= kAllSteps ? 0 : kSteps;
        const Found found = walk(run, at, &question, nullptr);
        f.spent += kSteps - steps_;
        if (found == Found::NO) return false;
    }
    return true;
}

void Values::statements(const FunctionDecl *fd, const std::function<void(const Stmt *)> &each) {
    const Function &f = function(fd);
    if (!f.cfg) return inside(fd->getBody(), each);
    std::set<const Stmt *> unused; // the graph holds the operand of noexcept() too
    const std::function<void(const Stmt *, bool)> gather = [&](const Stmt *stmt, bool in) {
        if (!stmt) return;
        const auto *type = dyn_cast<clang::CXXTypeidExpr>(stmt);
        if (in) unused.insert(stmt);
        in = in || isa<clang::CXXNoexceptExpr, clang::RequiresExpr>(stmt) || (type && !type->isPotentiallyEvaluated());
        for (const Stmt *child : stmt->children()) gather(child, in);
    };
    gather(fd->getBody(), false);
    for (const clang::CFGBlock *block : *f.cfg) {
        for (const clang::CFGElement &element : *block) {
            const auto one = element.getAs<clang::CFGStmt>();
            if (one && !unused.count(one->getStmt())) each(one->getStmt());
        }
    }
}

} // namespace tartarus

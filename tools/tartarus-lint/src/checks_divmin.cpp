// T-L1-DIV-INT-MIN (CP 9.19). A signed type has one negative number more than it
// has positive ones: the smallest one has no counterpart. So MIN / -1, MIN % -1,
// -MIN and abs(MIN) overflow. C does not say what happens then, a PC stops the
// program at the division, and a test sees it only when it uses those numbers.
//
// The check asks which numbers can arrive (values.h) and is silent only where
// one of the two that make the fault is ruled out: by the type, by a condition
// on the way, or by where the number comes from. Each function stands for
// itself: a helper that needs a caller to be careful says so with t_assert().

#include "checks_divmin.h"

#include <map>
#include <memory>
#include <set>
#include <string>
#include <unordered_map>
#include <utility>
#include <vector>

#include "checks_misra25.h"
#include "checks_state.h"
#include "clang/AST/DeclCXX.h"
#include "clang/AST/ExprCXX.h"
#include "clang/AST/ParentMapContext.h"
#include "clang/AST/RecursiveASTVisitor.h"
#include "clang/Basic/Builtins.h"
#include "clang/Lex/Lexer.h"
#include "llvm/ADT/APInt.h"
#include "llvm/ADT/StringExtras.h"
#include "llvm/Support/Casting.h"
#include "llvm/Support/Path.h"
#include "values.h"

namespace tartarus {

using clang::BinaryOperator;
using clang::CallExpr;
using clang::Expr;
using clang::FunctionDecl;
using clang::Stmt;
using clang::UnaryOperator;
using llvm::cast;
using llvm::dyn_cast;
using llvm::dyn_cast_or_null;
using llvm::isa;

namespace {

const char *const kRule = "T-L1-DIV-INT-MIN";

// Computer is a kind that a tier runs on. The first of a tier is the PC that the
// check runs on, and a finding on another one names it.
struct Computer {
    Machine machine;
    const char *where;
};

const std::vector<Computer> &computersOf(const LintConfig &cfg) {
    static const Computer kPc{{32, 64, 64}, ""};
    static const std::vector<Computer> kPortable{kPc,
                                                 {{32, 32, 32}, " on a computer whose long has 32 bits"},
                                                 {{16, 32, 16}, " on a computer whose int has 16 bits"}};
    static const std::vector<Computer> kStrict{kPc, {{32, 32, 64}, " on a computer whose long has 32 bits (Windows)"}};
    static const std::vector<Computer> kLinux{kPc}, kKernel{{{32, 64, 64, true}, ""}};
    const std::string tier = normalizeComplianceTier(cfg.compliance);
    if (tier == "tier0") return kPortable;
    if (cfg.compliance == "gnu11_kernel") return kKernel;
    return tier == "tier2" || cfg.compliance.find("strict") != std::string::npos ? kStrict : kLinux;
}

enum class Kind { DIVISION, REMAINDER, BOTH, NEGATION, PRODUCT, ABSOLUTE, GREATEST };

// Place is an operation that can meet the smallest number: 'number' is what may
// be that one, and 'by' is what it is divided by or multiplied with.
struct Place {
    Kind kind;
    const Expr *at;
    const Expr *number;
    const Expr *by = nullptr;
    clang::QualType type = {}; // a parameter's, which the number is converted to
};

// The functions and the values outside of functions that the slice's files hold,
// each instance of a template too.
class Units : public clang::RecursiveASTVisitor<Units> {
  public:
    std::vector<const FunctionDecl *> functions;
    std::vector<const Expr *> values;

    static constexpr bool shouldVisitTemplateInstantiations() { return true; }
    static constexpr bool shouldVisitImplicitCode() { return true; }

    bool VisitFunctionDecl(FunctionDecl *fd) {
        if (fd->doesThisDeclarationHaveABody() && !fd->isDependentContext() && seen_.insert(fd).second) functions.push_back(fd);
        return true;
    }
    bool VisitLambdaExpr(clang::LambdaExpr *lambda) { return VisitFunctionDecl(lambda->getCallOperator()); }
    bool VisitVarDecl(clang::VarDecl *var) {
        const auto *param = dyn_cast<clang::ParmVarDecl>(var);
        if (param && (param->hasUnparsedDefaultArg() || param->hasUninstantiatedDefaultArg())) return true;
        const Expr *init = param ? param->getDefaultArg() : var->hasGlobalStorage() && !var->isStaticLocal() ? var->getInit() : nullptr;
        if (init && !init->isValueDependent()) values.push_back(init);
        return true;
    }
    bool VisitFieldDecl(clang::FieldDecl *field) {
        const Expr *init = field->hasInClassInitializer() ? field->getInClassInitializer() : nullptr;
        if (init && !init->isValueDependent()) values.push_back(init);
        return true;
    }

  private:
    std::set<const FunctionDecl *> seen_;
};

class DivIntMin {
  public:
    explicit DivIntMin(Misra25Ctx &ctx) : ctx_(ctx) {}

    void run() {
        Units units;
        for (clang::Decl *decl : ctx_.ast.getTranslationUnitDecl()->decls()) {
            if (ctx_.locInSlice(decl->getLocation()) || isa<clang::LinkageSpecDecl>(decl)) units.TraverseDecl(decl);
        }
        const Values::Slice slice{
            [](const FunctionDecl *fd) -> const FunctionDecl * {
                const FunctionDecl *body = fd->getDefinition();
                if (!body || !body->hasBody() || body->isDependentContext()) return nullptr;
                // The linker can put another function in the place of a weak one, and a coroutine comes back before its end.
                const bool weak = std::any_of(body->redecls_begin(), body->redecls_end(), [](const FunctionDecl *one) { return one->isWeak(); });
                return weak || isa<clang::CoroutineBodyStmt>(body->getBody()) ? nullptr : body;
            },
            [this](const FunctionDecl *fd) {
                const auto [at, fresh] = foreign_.emplace(fd, false);
                if (fresh) at->second = foreign(fd);
                return at->second;
            },
        };
        for (const Computer &computer : computersOf(ctx_.cfg)) {
            Values values(ctx_.ast, computer.machine, slice);
            here_ = &computer == &computersOf(ctx_.cfg).front();
            const auto judge = [&](const FunctionDecl *fd, const Stmt *stmt) {
                for (const Place &place : placesOf(stmt)) look(values, computer, fd, place);
            };
            for (const FunctionDecl *fd : units.functions) values.statements(fd, [&](const Stmt *stmt) { judge(fd, stmt); });
            for (const Expr *value : units.values) Values::inside(value, [&](const Stmt *stmt) { judge(nullptr, stmt); });
        }
    }

  private:
    Misra25Ctx &ctx_;
    bool here_ = true; // the computer that the check runs on
    std::set<std::pair<clang::SourceLocation, Kind>> said_;
    std::unordered_map<const FunctionDecl *, bool> foreign_; // paths are slow to compare

    // foreign: the C library's, or the runtime's (t_nondet_u32), whose headers
    // lie outside of the slice.
    bool foreign(const FunctionDecl *fd) const {
        if (ownerOf(fd, ctx_.cfg) == Owner::SYSTEM) return true;
        if (fd->hasBody()) return false; // the slice can define what such a header declares
        const clang::SourceManager &sm = ctx_.ast.getSourceManager();
        const llvm::StringRef path = sm.getFilename(sm.getExpansionLoc(fd->getFirstDecl()->getLocation()));
        if (path.empty() || isPathInSlice(path.str(), ctx_.cfg)) return false;
        const llvm::StringRef file = llvm::sys::path::filename(path);
        return file == "tartarus.h" || file == "tartarus_cprover.h" || file == "tartarus_wire.h";
    }

    static bool isZero(const Expr *expr, const clang::ASTContext &ast) {
        Expr::EvalResult result;
        return !expr->isValueDependent() && expr->EvaluateAsInt(result, ast) && result.Val.getInt().isZero();
    }

    static bool isNumber(const Expr *expr) {
        const auto *atomic = expr->getType()->getAs<clang::AtomicType>();
        return (atomic ? atomic->getValueType() : expr->getType())->isIntegralOrEnumerationType();
    }

    std::vector<Place> placesOf(const Stmt *stmt) const {
        const auto *expr = dyn_cast<Expr>(stmt);
        if (!expr || expr->isValueDependent() || !ctx_.locInSlice(expr->getExprLoc())) return {};
        if (const auto *op = dyn_cast<BinaryOperator>(expr)) {
            const Expr *lhs = op->getLHS(), *rhs = op->getRHS();
            switch (op->getOpcode()) {
            case clang::BO_Div: case clang::BO_DivAssign: return {{Kind::DIVISION, op, lhs, rhs}};
            case clang::BO_Rem: case clang::BO_RemAssign: return {{Kind::REMAINDER, op, lhs, rhs}};
            case clang::BO_Mul: case clang::BO_MulAssign: return {{Kind::PRODUCT, op, lhs, rhs}, {Kind::PRODUCT, op, rhs, lhs}};
            case clang::BO_Sub:
                if (isZero(lhs, ctx_.ast)) return {{Kind::NEGATION, op, rhs}};
                return {};
            case clang::BO_Add: // ~x + 1
                for (const auto &[one, other] : {std::make_pair(lhs, rhs), std::make_pair(rhs, lhs)}) {
                    const auto *flip = dyn_cast<UnaryOperator>(Values::operand(one));
                    Expr::EvalResult result;
                    if (flip && flip->getOpcode() == clang::UO_Not && other->EvaluateAsInt(result, ctx_.ast) && result.Val.getInt() == 1) {
                        return {{Kind::NEGATION, op, flip->getSubExpr()}};
                    }
                }
                return {};
            default: return {};
            }
        }
        if (const auto *un = dyn_cast<UnaryOperator>(expr)) {
            if (un->getOpcode() == clang::UO_Minus) return {{Kind::NEGATION, un, un->getSubExpr()}};
            return {};
        }
        const auto *call = dyn_cast<CallExpr>(expr);
        const FunctionDecl *fd = call ? call->getDirectCallee() : nullptr;
        return fd ? placesOf(call, fd) : std::vector<Place>{};
    }

    // The functions of the C and C++ libraries that do the same.
    std::vector<Place> placesOf(const CallExpr *call, const FunctionDecl *fd) const {
        const auto *method = dyn_cast<clang::CXXMethodDecl>(fd);
        if (method && isa<clang::CXXOperatorCallExpr>(call) && method->getParent()->isInStdNamespace() && method->getParent()->getIdentifier()) {
            const llvm::StringRef name = method->getParent()->getName(); // std::divides<int>()(n, d)
            const unsigned count = call->getNumArgs();
            const auto type = [&](unsigned i) { return fd->getParamDecl(i)->getType().getNonReferenceType(); };
            if (name == "negate" && count == 2U) return {{Kind::NEGATION, call, call->getArg(1), nullptr, type(0)}};
            if (count != 3U) return {};
            if (name == "divides") return {{Kind::DIVISION, call, call->getArg(1), call->getArg(2), type(0)}};
            if (name == "modulus") return {{Kind::REMAINDER, call, call->getArg(1), call->getArg(2), type(0)}};
            return {};
        }
        if (method || !fd->getIdentifier() || fd->getNumParams() == 0U || call->getNumArgs() != fd->getNumParams()) return {};
        if (fd->getBuiltinID() == 0U && ownerOf(fd, ctx_.cfg) == Owner::SLICE) return {};
        if (fd->getBuiltinID() != 0U && fd->hasBody()) return {}; // the slice's own abs() is judged by its body
        static const std::map<std::string, Kind> kNames{
            {"abs", Kind::ABSOLUTE},           {"labs", Kind::ABSOLUTE},           {"llabs", Kind::ABSOLUTE},           {"imaxabs", Kind::ABSOLUTE},
            {"__builtin_abs", Kind::ABSOLUTE}, {"__builtin_labs", Kind::ABSOLUTE}, {"__builtin_llabs", Kind::ABSOLUTE}, {"div", Kind::BOTH},
            {"ldiv", Kind::BOTH},              {"lldiv", Kind::BOTH},              {"imaxdiv", Kind::BOTH},             {"gcd", Kind::GREATEST},
            {"lcm", Kind::GREATEST},
        };
        const auto it = kNames.find(fd->getNameAsString());
        if (it == kNames.end()) return {};
        const auto type = [&](unsigned i) { return fd->getParamDecl(i)->getType().getNonReferenceType(); };
        if (it->second == Kind::ABSOLUTE) return {{Kind::ABSOLUTE, call, call->getArg(0), nullptr, type(0)}};
        if (fd->getNumParams() != 2U) return {};
        if (it->second == Kind::BOTH) return {{Kind::BOTH, call, call->getArg(0), call->getArg(1), type(0)}};
        if (!fd->isInStdNamespace()) return {}; // both are worked out in the type of the result
        return {{Kind::GREATEST, call, call->getArg(0), nullptr, call->getType()}, {Kind::GREATEST, call, call->getArg(1), nullptr, call->getType()}};
    }

    void look(Values &values, const Computer &computer, const FunctionDecl *fd, const Place &place) {
        if (!isNumber(place.number) || (place.by && !isNumber(place.by))) return;
        const clang::SourceLocation loc = ctx_.ast.getSourceManager().getExpansionLoc(place.at->getExprLoc());
        if (said_.count({loc, place.kind})) return;
        const Whole number = values.type(place.number), by = place.by ? values.type(place.by) : Whole{};
        const Whole is = !place.type.isNull() ? values.type(place.type) : place.by ? values.common(number, by) : values.promoted(number);
        if (!is.is_signed) return;
        const auto asked = [&](const Values::State &state) {
            if (place.by) {
                const Numbers with = Values::converted(values.of(place.by, state), by, is);
                if (!with.has(-1, is)) return false;
                // x * n is a product like any other, and x * sign is not.
                if (place.kind == Kind::PRODUCT && (with.lo < -1 || with.hi > 1)) return false;
            }
            return Values::converted(values.of(place.number, state), number, is).has(is.min(), is);
        };
        std::vector<const Expr *> about{place.number};
        if (place.by) about.push_back(place.by);
        if (fd ? !values.possible(fd, place.at, about, asked) : !values.possible(asked)) return;
        // What the compilers refuse here needs no second word about other computers.
        if ((here_ && compilersSay(place)) || othersSay(place) || widenedLate(values, place, is)) {
            if (here_) said_.insert({loc, place.kind});
            return;
        }
        said_.insert({loc, place.kind});
        say(place, computer, is);
    }

    // compilersSay: GCC and Clang work out a constant and refuse one that
    // overflows, with the numbers of the computer that the check runs on.
    bool compilersSay(const Place &place) const {
        if (isa<CallExpr>(place.at)) return false;
        const auto fixed = [&](const Expr *expr) {
            if (place.kind == Kind::DIVISION || place.kind == Kind::REMAINDER) return expr->isIntegerConstantExpr(ctx_.ast);
            Expr::EvalResult result;
            return expr->EvaluateAsInt(result, ctx_.ast);
        };
        return fixed(place.number) && (!place.by || fixed(place.by));
    }

    // misra says whether the rules of MISRA C judge this place: not in C23 and
    // C++, and not in tests and proofs.
    bool misra(const Place &place) const {
        const bool c = ctx_.dialect == "c89" || ctx_.dialect == "c99" || ctx_.dialect == "c11" || ctx_.dialect == "c17";
        return c && ctx_.locInSlice(place.at->getExprLoc(), true);
    }

    // othersSay: another rule names the same place for the same reason.
    bool othersSay(const Place &place) const {
        const clang::SourceManager &sm = ctx_.ast.getSourceManager();
        const auto *op = dyn_cast<BinaryOperator>(place.at);
        if (!op) return false;
        // Rule 2.2: 0 - x is x written in a long way. It knows a plain 0 only.
        const auto *zero = op->getOpcode() == clang::BO_Sub ? dyn_cast<clang::IntegerLiteral>(op->getLHS()->IgnoreParenImpCasts()) : nullptr;
        if (zero && misra(place)) {
            const auto text = clang::CharSourceRange::getTokenRange(sm.getSpellingLoc(zero->getLocation()));
            if (clang::Lexer::getSourceText(text, sm, ctx_.ast.getLangOpts()) == "0") return true;
        }
        // Dir 4.14: the divisor comes from outside and nobody has looked at it.
        if (!place.by || place.kind == Kind::PRODUCT) return false;
        const clang::PresumedLoc at = sm.getPresumedLoc(sm.getExpansionLoc(place.by->getExprLoc()));
        for (const LintDiagnostic &other : ctx_.diags) {
            if (at.isValid() && other.rule_id == "T-M25-D4-14" && other.line == at.getLine() && other.column == at.getColumn() &&
                other.message.find("used as divisor") != std::string::npos) return true;
        }
        return false;
    }

    // widenedLate: an operation on two short numbers whose result goes into a wider
    // type. Rules 10.6 to 10.8 refuse that, and what they ask for, a cast of the
    // operands, ends this fault too. It can only happen where an int has 16 bits.
    bool widenedLate(Values &values, const Place &place, const Whole &is) const {
        if (here_ || !dyn_cast<BinaryOperator>(place.at) || !misra(place) || cast<BinaryOperator>(place.at)->isAssignmentOp()) return false;
        const auto wider = [&](const Whole &to) { return to.bits > is.bits; };
        clang::DynTypedNode at = clang::DynTypedNode::create(*place.at);
        while (true) {
            const auto parents = ctx_.ast.getParents(at);
            if (parents.empty()) return false;
            if (const auto *var = parents[0].get<clang::VarDecl>()) return wider(values.type(var->getType()));
            const auto *up = parents[0].get<Expr>();
            if (!up) return false;
            if (const auto *cast = dyn_cast<clang::ExplicitCastExpr>(up)) return wider(values.type(cast));
            if (const auto *op = dyn_cast<BinaryOperator>(up)) {
                const bool left = at.get<Expr>() == op->getLHS();
                const auto code = op->isCompoundAssignmentOp() ? BinaryOperator::getOpForCompoundAssignment(op->getOpcode()) : op->getOpcode();
                if (code != clang::BO_Assign && !BinaryOperator::isAdditiveOp(code) && !BinaryOperator::isMultiplicativeOp(code)) return false;
                return wider(values.type(left ? op->getRHS() : op->getLHS()));
            }
            const auto *which = dyn_cast<clang::ConditionalOperator>(up);
            if (!isa<clang::ParenExpr, clang::ImplicitCastExpr>(up) && (!which || at.get<Expr>() == which->getCond())) return false;
            at = parents[0];
        }
    }

    void say(const Place &place, const Computer &computer, const Whole &is) const {
        const std::string where = computer.where;
        // The smallest number itself cannot be written down: -2147483648 is a
        // minus in front of a number that is too big.
        const std::string small = "(n < " + llvm::toString(llvm::APInt::getSignedMinValue(is.bits) + 1, 10, true) + ")";
        std::string what, hint;
        switch (place.kind) {
        case Kind::DIVISION: case Kind::REMAINDER: case Kind::BOTH:
            what = place.kind == Kind::REMAINDER ? "This remainder overflows" : "This division overflows";
            what += where + " when the smallest number of its type is divided by -1: the result does not fit, and a PC stops the program.";
            hint = "Deal with that pair first, for example: if ((d == -1) && " + small + ") { ... }. Or make sure that the divisor "
                   "is not -1 (d > 0), or that the other number is not the smallest one.";
            break;
        case Kind::NEGATION: case Kind::PRODUCT:
            what = std::string(place.kind == Kind::NEGATION ? "This negation" : "This product with -1") + " overflows" + where +
                   " for the smallest number of its type, which has no positive one.";
            hint = "Deal with the smallest number first, for example: if " + small + " { ... }. The size of any number fits into the "
                   "unsigned type of the same width: for a t_i32 it is (n < 0) ? ((t_u32)(-(n + 1)) + 1U) : (t_u32)n.";
            break;
        case Kind::ABSOLUTE: case Kind::GREATEST:
            what = std::string(place.kind == Kind::ABSOLUTE ? "The absolute value" : "The result") + " overflows" + where +
                   " for the smallest number of the type, which has no positive one.";
            hint = "Deal with the smallest number first, for example: if " + small + " { ... }. The size of any number fits into the "
                   "unsigned type of the same width: for a t_i32 it is (n < 0) ? ((t_u32)(-(n + 1)) + 1U) : (t_u32)n.";
            break;
        }
        ctx_.addM25Diag(kRule, place.at->getExprLoc(), what, hint);
    }
};

} // namespace

void checkDivIntMin(Misra25Ctx &ctx) {
    if (ctx.cfg.quarantine) return;
    DivIntMin(ctx).run();
}

} // namespace tartarus

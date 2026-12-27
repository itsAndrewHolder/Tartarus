#include "exports.h"

#include "branch.h"
#include "checks_atomics.h"

#include "clang/AST/ASTConsumer.h"
#include "clang/AST/ASTContext.h"
#include "clang/AST/ParentMapContext.h"
#include "clang/AST/PrettyPrinter.h"
#include "clang/AST/RecursiveASTVisitor.h"
#include "clang/Analysis/CFG.h"
#include "clang/Basic/SourceManager.h"
#include "clang/Frontend/FrontendAction.h"
#include "clang/Lex/Lexer.h"
#include "clang/Tooling/Tooling.h"
#include "llvm/ADT/SmallString.h"
#include "llvm/ADT/StringExtras.h"
#include "llvm/Support/JSON.h"
#include "llvm/Support/raw_ostream.h"

#include <map>
#include <memory>
#include <optional>
#include <set>
#include <string>
#include <utility>
#include <vector>

namespace tartarus {
namespace {

using llvm::dyn_cast;
using llvm::dyn_cast_or_null;
using llvm::isa;
using llvm::isa_and_nonnull;

// partTypes collects the types of an object and of all its parts: what a pointer
// to it, or into it, can point to.
void partTypes(clang::QualType T, std::set<std::string> &Out) {
    T = T.getCanonicalType().getUnqualifiedType();
    if (const auto *Atomic = T->getAs<clang::AtomicType>()) {
        T = Atomic->getValueType().getCanonicalType().getUnqualifiedType();
    }
    if (const auto *Array = dyn_cast<clang::ArrayType>(T.getTypePtr())) {
        partTypes(Array->getElementType(), Out);
        return;
    }
    if (!Out.insert(T.getAsString()).second) {
        return;
    }
    const auto *Record = T->getAs<clang::RecordType>();
    const auto *Def = Record != nullptr ? Record->getDecl()->getDefinition() : nullptr;
    if (Def != nullptr) {
        for (const auto *Field : Def->fields()) {
            partTypes(Field->getType(), Out);
        }
    }
}

// oneLine is source text with each run of white space as one blank.
std::string oneLine(llvm::StringRef Text) {
    llvm::SmallVector<llvm::StringRef, 16> Words;
    llvm::SplitString(Text, Words, " \t\r\n");
    return llvm::join(Words, " ");
}

// constantOf is the value of a const integer object that its definition gives,
// as Tier 0 writes its named constants.
std::optional<llvm::APSInt> constantOf(const clang::VarDecl *VD, const clang::ASTContext &Ctx) {
    const clang::QualType T = VD->getType();
    clang::Expr::EvalResult Result;
    if (!T.isConstQualified() || T.isVolatileQualified() || !T->isIntegerType() || !VD->hasInit() ||
        !VD->getInit()->EvaluateAsInt(Result, Ctx)) {
        return std::nullopt;
    }
    return Result.Val.getInt();
}

// NamesToNumbers prints an enumerator and a named constant as its number: the
// program that repeats the condition sees the header, not the source.
class NamesToNumbers : public clang::PrinterHelper {
public:
    NamesToNumbers(const clang::ASTContext &Ctx, const clang::PrintingPolicy &Policy)
        : Ctx_(Ctx), Policy_(Policy) {}

    bool handledStmt(clang::Stmt *S, llvm::raw_ostream &OS) override {
        std::optional<llvm::APSInt> Value;
        if (const auto *Ref = dyn_cast<clang::DeclRefExpr>(S)) {
            if (const auto *Constant = dyn_cast<clang::EnumConstantDecl>(Ref->getDecl())) {
                Value = Constant->getInitVal();
            } else if (const auto *VD = dyn_cast<clang::VarDecl>(Ref->getDecl())) {
                Value = isa<clang::ParmVarDecl>(VD) ? std::nullopt : constantOf(VD, Ctx_);
            }
        } else if (const auto *Size = dyn_cast<clang::UnaryExprOrTypeTraitExpr>(S)) {
            clang::Expr::EvalResult Result;
            if (Size->EvaluateAsInt(Result, Ctx_)) {
                Value = Result.Val.getInt();
            }
        }
        if (!Value) {
            return false;
        }
        llvm::SmallString<24> Digits;
        Value->toString(Digits, 10);
        const clang::QualType T = llvm::cast<clang::Expr>(S)->getType();
        OS << "((" << T.getUnqualifiedType().getAsString(Policy_) << ")" << Digits
           << (Value->isUnsigned() ? "U" : "") << ")";
        return true;
    }

private:
    const clang::ASTContext &Ctx_;
    const clang::PrintingPolicy &Policy_;
};

// OwnParameters says whether an expression speaks of parameters and constants
// alone: no object that a pointer names, no other variable and no call.
class OwnParameters : public clang::RecursiveASTVisitor<OwnParameters> {
public:
    OwnParameters(const clang::FunctionDecl *Function, const clang::ASTContext &Ctx)
        : Function_(Function), Ctx_(Ctx) {}

    static bool only(const clang::FunctionDecl *Function, clang::Expr *E, const clang::ASTContext &Ctx) {
        OwnParameters Visitor(Function, Ctx);
        Visitor.TraverseStmt(E);
        return Visitor.Own_ && Visitor.Named_ && !E->HasSideEffects(Ctx);
    }

    // The operand of sizeof is not read, and its size is a number.
    bool TraverseUnaryExprOrTypeTraitExpr(clang::UnaryExprOrTypeTraitExpr *, DataRecursionQueue * = nullptr) {
        return true;
    }

    bool VisitStmt(clang::Stmt *S) {
        if (const auto *Ref = dyn_cast<clang::DeclRefExpr>(S)) {
            if (const auto *Param = dyn_cast<clang::ParmVarDecl>(Ref->getDecl())) {
                Named_ = true;
                Own_ = Own_ && Param->getDeclContext() == Function_;
            } else if (const auto *VD = dyn_cast<clang::VarDecl>(Ref->getDecl())) {
                Own_ = Own_ && constantOf(VD, Ctx_).has_value();
            } else {
                Own_ = Own_ && isa<clang::EnumConstantDecl>(Ref->getDecl());
            }
        } else if (const auto *Member = dyn_cast<clang::MemberExpr>(S)) {
            Own_ = Own_ && !Member->isArrow();
        } else if (const auto *Un = dyn_cast<clang::UnaryOperator>(S)) {
            Own_ = Own_ && Un->getOpcode() != clang::UO_Deref && Un->getOpcode() != clang::UO_AddrOf;
        } else if (const auto *Index = dyn_cast<clang::ArraySubscriptExpr>(S)) {
            // An array inside a parameter is a part of it.
            Own_ = Own_ && isa<clang::MemberExpr>(Index->getBase()->IgnoreParenImpCasts()) &&
                   Index->getBase()->IgnoreParenImpCasts()->getType()->isArrayType();
        } else if (isa<clang::CallExpr>(S) || isa<clang::StmtExpr>(S)) {
            Own_ = false;
        }
        return true;
    }

private:
    const clang::FunctionDecl *Function_;
    const clang::ASTContext &Ctx_;
    bool Own_ = true;
    bool Named_ = false;
};

// Plain says whether an expression can neither change anything nor fail: what
// stands after it is as good as at the start of the function.
class Plain : public clang::RecursiveASTVisitor<Plain> {
public:
    explicit Plain(const clang::ASTContext &Ctx) : Ctx_(Ctx) {}

    static bool is(const clang::Expr *E, const clang::ASTContext &Ctx) {
        if (E->HasSideEffects(Ctx)) {
            return false;
        }
        Plain Visitor(Ctx);
        Visitor.TraverseStmt(const_cast<clang::Expr *>(E));
        return Visitor.Plain_;
    }

    bool TraverseUnaryExprOrTypeTraitExpr(clang::UnaryExprOrTypeTraitExpr *, DataRecursionQueue * = nullptr) {
        return true;
    }

    bool VisitStmt(clang::Stmt *S) {
        const auto *E = dyn_cast<clang::Expr>(S);
        if (E == nullptr) {
            Plain_ = false; // a statement inside an expression
            return true;
        }
        clang::Expr::EvalResult Known;
        if (E->getType()->isIntegerType() && E->EvaluateAsInt(Known, Ctx_)) {
            return true;
        }
        if (const auto *Bin = dyn_cast<clang::BinaryOperator>(E)) {
            switch (Bin->getOpcode()) {
            case clang::BO_Add:
            case clang::BO_Sub:
            case clang::BO_Mul:
            case clang::BO_Div:
            case clang::BO_Rem:
            case clang::BO_Shl:
            case clang::BO_Shr:
                Plain_ = false;
                break;
            default:
                break;
            }
        } else if (const auto *Un = dyn_cast<clang::UnaryOperator>(E)) {
            Plain_ = Plain_ && Un->getOpcode() != clang::UO_Deref && Un->getOpcode() != clang::UO_Minus;
        } else if (const auto *Member = dyn_cast<clang::MemberExpr>(E)) {
            Plain_ = Plain_ && !Member->isArrow();
        } else if (const auto *Cast = dyn_cast<clang::CastExpr>(E)) {
            Plain_ = Plain_ && Cast->getCastKind() != clang::CK_FloatingToIntegral;
        } else if (isa<clang::ArraySubscriptExpr>(E) || isa<clang::CallExpr>(E) || isa<clang::StmtExpr>(E)) {
            Plain_ = false;
        }
        return true;
    }

private:
    const clang::ASTContext &Ctx_;
    bool Plain_ = true;
};

// Uses are the facts about a function's body that decide what a proof of it is
// worth: the functions that it names, also in the tables that it reads, and
// what the prover does not model.
class Uses : public clang::RecursiveASTVisitor<Uses> {
public:
    explicit Uses(const clang::ASTContext &Ctx) : Ctx_(Ctx) {}

    std::set<std::string> Functions;
    std::string Shared;    // an object that another thread or a device can change between two reads
    std::string Fixed;     // an object that keeps a value only because one member is const
    std::string Unseen;    // what the prover passes over in silence
    bool Converts = false; // a floating value becomes an integer

    bool VisitDeclRefExpr(clang::DeclRefExpr *Ref) {
        if (const auto *FD = dyn_cast<clang::FunctionDecl>(Ref->getDecl())) {
            Functions.insert(FD->getNameAsString());
            if (FD->getNameAsString() == "__errno_location") {
                miss("errno");
            }
            return true;
        }
        const auto *VD = dyn_cast<clang::VarDecl>(Ref->getDecl());
        if (VD == nullptr || !VD->hasGlobalStorage() || !Seen_.insert(VD->getCanonicalDecl()).second) {
            return true;
        }
        if (Fixed.empty() && !VD->getType().isConstQualified() && hasConstMember(VD->getType())) {
            Fixed = VD->getNameAsString();
        }
        if (const auto *Init = VD->getAnyInitializer()) {
            TraverseStmt(const_cast<clang::Expr *>(Init));
        }
        return true;
    }

    bool VisitCastExpr(clang::CastExpr *Cast) {
        const clang::Expr *From = Cast->getSubExpr();
        if (Cast->getCastKind() == clang::CK_LValueToRValue && From->getType().isVolatileQualified()) {
            share(From);
        } else if (Cast->getCastKind() == clang::CK_AtomicToNonAtomic) {
            share(From);
        } else if (Cast->getCastKind() == clang::CK_FloatingToIntegral) {
            clang::Expr::EvalResult Known;
            if (!Cast->EvaluateAsInt(Known, Ctx_)) {
                convert(Cast->getType());
            }
        }
        return true;
    }

    bool VisitAsmStmt(clang::AsmStmt *) {
        miss("inline assembly");
        return true;
    }

    bool VisitCompoundLiteralExpr(clang::CompoundLiteralExpr *Literal) {
        if (Literal->isFileScope() && !Literal->getType().isConstQualified()) {
            miss("an object without a name, of which the proof knows only the first value");
        }
        return true;
    }

    bool VisitUnaryOperator(clang::UnaryOperator *Un) {
        if (Un->isIncrementDecrementOp()) {
            step(Un->getSubExpr());
        }
        return true;
    }

    bool VisitBinaryOperator(clang::BinaryOperator *Bin) {
        if (const auto *Step = dyn_cast<clang::CompoundAssignOperator>(Bin)) {
            step(Bin->getLHS());
            // whole *= fraction converts without a cast in the tree.
            if (Step->getComputationResultType()->isRealFloatingType() && !Bin->getType()->isRealFloatingType()) {
                convert(Bin->getType());
            }
        }
        return true;
    }

    bool VisitAtomicExpr(clang::AtomicExpr *E) {
        share(E->getPtr());
        return true;
    }

private:
    void miss(const char *What) {
        if (Unseen.empty()) {
            Unseen = What;
        }
    }

    void convert(clang::QualType To) {
        Converts = true;
        if (To->isEnumeralType()) {
            miss("a floating value that becomes an enumeration");
        }
    }

    void step(const clang::Expr *Object) {
        if (Object->getType().isVolatileQualified() || Object->getType()->isAtomicType()) {
            share(Object);
        }
    }

    void share(const clang::Expr *Object) {
        if (!Shared.empty()) {
            return;
        }
        Object = Object->IgnoreParenImpCasts();
        // &word, and the member of an atomic_flag that <stdatomic.h> hands on.
        if (const auto *Member = dyn_cast<clang::MemberExpr>(Object); Member && Member->isArrow()) {
            Object = Member->getBase()->IgnoreParenImpCasts();
        }
        if (const auto *Un = dyn_cast<clang::UnaryOperator>(Object); Un && Un->getOpcode() == clang::UO_AddrOf) {
            Object = Un->getSubExpr()->IgnoreParens();
            if (const auto *Member = dyn_cast<clang::MemberExpr>(Object); Member && Member->isArrow()) {
                Object = Member->getBase()->IgnoreParenImpCasts();
                if (const auto *Flag = dyn_cast<clang::UnaryOperator>(Object); Flag && Flag->getOpcode() == clang::UO_AddrOf) {
                    Object = Flag->getSubExpr()->IgnoreParens();
                }
            }
        }
        llvm::raw_string_ostream OS(Shared);
        Object->printPretty(OS, nullptr, clang::PrintingPolicy(Ctx_.getLangOpts()), 0, "\n", &Ctx_);
    }

    static bool hasConstMember(clang::QualType T) {
        T = T.getCanonicalType();
        if (const auto *Array = dyn_cast<clang::ArrayType>(T.getTypePtr())) {
            return Array->getElementType().isConstQualified() || hasConstMember(Array->getElementType());
        }
        const auto *Record = T->getAs<clang::RecordType>();
        const auto *Def = Record != nullptr ? Record->getDecl()->getDefinition() : nullptr;
        if (Def == nullptr) {
            return false;
        }
        for (const auto *Field : Def->fields()) {
            if (Field->getType().isConstQualified() || hasConstMember(Field->getType())) {
                return true;
            }
        }
        return false;
    }

    const clang::ASTContext &Ctx_;
    std::set<const clang::VarDecl *> Seen_;
};

// PointerUse is what a function does with the object that one pointer parameter
// names. first is its first touch in the order of the text: "writes", "reads",
// "calls" (hands it on, see calls) or "" (none). later says that some path reads a
// part that nothing on it has written before (settle, CP 9.13m). A pointer that is
// moved, kept or indexed is no pointer to one object: array.
class PointerUse : public clang::RecursiveASTVisitor<PointerUse> {
public:
    PointerUse(clang::ASTContext &Ctx, const clang::ParmVarDecl *Param) : Ctx_(Ctx), Param_(Param) {}

    bool VisitDeclRefExpr(clang::DeclRefExpr *Ref) {
        if (Ref->getDecl() != Param_) {
            return true;
        }
        const clang::Expr *Top = nullptr;
        const clang::Stmt *Up = above(Ref, Top);
        if (Up == nullptr || isNullTest(Up, Top)) {
            return true;
        }
        if (const auto *Call = dyn_cast<clang::CallExpr>(Up)) {
            hand(Call, Top, true);
            return true;
        }
        const clang::Expr *Object = objectOf(Up, Top);
        if (Object == nullptr) {
            Array = true;
            return true;
        }
        touch(Object);
        return true;
    }

    // The value of an assignment comes before its place.
    bool TraverseBinaryOperator(clang::BinaryOperator *Bin, DataRecursionQueue * = nullptr) {
        if (Bin->getOpcode() == clang::BO_Assign) {
            return TraverseStmt(Bin->getRHS()) && TraverseStmt(Bin->getLHS());
        }
        return TraverseStmt(Bin->getLHS()) && TraverseStmt(Bin->getRHS());
    }

    // settle follows the paths through the function, on the compiler's own graph:
    // later is true when one of them reads a part before it is written there. Every
    // case of a switch, a loop that may not run and a branch that returns are paths
    // like any other; a path on which the pointer is NULL has no object to read.
    void settle(const clang::FunctionDecl *FD) {
        if (Later || Reads_.empty()) {
            return;
        }
        clang::CFG::BuildOptions Options;
        Options.setAllAlwaysAdd();
        const std::unique_ptr<clang::CFG> Graph = clang::CFG::buildCFG(FD, FD->getBody(), &Ctx_, Options);
        if (Graph == nullptr) {
            Later = true; // no graph, no answer
            return;
        }
        // What is written on every path found so far to the start of a block. It only
        // shrinks, so a read that lacks its write once lacks it at the end too.
        std::map<const clang::CFGBlock *, Parts> At;
        std::vector<const clang::CFGBlock *> Open{&Graph->getEntry()};
        At[&Graph->getEntry()];
        while (!Open.empty()) {
            const clang::CFGBlock *Block = Open.back();
            Open.pop_back();
            Parts Written = At[Block];
            for (const auto &Element : *Block) {
                const auto Part = Element.getAs<clang::CFGStmt>();
                if (!Part) {
                    continue;
                }
                if (const auto Read = Reads_.find(Part->getStmt()); Read != Reads_.end() && !has(Written, Read->second)) {
                    Later = true;
                    return;
                }
                if (const auto Write = Writes_.find(Part->getStmt()); Write != Writes_.end() && !has(Written, Write->second)) {
                    if (Write->second == nullptr) {
                        Written.clear();
                    }
                    Written.insert(Write->second);
                }
            }
            const clang::Expr *Last = lastCondition(*Block);
            const bool Asks = Last != nullptr && Block->succ_size() == 2 && !isa_and_nonnull<clang::SwitchStmt>(Block->getTerminatorStmt());
            const std::optional<bool> Object = Asks ? objectIf(Last) : std::nullopt;
            bool Yes = true; // the first way out is the one of a true condition
            for (const auto &Way : Block->succs()) {
                const bool Null = Object && *Object != Yes;
                const clang::CFGBlock *To = Way.getReachableBlock();
                Yes = false;
                if (To == nullptr || Null) {
                    continue;
                }
                const auto [Place, New] = At.try_emplace(To, Written);
                if (New || keepCommon(Place->second, Written)) {
                    Open.push_back(To);
                }
            }
        }
    }

    std::string First;
    bool Later = false;
    bool Array = false;
    llvm::json::Array Calls;

private:
    // Parts that are written; nullptr stands for the whole object.
    using Parts = std::set<const clang::ValueDecl *>;

    static bool has(const Parts &Written, const clang::ValueDecl *Part) {
        return Written.count(nullptr) > 0 || Written.count(Part) > 0;
    }

    // keepCommon leaves what both hold, and says whether that is less than before.
    static bool keepCommon(Parts &Into, const Parts &Other) {
        Parts Both;
        for (const auto *Part : Into) {
            if (has(Other, Part)) {
                Both.insert(Part);
            }
        }
        for (const auto *Part : Other) {
            if (has(Into, Part)) {
                Both.insert(Part);
            }
        }
        const bool Less = Both != Into;
        Into = std::move(Both);
        return Less;
    }

    // objectIf says whether a condition that asks for nothing but NULL is true or
    // false when the pointer names an object.
    std::optional<bool> objectIf(const clang::Expr *Cond) {
        Cond = Cond->IgnoreParenImpCasts();
        if (const auto *Not = dyn_cast<clang::UnaryOperator>(Cond); Not && Not->getOpcode() == clang::UO_LNot) {
            const std::optional<bool> Inner = objectIf(Not->getSubExpr());
            return Inner ? std::optional<bool>(!*Inner) : std::nullopt;
        }
        if (names(Cond)) {
            return true;
        }
        const auto *Test = dyn_cast<clang::BinaryOperator>(Cond);
        if (Test == nullptr || !Test->isEqualityOp()) {
            return std::nullopt;
        }
        const clang::Expr *Other = names(Test->getLHS()->IgnoreParenImpCasts())   ? Test->getRHS()
                                   : names(Test->getRHS()->IgnoreParenImpCasts()) ? Test->getLHS()
                                                                                  : nullptr;
        if (Other == nullptr || Other->isNullPointerConstant(Ctx_, clang::Expr::NPC_ValueDependentIsNotNull) ==
                                    clang::Expr::NPCK_NotNull) {
            return std::nullopt;
        }
        return Test->getOpcode() == clang::BO_NE;
    }

    bool names(const clang::Expr *E) const {
        const auto *Ref = dyn_cast<clang::DeclRefExpr>(E);
        return Ref != nullptr && Ref->getDecl() == Param_;
    }

    // above climbs from E through parentheses and conversions; Top is the last
    // expression passed.
    const clang::Stmt *above(const clang::Expr *E, const clang::Expr *&Top) {
        Top = E;
        while (true) {
            const auto Parents = Ctx_.getParents(*Top);
            if (Parents.empty()) {
                return nullptr;
            }
            const auto *Up = Parents[0].get<clang::Stmt>();
            if (Up == nullptr) {
                // The initialiser of a variable: the value is kept.
                return Parents[0].get<clang::Decl>() != nullptr ? Top : nullptr;
            }
            if (!isa<clang::ParenExpr>(Up) && !isa<clang::ImplicitCastExpr>(Up)) {
                return Up;
            }
            Top = llvm::cast<clang::Expr>(Up);
        }
    }

    bool isNullTest(const clang::Stmt *Up, const clang::Expr *Top) {
        if (const auto *Cast = dyn_cast<clang::CStyleCastExpr>(Up)) {
            return Cast->getType()->isVoidType();
        }
        if (const auto *Un = dyn_cast<clang::UnaryOperator>(Up)) {
            return Un->getOpcode() == clang::UO_LNot;
        }
        if (const auto *Bin = dyn_cast<clang::BinaryOperator>(Up)) {
            if (Bin->isLogicalOp()) {
                return true;
            }
            const clang::Expr *Other = Bin->getLHS() == Top ? Bin->getRHS() : Bin->getLHS();
            return Bin->isEqualityOp() &&
                   Other->isNullPointerConstant(Ctx_, clang::Expr::NPC_ValueDependentIsNotNull) !=
                       clang::Expr::NPCK_NotNull;
        }
        if (const auto *If = dyn_cast<clang::IfStmt>(Up)) {
            return If->getCond() == Top;
        }
        if (const auto *Cond = dyn_cast<clang::ConditionalOperator>(Up)) {
            return Cond->getCond() == Top;
        }
        return false;
    }

    // objectOf is the lvalue that names the pointer's object: *p, p->field or
    // p[0]; nullptr for every other use.
    const clang::Expr *objectOf(const clang::Stmt *Up, const clang::Expr *Top) {
        if (const auto *Un = dyn_cast<clang::UnaryOperator>(Up)) {
            return Un->getOpcode() == clang::UO_Deref ? Un : nullptr;
        }
        if (const auto *Member = dyn_cast<clang::MemberExpr>(Up)) {
            return Member->isArrow() ? Member : nullptr;
        }
        if (const auto *Index = dyn_cast<clang::ArraySubscriptExpr>(Up)) {
            clang::Expr::EvalResult Zero;
            const bool First = Index->getBase() == Top && Index->getIdx()->EvaluateAsInt(Zero, Ctx_) &&
                               Zero.Val.getInt().isZero();
            return First ? Index : nullptr;
        }
        return nullptr;
    }

    // touch follows the lvalue to its widest part and says what happens there.
    void touch(const clang::Expr *Object) {
        const clang::Expr *Start = Object;
        const auto *Part = dyn_cast<clang::MemberExpr>(Start);
        const clang::ValueDecl *Field = Part != nullptr ? Part->getMemberDecl() : nullptr;
        while (true) {
            const clang::Expr *Top = nullptr;
            const clang::Stmt *Up = above(Object, Top);
            if (const auto *Member = dyn_cast_or_null<clang::MemberExpr>(Up); Member && !Member->isArrow()) {
                Object = Member;
                continue;
            }
            if (const auto *Index = dyn_cast_or_null<clang::ArraySubscriptExpr>(Up);
                Index && Index->getBase() == Top && decays(Top)) {
                Object = Index;
                continue;
            }
            if (const auto *Bin = dyn_cast_or_null<clang::BinaryOperator>(Up);
                Bin && Bin->getOpcode() == clang::BO_Assign && Bin->getLHS()->IgnoreParens() == Object) {
                note("writes");
                if (Object == Start) {
                    Writes_[Bin] = Field;
                }
                return;
            }
            if (const auto *Un = dyn_cast_or_null<clang::UnaryOperator>(Up);
                Un && Un->getOpcode() == clang::UO_AddrOf) {
                const clang::Expr *Address = nullptr;
                if (const auto *Call = dyn_cast_or_null<clang::CallExpr>(above(Un, Address))) {
                    hand(Call, Address, Object == Start && Field == nullptr);
                    return;
                }
                Later = true; // the address is kept: what happens there is not seen
            }
            if (const auto *Call = dyn_cast_or_null<clang::CallExpr>(Up); Call && decays(Top)) {
                hand(Call, Top, false);
                return;
            }
            if (isa_and_nonnull<clang::UnaryExprOrTypeTraitExpr>(Up)) {
                return;
            }
            note("reads");
            Reads_[Start] = Field;
            return;
        }
    }

    static bool decays(const clang::Expr *E) {
        const auto *Cast = dyn_cast<clang::ImplicitCastExpr>(E);
        return Cast != nullptr && Cast->getCastKind() == clang::CK_ArrayToPointerDecay;
    }

    // hand records that an argument of a call is the pointer (Whole) or the
    // address of a part of its object.
    void hand(const clang::CallExpr *Call, const clang::Expr *Argument, bool Whole) {
        const auto *Callee = Call->getDirectCallee();
        for (unsigned I = 0; I < Call->getNumArgs(); ++I) {
            if (Call->getArg(I) == Argument && Callee != nullptr && Callee->getIdentifier() != nullptr) {
                Calls.push_back(llvm::json::Object{
                    {"function", Callee->getNameAsString()}, {"argument", I}, {"whole", Whole}, {"first", First.empty()}});
                note("calls");
                return;
            }
        }
        Array = true;
    }

    void note(const char *What) {
        if (First.empty()) {
            First = What;
        }
    }

    clang::ASTContext &Ctx_;
    const clang::ParmVarDecl *Param_;
    // Where the function writes and reads which part.
    std::map<const clang::Stmt *, const clang::ValueDecl *> Writes_;
    std::map<const clang::Stmt *, const clang::ValueDecl *> Reads_;
};

// Facts is what runExports prints.
struct Facts {
    llvm::json::Array Declared;
    llvm::json::Array Defined;
    llvm::json::Array Unread;
    llvm::json::Array Objects;
    llvm::json::Array Lenders;
    unsigned Parsed = 0;
};

class Exports : public clang::ASTConsumer, public clang::RecursiveASTVisitor<Exports> {
public:
    explicit Exports(Facts &Out) : Out_(Out) {}

    void HandleTranslationUnit(clang::ASTContext &Context) override {
        Ctx_ = &Context;
        ++Out_.Parsed;
        const auto &SM = Context.getSourceManager();
        const auto Main = SM.getFileEntryRefForID(SM.getMainFileID());
        File_ = Main ? Main->getName().str() : std::string();
        if (Context.getDiagnostics().hasErrorOccurred()) {
            Out_.Unread.push_back(File_); // half a file is no answer
            return;
        }
        const llvm::StringRef Name(File_);
        Header_ = Name.ends_with(".h") || Name.ends_with(".hh") || Name.ends_with(".hpp");
        TraverseDecl(Context.getTranslationUnitDecl());
        for (const auto *VD : Objects_) {
            std::set<std::string> Types;
            partTypes(VD->getType(), Types);
            Out_.Objects.push_back(llvm::json::Object{
                {"name", VD->getNameAsString()},
                {"file", fileOf(VD->getLocation())},
                {"through", File_},
                {"given", VD->isExternallyVisible() || Given_.count(VD) > 0},
                {"types", llvm::json::Array(Types)},
            });
        }
    }

    // An object that keeps its value between calls and can change.
    bool VisitVarDecl(clang::VarDecl *VD) {
        // A caller can get an address from an object too, a constant one included.
        if (VD->hasGlobalStorage() && VD->isExternallyVisible() && !VD->getType()->isDependentType() &&
            !fileOf(VD->getLocation()).empty() && holdsPointer(VD->getType())) {
            Out_.Lenders.push_back(fileOf(VD->getLocation()));
        }
        if (VD->hasGlobalStorage() && !VD->getType().isConstQualified() && !fileOf(VD->getLocation()).empty() &&
            !VD->getType()->isDependentType() && Known_.insert(VD->getCanonicalDecl()).second) {
            Objects_.push_back(VD->getCanonicalDecl());
        }
        return true;
    }

    bool VisitDeclRefExpr(clang::DeclRefExpr *Ref) {
        const auto *VD = dyn_cast<clang::VarDecl>(Ref->getDecl());
        if (VD != nullptr && VD->hasGlobalStorage() && !Ctx_->getLangOpts().CPlusPlus && addressTaken(Ref)) {
            Given_.insert(VD->getCanonicalDecl());
        }
        return true;
    }

    bool VisitFunctionDecl(clang::FunctionDecl *FD) {
        const auto &SM = Ctx_->getSourceManager();
        const auto Loc = SM.getExpansionLoc(FD->getLocation());
        if (FD->isImplicit() || FD->isDeleted() || FD->isDefaulted() || FD->isTemplated() ||
            fileOf(Loc).empty() || FD->getAccess() == clang::AS_private) {
            return true;
        }
        // Once for each file: the runtime's header declares some functions of a
        // core before the core's own header does.
        if (Header_ && FD->isExternallyVisible() && Seen_.insert({FD->getCanonicalDecl(), fileOf(Loc)}).second) {
            declare(FD, SM.getExpansionLineNumber(Loc));
        }
        if (FD->isThisDeclarationADefinition() && !Ctx_->getLangOpts().CPlusPlus) {
            define(FD, SM.getExpansionLineNumber(Loc));
        }
        return true;
    }

private:
    // fileOf names the file of a place in the slice's own text, or "": what a
    // system header holds is no part of it.
    std::string fileOf(clang::SourceLocation Loc) const {
        const auto &SM = Ctx_->getSourceManager();
        Loc = SM.getExpansionLoc(Loc);
        if (Loc.isInvalid() || SM.isInSystemHeader(Loc)) {
            return std::string();
        }
        const auto File = SM.getFileEntryRefForID(SM.getFileID(Loc));
        return File ? File->getName().str() : std::string();
    }

    // addressTaken says whether the address of a named object, or of a part of
    // it, goes anywhere: &x, &x.part, or an array that is not indexed at once.
    bool addressTaken(const clang::Expr *E) {
        while (true) {
            const auto Parents = Ctx_->getParents(*E);
            const auto *Up = Parents.empty() ? nullptr : Parents[0].get<clang::Expr>();
            if (Up == nullptr) {
                return false;
            }
            if (const auto *Cast = dyn_cast<clang::ImplicitCastExpr>(Up);
                Cast && Cast->getCastKind() == clang::CK_ArrayToPointerDecay) {
                const auto Around = Ctx_->getParents(*Up);
                const auto *Index = Around.empty() ? nullptr : Around[0].get<clang::ArraySubscriptExpr>();
                if (Index == nullptr) {
                    return true;
                }
                E = Index;
                continue;
            }
            const auto *Member = dyn_cast<clang::MemberExpr>(Up);
            if (isa<clang::ParenExpr>(Up) || (Member != nullptr && !Member->isArrow())) {
                E = Up;
                continue;
            }
            const auto *Un = dyn_cast<clang::UnaryOperator>(Up);
            return Un != nullptr && Un->getOpcode() == clang::UO_AddrOf;
        }
    }

    void declare(const clang::FunctionDecl *FD, unsigned Line) {
        const clang::PrintingPolicy Policy(Ctx_->getLangOpts());
        const bool Cxx = Ctx_->getLangOpts().CPlusPlus;
        std::string Name = FD->getNameAsString();
        std::string Why;
        llvm::json::Array Params;
        if (Cxx && !FD->isExternC()) {
            Name = FD->getQualifiedNameAsString() + "(";
            for (const auto *P : FD->parameters()) {
                Name += (Name.back() == '(' ? "" : ", ") + P->getType().getAsString(Policy);
            }
            Name += ")";
        }
        if (Cxx) {
            Why = "it is C++";
        } else if (!FD->hasPrototype()) {
            Why = "its declaration has no parameter list";
        } else if (FD->isVariadic()) {
            Why = "it takes any number of arguments";
        }
        // gives: a caller can get an address from it, by a result, an object that
        // it fills or a function that it calls.
        bool Gives = !FD->getReturnType()->isVoidType() && holdsPointer(FD->getReturnType());
        for (const auto *P : FD->parameters()) {
            Params.push_back(param(P, Policy));
            const clang::QualType To = P->getType()->getPointeeType();
            Gives = Gives || (To.isNull() ? holdsPointer(P->getType()) : !To->isVoidType() && holdsPointer(To));
        }
        Out_.Declared.push_back(llvm::json::Object{
            {"name", Name},
            {"file", fileOf(FD->getLocation())},
            {"through", File_},
            {"gives", Gives},
            {"line", Line},
            {"returns", !FD->getReturnType()->isVoidType()},
            {"params", std::move(Params)},
            {"why", Why},
        });
    }

    // param describes one parameter by its declared type: "value" (any value
    // of the type is an input), "object" (a pointer to one object that is not
    // const) or neither, with what is in the way.
    llvm::json::Object param(const clang::ParmVarDecl *P, const clang::PrintingPolicy &Policy) const {
        const clang::QualType T = P->getType();
        const clang::QualType To = T->isPointerType() ? T->getPointeeType() : clang::QualType();
        std::string Kind;
        std::string Type = T.getUnqualifiedType().getAsString(Policy);
        std::string Why;
        std::string Names; // the type without the names that typedefs give it
        if (P->getOriginalType()->isArrayType()) {
            Why = "is an array";
        } else if (To.isNull()) {
            if (holdsPointer(T)) {
                Why = "holds an address";
            } else {
                Kind = "value";
            }
        } else if (To->isFunctionType()) {
            Why = "is a function";
        } else if (To->isIncompleteType()) {
            Why = "points to an object of a hidden type";
        } else if (To.isConstQualified()) {
            Why = "points to an object that the function reads";
        } else if (To.hasQualifiers()) {
            Why = "points to a volatile object";
        } else {
            Kind = "object";
            Type = To.getAsString(Policy);
            Names = To.getCanonicalType().getAsString();
        }
        return llvm::json::Object{
            {"name", P->getNameAsString()}, {"type", Type}, {"object", Names}, {"kind", Kind}, {"why", Why}};
    }

    void define(clang::FunctionDecl *FD, unsigned Line) {
        llvm::json::Array Params;
        for (const auto *P : FD->parameters()) {
            PointerUse Use(*Ctx_, P);
            if (P->getType()->isPointerType()) {
                Use.TraverseStmt(FD->getBody());
                Use.settle(FD);
            }
            Params.push_back(llvm::json::Object{
                {"name", P->getNameAsString()}, {"first", Use.First}, {"later", Use.Later}, {"array", Use.Array}, {"calls", std::move(Use.Calls)}});
        }
        Uses Body(*Ctx_);
        Body.TraverseStmt(FD->getBody());
        Out_.Defined.push_back(llvm::json::Object{
            {"name", FD->getNameAsString()},
            {"static", FD->getStorageClass() == clang::SC_Static},
            {"names", llvm::json::Array(Body.Functions)},
            {"shared", Body.Shared},
            {"fixed", Body.Fixed},
            {"unseen", Body.Unseen},
            {"converts", Body.Converts},
            {"file", File_},
            {"in", fileOf(FD->getLocation())},
            {"line", Line},
            {"params", std::move(Params)},
            {"duties", duties(FD)},
        });
    }

    // duties are the assertions before which the function does nothing that can
    // fail or change anything: up to the first statement that is neither an
    // assertion nor a declaration.
    llvm::json::Array duties(clang::FunctionDecl *FD) const {
        const auto &SM = Ctx_->getSourceManager();
        clang::PrintingPolicy Policy(Ctx_->getLangOpts());
        NamesToNumbers Numbers(*Ctx_, Policy);
        llvm::json::Array Out;
        const auto *Body = dyn_cast<clang::CompoundStmt>(FD->getBody());
        if (Body == nullptr) {
            return Out;
        }
        for (const auto *S : Body->body()) {
            if (const auto *Decls = dyn_cast<clang::DeclStmt>(S)) {
                if (changes(Decls)) {
                    break;
                }
                continue;
            }
            const auto *Cast = dyn_cast<clang::CStyleCastExpr>(S);
            if (Cast != nullptr && Cast->getType()->isVoidType() && Plain::is(Cast->getSubExpr(), *Ctx_)) {
                continue;
            }
            const auto *Call = dyn_cast<clang::CallExpr>(S);
            const auto *Callee = Call != nullptr ? Call->getDirectCallee() : nullptr;
            if (Callee == nullptr || Callee->getIdentifier() == nullptr || Call->getNumArgs() != 1 ||
                (Callee->getName() != "t_assert" && Callee->getName() != "t_hot_assert")) {
                break;
            }
            // An assertion about anything else is proved, not listed; those
            // after it still stand at the start, unless it can fail in itself.
            auto *Condition = const_cast<clang::Expr *>(Call->getArg(0)->IgnoreParenImpCasts());
            if (!OwnParameters::only(FD, Condition, *Ctx_)) {
                if (!Plain::is(Condition, *Ctx_)) {
                    break;
                }
                continue;
            }
            // (condition) ? T_TRUE : T_FALSE says no more than the condition.
            const clang::Expr *Shown = Call->getArg(0);
            if (const auto *Choice = dyn_cast<clang::ConditionalOperator>(Condition)) {
                clang::Expr::EvalResult Yes, No;
                if (Choice->getTrueExpr()->EvaluateAsInt(Yes, *Ctx_) && Yes.Val.getInt().getBoolValue() &&
                    Choice->getFalseExpr()->EvaluateAsInt(No, *Ctx_) && !No.Val.getInt().getBoolValue()) {
                    Condition = Choice->getCond()->IgnoreParenImpCasts();
                    Shown = Condition;
                }
            }
            std::string Text;
            llvm::raw_string_ostream OS(Text);
            Condition->printPretty(OS, &Numbers, Policy, 0, "\n", Ctx_);
            const llvm::StringRef Written = clang::Lexer::getSourceText(
                SM.getExpansionRange(Shown->getSourceRange()), SM, Ctx_->getLangOpts());
            Out.push_back(llvm::json::Object{{"line", SM.getExpansionLineNumber(Call->getBeginLoc())},
                                             {"condition", OS.str()},
                                             {"text", oneLine(Written.empty() ? Text : Written)}});
        }
        return Out;
    }

    bool changes(const clang::DeclStmt *Decls) const {
        for (const auto *D : Decls->decls()) {
            const auto *VD = dyn_cast<clang::VarDecl>(D);
            if (VD != nullptr && VD->hasInit() && !VD->isStaticLocal() && !Plain::is(VD->getInit(), *Ctx_)) {
                return true;
            }
        }
        return false;
    }

    Facts &Out_;
    clang::ASTContext *Ctx_ = nullptr;
    std::string File_;
    bool Header_ = false;
    std::set<std::pair<const clang::FunctionDecl *, std::string>> Seen_;
    std::vector<const clang::VarDecl *> Objects_;
    std::set<const clang::VarDecl *> Known_;
    std::set<const clang::VarDecl *> Given_;
};

class ExportsAction : public clang::ASTFrontendAction {
public:
    explicit ExportsAction(Facts &Out) : Out_(Out) {}
    std::unique_ptr<clang::ASTConsumer> CreateASTConsumer(clang::CompilerInstance &, llvm::StringRef) override {
        return std::make_unique<Exports>(Out_);
    }

private:
    Facts &Out_;
};

class ExportsFactory : public clang::tooling::FrontendActionFactory {
public:
    Facts Out;
    std::unique_ptr<clang::FrontendAction> create() override { return std::make_unique<ExportsAction>(Out); }
};

} // namespace

int runExports(const clang::tooling::CompilationDatabase &Compilations,
               const std::vector<std::string> &Paths) {
    ExportsFactory Factory;
    clang::tooling::ClangTool Tool(Compilations, Paths);
    if (Tool.run(&Factory) != 0 && Factory.Out.Unread.empty()) {
        return 1;
    }
    if (Factory.Out.Parsed != Paths.size()) {
        return 1; // a file that is not there
    }
    llvm::outs() << llvm::json::Value(llvm::json::Object{
                        {"declared", std::move(Factory.Out.Declared)},
                        {"defined", std::move(Factory.Out.Defined)},
                        {"unread", std::move(Factory.Out.Unread)},
                        {"objects", std::move(Factory.Out.Objects)},
                        {"lenders", std::move(Factory.Out.Lenders)}})
                 << '\n';
    return 0;
}

} // namespace tartarus

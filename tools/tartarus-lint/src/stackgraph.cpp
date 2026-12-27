#include "stackgraph.h"
#include "checks_threads.h"

#include "clang/AST/ASTContext.h"
#include "clang/AST/Decl.h"
#include "clang/AST/Expr.h"
#include "clang/AST/ExprCXX.h"
#include "clang/AST/RecursiveASTVisitor.h"
#include "clang/AST/Type.h"
#include "clang/Basic/SourceManager.h"
#include "llvm/Support/Casting.h"
#include "llvm/Support/FileSystem.h"
#include "llvm/Support/JSON.h"
#include "llvm/Support/raw_ostream.h"

#include <cstdint>
#include <map>
#include <set>
#include <string>
#include <system_error>
#include <utility>
#include <vector>

namespace tartarus {
namespace {

struct StackFuncRecord {
    std::string id;
    std::string name;
    std::string file;
    unsigned line = 0;
    bool external = false;
    uint64_t frameBytes = 0;
    bool hasVla = false;
    std::set<std::string> directCallees;
    std::set<std::string> indirectSigs;
};

// (id, canonical signature) of every function whose address is used as a value.
using AddressTakenSet = std::set<std::pair<std::string, std::string>>;

// Mirrors concurrency.cpp's per-TU artifact naming (kept local because that
// helper has internal linkage there).
std::string sanitizeTUFilename(std::string rel) {
    while (rel.rfind("./", 0) == 0) {
        rel.erase(0, 2);
    }
    std::string out;
    out.reserve(rel.size());
    for (char ch : rel) {
        if (ch == '/' || ch == '\\') {
            out += "__";
        } else {
            out.push_back(ch);
        }
    }
    if (out.empty()) {
        return "tu";
    }
    return out;
}

// Externally linked functions key by bare name so calls across TUs join
// (including hidden-visibility externals); internal-linkage functions carry
// their TU so static symbols never alias.
bool isExternalFunc(const clang::FunctionDecl *FD) {
    return FD->isExternallyVisible() || FD->hasExternalFormalLinkage();
}

std::string funcId(const clang::FunctionDecl *FD, const std::string &tuRel) {
    const std::string name = FD->getNameAsString();
    if (isExternalFunc(FD)) {
        return name;
    }
    return "static:" + tuRel + ":" + name;
}

std::string canonicalTypeName(clang::QualType QT, const clang::ASTContext &ctx) {
    if (QT.isNull()) {
        return "<invalid>";
    }
    return QT.getCanonicalType().getUnqualifiedType().getAsString(ctx.getPrintingPolicy());
}

// Canonical signature: return type + "(" + canonical unqualified parameter types +
// optional ", ..." + ")". Pointers to function and function types both format
// to the same signature. Non-function types return "".
std::string canonicalFuncSig(clang::QualType QT, const clang::ASTContext &ctx) {
    if (QT.isNull()) {
        return "";
    }
    clang::QualType Canon = QT.getCanonicalType();
    while (Canon->isPointerType() || Canon->isReferenceType()) {
        Canon = Canon->getPointeeType().getCanonicalType();
    }
    const auto *FT = llvm::dyn_cast<clang::FunctionType>(Canon.getTypePtr());
    if (!FT) {
        return "";
    }
    std::string sig = canonicalTypeName(FT->getReturnType(), ctx);
    sig += "(";
    if (const auto *FPT = llvm::dyn_cast<clang::FunctionProtoType>(FT)) {
        bool first = true;
        for (clang::QualType PT : FPT->getParamTypes()) {
            if (!first) {
                sig += ", ";
            }
            first = false;
            sig += canonicalTypeName(PT, ctx);
        }
        if (FPT->isVariadic()) {
            if (!first) {
                sig += ", ";
            }
            sig += "...";
        }
    }
    sig += ")";
    return sig;
}

// Sums the automatic storage of a function body. A variable-length array makes
// the frame dynamic, so the frame is flagged and its size is never queried
// (getTypeSizeInChars would assert on a variably modified type).
void accumulateFrame(const clang::Stmt *S, const clang::ASTContext &ctx,
                     uint64_t &bytes, bool &hasVla) {
    if (!S) {
        return;
    }
    if (const auto *DS = llvm::dyn_cast<clang::DeclStmt>(S)) {
        for (const clang::Decl *D : DS->decls()) {
            const auto *VD = llvm::dyn_cast<clang::VarDecl>(D);
            if (!VD || VD->isStaticLocal() || VD->hasGlobalStorage() ||
                llvm::isa<clang::ParmVarDecl>(VD)) {
                continue;
            }
            const clang::QualType QT = VD->getType();
            if (QT.isNull()) {
                continue;
            }
            const clang::QualType Canon = QT.getCanonicalType();
            if (Canon->isVariableArrayType() || QT->isVariableArrayType()) {
                hasVla = true;
                continue;
            }
            if (QT->isDependentType() || QT->isUndeducedType() || QT->isIncompleteType() || !Canon->isObjectType()) {
                continue;
            }
            const int64_t size = ctx.getTypeSizeInChars(QT).getQuantity();
            if (size > 0) {
                bytes += static_cast<uint64_t>(size);
            }
        }
    }
    for (const clang::Stmt *Child : S->children()) {
        accumulateFrame(Child, ctx, bytes, hasVla);
    }
}

// Walks an evaluated statement/expression tree collecting direct/indirect
// call edges and address-taken function references. Rec is null for file-scope
// initializers, where only address-taken entries are recorded.
void scanCalls(const clang::Stmt *S, const clang::ASTContext &ctx,
               const std::string &tuRel, StackFuncRecord *rec,
               AddressTakenSet &addrTaken, ThreadCreateSites &threadSites) {
    if (!S) {
        return;
    }
    // Unevaluated contexts: sizeof/_Alignof/offsetof/typeof operands, noexcept
    // and typeid type operands are never evaluated at run time.
    if (llvm::isa<clang::UnaryExprOrTypeTraitExpr>(S) ||
        llvm::isa<clang::OffsetOfExpr>(S) ||
        llvm::isa<clang::CXXNoexceptExpr>(S) ||
        llvm::isa<clang::CXXTypeidExpr>(S)) {
        return;
    }
    // Only the selected association of a generic selection is evaluated.
    if (const auto *GSE = llvm::dyn_cast<clang::GenericSelectionExpr>(S)) {
        if (!GSE->isResultDependent()) {
            scanCalls(GSE->getResultExpr(), ctx, tuRel, rec, addrTaken, threadSites);
        }
        return;
    }
    if (const auto *CE = llvm::dyn_cast<clang::CallExpr>(S)) {
        const clang::Expr *calleeExpr = CE->getCallee();
        if (const clang::FunctionDecl *Callee = CE->getDirectCallee()) {
            // A direct call is not an address-taken use of the callee.
            if (rec) {
                rec->directCallees.insert(funcId(Callee, tuRel));
            }
            threadSites.record(rec ? rec->id : "", Callee, CE->getExprLoc(), "call");
            // A member call's receiver lives in the callee expression, which
            // is otherwise skipped for direct calls.
            if (calleeExpr) {
                if (const auto *ME =
                        llvm::dyn_cast<clang::MemberExpr>(calleeExpr->IgnoreParenImpCasts())) {
                    scanCalls(ME->getBase(), ctx, tuRel, rec, addrTaken, threadSites);
                }
            }
        } else {
            if (calleeExpr) {
                const std::string sig = canonicalFuncSig(calleeExpr->getType(), ctx);
                if (rec && !sig.empty()) {
                    rec->indirectSigs.insert(sig);
                }
                scanCalls(calleeExpr, ctx, tuRel, rec, addrTaken, threadSites);
            }
        }
        for (unsigned i = 0, n = CE->getNumArgs(); i < n; ++i) {
            scanCalls(CE->getArg(i), ctx, tuRel, rec, addrTaken, threadSites);
        }
        return;
    }
    if (const auto *DRE = llvm::dyn_cast<clang::DeclRefExpr>(S)) {
        if (const auto *FD = llvm::dyn_cast<clang::FunctionDecl>(DRE->getDecl())) {
            const std::string sig = canonicalFuncSig(FD->getType(), ctx);
            if (!sig.empty()) {
                addrTaken.emplace(funcId(FD, tuRel), sig);
            }
            threadSites.record(rec ? rec->id : "", FD, DRE->getExprLoc(), "address");
        }
        return;
    }
    if (const auto *DS = llvm::dyn_cast<clang::DeclStmt>(S)) {
        // DeclStmt children do not include initializers; visit them explicitly
        // so calls and address-taken uses inside locals are seen.
        for (const clang::Decl *D : DS->decls()) {
            if (const auto *VD = llvm::dyn_cast<clang::VarDecl>(D)) {
                if (const clang::Expr *init = VD->getInit()) {
                    scanCalls(init, ctx, tuRel, rec, addrTaken, threadSites);
                }
            }
        }
        return;
    }
    for (const clang::Stmt *Child : S->children()) {
        scanCalls(Child, ctx, tuRel, rec, addrTaken, threadSites);
    }
}

class StackGraphVisitor : public clang::RecursiveASTVisitor<StackGraphVisitor> {
public:
    StackGraphVisitor(clang::ASTContext &ctx, const LintConfig &cfg,
                      const std::string &tuRel, std::map<std::string, StackFuncRecord> &funcs,
                      AddressTakenSet &addrTaken, ThreadCreateSites &threadSites)
        : ctx_(ctx), cfg_(cfg), tuRel_(tuRel), funcs_(funcs), addrTaken_(addrTaken),
          threadSites_(threadSites) {}

    bool VisitFunctionDecl(clang::FunctionDecl *FD) {
        if (!FD || FD->isImplicit() || !FD->isThisDeclarationADefinition() || !FD->hasBody()) {
            return true;
        }
        const auto &sm = ctx_.getSourceManager();
        const clang::SourceLocation expLoc = sm.getExpansionLoc(FD->getLocation());
        if (expLoc.isInvalid()) {
            return true;
        }
        const std::string rawPath = sm.getFilename(expLoc).str();
        if (rawPath.empty() || !isPathInSlice(rawPath, cfg_) ||
            isTestFile(rawPath, cfg_)) {
            return true;
        }
        const std::string relFile = makeRelativeFile(rawPath, cfg_);
        const unsigned expLine = sm.getExpansionLineNumber(expLoc);
        std::string id = funcId(FD, tuRel_);
        if (funcs_.count(id) != 0) {
            // Disambiguate C++ overloads, lambdas, or duplicate static names
            // in distinct headers rather than silently dropping a definition.
            id += "@" + relFile + ":" + std::to_string(expLine);
        }
        StackFuncRecord rec;
        rec.id = id;
        rec.name = FD->getNameAsString();
        rec.file = relFile;
        rec.line = expLine;
        rec.external = isExternalFunc(FD);
        const clang::Stmt *body = FD->getBody();
        accumulateFrame(body, ctx_, rec.frameBytes, rec.hasVla);
        scanCalls(body, ctx_, tuRel_, &rec, addrTaken_, threadSites_);
        funcs_.emplace(id, std::move(rec));
        return true;
    }

    bool VisitVarDecl(clang::VarDecl *VD) {
        if (!VD || VD->isImplicit()) {
            return true;
        }
        // File-scope objects only; function-local statics are scanned as part
        // of the enclosing function's body.
        if (!VD->hasGlobalStorage() || VD->isStaticLocal() ||
            VD->getParentFunctionOrMethod() != nullptr) {
            return true;
        }
        const clang::Expr *init = VD->getInit();
        if (!init) {
            return true;
        }
        const auto &sm = ctx_.getSourceManager();
        const clang::SourceLocation expLoc = sm.getExpansionLoc(VD->getLocation());
        if (expLoc.isInvalid()) {
            return true;
        }
        const std::string rawPath = sm.getFilename(expLoc).str();
        if (rawPath.empty() || !isPathInSlice(rawPath, cfg_) ||
            isTestFile(rawPath, cfg_)) {
            return true;
        }
        scanCalls(init, ctx_, tuRel_, nullptr, addrTaken_, threadSites_);
        return true;
    }

private:
    clang::ASTContext &ctx_;
    const LintConfig &cfg_;
    const std::string &tuRel_;
    std::map<std::string, StackFuncRecord> &funcs_;
    AddressTakenSet &addrTaken_;
    ThreadCreateSites &threadSites_;
};

} // namespace

void runStackGraphPass(clang::ASTContext &ctx, const LintConfig &cfg,
                       std::vector<LintDiagnostic> &diags) {
    if (cfg.outdir.empty()) {
        return;
    }
    const auto &sm = ctx.getSourceManager();
    auto entry = sm.getFileEntryRefForID(sm.getMainFileID());
    if (!entry) {
        return;
    }
    const std::string mainPath = entry->getName().str();
    if (!isPathInSlice(mainPath, cfg) || isTestFile(mainPath, cfg)) {
        return;
    }
    const std::string tuRel = makeRelativeFile(mainPath, cfg);
    if (cfg.ext_ident_headers.count(tuRel) != 0) {
        return;
    }

    std::map<std::string, StackFuncRecord> funcs;
    AddressTakenSet addrTaken;
    ThreadCreateSites threadSites(ctx, cfg);
    StackGraphVisitor visitor(ctx, cfg, tuRel, funcs, addrTaken, threadSites);
    (void)visitor.TraverseDecl(ctx.getTranslationUnitDecl());

    llvm::json::Array funcsArr;
    for (const auto &kv : funcs) {
        const StackFuncRecord &rec = kv.second;
        llvm::json::Array directArr;
        for (const std::string &callee : rec.directCallees) {
            directArr.push_back(callee);
        }
        llvm::json::Array indirectArr;
        for (const std::string &sig : rec.indirectSigs) {
            indirectArr.push_back(sig);
        }
        llvm::json::Object obj;
        obj["id"] = rec.id;
        obj["name"] = rec.name;
        obj["file"] = rec.file;
        obj["line"] = static_cast<int64_t>(rec.line);
        obj["external"] = rec.external;
        obj["frame_bytes"] = static_cast<int64_t>(rec.frameBytes);
        obj["has_vla"] = rec.hasVla;
        obj["direct_callees"] = std::move(directArr);
        obj["indirect_sigs"] = std::move(indirectArr);
        funcsArr.push_back(std::move(obj));
    }

    llvm::json::Array addrArr;
    for (const auto &item : addrTaken) {
        llvm::json::Object obj;
        obj["id"] = item.first;
        obj["sig"] = item.second;
        addrArr.push_back(std::move(obj));
    }

    llvm::json::Object root;
    root["tu"] = tuRel;
    root["call_overhead_bytes"] = static_cast<int64_t>(kStackCallOverheadBytes);
    root["functions"] = std::move(funcsArr);
    root["address_taken"] = std::move(addrArr);

    const std::string sanitizedTU = sanitizeTUFilename(tuRel);
    const std::string outPath =
        cfg.outdir + "/stackgraph." + sanitizedTU + ".json";
    std::error_code ec;
    llvm::raw_fd_ostream out(outPath, ec, llvm::sys::fs::OF_Text);
    if (ec) {
        LintDiagnostic d;
        d.rule_id = "T-LINT-ERROR";
        d.severity = "error";
        d.file = tuRel;
        d.line = 1;
        d.column = 1;
        d.message = "Failed to write stack graph file '" + outPath + "': " + ec.message();
        d.hint = "Ensure the --outdir directory exists and is writable.";
        diags.push_back(std::move(d));
    } else {
        out << llvm::json::Value(std::move(root)) << "\n";
        out.flush();
        if (out.has_error()) {
            out.clear_error();
            LintDiagnostic d;
            d.rule_id = "T-LINT-ERROR";
            d.severity = "error";
            d.file = tuRel;
            d.line = 1;
            d.column = 1;
            d.message = "Failed to flush stack graph file '" + outPath + "'";
            d.hint = "Ensure the --outdir directory has sufficient disk space.";
            diags.push_back(std::move(d));
        }
    }
    threadSites.write(tuRel, sanitizedTU, diags);
}

} // namespace tartarus

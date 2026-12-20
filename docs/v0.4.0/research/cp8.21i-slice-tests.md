# CP 8.21i: slice tests out of `internal/gates`

Item 1's sweep of every `internal/gates/*_test.go` file at the CP 8.21h commit (`dbf0fdc`), with each
file's test time from one `go test -count=1 -json ./internal/gates` run (package 128.4 s).

**Rule.** A file is *gate* when the package-level declarations its tests use, followed through
test-file helpers, reach a declaration of a non-test `internal/gates` file. Otherwise it is *slice*
when every import on that path is the standard library, and *host* when it also uses another
Tartarus package (none of which imports `internal/gates`). The sweep is a `go/ast` walk; the Go
compiler is the authority for the moved files (they compile in a package that cannot see gate
code). Its known false positive: a composite-literal field key named like a gate declaration
(`map_test.go`'s `Key:` field of `gen.ContainerRequest`).

**Moved** (28 files, 23 fixtures): every *slice* and *host* file but the three kept below; `f64mul_test.go` and
`f32dr_test.go`, whose only gate declarations are the C standard flag and the float policy flags,
now copied (`internal/slicetest/copies_test.go`, kept equal by `TestSliceTestCopiesMatch` in
`internal/gates`); and `map_test.go`, the false positive. `syncbackend_test.go` moved first and came
back: the compiler found its `DefaultSPARC32Sysroot` (an early sweep missed same-file variables).
**Kept**: `nocore_linux_test.go` (an `init`, no tests; the crash tests it guards,
`faultclass_test.go`, stay; copied into the new package), `proofcache_image_test.go` and
`scheduler_linux_test.go` (*host*: they test the proof cache and the scheduler, gate behaviour,
through the binary), and every *gate* file.

| File | Class | Time (s) | Moved | Reaches |
| :- | :- | -: | :- | :- |
| `f64mul_test.go` | gate | 31.36 | yes | cStdArgs@executil.go, fpContractOff@executil.go, i386FloatArgs@executil.go |
| `fixed_test.go` | slice | 16.68 | yes | standard library only |
| `spill_gate_test.go` | gate | 12.75 | no | RunSpill@spill.go, judgeSpillRun@spill.go, runDoctorSpill@spill.go, spillApplies@spill.go, spillDoctorGate@spill.go, ... |
| `closure_test.go` | gate | 7.51 | no | CacheInput@cache.go, Key@cache.go, gateCodeDigests@closure_gen.go, gateCodeUsable@cache.go, runnerCodeRoot@cache.go, ... |
| `str_test.go` | slice | 6.97 | yes | standard library only |
| `kernel_test.go` | gate | 6.04 | no | AllGateNames@catalogue.go, ArchTimeout@executil.go, Classify@tiermatrix.go, ExtractDiffLines@diff.go, IsVerifyGate@verify.go, ... |
| `map_test.go` | gate | 5.71 | yes | Key@cache.go |
| `syncbackend_test.go` | gate | 4.95 | no | DefaultSPARC32Sysroot@executil.go, DefaultSPARC64Sysroot@executil.go |
| `topo_test.go` | slice | 2.50 | yes | standard library only |
| `spill_test.go` | gate | 2.47 | no | TraceResult@diff.go, pagingState@verify.go, parsePagingState@verify.go |
| `fmt_test.go` | host | 2.28 | yes | internal/gen |
| `build_test.go` | gate | 2.20 | no | BuildArtifactBlob@build.go, BuildBreadcrumb@build.go, BuildBreadcrumbFile@build.go, BuildBreadcrumbSchemaVersion@build.go, BuildOptions@build.go, ... |
| `list_test.go` | slice | 2.11 | yes | standard library only |
| `adopted_test.go` | gate | 2.08 | no | AdoptOptions@adopted.go, AdoptReport@adopted.go, AdoptedBaseline@adopted.go, AdoptedBaselineFilename@adopted.go, InlineScan@inline.go, ... |
| `osclocks_test.go` | gate | 2.07 | no | depSourcePaths@executil.go, sliceSourcePaths@executil.go, uniquePaths@executil.go |
| `l5budget_test.go` | gate | 1.86 | no | CBMCVerifier@layer5.go, FormalTimeout@executil.go, backendVariant@layer5.go, cacheableGate@cache.go, cacheableReport@cache.go, ... |
| `l5parallel_test.go` | gate | 1.85 | no | CBMCVerifier@layer5.go, NoFormalSummary@verify.go, asmSymbols@asmcheck.go, gateOutput@layer1.go, l5Program@layer5.go, ... |
| `opt_test.go` | gate | 1.82 | no | depSourcePaths@executil.go, sliceSourcePaths@executil.go, uniquePaths@executil.go |
| `vec_test.go` | host | 1.67 | yes | internal/gen |
| `host_cat_test.go` | gate | 1.64 | no | depSourcePaths@executil.go, sliceSourcePaths@executil.go, uniquePaths@executil.go |
| `f32dr_test.go` | gate | 1.46 | yes | fpContractOff@executil.go |
| `pool_test.go` | slice | 1.19 | yes | standard library only |
| `os_test.go` | gate | 1.08 | no | depSourcePaths@executil.go, osModelInputs@layer5.go, rtHaltRuntimeFor@executil.go, sliceSourcePaths@executil.go, uniquePaths@executil.go |
| `ossockets_test.go` | host | 1.00 | yes | internal/lanes |
| `ring_test.go` | slice | 0.94 | yes | standard library only |
| `sort_test.go` | slice | 0.85 | yes | standard library only |
| `securezero_test.go` | host | 0.63 | yes | internal/docker |
| `page_test.go` | slice | 0.60 | yes | standard library only |
| `prng_test.go` | slice | 0.53 | yes | standard library only |
| `overlap_test.go` | host | 0.51 | yes | internal/docker |
| `f64bits_test.go` | gate | 0.34 | no | ImplLane@implprofile.go, ImplValues@implprofile.go, RenderImplDoc@implprofile.go, asmFusedOp@asmhot.go, f64RuntimeNeeded@executil.go, ... |
| `f64sum_test.go` | gate | 0.31 | no | fpContractOff@executil.go, rtMathF64Needed@executil.go |
| `execcache_test.go` | gate | 0.28 | no | CacheInput@cache.go, DecodeVerifyCacheInput@proofcache.go, ExecCacheInput@execcache.go, ExecRecord@execcache.go, ExecSession@execcache.go, ... |
| `ossignals_test.go` | host | 0.26 | yes | internal/lanes |
| `faultclass_test.go` | gate | 0.25 | no | cmdResult@executil.go, emulatorFaultClass@faultclass.go, hasAssertMarker@faultclass.go, runCmd@executil.go, runFaultClass@faultclass.go, ... |
| `selection_golden_test.go` | gate | 0.23 | no | ReadLaneProfile@laneprofile.go, SetLaneProfile@laneprofile.go, backendVariants@layer5.go, depSourcePaths@executil.go, laneAsmPaths@executil.go, ... |
| `cache_test.go` | gate | 0.22 | no | CacheInput@cache.go, CacheTreeDigest@cache.go, GateCache@cache.go, Key@cache.go, Matrix@tiermatrix.go, ... |
| `arena_test.go` | slice | 0.21 | yes | standard library only |
| `osdecls_test.go` | gate | 0.21 | no | DeriveOSDecls@osdecls.go, OSDeclLibc@osdecls.go, OSDeclThunk@osdecls.go, RenderOSDecls@osdecls.go, osDeclFuncs@osdecls.go, ... |
| `osfpenv_test.go` | gate | 0.12 | no | fpContractOff@executil.go, i386FloatArgs@executil.go |
| `hostenv_test.go` | host | 0.09 | yes | internal/lanes |
| `rtassert_test.go` | slice | 0.08 | yes | standard library only |
| `cprover_test.go` | gate | 0.06 | no | cbmcHarnessInputs@layer5.go, cbmcRuntimeInputs@layer5.go |
| `wire_test.go` | slice | 0.06 | yes | standard library only |
| `bits_test.go` | slice | 0.05 | yes | standard library only |
| `assertform_test.go` | gate | 0.04 | no | CBMCVerifier@layer5.go, CacheInput@cache.go, DefaultAssertFormTable@assertform.go, Key@cache.go, NewProofSession@proofcache.go, ... |
| `migrate_test.go` | gate | 0.03 | no | ApplyMigrateEdits@migrate.go, CompileTimeout@executil.go, ExtractBlueprint@migrate.go, MigrateOptions@migrate.go, PlanMigrate@migrate.go, ... |
| `staticchecks_test.go` | gate | 0.03 | no | runStaticChecks@staticchecks.go, staticCheckLanes@staticchecks.go, staticCheckProbe@staticchecks.go, staticCheckRule@staticchecks.go |
| `tidy_test.go` | gate | 0.03 | no | AutoTidy@tidy.go, GateCache@cache.go, GateCacheMaxAge@tidy.go, RunCacheMaxIdle@tidy.go, SweepRunCaches@tidy.go, ... |
| `execoracle_test.go` | gate | 0.02 | no | Classify@tiermatrix.go, ExtractDiffLines@diff.go, ModeRequired@tiermatrix.go, RunExecOracle@execoracle.go, firstDiffLine@execoracle.go, ... |
| `ppallowlist_test.go` | slice | 0.02 | yes | standard library only |
| `tiermatrix_test.go` | gate | 0.02 | no | AllGateNames@catalogue.go, BuildTierMatrixReport@tiermatrix.go, Cell@tiermatrix.go, Classify@tiermatrix.go, Key@cache.go, ... |
| `diff_test.go` | gate | 0.01 | no | ExtractDiffLines@diff.go, RunDiffExec@diff.go, RunLayer3SPARC64@layer3.go, TraceResult@diff.go |
| `laneprofile_test.go` | gate | 0.01 | no | DecodeLaneProfile@laneprofile.go, EncodeLaneProfile@laneprofile.go, LaneProfileFile@laneprofile.go, OSDeclLibc@osdecls.go, ReadLaneProfile@laneprofile.go, ... |
| `layer5_test.go` | gate | 0.01 | no | CBMCVerifier@layer5.go, asmSymbols@asmcheck.go, cbmcFrontendFailure@layer5.go, cbmcStdArgs@executil.go, cbmcStdLabel@executil.go, ... |
| `proofcache_test.go` | gate | 0.01 | no | DefaultProofStore@proofcache.go, FormalTimeout@executil.go, Key@cache.go, NewProofSession@proofcache.go, ProofCacheInput@proofcache.go, ... |
| `asm_runtime_test.go` | gate | 0.00 | no | checkAsmFile@asmcheck.go, readHeaderDecls@asmcheck.go |
| `asmcheck_test.go` | gate | 0.00 | no | asmAnnotRe@asmcheck.go, checkAsmFile@asmcheck.go, findInlineAsm@asmcheck.go, firstCommentBlock@asmcheck.go, inlineAsmRe@asmcheck.go |
| `asmhot_test.go` | gate | 0.00 | no | dos16FallbackSkip@asmhot.go, parseAsmCalls@asmhot.go |
| `bench_test.go` | gate | 0.00 | no | BenchReport@bench.go, parseBenchOutput@bench.go |
| `c23_test.go` | gate | 0.00 | no | IsVerifyGate@verify.go |
| `cbmcruntime_test.go` | gate | 0.00 | no | stripCFunctionDefs@layer5.go |
| `compdb_test.go` | gate | 0.00 | no | CompdbOptions@compdb.go, ParseCompdb@compdb.go, ProposedSlice@compdb.go, RunTriageCompdb@compdb.go, TriageReport@triage.go, ... |
| `cxx_contagion_test.go` | host | 0.00 | yes | internal/contract |
| `dosfallback_test.go` | gate | 0.00 | no | dosUndefinedNon64@layer2.go, is16BitOverflowOr64BitErr@layer2.go |
| `generated_test.go` | gate | 0.00 | no | annotateGeneratedDiagnostics@verify.go, applyFloorAndClaim@verify.go, sliceSourcePaths@executil.go |
| `imagereport_test.go` | gate | 0.00 | no | BudgetAddition@imagereport.go, DefaultBudgetFile@imagereport.go, EvaluateImageBudget@imagereport.go, ImageBudget@imagereport.go, ImageInspector@imagereport.go, ... |
| `implprofile_test.go` | gate | 0.00 | no | DivRounding@implprofile.go, ExtNameDeclaration@implprofile.go, ImplDocName@implprofile.go, ImplLane@implprofile.go, ImplProfile@implprofile.go, ... |
| `layer0_polyglot_test.go` | gate | 0.00 | no | tier0HeaderExternC@layer0.go |
| `layer0_test.go` | gate | 0.00 | no | VerifyLockIntegrityWithCore@layer0.go, testFileLooksNonVacuous@layer0.go |
| `layer1_test.go` | gate | 0.00 | no | AllGateNames@catalogue.go, Classify@tiermatrix.go, ModeRequired@tiermatrix.go, ModeSkip@tiermatrix.go, cxxDriverForTool@toolversions.go, ... |
| `layer4_test.go` | gate | 0.00 | no | evaluateLLVMCovSummary@layer4.go, extractUncoveredFunctions@layer4.go, fpContractOff@executil.go, layer4ProfilesFor@layer4.go, tsanArgsFor@layer4.go, ... |
| `locate_test.go` | gate | 0.00 | no | addr2lineBin@locate.go, leon3TrapDiagnostic@locate.go, objdumpBins@locate.go, parseObjdumpExcerpt@locate.go, pickStmtLine@locate.go |
| `markers_test.go` | gate | 0.00 | no | ParseAssertMarker@markers.go |
| `negprobe_test.go` | gate | 0.00 | no | Classify@tiermatrix.go, ModeSkip@tiermatrix.go, buildProfile@layer4.go, layer4Profiles@layer4.go, runNegativeProbes@negprobe.go |
| `nocore_linux_test.go` | slice | 0.00 | no | an init only |
| `nofnmacro_test.go` | host | 0.00 | yes | internal/diag, internal/docker |
| `nosuppress_test.go` | gate | 0.00 | no | scanSuppressions@nosuppress.go |
| `objmacroenum_test.go` | host | 0.00 | yes | internal/diag, internal/docker |
| `opencode_test.go` | host | 0.00 | yes | internal/docker, internal/opencode |
| `portkit_test.go` | gate | 0.00 | no | asmGlobalRe@asmcheck.go, globalNames@asmcheck.go |
| `proofcache_image_test.go` | host | 0.00 | no | internal/diag, internal/timing |
| `rehearsal_test.go` | gate | 0.00 | no | CacheTreeDigest@cache.go |
| `sanparse_test.go` | gate | 0.00 | no | ParseSanitizerTrace@sanparse.go, maxRestFrames@sanparse.go, sanitizerHeadline@sanparse.go |
| `scheduler_linux_test.go` | host | 0.00 | no | internal/envcfg |
| `siteassert_test.go` | gate | 0.00 | no | BenchAABand@bench.go, BenchReport@bench.go, BenchResult@bench.go, asmAssertCall@asmhot.go, asmCheckGate@asmhot.go, ... |
| `sites_test.go` | gate | 0.00 | no | cbmcSiteProperties@layer5.go |
| `size_test.go` | gate | 0.00 | no | addSection@size.go, chargeSection@size.go, checkSizeBudget@size.go, parseLinkRegions@size.go, readDOSSize@size.go, ... |
| `stampjustify_test.go` | gate | 0.00 | no | runL1StampJustified@stampjustify.go, scanEvidence@stampjustify.go |
| `testprograms_test.go` | gate | 0.00 | no | RunDiffExec@diff.go, TraceResult@diff.go, gateOutput@layer1.go, mergeProgramOutputs@testprograms.go, progSuffix@testprograms.go, ... |
| `thunksan_test.go` | gate | 0.00 | no | joinNote@thunksan.go, layer4Profiles@layer4.go, sanWrapperPath@thunksan.go, sanitizerLinkFlags@ossyscalls.go, thunkHookSanitizers@thunksan.go, ... |
| `tier_runtime_test.go` | gate | 0.00 | no | AllGateNames@catalogue.go, Cell@tiermatrix.go, Classify@tiermatrix.go, ModeAdvisory@tiermatrix.go, ModeSkip@tiermatrix.go, ... |
| `toolversions_test.go` | gate | 0.00 | no | AllGateNames@catalogue.go, probeVersion@toolversions.go, stampProvenance@toolversions.go |
| `triage_test.go` | gate | 0.00 | no | BuildRewriteChecklist@triage.go, ProposedSlice@compdb.go, TriageFileEntry@triage.go, TriageReport@triage.go, TriageSummary@triage.go, ... |
| `u64backend_test.go` | gate | 0.00 | no | backendVariants@layer5.go, collectBuildUnits@build.go, hotAsmOps@asmhot.go, layer4Profiles@layer4.go, parseAsmOps@asmhot.go, ... |
| `u64opt_test.go` | gate | 0.00 | no | ImplLane@implprofile.go, ImplProfile@implprofile.go, ImplValues@implprofile.go, LaneOffersU64Opt@u64opt.go, TierAllowsU64Opt@u64opt.go, ... |
| `watcommap_test.go` | gate | 0.00 | no | ParseDosFault@watcommap.go, ParseWatcomMap@watcommap.go, dmpobjBin@watcommap.go, dosFaultDiagnostic@watcommap.go, lineAt@watcommap.go, ... |

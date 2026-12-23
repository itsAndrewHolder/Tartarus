# CP 9.13c: every criterion of every finished card, checked against today's code

230 finished cards have 791 Done-when lines. Each has one row below. `7.2#3` is the third Done-when line of CP 7.2. The criterion is shortened; the card has the full text.

| Verdict | Rows | Meaning |
| :- | -: | :- |
| holds | 539 | a test or gate that runs today proves it, and did so before this checkpoint |
| fixed | 160 | nothing that runs proved it, or it was false; the check named in the row was added or repaired in CP 9.13c (6.8#6: in CP 9.13f) |
| record | 62 | a measurement or decision made once; the row names where it is written down |
| changed | 30 | a later card or ruling replaced it on purpose; the note names which |
| card | 0 | open; the note names the card that fixes it (the last three were settled in CP 9.13g) |

## How it was done

- The lines were listed by script. Independent reviewers read about six cards each (51 reports) and named the proof of each line, or "weak" or "none". Their count: 528 hold, 178 weak, 58 records, 22 changed, 5 unread.
- A card's own Verify block does not run again once the card is done, so it is no proof here. Most "weak" rows were weak for that reason: the fact was true, and nothing would have noticed it stop being true.
- Every weak, unread and changed row was then checked by hand, by running the promise against today's code. The "fixed" rows that were false say so in the note.
- `coverage.json` rows are guarded at every close and in CI by `scripts/strictness-check.sh` (kind a), so "row X is enforced" holds through it.
- A box is ticked only from this table: "holds", "fixed" and "record" are ticked. A "changed" line stays unticked and names its replacement here.

## Sample of the "holds" rows

The code each test guards was broken on a copy. Every fault was noticed.

| Lines | Fault | Test that failed |
| :- | :- | :- |
| 7.19a#1 | one paged slice left out of the spill gate | TestSpillApplies |
| 0.7#1 | the image is pulled twice | TestEnsureImagePullsOnce |
| 2.15#3 | a description over the word limit | TestUBDescriptionLength |
| 4.13#2 | the 64-bit reason text removed | TestBuildCompatibilityMatrix |
| 3.2#1 | one gate has no tier rule | TestTierMatrix |
| 8.44#2 | one feature macro removed from the list | TestFeatureTestMacrosHeaderInSync |
| 4.11#2 | the corpus digest is dropped | TestExecOracleCorpusLock |
| 1.1#3 | the line number enters the fingerprint | TestFingerprintIgnoresLine |
| 7.7#4 | a rule without its fix note | TestEveryRuleIsAgentNative |
| 8.20#2 | one gap row names another function | TestReplacementGapsShrinkOnly, TestReplacementInvariant |
| 8.11c#1 | a slice's own Windows finding is dropped | TestWinMSVCDiagnosticsKeepsSliceErrors |
| 9.13a#1 | the lock's spent count is ignored | TestAmendBudgetSurvivesDeletedState |
| 2.3#3 | an unknown address is located | TestLeon3TrapNoSymbols |
| 7.13#3 | one system call instruction changed | TestRegenerationIsClean |
| 8.19#2 | a drifted lock is not reported | TestLocksDrift |
| 8.21l#2 | the host-work lock name changed on one side | TestHostWorkLockDirMatchesScripts |
| 3.6#3 | an assert is classed as an illegal instruction | TestGuestAssertLocatedE2E |
| 8.4#3 | suggested fixes are not listed | TestFix/T-M25-R17-7 |
| 7.22#2, 7.10#3 | lanes that print different lines compare equal | TestExtractDiffLinesAndRunDiffExec, TestRunDiffExecPrograms |
| 3.9#2 | the lazy stamp gets another rule id | TestStampLazyE2E |
| 3.7#2 | the blind probe gets another rule id | TestNegProbeBlindE2E |
| 7.20#2 | the host slice does not close its handle | L5-cbmc on core/t_host |
| 4.6c#1, 8.21a#1, 7.13b#2 | new in this checkpoint: no location for a failed assert; one lane ignores a leak; one lane ignores an exit status | TestNegativeFixturesE2E/53, 104, 105; TestTestProgramsE2E/101 |

One seeded fault was not noticed and is harmless: counting a dropped Windows diagnostic twice as "dropped" changes no verdict, because each finding is one line.

## The rows

### M0

| Line | Criterion | Verdict | Proof today | Note |
| :- | :- | :- | :- | :- |
| 0.0#1 | Andrew's go-ahead for M0 is recorded in STATE.md. | changed | docs/v0.4.0/STATE.md | the go-ahead line now names the current milestone; M0 was approved and merged |
| 0.0#2 | docs/v0.4.0/checkpoints/ holds exactly 19 files (index.md, milestones.md, rev7-to-rev8.md, _TEMPLATE.md, ... | record | docs/v0.4.0/STATE.md |  |
| 0.0#3 | The repo copy of RESUME.md names docs/v0.4.0/ as canonical. | record | docs/v0.4.0/RESUME.md |  |
| 0.0#4 | The install commit docs: install v0.4.0 plan pack (CP 0.0) exists and was made after the go-ahead. | record | docs/v0.4.0/STATE.md |  |
| 0.0#5 | No deviation-permit identifier (the old DP prefix followed by a dash and a name) appears in the copied pack, ... | record | docs/v0.4.0/STATE.md |  |
| 0.1#1 | grep -rn '0\.3\.0' --include=*.go --include=Makefile --include=Dockerfile . \| grep -v ... | holds | internal/version/literal_test.go TestNoVersionLiterals |  |
| 0.1#2 | go test ./internal/version/... passes, and fails if VERSION is edited without regenerating. | holds | internal/version/version_test.go TestGeneratedMatchesVERSION |  |
| 0.1#3 | ./bin/tartarus version prints v0.3.0; make VERSION change to a scratch value changes the binary's output ... | fixed | cmd/tartarus TestCLIPromises |  |
| 0.1#4 | make build and make lint-go pass. | holds | Makefile make lint-go |  |
| 0.2#1 | go test ./internal/docker/... passes and the new test fails on a copy of the Dockerfile with a digest removed. | holds | internal/docker/dockerfile_pin_test.go TestDockerfilePinned |  |
| 0.2#2 | scripts/docker-bounded.sh build --target watcom-extractor --build-arg OW_SHA256=0000... exits non-zero with ... | record | docs/v0.4.0/STATE.md |  |
| 0.2#3 | scripts/docker-bounded.sh applies timeout, CPU/memory/PID limits (run) or a cgroup scope (build) and the ... | holds | scripts/test-docker-bounded.sh TestDockerBounded |  |
| 0.2#4 | A normal make image (bounded) still succeeds and ./bin/tartarus doctor is green. | record | docs/v0.4.0/STATE.md |  |
| 0.3#1 | The same commands pass locally. | record | docs/v0.4.0/STATE.md |  |
| 0.3#2 | After Andrew's push, gh run list --branch <PR branch> --limit 1 --json conclusion -q '.[0].conclusion' ... | record | docs/v0.4.0/STATE.md |  |
| 0.3#3 | The workflow never pulls or builds the Tartarus image. | fixed | internal/cards TestNowhereInTheRepo |  |
| 0.4#1 | The workflow file validates and every step command was run locally at least once (make doctor, make dogfood, ... | record | docs/v0.4.0/STATE.md |  |
| 0.4#2 | After Andrew's push and one workflow_dispatch, gh run list --workflow nightly.yml --limit 1 --json ... | record | docs/v0.4.0/STATE.md |  |
| 0.4#3 | The cleanup step reports 0 orphans in the run log. | record | docs/v0.4.0/STATE.md |  |
| 0.5#1 | ./bin/tartarus doctor --image tartarus:dev --image-report --json prints per-layer sizes and exits 0 on the ... | holds | .github/workflows/nightly.yml nightly.yml job image, step 'Image report' (make image-report) |  |
| 0.5#2 | A budget file with cap_bytes: 1 makes the same command exit non-zero with T-IMAGE-OVER-BUDGET. | fixed | internal/e2e TestCardCommandsE2E/image_over_budget |  |
| 0.5#3 | go test ./internal/gates/... ./internal/diag/... passes (rule has hint and explain). | holds | internal/diag/rules_test.go TestEveryRegisteredRuleHasHintAndExplain |  |
| 0.6#1 | docker buildx imagetools inspect ghcr.io/itsandrewholder/tartarus@<digest> --format '{{json .SBOM}}' is ... | holds | .github/workflows/publish-image.yml publish-image.yml step 'Check the SBOM is attached' |  |
| 0.6#2 | docker/image.digest holds a real digest and the test passes. | fixed | internal/cards TestPromisedText |  |
| 0.6#3 | An anonymous docker pull of the digest succeeds (package public). | record | docs/v0.4.0/STATE.md |  |
| 0.7#1 | With a fake docker whose image inspect fails once, exactly one docker pull <digest> runs, then the command ... | holds | internal/docker/ensure_test.go TestEnsureImagePullsOnce |  |
| 0.7#2 | TARTARUS_IMAGE=tartarus:dev ./bin/tartarus doctor never calls pull. | holds | internal/docker/ensure_test.go TestEnsureImageLocalNeverPulls |  |
| 0.7#3 | grep -rn "make image" internal cmd only appears in the developer hint, not as the primary instruction. | fixed | internal/cards TestNowhereInTheRepo | false until now: three hints said a bare "make image" |
| 0.8#1 | for t in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do GOOS=${t%/*} ... | holds | .github/workflows/ci.yml ci.yml step 'Cross-compile release targets and lint install.sh' |  |
| 0.8#2 | shellcheck install.sh is clean and scripts/test-install.sh passes (good archive installs; tampered archive ... | holds | .github/workflows/ci.yml ci.yml step 'Cross-compile release targets and lint install.sh' |  |
| 0.8#3 | go install ./cmd/tartarus from a clean GOBIN prints v0.3.0 from tartarus version. | fixed | cmd/tartarus TestCLIPromises |  |
| 0.9#1 | go test ./internal/ledger/... passes and fails on a Dockerfile copy with an extra apt-get install foo. | holds | internal/ledger/ledger_test.go TestLedgerCoversDockerfile |  |
| 0.9#2 | Every entry has a disposition and a reason or target version. | holds | internal/ledger/ledger_test.go TestLedgerEntriesValid |  |
| 0.9#3 | The md file matches the JSON (scripts/gen-foreign-deps-md.sh && git diff --exit-code docs/foreign-deps.md). | holds | internal/ledger/ledger_test.go TestForeignDepsMarkdownInSync |  |
| 0.10#1 | The new unit test passes under L4-msan for the fixed slice and the 65_ fixture fails with T-L4-MSAN. | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/65_diff_uninit_res |  |
| 0.10#2 | ./bin/tartarus check core/t_diff --phase verify passes all gates. | holds | Makefile make dogfood |  |
| 0.10#3 | go test ./... passes; the E2E fixture test for 65_ passes. | holds | Makefile make test-e2e |  |
| 0.11#1 | tartarus-core diff ... > /dev/full exits 2 (before the fix it exits 0). | holds | internal/e2e/e2e_test.go TestTartarusCoreFullDisk/diff |  |
| 0.11#2 | grep -n '(void)putchar\\|(void)fwrite' tools/tartarus-core/main.c core/t_cscan/cli/cscan_main.c finds nothing. | fixed | internal/cards TestNowhereInTheRepo |  |
| 0.11#3 | ./bin/tartarus check core/t_cscan --phase verify still passes; go test ./... passes. | holds | Makefile make dogfood (core/t_cscan in Makefile:214); make test-unit |  |
| 0.12#1 | grep -rn 'T_TIER_' --include=*.c --include=*.h --include=*.go . prints nothing. | fixed | internal/cards TestNowhereInTheRepo |  |
| 0.12#2 | ./bin/tartarus check core/t_cscan --phase verify passes all gates (including CBMC). | holds | Makefile make dogfood |  |
| 0.12#3 | go test ./... passes (triage tests included). | holds | .github/workflows/ci.yml CI Go unit tests; make test-unit |  |
| 0.13#1 | grep -n 'putc(' arch/*/*.c shows neither function calling itself. | holds | tools/tartarus-lint/src/checks_ast.cpp make lint-runtimes |  |
| 0.13#2 | make lint-runtimes exits 0 and prints only the findings listed in docs/runtime-findings.md. | changed | scripts/lint-runtimes.sh | CP 2.12 moved the list to docs/misra/own-findings.json; an unlisted finding fails |
| 0.13#3 | The recursion fixture run fails with T-L1-NO-RECURSION. | fixed | scripts/image-tests.sh: TestStandaloneImageChecks/runtime_recursion |  |
| 0.13#4 | The DOS and LEON3 lanes still pass: ./bin/tartarus check on a slice with the DOS/SPARC assert fixtures ... | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/29_dos_large_stack_frame |  |

### M1

| Line | Criterion | Verdict | Proof today | Note |
| :- | :- | :- | :- | :- |
| 1.1#1 | go test ./internal/diag/... validates a synthetic report for every registered rule against the schema. | holds | internal/diag/schema_test.go TestSchemaEveryRule |  |
| 1.1#2 | The E2E test validates all 30 negative-fixture reports. | holds | internal/e2e/e2e_test.go TestReportSchemaE2E |  |
| 1.1#3 | Two runs of the same fixture give identical fingerprints; moving the offending line does not change it. | holds | internal/diag/schema_test.go TestFingerprintIgnoresLine |  |
| 1.1#4 | report_schema is 2 in every --json output (doctor, triage and ratchet included). | fixed | cmd/tartarus TestJSONOut, TestCLIJSONPromises; internal/e2e TestCardCommandsE2E/* | false until now: export, bench, gen, guide, audit and explain had no report_schema |
| 1.2#1 | The 200-repeat unit test prints exactly one group (go test ./internal/diag -run Budget). | holds | internal/diag/budget_test.go TestBudgetGroups200 |  |
| 1.2#2 | check ... --json output has summary.total >= summary.shown and the schema validator (1.1) still passes. | holds | internal/diag/budget_test.go TestBudgetReportValidatesSchema |  |
| 1.2#3 | --max-diagnostics 0 returns the full list. | holds | internal/diag/budget_test.go TestBudgetUnlimited |  |
| 1.3#1 | Unit test TestRepeatOfAttempt: same fingerprint set twice sets repeat_of_attempt on the second report; a ... | holds | internal/diag/repeat_test.go TestRepeatOfAttempt |  |
| 1.3#2 | E2E subtest TestNegativeFixturesE2E/60_fingerprint_repeat passes (the -v output shows --- PASS for it) ... | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/60_fingerprint_repeat |  |
| 1.3#3 | An old .tartarus-state.json without the new fields still loads (TestStateBackCompat). | holds | internal/contract/state_test.go TestStateBackCompat |  |
| 1.4#1 | ./bin/tartarus check <failing fixture> --format sarif > out.sarif produces JSON that ... | holds | Makefile make sarif-validate |  |
| 1.4#2 | Every result.ruleId appears in tool.driver.rules; every partialFingerprints value equals the diagnostic's ... | holds | internal/diag/sarif_test.go TestSarifFingerprints |  |
| 1.4#3 | --json output is byte-identical to before this card (apart from fields from 1.1 to 1.3). | record | docs/v0.4.0/checkpoints/M1.md | compared the output with the commit before that card; later cards added fields on purpose, the schema test pins today's |
| 1.5#1 | fix without --apply changes no file (checked by hashing the tree before and after). | holds | internal/fix/fix_test.go TestFixDryRunNoWrite |  |
| 1.5#2 | Subtest TestNegativeFixturesE2E/59_fix_never_touches_lock passes: locked file untouched, T-FIX-LOCKED ... | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/59_fix_never_touches_lock |  |
| 1.5#3 | On an unlocked file with a missing stamp, fix --apply writes the stamp and the fast re-verify passes; ... | holds | internal/e2e/e2e_test.go TestFixApplyUnlockedE2E |  |
| 1.5#4 | Overlapping fixes are not both applied (unit test). | holds | internal/fix/fix_test.go TestFixOverlap |  |
| 1.6#1 | go test ./internal/diag -run TestEveryRuleIsAgentNative -v passes for all 143 static and each dynamic family. | holds | internal/diag/rules_test.go TestEveryRuleIsAgentNative |  |
| 1.6#2 | Temporarily deleting NoMechanicalFix from one entry makes it fail (checked locally, then restored). | holds | internal/diag/rules_test.go TestAgentNativeDetectsMissingReason |  |
| 1.6#3 | CI runs it as a named step. | holds | .github/workflows/ci.yml ci.yml step 'Every rule is agent-native (CP 1.6)' |  |
| 1.7#1 | Every failed gate in check --json output of the 30 negative fixtures has a non-empty repro (extend the 1.1 ... | holds | internal/e2e/e2e_test.go TestReportSchemaE2E |  |
| 1.7#2 | Running the repro of 03_recursion fails with T-L1-NO-RECURSION and leaves attempts unchanged. | holds | internal/e2e/e2e_test.go TestReproOnEveryFailedGateE2E |  |
| 1.7#3 | --only bogus exits 2 and lists gate names. | fixed | cmd/tartarus TestCLIPromises |  |
| 1.8#1 | The conformance test passes (go test ./internal/mcp/...). | holds | .github/workflows/ci.yml ci.yml step 'Go unit tests' |  |
| 1.8#2 | ./bin/tartarus mcp --print-config claude \| jq -e '.mcpServers.tartarus.command' succeeds. | holds | internal/e2e/transcripts/mcp_print_config_claude.txt:15 TestTranscripts/mcp_print_config_claude |  |
| 1.8#3 | A tools/call check on a failing fixture returns isError: true with the report JSON; on a passing slice ... | fixed | internal/e2e TestMCPCheckE2E |  |
| 1.8#4 | Optional manual check, if Claude Code is installed: wire it with the printed config and call explain (note ... | record | docs/v0.4.0/STATE.md |  |

### M2

| Line | Criterion | Verdict | Proof today | Note |
| :- | :- | :- | :- | :- |
| 2.1#1 | go test ./internal/gates -run 'TestSanitizerTrace' (TestSanitizerTraceASan, TestSanitizerTraceUBSan, ... | holds | internal/gates/sanparse_test.go TestSanitizerTraceASan |  |
| 2.1#2 | E2E subtest TestNegativeFixturesE2E/61_asan_located (shown as --- PASS in -v output) reports the exact file ... | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/61_asan_located |  |
| 2.1#3 | Existing sanitizer fixtures (11_, 12_, 13_, 14_) still fail with their rules and now carry a file/line. | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/11_unsigned_wrap |  |
| 2.2#1 | go test ./internal/gates -run 'TestAssertMarker' (TestAssertMarkerPaths including a path containing :, ... | changed | internal/gates TestParseAssertMarker | CP 5.8 replaced the file:line marker by a site id, so a ":" in a path cannot occur; CRLF is still tested |
| 2.2#2 | E2E: the DOS and LEON3 assert diagnostics for the new fixture have the expected file and line. | holds | internal/e2e/e2e_test.go TestGuestAssertLocatedE2E |  |
| 2.2#3 | docs/runtime-markers.md exists and the marker test passes for all runtimes. | holds | internal/gates/markers_test.go TestRuntimesKeepMarker |  |
| 2.3#1 | Unit test TestLeon3TrapLocated: canned T_LEON3_TRAP:UNALIGNED_ACCESS pc=0x40001234 plus fake tools gives the ... | holds | internal/gates/locate_test.go TestLeon3TrapLocated |  |
| 2.3#2 | E2E subtest TestNegativeFixturesE2E/62_leon3_trap_located passes and reports the load's line. | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/62_leon3_trap_located |  |
| 2.3#3 | TestLeon3TrapNoSymbols: without -g symbols (tool returns ??:0) the diagnostic falls back to the PC and ... | holds | internal/gates/locate_test.go TestLeon3TrapNoSymbols |  |
| 2.4#1 | Parser unit test TestWatcomMapLocate resolves a known cs:ip in a saved map to the expected function and ... | holds | internal/gates/watcommap_test.go TestWatcomMapLocate |  |
| 2.4#2 | E2E fixture yields T-L2-DOS-FAULT with the function name (and file/line if line tables are present). | holds | internal/e2e/e2e_test.go TestDosFaultLocatedE2E |  |
| 2.4#3 | TestEveryRuleIsAgentNative (1.6) passes with the new rule; make lint-runtimes (0.13) still passes. | holds | internal/diag/rules_test.go TestEveryRuleIsAgentNative |  |
| 2.4#4 | 32-bit DOS reports "unlocated (no fault handler in 32-bit mode)" and is not claimed as located. | holds | internal/e2e/e2e_test.go TestDos32Unlocated |  |
| 2.5#1 | go test ./internal/misra/... passes with every pinned total. | holds | internal/misra/table_test.go TestTableTotals |  |
| 2.5#2 | The file contains only the listed fields, and each summary is at most 15 words. | holds | internal/misra/table_test.go TestTableFields |  |
| 2.5#3 | No PDF text exists on disk (git status shows only the three files; /tmp holds no extract). | record | docs/v0.4.0/STATE.md |  |
| 2.6#1 | TARTARUS_MISRA_TEXTS=<file> ./bin/tartarus explain 8.1 prints the local block; unset prints none. | fixed | cmd/tartarus TestCLIPromises |  |
| 2.6#2 | ./bin/tartarus doctor --json \| jq shows doc-misra-texts with a status. | fixed | internal/e2e TestCardCommandsE2E/doctor_probes |  |
| 2.6#3 | The tracked-files test passes; go test ./... passes. | holds | internal/diag/misra_hook_test.go TestMisraHookNotShipped |  |
| 2.7#1 | Test TestCoverageAllC90Rows and TestCoverageEnforcedHasFixture: all 173 C90 guidelines have rows; zero ... | holds | internal/misra/coverage_test.go TestCoverageAllC90Rows |  |
| 2.7#2 | Test TestCoverageUndecidableEvidence: every undecidable rule names dynamic, formal or review evidence. | holds | internal/misra/coverage_test.go TestCoverageUndecidableEvidence |  |
| 2.7#3 | ./bin/tartarus explain --misra 17.2 prints category, status and evidence. | fixed | cmd/tartarus TestCLIPromises |  |
| 2.7#4 | ./bin/tartarus explain --misra --list \| wc -l shows 173 rows. | changed | cmd/tartarus TestCLIPromises | 188 rows today: the 173 C90 rows and 15 later ones; the test compares with the table |
| 2.8#1 | TestRekeyLegacyIDs: Cppcheck misra-c2012-11.7 yields T-MISRA-11.4; 17.6 yields 17.5; 21.1 yields 20.15; 21.2 ... | holds | internal/diag/misra_map_test.go TestRekeyLegacyIDs |  |
| 2.8#2 | grep -rn '2012' --include=*.go internal cmd \| grep -v misra_map finds nothing user-facing. | holds | internal/diag/misra_map_test.go TestNoC2012InUserFacingText |  |
| 2.8#3 | ./bin/tartarus check on a fixture that triggers a Cppcheck MISRA finding still reports it (go test ./... ... | holds | internal/e2e/e2e_test.go TestCppcheckMisraRekeyE2E |  |
| 2.9#1 | TestGRPLegality and TestGRPCounts pass (legality, 134/36/3, only 3 Disapplied). | holds | internal/misra/grp_test.go TestGRPCounts |  |
| 2.9#2 | TestGRPRejectsIllegalMoves: a test GRP that tries to move a Mandatory guideline, or disapply a Required one, ... | holds | internal/misra/grp_test.go TestGRPRejectsIllegalMoves |  |
| 2.9#3 | gep.md regenerates identically (scripts/gen-gep.sh && git diff --exit-code docs/misra/gep.md). | holds | internal/misra/grp_test.go TestGEPInSync |  |
| 2.9#4 | ./bin/tartarus explain --misra 8.1 shows original and Tier 0 category. | fixed | cmd/tartarus TestCLIPromises |  |
| 2.10#1 | ./bin/tartarus doctor --impl-profile --json prints values for each lane that runs here and "not probed: ... | fixed | internal/gates TestImplProfile |  |
| 2.10#2 | A doc exists for each probed lane; values differ where lanes differ (for example long is 4 bytes on DOS and ... | holds | internal/e2e/e2e_test.go TestImplProfileE2E |  |
| 2.10#3 | The 31-character probe passes on every lane; the nightly job regenerates the docs with no diff. | holds | internal/e2e/e2e_test.go TestImplProfileE2E |  |
| 2.10a#1 | make image builds with the four .lib files in /opt/watcom/lib286/, from the same pinned snapshot. | fixed | scripts/image-tests.sh: TestWatcomFloatLibraries |  |
| 2.10a#2 | The double fixture passes L2-dos with arch dos16; docs/impl/l2-dos16.md says float is available. | holds | internal/e2e/e2e_test.go TestDOS16FloatFixture |  |
| 2.10a#3 | The undefined-external fixture fails 16-bit with T-L2-DOS16-LINK and the linker's message; the fallback ... | holds | internal/e2e TestDOS16LinkFailFixture; internal/gates dosfallback_test.go |  |
| 2.10a#4 | TestImplProfileE2E asserts l2-dos16 has float_available=true; dos_32bit_fallback and all negative fixtures ... | holds | internal/e2e/e2e_test.go TestImplProfileE2E |  |
| 2.11#1 | The three fixtures fail with T-L1-SUPPRESSION (two) and T-L0-DEVIATION-FORBIDDEN (one). | holds | internal/e2e/e2e_test.go TestSuppressionFixtures |  |
| 2.11#2 | IsSuppressedMisraID returns true only for GRP-Disapplied guidelines; no other suppression list exists (grep ... | holds | internal/diag/misra_map_test.go TestSuppressedDerivedFromGRP |  |
| 2.11#3 | make dogfood and go test ./... still pass; TestEveryRuleIsAgentNative passes with the new rules. | holds | internal/diag/rules_test.go TestEveryRuleIsAgentNative |  |
| 2.12#1 | go test ./internal/misra -run OwnFindings passes (owners exist in the index). | holds | internal/misra/own_findings_test.go TestOwnFindings |  |
| 2.12#2 | scripts/check-shrink-only.sh docs/misra/own-findings.json passes, and fails after a test copy gains an entry. | fixed | internal/closescripts TestStandaloneScripts/shrink-only |  |
| 2.12#3 | make dogfood passes and no global or file-wide suppression list exists in internal/diag/misra_map.go. | holds | internal/diag/misra_map_test.go TestSuppressedDerivedFromGRP |  |
| 2.12#4 | The 21.6/21.8 findings in t_assert_fail are listed with owner 3.5. | changed | internal/misra own_findings_test.go | CP 3.5 fixed both findings; the test forbids their return |
| 2.13#1 | ./bin/tartarus audit examples/ringbuf --gcs --json \| jq '.summary' lists counts that sum to 173. | holds | internal/e2e/audit_locks_test.go TestAuditGCSGoldenE2E |  |
| 2.13#2 | Every row has owner_checkpoint or evidence reference when not compliant. | holds | internal/audit/gcs_test.go TestGCSGolden |  |
| 2.13#3 | A fixture slice with a deviations/ directory makes audit --gcs exit non-zero; --strict exits non-zero on the ... | fixed | internal/e2e TestCardCommandsE2E/gcs_deviation_fails, gcs_strict_fails, gcs_clean |  |
| 2.14#1 | go test ./internal/misra -run Mechanism passes (checkpoint ids and guideline numbers resolve). | holds | internal/misra/mechanisms_test.go TestMechanismRefsResolve |  |
| 2.14#2 | The md regenerates identically; each of the eight rows has reasoning and banned loopholes where applicable. | fixed | internal/misra mechanisms_test.go |  |
| 2.14#3 | grep -in 'permit\\|deviation' docs/misra/mechanisms.md finds only statements that none exist. | holds | internal/misra/mechanisms_test.go TestMechanismRefsResolve |  |
| 2.15#1 | go test ./internal/misra -run UB passes (guideline numbers and gate ids resolve). | holds | internal/misra/ub_test.go TestUBRefsResolve |  |
| 2.15#2 | ./bin/tartarus audit --ub --json \| jq '.covered,.residual\|length' prints the two counts. | fixed | cmd/tartarus TestCLIJSONPromises |  |
| 2.15#3 | Every item has a description of at most 12 words in your own wording. | holds | internal/misra/ub_test.go TestUBDescriptionLength |  |
| 2.15a#1 | L1-c23-forward appears in the verify gate list and in --only; the report on core/t_json shows 21 gates. | changed | internal/gates TestEveryGateHasOnly | 29 gates today; the gate and --only are still checked |
| 2.15a#2 | Every core/* slice and every examples/* slice passes the new gate (make dogfood), arch/dos untouched. | holds | Makefile make dogfood |  |
| 2.15a#3 | Fixture 78_c23_keyword_ident fails L1-c23-forward with T-C23-FORWARD at the identifier's line and passes ... | holds | internal/e2e/e2e_test.go TestC23KeywordFixture |  |
| 2.15a#4 | T-C23-FORWARD maps to L1-c23-forward in gateFor, so audit --gcs counts it as evidence, not as unknown. | holds | internal/audit/gcs_test.go TestGateForC23Forward |  |
| 2.15a#5 | No "20-gate"/"20 gates" text is left in the five prose sites or the four E2E assertions. | record | docs/v0.4.0/STATE.md |  |
| 2.16#1 | Every guideline marked enforced (compiler) has a fixture directory that fails at the expected gate ... | fixed | internal/misra TestCompilerEvidenceRows |  |
| 2.16#2 | go test ./internal/misra passes (no enforced row without a fixture). | holds | internal/misra/coverage_test.go TestCoverageEnforcedHasFixture |  |
| 2.16#3 | At least the Rev 7 candidates that really fail are recorded; those that do not are listed in STATE.md notes ... | record | docs/v0.4.0/STATE.md |  |
| 2.17#1 | Locks created before this card still verify (go test ./internal/contract/..., existing core/* verify). | holds | internal/contract/review_test.go TestOldLocksStillVerify |  |
| 2.17#2 | The two fixtures fail with the expected rules. | holds | internal/e2e/review_test.go TestReviewFixtures/80_review_drift |  |
| 2.17#3 | tartarus review examples/ringbuf --directive 4.1 --evidence "..." then audit --gcs shows Dir 4.1 compliant ... | holds | internal/e2e/review_test.go TestReviewFlowE2E |  |
| 2.18#1 | go test ./internal/misra -run Directive passes: 19 rows, owners exist, evidence kinds set. | changed | internal/misra TestDirectiveRows | 20 rows since CP 9.13 added Dir 5.3 |
| 2.18#2 | ./bin/tartarus audit examples/ringbuf --gcs --json \| jq '[.rows[]\|select(.id\|startswith("Dir"))]\|length' ... | holds | internal/e2e/audit_locks_test.go TestAuditGCSGoldenE2E |  |
| 2.18#3 | No directive has an empty owner or evidence kind. | holds | internal/misra/directives_test.go TestDirectiveRows |  |

### M3

| Line | Criterion | Verdict | Proof today | Note |
| :- | :- | :- | :- | :- |
| 3.1#1 | Every existing core/* and examples/* lock still verifies (go test ./internal/contract/... plus ... | fixed | internal/contract TestOldLocksStillVerify |  |
| 3.1#2 | The table tests above pass, including rejection of _POSIX_C_SOURCE in a portable slice. | holds | internal/contract/manifest_v2_test.go TestManifestV2/v2_portable_feature_macro |  |
| 3.1#3 | Changing compliance after the lock fails with T-L0-CONTRACT-DRIFT. | fixed | internal/audit TestLocksTierChange |  |
| 3.1#4 | CurrentRulebookRev is still 3. | holds | internal/contract/contract_test.go TestProvenanceFieldsAndV010Compat |  |
| 3.2#1 | go test ./internal/gates -run TierMatrix passes (all gates classified, Tier 0 no skips, reasons present). | holds | internal/gates/tiermatrix_test.go TestTierMatrix |  |
| 3.2#2 | Adding a fake gate literal in a scratch copy makes the test fail (checked locally). | holds | internal/gates/tiermatrix_test.go TestEveryGateIsClassified |  |
| 3.2#3 | ./bin/tartarus explain --tiers --json \| jq '.gates\|length' equals len(AllGateNames()). | fixed | cmd/tartarus TestCLIJSONPromises |  |
| 3.3#1 | ./bin/tartarus check examples/ringbuf --phase verify --json \| jq ... | holds | internal/e2e/provenance_test.go TestProvenanceE2E |  |
| 3.3#2 | A gate that ran clang shows a toolchain_version string; an L4-win-llp64 run with the SDK shows two entries ... | fixed | internal/e2e TestPassingFixturesE2E/* | every passing fixture must name its clang version |
| 3.3#3 | Unknown targets entry fails manifest validation; go test ./internal/lanes/... passes. | holds | internal/lanes/lanes_test.go TestUnknownTargetRejected |  |
| 3.4#1 | ./bin/tartarus check testdata/asm_ok --phase verify passes; the .S object is linked on native lanes ... | holds | internal/e2e/asm_test.go TestAsmFixtures/asm_ok |  |
| 3.4#2 | The three negative fixtures fail with T-L1-ASM-INLINE, T-L1-ASM-UNDOCUMENTED, T-L1-ASM-UNDECLARED. | holds | internal/e2e/asm_test.go TestAsmFixtures/{82_asm_inline,83_asm_undocumented,84_asm_undeclared} |  |
| 3.4#3 | A .asm in a slice whose targets includes x86_64-gcc is rejected by the manifest; TestEveryGateIsClassified ... | holds | internal/e2e/asm_test.go TestAsmRejectedForNativeTargets |  |
| 3.4#4 | audit --gcs on asm_ok shows Dir 4.3 enforced and Dir 4.2 evidence-missing until tartarus review adds the ... | holds | internal/e2e/asm_test.go TestAsmAuditDirs |  |
| 3.5#1 | The guest-assert fixture (2.2) reports the right file/line on native, musl, ASan, L3-sparc-user, ... | holds | internal/e2e/e2e_test.go TestGuestAssertLocatedE2E |  |
| 3.5#2 | grep -n 'fprintf\\|abort' include/tartarus_runtime.c finds nothing; own-findings.json no longer lists the ... | holds | internal/misra/own_findings_test.go TestOwnFindings |  |
| 3.5#3 | The new .S/.asm files pass the T-L1-ASM-* checks (make lint-runtimes). | holds | internal/gates/asm_runtime_test.go TestRuntimeAsmIsolation |  |
| 3.5#4 | go test ./... and make dogfood pass. | holds | Makefile make dogfood |  |
| 3.6#1 | go test ./internal/gates -run Signal passes (SIGSEGV decodes to signal_segv, SIGABRT to signal_abrt). | holds | internal/gates/faultclass_test.go TestSignalSegv |  |
| 3.6#2 | Every rule in the registry has a valid default class; every diagnostic of the 30 negative fixtures validates ... | holds | internal/e2e/e2e_test.go TestReportSchemaE2E |  |
| 3.6#3 | A fixture killed by the assert trap (3.5) reports class assert, not signal_ill. | holds | internal/e2e/e2e_test.go TestGuestAssertLocatedE2E |  |
| 3.6#4 | GOOS=windows go build ./cmd/tartarus still succeeds. | holds | .github/workflows/ci.yml CI: Cross-compile release targets and lint install.sh |  |
| 3.7#1 | negprobe_ok passes verify; its report shows the probe ran with the expected class. | holds | internal/e2e/e2e_test.go TestNegProbeOKE2E |  |
| 3.7#2 | 57_negprobe_tamper fails with T-L0-CONTRACT-DRIFT; the blind-probe fixture fails with T-L4-NEGPROBE-PASSED. | holds | internal/e2e/e2e_test.go TestNegProbeBlindE2E |  |
| 3.7#3 | Existing locks verify unchanged (go test ./internal/contract/...). | holds | internal/contract/negprobe_test.go TestOldLocksStillVerify |  |
| 3.8#1 | ./bin/tartarus check core/t_pcheck --phase verify passes all gates, including CBMC, after the change. | holds | Makefile make dogfood |  |
| 3.8#2 | The three fixtures fail with T-STAMP-TIER-MISMATCH; a schema=1 stamp on a v2 manifest fails ... | holds | internal/e2e/e2e_test.go TestStampTierMismatchE2E |  |
| 3.8#3 | fix --apply writes a correct v2 stamp for a missing one. | holds | internal/e2e/e2e_test.go TestFixWritesV2StampE2E |  |
| 3.8#4 | make dogfood passes (all cores still verify with v1 stamps). | holds | Makefile make dogfood |  |
| 3.9#1 | The unit tests pass for every profile row. | fixed | internal/stamp TestUnjustifiedProfiles |  |
| 3.9#2 | The lazy-stamp fixture reports T-STAMP-UNJUSTIFIED; a slice with no non-portable stamps never runs the gate ... | holds | internal/e2e/e2e_test.go TestStampLazyE2E |  |
| 3.9#3 | TestEveryGateIsClassified and TestEveryRuleIsAgentNative pass. | holds | internal/gates/tiermatrix_test.go TestEveryGateIsClassified |  |
| 3.10#1 | The three contagion fixtures fail with T-L0-TIER-CONTAGION at the L0 stage, before any sandbox gate runs. | holds | internal/e2e/e2e_test.go TestContagionFixtures |  |
| 3.10#2 | The upward dependency (higher tier on portable) passes. | holds | internal/e2e/e2e_test.go TestContagionUpwardAllowed |  |
| 3.10#3 | Existing multi-slice setups (core dependencies, examples/*) are unaffected (go test ./internal/contract/..., ... | holds | Makefile make dogfood |  |
| 3.11#1 | A c99_strict fixture prints the banner, lists its non-portable files and the gates skipped by the matrix; ... | holds | internal/compliance/report_test.go TestBannerForNonPortable |  |
| 3.11#2 | examples/ringbuf prints portable_ratio=100% and no banner. | holds | internal/compliance/report_test.go TestNoBannerForPortable |  |
| 3.11#3 | tartarus export of a non-portable slice carries the banner; a portable export does not (byte-identical to ... | holds | internal/export/export_test.go TestExportBanner |  |
| 3.11#4 | The schema validator still passes. | holds | internal/e2e/e2e_test.go TestReportSchemaE2E |  |
| 3.12#1 | Dry-run on a copy of examples/ringbuf writes nothing and prints the planned manifest, stamp and lock changes. | holds | internal/e2e/upgrade_test.go TestUpgradeE2E |  |
| 3.12#2 | After --apply, the copy verifies with the 0.4.0-labelled binary; a second --apply reports no changes. | holds | internal/e2e/upgrade_test.go TestUpgradeE2E |  |
| 3.12#3 | A copy with a modified locked test (beyond the stamp line) makes upgrade exit non-zero and leave every file ... | holds | internal/e2e/upgrade_test.go TestUpgradeRefusesModifiedTest |  |
| 3.12#4 | 64_version_skew fails with T-L0-VERSION-SKEW; max_amendments usage is unchanged by the upgrade. | holds | internal/e2e/upgrade_test.go TestUpgradeE2E |  |

### M4

| Line | Criterion | Verdict | Proof today | Note |
| :- | :- | :- | :- | :- |
| 4.0a#1 | (see the card) | fixed | internal/closescripts TestStandaloneScripts/visibility-outside, visibility-inside |  |
| 4.0a#2 | (see the card) | changed | internal/audit TestCleanRoomEvidenceAudit | the two fixtures are tested; CP 4.0c ended the second clause |
| 4.0a#3 | (see the card) | holds | Makefile make test-unit |  |
| 4.0b#1 | (see the card) | changed | docs/v0.4.0/plan.md | replaced by the ruling of 2026-12-06 |
| 4.0b#2 | tartarus check core/t_sha256 --phase verify --json and core/t_lock pass all gates (incl. CBMC with ... | fixed | internal/cards TestPromisedFacts; make dogfood |  |
| 4.0b#3 | t_sha256_status_t has ERR_FINALIZED and ERR_CAPACITY, no t_secure_zero inside sha256_compress, longest ... | fixed | internal/cards TestPromisedFacts; core/t_sha256/test_t_sha256.c | the speed comparison is a private record; the code half is tested |
| 4.0b#4 | make dogfood and go test ./... pass; 0 orphans. | holds | Makefile make dogfood |  |
| 4.0c#1 | (see the card) | changed | docs/v0.4.0/plan.md | as 4.0b#1 |
| 4.0c#2 | tartarus check core/t_json --phase verify --json and core/t_lock pass all gates (incl. CBMC depth & escape ... | holds | Makefile make dogfood |  |
| 4.0c#3 | All five benchmark profiles beat/match the reference JSON tokenizer (>= 1.00×) in core/t_json/BENCH.md; ... | record | core/t_json/BENCH.md | THIRD-PARTY-NOTICES.md is absent from the tree (deleted, docs/v0.4.0/STATE.md:2309); the ratios are self-reported in BENCH.md with a private harness. |
| 4.0c#4 | make dogfood and go test ./... pass; 0 orphans. | holds | Makefile make dogfood |  |
| 4.1#1 | Tier 1 fixture verifies green on the native lanes and shows DOS as skipped (non-portable 64-bit) in the JSON ... | fixed | internal/e2e TestPassingFixturesE2E/tier1_lp64_ok |  |
| 4.1#2 | A lane whose profile records a 32-bit unsigned long is never offered the header (negative test); the header ... | holds | internal/gates/u64opt_test.go TestU64OptGuard/lane_not_offered |  |
| 4.1#3 | The Tier 0 fixture fails with the Tier 1 diagnostic; go test ./... passes. | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/31_tier0_u64opt |  |
| 4.2#1 | Each dialect fixture passes its gates; the same fixture declared as Tier 0 fails L1 with the C89 diagnostics. | fixed | internal/e2e TestPassingFixturesE2E/dialect_c99, dialect_c11, dialect_c17 |  |
| 4.2#2 | The report lists the standard used per gate. | fixed | internal/e2e TestPassingFixturesE2E/dialect_* |  |
| 4.2#3 | TestStdFlagTotal passes for all sixteen names in contract.ComplianceNames (the six C++ names from 4.6a), and ... | fixed | internal/cards TestNowhereInTheRepo; internal/contract TestStdFlagTotal | false until now: the bench gate had two literals |
| 4.2#4 | Tier 0 behaviour is byte-for-byte unchanged (existing core/* slices still verify). | holds | Makefile make dogfood |  |
| 4.3#1 | tartarus check JSON for each dialect fixture lists the floor set size and every guideline's enforcement state. | fixed | internal/e2e TestPassingFixturesE2E/* |  |
| 4.3#2 | A waiver without a reason fails go test. | holds | internal/diag/misra_floor_test.go TestWaiverRequiresReason |  |
| 4.3#3 | The Tier 0 floor is unchanged. | holds | internal/diag/misra_floor_test.go TestFloorFor/portable |  |
| 4.4#1 | The C23 fixture passes; JSON has claim: none. | fixed | internal/e2e TestPassingFixturesE2E/dialect_c23 |  |
| 4.4#2 | Declaring c23_strict with a MISRA-claim field (for example in the audit) is rejected by the contract ... | fixed | internal/contract c23_test.go | false until now: the claim was accepted and dropped; every unknown manifest key was |
| 4.4#3 | go test ./... green. | holds | Makefile make test-unit |  |
| 4.5#1 | Inventory in JSON lists extension kinds with counts for the fixture. | fixed | internal/e2e TestPassingFixturesE2E/dialect_gnu11 |  |
| 4.5#2 | The analyzer negative fixture fails with a file:line diagnostic. | fixed | internal/e2e TestNegativeFixturesE2E/42_gnu_analyzer_double_free |  |
| 4.5#3 | doctor reports the analyzer probe. | fixed | internal/e2e TestCardCommandsE2E/doctor_probes |  |
| 4.6#1 | The float fixture fails with T-L1-KERNEL-NO-FLOAT and a fix hint. | fixed | internal/e2e TestNegativeFixturesE2E/32_kernel_float_fail |  |
| 4.6#2 | The OK fixture passes with musl/msan reported skipped. | fixed | internal/e2e TestPassingFixturesE2E/kernel_ok |  |
| 4.6#3 | TestEveryRuleIsAgentNative (1.6) still passes with the new rule. | holds | internal/diag/rules_test.go TestEveryRuleIsAgentNative |  |
| 4.6a#1 | A manifest with compliance: cxx17_strict, one .cpp source, one .cpp test and a .hpp header validates; the ... | fixed | internal/contract cxx_test.go |  |
| 4.6a#2 | explain --tiers --json lists the six C++ names and gives every gate a cell for each; the matrix test is ... | fixed | cmd/tartarus TestCLIJSONPromises |  |
| 4.6a#3 | TestStdFlagTotal passes with -std=c++NN for the three ISO C++ names and -std=gnu++NN for the three GNU C++ ... | fixed | internal/contract cxx_test.go, stdflag_test.go |  |
| 4.6a#4 | TestCxxContagion refuses a C slice that depends on a C++ slice and allows the reverse toward a ... | holds | internal/slicetest/cxx_contagion_test.go TestCxxContagion |  |
| 4.6b#1 | check testdata/dialect_cxx17 passes L1-gcc, L1-clang, L1-clang-tidy and L1-tartarus-lint, each summary ... | fixed | internal/e2e TestPassingFixturesE2E/dialect_cxx17 | false until now: the fixture did not link |
| 4.6b#2 | L1-cppcheck-misra, L1-c23-forward, L2-dos, both L3-sparc-* and L4-musl show skipped with a reason, never ... | holds | internal/gates/layer1_test.go TestCxxGates |  |
| 4.6b#3 | Declaring the same .cpp source under c17_strict fails at the contract with the extension error. | fixed | internal/e2e TestNegativeFixturesE2E/52_cxx_source_as_c_tier |  |
| 4.6b#4 | TestCxxDialectRouting proves no C++ build reaches the -std=c89 path, and grep -rn 'std=c89' internal/gates ... | fixed | internal/cards TestNowhereInTheRepo; internal/gates TestCxxDialectRouting |  |
| 4.6c#1 | cbmc_cxx_ok passes L5-cbmc with --cpp11 named in the gate summary; the assertion-failure fixture fails it ... | fixed | internal/e2e TestNegativeFixturesE2E/53_cbmc_cxx_assert_fail; internal/gates TestLocateAssertFailures; internal/e2e TestPassingFixturesE2E/cbmc_cxx_ok | false until now: outside Tier 0 a failed t_assert was reported in a temporary copy of the runtime, not at its line |
| 4.6c#2 | A harness CBMC's frontend cannot model reports skipped with a reason naming the construct and its file:line, ... | holds | internal/gates/layer5_test.go TestCbmcCxx/classify_invariant_violation_honest_skip |  |
| 4.6c#3 | A GNU tier's L5-cbmc runs with --gcc and its summary says so. | holds | internal/gates/layer5_test.go TestCbmcCxx/std_flags |  |
| 4.6c#4 | docs/foreign-deps.json carries the probe and the limit; go test ./... is green. | fixed | internal/cards TestPromisedText |  |
| 4.6d#1 | check examples/cxx_ringbuf passes, with the C-only gates reported skipped and a reason, and claim: none ... | fixed | internal/e2e TestPassingFixturesE2E/cxx_ringbuf |  |
| 4.6d#2 | triage on a C++ source tree proposes cxx17_strict and no longer offers extern "C"/foreign_quarantine as the ... | fixed | internal/e2e TestTriageMixedRepoE2E; internal/gates triage_test.go | false until now: the entry said foreign_quarantine and the text said the opposite |
| 4.6d#3 | explain --tiers shows the six C++ columns, and TestPositiveExamplesE2E/cxx_ringbuf passes. | fixed | cmd/tartarus TestCLIPromises |  |
| 4.6d#4 | The guide and persona text present C89 as an offer and say a C++ slice gets full QC. | fixed | internal/cards TestPromisedText |  |
| 4.7#1 | docs/foreign-deps.md lists bison and flex with version, reason and disposition; the 0.9 CI check passes. | holds | internal/ledger/ledger_test.go TestLedgerCoversDockerfile |  |
| 4.7#2 | The size report shows the delta and the image stays under 4.5 GB. | fixed | internal/e2e TestCardCommandsE2E/image_within_budget; scripts/drift-check.sh image-budget |  |
| 4.7#3 | The fixture reports a finding on the generated file and passes only when the whole slice declares quarantine ... | fixed | internal/e2e TestGeneratedFindingE2E; internal/contract TestGeneratedQuarantineDeclared |  |
| 4.8#1 | The reference project's and a Make/Bear-style compdb import into proposals with the right flags and dialect ... | holds | internal/gates TestCompdbImport |  |
| 4.8#2 | Malformed or empty compdb gives a diagnostic, exit 2, not a panic. | holds | internal/gates TestCompdbImport |  |
| 4.8#3 | Plain triage <dir> output is unchanged. | holds | internal/gates/triage_test.go TestTriageFormatHumanBackwardCompatible |  |
| 4.9#1 | The reference-shaped project is adopted green. Pass criterion: the upstream test_cmd exits 0 (recorded as ... | fixed | internal/e2e TestAdoptedFixturesE2E/adopted_kv |  |
| 4.9#2 | The mixed project's C++17 TU is built, exercised and reported as a sibling cxx17_strict slice with real ... | fixed | internal/e2e TestAdoptedFixturesE2E/adopted_mixed |  |
| 4.9#3 | An adopted slice declared as a dependency of a Tier 0 slice is rejected. | holds | internal/contract/tiers_test.go TestAdoptedNotTier0Dependency |  |
| 4.9#4 | The mixed fixture's C++ TUs compile and run under adopted mode: the sibling C++ slice carries no MISRA claim ... | fixed | internal/e2e TestAdoptedFixturesE2E/adopted_mixed |  |
| 4.9#5 | The export-generated <slice>.hpp compiles as C++17 in a consumer TU that includes it directly. | holds | internal/gates/adopted_test.go TestAdoptCpp17Consumer/hpp |  |
| 4.9#6 | adopt --fuzz <harness> reports against the baseline; without --fuzz no fuzzing runs. | fixed | internal/e2e TestAdoptedFixturesE2E/adopted_fuzz |  |
| 4.10#1 | New-leak fixture fails with the regression rule and counts. | fixed | internal/e2e TestAdoptedFixturesE2E/adopted_newleak |  |
| 4.10#2 | A fixture with one fewer finding passes and lowers the stored baseline. | holds | internal/contract/ratchet_test.go TestAdoptedRatchet/improvement_lowers_baseline |  |
| 4.10#3 | Table-driven tests cover equal, lower, higher and new-rule cases. | holds | internal/contract/ratchet_test.go TestAdoptedRatchet/equal_lower_higher_new_rule |  |
| 4.11#1 | The identical-program corpus passes; the differing case fails with the diff line. | holds | internal/gates/execoracle_test.go TestExecOracleRunCases/differing_stdout_fails |  |
| 4.11#2 | Editing a corpus file without re-locking fails the lock check. | holds | internal/contract/execoracle_test.go TestExecOracleCorpusLock |  |
| 4.11#3 | legacy_oracle behaviour is unchanged. | holds | internal/gates/execoracle_test.go TestLegacyOracleUnchanged |  |
| 4.12#1 | The fixture migrates to Tier 0 and verifies green with the tier recorded. | fixed | internal/e2e TestMigrateE2E | false until now for a header with the usual linkage guard |
| 4.12#2 | Declaring a weaker tier afterwards fails with T-TIER-REGRESSION. | holds | internal/contract/tierratchet_test.go TestLoadManifestEnforcesTierRatchet |  |
| 4.12#3 | migrate --dry-run changes no file (hash check in the test). | holds | internal/gates/migrate_test.go TestMigrateDryRunChangesNothing |  |
| 4.13#1 | build examples/ringbuf produces artifacts and BUILD.json for native, dos and sparc. | holds | internal/gates/build_test.go TestBuildRingbufSandboxReproducible/native |  |
| 4.13#2 | A Tier 1 slice for dos is refused with the reason. | holds | internal/gates/build_test.go TestBuildCompatibilityMatrix |  |
| 4.13#3 | Artifacts are reproducible: each target build zeroes timestamps and the build-id (-Wl,--build-id=none, ... | holds | internal/gates/build_test.go TestBuildRingbufSandboxReproducible |  |
| 4.14#1 | All ten personas print with a status line; --persona list lists them. | holds | cmd/tartarus/guide_test.go TestCmdGuidePersona/all_ten_personas_human |  |
| 4.14#2 | A test fails if a persona names a nonexistent subcommand. | holds | internal/diag/guide_test.go TestPersonaNamesExistingSubcommands |  |
| 4.14#3 | No persona text contains "deviation permit" or MISRA text. | holds | internal/diag/guide_test.go TestPersonaNoPermitOrDeviation |  |
| 4.15#1 | tartarus gen check testdata/gen_container passes on committed output and fails after editing a generated file. | holds | internal/gen/gen_test.go TestGenCheck/committed_output_passes |  |
| 4.15#2 | A stub template that emits a function-like macro is rejected by the framework test. | holds | internal/gen/gen_test.go TestGenFramework/rejects_function_like_macro |  |
| 4.15#3 | The manifest records the command and the lock covers inputs and outputs; go test ./... passes. | holds | internal/contract/generated_test.go TestGeneratedLockHashesAndDrift |  |

### M5

| Line | Criterion | Verdict | Proof today | Note |
| :- | :- | :- | :- | :- |
| 5.1#1 | t_cycles_* links and runs on native, DOS and LEON3 lanes (L2/L3 gates green). | holds | internal/gates/doctor.go TestDoctorE2E |  |
| 5.1#2 | The .S files pass the isolated-.S checks from 3.4 and appear in the audit's review-attestation list (2.17). | changed | internal/export TestCycleSourcesInAttestationList | CP 8.21c: the DOS and LEON3 counters are C now, so only the x86 file is attested |
| 5.1#3 | No <time.h> or permit appears anywhere in the change (grep test). | fixed | internal/cards TestNowhereInTheRepo |  |
| 5.2#1 | tartarus bench examples/ringbuf --json returns median, p95 and cycles/byte. | fixed | internal/e2e TestCardCommandsE2E/bench_figures |  |
| 5.2#2 | Three runs agree within ±3%. | holds | internal/gates/bench_test.go TestBenchRepeatStability/within_3_percent |  |
| 5.2#3 | The harness header passes L1 as Tier 0 code. | fixed | internal/e2e TestCardCommandsE2E/bench_harness_lints | false until now: 14 findings since CP 8.13 |
| 5.3#1 | Negative fixture fails with T-L4-SIZE-BUDGET and numbers. | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/33_size_budget |  |
| 5.3#2 | A slice without a budget reports sizes and passes. | holds | internal/e2e/e2e_test.go TestSizeDOSFallback |  |
| 5.3#3 | Two runs give identical sizes. | fixed | scripts/image-tests.sh: TestSizeDeterministic |  |
| 5.4#1 | Negative fixture fails with the callee named. | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/34_asm_call_cliff |  |
| 5.4#2 | A hot function with only inlined arithmetic passes on the existing lanes (native x86-64/i386, DOS 16/32 Open ... | holds | internal/e2e/e2e_test.go TestAsmCheckPositiveE2E |  |
| 5.4#3 | Gate adds under 1 s to a verify (measured, reported). | holds | internal/e2e/e2e_test.go TestAsmCheckPositiveE2E |  |
| 5.5#1 | Slow fixture fails with ratio below 1.00; passing fixture passes. | holds | internal/gates/bench_test.go TestBenchRatioStability/regression |  |
| 5.5#2 | check does not run the timed gate (report shows it absent). | holds | internal/gates/verifyonly_test.go TestEveryGateHasOnly |  |
| 5.5#3 | Ratio repeats within ±3% across three runs. | holds | internal/gates/bench_test.go TestBenchRatioStability/within_3_percent |  |
| 5.6#1 | Second check of core/t_lock completes in under 1 s with all gates cached. | fixed | internal/e2e TestSecondCheckIsCachedE2E |  |
| 5.6#2 | Editing any source, dependency, flag or the image digest changes the key (test). | holds | internal/gates/cache_test.go TestGateCache/key_changes |  |
| 5.6#3 | A failing gate is not written to the cache; --no-cache re-runs everything. | holds | internal/gates/cache_test.go TestGateCache/failure_never_cached |  |
| 5.7#1 | docs/bench/assert-baseline.json exists, describes the macro build, and holds bench medians, the A/A band, ... | holds | internal/gates/siteassert_test.go TestSiteAssertGate/prototype_cores |  |
| 5.7#2 | t_assert, t_hot_assert and t_assert_fail_at exist only as ordinary out-of-line functions; no macro and no ... | changed | internal/gates TestRuntimesKeepMarker | CP 5.10 finished the move: the old names are gone |
| 5.7#3 | The site trap prints TARTARUS_ASSERT site=<hex> through t_rt_write, then t_rt_trap, with no __FILE__, ... | holds | internal/slicetest/rtassert_test.go TestRtAssertGoldenBytes |  |
| 5.7#4 | The open-coded copy is regenerated and diffed, passes every Tier 0 gate, and matches the function form's ... | holds | internal/slicetest/opencode_test.go TestAssertOpenCodeParity/identical_output |  |
| 5.7#5 | prototype_cores passes: ≥ 1.00× on t_sha256, t_json, t_lock; zero calls to t_assert/t_hot_assert in every ... | changed | internal/gates TestSiteAssertGate/prototype_cores (make test-timing) | Andrew 2026-12-08: within the A/A spread counts as equal |
| 5.8#1 | The site id is deterministic across line and function moves, changes when the condition or ordinal changes, ... | holds | internal/sites/sites_test.go TestSiteID/deterministic_across_moves |  |
| 5.8#2 | build, verify and export each write an assert-sites/2 artifact; the export ships it as ... | fixed | internal/e2e TestAssertSitesArtifactsE2E |  |
| 5.8#3 | L5 rewrites every input translation unit and reports one property per site, keyed by site id; a site is ... | holds | internal/gates/layer5.go TestAssertSites/one_property_per_site |  |
| 5.8#4 | A TARTARUS_ASSERT site=<hex> marker decodes to file and line, and TestGuestAssertLocatedE2E still passes. | holds | internal/gates/markers_test.go TestParseAssertMarker/site_marker_decoded |  |
| 5.8#5 | T-L1-ASSERT-FORM rejects a side-effecting t_hot_assert condition; its fix producer converts ... | changed | internal/fix assertform.go | CP 5.10 removed the old names from every tool |
| 5.8#6 | Fixtures 69 and 70 fail as expected. | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/69_assert_form_hot_side_effect |  |
| 5.9#1 | A false check fails with T-L1-STATIC-CHECK, naming the check and the lane. | holds | internal/gates/staticchecks_test.go TestStaticChecksProbe/probe_fails_with_check_and_lane |  |
| 5.9#2 | A true check passes on every selected lane, and a when-scoped check is skipped on lanes it does not match. | fixed | internal/gates TestStaticChecksProbe/every_lane_is_selected; internal/e2e TestPassingFixturesE2E/static_checks_ok |  |
| 5.9#3 | An empty expr is rejected; no probe file appears in an export or a slice source list. | holds | internal/gates/staticchecks_test.go TestStaticChecksProbe/empty_expr_rejected |  |
| 5.9#4 | T_STATIC_ASSERT appears nowhere in include/, core/, arch/, examples/, internal/export/ or the lint sources. | fixed | internal/cards TestNowhereInTheRepo |  |
| 5.9#5 | No Tier 0 source declares a negative-array typedef. | fixed | internal/cards TestNowhereInTheRepo |  |
| 5.10#1 | Zero T_ASSERT uses remain; every assert is t_assert(...)/t_hot_assert(...) with no id in source. | fixed | internal/cards TestNowhereInTheRepo |  |
| 5.10#2 | T_ASSERT, its __CPROVER__ branch and the 3-argument t_assert_fail are gone; the trap is t_assert_fail(t_u32 ... | fixed | internal/cards TestNowhereInTheRepo |  |
| 5.10#3 | No function-like macro is defined in Tartarus-owned C; the allow-list is empty; owned roots outside the ... | fixed | internal/cards TestNowhereInTheRepo; scripts/image-tests.sh: TestNoFnMacroRoots |  |
| 5.10#4 | The zero-penalty gate passes on every core. | changed | internal/e2e TestCoreSizesE2E and internal/coresize TestCoreSizeTable (make core-sizes), scripts/strictness-check.sh kind l; no call: L4-asm-check (make dogfood) | Andrew 2026-12-22, CP 9.13g: every core is held to its own recorded size on every lane, not to the tree of 2026-12-08. Three frozen copies stay compared with the macro form: internal/gates TestSiteAssertGate/prototype_cores (make test-timing) |
| 5.10#5 | All existing E2E and negative fixtures pass, including TestGuestAssertLocatedE2E with decoded file/line. | holds | internal/e2e/e2e_test.go TestGuestAssertLocatedE2E |  |
| 5.10#6 | make test-e2e passes: plain go test ./... skips the E2E suite (it needs TARTARUS_E2E), and this card changes ... | holds | Makefile make test-e2e |  |
| 5.10#7 | (see the card) | record | docs/v0.4.0/STATE.md |  |
| 5.11#1 | No Tartarus-owned Tier 0 header contains extern "C" or #ifdef __cplusplus. | fixed | internal/cards TestNowhereInTheRepo |  |
| 5.11#2 | TARTARUS_RTMATH_INLINE, TARTARUS_NO_INLINE_RTMATH and the __STDC_VERSION__ test are gone; the five functions ... | holds | internal/contract/rtmath_parity_test.go TestRTMathSingleDefinition |  |
| 5.11#3 | tartarus export always writes <slice>.hpp; --std c99 writes static inline definitions for @tartarus-inline ... | fixed | scripts/image-tests.sh: TestHppConsumer, TestInlineParity; internal/cards TestNowhereInTheRepo |  |
| 5.11#4 | L0-polyglot-header compiles the generated .hpp as C++ and rejects extern "C" in a Tier 0 header with the new ... | fixed | internal/e2e TestNegativeFixturesE2E/94_header_is_no_cxx, 94_extern_c_in_tier0_header |  |
| 5.11#5 | Fixture 94 fails as expected; a C++17 consumer compiles and links through the .hpp. | fixed | scripts/image-tests.sh: TestHppConsumer/cpp17_builds |  |
| 5.11#6 | The C99 export variant is ≥ 1.00× the recorded inline baseline and adds no call; ... | changed | internal/export TestInlineParity/c99_matches_baseline (make test-timing), internal/export TestInlineParity/no_extra_calls (make test-image), internal/e2e TestCoreSizesE2E | the inline half was fixed in CP 9.13c; Andrew 2026-12-22, CP 9.13g: the every-core half is replaced as in 5.10#4 |
| 5.12#1 | No __CPROVER__, TARTARUS_SYNC_PTHREADS or _POSIX_C_SOURCE remains in Tier 0 source; the verification header ... | fixed | internal/cards TestNowhereInTheRepo |  |
| 5.12#2 | include/tartarus_types.h is generator output with plain typedefs and no #error/*_MAX chain; gen check ... | holds | internal/gen/gen_test.go TestGenCheck/lanetypes_regenerate_identical |  |
| 5.12#3 | tartarus_sync.h has no conditional directive; one backend source per lane is registry-selected. | fixed | scripts/image-tests.sh: TestSyncBackend, TestExportLane |  |
| 5.12#4 | T-L1-PP-ALLOWLIST fails fixtures 72 and 73 and is clean on all Tartarus-owned C. | holds | internal/slicetest/ppallowlist_test.go TestPPAllowlist/repo_clean |  |
| 5.12#5 | tartarus explain T-L1-PP-ALLOWLIST and the guide section exist; the stale "Only 2 function-like macros" line ... | fixed | internal/cards TestNowhereInTheRepo; internal/cards TestPromisedText |  |
| 5.12#6 | The zero-penalty gate passes on every core, L5-cbmc included. | changed | internal/e2e TestCoreSizesE2E, scripts/strictness-check.sh kind l, L4-asm-check and L5-cbmc (make dogfood) | Andrew 2026-12-22, CP 9.13g: replaced as in 5.10#4; the L5-cbmc half holds |
| 5.12a#1 | No object-like macro other than _POSIX_C_SOURCE, APBUART0_BASE, APBUART_DATA, APBUART_STATUS, APBUART_CTRL ... | holds | tools/tartarus-lint/src/checks_pp.cpp L1-tartarus-lint gate via make dogfood (Makefile:219) |  |
| 5.12a#2 | T-L1-OBJ-MACRO-ENUM is registered at error, has explain/hint/guide text on all eight topics, passes ... | fixed | scripts/image-tests.sh: TestObjMacroEnumRule |  |
| 5.12a#3 | Every converted constant is an enum where it fits the lane's int and a typed static const otherwise; no ... | fixed | internal/cards TestNowhereInTheRepo |  |
| 5.12a#4 | tartarus gen table and t_const emit enum + name array + count check, honour slice-local view templates and ... | holds | internal/gen/objconst_gen_test.go TestConstGenTable/table_counts_agree |  |
| 5.12a#5 | internal/export/runtime_assets.go carries no T_FALSE/T_TRUE and matches include/tartarus_types.h; the parity ... | changed | internal/e2e TestObjConstZeroCostE2E/export_types_parity | the export ships the generated lane header; the hand copy is gone |
| 5.12a#6 | Each slice commit carries its tartarus amend re-lock, its own-findings.json re-baseline and cleared state ... | record | docs/v0.4.0/STATE.md |  |
| 5.12a#7 | mechanisms.json/mechanisms.md, the coverage.json notes for 2.4/2.5/5.4/10.3/10.4/20.x and SKILL.md are ... | record | docs/misra/coverage.json |  |
| 5.12a#8 | Paired same-session bench ≥ 1.00× within the A/A spread (CP 5.10 rule) against the pre-conversion tree, ... | holds | internal/e2e/objconst_test.go TestObjConstZeroCostE2E/size_calls_misra |  |

### M6

| Line | Criterion | Verdict | Proof today | Note |
| :- | :- | :- | :- | :- |
| 6.1#1 | No extern appears in any include/*.c or arch/*/*.c file. | fixed | internal/cards TestNowhereInTheRepo |  |
| 6.1#2 | The nondet/assume helper set exists only in the injected header and verification source, and only L5 uses ... | fixed | internal/cards TestNowhereInTheRepo |  |
| 6.1#3 | CBMC is green for all core/* slices; export tests pass. | holds | Makefile make dogfood |  |
| 6.2#1 | CBMC round-trip and non-interference proofs pass. | holds | core/t_rtmath/formal_t_rtmath.c L5-cbmc |  |
| 6.2#2 | L4-asm-check reports zero libcalls for all eight functions on the existing lanes (native x86-64/i386, DOS ... | holds | internal/gates/asmhot.go L4-asm-check |  |
| 6.2#3 | Known-vector tests pass on native, DOS and LEON3. | holds | internal/slicetest/wire_test.go TestWireKnownVectors/le_be_32 |  |
| 6.3#1 | CBMC equivalence proofs pass for all five (unwind bound recorded in the manifest). | holds | core/t_rtmath/formal_t_rtmath.c L5-cbmc |  |
| 6.3#2 | Zero libcalls on the existing lanes (native x86-64/i386, DOS 16/32 Open Watcom, LEON3) under L4-asm-check. | holds | internal/gates/asmhot.go L4-asm-check |  |
| 6.3#3 | Unit vectors for 0, 1, 0x80000000, 0xFFFFFFFF pass. | holds | internal/slicetest/bits_test.go TestBitPrimitiveVectors/edges |  |
| 6.4#1 | All CBMC proofs pass; test vectors pass on native, DOS and LEON3 and the code compiles on L4-win-llp64 ... | holds | Makefile make dogfood |  |
| 6.4#2 | L4-asm-check clean on the existing lanes (native x86-64/i386, DOS 16/32 Open Watcom, LEON3). | holds | internal/gates/asmhot.go L4-asm-check |  |
| 6.4#3 | Slice meets Tier 0 gates (no deviations, no permits). | holds | internal/contract deviation.go; make dogfood | the loader refuses a Tier 0 slice that records a deviation or permit |
| 6.5#1 | Native backend passes the same CBMC properties; the cross-backend equivalence proof passes. | holds | core/t_u64/formal_t_u64.c L5-cbmc |  |
| 6.5#2 | Diff-exec of the vector program is identical on native, DOS and LEON3; later lanes re-run at 12.22 (all-lane ... | holds | Makefile make dogfood |  |
| 6.5#3 | L4-asm-check shows single-instruction add/mul on the native lane. | fixed | internal/e2e TestCardCommandsE2E/u64_single_op |  |
| 6.6#1 | Each of the four violation kinds fails with T-L1-U64-OPAQUE and the correct file:line. | holds | internal/e2e TestNegativeFixturesE2E/35_u64_repr | the test asserts all four kinds with file and line |
| 6.6#2 | The passing fixture and core/t_u64 pass. | fixed | internal/e2e TestPassingFixturesE2E/u64_repr_ok |  |
| 6.6#3 | Tier 1 c89_lp64 slices using tartarus_u64opt.h (4.1) are not affected (they never use t_u64). | fixed | internal/e2e TestPassingFixturesE2E/tier1_lp64_ok | the fixture uses tartarus_u64opt.h and has no finding |
| 6.7#1 | An overlapping call fails the entry assert in the test, and CBMC finds it in the negative harness. | holds | internal/slicetest/overlap_test.go TestOverlapEntryAssert/overlap_trips_assert |  |
| 6.7#2 | Only export --std c99 --restrict carries restrict, on exactly the annotated parameters, and its evidence ... | fixed | internal/cards TestPromisedText |  |
| 6.7#3 | Identical output with and without restrict; the C99 build is not slower; no out-of-line call in either. | fixed | make test-timing: TestRestrictParity/c99_not_slower | the timing half ran nowhere, and on a power-saving clock it was inconclusive ten times out of ten; it now waits for the clock: 1.09x, eight passes out of eight |
| 6.8#1 | A site proven by a fresh L5 run on the exact export input (key match) is deleted whole from the exported ... | holds | internal/export/hotpath_test.go TestReleaseHotpath/proven_removed_unproven_kept |  |
| 6.8#2 | An edited condition keeps the site even though an earlier proof existed. | holds | internal/export/hotpath_test.go TestReleaseHotpath/edited_condition_kept |  |
| 6.8#3 | A site with zero instantiated properties, or proven only by a hand harness, is not_checked and kept; a ... | holds | internal/export/hotpath_test.go TestReleaseHotpath/uninstantiated_not_proven |  |
| 6.8#4 | A site whose removal would leave an object, parameter, function, typedef or label unused is retained with ... | holds | internal/export/hotpath_test.go TestReleaseHotpath/removal_refused_unused_var |  |
| 6.8#5 | export --release-hotpath with no proof record removes nothing. | holds | internal/export/hotpath_test.go TestReleaseHotpath/no_proof_removes_nothing |  |
| 6.8#6 | L1 and the standalone build pass on the exported source; release and checked builds are output-identical on ... | fixed | internal/export TestExportEveryCore, TestReleaseHotpath |  |
| 6.8#7 | docs/zeus/preconditions.json holds one entry per hot-assert site, keyed by site id. | fixed | internal/cards TestPromisedFacts |  |
| 6.9#1 | CBMC proof passes; test passes on the existing lanes (native x86-64/i386, DOS 16/32 Open Watcom, LEON3). | fixed | internal/slicetest TestSecureZeroRuns |  |
| 6.9#2 | Disassembly check confirms stores are retained at -O2 and no memset call. | holds | internal/slicetest/securezero_test.go TestSecureZeroStoresKept/no_memset_call |  |
| 6.9#3 | core/t_sha256 still passes with word-wise zeroing. | holds | Makefile make dogfood |  |
| 6.10#1 | Known-bit-pattern tests pass on native, DOS and LEON3; NaN prints nan. | holds | internal/gates/f64bits_test.go TestEmitF64Bits/known_patterns_and_nan |  |
| 6.10#2 | Diff-exec on the float trace is identical across existing lanes. | holds | internal/e2e/e2e_test.go TestF64BitsDiffExecE2E |  |
| 6.10#3 | Per-lane unit test: GCC/Clang command lines include -ffp-contract=off; the Watcom lane profile carries the ... | holds | internal/gates TestFpContractPerLane; L4-asm-check (make dogfood) | the gate reports every fused op of every lane it disassembles |
| 6.10a#1 | The reference equals SSE on all host vectors and the boundary table; the x87 target equals the reference; ... | holds | internal/slicetest/f64mul_test.go TestF64Mul/reference_matches_binary64 |  |
| 6.10a#2 | L4-diff-exec on testdata/f64_bits_ok matches on linux gcc, clang, dos16 and LEON3 through both t_f64_mul and ... | holds | internal/e2e/e2e_test.go TestF64BitsDiffExecE2E |  |
| 6.10a#3 | binary64 lanes: t_f64_mul compiles to the same code as a * b (asm check), no size growth. | holds | internal/slicetest TestF64Mul/binary64_target_bare_operator | identical code cannot have grown |
| 6.10a#4 | CBMC proofs on the reference pass; float_eval and fp_contract are probed, not static text; no assembly added ... | fixed | internal/closescripts TestStandaloneScripts/asm-inventory |  |
| 6.10b#1 | t_f64_div_ref equals SSE on the host vectors (0 differences), the x87 target equals the reference, raw x87 ... | holds | internal/slicetest/f64mul_test.go TestF64Div/reference_matches_binary64 |  |
| 6.10b#2 | T-L1-F64-OP refuses the negative fixture and passes every existing core. | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/98_f64_bare_mul |  |
| 6.10b#3 | The float check is recorded (pass, or t_f32_* added). | holds | internal/slicetest/f32dr_test.go TestF32DoubleRounding/bound_holds |  |
| 6.10c#1 | arch/leon3 holds one assembly file (crt0.S); DOS holds t_rt_asm.asm and cycles.asm with only port-kit ... | changed | internal/gates TestPortKit | CP 8.21c: DOS has no assembly left |
| 6.10c#2 | No runtime C calls Watcom outp/inp/exit/_dos_setvect; the UART/COM1 loop exists once per lane. | holds | internal/gates/portkit_test.go TestPortKit/no_hidden_toolchain_io |  |
| 6.10c#3 | All lanes still pass their gates (L2-dos, L3-sparc-leon3, L4-diff-exec on core/t_rtmath and ... | holds | Makefile make dogfood |  |
| 6.10c#4 | make lint-runtimes passes and own findings did not grow. | holds | Makefile make lint-runtimes |  |
| 6.11#1 | Cancellation test returns the exact expected value; results identical on native, DOS and LEON3; later lanes ... | holds | core/t_rtmath/test_t_rtmath.c L2-dos/L3-sparc-leon3 (make dogfood) |  |
| 6.11#2 | CBMC bounds and termination proofs pass. | holds | core/t_rtmath/formal_t_rtmath_sum.c L5-cbmc (make dogfood) |  |
| 6.11#3 | lanes ∈ {1,2,4,8} agree with a straightforward reimplementation in the test. | holds | internal/gates/f64sum_test.go TestF64SumLanes/cancellation_and_lanes |  |
| 6.12#1 | CBMC saturation proofs pass for all ten functions. | holds | core/t_fixed/formal_t_fixed.c L5-cbmc (make dogfood) |  |
| 6.12#2 | Boundary tests (min, max, ±1, mul of min×min) pass on the existing lanes (native x86-64/i386, DOS 16/32 Open ... | fixed | scripts/image-tests.sh: the i386 runs are required |  |
| 6.12#3 | No libcalls in hot functions on any lane. | holds | internal/gates/asmhot.go L4-asm-check (make dogfood) |  |
| 6.12a#1 | Every core slice that L2-dos runs passes in both modes; core/t_fixed boundary tests run on dos32. | fixed | internal/e2e TestCardCommandsE2E/fixed_on_both_dos |  |
| 6.12a#2 | L4-diff-exec lists dos32 among its targets for those slices. | fixed | internal/e2e TestF64BitsDiffExecE2E |  |
| 6.12a#3 | The negative fixture fails with the dos32 tag; no existing fixture changes verdict. | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/99_dos32_int_width |  |

### M7

| Line | Criterion | Verdict | Proof today | Note |
| :- | :- | :- | :- | :- |
| 7.1#1 | A static and a paged fixture manifest validate; explicit_allocator fails with the catalogue pointer. | holds | internal/contract/contract_test.go TestMemoryPolicy/explicit_allocator_rejected |  |
| 7.1#2 | The stamp mismatch fixture fails T-L1-PROVENANCE-STAMP. | holds | tools/tartarus-lint/src/checks_pp.cpp TestStampMemMismatchE2E |  |
| 7.1#3 | tartarus check on every existing core/* slice is unchanged. | holds | Makefile make dogfood |  |
| 7.2#1 | All CBMC properties (alignment, overflow, non-overlap, rewind) pass. | holds | Makefile L5-cbmc |  |
| 7.2#2 | tartarus check core/t_arena is green on the existing lanes (native x86-64/i386, DOS 16/32 Open Watcom, LEON3). | holds | Makefile make dogfood |  |
| 7.2#3 | Fuzz harness builds and the model comparison runs 10 000 steps without mismatch. | fixed | internal/slicetest TestFuzzModels/t_arena |  |
| 7.3#1 | Chain CBMC proofs pass; single-chunk behaviour unchanged (7.2 tests still green). | holds | Makefile L5-cbmc |  |
| 7.3#2 | Alloc larger than any chunk returns T_ARENA_NOMEM, never a partial block. | holds | internal/slicetest/arena_test.go TestArenaChain/too_large_returns_nomem |  |
| 7.3#3 | tartarus check core/t_arena green. | holds | Makefile make dogfood |  |
| 7.4#1 | CBMC proofs listed above pass; tartarus check core/t_page green on the existing lanes (native x86-64/i386, ... | holds | Makefile make dogfood |  |
| 7.4#2 | Two runs of the fuzz model produce identical eviction sequences (determinism test). | holds | internal/slicetest/page_test.go TestPageEvictionDeterminism |  |
| 7.4#3 | No clock, no <time.h>, no malloc (grep test). | holds | Makefile L1-tartarus-lint |  |
| 7.5#1 | CBMC properties pass; stale-handle and double-free tests return T_POOL_STALE. | holds | internal/slicetest/pool_test.go TestPoolHandles/stale_and_double_free |  |
| 7.5#2 | Null handle (0) is never produced by alloc. | holds | internal/slicetest/pool_test.go TestPoolHandles/null_never_allocated |  |
| 7.5#3 | tartarus check core/t_pool green on the existing lanes (native x86-64/i386, DOS 16/32 Open Watcom, LEON3). | holds | Makefile make dogfood |  |
| 7.6#1 | CBMC proofs pass; worklist test walks the large graph with no recursion and correct order. | holds | internal/slicetest/vec_test.go TestVecWorklist/dfs_10000_nodes |  |
| 7.6#2 | T_VEC_FULL and T_VEC_ITER_INVALIDATED fixtures pass. | holds | internal/slicetest/vec_test.go TestVecStatuses/full_and_iter_invalidated |  |
| 7.6#3 | tartarus check core/t_vec green on the existing lanes (native x86-64/i386, DOS 16/32 Open Watcom, LEON3). | holds | Makefile make dogfood |  |
| 7.7#1 | Each tier fixture fails with T-L1-NO-RECURSION and a hint containing t_vec. | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/36_recursion_tier0 (+37,38,39) |  |
| 7.7#2 | The adopted fixture passes (recursion allowed). | holds | internal/e2e/transcript_test.go TestTranscripts/recursion_adopted |  |
| 7.7#3 | 43_recursion_quarantine fails with T-L1-NO-RECURSION; quarantine is no exemption. | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/43_recursion_quarantine |  |
| 7.7#4 | TestEveryRuleIsAgentNative (1.6) still passes. | holds | internal/diag/rules_test.go TestEveryRuleIsAgentNative |  |
| 7.8#1 | CBMC and model-fuzz pass; iteration order identical across native, DOS and LEON3 in a diff-exec trace. | fixed | internal/slicetest TestFuzzModels/t_map; make dogfood |  |
| 7.8#2 | Table-full and tombstone-churn tests pass. | holds | internal/slicetest/map_test.go TestMapStress/full_and_tombstone_churn |  |
| 7.8#3 | tartarus check core/t_map green on the existing lanes (native x86-64/i386, DOS 16/32 Open Watcom, LEON3). | holds | Makefile make dogfood |  |
| 7.9#1 | CBMC proofs pass; cursor reader parses a binary record sequence in a test. | holds | internal/slicetest/str_test.go TestCursorReaderRecords |  |
| 7.9#2 | Export assets compile with the new types on the existing lanes (native x86-64/i386, DOS 16/32 Open Watcom, ... | holds | internal/export/types_test.go TestExportTypesCompile/t_bytes_t |  |
| 7.9#3 | tartarus check core/t_str green. | holds | Makefile make dogfood |  |
| 7.10#1 | Boundary vectors parse exactly and overflow is detected; trailing-garbage input returns T_STR_TRAILING. | holds | internal/slicetest/str_test.go TestParseBoundaries/u32_i32_u64_max_plus_one, TestParseTrailing |  |
| 7.10#2 | CBMC round-trip and boundary proofs pass. | holds | core/t_str/formal_t_str_num.c make dogfood (L5-cbmc, core/t_str formal_t_str_num.c) |  |
| 7.10#3 | Diff-exec identical on native, DOS and LEON3; later lanes re-run at 12.22 (all-lane diff-exec). | holds | internal/gates/diff.go make dogfood (L4-diff-exec on core/t_str) |  |
| 7.11#1 | Overflow is sticky and never corrupts memory (CBMC and new fixture core/t_fmt/test_fmt_overflow_sticky.c ... | holds | core/t_sb/formal_t_sb_fixed.c make dogfood (L5-cbmc, core/t_sb formal_t_sb_fixed.c); TestFmtOverflowSticky |  |
| 7.11#2 | Paged mode (resident-only until 7.18) produces the same bytes as fixed mode on a 64 KB output; ... | holds | internal/slicetest/fmt_test.go TestFmtPagedEqualsFixed/64kb |  |
| 7.11#3 | tartarus check core/t_fmt green on the existing lanes (native x86-64/i386, DOS 16/32 Open Watcom, LEON3). | holds | Makefile make dogfood |  |
| 7.12#1 | POSIX tests pass natively; UART write appears on the LEON3 and DOS guest consoles. | holds | core/t_os/test_t_os.c make dogfood (L2-dos, L3-sparc-leon3 run test_t_os.c; L4-diff-exec compares the T_DIFF:os_console line) |  |
| 7.12#2 | The qualification table lists open, read, write, close, _exit as libc on the glibc lane; the probe output is ... | holds | internal/gates/osdecls_test.go TestOsDeclsProbeFixture/host_lane |  |
| 7.12#3 | tartarus check core/t_os is green on native, SPARC user, DOS and LEON3. | holds | Makefile make dogfood |  |
| 7.12a#1 | TestL5ParallelMatchesSerial merges fake and real programs (including two programs with asm symbols, under ... | fixed | scripts/image-tests.sh: go test -race TestL5ParallelMatchesSerial |  |
| 7.12a#2 | TestL5SkipUnreached keeps every reaching pair and skips only unreached ones, on a table of slices that ... | holds | internal/gates/l5parallel_test.go TestL5SkipUnreached |  |
| 7.12a#3 | TestNoFormalNeverPasses: never pass, non-zero exit, no attempt written, nothing cached. | holds | cmd/tartarus/noformal_test.go TestNoFormalNeverPasses |  |
| 7.12a#4 | TestSandboxResources: clamping, defaults, and the 4-CPU case. | holds | internal/envcfg/envcfg_test.go TestSandboxResources |  |
| 7.12a#5 | The equivalence of Do 5 holds for every dogfood slice, and the per-slice table is in STATE. | record | docs/v0.4.0/STATE.md |  |
| 7.12a#6 | The mutants of Do 6 are caught. | record | docs/v0.4.0/STATE.md |  |
| 7.12a#7 | Paired, same session: cold check core/t_str L5 with the defaults is at most half its TARTARUS_L5_JOBS=1 ... | record | docs/v0.4.0/STATE.md |  |
| 7.13a#1 | One decision function picks every slice and dependency file (C and assembly) for every gate and the export; ... | fixed | internal/cards TestNowhereInTheRepo; internal/gates TestSelectionGolden |  |
| 7.13a#2 | TestSelectionGolden passes with the golden file byte-identical to the one committed with this card. | changed | internal/gates TestSelectionGolden | later cards added slices and re-recorded the file on purpose |
| 7.13a#3 | Full make dogfood and make test-e2e pass (gate code changed), 0 orphans. | holds | Makefile make dogfood |  |
| 7.13b#1 | The fixture's posix-only program, which ends the process with status 3, passes every gate on the lanes that ... | holds | internal/e2e/e2e_test.go TestTestProgramsE2E/test_programs_ok |  |
| 7.13b#2 | An unmet expected status fails with T-TEST-EXIT on every lane gate that runs the program. | fixed | internal/e2e TestTestProgramsE2E/101_test_exit_unmet |  |
| 7.13b#3 | Every slice in the tree is unchanged: no manifest in the tree changes, TestSelectionGolden passes with the ... | changed | internal/gates TestSelectionGolden | as 7.13a#2 |
| 7.13#1 | With write marked undeclared, core/t_os links the thunk and its trace equals the libc-path trace on native. | holds | internal/osgen/manifest_test.go TestThunkTraceEqualsLibcTrace |  |
| 7.13#2 | On the real lane tables, no thunk is generated or linked for open, read, write, close, _exit (or any ... | holds | internal/osgen/manifest_test.go TestNoThunkForQualifiedFunctions |  |
| 7.13#3 | Regeneration changes nothing (Go test). tartarus check core/t_os is green on the native hosted lane and with ... | fixed | internal/e2e TestCardCommandsE2E/lane_profile_t_os |  |
| 7.13c#1 | check core/t_os --lane-profile testdata/lane_all_thunk --only L4-msan passes (it fails before this card), ... | holds | internal/e2e/e2e_test.go TestThunkSanitizerE2E |  |
| 7.13c#2 | The negative fixture fails L4-asan-ubsan with a buffer-overflow diagnostic that names the test program. | holds | internal/e2e/e2e_test.go TestThunkSanitizerE2E/103_thunk_read_overflow |  |
| 7.13c#3 | Removing a row's hook makes go generate ./internal/osgen fail with a message naming the function. | holds | internal/osgen/hooks_test.go TestEveryThunkHasSanitizerHook |  |
| 7.13c#4 | Shipped-lane checks are unchanged (no thunk is selected on a shipped lane until CP 7.14). | changed | internal/e2e TestOsThunksSparcE2E | CP 8.21b: shipped lanes link the generated CPU file |
| 7.13d#1 | check core/t_os runs L3-kernel on both rows and passes, including the trace program (exit 3). | holds | internal/e2e/e2e_test.go TestKernelLanesE2E/t_os |  |
| 7.13d#2 | check core/t_os --lane-profile testdata/lane_all_thunk passes L3-kernel on both rows (our thunks on real ... | holds | internal/e2e/e2e_test.go TestKernelLanesE2E/t_os_all_thunk |  |
| 7.13d#3 | A test program that exits with the wrong status fails L3-kernel with T-TEST-EXIT on each row; a ... | holds | internal/e2e/e2e_test.go TestKernelLanesE2E/wrong_exit |  |
| 7.13d#4 | Both doc-kernel-* probes pass; the foreign-deps and image-budget checks pass. | holds | internal/e2e/e2e_test.go TestDoctorE2E |  |
| 7.13e#1 | L3-sparc64-user passes on every hosted slice in full make dogfood. *(As built, 2026-12-11: no core slice is ... | holds | internal/e2e/e2e_test.go TestOsFixturesE2E/os_hosted_ok/L3-sparc64-user |  |
| 7.13e#2 | check core/t_os --lane-profile testdata/lane_all_thunk passes L3-kernel on the sparc64-kernel row (our ... | holds | internal/e2e/e2e_test.go TestKernelLanesE2E/t_os_all_thunk |  |
| 7.13e#3 | Regeneration is clean and the sparc64 numbers are re-derived inside the image by doc-os-syscalls. | holds | internal/osgen/osgen_test.go TestRegenerationIsClean |  |
| 7.14#1 | The five tests pass natively; UART lanes report T_OS_UNSUPPORTED for wait/notify and tick units for clocks. | holds | internal/gates/osclocks_test.go TestOsClocks/monotonic_sleep_wait_notify |  |
| 7.14#2 | tartarus check core/t_os green; tartarus gen check passes and the regenerated .S rows are in the ... | changed | internal/osgen TestRegenerationIsClean; make dogfood | CP 8.21b moved the .S out of t_os; regeneration is a Go test |
| 7.14#3 | Each new syscall has a hooked table row for x86_64, i386, sparc and sparc64 and an independent hosted oracle. | holds | internal/osgen/osgen_test.go TestSeamMatchesOSDecls |  |
| 7.14#4 | No <time.h> anywhere in the slice (grep test). | holds | tools/tartarus-lint/src/checks_misra25.cpp L1-tartarus-lint |  |
| 7.15#1 | Signal tests pass natively under ASan/UBSan and musl gates. | holds | .github/workflows/nightly.yml make dogfood |  |
| 7.15#2 | No <signal.h>, no C function used as a handler (lint passes, grep test). | holds | tools/tartarus-lint/src/checks_misra25.cpp L1-tartarus-lint |  |
| 7.15#3 | The regenerated .S rows are in the review-attestation list (2.17); tartarus gen check passes. | changed | internal/osgen TestRegenerationIsClean | as 7.14#2 |
| 7.15a#1 | A: scripts/image-rollback.sh exists; RESUME.md and PROCEDURES §5.5 state the one-verification rule; this ... | record | docs/v0.4.0/RESUME.md |  |
| 7.15a#2 | B: no Tartarus docker run without the ephemeral label (source-scan test); objconst, 26_triage_mixed_repo and ... | fixed | scripts/test-trailing-verify.sh 11b | a trailing run that changes its checkout is a fail |
| 7.15a#3 | C: each new key field changes the key; an edited host binary misses; a skip outside the allow-list is not ... | changed | internal/gates TestGateCacheCode | CP 7.19e: the key holds the gate's own code digest instead of the binary |
| 7.15a#4 | D: during a full run no Tartarus thread or container is on CPUs 12–15 (sampled from /proc/*/status and ... | fixed | scripts/image-tests.sh: TestSchedulerHostSafety; scripts/docker-bounded.sh | the builder is recreated when its CPU set differs |
| 7.15a#5 | No-loss proof: the same per-gate results on the same image under the old flow (CP 7.15's binary) and the new ... | record | docs/v0.4.0/STATE.md |  |
| 7.15a#6 | go test ./... alone, make lint-go, make lint-runtimes, full make dogfood and full make test-e2e pass under ... | holds | .github/workflows/nightly.yml nightly CI (Dogfood, Lint runtimes, E2E suite, Orphan check) |  |
| 7.16#1 | Rounding and flag tests pass on native and SPARC user lanes; unsupported lanes return the status without ... | holds | core/t_os/test_t_os.c tartarus check core/t_os (L4-diff-exec, L3-sparc-user) |  |
| 7.16#2 | Diff-exec of the rounding trace is identical across supporting lanes. | holds | internal/gates/diff.go L4-diff-exec |  |
| 7.16#3 | No <fenv.h>; tartarus check core/t_os green. | fixed | internal/cards TestNowhereInTheRepo; make dogfood |  |
| 7.17#1 | Loopback TCP echo and UDP round trip pass natively (sandbox network namespace provides loopback; no external ... | holds | internal/slicetest/ossockets_test.go TestOsSockets/loopback_tcp_udp_refused |  |
| 7.17#2 | Address pack tests pass in CBMC. | holds | core/t_os/formal_t_os.c L5-cbmc (make dogfood -> check core/t_os) |  |
| 7.17#3 | Slice green. | holds | Makefile make dogfood |  |
| 7.17a#1 | Cold and warm runs give identical verdicts and gate summaries on every dogfood slice (CP 7.12a bar); ... | fixed | scripts/image-tests.sh: TestProofCacheEquivalence, TestProofCacheMutants |  |
| 7.17a#2 | tartarus cleanup beside a live run leaves the live run's containers alone and still removes a dead run's; 0 ... | holds | internal/docker/runner_test.go TestCleanupScoped/live_run_kept |  |
| 7.17a#3 | Cold make dogfood and make test-e2e are no slower, warm runs are faster, with the numbers in STATE.md; every ... | record | docs/v0.4.0/STATE.md |  |
| 7.18#1 | Spill-backed vector and pool pass the same tests as resident ones with 8 frames. | holds | internal/gates/testdata/spill_harness.c TestSpillBacked/pool_vec_8_frames |  |
| 7.18#2 | A write fault leaves the page resident and the container consistent (test with a stub backend). | holds | internal/gates/testdata/spill_harness.c TestSpillFaults/write_fault_stays_resident |  |
| 7.18#3 | DEGRADED_RESIDENT_ONLY appears in the JSON report when the probe fails; secret spaces never touch the ... | holds | internal/gates TestPagingPolicy; internal/e2e TestPagingStateE2E | one test pins that a degraded probe wins, the other that the report carries the state |
| 7.19#1 | All four container slices pass L4-spill with minimum caches and all fault kinds. | holds | internal/gates/spill_gate_test.go TestRunSpillHost |  |
| 7.19#2 | The negative fixture fails with T-L4-SPILL-DIVERGENCE naming the first differing trace line. | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/40_spill_divergence |  |
| 7.19#3 | doctor --json lists doc-spill as passing; the 0.5 report shows image delta 0 and the 0.9 CI check passes. | fixed | internal/e2e TestCardCommandsE2E/doctor_probes |  |
| 7.19a#1 | t_map and t_sb pass L4-spill (11 runs each), and TestSpillApplies has no skip naming CP 7.19a. | holds | internal/gates/spill_gate_test.go TestSpillApplies |  |
| 7.19a#2 | gen check --all passes and the map/sb L5 proofs pass. | holds | internal/gen/map_test.go TestMapTemplate/core_t_map_matches |  |
| 7.19b#1 | The full suite passes with the same test list and verdicts as before, faster or within the A/A band, with ... | record | docs/v0.4.0/STATE.md |  |
| 7.19b#2 | A path no glob covers selects every test, and every E2E test name appears in the map. | holds | internal/e2e/affected_test.go TestAffectedMap/unknown_path_selects_all |  |
| 7.19b#3 | 0 orphans after the parallel run. | holds | .github/workflows/nightly.yml nightly.yml Orphan check |  |
| 7.19c#1 | TestTranscripts passes on the two converted tests; a seeded change in a non-timing field fails it. | holds | internal/e2e/transcript_test.go TestTranscripts |  |
| 7.19c#2 | The normalizer strips exactly the schema-marked timing fields and the run's own paths (test), and make ... | holds | internal/e2e TestTranscripts | compares each committed transcript with a fresh run through the same normalizer |
| 7.19d#1 | The image has no tartarus-runner; every gate passes with the mounted runner on make verify-run. | holds | scripts/check-image-contents.sh scripts/check-image-contents.sh (publish-image.yml:83) |  |
| 7.19d#2 | A changed runner file under the same digest path fails with a next-action error; the mount is read-only. | holds | internal/docker/runnerbin_test.go TestRunnerMount/digest_mismatch_fails |  |
| 7.19d#3 | A generator-template edit verifies without make image, with before and after times in STATE.md. | record | docs/v0.4.0/STATE.md |  |
| 7.19e#1 | The three key tests pass and make build leaves the generated closure table unchanged on a clean tree. | holds | internal/gates/closure_test.go TestGateClosureKey/outside_edit_keeps |  |
| 7.19e#2 | Cold and warm verdicts are identical on every dogfood slice; the timing is in STATE.md. | record | docs/v0.4.0/STATE.md |  |
| 7.19f#1 | A timed-out L5 run names the harness and its elapsed time; a slow-but-passing harness shows a note and the ... | holds | internal/docker/runner_test.go TestRunInSandboxTimeoutNamesHarness |  |
| 7.19g#1 | Verdicts on every dogfood slice equal those under the halting form everywhere; a seeded failing site under ... | fixed | internal/gates TestAssertForm | the table may run a program bare only where both forms passed |
| 7.19g#2 | TestReleaseHotpath passes under both forms; L5 per slice before and after is in STATE.md. | holds | internal/export/hotpath_test.go TestReleaseHotpath/both_assert_forms_agree |  |
| 7.19h#1 | The test script passes; this card's own close was written by the script and git diff shows only the expected ... | fixed | internal/closescripts TestCloseScripts/checkpoint-close |  |
| 7.19i#1 | Both generators' --check pass on a clean tree and fail after a seeded hand edit. | holds | cmd/tartarus/help_test.go TestSkillCommandsInSync |  |
| 7.19j#1 | drift-check.sh prints only OK or UNCHECKED on the tree; each of the four seeded drifts prints DRIFT and ... | fixed | internal/closescripts TestCloseScripts/drift-check |  |
| 7.19k#1 | The test script passes and scripts/card-verify.sh 7.19k passes on this card. | holds | cmd/tartarus/cardscripts_test.go TestCardVerifySpine |  |
| 7.19l#1 | Both script tests pass; goal-block.sh on the current STATE.md prints a block naming CP 7.20; the hook test ... | fixed | internal/closescripts TestCloseScripts/report-scripts |  |
| 7.20#1 | host_cat reproduces a file byte for byte on the POSIX lane; exit status equals main's return value; the UART ... | fixed | internal/e2e TestPassingFixturesE2E/host_cat; internal/gates TestHostCatByteForByte | L4-diff-exec compares the UART banner |
| 7.20#2 | CBMC fd-model proofs pass. | holds | L5-cbmc on core/t_host | the fd assertions are in t_host.c and the model OS; leaving out the close makes the gate fail (tried) |
| 7.20#3 | A library slice depending on t_host fails the contract check. | holds | internal/contract/host_test.go TestHostRequiresExecutableKind |  |
| 7.21#1 | vsFo:t:x:I:dr:D:U: parses -vs -o out -Ifoo -DX=1 file.c into the expected sequence. | holds | core/t_opt/test_t_opt.c TestOptRefVerifierString |  |
| 7.21#2 | CBMC and fuzz pass; slice depends only on t_host/t_str. | fixed | internal/cards TestPromisedText |  |
| 7.21#3 | tartarus check core/t_opt green. | holds | Makefile make dogfood |  |
| 7.22#1 | CBMC proofs pass; a 3-node cycle returns T_TOPO_CYCLE and names a member. | holds | internal/slicetest/topo_test.go TestTopoCycleStatus |  |
| 7.22#2 | Order identical across native, DOS and LEON3. | holds | internal/gates/diff.go L4-diff-exec |  |
| 7.22#3 | Slice green. | holds | Makefile make dogfood |  |
| 7.23#1 | CBMC and model-fuzz pass; examples/ringbuf test still passes. | holds | internal/slicetest/ring_test.go TestRingModelFuzz |  |
| 7.23#2 | Slice green on the existing lanes (native x86-64/i386, DOS 16/32 Open Watcom, LEON3). | holds | Makefile make dogfood |  |
| 7.23#3 | STATE.md *Notes for later* records the TSan move to 9.12. | record | docs/v0.4.0/STATE.md |  |
| 7.24#1 | CBMC no-loss/no-duplicate proofs pass; stale-handle tests pass. | holds | internal/slicetest/pool_test.go TestListStale |  |
| 7.24#2 | An LRU test (capacity 8, 100 accesses) matches the model. | holds | internal/slicetest/list_test.go TestListLru/cap8_100_accesses |  |
| 7.24#3 | Slice green. | holds | Makefile make dogfood |  |
| 7.25#1 | Permutation, sortedness and stability proofs pass in CBMC. | holds | core/t_sort/formal_t_sort.c L5-cbmc |  |
| 7.25#2 | Fuzz matches the reference on 10 000 random arrays. | holds | core/t_sort/fuzz_t_sort.c TestSortFuzz/10000_arrays |  |
| 7.25#3 | Slice green; bench output recorded in the card's completion note. | record | docs/v0.4.0/checkpoints/M7.md |  |
| 7.26#1 | Known-answer vectors pass on native, DOS and LEON3; later lanes re-run at 12.22. | holds | core/t_prng/test_t_prng.c L2-dos, L3-sparc-leon3 |  |
| 7.26#2 | Diff-exec of 1 000 outputs identical across lanes. | holds | internal/gates/diff.go L4-diff-exec |  |
| 7.26#3 | Slice green; no operator is applied to a t_u64 (T-L1-U64-OPAQUE, 6.6, passes). | holds | Makefile make dogfood |  |
| 7.27#1 | The test passes; removing any replacement row or header declaration makes it fail (demonstrated by a ... | holds | internal/diag/replacement_test.go TestReplacementInvariant |  |
| 7.27#2 | No hint mentions strtol, explicit_allocator or any permit. | fixed | internal/cards TestPromisedFacts |  |
| 7.27#3 | TestEveryRuleIsAgentNative (1.6) still passes. | holds | internal/diag/rules_test.go TestEveryRuleIsAgentNative |  |

### M8

| Line | Criterion | Verdict | Proof today | Note |
| :- | :- | :- | :- | :- |
| 8.1#1 | TestMisra25/r0_0/neg fails with T-M25-R0-0 at the expected line, with the same fingerprint on two runs, and ... | holds | internal/e2e/misra25_test.go TestMisra25/r0_0/neg |  |
| 8.1#2 | A rule with a fixes[] entry round-trips: the Go test parses lint JSON into Diagnostic.Fixes with range, ... | holds | internal/diag/rules_test.go TestParseTartarusLintJSONFixes |  |
| 8.1#3 | go test ./internal/misra/... -run M25 fails when a T-M25- registry rule has no fixture row (checked by a ... | holds | internal/misra/expect_test.go TestM25RulesHaveFixtures |  |
| 8.1#4 | --compliance=tier1 skips a SCOPE_TIER0 rule but still runs a SCOPE_ALL rule, and the severity unit test ... | holds | internal/e2e/misra25_test.go TestComplianceTierScopeE2E |  |
| 8.2#1 | Each of the three neg_* fixtures fails with T-L1-NO-TENTATIVE-DEF on the stated line; pos passes. | holds | internal/e2e/misra25_test.go TestMisra25/r8_18_19/neg_8_18 |  |
| 8.2#2 | docs/misra/coverage.json rows 8.18 and 8.19 are enforced with enforcing_rule_ids: ["T-L1-NO-TENTATIVE-DEF"] ... | fixed | internal/misra TestPromisedRows | the cited test only compared a generated page |
| 8.2#3 | ./bin/tartarus explain T-L1-NO-TENTATIVE-DEF mentions both guidelines. | holds | internal/diag/rules_test.go TestTentativeDefRuleGuidelinesAndDedupe |  |
| 8.3#1 | neg_if, neg_not and neg_logical fail with T-M25-R11-11; pos passes. | holds | internal/e2e/misra25_test.go TestMisra25/r11_11/neg_if |  |
| 8.3#2 | fix --apply on neg_if produces != NULL, re-verifies green, and does not touch any locked file. | holds | internal/e2e/misra25_test.go TestFix/T-M25-R11-11 |  |
| 8.3#3 | The rule reports nothing on core/* after fixing real hits. | holds | Makefile make dogfood |  |
| 8.4#1 | Both neg_* fixtures fail with T-M25-R17-7; both pos_* fixtures pass. | holds | internal/e2e/misra25_test.go TestMisra25/r17_7/neg_plain |  |
| 8.4#2 | for s in core/*/; do ./bin/tartarus check $s --fast --image tartarus:dev; done reports no T-M25-R17-7. | holds | Makefile make dogfood |  |
| 8.4#3 | tartarus fix does not apply the suggested fix (dry-run diff lists it as suggested only). | holds | internal/e2e/misra25_test.go TestFix/T-M25-R17-7 |  |
| 8.5#1 | neg_cross_read and neg_init_read fail with T-M25-R19-3 at the read line; both pos_* pass. | holds | internal/e2e/misra25_test.go TestMisra25/r19_3/neg_cross_read |  |
| 8.5#2 | Coverage row 19.3 is partial, evidence_kind: static-decidable, and its note names 8.6 as the second layer. | fixed | internal/misra TestPromisedRows | the cited test only compared a generated page |
| 8.5#3 | No finding on core/*. | holds | Makefile make dogfood |  |
| 8.6#1 | Each neg_* fails with T-L1-TAGGED-UNION; pos_switch and pos_if pass. | holds | internal/e2e/misra25_test.go TestMisra25/tagged_union/neg_bare_union |  |
| 8.6#2 | ./bin/tartarus audit examples/ringbuf --gcs --json \| jq '.rows[]\|select(.id=="Rule 19.2")' shows status ... | holds | internal/audit/gcs_test.go TestGCSDisappliedReplacedBy |  |
| 8.6#3 | go test ./internal/misra/... rejects a disapplied row with no replacement rule or fixture, and the Tier 0 ... | holds | internal/misra/grp_test.go TestGRPCounts |  |
| 8.7#1 | All three neg_* fixtures fail with T-M25-R11-4; both pos_* pass. | holds | internal/e2e/misra25_test.go TestMisra25/r11_4 |  |
| 8.7#2 | The MMIO-style fixture fails with no scope exception, and its hint names the register-struct mechanism. | holds | internal/e2e/misra25_test.go TestMisra25/r11_4/neg_mmio_style |  |
| 8.7#3 | No T-M25-R11-4 finding on core/*, include/, examples/*. | fixed | internal/e2e TestPassingFixturesE2E/concurrent_counter, cxx_ringbuf, host_cat, ringbuf; make dogfood; make lint-runtimes |  |
| 8.8#1 | neg_sub_two_arrays fails with T-M25-R18-2, neg_lt_unknown with T-M25-R18-3; both pos_* pass. | holds | internal/e2e/misra25_test.go TestMisra25/r18_2_3 |  |
| 8.8#2 | Both registry entries pass TestEveryRuleIsAgentNative. | holds | internal/diag/rules_test.go TestEveryRuleIsAgentNative |  |
| 8.8#3 | No finding on core/* after rewriting any address comparison to indices. | holds | Makefile make dogfood |  |
| 8.9#1 | The three neg_* fixtures fail with T-M25-R18-6; both pos_* pass. | holds | internal/e2e/misra25_test.go TestMisra25/r18_6 |  |
| 8.9#2 | The registry entry is agent-native (fingerprint inputs, fix kind none with reason). | holds | internal/diag/rules_test.go TestR186RuleMetadata |  |
| 8.9#3 | No finding on core/* and examples/*. | fixed | internal/e2e TestPassingFixturesE2E/concurrent_counter, cxx_ringbuf, host_cat, ringbuf; make dogfood; make lint-runtimes |  |
| 8.10#1 | All three neg_* fixtures fail with T-M25-D4-15; pos_guarded passes. | holds | internal/e2e/misra25_test.go TestMisra25/d4_15 |  |
| 8.10#2 | The coverage row states which UBSan float checks the L4 gate runs. | record | docs/misra/coverage.json | note names both checks; layer4_test.go:107 pins the flag string |
| 8.10#3 | core/t_rtmath has no finding. | holds | Makefile make dogfood |  |
| 8.11#1 | neg_index and neg_copy_len fail with T-M25-D4-14; neg_bad_sanitizer_name fails with T-L0-MANIFEST; both ... | holds | internal/e2e/misra25_test.go TestMisra25/d4_14 |  |
| 8.11#2 | The coverage row for Dir 4.14 is partial and names its limit (intraprocedural). *(docs/misra/coverage.json: ... | record | docs/misra/coverage.json | row at 236 is status partial; note names the intraprocedural limit |
| 8.11#3 | No finding in core/t_host and core/t_os. *(card-verify check --fast --no-cache over all core/*/: t_host and ... | holds | Makefile make dogfood |  |
| 8.11a#1 | scripts/strictness-check.sh reports every kind a–i, exits 0 only for tightenings or valid signed entries, ... | holds | scripts/test-strictness-check.sh TestCloseScripts/strictness-check |  |
| 8.11a#2 | scripts/test-strictness-check.sh covers each kind a–i with a positive and a negative fixture and ends ... | holds | internal/scripttest/scripttest.go TestCloseScripts/strictness-check |  |
| 8.11a#3 | The first run on the CP 8.11 tree lists the pre-existing loosenings, and every one has a signed ledger entry ... | record | docs/v0.4.0/STATE.md | first-run record and Andrew's signing; the ledger has grown since and CI still fails on any uncovered or unsigned entry |
| 8.11a#4 | Changing any guard file (kind k) without a new signed entry fails; a kind j entry exists for the CP 8.11 ... | holds | scripts/test-strictness-check.sh TestCloseScripts/strictness-check |  |
| 8.11a#5 | The three Dir 4.15 t_f64 entries carry expires_after: "8.11b" and an expires_date. *(one entry, L-002, three ... | changed | docs/loosening-ledger.json | CP 8.11b removed the exemptions |
| 8.11a#6 | The throwaway-worktree probe that adds slice_name == "x" fails with a kind g loosening. *(card-verify 8.11a)* | holds | scripts/test-strictness-check.sh TestCloseScripts/strictness-check |  |
| 8.11a#7 | checkpoint-close.sh refuses a close while strictness-check fails; report-figures.sh prints the Loosening: ... | holds | scripts/test-checkpoint-close.sh TestCloseScripts/checkpoint-close |  |
| 8.11b#1 | No "t_f64" string compare is left in the Dir 4.15 code of checks_misra25.cpp, and asanUBSanFlagFor names no ... | holds | internal/gates/layer4_test.go TestL4AsanUBSanFloatFlags |  |
| 8.11b#2 | ./bin/tartarus check core/t_f64 --no-cache --image tartarus:dev --json (full, not --fast) passes with ... | holds | make dogfood in the trailing run; scripts/image-tests.sh: TestProofCacheEquivalence | the cold run itself is a record; cold equals warm is tested |
| 8.11b#3 | The misra25 d4_15 fixtures pass: neg_div, neg_domain_call, neg_float_to_int fail with T-M25-D4-15; ... | holds | internal/e2e/misra25_test.go TestMisra25/d4_15 |  |
| 8.11b#4 | mech-ieee-detected is in mechanisms.json and the generated mechanisms.md; the Dir 4.15 note names it; go ... | fixed | internal/misra TestPromisedRows |  |
| 8.11b#5 | One contract amendment is logged for core/t_f64 (1 of 3 used, 2 left); ./bin/tartarus bench core/t_f64 ... | changed | docs/loosening-ledger.json L-069 | CP 8.23 raised the amendment limit with a signature; the ratio is a record |
| 8.11b#6 | 0 orphans. | holds | .github/workflows/nightly.yml CI nightly Orphan check (always) |  |
| 8.11c#1 | The mixed capture reports the slice's own error; mingw-only header errors pass with a counted drop; fatal, ... | holds | internal/gates/layer4_test.go TestWinMSVCDiagnosticsKeepsSliceErrors |  |
| 8.11c#2 | L4-win-llp64 passes on every core slice on both the SDK path and the fallback path, and no core slice drops ... | record | docs/v0.4.0/checkpoints/M8.md | 28 slices by two compilers, once; both paths run in every dogfood here (mingw-w64 and clang-cl) and TestWinMSVCDiagnosticsKeepsSliceErrors pins what may be dropped |
| 8.11c#3 | docs/loosening-ledger.json has no L-010, and L-017 is signed by Andrew; scripts/strictness-check.sh prints ... | fixed | internal/cards TestPromisedFacts |  |
| 8.11c#4 | go test ./... passes; 0 orphans. Evidence: card-verify 8.11c, go test ./... 28 packages ok; tartarus cleanup ... | holds | .github/workflows/nightly.yml CI nightly Orphan check (always) |  |
| 8.11d#1 | A Tier 0 front-end failure fails with T-L5-CBMC-FRONTEND on both the cbmc and the goto-cc path; other tiers ... | holds | internal/gates/layer5_test.go TestCbmcCxx/classify_tier0_frontend_is_fail |  |
| 8.11d#2 | T-L5-CBMC-FRONTEND is in the rule registry and docs/rules.md is in sync. Evidence: gen-rules-md.sh --check: ... | holds | internal/diag/rules_doc_test.go TestRulesMDInSync |  |
| 8.11d#3 | L5-cbmc passes on every core slice with the new runner. Evidence: card-verify 8.11d loop, 28 core slices, ... | holds | Makefile make dogfood |  |
| 8.11d#4 | go test ./... passes; scripts/strictness-check.sh prints OK; 0 orphans. Evidence: card-verify 8.11d, go test ... | holds | Makefile make test-unit |  |
| 8.12#1 | The three neg_* fixtures fail with T-M25-D4-5 and carry a related location; pos_distinct passes. | holds | internal/e2e/misra25_test.go TestMisra25/d4_5/scopes |  |
| 8.12#2 | ./bin/tartarus audit examples/ringbuf --gcs --json shows Dir 4.5 enforced with owner 8.12. | holds | internal/audit/gcs_test.go TestGCSIdentifierCoverage |  |
| 8.12#3 | No finding on core/*. | holds | Makefile make dogfood |  |
| 8.13#1 | The three neg_* fixtures fail with T-M25-D4-6; both pos_* pass. | holds | internal/e2e/misra25_test.go TestMisra25/d4_6/neg_int_param |  |
| 8.13#2 | Dir 4.6 is enforced in docs/misra/directives.json with owner 8.13. | holds | internal/audit/gcs_test.go TestGCSSizedTypedefCoverage |  |
| 8.13#3 | No finding on core/* and examples/*. | fixed | internal/e2e TestPassingFixturesE2E/concurrent_counter, cxx_ringbuf, host_cat, ringbuf; make dogfood; make lint-runtimes |  |
| 8.14#1 | neg_pointer_only fails with T-M25-D4-8; pos_uses_sizeof and pos_opaque_header pass. | holds | internal/e2e/misra25_test.go TestMisra25/d4_8/uses |  |
| 8.14#2 | Dir 4.8 is enforced in docs/misra/directives.json, owner 8.14. | holds | internal/audit/gcs_test.go TestGCSStructHidingCoverage |  |
| 8.14#3 | No finding on core/* after any header split, and the cores still pass check --fast. | holds | Makefile make dogfood |  |
| 8.15#1 | TestMisra25/d4_9/neg_fn_macro fails with T-L1-NO-FN-MACRO; pos_inline_function_style passes. | holds | internal/e2e/misra25_test.go TestMisra25/d4_9/neg_fn_macro |  |
| 8.15#2 | audit --gcs shows Dir 4.9 enforced, owner 8.15, rule T-L1-NO-FN-MACRO. | holds | internal/audit/gcs_test.go TestGCSFnMacroCoverage |  |
| 8.15#3 | No lint source change (git diff --stat tools/ is empty). | record | docs/v0.4.0/STATE.md | one-time diff fact of that card; STATE row records 'no lint change' |
| 8.16#1 | Every addon rule number in cppcheck-addon-rules.txt has a map entry or a written n/a reason in the same file. | holds | internal/diag/misra_map_test.go TestMisraMapCoversAddonRules |  |
| 8.16#2 | neg_9_1, neg_21_13, neg_21_17 fail at their named gates; the coverage rows for 9.1, 21.13, 21.17 are ... | holds | internal/e2e/misra25_test.go TestMisra25/legacy/neg_9_1 |  |
| 8.16#3 | grep -rn '2012' --include=*.go internal cmd \| grep -v misra_map is still empty (TestNoC2012InUserFacingText ... | holds | internal/diag/misra_map_test.go TestNoC2012InUserFacingText |  |
| 8.17#1 | go test ./internal/misra -run CWE -v passes: only numbers, only C90 ids. | holds | internal/misra/cwe_test.go TestCWEPairsKnownC90Guidelines |  |
| 8.17#2 | ./bin/tartarus explain --misra 17.7 --json \| jq -e '(.cwe \| length) > 0' exits 0. | fixed | cmd/tartarus TestCLIPromises |  |
| 8.17#3 | go test ./internal/diag -run TestSarifCWETags -v passes: a SARIF report for a failing fixture has ... | holds | internal/diag/sarif_test.go TestSarifCWETags |  |
| 8.17#4 | internal/misra/cwe_test.go proves the file holds only guideline and cwe keys per entry (a test, not a grep). | holds | internal/misra/cwe_test.go TestCWEPairsNumbersOnly |  |
| 8.18#1 | fix --apply on each before/ yields exactly after/ and the fast re-verify passes; attempts in ... | holds | internal/e2e/misra25_test.go TestFix/T-MISRA-10.3 |  |
| 8.18#2 | The ambiguous 10.3 fixture is left byte-identical and reported as no_mechanical_fix; the locked-file case ... | holds | internal/e2e/misra25_test.go TestFix/T-MISRA-10.3/ambiguous |  |
| 8.18#3 | TestMachineFixRulesHaveFixtures fails if a rule is flipped to machine without a fixture (checked by a ... | holds | internal/fix/fix_test.go TestMachineFixRulesHaveFixtures |  |
| 8.19#1 | ./bin/tartarus audit core/t_diff --locks --json lists the slice with lock_valid: true. | holds | cmd/tartarus/audit_locks_test.go TestAuditLocksCLI |  |
| 8.19#2 | The drift and stale unit tests pass; the tampered temp copy reports T-L0-CONTRACT-DRIFT. | holds | internal/audit/locks_test.go TestLocksDrift |  |
| 8.19#3 | --gcs output on examples/ringbuf is byte-identical to its pre-card golden file. | holds | internal/e2e/audit_locks_test.go TestAuditGCSGoldenE2E |  |
| 8.20#1 | Each neg_* fixture fails with T-L1-BANNED-LIBC or T-L1-BANNED-HEADER on the stated line and its hint names ... | holds | internal/e2e/misra25_test.go TestMisra25/banned |  |
| 8.20#2 | go test ./internal/diag -run Replacement passes: the new rows resolve to existing replacements, ... | holds | internal/diag/replacement_test.go TestReplacementGapsShrinkOnly |  |
| 8.20#3 | The six guideline rows are enforced in coverage.json. | fixed | internal/misra TestPromisedRows; scripts/strictness-check.sh |  |
| 8.21#1 | Every neg_* fixture fails (T-L1-BANNED-HEADER or T-M25-OS-CONFINE); pos_t_host_use and pos_t_os pass. | holds | internal/e2e/misra25_test.go TestMisra25/os_confine |  |
| 8.21#2 | scripts/check-banned-includes.sh --self-test passes, and scripts/check-banned-includes.sh core include ... | fixed | internal/closescripts TestStandaloneScripts/banned-includes, banned-includes-repo |  |
| 8.21#3 | scripts/check-shrink-only.sh docs/misra/own-findings.json passes and the file has fewer entries than before. | holds | .github/workflows/ci.yml scripts/check-shrink-only.sh |  |
| 8.21#4 | make dogfood is green (the cores still build and test). | holds | Makefile make dogfood |  |
| 8.21b#1 | scripts/asm-inventory.sh --max-files 7 --max-lines 920 passes: the 4 Linux per-CPU files, plus ... | holds | scripts/card-preflight.sh TestCardPreflight |  |
| 8.21b#2 | Every Linux capability row in docs/runtime-markers.md names a test, and each test passes on its lanes; no ... | fixed | internal/cards TestCapabilityTables |  |
| 8.21b#3 | make dogfood and the fresh-cache make verify-run are green, and the L3-kernel boots pass on i386, sparc and ... | holds | Makefile make verify-run |  |
| 8.21d#1 | card-verify.sh prints the per-line timing table and writes the JSON (test with a two-line fixture card). | holds | scripts/test-card-verify.sh TestCardVerifySpine |  |
| 8.21d#2 | With the spine, the 8.21b Verify block's per-slice check --fast, TestNegativeFixturesE2E and make dogfood ... | record | docs/v0.4.0/STATE.md |  |
| 8.21d#3 | card-preflight.sh fails within 5 minutes on each of five planted faults, each in its own fixture tree: a ... | fixed | scripts/image-tests.sh: TestCardPreflight |  |
| 8.21d#4 | tartarus amend refuses (a) before any L1 pass on the current bytes and (b) with a stale review, each with ... | holds | cmd/tartarus/amendguard_test.go TestAmendGuards |  |
| 8.21d#5 | go test ./... passes; 0 orphans. | holds | Makefile make test-unit |  |
| 8.21e#1 | A comment-only edit to arch/linux/t_os_sys.x86_64.S followed by make image reuses every L3 and L4 run result ... | record | docs/v0.4.0/STATE.md |  |
| 8.21e#2 | The sampled audit fails on a planted wrong cache entry and passes otherwise. | holds | internal/gates/execcache_test.go TestCacheAudit/gate_cache_planted_wrong_entry |  |
| 8.21e#3 | The scheduler stress test passes all five safety checks; the island never shows a Tartarus process on CPUs ... | fixed | scripts/image-tests.sh: TestSchedulerHostSafety |  |
| 8.21e#4 | CP 8.21d's timing table shows the before/after wall time of the 8.21b Verify block; recorded in STATE.md. | record | docs/v0.4.0/STATE.md |  |
| 8.21e#5 | go test ./... passes; 0 orphans. | holds | Makefile make test-unit |  |
| 8.21h#1 | The four fixtures behave as stated; every earlier test-strictness-check.sh case still passes. | holds | scripts/test-strictness-check.sh TestCloseScripts/strictness-check |  |
| 8.21h#2 | sign-loosening.sh without --key picks the key listed in docs/allowed_signers (temp-HOME fixture) and stops ... | holds | scripts/test-strictness-check.sh TestCloseScripts/strictness-check |  |
| 8.21h#3 | scripts/strictness-check.sh on the tree reports no new kind g finding beyond those already in the ledger. | holds | scripts/drift-check.sh TestCloseScripts/drift-check |  |
| 8.21h#4 | STATE.md's "Kind g detector limit" note says the gap is closed. | record | docs/v0.4.0/STATE.md |  |
| 8.21i#1 | No test file left in internal/gates is a *slice* file by item 1's rule, and the new package does not import ... | fixed | internal/slicetest TestNoSliceTestsInGates, TestSliceTestNoGates |  |
| 8.21i#2 | Test and subtest pass counts across both packages are at least the counts before; every moved test keeps its ... | record | docs/v0.4.0/STATE.md |  |
| 8.21i#3 | go test ./internal/gates is at least 60 s faster, and after a one-line gate-code edit the moved tests are ... | record | docs/v0.4.0/STATE.md |  |
| 8.21i#4 | go test ./... passes; 0 orphans. | holds | Makefile make test-unit |  |
| 8.21f#1 | 12 implementations x 2 lanes measured, each diff-exec equal to its twin. | record | docs/research; internal/timing TestNearAsmSavedResults | a 25-minute measurement; its saved results are tested |
| 8.21f#2 | Report written with per-routine ratios, A/A bands and gap causes. | record | docs/research | a report |
| 8.21f#3 | A Tier -1 recommendation stated as a decision for Andrew (the roadmap changes only after his ruling). | record | docs/research/near-asm-experiment.md |  |
| 8.21f#4 | go test ./... passes; 0 orphans. | holds | Makefile make test-unit |  |
| 8.21j#1 | A card close runs no fresh-cache verify-run; it runs the affected E2E tests on the warm cache. | holds | scripts/test-card-verify.sh TestCardVerifySpine |  |
| 8.21j#2 | Every closed commit gets a trailing full verify-run stamp. checkpoint-close.sh refuses while the previous ... | fixed | internal/closescripts TestCloseScripts/checkpoint-close; internal/cards TestVerifyRunIsWhole |  |
| 8.21j#3 | PR, merge and tag steps refuse an unstamped commit. | record | docs/loosening-ledger.json |  |
| 8.21j#4 | CP 8.21f's Verify checks its saved results plus a smoke run, under a signed ledger entry. | record | docs/loosening-ledger.json |  |
| 8.21j#5 | E2E containers are at 3 if measured faster with the same verdicts; otherwise at 2, with the reason in ... | holds | internal/e2e/run_test.go TestSandboxSlots |  |
| 8.21j#6 | go test ./... passes; 0 orphans. | holds | Makefile make test-unit |  |
| 8.21g#1 | docs/bug-classes.json and the generated docs/bug-classes.md exist; every class has a catcher or a ruled ... | holds | scripts/plan-coherence.sh scripts/drift-check.sh plan-coherence edge |  |
| 8.21g#2 | scripts/plan-coherence.sh passes and fails on a seeded fixture of each defect type (no catcher, dependency ... | fixed | internal/closescripts TestStandaloneScripts/plan-coherence |  |
| 8.21g#3 | Decision pack answered by Andrew; plan files updated to his rulings. | record | docs/research/cp8.21g-plan-coherence_decisions.md |  |
| 8.21g#4 | make lint-docs and go test ./... pass; 0 orphans. | holds | Makefile make lint-docs |  |
| 8.21c#1 | scripts/asm-inventory.sh --max-files 5 passes against docs/asm-budget.json (new, shrink-only, checked on ... | changed | internal/closescripts TestStandaloneScripts/asm-inventory | the signed L-075 raised the generated count to 8 for CP 9.5; hand-written stays 1 |
| 8.21c#2 | Every capability row in docs/runtime-markers.md names a test, and each test passes on its lanes; no test or ... | fixed | internal/cards TestCapabilityTables |  |
| 8.21c#3 | TestSiteAssertGate passes with TARTARUS_IMAGE set: each prototype core's slice code is within the converted ... | holds | internal/gates/siteassert_test.go TestSiteAssertGate/prototype_cores |  |
| 8.21c#4 | make dogfood and the fresh-cache make verify-run are green, and all trap, canary and DOS negatives still ... | holds | Makefile make verify-run |  |
| 8.21k#1 | Every paired-rule timing gate is listed with its process model; each one either spreads its rounds across ... | holds | internal/timing TestTimingProcessModels | the criterion asks for a complete list with a stated model; a new timing check without an entry fails |
| 8.21k#2 | Quiet mode: a timing step waits for registered host-bounded work and blocks new work, with a test for each ... | holds | scripts/test-host-bounded.sh TestHostBoundedQuiet |  |
| 8.21k#3 | The CP 8.21f experiment is re-run with -timeout 60m, the report is updated, and the i386 long long multiply ... | record | docs/research/near-asm-experiment.md |  |
| 8.21k#4 | Andrew has ruled on how held cells are judged; any loosening is signed. | record | docs/v0.4.0/STATE.md |  |
| 8.21k#5 | go test ./... passes; 0 orphans. | holds | Makefile make test-unit |  |
| 8.21l#1 | A $ argument reaches the command unchanged through host-bounded.sh (tested on the real path and with a fake ... | holds | scripts/test-host-bounded.sh TestHostBoundedQuiet |  |
| 8.21l#2 | docker-bounded.sh and the tartarus binary register as host work, tested; the lock directory agrees across ... | holds | internal/docker/hostwork_linux_test.go TestHostWorkLockDirMatchesScripts |  |
| 8.21l#3 | Andrew has run the root step; scripts/bench-irqs.sh check passes, and the boot service is installed. | record | docs/v0.4.0/STATE.md | host state only: the root step and the installed boot service are a record; check's logic is tested on a fake /proc, not the real host. |
| 8.21l#4 | The three hand-written rules judge through timing.JudgeWithRetry, and each timed rule's spread is recorded. | fixed | internal/cards TestPromisedFacts |  |
| 8.21l#5 | An old image's asserts failure names the fix. | holds | internal/opencode/lint_test.go TestOldImageLintNamesTheFix |  |
| 8.21l#6 | go test ./... passes; 0 orphans. | holds | Makefile make test-unit |  |
| 8.21a#1 | Both handle_leak negatives fail with their rules on every executed Linux lane, and the branch negative also ... | fixed | internal/e2e TestNegativeFixturesE2E/104, 105; TestMisra25/d4_13 | three Linux lanes added to the list |
| 8.21a#2 | t_os_fini and t_os_open_count are proved (L5) and tested; t_os stays within its amendment budget. | holds | L5-cbmc on core/t_os and L0-core-lock-verify (make dogfood) |  |
| 8.21a#3 | Dir 4.13 is enforced with owner 8.21a; scripts/gen-gep.sh output is committed. | fixed | internal/misra TestPromisedRows |  |
| 8.21a#4 | make dogfood and the fresh-cache make verify-run are green with no exemption, skip or cap raise (any needed ... | holds | Makefile make verify-run |  |
| 8.22#1 | The three neg_* fixtures fail with their ids; both pos_* pass. | holds | internal/e2e/misra25_test.go TestMisra25/essential |  |
| 8.22#2 | The three coverage rows are enforced. | holds | scripts/strictness-check.sh |  |
| 8.22#3 | No finding on core/*; make dogfood tests still pass after any rewrites. | holds | Makefile make dogfood |  |
| 8.23#1 | The four neg_* fixtures fail with T-M25-R11-1, T-M25-R11-2, T-M25-R17-12, T-M25-R18-9 respectively; ... | holds | internal/e2e/misra25_test.go TestMisra25/conversions |  |
| 8.23#2 | Four coverage rows enforced. | holds | scripts/strictness-check.sh |  |
| 8.23#3 | No finding on core/* and examples/*. | fixed | internal/e2e TestPassingFixturesE2E/concurrent_counter, cxx_ringbuf, host_cat, ringbuf; make dogfood; make lint-runtimes |  |
| 8.24#1 | Both neg_* fixtures fail with T-M25-R17-13; pos_const_ptr_to_fn passes. | holds | internal/e2e/misra25_test.go TestMisra25/r17_13 |  |
| 8.24#2 | fix --apply on the before/ fixture produces after/ and the fast re-verify passes. | holds | internal/e2e/misra25_test.go TestFix/T-M25-R17-13 |  |
| 8.24#3 | No finding on core/*. | holds | Makefile make dogfood |  |
| 8.25#1 | Both neg_* fixtures fail with T-M25-R21-15; both pos_* pass. | holds | internal/e2e/misra25_test.go TestMisra25/r21_15 |  |
| 8.25#2 | Coverage row 21.15 is enforced. | holds | scripts/strictness-check.sh |  |
| 8.25#3 | No finding on core/*. | holds | Makefile make dogfood |  |
| 8.26#1 | The four neg_* fixtures fail with T-M25-R20-1, -2, -6, -8; pos_clean passes. | holds | internal/e2e/misra25_test.go TestMisra25/preproc |  |
| 8.26#2 | Four coverage rows enforced. | holds | scripts/strictness-check.sh |  |
| 8.26#3 | No finding on core/*, include/, examples/*. | fixed | internal/e2e TestPassingFixturesE2E/concurrent_counter, cxx_ringbuf, host_cat, ringbuf; make dogfood; make lint-runtimes |  |
| 8.27#1 | The three neg_* fixtures fail with T-M25-R20-15 or T-M25-R5-10 (neg_define_gnu_source with the feature-macro ... | holds | internal/e2e/misra25_test.go TestMisra25/reserved |  |
| 8.27#2 | Coverage rows 20.15 and 5.10 are enforced. | holds | scripts/strictness-check.sh |  |
| 8.27#3 | No finding on core/*, include/ (the guards and T_* macros must not collide). | holds | Makefile make dogfood |  |
| 8.27a#1 | The set of (slice, gate) checks the preflight runs is the same before and after, shown by a test. | changed | internal/cardpreflight | CP 9.13b: the preflight asks only for the lanes a slice has |
| 8.27a#2 | No sandbox leaves CPUs 0-11 or the memory budget. | holds | internal/docker/runguard_test.go TestContainerRunArgs |  |
| 8.27a#3 | The preflight runs its slices side by side, and the planted faults of scripts/test-card-preflight.sh still ... | fixed | scripts/image-tests.sh: TestCardPreflight |  |
| 8.27a#4 | A second go test ./... with nothing changed replays the preflight's results, or STATE.md says which input ... | record | docs/v0.4.0/STATE.md | STATE.md:782-783 names the four inputs that changed with no source change, and the tests that still rerun and why |
| 8.27a#5 | STATE.md has the before and after table. No gate, lane, test or fixture is dropped. | record | docs/v0.4.0/STATE.md | before and after table; the same 140 verdicts recorded at STATE.md:780 |
| 8.27b#1 | The E2E run executes the same set of (test, slice, gate) checks before and after, compared from the two logs ... | record | docs/v0.4.0/STATE.md | the two runs' invocations compared by arguments from the two logs, a one-time comparison |
| 8.27b#2 | An edit to a script run by a moved or remaining script test makes Go run that test again (seeded, then ... | record | docs/v0.4.0/STATE.md | seeded then reverted; TestScriptsAreStaged (internal/scripttest/scripttest_test.go:100) now holds each script test to a Stage copy |
| 8.27b#3 | No sandbox leaves CPUs 0-11 or the memory budget, and no sandbox deadline includes a slot wait. | fixed | internal/cards TestPromisedFacts; internal/docker TestContainerRunArgs |  |
| 8.27b#4 | After a preflight with nothing changed since, go test ./... replays cmd/tartarus and runs TestCardPreflight; ... | record | docs/v0.4.0/STATE.md | close measurement: cmd/tartarus replayed, TestCardPreflight in internal/cardpreflight always runs outside a preflight |
| 8.27b#5 | The E2E suite is faster on the same image, with the same verdicts, and no single test runs alone for the ... | record | docs/v0.4.0/STATE.md | the E2E before and after table (797 s to 737 s, same 551 invocations, 485 tests passed) |
| 8.27b#6 | STATE.md has the before and after table. No gate, lane, test or fixture is dropped. | record | docs/v0.4.0/STATE.md | the before and after table; verdicts and invocations unchanged (747), the 8 extra passes are the size subtests |
| 8.28#1 | neg_too_long and neg_collision_at_31 fail with T-M25-R5-1; pos_exactly_31 (a 31-character name) passes. | holds | internal/e2e/misra25_test.go TestMisra25/r5_1/neg_too_long |  |
| 8.28#2 | The limit flag changes the result (a unit test passes --ext-ident-limit=6 and sees the finding). | holds | internal/e2e/misra25_test.go TestMisra25/r5_1/limit |  |
| 8.28#3 | No finding on core/*. | holds | Makefile make dogfood |  |
| 8.28a#1 | A hidden live owner reports running. Waiters wake on the exact SHA's pass or failure, including a verdict ... | holds | scripts/test-trailing-liveness.sh TestTrailingVerify/liveness |  |
| 8.28a#2 | While ownership is live or uncertain, no duplicate or competing start, premature timing work, deletion, ... | holds | scripts/test-trailing-liveness.sh TestTrailingVerify/liveness |  |
| 8.28a#3 | Tests cover legacy records, missing and malformed data, PID reuse, abrupt owner death with a surviving ... | holds | scripts/test-trailing-liveness.sh TestTrailingVerify/liveness |  |
| 8.28a#4 | Existing trailing, quiet-mode and card integration tests pass. The evidence names the original failing case ... | holds | cmd/tartarus/cardscripts_test.go TestTrailingVerify/stamps |  |
| 8.28b#1 | make, card-verify.sh, card-preflight.sh, measure-assert-forms.sh and the Go test use 210 s when the caller ... | fixed | internal/envcfg TestRepoFormalTimeout |  |
| 8.28b#2 | The slow-proof note in a report names 28% of 3m30s; a proof that hangs still fails with the timeout error. | fixed | internal/gates TestL5Budget/repo_numbers, hung_proof_fails |  |
| 8.28b#3 | All core slices pass L5 at the new limit, and STATE.md lists the cold times. | record | docs/v0.4.0/STATE.md |  |
| 8.28b#4 | A Go test binary gets 20 minutes in every make step and card Verify block, and a caller's -timeout wins. | holds | scripts/test-host-bounded.sh TestHostBoundedQuiet |  |
| 8.28b#5 | The ledger entries are signed and scripts/strictness-check.sh reports no unsigned loosening. | holds | scripts/strictness-check.sh |  |
| 8.29#1 | neg_unused_label fails with T-M25-R2-6, neg_unused_static with T-M25-R2-8; both pos_* pass. | holds | internal/e2e/misra25_test.go TestMisra25/unused/neg_unused_label |  |
| 8.29#2 | Coverage rows 2.6 and 2.8 are enforced. | holds | scripts/strictness-check.sh |  |
| 8.29#3 | No finding on core/* and examples/*. | fixed | internal/e2e TestPassingFixturesE2E/concurrent_counter, cxx_ringbuf, host_cat, ringbuf; make dogfood; make lint-runtimes |  |
| 8.30#1 | Both neg_* fixtures fail with T-M25-R4-1; both pos_* pass. | holds | internal/e2e/misra25_test.go TestMisra25/r4_1/neg_hex_runon |  |
| 8.30#2 | Coverage row 4.1 is enforced. | holds | scripts/strictness-check.sh |  |
| 8.30#3 | No finding on core/* (the JSON and C scanner cores contain many escapes). | holds | Makefile make dogfood |  |
| 8.31#1 | Both neg_* fixtures fail with T-M25-R6-3; both pos_* pass (the struct case stays governed by the existing ... | holds | internal/e2e/misra25_test.go TestMisra25/r6_3/neg_union_bitfield |  |
| 8.31#2 | Coverage row 6.3 is enforced. | holds | scripts/strictness-check.sh |  |
| 8.31#3 | No finding on core/*. | holds | Makefile make dogfood |  |
| 8.32#1 | neg_args_shared_global and neg_volatile_twice fail with T-M25-R13-2; pos_sequenced passes. | holds | internal/e2e/misra25_test.go TestMisra25/r13_2/neg_args_shared_global |  |
| 8.32#2 | neg_diff_exec fails at L4-diff-exec with T-L4-DIFF-DIVERGENCE (verify first that gcc and clang really differ ... | holds | internal/e2e/misra25_test.go TestMisra25/r13_2/neg_diff_exec |  |
| 8.32#3 | Coverage row 13.2 is partial with both evidence layers named. | fixed | internal/misra TestPromisedRows |  |
| 8.33#1 | Both neg_* fixtures fail with T-M25-R12-5 (one under --compliance=tier1); both pos_* pass. | fixed | internal/cards TestPromisedFacts; internal/e2e TestMisra25/r12_5 |  |
| 8.33#2 | Coverage row 12.5 is enforced, category Mandatory. | holds | internal/misra/mandatory_test.go TestMandatoryCoverage/12.5 |  |
| 8.33#3 | No finding on core/*. | holds | Makefile make dogfood |  |
| 8.33a#1 | Every timed program runs right after two bursts with the clock up, or after the wait is spent; a test covers ... | holds | internal/gates/bench_test.go TestBenchWakesCPU/waits_for_the_clock |  |
| 8.33a#2 | TestObjConstZeroCostE2E/bench passes on the charger with the 5% ceiling unchanged. | record | docs/v0.4.0/STATE.md |  |
| 8.33a#3 | scripts/strictness-check.sh reports no unsigned loosening. | holds | .github/workflows/ci.yml No unsigned loosening (CP 8.11a) |  |
| 8.34#1 | The two static neg_* fixtures fail with T-M25-R19-1; pos_memmove and pos_disjoint_halves pass. | holds | internal/e2e/misra25_test.go TestMisra25/r19_1 |  |
| 8.34#2 | neg_cbmc_overlap fails at L5-cbmc (T-L5-CBMC) from CBMC's own non-overlap check on a real failing model (no ... | holds | internal/e2e/misra25_test.go TestMisra25/r19_1/neg_cbmc_overlap |  |
| 8.34#3 | Coverage row 19.1 names both evidence kinds. | fixed | internal/misra TestPromisedRows |  |
| 8.35#1 | The two static neg_* fixtures fail with T-M25-R21-18; neg_asan_dynamic fails at L4-asan-ubsan, ... | holds | internal/e2e/misra25_test.go TestMisra25/r21_18 |  |
| 8.35#2 | Coverage row 21.18 names all three evidence kinds and is Mandatory. | fixed | internal/misra TestPromisedRows |  |
| 8.35#3 | No finding on core/*. | holds | Makefile make dogfood |  |
| 8.36#1 | neg_getenv_write_tier1 fails with T-M25-R21-19, neg_strerror_stale_tier1 with T-M25-R21-20, the four ... | holds | internal/e2e/misra25_test.go TestMisra25/r21_19_20 |  |
| 8.36#2 | go test ./internal/diag -run Replacement passes with one row for each of the four names and no change to ... | fixed | scripts/image-tests.sh: TestReplacementInvariant |  |
| 8.36#3 | Both example slices pass tartarus check on every lane that applies to them, with CBMC. | fixed | scripts/image-tests.sh: TestReplacementInvariant/slice_check |  |
| 8.36#4 | Coverage rows 21.19 and 21.20 are partial for all tiers, each with its failing fixture and two evidence ... | fixed | internal/misra TestPromisedRows |  |
| 8.37#1 | The static neg_* fixtures fail with T-M25-R22-2; neg_asan_invalid_free_tier1 fails at L4-asan-ubsan; ... | holds | internal/e2e/misra25_test.go TestMisra25/r22_2/pos_free_once_tier1 |  |
| 8.37#2 | Coverage row 22.2 states both routes (detector for Tiers 1-3, construction for Tier 0). | fixed | internal/misra TestPromisedRows |  |
| 8.37#3 | No finding on core/*. | holds | Makefile make dogfood |  |
| 8.38#1 | The three Tier 1 neg_* fixtures fail with T-M25-R22-4, T-M25-R22-5, T-M25-R22-6; pos_stream_ok_tier1 passes; ... | holds | internal/e2e/misra25_test.go TestMisra25/r22_4_6/neg_write_readonly_tier1 |  |
| 8.38#2 | Coverage rows 22.4-22.6 are enforced for Tiers 1-3 with the by-construction note for Tier 0. | fixed | internal/misra TestPromisedRows |  |
| 8.38#3 | No finding on core/*. | holds | Makefile make dogfood |  |
| 8.39#1 | go test ./internal/misra -run Mandatory -v passes with exactly 14 rows, each with an enforcing owner and an ... | holds | internal/misra/mandatory_test.go TestMandatoryCoverage |  |
| 8.39#2 | go test ./internal/e2e -run TestMisra25Mandatory (e2e on) fails all 14 neg fixtures as expected and passes ... | holds | internal/e2e/misra25_test.go TestMisra25Mandatory |  |
| 8.39#3 | ./bin/tartarus audit . --gcs --json \| jq -e '.summary.unenforced_mandatory == 0 and .summary.deviations == ... | holds | .github/workflows/ci.yml ci.yml step mandatory-coverage |  |
| 8.39#4 | Temporarily setting one Mandatory row to unenforced makes the gate fail (then restored). | holds | internal/audit/mandatory_test.go TestMandatoryRepository |  |
| 8.40#1 | fix --apply on the 15.6 before/ yields after/ and the fast re-verify passes; the ambiguous case is ... | holds | internal/e2e/misra25_test.go TestFix/T-MISRA-15.6 |  |
| 8.40#2 | fix --apply on the 15.7 before/ changes nothing; fix (dry run) prints the suggested diff. | holds | internal/e2e/misra25_test.go TestFix/T-MISRA-15.7 |  |
| 8.40#3 | TestMachineFixRulesHaveFixtures still passes with the two new rule entries. | holds | internal/fix/fix_test.go TestMachineFixRulesHaveFixtures |  |
| 8.41#1 | fix --apply on the before/ fixture yields after/ and the fast re-verify passes; the code-line case is ... | holds | internal/e2e/misra25_test.go TestFix/T-L1-LINE-LEN |  |
| 8.41#2 | TestMachineFixRulesHaveFixtures passes with T-L1-LINE-LEN now machine. | holds | internal/fix/fix_test.go TestMachineFixRulesHaveFixtures |  |
| 8.41#3 | testdata/negative/27_line_length still fails with T-L1-LINE-LEN (the rule itself is unchanged). | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/27_line_length |  |
| 8.44#1 | Both negative fixtures fail at L0 with T-L0-FEATURE-MACRO; a Tier 1 manifest with the same flag is accepted. | holds | internal/contract/contract_test.go TestFeatureMacroRejectedTier0CFlags |  |
| 8.44#2 | The list-sync test passes: the Go constant and the lint message list are identical. | holds | internal/contract/contract_test.go TestFeatureTestMacrosHeaderInSync |  |
| 8.44#3 | ./bin/tartarus explain T-L0-FEATURE-MACRO prints summary, rationale, hint and example. | fixed | cmd/tartarus TestCLIPromises |  |

### M9

| Line | Criterion | Verdict | Proof today | Note |
| :- | :- | :- | :- | :- |
| 9.1#1 | The indirect self-deadlock fixture fails with T-L1-CONCURRENT-LOCK naming the chain A -> B. | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/108_indirect_selfdeadlock |  |
| 9.1#2 | testdata/concurrency_ok passes; every pre-existing concurrency fixture (examples/concurrent_counter, ... | holds | internal/e2e/cards_test.go TestPassingFixturesE2E/concurrency_ok |  |
| 9.1#3 | make dogfood is unchanged (no new findings on core/*). | holds | Makefile make dogfood |  |
| 9.2#1 | The two-TU ABBA fixture fails with a cycle diagnostic that names both files and lines; the positive twin ... | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/109_abba_two_tus |  |
| 9.2#2 | The report contains lock_order with the edges. | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/109_abba_two_tus |  |
| 9.2#3 | No change to single-TU results of existing fixtures. | holds | internal/gates/lockorder_test.go TestLockOrderMergeSingleTUCycleNotDuplicated |  |
| 9.3#1 | Each of the five negative fixtures fails with its own rule id on c11_strict; each passing twin is clean. | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E |  |
| 9.3#2 | A portable (Tier 0) slice is never checked by this visitor (test: the same source under portable produces ... | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/115_c11_on_tier0 |  |
| 9.3#3 | docs/misra coverage lists 22.11 to 22.15 as enforced. | holds | internal/diag/misra_floor_test.go TestC11ThreadRulesFloorAndSeverity |  |
| 9.4#1 | All six negative fixtures fail with their rule ids on c11_strict; passing twins are clean. | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E |  |
| 9.4#2 | 9.3's fixtures still behave the same. | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E |  |
| 9.4#3 | Coverage data lists 22.16 to 22.20 and 21.26 as enforced. | holds | internal/diag/misra_floor_test.go TestC11ThreadRulesFloorAndSeverity |  |
| 9.5#1 | tartarus check core/t_atomic is green on native, TSan and DOS lanes; SPARC lanes pass using the ldstub ... | holds | Makefile make dogfood |  |
| 9.5#2 | The stress test gives an exact count under L4-tsan with no race reports. | holds | core/t_atomic/test_t_atomic_tsan.c L4-tsan |  |
| 9.5#3 | audit --gcs for the slice shows Dir 4.3 enforced and Dir 4.2 attested. | fixed | internal/e2e TestCardCommandsE2E/gcs_atomic |  |
| 9.5#4 | tartarus check core/t_ring is green under L4-tsan with the producer/consumer test; examples/ringbuf still ... | holds | Makefile make dogfood |  |
| 9.6#1 | The three negative fixtures fail with their ids; passing twins and core/t_atomic are clean. | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E |  |
| 9.6#2 | ./bin/tartarus audit --json includes the limitation string and limitations[]. | fixed | internal/e2e TestCardCommandsE2E/audit_limitations |  |
| 9.6#3 | TestEveryRuleIsAgentNative passes; no mention of GenMC anywhere. | fixed | internal/cards TestNowhereInTheRepo | the card's own scope: shipped code; the plan may say why it is not used |
| 9.7#1 | Both negative fixtures fail with their ids on c11_strict; passing twins are clean. | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/125_c11_12_6 |  |
| 9.7#2 | Tier 0 slices are not checked. | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/127_c11_atomics_on_tier0 |  |
| 9.7#3 | Coverage data lists 12.6 and 11.10 as enforced. | holds | internal/diag/misra_floor_test.go TestC11ThreadRulesFloorAndSeverity |  |
| 9.8#1 | tartarus check core/t_spinlock green; TSan test reports no race and the counter is exact. | holds | Makefile make dogfood |  |
| 9.8#2 | CBMC proves the lock/unlock and irq pairing properties. | holds | core/t_spinlock/formal_t_spinlock.c L5-cbmc |  |
| 9.8#3 | include/tartarus_arch.h contains only the three prototypes and a comment on who implements them. | fixed | internal/cards TestPromisedText |  |
| 9.9#1 | TSan reports no race in the four-thread tests; results equal the sequential model. | holds | internal/gates/spill.go L4-spill |  |
| 9.9#2 | CBMC proofs listed pass; the pin-across-unlock test returns the status and the container passes its ... | holds | core/t_page_shared/formal_t_page_shared.c L5-cbmc |  |
| 9.9#3 | L4-spill passes for the shared variants; gen check is clean. | holds | internal/gen/pool_test.go TestPoolTemplate/core_t_pool_matches |  |
| 9.10#1 | Both chain fixtures fail with T-L1-STACK-CALLGRAPH and print the worst path; passing twins pass. | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/128_stack_chain_freestanding |  |
| 9.10#2 | stack.by_entry[] appears in the JSON report for every core; no existing core exceeds its budget (if one ... | fixed | internal/e2e TestStackReportE2E |  |
| 9.10#3 | stack_budget above the ceiling is rejected by the manifest. | holds | internal/contract/stack_budget_test.go TestValidateStackBudget/bad_freestanding_over_ceiling |  |
| 9.11#1 | The thread create/join test passes natively and under L4-tsan; UART and wasm lanes return T_OS_UNSUPPORTED. | changed | core/t_os/test_t_os.c; internal/e2e TestPassingFixturesE2E/c11_threads | the wasm lane moved to CP 12.1; the UART half is tested |
| 9.11#2 | The affinity and NUMA tests pass natively (with the documented skip reason where the sandbox hides ... | holds | core/t_os/test_t_os.c L4-tsan |  |
| 9.11#3 | Regeneration test passes; tartarus check core/t_os green. | holds | internal/osgen/osgen_test.go TestRegenerationIsClean |  |
| 9.11#4 | No <sched.h>, _GNU_SOURCE or -D feature macro anywhere in the slice (grep test). | fixed | internal/cards TestNowhereInTheRepo |  |
| 9.12#1 | CBMC bookkeeping proofs pass (L5-cbmc green for core/t_threads); the pool test (four starts, fifth returns ... | holds | core/t_threads/test_t_threads.c L4-tsan |  |
| 9.12#2 | The stale-handle test, the fork re-init test and the unsupported-backend stub test pass; the queue example ... | holds | internal/slicetest/threads_test.go ThreadsHostLifecycle/fork_reinit |  |
| 9.12#3 | No pthread, <threads.h> or CreateThread name appears in core/t_threads production sources (global ... | holds | internal/gates/threadcreate.go L1-tartarus-lint |  |
| 9.13#1 | Both negative fixtures fail with T-L1-THREAD-CREATE; the t_threads user slice passes; the quarantine fixture ... | holds | internal/e2e/e2e_test.go TestNegativeFixturesE2E/131_thread_create_direct |  |
| 9.13#2 | core/t_threads itself passes the rule. | holds | internal/e2e/e2e_test.go TestThreadCreationE2E/core/t_threads |  |
| 9.13#3 | Dir 5.3 shows enforced in audit --gcs. | holds | internal/e2e/audit_locks_test.go TestAuditGCSGoldenE2E |  |
| 9.13a#1 | With the state file deleted, amend on a slice at its limit still refuses with T-L0-CIRCUIT-BREAKER (a test ... | holds | cmd/tartarus/amendcount_test.go TestAmendBudgetSurvivesDeletedState |  |
| 9.13a#2 | A mechanical re-pin, an upgrade, gen and migrate each keep the count (one test each). | holds | internal/gen/amendcount_test.go TestAmendmentCountCarriedByGen |  |
| 9.13a#3 | The strictness check reports a lowered, dropped and re-created count (three failing examples). | holds | scripts/test-strictness-check.sh TestCloseScripts/strictness-check |  |
| 9.13a#4 | Seeding changes no lock_digest and no dep_locks pin; the evidence lists count and source per slice. | record | docs/v0.4.0/research/cp9.13a-amendment-counts.md | seeding record: 107 locks, count and source per slice; lines 11-12 say lock_digest, dep_locks and hashes are those of 39dadfb |
| 9.13a#5 | core/t_lock passes unchanged. | holds | Makefile make dogfood |  |
| 9.13b#1 | Two MemTotal values 64 KiB apart give one gate key, and a check and an E2E child give one gate key (tests ... | holds | internal/gates/cache_test.go TestGateCache/key_survives_a_boot |  |
| 9.13b#2 | After a passing dogfood, the E2E suite reuses the gates of every slice whose bytes are the same; the ... | holds | internal/e2e TestSandboxKeyIsTheChecks | the count is in docs/v0.4.0/research/cp9.13b-speed.md; the test pins the shared key |
| 9.13b#3 | The selection picks fewer than all tests for at least one of the last ten commits, and a stale ... | holds | internal/e2e TestAffectedSelect | the ten commits are a record; the test has selections that pick few and both that pick all |
| 9.13b#4 | No slice runs an L3 lane twice in preflight, and none loses the lane it has (the list of slice and lane is ... | holds | internal/gates/preflightlanes_test.go TestPreflightL3Gates |  |
| 9.13b#5 | The trailing run stays whole, on a fresh cache, with its 5% audit. | fixed | internal/cards TestVerifyRunIsWhole |  |

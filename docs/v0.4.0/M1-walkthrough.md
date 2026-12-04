# M1 walkthrough: the agent interface (2026-12-04)

Captured live on `m1` at the milestone close with `tartarus:dev`, using locked copies of fixtures (scratch paths shortened to `<w>`). Each item names the test that keeps it true.

## 1. A failing fixture as a v2 JSON report

`tartarus check <w>/03 --phase verify --json` on a locked copy of `testdata/negative/03_recursion`:

```json
{"report_schema":2,"status":"fail",
 "fails":[{"name":"L1-cppcheck-misra","repro":"…/bin/tartarus check <w>/03 --phase verify --only L1-cppcheck-misra --image tartarus:dev"},
          {"name":"L1-tartarus-lint", "repro":"…/bin/tartarus check <w>/03 --phase verify --only L1-tartarus-lint --image tartarus:dev"}],
 "diags":[{"rule_id":"T-MISRA-17.2","fingerprint":"d04f8c51fbcdbdd9","occurrences":1,"file":"rec.c","line":7},
          {"rule_id":"T-L1-PROVENANCE-STAMP","fingerprint":"5c1281767f0191d0","occurrences":1,"file":"rec.c","line":1}, …]}
```

(Excerpt, reshaped with `jq`.) Every diagnostic carries a 16-hex fingerprint and an occurrence count. The report validates against `schemas/report.v2.json` (`TestReportSchemaE2E`, every negative fixture).

## 2. The 200-repeat grouping

200 identical findings collapse into one diagnostic with `occurrences: 200`, and the budget summary keeps the true totals (`internal/diag/budget_test.go`: `TestBudgetGroups200`, `TestBudgetTruncates`; `TestBudgetE2E` end to end).

## 3. A SARIF file

`--format sarif` on the same slice validates against the vendored SARIF 2.1.0 schema (`scripts/check-jsonschema.sh --schemafile schemas/sarif-schema-2.1.0.json` → `ok -- validation done`). Each result carries its gate's repro in `properties.repro` (`TestSarifE2E`, `make sarif-validate`).

## 4. A repro line

Running the `L1-tartarus-lint` repro reruns only that gate: one gate in the report, failing on `T-L1-NO-RECURSION` (plus the stamp and doc findings of the same gate). The slice's attempt count stayed at 2 (the two full runs); the `--only` run used no retry (`TestReproOnEveryFailedGateE2E`).

## 5. `fix`: dry run, `--apply`, and the locked-file refusal

On a locked copy of `examples/ringbuf` with its provenance stamp removed:

```text
--- a/ringbuf.c
+++ b/ringbuf.c
@@ -1,3 +1,4 @@
+/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
fix: 1 fix(es) planned (dry run; use --apply to write)
```

The dry run left the file unchanged. `--apply` wrote the stamp and re-verified: `fix: applied 1 fix(es); re-verify (check --fast): pass` (`TestFixApplyUnlockedE2E`). On fixture 59, whose fix would touch a locked file, `fix --apply` exits 1 with `T-FIX-LOCKED` and writes nothing (`TestNegativeFixturesE2E/59`).

## 6. MCP `initialize` and `tools/list`

```json
{"id":1,"protocol":"2025-06-18","server":{"name":"tartarus","version":"v0.3.0"}}
{"id":2,"tools":["check","cleanup","doctor","explain","fix","guide","triage"]}
```

`tartarus mcp --print-config claude` prints `{"mcpServers":{"tartarus":{"command":"tartarus","args":["mcp"]}}}` (`TestMCPConformance`, `TestMCPPrintConfig`, and `TestMCPBinaryE2E` on the built binary). The server version reads `v0.3.0` because `VERSION` is bumped at release, not per milestone.

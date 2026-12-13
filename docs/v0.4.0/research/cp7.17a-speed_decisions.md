# CP 7.17a grill-me: decisions

Source: `cp7.17a-speed-research.md` (measurements, findings, constraints). Started 2026-12-11 after CP 7.17 (04c3626).
Locked context: Andrew's ruling on L5 speed (CP 7.12a, 2026-12-10: no assurance loss; per-program proof cache deferred to
v0.4.1 m5; gate scope per checkpoint; full dogfood + e2e at milestone close); Andrew's ruling on faster iteration
(CP 7.15a: R0 zero capability or accuracy loss, everything reaped by existing automation; R1 12 of 16 CPUs);
Andrew's direction on CP 7.17a (STATE.md).

| Q# | Decision | Option | Notes / conditions |
| :- | :- | :- | :- |
| 1 | Pull the per-program CBMC proof cache forward from v0.4.1 m5 into CP 7.17a | Pull it forward (Recommended) | Supersedes the deferral in the CP 7.12a L5 ruling; key engine-neutral and provably complete (sources, flags, unwind, image, CBMC version), or it is assurance loss; v0.4.1 m5 records it as moved |
| 2 | A card verification may reuse cached per-program CBMC proofs on an exact key match | Yes, with a backstop (Recommended) | Backstops: key-completeness test (changing each key input must miss), cold full dogfood + e2e at milestone close, nightly CI cold. Amends the CP 7.15a "gate cache off" rule for L5 proofs only |
| 3 | Non-CBMC gates (L1-L4) reuse results only within one verification run | Within one run only (Recommended) | One fresh TARTARUS_CACHE_DIR shared by make dogfood and make test-e2e in the same verification; nothing from earlier runs counts for L1-L4 |
| 4 | Cross-slice overlap | Fix cleanup, then measure (Recommended) | 7.17a scopes cleanup to dead runs' containers (run-scoped label, owner pid dead); slices stay serial; overlap only in a later card if dogfood is still slow after the cache and dedupe |
| - | Pruned: where proofs live | follows from Q2+Q3 | Persistent proof store beside the gate cache (not in the per-verification TARTARUS_CACHE_DIR), size- and age-capped, reaped by the existing sweep and auto-tidy |
| - | Pruned: e2e test rewrite | follows from Q3 | The shared fresh cache makes TestReportSchemaE2E hit TestNegativeFixturesE2E's runs (~38% of e2e); only the 7 --no-cache tests get reviewed for whether --no-cache is still needed |
| 5 | How 7.17a proves R0 (zero loss) | 7.12a method + keys (Recommended) | Cold vs warm on every dogfood slice: identical verdicts and summaries; key test: each key input (source, header, flag, unwind, image, CBMC version) changed must miss; seeded mutants in a cached slice must miss and fail; then milestone-close and nightly cold runs |
| 6 | Dogfood red-phase rehearsals (t_cscan, t_json) | Keep only what differs (Recommended) | Keep the red-phase contract run and a green lock/contract run under the stub-derived lock; L1-L5 on identical sources run only in the slice loop; the card confirms the rehearsal gates read nothing the loop does not verify |
| 7 | Speed promise | Measure, report, no gate (Recommended) | Cold and warm (one slice changed) dogfood and e2e measured before and after, reported in STATE.md; accept on "no slower cold, faster warm"; speed never traded for a failing R0 check |

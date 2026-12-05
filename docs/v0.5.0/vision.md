# v0.5.0 vision (Andrew, recorded 2026-12-05)

This is a pointer document for planning v0.5.0, not a plan. The full post-v0.4.0 roadmap, including v0.6.0 (Go host rewritten as Tier 0 C89), is `docs/roadmap.md`. v0.4.0 lays the groundwork; see `docs/v0.4.0/plan.md` and `docs/v0.4.0/research/cxx-tier-and-c-users_decisions.md`. The measured facts about upstream xr0 and the clean-room decision are in `docs/v0.5.0/xr0-findings.md`.

1. **Ingest xr0 by clean-room reimplementation** (xr0 findings, 2026-12-05): reimplement xr0's design — abstracts, `setup`, `.clump`, propagation with upstream's 160 test cases as behavioural reference data only — into Tier 0 C89 slices behind a Tartarus-owned front end, and build the features upstream never finished. Upstream is near-abandonware and parses only a C89 subset (`docs/v0.5.0/xr0-findings.md`), so its parser is not extended. The v0.4.0 readiness check (M14) is the starting point.
2. **xr0-style verification for C++** (kept, not dropped; xr0 findings, 2026-12-05): C++ reaches the clean-room engine through `t_lower` lowering plus the new front end. The v0.4.0 C++ tiers (`cxx17/20/23_strict`, U3–U6) are the groundwork.
3. **xr0-style verification for every C user** (kept, not dropped; xr0 findings, 2026-12-05), not only Tier 0: C99/C11/C17/C23, GNU C (including "the silly extensions") and kernel C get it through `t_lower` and the Tartarus-owned front end, since xr0's parser is not extended.
4. **xr0 and CBMC.** Make CBMC lighter and less costly by projecting xr0-style abstracts to CBMC contracts: prove a callee once, then replace its calls with the contract (xr0 findings, 2026-12-05). Open questions to investigate in v0.5.0:
   - Should xr0's scope expand to cover the checks CBMC does today?
   - Should xr0 fill the gaps when a CBMC check fails for frontend reasons, times out, or can't model a construct? Known gaps: STL containers, C++ above C++11, GNU range designators (U6/U7 probes).
   - What is xr0's role in the verification workflow, beside or ahead of CBMC? Andrew flagged that his picture of it may be incomplete. Settle this with research before deciding.

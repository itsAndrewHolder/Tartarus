# v0.5.0 vision (Andrew, recorded 2026-12-05)

This is a pointer document for planning v0.5.0, not a plan. The full post-v0.4.0 roadmap, including v0.6.0 (Go host rewritten as Tier 0 C89), is `docs/roadmap.md`. v0.4.0 lays the groundwork; see `docs/v0.4.0/plan.md` and `docs/v0.4.0/research/cxx-tier-and-c-users_decisions.md`.

1. **Ingest xr0 and finish its features**, following xr0's own vision and roadmap (xr0.dev: vision-roadmap, learn, theses). The v0.4.0 readiness check (M14) is the starting point.
2. **Extend xr0 to C++.** The v0.4.0 C++ tiers (`cxx17/20/23_strict`, U3–U6) exist partly so that xr0 can serve C++ users in v0.5.0.
3. **xr0 for every C user**, not only Tier 0: C99/C11/C17/C23, GNU C (including "the silly extensions") and kernel C should benefit from the xr0 scope expansion.
4. **xr0 and CBMC.** Make CBMC lighter and less costly. Open questions to investigate in v0.5.0:
   - Should xr0's scope expand to cover the checks CBMC does today?
   - Should xr0 fill the gaps when a CBMC check fails for frontend reasons, times out, or can't model a construct? Known gaps: STL containers, C++ above C++11, GNU range designators (U6/U7 probes).
   - What is xr0's role in the verification workflow, beside or ahead of CBMC? Andrew flagged that his picture of it may be incomplete. Settle this with research before deciding.

# Decisions: C23 public headers and Tier 0 manifest defines (2026-12-05)

These came out of the audit of finished work against the C23 scope change (commit cd36cf9).

| U# | Decision | Rationale | Cards |
| :- | :- | :- | :- |
| U1 | A `c23_strict` slice's public contract header may use any C23 feature. Its contract header and tests compile with the slice's own `StdFlag`. The C++17 probe of `L0-polyglot-header` is skipped for `c23_strict`, with a reason; C++ consumption stays a Tier 0 promise (5.11 `.hpp` export). | Tartarus has to bring in C users who don't share the Tier 0 C89 view yet. Requiring a C89 or C++-safe header would push away the C23 users that "full QC minus the MISRA claim" is meant to keep. The path up to Tier 0 stays visible in the banner and `portable_ratio`. Andrew chose this over "C89 header, C23 body" and "C++-safe subset". | 4.2 steps 7-8 |
| U2 | A `portable` (Tier 0) slice may not list any manifest `defines`. Non-portable tiers keep CP 3.1's behaviour. | A manifest define is fixed, locked text. Tier 0 can't branch on it, because conditionals are banned (Q44), so its only use is as a hidden macro constant that `T-L1-OBJ-MACRO-ENUM` can't see. Every value it could carry has a typed form at the same speed (obj-constants Q1-Q5, and 5.12a's benchmark is at least 1.00x). This replaces the narrower list from CP 3.1 (Q39b). | 5.12a step 12 |

Follow-up (Andrew, 2026-12-05): also meet C++ users where they are. A survey of what blocks them, in the code today and in the plan, was started the same day.

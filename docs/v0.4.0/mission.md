# Mission Review: Is the Stored Mission Big Enough?

> **Status:** **adopted by Andrew in the grill-me (Q1 = A), 2026-12-03,** and amended by Q39: Tier 0 reaches MISRA C:2025 compliance with **zero deviations** (no permits). The decision log is `questions_decisions.md`.
>
> **Sources:** EverOS memories from 2026-12-01 to 2026-12-03 (mission pillars, the Zig Paradox, RSI, the Immediate Upgrade Axiom, the v0.4–v0.6 arc), plus this session's code audits.

## Verdict

The stored mission is **right about the destination and incomplete about the shape**. It says *what* Tartarus enforces (portable C89 + MISRA C:2025, design rules, zero-penalty forks). It never says what kind of tool Tartarus is to the person or agent holding C code that isn't Tartarus-grade. That missing half is the "agentic high-level C compiler", and it needs to be written down. Otherwise every plan, including Rev 3 to Rev 5, keeps drifting back to "a stricter verifier for code that's already nearly perfect".

## What EverOS stores today (paraphrased, with dates)

| # | Stored objective | Source |
| :- | :- | :- |
| M1 | Extremely portable, near-perfect C89 across all programming styles; only minor performance nibbles accepted | v0.3.0 audit (2026-12-02) |
| M2 | The default choice for C projects not hard-gated by another runtime (including WebAssembly) | same |
| M3 | Non-negotiable, zero-tribal-knowledge auditability for humans and naive agents | same |
| M4 | Enforce good program design, API design and project design | same |
| M5 | RSI: reach a clean v1 fast, then use Tartarus to build, harden and expand Tartarus itself (Horkos engine, SPARC musl port…) | 2026-12-01 L4/L5 decision |
| M6 | "Zig Paradox": serve *every* C developer (embedded, drivers, kernels, GNU C99/C11, ISO C99–C23, HPC/SIMD, WASM, ARM, Horkos) while Tier 0 C89 + MISRA C:2025 stays the default | 2026-12-03 handoff |
| M7 | Immediate, Unmistakable Upgrade Axiom: every fork is a measurable upgrade with zero penalty | 2026-12-02 |

## Cross-examination

| Question | Finding |
| :- | :- |
| Does the mission say what happens to code that **isn't** Tier 0? | **No.** M6 promises to "serve" GNU/C99/C23 developers, but the only path v0.3.0 offers non-C89 code is `foreign_quarantine`: thin shells capped at 150 LOC (`manifest.go:18`). the reference implementation alone is ~20.7K lines. "Serve every C developer" has no mechanism behind it. |
| Does it say which code is **authoritative**? | Only implicitly. Your phrase "our code ought to be the source of truth" isn't in memory. It matters for ports: who wins when the Tartarus port and upstream disagree? |
| Is **agent-native** a pillar? | No. M3 covers *readability* for agents, but not *operability*: structured fixes, fingerprints, MCP, budgets. An agentic compiler has to be driven by agents, not just understood by them. |
| Is **RSI** concrete? | Partly. M5 names the loop. It doesn't state the rule that makes it compound: *every ingestion must leave behind a verified building block that Tartarus itself consumes* (t_json → lint, t_sha256 → lock, Horkos → Layer 5). |
| Are the **domains** (OS, embedded, HPC) a promise or a direction? | A direction. M6 lists them, but no stored objective says how you'd *prove* Tartarus serves a domain. Rev 6 adds a reference build per domain as a release exit criterion. |
| Is anything **wrong**? | Three stored facts are inaccurate (see *Corrections*). The mission text itself has no errors, only gaps. |

## Mission statement (adopted, Q1)

> **Tartarus is an agentic C compiler.** Any C-family code goes in (C89 through C23, GNU C, embedded, kernel, HPC). It comes out built, verified to the strictest tier it can honestly reach, and told exactly what it would take to go further.
>
> **Pure Tartarus is the source of truth.** Tier 0 is portable ISO C89 that is **formally MISRA C:2025 compliant** and passes every gate on every lane. It is the code Tartarus is built from and the standard every other tier is measured against. Code below Tier 0 is never hidden or rejected. It is labelled loudly and given a mechanical path up.
>
> **Compliance never costs capability.** Where a MISRA rule forbids something real systems need (allocation, hosted I/O, MMIO, assembly, threads), Tier 0 meets the need with a compliant mechanism instead of a deviation: typed static containers with automatic paging, OS-call adapters, linker-placed registers, isolated assembly, a start-up thread pool. Tier 0 therefore carries **zero deviations**. Every compliance claim comes with its evidence: an enforcement plan, a re-categorization plan and a per-slice compliance summary.

### Pillars (revised)

1. **Pure Tartarus is the source of truth.** *(M1, sharpened.)* Tier 0 is the default and the reference, and its MISRA C:2025 claim is a formal one: every one of the 173 guidelines that apply to C90 is either met or disapplied by the written re-categorization plan (only Rule 19.2, replaced by a stricter Tartarus rule). No permits, no deviations. During a port, upstream is the *behavioural oracle* until the Tier 0 version reaches parity. From then on the Tier 0 version is canonical, and any remaining divergence is reported as an upstream bug.
2. **Any C in, honest tiers out.** *(M2 + M6, given a mechanism.)* Every C dialect and project shape has a supported way in: adopt as-is, verify to its tier, ratchet upward. Non-portability is loud, locked, and can't leak into Tier 0 (the 4-lock system).
3. **Agent-native by construction.** *(New.)* Every diagnostic has a stable ID, a fingerprint, a location, and a machine-applicable fix where one is mechanically safe. Tartarus speaks JSON, SARIF and MCP.
4. **Design is enforced, not suggested.** *(M4.)* Function hygiene, API conventions, module cohesion and workspace layering are all gates.
5. **Zero penalty, measured.** *(M7.)* Size, call-cliff and throughput gates prove every Tartarus version and every fork is an immediate, unmistakable upgrade.
6. **Recursive self-improvement.** *(M5, made compounding.)* Every ingestion leaves behind a verified building block that Tartarus itself uses. Tartarus is built with Tartarus.
7. **Safe and trustworthy to run.** *(New pillar; the policy already exists.)* Bounded sandboxes, zero orphaned containers, reproducible pinned images, and attestable results.
8. **Zero tribal knowledge.** *(M3.)* A naive human or agent can learn every rule from `explain` / `guide` / `hint` alone.

### Release arc this implies

| Release | Name | Promise |
| :- | :- | :- |
| **v0.4.0** | **Foundry** | Every building block, gate, tier and agent interface that the toughest C domains need. Proven by one reference build per domain (hosted CLI, embedded, OS kernel, Windows; *Rev 8.3 Q2, Andrew 2026-12-12:* the HPC, GPU and WASM domains moved to the first breadth release after v0.6.0, where their lanes land once as table rows written in C, and no frozen API shuts them out because the v0.5.1 freeze is additive) and by a **read-only Horkos readiness check**: adopt the reference implementation as-is, baseline it, and show zero missing building blocks. |
| **v0.5.0** | **Rubicon** | Ingest Horkos → `tartarus-horkos`: a Tier 0 port, faster and leak-free, which becomes Layer 5's second engine (memory and lifetime proofs next to CBMC). *(revised 2026-12-05, see internal findings (2026-12-05): Tartarus's own implementation — not an extension of the reference parser — in Tier 0 C89 slices behind a Tartarus-owned front end; no `tartarus-zeus` built from reference sources.)* |
| **v0.6.0** | **Ascension** | Use the v0.4 blocks plus the Horkos engine to build and verify a microkernel proof of concept, and add GenMC weak-memory proofs. *(revised 2026-12-05, see internal findings (2026-12-05): GenMC stays dropped per Q26 — weak memory is DRF-SC + `t_threads` confinement + CBMC `goto-instrument --mm` / litmus lanes, herd7 only by explicit oracle decision; the Go host retires into Tier 0 here and no longer waits on the front end.)* *(revised 2026-12-16, Andrew, `docs/research/go-until-ambrosia_decisions.md`: v0.6.0 is now **Tempering**, the msvcrt.dll stress test's lessons plus the owned front end replacing libclang; the microkernel PoC and weak memory move to v0.6.x; the Go host is never ported to C89 and retires only when Tartarus is rewritten in Ambrosia, the handoff now called **Ascension**.)* |

*Later additions (2026-12-05 to 2026-12-10):* the arc above names the X.Y.0 releases only. Each is followed by an X.Y.1 that hardens and measures it, so the order after v0.4.0 is v0.4.1, v0.5.0, v0.5.1, v0.6.0, v0.6.1, v0.7.0; the Go host retires into Tier 0 in v0.6.0 [superseded 2026-12-16: Go stays until the Ambrosia handoff]. The current order of work and each release's outline are in `docs/roadmap.md` ("After v0.4.0 ships").

*Change from the stored arc:* the OS building blocks (HAL quarantine, MMIO, freestanding sync, bare-metal 64-bit lanes) moved from v0.6.0 into v0.4.0 in Rev 3, and your goal confirms that. v0.6.0 therefore becomes *proof by building*, not *building blocks*.

## Corrections to stored facts

| Stored | Measured 2026-12-03 | Evidence |
| :- | :- | :- |
| The reference implementation is ~10–12 KLOC | **~20.7K lines** of `.c`/`.h`, plus 1.4K lines of `lex.l`/`gram.y` (22.2K including `libx` models) | `wc -l` on the pinned reference checkout at the pinned commit |
| "all 9 core/* slices" | **7** exist (`t_cscan t_diff t_json t_lock t_pcheck t_rtmath t_sha256`); `t_arena` and `t_pool` are planned | `ls core/` |
| MISRA C:2025 Rule 8.19 is Required | **Wrong: 8.19 is Advisory.** 8.18 and 19.3 are Required. **11.11 is Required** (the LDRA blog that Rev 6 relied on says Advisory, and is wrong). | Licensed copy, summary and attributes appendices |
| 11.4 upgraded to Required | **Right.** It widened to every arithmetic type and absorbed 11.7. | Licensed copy, change log |
| Renumbering `21.1→20.15`, `21.2→5.10`, `1.2→Dir 1.2`; 11.7 retired | **Right, and incomplete:** 17.6 was also merged into 17.5. That makes 5 withdrawn guidelines. | Licensed copy, withdrawn-guidelines table |
| MISRA C:2025 applies to every tier | **Wrong for C23.** The standard covers C90, C99 and C11 (C18 counts as C11) only. `c23_strict` can't claim MISRA. | Licensed copy, scope section |
| (Rev 6 evidence) 225 active guidelines | **223**: 22 directives and 201 rules. 173 apply to C90. | Licensed copy, attributes appendix |

**Consequence:** none of these change the direction. They change plan details: MISRA facts now come from the licensed copy (plan 2.5, pinned by a test). Reference-verifier readiness is sized for 22K lines. The self-audit names 7 cores, not 9. And Tier 0's MISRA claim is now formal, with the compliance framework (2.8), the compliant-mechanism catalogue (Q39: zero deviations) and the re-categorization plan (Q5).

## What MISRA C:2025 actually asks of a "compliant" Tier 0 (paraphrase)

- **Categories:** Mandatory guidelines can never be deviated. Required guidelines can be, but only through a formal deviation. Advisory guidelines should be followed as far as practical, and non-compliance must still be recorded. A guideline that doesn't apply to the chosen C edition counts as Disapplied.
- **Re-categorization:** a project may make its rules stricter (Required → Mandatory; Advisory → Mandatory or Required) or disapply Advisory ones. Tier 0's plan for this is Q5.
- **Exceptions aren't deviations:** code that meets a guideline through one of its stated exceptions needs no record.
- **Undecidable rules** (36 of the 154 C90 rules) need a documented process for judging analysis results. Tartarus's sanitizer and CBMC layers are that process, once 2.6 records which evidence covers which rule.
- **Legacy and third-party code:** for proven existing code, compliance is a judgement call against the risk of introducing defects, and other organizations' code has three sanctioned handling routes. This is the MISRA-native justification for adopted mode.
- **Agent-written code** gets no relaxation. The standard explicitly excludes statistical-model output from "automatically generated code".

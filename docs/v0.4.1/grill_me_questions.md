# The question-and-answer session after v0.4.0 (the v0.4.1 grill-me): question list

> **Status:** Parts A, B and C were asked and answered on 2026-12-10; every question has a row in the decision log. Seven questions (B9 to B15) and the C2000 questions (B2a, B2b) were added during the session. Still to come at the M14 close: the follow-up pass and the plan pack (§6 steps 1 and 3). **Part E (the standard library's scope) was added on 2026-12-12 from Andrew's question during CP 7.16; it is asked at the follow-up pass; E12 and E13 were added on 2026-12-23, and E13 was answered the same day**. **Part F (SEI CERT C coverage) was added on 2026-12-20 from Andrew's request during CP 9.6**, and **Part G (NASA/JPL C distinct rules) was added on 2026-12-20 from Andrew's request during CP 9.8; both are asked at the follow-up pass too**, by a high-effort frontier model. Andrew called the session on 2026-12-10: it is held now, in a clean session, while v0.4.0 is still being built (M7; CP 7.13a is next). Compiled 2026-12-10 from every input listed in §3.
>
> **Options below are as asked on 2026-12-10.** The decision log is authoritative, including its "Later rulings" of the same day, which changed A3 (milestone order), B2b and B9 (our own simulator, a SHARC gen-1 lane) and B12 (CHERIoT first).
>
> **This is the one list the session uses.** The release drafts hold the candidate items; this file holds the decisions only Andrew can make. Where a draft and this file differ, this file is newer.
>
> **Answers are logged in** `grill_me_questions_decisions.md` (next to this file, created when the session starts), one row per answer, as each is given.

## 1. What the session decides

1. **The scope and shape of v0.4.1** (Part A): what is in, what moves to v0.5.0, how it is cut into milestones.
2. **Promises and rules that v0.4.1 work depends on** (Part B): byte widths, lanes, memory policy and a few small rulings left open by v0.4.0 checkpoints.
3. **Questions about later releases that cannot wait** (Part C): each one changes what v0.4.1 builds or measures.

It does not decide the questions that belong to one later release alone. Those are listed in Part D so none is lost, and each is asked at that release's own grill-me (`docs/roadmap.md`, "After v0.4.0 ships", step 5).

## 2. When and how it is held

**When.** Now (Andrew, 2026-12-10), ahead of the original timing, which was after the v0.4.0 tag (Andrew, 2026-12-08). Two things do not move: v0.4.0 stays the course, so no answer changes a v0.4.0 card (the one exception is a missing foundation, asked separately, as CP 7.13a was), and no v0.4.1 work starts before v0.4.0 is tagged. About 170 v0.4.0 checkpoints are still to come and will produce findings, so the M14 close runs a **follow-up pass**: step 1 below is repeated, only the new questions are asked, and the plan pack (§6) is written after that.

**How.** The `grill-me` skill: one question per turn, two or three real options with the recommended one first, a "Question / comment" option on every question, one push-back on a real conflict, and a log row after every answer so the session can stop and resume from disk. A session this size will take more than one sitting; the decision log is the resume point.

**Steps.**

1. **Refresh this list** (agent work, before the first question, and again at the follow-up pass):
   - Read every "Found during CP …" section added to `docs/v0.4.0/STATE.md` since 2026-12-10 and every ruling of Andrew's since then; add new questions here and new items to `draft.md`.
   - Check each item in `draft.md` against the tree and strike what is already done. v0.4.0 has moved items in before (CP 6.12a, CP 7.12a, CP 7.13a).
   - Re-read the lessons distilled at each milestone close (question C8) for anything that changes a recommendation.
   - Answer from the code, the measurements and the stored decisions every question that is a matter of fact. Only decisions go to Andrew.
2. **Ask Part A, then B, then C**, in the order given (the follow-up pass asks Parts E, F and G and the questions the refresh adds). Later questions are dropped or reworded as earlier answers settle them.
3. **Write back.** After the session: §6 steps 2, 4 and 5 (roadmap and drafts patched, memory note, summary). After the follow-up pass at the M14 close: all of §6.

**Rules that hold during the session.** Nothing in §4 is re-asked unless Andrew reopens it. No v0.4.1 work starts before v0.4.0 is tagged and the plan pack is signed off. Git writes need Andrew's go-ahead, as always.

## 3. Inputs

| Input | What it holds |
| :- | :- |
| `docs/roadmap.md` | The direction: axioms, the order of work, each release in outline, the lane plan, research inputs |
| `docs/v0.4.1/draft.md` | The draft plan: every item in one milestone, with when it is done. Reasons and acceptance checks are in `docs/v0.4.1/details.md` |
| `docs/v0.4.1/refinement-2026-12-09.md` | A coverage check of the draft, a first grouping into cards, eight questions (dated snapshot) |
| `docs/v0.5.0/draft.md`, `tier0-upgrade-path.md`, `vision.md` | Zeus plan of attack (stages Z1 to Z6), the upgrade path, their open questions |
| `docs/v0.5.0/refinement-2026-12-09.md` | Dependency check of v0.5.0 to v0.7.0, sequencing proposals, eight decisions (dated snapshot) |
| `docs/v0.5.1/draft.md`, `docs/v0.6.0/draft.md`, `docs/v0.6.1/draft.md`, `docs/v0.7.0/draft.md` | The later releases in outline, each with open questions |
| `docs/v0.4.0/STATE.md`, "Notes for later" | Every finding and ruling made while building v0.4.0 |
| `docs/research/` | Memos: the bare 16-bit lane, ladder descent and mechanical precision, data formats |
| Private research notes (outside the repo) | Agent handholding, architecture lanes, verification cost, the owned libc on unreliable hardware, Ambrosia and OlympOS. The agent reads them during preparation and brings what a question needs |

## 4. Already decided: not re-asked

Recorded with their dates in `docs/roadmap.md` and `docs/v0.4.0/STATE.md`.

- v0.4.1 is a cleanup release between v0.4.0 and v0.5.0 (2026-12-05). Every X.Y.0 is followed by an X.Y.1 (2026-12-08).
- Stay the course on v0.4.0; a missing foundation is fixed at once (2026-12-08, 2026-12-10).
- "No new gates" was never a rule: each gate is weighed on its cost and on the size of the release (2026-12-08).
- Zeus is a core Tartarus feature and verifies all C that comes through the front door; only the order of delivery is open (2026-12-08).
- v0.5.1 prepares the Go retirement and carries a speed mandate; v0.6.0 deletes the Go host (2026-12-04 to 2026-12-06).
- Tier -1 (assembly), the owned libc and the owned compiler wait for a C mastery gate (2026-12-08, 2026-12-10). That the gate exists is decided; its criteria are proposed and are question C7. Lane targets and reach targets are separate domains. Proprietary toolchains are a liability, replaced after that gate.
- Tier 0 promises `CHAR_BIT >= 8`; supported byte widths are 8, 16 and 32; 24 and 9 are out (2026-12-10).
- Lanes: stock QEMU is a preference, not a rule; AVR constants stay in RAM; MSP430 is dropped; lanes with true 16-bit pointers are valued (2026-12-10).
- One slice, one prefix: the lint rule stays strict and slices are split instead (2026-12-10).
- L5 gate scope per checkpoint, and `check --no-formal` for edit loops only (2026-12-10).
- The limb-multiply identity is proved once in v0.4.1, ahead of Zeus stage Z6 (2026-12-09; STATE "Andrew's rulings on the CP 6.12 report").
- The mission's handholding goal: a mediocre agent writes C rapidly, and frontier-agent friction is the leading signal (2026-12-09).
- Ambrosia and OlympOS are a confirmed direction after C and assembly mastery (2026-12-10).

## 5. Questions

Each question names its source. "Recommended" is the agent's recommendation today and may change at the refresh.

### Part A: the scope and shape of v0.4.1

**A1. How large is v0.4.1?** The draft's triage covers about 40 items; its CP 6.5–7.13 section adds 31 more that are not triaged yet.
- (Recommended) The "Must" and "Should" rows of the triage, plus the agent tools of A7. Everything else moves to v0.5.0 by name. This keeps v0.4.1 a cleanup release and still gives v0.5.0 the baselines it needs.
- "Must" only: fastest to v0.5.0, but the runtime split, the proof budgets and the agent tools wait.
- Everything: the thorough option, and v0.4.1 becomes a full-size release.
- Source: `details.md`, "Triage".

**A2. Which items are promoted to "Must" because v0.5.0 cannot be judged without them?**
- (Recommended) Promote three: the frozen L5 baseline (after per-harness unwind), three-valued verdicts with `settled_by` and the declared-gap ledger, and the per-harness L5 cache grain. *Refresh 2026-12-10:* the cache grain is already a v0.4.1 item by ruling (STATE "Andrew's ruling on L5 speed": a cache hit must replay the API-boundary assert records), so only the first two are a choice. None of the three exists in the tree today (no `settled_by`, no ledger, no `docs/bench/l5-baseline.json`, one manifest-wide `cbmc_unwind`). Four v0.5.0 exit criteria cannot be judged without the baseline, and four places in the later drafts read the verdicts and the ledger as if they exist.
- Promote none and let v0.5.0 open with them.
- Source: `docs/v0.5.0/refinement-2026-12-09.md` §4.

**A3. How is v0.4.1 cut into milestones?**
- (Recommended) Five, on branches `0.4.1-m0` to `0.4.1-m4`: gate truth; runtime split and export truth; measurement and baselines; agent tools; polish and release. The first three follow the refinement's grouping.
- Three larger milestones: fewer closes, larger pushes.
- Source: `refinement-2026-12-09.md` §2 (it numbers four groups "M8.0–M8.3"; the agent-tools milestone is added here).

**A4. Which model is the "mediocre agent", and is it frozen?**
- (Recommended) One DeepSeek Flash-class model and version, frozen from v0.4.1 through v0.6.1 (the release where the scoreboard starts to block), re-baselined only with a recorded reason. Numbers across releases then compare.
- Re-pin at every release: always current, but the handholding row stops being comparable.
- Source: `draft.md` open question 1; `refinement-2026-12-09.md` Q3.

**A5. Which agent benchmark is the handholding row, and when does it block a release?** Three texts disagree: the draft (only "handholding no worse than v0.4.1" blocks, from v0.5.0), the roadmap's handholding audit (the write-loop benchmark blocks from v0.5.0), the refinement (report until v0.6.0).
- (Recommended) v0.4.1 reports both TartarusBench v1 (detection, 12 tasks) and the write-loop benchmark (about 8 slice-authoring tasks). The write-loop number is the handholding row. It blocks from v0.5.0 only on "no worse than v0.4.1"; every other row reports until v0.6.1.
- Nothing blocks before v0.6.0, the handholding row included (the refinement's recommendation).
- Source: `details.md` "Scope reconciliation"; roadmap "Candidates from the agent-handholding audit"; `docs/v0.5.0/refinement-2026-12-09.md` §5 item 5.

**A6. Does any v0.4.1 measurement fail a build?** The size-attribution item says unused linked bytes above 0 are "a failing row"; the scoreboard rule says rows only report before v0.6.1.
- (Recommended) Report only in v0.4.1; the row becomes blocking with the automated scoreboard.
- Failing from v0.4.1: stricter, and one more gate written in Go.
- Source: `draft.md`, CP 6.2 proposals; `refinement-2026-12-09.md` Q2.

**A7. Do the agent tools land in v0.4.1?** `tartarus new` (a correct first lock with zero amendments), an L1 preview before the lock, `tartarus relock`, `tartarus mutate`, first-hour errors that state the next action, and the `gen container` name check.
- *Refresh 2026-12-10:* none of `new`, `relock` or `mutate` exists in `cmd/tartarus/main.go` today; `init` and `amend` are the nearest. A `--type-header` option for `gen pool` (CP 7.5) joins this group in the draft.
- *Refresh 2026-12-12:* `amend` guards join the group (`details.md`, "Proposals from the CP 7.13c–7.16 findings"): CP 7.16 spent two extra `core/t_os` amendments because the review attestation was recorded after the amend and L1 had not run on the amended files.
- (Recommended) Yes, as their own milestone. They are the friction the frontier agent hit most often while building M6 and M7, and v0.5.0 and v0.6.0 write far more slices than v0.4.0 did.
- Only `tartarus new` and `relock` now; the rest in v0.5.0.
- Source: roadmap "Candidates from the agent-handholding audit"; `draft.md`, CP 6.5–7.13 proposals.

**A8. Are the proposed axiom texts locked?** The goal behind 8(g) is decided (§4); its wording as an axiom is not. Three texts are still marked "proposed" in the roadmap: axiom 3's "the ladder is also the layering, and the ratchet descends it", 8(f) "mechanical precision over inference", and 8(g) "the ultimate test is a mediocre agent writing C rapidly".
- (Recommended) Lock 8(g) now (it restates a goal Andrew set on 2026-12-09). Lock the ladder text and 8(f) as direction, with their gates still held until after the Go retirement.
- Keep all three as proposals until v0.5.0's grill-me.
- Source: `docs/roadmap.md`, axioms 3, 8(f) and 8(g).

**A9. How is the shared runtime split?**
- (Recommended) Three slices (`t_rtmath`, `t_wire`, `t_bits`), one function per translation unit, 18 units in all. Slices give each feature its own lock and budget; units give object-granular linking where DOS16 and LEON3 have no section garbage collection. `t_rtmath` has spent 7 of 7 amendments, so its next change needs this or a new budget. *Refresh 2026-12-10:* confirmed (`core/t_rtmath/tartarus.json` `max_amendments: 7`, seven entries in its state file); `t_wire` and `t_bits` do not exist yet; the unit count is re-counted when the card is written.
- One slice with 18 units: one lock, one budget.
- Source: roadmap, CP 6.2 open question 1.

**A10. Amendment budgets: a formula or hand raises? And where is the count kept?**
- (Recommended) The formula (`3 + 1` per source file beyond the first, cap 8), with the count stored in the lock so a fresh clone cannot reset it. *Refresh 2026-12-10:* confirmed: the count lives in `.tartarus-state.json`, which `.gitignore` excludes; the lock has no amendment field.
- Hand raises with a recorded reason.
- Source: roadmap, CP 6.2 open question 2; STATE "Found during CP 6.11".

**A11. What happens to the multiply and divide proofs after the lemma?** The limb-multiply lemma is decided (§4). What is left: 32×32 products against a different algorithm, and wide divisors.
- (Recommended) A pair-against-native equivalence harness (one harness, two backends), with any full-width residue written into the declared-gap ledger. No nightly-only proof budget is invented.
- A nightly-only CBMC budget.
- Also asks: is full-width equivalence between twins a goal at all, or is bounded equivalence plus differential execution the standard? Recommended: a goal only where the lemma route reaches it.
- Source: `refinement-2026-12-09.md` Q4; roadmap "Reference and target twins", limits.

**A12. Proof budgets: what are the floor and the factor?** A harness over `max(floor, k × recorded)` fails by name instead of eating the global timeout.
- (Recommended) Floor 10 s, k = 2, as proposed; re-tune once from the frozen baseline.
- Source: `draft.md`, verification-cost proposals.

**A13. Does a vacuity gate for every assertion land in v0.4.1?** Today an assertion CBMC never reaches counts as proved. *Refresh 2026-12-10:* the mechanism exists for hot-assert proofs only (`internal/gates/hotproof.go`, a `--cover assertion` run; unreached sites become not-checked); `internal/gates/layer5.go` has none.
- (Recommended) Yes. It is a new gate, but it is gate truth: without it "proved" can mean "not looked at".
- Hold it for Zeus, where three-valued verdicts make it natural.
- Source: STATE "Found during CP 6.8" and "CP 7.12a".

**A14. Are Tier 0 function size caps tightened?** Proposed: 60 logical lines, complexity 10, nesting 3. *Refresh 2026-12-10:* today 120 lines (`T-L1-FUNC-LEN`), complexity 20 (`T-L1-COMPLEXITY`) and no nesting cap; quarantined code already has tighter caps (40 lines and complexity 8 by default).
- (Recommended) Measure every core against the proposed caps in v0.4.1 and decide in v0.5.0 with the numbers in hand.
- Tighten now, with each excess a named debt row.
- Source: `draft.md`, verification-cost proposals.

**A15. Is the Zeus behavioural spec written during v0.4.1?**
- (Recommended) Yes, kept private and off the critical path, so v0.5.0 opens with implementation. It is written in its own session under the role-separation process.
- No: v0.5.0 opens with spec work.
- Source: `draft.md`; `docs/v0.5.0/draft.md` open question 3.

**A16. Where do abstracts live in Tier 0 source?** Tier 0 allows no syntax beyond C89 and no preprocessor beyond `#include` and the guard.
- (Recommended) Structured comments on the prototype in the slice header, under the contract lock, with a v0.4.1 dry run (one hand-written abstract on one core passes every gate and the export).
- A sidecar file per slice.
- Source: `docs/v0.5.0/draft.md`, "Where abstracts live".

**A17. Gate-health cadence.** *Refresh 2026-12-10:* the milestone-close half is decided (§4, "L5 gate scope per checkpoint": full dogfood and full e2e at every close). Open: a nightly run with pass and flake history, and the release checklist.
- (Recommended) The full suite at every milestone close and nightly, with pass and flake history kept; a short manual release checklist of about 20 items from v0.4.1.
- Milestone closes only, no nightly history: a stale fixture can sit for a whole milestone. (Corrected during the session: "less CI" was not a real saving. The repository is public, so Actions minutes are unmetered, and the nightly already runs on a schedule.)
- Source: `draft.md` open question 3; roadmap SQLite triage.

**A19. Which of three uncaught bug classes get a catcher in v0.4.1?** (Added and answered 2026-12-19: the recommended option.) A review of `docs/bug-classes.json` found no catcher for: input chosen to make work explode (for example colliding keys in `t_map`, whose hash is fixed and public); state left half-updated when a call fails; and calls made in the wrong order (use before init, close twice). The ruling "every bug class caught before the pilot" covers them once they are registered.
- (Recommended) Register all three. The first gets a work count per input size on the slices that take outside data; the other two get contract checks on slices that hold state. Rough cost: 1 to 2 checkpoints each.
- Register them and rule the last two over to v0.5.0's contracts, as a recorded exception.

**A20. Is v0.4.1 one release or two, and is the milestone order right?** (Added 2026-12-19, for the follow-up pass.) The draft now has fifteen milestones, m0 to m14, because every bug class must be caught before the Windows runtime pilot.
- (Recommended) Two tags, same scope and same order: v0.4.1 ends after m8 (proven guards, baselines, tools, library) and v0.4.2 takes the new machines, the front end, Kampe and the interpreter. The pilot still waits for both. Users get the proven guards sooner. Cost: one more release close, and "every bug class caught in v0.4.1" becomes "before the pilot", so the register's gate release needs Andrew's ruling.
- One release, as drafted. Simpler numbers; nothing ships until Kampe is done.
- Cut scope. This reopens the ruling that every bug class is caught first.
- Source: `draft.md`, "The milestones at a glance".

**A21. Which domain gaps get a release?** (Added 2026-12-19, for the follow-up pass.) The draft places binary hardening and format strings in m7, and device register order and barriers in m9. Worst-case timing, safety certification evidence, deeper HPC and OS work, and garbage collectors have no release.
- (Recommended) Keep those two and leave the rest without a release until a kit or OlympOS needs them.
- Give each of the rest a release now.
- Source: `details.md`, "Domain-coverage gaps".

### Part B: promises and rules

**B1. Are the Tier 0 integer types exact-width or minimum-width?** The lane headers assert `sizeof(t_u16) == 2` and `sizeof(t_u32) == 4`, which hold only for 8-bit bytes. On a 16-bit-byte target no 8-bit object exists; on a 32-bit-byte target no 16-bit object exists either.
- (Recommended) Minimum-width in storage, exact in value: `t_u8` is "at least 8 bits, values masked to 8", and so on, which is what the byte-masking rule already assumes. The asserts become "at least". This is the only form that can work on all three supported widths.
- Exact-width: simpler to reason about, and Tier 0 then cannot exist on 16- or 32-bit-byte targets, which contradicts the 2026-12-10 ruling.
- This must be decided before the byte-width audit, or the audit checks against the wrong target.
- Source: STATE "Found during CP 7.11" (byte-width targets).

**B2. Which enforcement of the byte promise comes first?**
- (Recommended) A byte-width lint rule plus a CBMC configuration with a 16-bit `char`: both run in the existing image and add no proprietary dependency. The audit of every core slice follows in the same release.
- An opt-in compile-only lane on the vendor's compiler, fetched by the user.
- An owned simulator: the most thorough, and release-sized.
- Source: `draft.md`, MCU side-quest proposals.

**B3. Does `L3-avr` move from wave 2 (v0.6.x) to wave 1 (v0.4.1)?** It is the cheapest lane with 16-bit `int` and true 16-bit pointers, and the owned libc treats it as a design input.
- (Recommended) No, keep it in wave 2. Before v0.6.0 a lane is written in Go and written again in the port; the lane-tier rule (B5) lands now so it can arrive cheaply later. Revisit if B4 shows a lane costs under one checkpoint.
- Yes: earlier coverage of 16-bit pointers, paid twice.
- With it, two follow-ups: the `I16P16` data-model row lands with the first lane that needs it, and `core/t_f64` needs a binary32 arm before a lane whose `double` is 32 bits. *Refresh 2026-12-10:* the third (a slice that does not fit the part is skipped with a recorded reason) is already decided, roadmap "Rulings on MCU lanes" (b).
- Source: roadmap "Architecture lane plan", rulings on MCU lanes; `draft.md`, MCU proposals.

**B4. Does `L2-x86-bare32` land in v0.4.1?** The spike at the M6 close worked: a Multiboot ELF boots under stock QEMU and exits in 80 ms, against 2.2 to 2.5 s for a FreeDOS run. The Watcom ELF needs its load address fixed.
- (Recommended) Yes, at full tier, if the card is costed at about one checkpoint. It is the fallback rung the bare 16-bit lane needs, and it is far faster than the DOS lane. This accepts writing one lane in Go and again in the v0.6.0 port, the cost B3 declines for AVR; the difference is that bare32 is a goal in its own right and its spike is already done.
- Wait for the table-driven runner in v0.6.0.
- Source: roadmap "Architecture lane plan", wave 1; `docs/research/bare-16bit-lane.md` §6.

**B5. Lane tiers.**
- (Recommended) Every lane gets `tier: inner|full` in v0.4.1; `check --fast` and later profiles use inner lanes only; a new lane always lands full. Then adding lanes can never slow the edit loop.
- Add the field in v0.5.1 with the profiles: one release later, and any lane added before then has no tier.
- Source: roadmap "Architecture lane plan", item 1.

**B6. Are a lane's crt0, trap table and linker script port-kit files or Tier -1 slices?** Waves 1 and 2 of the lane plan assume port-kit. If they are Tier -1, every bare lane waits for the C mastery gate.
- (Recommended) Port-kit: they are lane plumbing, as `arch/leon3/crt0.S` is today, and correctness never rests on them alone.
- Tier -1: the strict reading, and no new bare lane before the mastery gate.
- Source: roadmap "Architecture lane plan", opening paragraph.

**B7. Is there a heap `memory` value for Tiers 1–3?** The heap ban is a Tier 0 decision, but `memory` accepts only `no_alloc`, `static` or `paged` in every tier today.
- (Recommended) Add `heap` for Tiers 1–3 and adopted code only, so "meet users where they are" holds for code that allocates; Tier 0 is unchanged.
- Keep the three values everywhere.
- Source: STATE "CP 7.1 follow-ups" (a).

**B8. Small rulings left by v0.4.0 checkpoints.** One answer each; recommended in brackets.
- TySan's false alias report on a global struct holding an array (CP 7.12). [Report it to the tool's maintainers; until fixed, document it and skip TySan for such objects by a recorded rule.]
- Does `size_budget` cover the 32-bit DOS binary (CP 6.12a)? [Yes, as its own row, once the lane-tier rule lands.]
- A LEON3 crt0 "enable traps" entry callable from C, for strict trap ordering (CP 6.10c). [No: only a hardware fault reaches the gap, and it still halts; it would grow the port kit.]
- An opt-in manifest expectation for `asm_ops` (CP 6.5). [v0.5.0, where the cost ladder consumes op counts.]
- ~~A manifest `api_prefixes` list (CP 6.12).~~ Not asked (refresh 2026-12-10): dropped, settled by the one-slice-one-prefix ruling in §4.
- A held-pin fast path for `t_map` when nothing can spill (CP 7.8). [Decide in CP 7.18, which amends `t_map` anyway; otherwise v0.5.0.]

**Added during the session (2026-12-10), at Andrew's request.** Asked after B6 and before B7. The research behind them is private (`~/Work/.research/arch-lanes/`, files 08 to 10).

**B2a, B2b. The C2000 as a gate.** Asked and answered during the session; see the decision log.

**B9. Which 32-bit-byte target is the verification gate in v0.4.1?** Andrew wants 32-bit-byte coverage in v0.4.1. A 32-bit byte adds classes a 16-bit byte does not: `sizeof(long) == 1`, and `unsigned char` no longer promotes to `int`.
- (Recommended) TI TMS320C3x/C4x: the only candidate with nothing proprietary (an old GCC back end, a live binutils target, an open emulator core to check against), so the lane can sit in the image and run in CI. It joins the C28x in the QEMU fork (both are word-addressed). Opened by a spike: which old GCC still builds and produces correct code. The part is obsolete, so this is a gate target, not a reach target.
- ADI SHARC, opt-in and compile-only: the 32-bit-byte family that is still sold; its compiler is proprietary, node-locked and its terms and host support are not established.
- Both: C3x as the CI gate, SHARC as an opt-in compile lane later.

**B10. Does Tier 0 promise independence from the execution character set?** Every lane is ASCII; code that assumes contiguous letters or character numbers is wrong on EBCDIC systems.
- (Recommended) Yes, as a promise with a cheap gate: one more build of an existing GCC lane with an EBCDIC execution character set, running the unit tests; the audit of the text cores follows.
- No: Tier 0 promises ASCII, written down as an axiom, and a lint rule only flags nothing.

**B11. Does a compiler of a different lineage join the lanes?** Every lane compiles with GCC, Clang or Open Watcom.
- (Recommended) A one-checkpoint spike in v0.4.1 on a small independent C compiler on x86_64; it becomes a full-tier lane only if the spike shows it compiles the cores and finds something.
- Wait for the owned compiler.

**B12. When is capability hardware (CHERI) a lane?** Hardware-checked bounds and pointer validity: an independent oracle for what L4 and L5 claim. The roadmap names it once, with no release.
- (Recommended) A named item after v0.6.0, with the Cortex-M33 lane (wave 2) as the first step; it is release-sized and a second carried fork.
- v0.4.1.
- Not planned.

**B13. Are C89's translation limits and identifier limits measured?** 31 significant characters internal, 6 case-insensitive external, 509 characters per string literal, 15 nesting levels.
- (Recommended) Lint rules in v0.4.1: the internal limits fail, the 6-character external limit is a reported row with a rename-table answer left to the owned compiler and linker work.
- Report only, everything.
- Not measured.

**B14. Is the floating-point environment varied?** All lanes run with subnormals on and round-to-nearest.
- *Refresh 2026-12-12:* CP 7.16 added `t_os_fp_round_set`, `t_os_fp_flags_get`/`_clear` and `t_os_fp_ftz_set` (x86 only; SPARC reports unsupported), so the "port-kit entry" this question assumed now exists as a `t_os` call; the question is only whether the `t_f64` and `t_rtmath` tests run again under it.
- (Recommended) In v0.4.1, the tests of `t_f64` and `t_rtmath` are run once more with flush-to-zero set through a port-kit entry on x86; AVR and the 32-bit-byte lane bring soft float and a non-IEEE format.
- Leave it to the new lanes.

**B15. Where does secret-dependent timing get checked?** No gate checks that code marked constant-time has no secret-dependent branch or index.
- (Recommended) A Zeus property, named in the v0.5.0 draft as part of the feature expansion; nothing in v0.4.1.
- A v0.4.1 gate.
- Not planned.

### Part C: later releases, where v0.4.1 depends on the answer

**C1. What is this session's reach over later releases?**
- (Recommended) It locks v0.4.1 and Part C only. v0.5.0 and each release after it get their own grill-me from their own draft (Part D), because their drafts will change with what v0.4.1 measures.
- Lock v0.5.0's outline too, in this session.
- Source: `docs/roadmap.md`, "After v0.4.0 ships", steps 2 and 5.

**C2. Zeus loops (stage Z3): an exit criterion of v0.5.0, or allowed to spill?** Two recommendations disagree.
- (Recommended) Z3a (nullness and extents) is a v0.5.0 exit; Z3b (allocation state and initialisation) may land in v0.5.1. v0.6.0's self-verification of a loop-heavy host needs both before it starts.
- All of Z3 is a v0.5.0 exit: the thorough option, and v0.5.0 grows by a research-sized stage.
- Why now: it sets how much of the private behavioural spec (A15) is written in v0.4.1.
- Source: `docs/v0.5.0/draft.md` open question 2; `docs/v0.5.0/refinement-2026-12-09.md` §5 item 1.

**C3. Where does the cut for `t_lower` fall?** Scope is fixed (Zeus serves all C); the order is open.
- (Recommended) v0.5.0 covers Tier 0 and adopted C89. C99–C23, GNU and kernel C, then C++, follow as named v0.5.x releases with their own fixture sets. The Go-retirement prep keeps the name v0.5.1 (§4); these would be v0.5.2 and v0.5.3.
- Everything in v0.5.0.
- Source: `docs/v0.5.0/draft.md` milestone 5; `docs/v0.5.0/refinement-2026-12-09.md` §5 item 2.

**C4. What is CBMC's role once Zeus exists?**
- (Recommended) CBMC stays on the gate for v0.5.0 as the last rung of the cost ladder. A CBMC counterexample with a property trace always blocks; a Zeus `proved` never overrides it; a bounded CBMC pass against a Zeus `proved` is a report row. Moving CBMC off the gate to an offline auditor is decided at v0.5.1 from measured numbers.
- Move CBMC off the gate as soon as Zeus covers a property class.
- Why now: it decides whether v0.4.1's `settled_by` field and baseline need a per-engine column.
- Source: `docs/v0.5.0/draft.md`, additional exit criteria; `docs/v0.5.0/refinement-2026-12-09.md` §5 item 3; private verification-cost research.

**C5. What is the L5 speed target, and against which baseline?** v0.5.1's draft proposes 40% below `docs/bench/l5-baseline.json`. Since then CP 7.12a took the concurrency half of that plan inside v0.4.0 (924 s to 467 s), before the baseline is frozen. *Refresh 2026-12-10:* `docs/bench/l5-baseline.json` does not exist yet and no per-harness unwind is implemented.
- (Recommended) Freeze the baseline in v0.4.1 as planned (after per-harness unwind), record the pre-7.12a figure beside it, and set v0.5.1's target from the measured share of each remaining lever instead of carrying 40% over.
- Keep 40% below the v0.4.1 baseline: a harder target than the one first proposed.
- Source: `docs/v0.5.1/draft.md`, "Reconciliation"; STATE "Andrew's ruling on L5 speed".

**C6. How many runs make a noise band?** Three drafts say "the A/A band of two pinned runs"; the refinement found a recorded A/A minimum of 0.877 and proposes 20 rounds.
- (Recommended) The bench-verdict tool built in v0.4.1 takes the round count as a recorded parameter, starts at the count the measurements justify, and every gate that says "two runs" reads the tool's verdict instead.
- Keep two runs.
- Source: `docs/v0.5.0/refinement-2026-12-09.md` §2.

**C7. The C mastery gate: lock the criteria, and fix the circular one.** Criterion 5 needs v0.7.0's Crucible gates green, and the gate must hold for two consecutive releases, so Tier -1 and the owned libc cannot start before v0.8.x at the earliest.
- (Recommended) Mastery is criteria 1 to 4, green for two consecutive releases; Crucible is reported but not required. The earliest start for Tier -1 is then the release after v0.6.1.
- Keep all five: the thorough option, about two releases later.
- Why now: v0.4.1 builds the instruments criteria 2 to 4 are measured with.
- Source: roadmap "C mastery before the unknown"; `docs/v0.5.0/refinement-2026-12-09.md` §5 item 6.

**C8. How do lessons reach Ambrosia and OlympOS?** The direction: patterns that repeat across milestones and releases are distilled at each milestone close and revised when later milestones overturn them.
- *Refresh 2026-12-10:* no milestone-close lessons file exists yet; the practice has not started.
- (Recommended) From v0.4.1 on, each milestone close writes a short lessons file (kept with the private research), and each release's grill-me preparation reads them. v0.4.0's remaining milestone closes do the same. The v0.6.0 microkernel proof of concept doubles as the C test module that shows the C domain can carry an operating system.
- Distill once per release.
- Source: Andrew, 2026-12-10.

### Part E: the standard library's scope (added 2026-12-12, for the follow-up pass)

Source for every question: `details.md`, "The standard library's scope", which holds the terms, the cost figures, the fit table for every v0.4.0 slice and the candidate list. Andrew's question: does adding domain after domain turn the library into "primitive spam", what else is needed as a primitive, and are the terms right?

**Order and dependencies.** E1 frames the rest: ask it first. E2, E3, E7 and E10 assume E1's recommended test; if Andrew picks the looser test or none, re-read the fit table under that answer before asking them. E9's numbers move with E7. No answer changes a v0.4.0 card: what concerns a v0.4.0 slice is recorded as a STATE.md carry-forward note (the mechanism notes already use) and applied in v0.4.1 after the tag. Matters of fact (which slices users call, which slices the harness uses) are answered from the fit table, not asked.

**E1. Does the standard library get a written admission test?** No rule today says what qualifies as a slice; the guards (one slice, one prefix; split rather than raise; the strictness ladder) limit a slice's size, not the library's.
- (Recommended) Yes, three parts, all required: cross-cutting (two domains need it, or it replaces a C library facility Tier 0 bans); a hard edge (undefined behaviour, width, rounding, memory ordering, the OS); small and policy-free. Written into `docs/roadmap.md`. Keeps every slice paying for its verification cost. Cost: one more check at every card that adds a slice, and some useful code lands in kits instead of core.
- A looser test: cross-cutting only. More slices qualify (codecs, algorithms); the library grows faster and so does every full verification run.
- No written test; judge each slice when its card is written. Least process, but nothing stops the drift Andrew is asking about.

**E2. Where do the harness's own slices sit?** `t_lock`, `t_pcheck`, `t_cscan` and `t_diff` (and the planned `t_const`, `t_topo`, `t_lower`, `t_cpp`) exist because the harness needs them; no user-facing domain does, so they fail E1's first part.
- (Recommended) Mark them internal in v0.4.1: a manifest field (for example `audience: internal`) keeps them in `core/` and in every gate, but out of the public library list, its count and its API promise (E8). Cost: a schema field and one re-lock of each of these manifests, with their golden rows, in a v0.4.1 milestone.
- Move them out of `core/` (for example to `tools/core/`). Clearer on disk; costs every lock, golden file and path that names them.
- Leave them as they are; the library list stays mixed and E8's promise would cover harness internals.
- Affects Part D (v0.5.1): the regexp, JSON-schema and Docker-control slices proposed for the harness port would be internal under this answer, not public library.

**E3. Are `t_json` and `t_sha256` the only codec and the only hash in core?** Both pass E1 on their own merits (JSON serves configuration, protocols and tooling; SHA-256 serves integrity and locks, with a constant-time compare), but each is the first of a family that invites siblings (CBOR, msgpack; SHA-512, BLAKE3, AES).
- (Recommended) Yes: both stay, and further formats and algorithms go to kits (E5). Cost: a user wanting SHA-512 waits for a kit.
- No: siblings join core whenever E1 passes. Consistent with E1, but cryptography is a field of its own with its own review needs, and core grows with every family.

**E4. How are the planned v0.4.0 slices near the line handled?** `t_topo` (a topological sort the harness needs), `t_const` (internal), the MPI adapter (HPC only) and `kt_step` (a lane subset).
- (Recommended) Build them as their cards say. A STATE.md carry-forward note records that `t_topo` and `t_const` are internal (E2), the MPI adapter stays a `t_os` lane record, and `kt_step` is described as a gate's subset, not a library slice. Cost: none beyond the note.
- Reopen those cards to move them to kits. Cleaner, but it reopens the stay-the-course rule (§4), which only Andrew can do.

**E5. Do domain stacks live in kits?** A kit is a domain stack (a TCP state machine, a block layer and journal, a write-ahead log and B-tree) in its own `tartarus-*` repo, built only on the public library, run through the same gates and released on its own cadence, outside `make dogfood`. The existing `tartarus-json` and `tartarus-sha256` repos are standalone mirrors of core slices, so the repo pattern and its procedure (PROCEDURES §2) exist; no kit does yet.
- (Recommended) Yes. Names when the first one starts: `tartarus-net`, `tartarus-fs`, `tartarus-store`. None in v0.4.1; the first starts when a release needs it, after Zeus (v0.5.x) at the earliest. A kit may not import an internal slice (E2); if one needs it, that slice is promoted to public with E8's promise. Cost: one more repo to sync per kit.
- Kits as directories in the main repo (`kits/net/`): one tree and one CI, but every kit then rides every release and every dogfood run.
- No kits: domain stacks only as `examples/`. Least to maintain, but an example carries no release or API promise.

**E6. What does "Tartarus serves a domain" mean?** Andrew asked about HPC, OS development and filesystems in turn; the 2026-12-10 audit found most gaps are gates (crash model, WCET, DMA rules), not slices.
- (Recommended) A domain is served when four things exist: its primitives, its gates, a kit (E5) and a reference build in `examples/`. `docs/roadmap.md` gets one table, one row per domain (HPC, OS and bare metal, embedded and DSP, filesystems and storage, networking, concurrency, security), one column per part, each cell naming a release or "none yet". The table answers the next "what about networking?". Cost: keeping the table current at each release.
- Primitives and examples only; gates stay a separate list. Simpler, but it hides that most gaps are gates.

**E7. In which release do the new primitives land?** **Answered for UTF-8 (Andrew, 2026-12-26): v0.4.1 m8;** row "Text while a program runs" in the decision log. The other seven are open. Eight candidates pass E1 and are not planned (`draft.md` list): checked integer arithmetic, CRC and checksums, UTF-8, durable-write calls in `t_os`, priority queue and bitset, a staged math family (`sqrt` first), OS cryptographic randomness, calendar time. Their order and per-slice scope are v0.5.0's own question (Part D).
- (Recommended) v0.5.0, as a named library-growth milestone in its draft. v0.4.1 is already full-size (A1 took everything) and front-loaded with lanes. Cost: kits wait until v0.5.0.
- The four smallest (checked arithmetic, CRC, UTF-8, durable-write calls) in v0.4.1: they unlock kits sooner; v0.4.1 grows by three slices and one `t_os` amendment raise.
- Decide each candidate only when a kit or example needs it. The least speculative, and the slowest to a complete library.

**E8. Does the public library get an API-stability promise?** Today a slice's header changes through amendments with no version promise to users.
- (Recommended) From v0.5.0, the public library (E2 excludes internal slices) follows semantic versioning per release: a header change that breaks callers needs a major release or a deprecation release first; amendments stay the in-release mechanism. v0.4.1 writes the rule down and lists the public slices. Cost: breaking cleanups get slower after v0.5.0.
- From v0.4.1 at once: stronger, but v0.4.1's own runtime split (A9) is a breaking change.
- No promise before v1.0.

**E9. Is the library's verification cost tracked?** Each slice adds about 30 s to `make dogfood` (579 s for 19 slices, CP 7.16); v0.4.0 plans about 20 more and E7 adds up to eight.
- (Recommended) A scoreboard row from v0.4.1: full-verification seconds per slice and in total, reported, never blocking (A6). When the total hurts, the answer is cache and proof speed, never fewer gates. Cost: one report row.
- Reported from v0.4.1 and blocking above a threshold Andrew sets later: a hard ceiling forces the speed work to keep up.
- Not tracked.

**E10. Is the test retrospective?** The fit table reads every v0.4.0 slice, built and planned, against E1; only E2-E4 act on it.
- (Recommended) Yes, as a reading, not a gate: every public slice is listed with its E1 reading in `docs/roadmap.md`, and a slice that fails is a candidate for E11, never removed silently. Cost: the list is kept current.
- Only new slices: past ones are grandfathered.

**E11. May the public library shrink?** The only precedent is subsumption (`t_extmem` folded into `t_page`); E8 covers breaking header changes, not deleting or moving a public slice.
- (Recommended) Yes, by deprecation: a slice is marked deprecated for one release (its header says where its users go), then moved to a kit or folded into another slice. Cost: one release of overlap.
- Never: once public, always public. Simple for users, and the library only grows.

**E12. Are the new primitives also a stress test of Tier 0 before Ambrosia?** (Added 2026-12-23 from Andrew's idea during CP 9.13j: build the primitives that the chosen domains need, and so strain Tier 0 before the move to Ambrosia. He asked himself whether that is wasteful; nothing is decided.) CP 9.13j itself shows the effect: hard questions about cores that already existed found faults in the lint, in the tool that folds constants and in the headers of 13 cores. It sits beside the msvcrt.dll stress test (v0.5.0), which probably strains concurrency and memory release less.
- (Recommended) Yes, but few, each for another kind of strain: our own sleeping mutex (blocking, lost wake-ups, time limits), RCU or another way to free shared memory safely (weak memory order), and from E7's list `sqrt` (exact rounding), UTF-8 (hostile input), CRC-32C (a table against an instruction) and the durable-write calls (crashes). Each passes E1 first. Every fault of a tool or a rule that a primitive shows is written down, and the round stops when two or three in a row show nothing new. Cost: E9's seconds per slice, plus proofs and reviews for good; the proven C89 form stays as what an Ambrosia form is compared with.
- All primitives that the chosen domains (E6) need. The most complete library before Ambrosia; most of the later ones repeat a kind of strain already tested, and every one is kept up for good.
- No: the msvcrt.dll stress test is enough, and E7's candidates land only for their users.
- Affects E7 (release and order) and `details.md`, "Primitives that pass the test and are not planned", 9 to 12, and "Kernel topics against the plan", which also names what belongs to OlympOS instead.

**E13. When has C been stressed enough for Ambrosia?** **Answered (Andrew, 2026-12-23): the recommendation;** row "Sixth criterion" in the decision log. (Added 2026-12-23. Andrew: "we gotta put C through it's toughest paces to stress test before Ambrosia ascension, otherwise we won't know if our code is up to snuff or not.") The five criteria of the C mastery gate (`docs/roadmap.md`, "C mastery before the unknown") measure the seed path, the scoreboard, the agents, gate defects and the release gates. None says that the stress tests stopped finding something new. The stress tests: the primitives of E12, the msvcrt.dll test (v0.5.0), the hostile machine Kampe (v0.4.1), the microkernel (v0.6.x).
- (Recommended) A sixth criterion with two numbers. **New faults:** every stress test logs each fault with its bug class; the gate holds when the last two found no new class and no fault in a finished core. **Planted faults:** somebody who did not write the gates (another model, with no view of them) plants faults in finished cores, a fixed number for each class; the gate holds when all are caught, or each miss has become a class with a catcher. Cost: a log, and one planting round for each release from v0.5.0.
- Only the new-fault count: cheaper, but a quiet test can also be a weak one.
- Leave the five criteria: the stress tests inform Andrew and gate nothing.
- Affects C7 (the five criteria are his ruling, so a sixth needs his yes) and the open point on two or three releases.

**E14. Does the library compare text by what it means, or only by its bytes?** (Added 2026-12-26, during CP 9.15.) `t_utf8` (v0.4.1) makes sure that text is valid. Two valid texts can still look the same and differ: é is one character or two, and some file systems give back the other spelling. Upper and lower case outside ASCII, a cut between a letter and its accent, and the width of a character on the screen need the same tables.
- (Recommended) A slice of its own in v0.5.0, with the library growth of E7: one normal form and one comparison without case, from tables generated from the Unicode data, and a test over the published test file. Until then the header of `t_utf8` says that it compares bytes. Cost: 1 to 2 checkpoints and tables of some ten kilobytes (both estimates), so it is opt-in on small machines.
- Bytes only, and the header says so. Cheapest; a program that looks up names from two systems can miss one.
- Only when a kit needs it.

### Part F: SEI CERT C coverage (added 2026-12-20, for the follow-up pass)

Andrew's request (2026-12-20, during CP 9.6): find what Tartarus could still cover from the SEI CERT C coding standard. MISRA C and CERT C overlap for most language rules, but CERT C adds rules for operating-system interfaces, threads, the heap and security habits that MISRA leaves to the user. A study (private, `~/Work/.research/cert-c/`: the rule inventory, the CERT-to-MISRA C:2025 map from the CERT wiki's related-guidelines page, the mechanical join with `docs/misra/coverage.json`, and the gap analysis with the corrections below) sorted the 122 CERT C rules (recommendations left out).

- **34** map only to MISRA guidelines Tartarus enforces in full.
- Of the other **88**: **35** are caught by a Tartarus rule, sanitizer, CBMC check or lane the MISRA row does not show (for example `T-L1-LOCK-ORDER`, `L4-tsan`, `L4-tysan`, `T-L4-HANDLE-LEAK`); **14** are planned (v0.4.0 cards 9.16 to 9.20, v0.4.1 items such as the format-string rule, the unsigned-`char` rerun and the evaluation-order interpreter, and five rows the m0 guard-fire tests would prove, see F4); **36** cannot arise in Tier 0 because it bans the construct (heap, `stdio`, `<stdarg.h>`, `<assert.h>`, `errno`, signals, POSIX and Windows calls, C99 and later syntax), so they are open wherever a higher tier or an adapter allows it; **3** are gaps in every tier (F5).
- Corrections made to the delegated study before it was used: EXP47-C and MSC38-C moved from gap to "banned in Tier 0" (`va_arg` is in the banned-library table, Rule 17.1; `<assert.h>` is refused by `T-L1-ASSERT-FORM` and `errno` by `T-M25-OS-CONFINE`); FIO30-C moved to planned (v0.4.1 m7 format-string rule); five rows called gaps are guidelines Tartarus already checks through the Cppcheck addon or `-Wcast-qual` without a failing fixture (F4).

**Order and dependencies.** F1 decides what the tree may hold and goes first; F2 and F3 shape the published table; F4 to F6 place work. None changes a v0.4.0 card. Numbers are re-counted from the join script at the follow-up pass, since cards 9.7 to 9.23 move them.

**F1. How is CERT C material handled in the repository?** CERT C is copyrighted text, like MISRA and CWE. The CERT wiki's own MISRA C:2025 map is the source of the guideline links; MISRA publishes its own CERT C coverage addendum, which Tartarus has not read.
- (Recommended) The same method as MISRA and CWE: rule ids, categories and Tartarus's own one-line wording only; no CERT titles, prose or examples in the tree, in EverOS, in skills or sent to a delegate; research copies stay private. Cost: none beyond the habit already in place.
- Keep CERT C out of the tree entirely; the study stays private research. Cost: none, but F2's table cannot exist and users cannot look a rule up.
- Also obtain MISRA's CERT C coverage addendum (if one exists for MISRA C:2025) as a second map, handled under the licensed-standard rules. Cost: a purchase or download and one reconciliation pass (about half a checkpoint); two maps can disagree, and a disagreement becomes a row to settle.
- Source: this study; Andrew's MISRA and CWE rulings (2026-12-15).

**F2. Does Tartarus publish a CERT C coverage table?** `docs/cwe/coverage.md` (CP 8.17) already shows how: a generated page whose verdicts are `proven`, `MISRA, enforced`, `MISRA, partial`, `candidate` or `none`, and where a claim needs a fixture.
- (Recommended) Yes: `docs/cert-c/` with an id list, Tartarus's own mapping and a generated `coverage.md`, built by the CWE page's generator, with a test that keeps it in step with `docs/misra/coverage.json` and the rule registry. CERT C conformance is never claimed; the page says which rules are caught, how, and with which fixture. Cost: about one checkpoint (generator reuse, the map file, `tartarus explain --cert <id>` if wanted). Touches: the public-repo rule that names no competitor (CERT is a standard, not a competitor, so it is allowed).
- Publish only the rows that are caught and proven. Cost: about half a checkpoint; the gaps stay invisible, which the coverage pages so far have avoided.
- Publish nothing; answer CERT questions from the private study. Cost: none.
- Source: `docs/cwe/coverage.md`; `scripts/gen-cwe-coverage.sh`.

**F3. Does a Tier 0 ban count as covering a CERT rule?** Thirty-six rules cannot arise in Tier 0 because the construct is banned.
- (Recommended) No. The table shows them as "not reachable in Tier 0", names the ban rule (`T-L1-NO-MALLOC`, `T-L1-BANNED-HEADER`, `T-L1-BANNED-LIBC`, `T-L1-ASSERT-FORM`, `T-M25-OS-CONFINE`, the strict C89 dialect), and lists them as open for the tiers that allow the construct (F6). Cost: none; the table looks less complete than counting bans would.
- Yes, a ban is coverage. Simpler numbers, but a `c99_strict` or adopted slice that uses the construct would be told it is covered when nothing checks it.
- Source: this study, bucket C.

**F4. Do the five "checked but unproven" rows get CERT-shaped failing examples in m0?** EXP32-C (volatile object reached through a non-volatile access), EXP44-C (side effect inside `sizeof`), EXP46-C (bitwise operator on a truth value), DCL41-C (a declaration before the first `case` label) and ARR39-C (pointer offset scaled twice) map to MISRA rows checked only by the Cppcheck addon or `gcc -Wcast-qual` (Rules 11.8, 13.6, 10.1, 16.1, 18.4), none with a failing fixture. The m0 guard-fire tests (`details.md`, "Prove the guards") would add MISRA-shaped examples for those rows anyway.
- (Recommended) Yes: each of the five gets a bad file written to the CERT rule's shape in the m0 fixture table, so a fixture proves the CERT case and not only the MISRA one. Where the existing check misses it, a `tartarus-lint` rule follows in the same milestone. Cost: about half a checkpoint inside m0, plus up to one checkpoint per rule that needs writing (DCL41-C and ARR39-C are the likeliest).
- Leave them to the generic MISRA examples. Cost: none; the CERT case may stay unproven where it differs from the MISRA example.
- Source: `docs/misra/coverage.json` rows 10.1, 11.8, 13.6, 16.1, 18.4; `details.md`, "Prove the guards, simplify the rest".

**F5. What happens to the three gaps in every tier?** No catcher and no plan: ERR34-C (a string-to-number call whose failure is not checked through its end pointer and `errno`; the `strto*` family is not banned in Tier 0), MSC41-C (passwords or keys written into source) and FIO45-C (a file checked and then used by name, so it can be swapped in between).
- (Recommended) Close each the cheapest strict way: ERR34-C by banning the `strto*` family in Tier 0 in favour of a checked parser in the library (the replacement-table pattern of card 9.18), with a lint rule for the tiers that keep it; MSC41-C by a report-only source scan for credential-shaped literals plus a stated limitation; FIO45-C by design: `t_os` file calls work on handles only (open, then query the handle), so check-then-use by name cannot be written in Tier 0, plus a lint rule for the hosted tiers. Cost: about 3 checkpoints, placed in m7 beside the format-string rule.
- Rules only, no API change: lint rules for ERR34-C and FIO45-C, the scan for MSC41-C. Cost: about 2 checkpoints; the class stays writable and is caught after the fact.
- Record all three as stated limitations in `tartarus audit` (the CP 9.6 mechanism). Cost: about half a checkpoint. Touches the ruling that every bug class is caught before the pilot, so it needs Andrew's ruling as a loosening.
- Source: this study, bucket D.

**F6. When a higher tier opens something Tier 0 bans, do its CERT rules open with catchers?** Some of the 36 banned-in-Tier-0 rules have no catcher in any tier today: waiting on a condition variable without a loop or a reliable wake-up (CON38-C, CON41-C), a link checked then opened (POS35-C), a mutex that guards only part of its data or is held across a blocking call (POS49-C, POS52-C), C23 attribute promises (DCL42-C), and the heap rules (MEM31-C, MEM33-C, MEM35-C, MEM36-C) that B7's `heap` value opens. WIN30-C (matching Windows allocation and release calls) concerns the msvcrt pilot directly.
- (Recommended) Yes, as a standing rule: a tier, `memory` value or adapter that opens a banned facility brings the catchers for the CERT and MISRA rules about it in the same card, or a signed ledger row with a target release. For v0.4.1 that means the heap rules with B7 (ASan with leak detection, which the adopted-code gates already run, should catch most of them; a fixture per rule proves it), WIN30-C before the pilot, and the four thread rules with the C11 thread checks. Cost: about 2 to 4 checkpoints across m7 and m8; it pushes back nothing that the "every class before the pilot" ruling does not already hold.
- Decide per facility when each opens. Cost: none now; the gap list may be lost between releases.
- Keep CERT claims to Tier 0 only and leave higher tiers to Horkos (v0.5.0). Cost: none now; users of the higher tiers, who are the ones writing OS and network code, get the least help.
- Source: this study, bucket C; B7; the pilot ruling (every bug class caught before the msvcrt.dll pilot).

### Part G: NASA/JPL C distinct rules (added 2026-12-20, for the follow-up pass)

Andrew's request (2026-12-20, during CP 9.8): capture the few NASA/JPL C (Power of 10 / JPL D-60411) rules worth adopting that do not already overlap with Tartarus's existing Tier 0 rules, MISRA C:2025, BARR-C:2018 or SEI CERT C. Roughly 90% of JPL C already overlaps (no recursion, bounded loops, no dynamic allocation, tight scope, pointer depth <= 2, minimal preprocessor, return-value/parameter checks, lock/ISR/stack-callgraph rules); three distinct ideas remain.

**G1. Enforce side-effect-free expressions inside `t_assert(...)` and `t_hot_assert(...)`?** Because `--release-hotpath` (CP 6.8) deletes proven `t_hot_assert` calls, any write, increment/decrement or impure call inside an assertion expression would silently change release behaviour when stripped.
- (Recommended) Yes: add a `tartarus-lint` check rejecting assignments, `++`/`--` and non-pure calls inside `t_assert`/`t_hot_assert` arguments across all tiers (no runtime cost; protects `--release-hotpath` soundness directly). Cost: under 1 checkpoint in m0 or m7.
- Check `t_hot_assert` only and allow side effects in ordinary `t_assert`. Cost: same implementation, weaker discipline.
- Rely on MISRA Rule 13.x alone without a dedicated assertion-purity rule. Cost: none, leaves function-call side effects inside assertions unchecked.

**G2. Require explicit finite timeouts on blocking wait/IPC calls?** Unbounded waits can deadlock a task or stall recovery when a peer fails; JPL Rule 6 requires every blocking IPC/wait call to carry a bounded timeout.
- (Recommended) Enforce on Tier 0 `t_os_wait` and `t_threads` wait calls (rejecting sentinel infinite-wait values unless explicitly opted in at a documented boundary, or requiring a finite timeout parameter), keeping spinlocks outside this rule (spinlocks are short critical sections, not blocking waits). Cost: about half a checkpoint beside the concurrency/OS rules.
- Document as a guideline in `tartarus guide` without a static gate. Cost: none; not mechanically enforced.
- Do not add a timeout rule; leave timeout policy to callers. Cost: none.

**G3. Cap `(void)` cast discards of non-void function returns?** MISRA Rule 17.7 (`T-M25-R17-7`) flags ignored return values, but callers can mechanically silence it by prefixing `(void)` everywhere; JPL Rule 15 tracks and caps explicit discards so error returns are actually handled.
- (Recommended) Report the `(void)`-discard ratio in `tartarus audit` first (informational scoreboard metric, never blocking) and revisit a Tier 0 ceiling only if real slices abuse `(void)` casts (some calls like `t_atomic_u32_fetch_add_acqrel` legitimately discard the previous value). Cost: under half a checkpoint.
- Enforce a hard per-slice `(void)`-discard ceiling (e.g., <= 5% of calls) in `tartarus-lint`. Cost: half a checkpoint; risks false positives on atomic/builder APIs that legitimately return an optional prior value.
- Rely on `T-M25-R17-7` plus code review without tracking `(void)` discards. Cost: none.

### Part H: the missing bug classes (added 2026-12-24, asked when v0.4.1 starts)

Andrew (2026-12-24, after CP 9.13k): the 42 proposed classes are decided together when v0.4.1 starts. The draft beside CP 9.13k held the C weaknesses of the pinned CWE copy, the CERT C rules and our own faults against `docs/bug-classes.json`: 318 of 704 rows have no class. The proposals, with their rows and catchers, are in `~/Work/.research/class-sources/PROPOSALS.md` (private). Before asking, add the faults found since then and drop a class that the register got meanwhile.

**H1. Which of the proposed classes that are left join the register?** (Changed by Andrew on 2026-12-26: cheap ones come sooner, beside the cards of v0.4.0; row "H1, in part" in the decision log. Ask this for what is left of the 42 of 2026-12-24 and the 19 of 2026-12-26.) **Of the 42:** 30 are about C code and the generators that write it, 12 about the checks themselves (a check that passes wrongly, a check that never runs, a stand-in that differs from the real thing).
- (Recommended) The 30 join the register, each with the catcher the draft names or a card for it; the 12 about the checks get a list of their own, with the same rule (a catcher that exists or is planned). So "every class caught" keeps speaking of users' code. Cost: the table and its check are m0 work already; each new catcher is estimated when the list is settled.
- All 42 join the one register. Cost: one list less, but the count of classes mixes faults in C code with faults in our tools.
- Only the classes with a fault that really happened to us join; the others get a reason. Cost: least work now, but a weakness from an outside list waits until it happens.

**H2. How is the class list searched from now on, and when?** **Answered (Andrew, 2026-12-26): the recommendation;** row "H2" in the decision log. (Added 2026-12-26, during CP 9.15. Andrew: "all future bug classes appear to be accounted for, but time and time again, gaps are being found. Is this due to past audits being narrow minded?" They were: `details.md`, "Is the class list complete?".)
- (Recommended) The wider search with all six parts, and its draft beside the next v0.4.0 cards, before H1 is asked. Reason: a class found now can still change a v0.4.0 card, as `OS-TEXT` changed CP 12.9, and Ambrosia is designed from this list. Cost: about 2 checkpoints and a half (estimate), most of it reading that subagents do while a card is built; m0 keeps the check itself.
- The same search at the start of v0.4.1. Nothing changes in v0.4.0, and a class that belongs in one of its cards is found after that card is closed.
- Only the rest of the outside list and the language's own list. Half the cost; it finds nothing that no list contains, and gives no measure of what is unknown.

### Part D: for each later release's own grill-me (listed so none is lost)

**v0.5.0.** Upgrade path (`tier0-upgrade-path.md` §7): where the release-level re-baseline lives; previous release as fixture or rebuilt from the tag; the bar for `examples/*`; whether patch releases take the full chain (proposed: move patch-chain support into v0.5.0); who runs the first self-hosted upgrade. Zeus (`draft.md`): ownership or arithmetic first; the `proved` floor and the loop residue caps; the first `t_hot_assert` core; one function per translation unit as the proof unit; the derivation-first slice template. Ledger: Cppcheck replaced, forked or kept as an oracle; bison and flex leave. The C++ boundary models and the four research verdicts in the private findings.

**v0.5.0, library growth (if E7 goes as recommended).** The order and the per-slice scope of the seven candidate primitives (UTF-8 lands in v0.4.1); the error bound the math family promises beyond `sqrt` (correctly rounded, or a stated ULP bound per function); whether durable-write calls need a crash-model gate before they ship.

**v0.5.1.** Regexp, JSON-schema validation and Docker control as new Tier 0 slices or behind a call-plan boundary for one release (proposed: named slices here, because v0.6.0's port needs all three); shell out to `docker` or speak the socket through `t_os`; gate parallelism on the `t_threads` parked pool; the one cache key; e2e shard count; whether `L0-reproducible` moves here from v0.6.1.

**v0.6.0.** [**Superseded (Andrew, 2026-12-16, `docs/research/go-until-ambrosia_decisions.md`):** Go is not deleted in v0.6.0; it stays until Tartarus is rewritten in Ambrosia, so the dual-host window below is moot: the dual-run happens at the Ambrosia handoff, asymmetric (Q5).] Go deletion in v0.6.0 is decided (§4). The 2026-12-09 refinement proposes a dual-host window of one release, with the Go binary kept as parity oracle and fallback and deleted in v0.6.1; it is asked only if Andrew reopens the decision. Front end required here or libclang stays one release; the microkernel proof of concept on an existing lane first (LEON3) with the riscv64 variant later; weak-memory lanes (GenMC stays dropped; confirm the direction); the front end ends at a target-neutral boundary and takes the data model as a parameter (the seed of the owned compiler); where the used-symbol scan lives once Go is gone.

**v0.6.1.** Fault sweeps host-only first or a user gate; which scoreboard rows block; whether the site-id map tool lands here instead of v0.7.0.

**v0.7.0 and v0.7.1.** MC/DC floors per tier; `lto` in the binary-equivalence matrix from the start; the crash model; where the 10-configuration matrix runs.

**Tier -1 and the owned libc (after the mastery gate).** Assembler macros; whether Tier 0 may link a Tier -1 lane implementation behind its twin's header; runtime CPU dispatch; the owned libc on unreliable hardware (four classes of misbehaviour, private research); `L3-xtensa`, eBPF and a second big-endian 64-bit lane.

**Later or undecided.** MISRA C++; distro packaging; moving the container runtime off Docker; Ambrosia's and OlympOS's own open decisions (private research).

## 6. After the session

1. Patch `draft.md` into the v0.4.1 plan: `plan.md`, `checkpoints/` (index, milestones, one card per checkpoint in the v0.4.0 card format), `STATE.md` and `RESUME.md` in `docs/v0.4.1/`. Every item moved out is named with its new release; none is dropped silently.
2. Patch `docs/roadmap.md` and the later drafts with every Part B and Part C answer, and mark each superseded proposal.
3. Give the pack an independent review, then start the v0.4.1 review page.
4. Store one consolidated memory note: each decision with a one-line reason and the path of the decision log.
5. Present a summary to Andrew: decisions taken with and against the recommendation, scope moved, items deferred. Ask for sign-off and the git go-ahead. The first v0.4.1 checkpoint starts only after both.

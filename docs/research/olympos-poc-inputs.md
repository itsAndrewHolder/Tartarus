# Inputs for the OlympOS grill-me

Collected on 2026-12-22 for the grill-me that comes before the microkernel proof of concept
(`docs/v0.6.1/draft.md`). **Nothing here is decided**, except where a ruling is named. It holds options with the strongest
argument against each, a recommendation to argue with, and what published kernels report about
the cost of their proofs. Figures come from the papers themselves; our own estimates say so.

## One direction: OlympOS knows Ambrosia, Ambrosia does not know OlympOS

Ruled as a direction on 2026-12-27 (`path-to-ambrosia_decisions.md`, R7, rule 5). What we take from it, to argue with: a right that a program holds, a message and
a process are values and functions of a library: they are passed in like any other value. None of them becomes a word of the
language, or a calculator without an operating system would carry them. How such a value looks is still open.

## What published kernels paid

| Kernel | Code | Proof effort | What made it cheap or dear |
| :- | :- | :- | :- |
| Interactive proof, C | about 10,000 lines | 480,000 lines of proof; 20 person-years, 11 of them for this kernel alone | General dynamic capabilities, with revocation of single rights |
| Automatic proof, C | 7,419 lines, 50 calls | 1,264 lines of specification and invariant; about a year for several people; 15 minutes on 8 cores | Every call has a fixed bound on its steps; loops moved to user programs |
| Automatic proof, a language with ownership | 6,048 lines | 20,098 lines of proof; 1.5 of 2.5 person-years; 1 min 7 s on 8 threads | No revocation of single rights: resources return when the whole container ends |

Three lessons repeat in all of them:

- **Taking rights back is the hard operation.** One kernel made it interruptible and keeps the
  progress in the object, one left it out, and one ends whole containers only and still names its
  long `kill` calls as an open limit.
- **Flat tables prove more cheaply than nested ownership.** The same page table took 4.4 lines of
  proof per line of code when all permissions sat in one flat map at the top, and 13.3 when they
  were nested; checking it was three times faster.
- **Messages got smaller over 20 years.** Long messages went, because a page fault in the middle
  of a copy brings concurrency into the kernel. Timeouts went, except for "poll" and "wait". Thread
  numbers as addresses gave way to endpoints. A non-blocking notification, a word of bits, was
  added, because waiting for one message at a time forces a thread per interrupt source.

## The four open questions

### 1. Which axioms, and what budget

| Option | Against it |
| :- | :- |
| **A. Static:** all objects and rights exist at boot; rights can be used and taken back, never made | Leaves out most of the later resource problem |
| B. Dynamic: programs create, pass on and take back rights | Revocation and reuse take over the experiment before isolation is shown |
| C. A fixed access matrix from boot | Shows isolation, but rights never change, so nothing is learned about their life |

Recommendation: **A**, with these axioms to argue about: a failed call changes nothing; no right
appears that nobody gave; a right that was taken back never returns; the kernel's work per call
has a bound that no program can raise. Candidate budget (our guess): one milestone to build and
one to prove, at most 5,000 lines of C, two processes, one processor, no memory allocation after
boot.

### 2. How processes talk

| Option | Against it |
| :- | :- |
| **A. A small mailbox:** a few words, nobody blocks, "full" and "empty" are answers | An idle receiver polls |
| B. The same, and the receiver may wait | Death, cancelling and revoking while somebody waits can lose the wake-up |
| C. Call and reply, both may block | A bad server can hold its caller for ever |

Recommendation: **A first, then a notification word** (a set of bits to wait on) as the first
blocking operation. It is the smallest step that lets an idle program sleep. What a revoked sender
already sent must have an answer in the specification: delivered, or dropped.

### 3. What the proof should say

| Option | Against it |
| :- | :- |
| A. Safety and each function's own contract | Every function can keep a weak contract while the kernel leaks |
| **B. The C code refines an abstract machine written beforehand** | True only as far as the machine boundary is described |
| C. Refinement down to the instructions | Needs instruction semantics that Horkos will not have |

Recommendation: **B**, for the calls of the proof of concept only. Assembly, page protection and
traps stay a named list of assumptions, each with a hostile test.

### 4. What ends the proof of concept

Recommendation: it **succeeds** when a program that ignores our library still cannot reach the
other process: a forged and a revoked right are refused, a direct write into the other process
traps, a program that never yields loses the processor to the timer, and the other process goes on
correctly. A demonstration that a coroutine library could also give (start, switch, exchange
messages) shows nothing. It **fails** when the budget is used up, with the blocking proof or
machine boundary named.

**What would change these recommendations:** a first program that must create processes while
running (question 1), measured polling cost (question 2), or an early proof of send, revoke and
reschedule that cannot state their common invariant (question 3).

## Work without a fixed bound, and how to cut it

A call does at most N steps, stores where it stopped in the object, and says "more". The object
gives no rights from the first step on, and a measure of the work left gets smaller each time.

| Operation | Cut |
| :- | :- |
| Take back a right that was passed on | Mark the root first, then sweep N slots per call |
| End a process or an object | Mark it dying, detach N references per call; never recursive |
| Wake or cancel waiters | N per call, each checked against its wait token |
| Free page tables | A stored cursor; clear entries, fence, then reuse |
| Zero or copy memory | In pieces; visible only when complete |
| Find the next thread | A fixed bitmap |

The first two calls worth proving are the notification signal and one step of revocation: they
hold the hardest invariant and need little else.

## Two programs on riscv64: guarding memory

Read from the architecture's own text on 2026-12-22, for the choice between its two ways.

| | Protected regions (PMP) | Page tables (Sv39) |
| :- | :- | :- |
| Needs | A few register pairs, written again at each switch | A table per program, a fence after every change |
| Smallest piece | 4 or 8 bytes, larger ones a power of two | 4 KiB |
| Kept in mind by a proof | A fixed list of 2 to 4 regions | Tables, stale translations, fences |
| Does not stop | The kernel's own machine mode, unless a region is locked | The machine mode, which is outside it |

Recommendation: **protected regions first.** Two fixed programs need nothing more, and the proof
has no translation to reason about. Page tables come when a program must grow.

What a trap handler saves by hand: the 31 registers and the program counter; the machine saves
only the cause, the address and two bits. The first register needs a place to go before anything
else can be saved, so the entry is a few instructions of assembly in any design. Interrupts stay
off until the saved cause and counter are copied.

**What the usual demonstrations leave out,** and ours should show: one *user program* against the
other (they show user against kernel only), wrong arguments to every call, and that the kernel
goes on after the fault instead of stopping. The simulator has no caches and no speculation, so
it shows nothing about leaks through timing; the report must say so.

## What the path table promises and the cards do not give

Checked against the cards on 2026-12-22. `docs/path.md` lists what the proof of concept needs.

| Need | Gap |
| :- | :- |
| `switch` | CP 9.14 switches between threads that agree to it. Being interrupted at any instruction needs the whole trap frame saved and restored; no card has it, for riscv64 or elsewhere |
| `threads` | CP 9.12's pool runs on an operating system's threads and CP 11.7 adds up analyses. A scheduler is in no card |
| `machine` | CP 12.20 starts a riscv64 machine and leaves on a trap. Memory protection, the change to user mode and the timer are in no card |
| `memory` | CP 13.3 gives the allocator and the page-table entries, not an address space |
| `devices` | Finding devices at run time is not needed here; fixed addresses are enough |

Do not use the handles of `t_pool` as rights. The packed form gives no handle out twice between two `init`s (a slot
ends after 4,095 uses, CP 9.13j). The wide form (`--handle wide`, CP 9.13k) keeps that promise for 4,294,967,295 uses
of a slot, so at a thousand allocations a second a pool of 4,096 slots lasts over 500 years, and its `release` refuses
a stale handle too. Two things are still missing for a right, in either form: anyone can write such a number, and an
`init` starts the generations again. A right needs a table that only the kernel can write; a wide handle may name a
row in it, but is never the right itself.

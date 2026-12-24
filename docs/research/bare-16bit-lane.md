# Bare 16-bit freestanding lane — design memo (draft, 2026-12-08)

> Proposed, not scheduled. Research draft by a DeepSeek delegate (job 80c7a13b14), spot-checked by the orchestrator: `arch/dos/t_dos_fault16.c:18` installs only vector 0; the CP 2.10a fallback rule is at `internal/gates/layer2.go:451`. File:line references are as of `0.4.0-m5` at 16d4ece plus the uncommitted CP 5.10 tree. Decisions belong to Andrew at the next plan revision (`docs/roadmap.md` → "Research inputs").

## 1. Inventory — where the DOS lane touches DOS/FreeDOS/INT 21h/wlink `system dos`

- **Toolchain + link system.** `wcc -ml -za -wx -we -zq -bt=dos -d1` at `internal/gates/layer2.go:277` (runtime flags without `-za` at `:278`); `wlink system dos option quiet option map=… option stack=8192` at `layer2.go:389–398`; 32-bit fallback swaps to `wcc386` + `system dos32a` + `stub=/opt/watcom/binw/dos32a.exe` (`layer2.go:281–286, 391`).
- **Watcom clib + DOS headers in the runtime.** `<conio.h>` and `<stdlib.h>` at `arch/dos/tartarus_dos_runtime.c:7–8` (comment at `:4–5` says `-za` is dropped so `outp/inp` work); `<dos.h>` at `arch/dos/t_dos_fault16.c:6`.
- **Program exit.** `qemu_halt_code` writes `0xF4` then calls `exit(exit_val)` — i.e. INT 21h/4Ch — at `tartarus_dos_runtime.c:119–123`; called at `:267, :274, :297`.
- **Entry point / startup.** Watcom's own crt performs segment/stack/heap setup; Tartarus only supplies `main` (`tartarus_dos_runtime.c:251`) and renames the slice's entry with `-dmain=t_dos_user_main` (`layer2.go:327`, decl `arch/dos/t_dos_runtime.h:9`).
- **Interrupt vectors.** Exactly one handler is installed: vector 0, via `_dos_setvect` at `t_dos_fault16.c:18`; load base from `_psp + 0x10` at `t_dos_fault16.c:13`. No #UD (6), no #GP (13), no DF/NMI. The 32-bit lane installs nothing (`layer2.go:283` comment, `dos32Unlocated` at `layer2.go:501–505`).
- **Marker output.** COM1 0x3F8/0x3FD polling in C (`tartarus_dos_runtime.c:14–18, 34–72`) and again in asm (`arch/dos/t_rt_asm.asm:84–98, 100–138`); prefixes `T_DIFF:` (`:193, :202`), `T_DOS_EXIT:` (`:271`), `T_DOS_CANARY_CORRUPT` (`:266`), `T_DOS_FAULT:…` (`:290–296`), and assert sites via `t_rt_report_site` (`:158`).
- **Canaries.** JPL-Rule-10 arena + stack head/tail words at `tartarus_dos_runtime.c:23–29, 125–149, 253–268`; host consumes `T_DOS_CANARY_CORRUPT` at `layer2.go:193–205`.
- **Timing.** `arch/dos/cycles.asm`: PIT ch0 latch 0x43/read 0x40 **plus the BIOS tick word 0040:006C** (`cycles.asm:5, 26, 55`); `t_cycles_hi_` is hard-coded 0 (`:32–35, 61–65`). Recorded as a "relative proxy" in `STATE.md:224`.
- **BIOS/DOS state assumed.** FreeDOS shell config baked in the image (`SHELL=…COMMAND.COM … /P=\FDAUTO.BAT`, `docker/Dockerfile:128`), `HALT.COM` bytes `B0 12 E6 F4 EB FE` (`Dockerfile:130`), installer disabled via `mdel ::/SETUP.BAT` (`Dockerfile:127`).
- **File transfer in.** Read+copy `DefaultDOSImage` (`layer2.go:121, 131`; path `executil.go:24`), generate `FDAUTO.BAT` = `A:\TEST.EXE` + `A:\HALT.COM` (`layer2.go:141–142`), `mcopy` TEST.EXE and FDAUTO.BAT (`layer2.go:144, 153`). **Nothing transfers out**: results only come back over serial (`layer2.go:169, 173`).
- **Boot + exit plumbing.** `qemu-system-i386 -M pc -m 32 -display none -no-reboot -device isa-debug-exit,iobase=0xf4,iosize=0x04 -serial stdio -drive file=…,if=floppy` (`layer2.go:163–171`); exit codes 0x10/0x11/0x12/0x13/0x20 (`tartarus_dos_runtime.c:267, 274, 297`; `t_rt_asm.asm:12–13, 71`).
- **Note:** the gate never reads `qres.ExitCode`; it parses `T_DOS_EXIT` from serial (`layer2.go:172–173, 219`), so the 0xF4 codes are informational today.
- **Timeouts.** One budget, 15 s, boot included: `executil.go:31`, applied at `layer2.go:163`; documented in `skills/tartarus/SKILL.md:121` and `docs/v0.4.0/checkpoints/M4.md:136` (~10 KiB/s, 16 KiB = 4 s, 256 KiB timed out).
- **Failure taxonomy that is DOS-specific.** `T-L2-IMAGE` (`layer2.go:126`), `T-L2-FLOPPY` (`:148, 157`), `T-L2-DOS-TIMEOUT` (`:187`), `T-L2-DOS-CANARY` (`:199`), `T-L2-DOS-CRASH` (`:228`), `T-L2-DOS-RUNTIME` (`:250`) — all registered in `internal/diag/rules.go:1208–1240, 1772, 1782`.
- **Doctor probe.** `doc-freedos-qemu` boots the real image (`internal/gates/doctor.go:231, 255, 315, 338`).
- **Env semantics today.** `layer2.go` consults `m.Env` only for `hosted && concurrent` → skip (`layer2.go:52–60`) and `foreign_quarantine` (`:39–47`); otherwise env is ignored — yet every DOS runtime file is annotated `env=freestanding` (`tartarus_dos_runtime.c:1`, `t_dos_runtime.h:1`, `t_dos_fault16.c:1`).

## 2. What a bare 16-bit lane buys

- **Pays back boot budget without touching the locked 15 s.** FreeDOS boot + COMMAND.COM `/E:2048` shell init (`Dockerfile:128`) is inside `ArchTimeout` (`layer2.go:163`, `executil.go:31`). *(speculation)* that boot is a large fraction of the 4 s/16 KiB figure in `SKILL.md:121` — the repo logs no boot-vs-work split; CP B1 should measure it.
- **Removes four non-slice failure modes.** Image read/write (`layer2.go:121, 131`), `mcopy` ×2 (`:144, 153`), FDAUTO generation (`:141`), and FAT/COMMAND.COM state — each currently an `error` diag with `NoMechanicalFix` (`rules.go:1213, 1223`).
- **Byte-identical entry state.** Today the guest input is a rewritten FAT copy plus a host-generated batch file; a raw image is one deterministic blob fed straight to QEMU. *(speculation)* that this materially reduces flake, but it is trivially measurable per CP B4.
- **Shrinks what Tartarus must trust and ship.** FreeDOS is a `keep_oracle` foreign dep justified as "independent runtime oracle" (`docs/foreign-deps.md:22`); the image stage and its mcopy scripting (`Dockerfile:115–134`) disappear for the bare lane. QEMU stays (`foreign-deps.json:156`).
- **Makes `env=freestanding` true.** The DOS runtime is labelled `env=freestanding` (`tartarus_dos_runtime.c:1`) while running on DOS + Watcom clib + PSP-relative addressing (`t_dos_fault16.c:13`) + BIOS tick word (`cycles.asm:26`). A bare lane makes that annotation defensible.
- **Owns the whole IVT.** Today: one vector (`t_dos_fault16.c:18`), none in 32-bit mode (`layer2.go:283, 501–505`); a crash degrades to `T-L2-DOS-CRASH`/`T-L2-DOS-TIMEOUT` (`layer2.go:185, 228`). A bare crt0 can cover 0/#DE, 6/#UD, 13/#GP, 8/DF, 2/NMI using the exact table pattern already written for LEON3 (`arch/leon3/crt0.S:17–88`).
- **Trivial relocation math.** With a fixed ORG (0x7C00 or `system com`'s 0x100), `CS:IP − base` is a constant, unlike `CS − (_psp+0x10)` (`t_dos_fault16.c:13`). The existing map + OMF line-record locator (`layer2.go:175–181, 275–277, 389`) then resolves faults more reliably than today.
- **Cleaner cycle proxy.** Dropping 0040:006C removes the BIOS-word skew the asm comment itself warns about (`cycles.asm:5`) and the `t_cycles_hi_ = 0` fake (`:32–35, 61–65`); with no BIOS, crt0 owns IRQ0 (mask it, or read PIT phase alone).
- **Tier 0/OS-promise alignment.** The repo already treats a freestanding boot lane as the no-OS/no-libc proof (Q34, `docs/v0.4.0/questions_decisions.md:39`; E3 OS-domain proof, `docs/v0.4.0/checkpoints/M13.md:120, 125`), and LEON3/riscv64 already do exactly this (`layer3.go:88–99` `-ffreestanding -nostdlib` + crt0 + ld script; `M12.md:921, 925`). A 16-bit bare lane extends that proof to x86 real mode and to bootloader/firmware users.
- **Exit becomes load-bearing.** A bare image can terminate via `isa-debug-exit` alone (`layer2.go:168`), so `qres.ExitCode` can be authoritative instead of the serial-marker race (`layer2.go:219`).

## 3. What it costs / risks

- **No fallback above 64 KiB.** The 16→32 mechanical fallback is a *stored rule* (`layer2.go:450–482`, comment "grill-me 2026-12-04, CP 2.10a") and is the only reason large slices pass 16-bit today (`layer2.go:93–103`, `dos32a` stub `:391`). A bare 16-bit lane has no DOS32A escape hatch, so **more slices would fail or skip** unless a 32-bit bare sibling exists (much larger scope: PM trampoline).
- **Watcom raw output is unproven in this repo.** `wlink system dos` (`layer2.go:274, 389`) yields an MZ EXE with Watcom's startup. `format raw bin` / `system com` / `option offset=` are *(unverified from repo)* and need their own CP 0-style probe like CP 2.10a did for float libs (`docs/v0.4.0/grill/dos16_float_decisions.md:7`).
- **clib independence is real work.** Dropping `-z`/clib means the runtime loses `exit()` (`tartarus_dos_runtime.c:122`), `<conio.h>` `outp/inp` (`:7, 39–59`), and `size_t`/`NULL` from `<stdlib.h>`; the port primitives must collapse onto the asm already present (`arch/dos/t_rt_asm.asm:84–98`) and the shared types in `include/tartarus_types.h`.
- **Large-model segment setup moves into crt0.** `-ml`/`.MODEL LARGE` (`layer2.go:277`, `cycles.asm:37`, `t_rt_asm.asm:79`), far procedures with DX:AX results and a *far* callee-pop (`t_rt_asm.asm:100–138`) all assume Watcom already set DS=DGROUP and SS:SP. crt0 must do DS/ES/SS:SP, `cld`, and `.bss` zeroing itself — copy the shape from `arch/leon3/crt0.S:112–128`.
- **Coverage is genuinely lost, not shifted.** INT 21h file/console I/O, PSP/MCB, TSR and .EXE-loader behaviour, and 64 KB-segment relocation are real user targets; a bare lane tests none of them. Recommendation: keep DOS as a **separate hosted lane**, do not replace.
- **Instruction-set choice is unstated today.** No `-0/-2/-3` appears in `layer2.go:277`; a bare lane must declare its CPU (`-0` 8086 vs `-3` 386) and that choice becomes a contract statement. `arch/dos/cycles.asm:9` `.386` only exists in the FLAT half.
- **A20 and memory sizing.** No OS enables A20 or sizes RAM; a bare image must stay below 1 MB with A20 off or enable A20 itself *(speculation that `-M pc` starts A20 gated; CP B1 must verify, and pick `-m` smaller than 32 MB at `layer2.go:165`)*.
- **Boot mechanism needs a decision.** `-drive …,if=floppy` (`layer2.go:170`) works for a boot sector; a flat binary loader via `-device loader,file=`/`-bios` is *(unverified)*. A boot sector means writing a second, hand-rolled loader — acceptable (~30 lines) but must not become a second thing to debug.
- **Two marker paths must stay identical.** If crt0 emits markers but asserts still go through `t_rt_write_` (`t_rt_asm.asm:100`) while diffs go through C `com1_putc` (`tartarus_dos_runtime.c:63`), the assert path and diff path can diverge per lane. One primitive, two callers.
- **New rule IDs and docs.** `diag/rules.go:1164–1240` needs `T-L2-BARE-*`; `docs/impl/l2-dos16.md:6` and `implprofile.go:151, 156` need a sibling profile entry.

## 4. Debugging — does Tartarus need GDB?

- **The limitation is already written down in-repo**, with the plan consequence spelled out: QEMU's gdbstub reports `i386` with offset EIP/ESP even at CR0.PE=0, needs `CS*16+EIP`/`SS*16+SP`, and GDB has an `i8086` arch — `docs/v0.4.0/STATE.md:216`. That same note records: "**Tartarus does not depend on a patched QEMU. Prefer an own real-mode IVT fault handler that prints CS:IP over the marker channel plus the Watcom map, which matches the LEON3 precedent.**" My recommendation matches the recorded preference.
- **The evidence a fault needs is three numbers plus a map**, exactly what the DOS runtime already prints (`tartarus_dos_runtime.c:290–296`) and already resolves via `dosFaultDiagnostic` + OMF line records (`layer2.go:175–181`, `-d1` at `:275–277`, map at `:389`). A bare lane makes the base constant, so the mapping gets *easier*.
- **No GDB in any gate.** Manual GDB (`-S -gdb tcp::1234`) can stay an out-of-band human tool; nothing in the lane should require it, and no gate should parse GDB output.
- **(speculation)** The residual gap versus GDB is watchpoints on wild writes; the canary arena (`tartarus_dos_runtime.c:23–29, 137–149`) plus a `T_DOS_FAULT:V=13 ds=/es=` print covers most of what a real-mode wild-pointer hunt needs at much lower cost.

## 5. Concrete proposal

- **Lane.** Gate id `L2-x86-bare`, arch tag `x86-16-bare`, files `arch/x86_16/crt0.asm` + `arch/x86_16/t_x86_16_runtime.c` — mirroring `L3-sparc-leon3`/`sparc32-leon3` (`layer3.go:73–74`).
- **Env mapping.** `env=freestanding` → bare lane; `env=hosted` → existing `L2-dos` (which keeps its DOS32A fallback, `layer2.go:391`). This refines the current behaviour where only `hosted+concurrent` matters (`layer2.go:52–60`) and makes the `env=freestanding` file annotations (`tartarus_dos_runtime.c:1`) true rather than aspirational.
- **crt0 responsibilities (minimal, ~200 lines asm).** `cli`; set DS=ES=SS, SS:SP = top of image-owned stack (replace `option stack=8192`, `layer2.go:393`); `cld`; zero `.bss`; init canary arena; build IVT entries 0/2/6/8/13; mask/clear IRQ0 or leave PIT free-running; init COM1; call `t_dos_user_main`; verify canaries; emit `T_DOS_EXIT:<rc>`; `out 0xF4`; `cli; hlt; jmp $`.
- **Marker channel.** COM1 0x3F8 with the existing CRLF convention (`tartarus_dos_runtime.c:63–72`), captured by `-serial stdio` (`layer2.go:169`); optionally mirror to 0xE9 under `-debugcon` for humans. Keep `T_DIFF:`/`T_DOS_EXIT:`/`T_DOS_CANARY_CORRUPT`/`T_DOS_FAULT:` byte-identical so `dosExitRe` (`layer2.go:18`), `ExtractDiffLines` (`:237`) and `ParseAssertMarker` (`:207`) are reused unchanged.
- **Exit.** Keep `-device isa-debug-exit,iobase=0xf4,iosize=0x04` (`layer2.go:168`) and codes 0x10/0x11/0x20; add 0x14 for the bare fault path; make the host read `qres.ExitCode` as a *secondary* signal so a hung serial drain no longer ends as `T-L2-DOS-TIMEOUT` (`layer2.go:185`).
- **Fault handler.** Static table printing `T_DOS_FAULT:V=<n> cs= ip= ds= es= fl=` from an 0x7C00/0x100-relative base, then 0xF4/0x14. Table shape copied from `arch/leon3/crt0.S:17–88`; keep the existing diagnostic path (`layer2.go:175–181`) so one locator serves both lanes.
- **Gate mapping.**
  - *Size (L4-size)*: keep the `wlink map=` (`layer2.go:117`); for a raw image the "linked size" is the file length — simpler, but region budgeting needs a decision since there is no ELF/MEMORY analogue to `sizes.elf` (`layer3.go:156–159, 176`).
  - *asm-hot*: unchanged — `wasm` still assembles the `.asm` variant (`layer2.go:353–387`) and `wdis` reads OMF (`STATE.md:218`); the `-dT_RT_FLAT` split (`layer2.go:369–371`) becomes optional.
  - *Site asserts*: unchanged objects (`layer2.go:346`, `include/tartarus_rt_assert.c` via `t_assert_fail` `tartarus_dos_runtime.c:156–159`).
  - *Bench*: no change — bench runs on the native GCC lane only (`STATE.md:222`); the bare cycle reader just loses 0040:006C (`cycles.asm:26, 55`).
  - *Doctor*: add `doc-x86-16-bare` next to `doc-freedos-qemu` (`doctor.go:231, 255, 338`) so image-independent breakage is distinguishable from FreeDOS-image breakage.
- **Checkpoints (M2-sized).**
  1. **B1 — probe.** `wcc -0/-2 -zl` + `wlink format raw bin` (or `system com`) → a raw floppy image QEMU boots with a ~30-line stub loader that prints one byte on COM1 and exits 0xF4/0x10; doctor probe; measured "boot-only" wall time vs FreeDOS. *Answers the size/flake claims in §2.*
  2. **B2 — crt0 + runtime.** Segment/stack/bss setup, canaries, markers, exit; shares `arch/dos/t_rt_asm.asm` conventions or gets its own; assert + diff + canary fixtures pass byte-identically to `L2-dos`.
  3. **B3 — fault handler + locator.** IVT 0/6/13 (+2/8), `T_DOS_FAULT:V=…` with CS:IP/DS/ES, map-based file:line; two negative fixtures (#DE and #UD) that must resolve, replacing the 32-bit "unlocated" hole (`layer2.go:501–505`).
  4. **B4 — gate wiring + env split.** `RunLayer2Bare`, verify/catalogue entry, `env=freestanding` routing, `sizes` wiring, new `T-L2-BARE-*` rules in `diag/rules.go`, implprofile/doc entry beside `docs/impl/l2-dos16.md:6`.
  5. **B5 — timing + policy.** PIT-only cycle reader; decide `-0` vs `-2` as a contract statement; decide whether `L2-dos` stays required (recommended) or becomes `env=hosted`-only, and rewrite the FreeDOS `keep_oracle` justification (`foreign-deps.md:22`) and the 15 s/10 KiB/s guidance (`SKILL.md:121`).

## Locked items the planner must raise with Andrew

- **This is already an Andrew-gated proposal, not a free card.** `docs/v0.4.0/STATE.md:216` is titled "Proposed, not scheduled (Andrew, 2026-12-08)" and ends "Raise with Andrew at the next plan revision, not inside CP 5.10."
- **Q34** (`questions_decisions.md:39`) currently credits the freestanding/no-OS/no-libc proof to the 64-bit RISC-V lane; adding a 16-bit bare lane changes that uniqueness claim and needs Andrew's wording.
- **Q39** (`M13.md:120`) — registers linker-placed / runtime-discovered devices; the bare crt0's COM1/PIT handling must be registered the same way, or Q39 gets an exception.
- **D4 / CP 2.4** fault-location contract (`layer2.go:176`, `t_dos_fault16.c:1–2`) — extended, not replaced; the `T_DOS_FAULT:` prefix is the compatibility hinge.
- **CP 2.10a fallback rule** (`layer2.go:450–454`) — a bare 16-bit lane has no 32-bit exit; either the rule gets a bare variant or the lane must fail honestly above 64 KB. This is the single biggest scope risk.
- **Foreign-deps classification** of FreeDOS (`foreign-deps.md:22`) and FAT tooling (`:21`), plus the shrink-only ratchet (`scripts/check-shrink-only.sh`) — dropping the FreeDOS stage changes image-budget and foreign-dep audits (`docker/image-budget.json`).
- **Timeout/budget guidance** in `skills/tartarus/SKILL.md:121` and `docs/v0.4.0/checkpoints/M4.md:136` is written in terms of "15 s with boot"; it needs bare-lane numbers before any card body can quote a budget.


## 6. Bare32 spike result (M6 close, 2026-12-09)

Andrew's ruling (2026-12-09): the CP 2.10a 16→32 escape hatch survives on bare metal as a ladder, bare16 falling back to bare32 (see "Architecture lane plan" in `docs/roadmap.md`). This spike checks the 32-bit rung. It is research, not a gate.

**Setup.** Run inside `tartarus:dev` with `docker run --rm --init --network none --cpus 2 --memory 1g --pids-limit 256 --ulimit core=1:1`, then boot with `qemu-system-i386 -M pc -m 32 -display none -no-reboot -device isa-debug-exit,iobase=0xf4,iosize=0x04 -serial stdio -kernel <elf>`. The test program has four parts:
- `boot.S` (GNU as) holds the Multiboot v1 header (magic `0x1BADB002`, flags 0, checksum), a 16 KiB stack, a `_start` that calls `kmain`, and writes the return value to port 0xF4.
- The `port_out8`/`port_in8` helpers.
- A C89 `kmain` prints one line on COM1, polling the transmit-empty bit (bounded wait).
- A linker script puts `.multiboot` first at 1 MiB.

**Results.**

| Toolchain | Build | Boot | Boot to exit |
| :- | :- | :- | :- |
| `gcc -m32 -std=c89 -pedantic -ffreestanding -fno-pic -fno-stack-protector -O2` + `ld -m elf_i386 -T link.ld` | ELF32, 292 bytes of text, 16 KiB `.bss` | prints `T_BARE32: hello from a multiboot kernel`, QEMU exit 1 (`(0 << 1) \| 1`, so `kmain` returned 0) | **80 ms** (79, 80, 80; three runs) |
| `wcc386 -zl -s -ecc` + `wlink format elf option offset=0x100000` (Multiboot header as a `const` array, `#pragma aux` port I/O) | ELF32 links, magic at file offset 0x102C (inside the first 8 KiB) | QEMU refuses: "Error while fetching elf kernel from rom" | — |

**Compared with `L2-dos`.** One FreeDOS boot plus test run takes 2.23–2.47 s of QEMU time per core slice (CP 6.12a measurements). The bare32 boot to exit takes 0.08 s, 28–31 times faster. This is whole run against whole run: the spike's work is one COM1 line, so 0.08 s is an observed lower bound for a bare32 run, not a split of boot versus work for `L2-dos`; §2's boot-versus-work estimate stays a speculation until bare16 is measured (B1).

**Why Watcom fails.** `readelf -l` shows both LOAD segments with `PhysAddr 0x00000000`: `wlink` fills in only the virtual address. QEMU's Multiboot loader places ELF segments at their physical address, so it tries to load into low memory or ROM. Two fixes to try next:
1. A post-link step that sets `p_paddr = p_vaddr`. It is a few lines of Go in the runner.
2. The Multiboot address-fields header (flag bit 16), which makes QEMU load the image by the addresses in the header and ignore the ELF layout.

Option 2 also works for a raw `wlink format raw` image.

**What the bare16 → bare32 ladder needs next.**
1. **bare32 lane (wave 1 proposal).** Use the GCC path. It needs a port-kit crt0 `.S` (this spike's `boot.S`, grown with `.bss` zeroing, canaries and a fault handler on IDT vectors 0/6/13 that prints `T_DOS_FAULT:`-style markers with EIP); a linker script with separate PHDRS for text and data (the spike's single segment drew `ld`'s RWX-segment warning); and the existing `T_DIFF:` and `T_DOS_EXIT:` marker channel on COM1. One runner function is shaped like `runLayer3LEON3`.
2. **Same compiler as the DOS lanes.** Diff-exec against dos16/dos32 is fairer with the same compiler, so this needs the Watcom `p_paddr` fix above. Until then, a wave-1 bare32 lane may be a GCC lane, with Watcom code generation still covered by dos32.
3. **bare16 (wave 2).** The B1–B5 checkpoints above. Its fallback goes to bare32 by the CP 2.10a rule (segment overflow or `__I8`/`__U8` helpers), with DOS lanes kept for hosted programs. The fallback must not change compiler (dos16 → dos32 stays Watcom today), so the Watcom bare32 build (item 2) is a prerequisite of the ladder, not of the bare32 lane itself. This spike settles §3's "no fallback unless a 32-bit bare sibling exists (PM trampoline)" risk: Multiboot under `qemu -kernel` already enters flat protected mode, so the sibling needs no trampoline.
4. **crt0 placement is the open choice.** §5 proposes `arch/x86_16/crt0.asm`, and item 1 a port-kit `boot.S`. Both are lane plumbing; whether they count as port-kit files or Tier -1 slices is the Tier -1 grill-me question in the roadmap.
5. **Cost rule.** Both lanes land as full-tier lanes ("Architecture lane plan"), so neither enters `check --fast`.

## 7. Boot measured (2026-12-23)

Three runs each in `tartarus:dev`, with the QEMU command of `L2-dos`:

| What starts | Start to exit |
| :- | :- |
| The FreeDOS image as today, with a batch file that only ends QEMU | 2.23 s |
| The same with the line `SWITCHES=/F` in `FDCONFIG.SYS` | 0.28 to 0.29 s |
| A boot sector of our own that prints one letter and ends QEMU | 0.10 to 0.11 s |

- **Boot versus work:** a core's run takes 2.23 to 2.47 s (§6), so nearly all of it is the boot. The question that waited for v0.5.1 is answered.
- **Most of the boot is a pause.** The kernel waits two seconds for the F5 and F8 keys. `SWITCHES=/F` skips that. `L2-dos` boots twice for each test program, so the line saves almost 4 s for each.
- **What is left for a bare lane:** about 0.2 s a boot, and the points of §2 that are not about speed: our own handlers for processor faults, and no FreeDOS in what we trust.

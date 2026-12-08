# Runtime markers

Marker lines are the contract between guest runtimes and host gates. A runtime prints them on its serial port or stdout/stderr; the gates parse them into diagnostics. Decision D4: every fault is located at `file:line`, so the assert marker carries both and the gates copy them into the diagnostic's `file` and `line` fields (CP 2.2).

## TARTARUS_ASSERT_FAIL

```
"TARTARUS_ASSERT_FAIL: " file ":" line ": " expr LF
```

- Printed by the one `t_assert_fail` in `include/tartarus_rt_assert.c` (CP 3.5), linked by every lane: it formats the line by hand and writes it through `t_rt_write`, then stops on `t_rt_trap`. Those two primitives are isolated assembly per lane: `arch/linux/t_rt_asm.x86_64.S` (native L4 lanes, musl; `write` to stderr, then `ud2`), `arch/linux/t_rt_asm.sparc.S` (`L3-sparc-user`; `write` via `ta 0x10`, then `unimp`), `arch/dos/t_rt_asm.asm` (COM1, then QEMU exit code `0x13`) and `arch/leon3/t_rt_asm.sparc.S` (APBUART0, then `_leon3_halt`). COM1 and APBUART0 send LF as CR LF. Hosted lanes now end on SIGILL instead of SIGABRT; gates classify by the marker, not the signal. Exported copies in `internal/export/export.go` and `internal/export/runtime_assets.go` keep the old printer until CP 13.20.
- Parsed by `gates.ParseAssertMarker` (`internal/gates/markers.go`), the one shared parser.
- Rule IDs: `T-L2-DOS-ASSERT` (`L2-dos`), `T-L3-SPARC-ASSERT` (`L3-sparc-leon3`). The hosted lanes keep their own rule (`T-L3-SPARC-RUNTIME`, the L4 gate rules) and gain the location.
- Diagnostic: `file`/`line` from the marker (slice-relative), message `assertion failed: <expr>`.

## T_DIFF

```
"T_DIFF:" tag "=" ["-"] digits LF
```

Printed by `t_emit_u32`/`t_emit_i32` in all three runtimes; collected by `ExtractDiffLines` (`internal/gates/diff.go`) and compared across architectures by `L4-diff-exec` (`T-L4-DIFF-DIVERGENCE`).

## T_DOS_CANARY_CORRUPT

```
"T_DOS_CANARY_CORRUPT" LF
```

Printed by the DOS runtime's sentinel check after `main`; consumed by `L2-dos` (`internal/gates/layer2.go`) as `T-L2-DOS-CANARY`.

## T_DOS_FAULT

```
"T_DOS_FAULT:" name " cs=" 4HEXDIG " ip=" 4HEXDIG " base=" 4HEXDIG LF
name = "DIV_BY_ZERO"
```

Printed by `t_dos_report_fault` in `arch/dos/tartarus_dos_runtime.c`, called from the INT 0 handler in `arch/dos/t_dos_fault16.c` (16-bit lane only; the 32-bit DOS/32A lane links the no-op `t_dos_fault32.c`). `base` is the load segment (PSP + 0x10), so `(cs - base) * 16 + ip` is the address in the wlink map. The runtime halts QEMU with exit code 0x12 and never returns to the faulting instruction. Consumed by `dosFaultDiagnostic` (`internal/gates/watcommap.go`) as `T-L2-DOS-FAULT` (checked before the timeout branch): function and module from the map (`option map`), `file`/`line` from the object's OMF line records (`-d1`, read with `dmpobj`). A 32-bit crash or timeout is reported with the prefix "unlocated (no fault handler in 32-bit mode)".

## T_DOS_EXIT

```
"T_DOS_EXIT:" ["-"] digits LF
```

The DOS runtime's exit code (`dosExitRe` in `layer2.go`). A missing marker is a crash: `T-L2-DOS-CRASH`.

## T_LEON3_TRAP

```
"T_LEON3_TRAP:" name " pc=0x" 8HEXDIG LF
name = "STACK_OVERFLOW" / "UNALIGNED_ACCESS" / "FP_EXCEPTION"
     / "DATA_ACCESS_FAULT" / "DIV_BY_ZERO" / "TRAP_0x" 8HEXDIG
```

Printed by `t_leon3_report_trap` in `arch/leon3/leon3_runtime.c`; consumed by `leon3TrapRe` in `internal/gates/layer3.go` as `T-L3-SPARC-TRAP` (checked before the assert marker).

## T_LEON3_EXIT

```
"T_LEON3_EXIT:" ["-"] digits LF
```

The LEON3 exit code (`leon3ExitRe` in `layer3.go`). Missing: `T-L3-SPARC-BOOT`; non-zero: `T-L3-SPARC-RUNTIME`.

## Rules every runtime follows

1. Prefixes are byte for byte, including the space after `TARTARUS_ASSERT_FAIL:`. Nothing else on the line before the marker is required, but hosts tolerate it.
2. One marker per line, terminated by `\n`. Hosts tolerate `\r\n`.
3. Line numbers are decimal `__LINE__`, positive, no sign or `0x`.
4. `file` is the compiler's `__FILE__`. It may contain `/` or `:` (`C:\src\w.c`), so hosts take the line number from the rightmost `:<digits>:` and never split on the first `:`. An empty file or a line of 0 makes the marker unparseable, and the diagnostic keeps the raw line without a location (no guessing).
5. A marker is printed only for a condition that happened, and at most one exit marker per run.

## Forward compatibility

- CP 3.5 replaced the per-runtime C printers with the shared trap-based assert above; the printed format did not change (`TestRtAssertGoldenBytes` checks the bytes through a fake `t_rt_write`).
- Builds emit `TARTARUS_ASSERT site=<hex>` with eight hexadecimal digits. The host looks up that ID in the build's `assert_sites.json` and reports the original file, line and condition. The zero ID identifies an assertion in a raw build and gives no source location. Legacy `TARTARUS_ASSERT_FAIL: <file>:<line>: <expr>` carries its location directly.
- `TestRuntimesKeepMarker` (`internal/gates/markers_test.go`) fails if the shared printer or an exported copy drops the `TARTARUS_ASSERT_FAIL: ` prefix, if a guest runtime defines its own `t_assert_fail` again, or the LEON3/DOS runtimes drop `T_LEON3_TRAP:` / `T_DOS_CANARY_CORRUPT` / `T_DOS_FAULT:`.

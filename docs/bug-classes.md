# Bug classes and their catchers

<!-- Generated from docs/bug-classes.json by scripts/plan-coherence.sh --write-md; do not edit. -->

Every known bug class, the gates and lanes that catch it and the release each lands in (CP 8.21g). The rule: every class has a catcher in or before **v0.4.1**, or an exception Andrew has ruled on; `scripts/plan-coherence.sh` checks it, with the placement rules (one home per item, no superseded citation, no dependency landing before its catcher). Ids, facts and own words only.

Counts: 131 classes, 209 items, 81 decisions, 4 risks; 3 classes are ruled exceptions.

## Axes

| Axis | What it contorts |
| :- | :- |
| byte-width | the width of char, int, long and size_t |
| int-repr | how integers are represented: sign scheme, padding bits, char signedness |
| pointer | pointer shape and provenance: width, capability, null representation, word addressing |
| endian | byte order of multi-byte types |
| align | what misaligned access does, and padding |
| ordering | memory ordering between threads |
| eval-order | unspecified evaluation order |
| float | floating-point format, evaluation width and environment |
| abi | calling convention, symbols, stack and start-up |
| memspace | address spaces and memory size |
| os-seam | the boundary with the operating system |
| toolchain | compiler lineage, optimiser and host |
| charset | the execution character set |
| limits | C89 translation limits |
| timing | secret-dependent timing |
| ub-core | core undefined behaviour on any machine |
| resource | resource exhaustion |
| harness | Tartarus's own checks: a verdict that is wrong or missing |
| trust | the border to a less trusted side: its data, its pointers and what it may see |
| source | what the text says against what its author meant |

## byte-width

| Class | Definition | Catchers (release) | Also proposed | Exception | Needed by |
| :- | :- | :- | :- | :- | :- |
| `BYTE-32` | code assumes an 8-bit byte where CHAR_BIT is 32 and char is as wide as int | `lane:c3x` (v0.4.1): executes every slice with CHAR_BIT 32; `lane:sharc` (v0.4.1): 32-bit bytes with IEEE single floats; `rule:byte-width-lint` (v0.4.1): flags unmasked byte arithmetic; `lane:kampe` (v0.4.1): a Kampe machine profile executes it |  |  | `pilot:msvcrt` (v0.5.0) |
| `BYTE-16` | code assumes an 8-bit byte where CHAR_BIT is 16 (char and int both 16 bits) | `lane:c28x` (v0.4.1): C28x executes 16-bit bytes; `rule:byte-width-lint` (v0.4.1): flags unmasked byte arithmetic; `lane:kampe` (v0.4.1): a Kampe machine profile executes it |  |  |  |
| `BYTE-ODD` | code assumes a power-of-two byte (CHAR_BIT 9, 24 or 36) | `lane:kampe` (v0.4.1): a Kampe machine profile executes it; `horkos:symbolic-model` (v0.5.0): proved for every legal machine shape |  |  | `pilot:msvcrt` (v0.5.0) |
| `BYTE-MASK` | an 8-bit wrap is relied on without an explicit 0xFF mask | `rule:byte-width-lint` (v0.4.1): flags the unmasked wrap; `lane:c3x` (v0.4.1): executes it with 32-bit chars |  |  |  |
| `INT-16` | int or size_t assumed wider than 16 bits | `lane:dos16` (v0.4.0): 16-bit int; `lane:L3-avr` (v0.4.1): 16-bit int and size_t; `gate:dos-model-matrix` (v0.4.1): 16-bit size_t in the small models |  |  |  |
| `INT-LLP64` | long assumed as wide as a pointer | `lane:win-llp64-mingw` (v0.4.0): 32-bit long, 64-bit pointers; `lane:win-llp64-clang-cl` (v0.4.0): same with clang-cl |  |  |  |
| `INT-NOEXACT` | an exact-width 32-bit (or 16-bit) integer type is assumed to exist | `lane:kampe` (v0.4.1): a Kampe machine profile executes it; `types:min-width` (v0.4.1): makes Tier 0 buildable without exact types; `horkos:symbolic-model` (v0.5.0): proved for every legal machine shape |  |  | `pilot:msvcrt` (v0.5.0) |

## int-repr

| Class | Definition | Catchers (release) | Also proposed | Exception | Needed by |
| :- | :- | :- | :- | :- | :- |
| `INT-MINRANGE` | int or long assumed to hold more than its minimum C89 range | `lane:dos16` (v0.4.0): int at 16 bits; `lane:i386-gcc` (v0.4.0): long at 32 bits; `lane:win-llp64-mingw` (v0.4.0): long at 32 bits on a 64-bit CPU; `horkos:symbolic-model` (v0.5.0): proved for every legal machine shape |  |  |  |
| `INT-ONES` | two's complement assumed (ones' complement and sign-magnitude are legal C89) | `lane:kampe` (v0.4.1): a Kampe machine profile executes it; `rule:repr-reliance` (v0.4.1): no bitwise operations on possibly negative signed values; `horkos:symbolic-model` (v0.5.0): proved for every legal machine shape |  |  | `pilot:msvcrt` (v0.5.0) |
| `INT-PAD` | integer types assumed to have no padding bits or trap representations | `lane:kampe` (v0.4.1): a Kampe machine profile executes it; `rule:repr-reliance` (v0.4.1): no reads of an object's bytes outside a plain copy |  |  | `pilot:msvcrt` (v0.5.0) |
| `CHAR-SIGN` | plain char signedness assumed | `lane:dos16` (v0.4.0): unsigned plain char (Open Watcom); `lane:dos32` (v0.4.0): unsigned plain char; `gate:L4-unsigned-char` (v0.4.1): -funsigned-char build and diff-exec on x86_64; `lane:L3-aarch64-user` (v0.4.1): unsigned plain char, on a 64-bit machine |  |  |  |
| `INT-NARROW` | a conversion loses value or changes sign | `gate:L1-gcc` (v0.4.0): -Wconversion, -Wsign-conversion; `gate:L1-clang` (v0.4.0): -Wconversion, -Wsign-conversion |  |  |  |
| `INT-WRAP` | unsigned arithmetic wraps where it was not meant to | `gate:L4-asan-ubsan` (v0.4.0): unsigned-integer-overflow; `gate:L5-cbmc` (v0.4.0): --unsigned-overflow-check |  |  |  |

## pointer

| Class | Definition | Catchers (release) | Also proposed | Exception | Needed by |
| :- | :- | :- | :- | :- | :- |
| `PTR-CAP` | a pointer assumed no wider than size_t or long, or free of bounds | `lane:cheriot` (v0.4.1): 64-bit capability over a 32-bit address; `lane:morello` (v0.4.1): 128-bit capability over a 64-bit address |  |  | `pilot:msvcrt` (v0.5.0) |
| `PTR-PROV` | a pointer rebuilt from an integer (provenance laundered) | `rule:T-MISRA-11.4` (v0.4.0): pointer/integer conversion banned; `lane:cheriot` (v0.4.1): the rebuilt pointer has no tag and traps; `lane:morello` (v0.4.1): same at 64 bits |  |  | `pilot:msvcrt` (v0.5.0) |
| `PTR-BYTECOPY` | a pointer copied byte by byte and then used | `lane:cheriot` (v0.4.1): the byte copy loses the tag and traps; `lane:morello` (v0.4.1): same at 64 bits |  |  | `pilot:msvcrt` (v0.5.0) |
| `PTR-NULLREP` | a null pointer assumed all-bits-zero (memset or calloc of pointer fields) | `rule:T-L1-MEMSET-NONZERO-REP` (v0.4.1): static ban on zero-filling aggregates with pointer or float fields; `lane:kampe` (v0.4.1): a Kampe machine profile executes it |  |  | `pilot:msvcrt` (v0.5.0) |
| `PTR-16` | data pointers assumed wider than 16 bits | `gate:dos-model-matrix` (v0.4.1): Open Watcom small and medium models: 16-bit near data pointers; `lane:L3-avr` (v0.4.1): 16-bit pointers |  |  |  |
| `PTR-FNWIDTH` | function and data pointers assumed to have the same width | `gate:dos-model-matrix` (v0.4.1): medium and compact models make them differ |  |  |  |
| `OBJ-64K` | objects assumed addressable beyond 64 KiB, or size_t as wide as a pointer | `gate:dos-model-matrix` (v0.4.1): compact, large and huge models |  |  |  |
| `PTR-FUNCDESC` | a function pointer assumed to be a code address (function descriptors) | `rule:T-M25-R11-1` (v0.4.0): no conversion between a function pointer and another type; `card:8.23` (v0.4.0): Rule 11.1: no function pointer conversions; `lane:ppc64be` (v0.4.1): ELFv1 descriptors executed |  |  |  |
| `PTR-CMP` | pointers to different objects compared or subtracted | `rule:T-M25-R18-3` (v0.4.0): relational comparison across objects refused; `rule:T-M25-R18-2` (v0.4.0): subtraction across arrays refused; `lane:kampe` (v0.4.1): a Kampe machine profile executes it |  |  |  |
| `PTR-WORDADDR` | char pointers assumed to share the representation of word pointers | `lane:kampe` (v0.4.1): a Kampe machine profile executes it |  |  |  |
| `PTR-CAP-RVY` | behaviour specific to the unratified RISC-V CHERI standard's encoding | none |  | `cp821g-P6a`: the CHERI ruling takes frozen specifications only; CHERIoT and Morello cover capability semantics; reopens when the RISC-V CHERI standard is ratified |  |

## endian

| Class | Definition | Catchers (release) | Also proposed | Exception | Needed by |
| :- | :- | :- | :- | :- | :- |
| `END-BE32` | little-endian byte order assumed (32-bit) | `lane:leon3-bare` (v0.4.0): big-endian SPARC V8; `lane:sparc-user` (v0.4.0): big-endian SPARC V8 user mode |  |  |  |
| `END-BE64` | little-endian byte order assumed (64-bit) | `lane:sparc64-user` (v0.4.0): big-endian SPARC V9, LP64; `lane:ppc64be` (v0.4.1): big-endian POWER, LP64 |  |  |  |
| `END-MIDDLE` | multi-byte types assumed little- or big-endian (middle-endian is legal) | `lane:kampe` (v0.4.1): a Kampe machine profile executes it; `rule:repr-reliance` (v0.4.1): no reads of an object's bytes outside a plain copy |  |  |  |

## align

| Class | Definition | Catchers (release) | Also proposed | Exception | Needed by |
| :- | :- | :- | :- | :- | :- |
| `ALIGN-TRAP` | misaligned access assumed to work | `lane:leon3-bare` (v0.4.0): traps on misaligned access; `lane:sparc-user` (v0.4.0): traps; `card:12.19` (v0.4.0): Cortex-M0 strict alignment |  |  |  |
| `ALIGN-SILENT` | misaligned access that silently returns wrong data (ARMv5 rotate) | `lane:armv5` (v0.4.1): executes the rotate; `lane:leon3-bare` (v0.4.0): the same access traps here; `gate:L4-asan-ubsan` (v0.4.0): UBSan alignment check on every executed path |  |  |  |
| `STRUCT-PAD` | the bytes of a structure that belong to no member (gaps, the end behind the last member, the unused end of a union) are compared, hashed, stored or sent | `rule:T-L1-NO-MEMCMP-STRUCT` (v0.4.0): no memcmp on structs; `card:9.17` (v0.4.0): T-L1-PADDING-LEAK; `rule:T-L1-PADDING-LEAK` (v0.4.0): each object is followed to a call, a view, a loop over its bytes or a buffer of the caller |  |  |  |

## ordering

| Class | Definition | Catchers (release) | Also proposed | Exception | Needed by |
| :- | :- | :- | :- | :- | :- |
| `ORD-WEAK` | sequentially consistent or TSO ordering assumed (ARM, RISC-V) | `lane:litmus` (v0.4.1): litmus tests against the ARMv8 and RVWMO models; `gate:L4-weak-order` (v0.4.1): runs the cores' own code with every old value that the rules allow; `card:9.6` (v0.4.0): static atomic-ordering rules |  |  |  |
| `ORD-NMCA` | multi-copy atomicity assumed (POWER, IRIW) | `lane:litmus` (v0.4.1): litmus tests against the POWER model; `gate:L4-weak-order` (v0.4.1): runs the cores' own code with every old value that the rules allow |  |  |  |
| `ORD-RACE` | data race | `gate:L4-tsan` (v0.4.0): ThreadSanitizer |  |  |  |
| `ORD-DEADLOCK` | threads wait for each other's locks for ever, or one thread for a lock it holds | `rule:T-L1-CONCURRENT-LOCK` (v0.4.0): one lock taken twice, or two in two orders, in one file; `rule:T-L1-LOCK-ORDER` (v0.4.0): mutexes: a cycle in the order in which the files of a slice take them; `card:9.23` (v0.4.0): spinlocks: the same rule, and one lock taken twice |  |  |  |
| `ORD-REENTRANT` | a function keeps a result, a place or a setting where its caller cannot see it, so a second call, from a callback, another thread or an interrupt, changes what the first caller still works with | `rule:T-L1-NONREENTRANT` (v0.4.0): a table of the system's functions, and static memory followed to where it is handed out; `card:9.23` (v0.4.0): an interrupt handler calls none of them |  |  |  |
| `ORD-SPIN-BLOCK` | code that holds a spinlock sleeps, waits or does I/O, so every other thread spins | `card:9.23` (v0.4.0): a blocking call reachable while a spinlock is held |  |  |  |

## eval-order

| Class | Definition | Catchers (release) | Also proposed | Exception | Needed by |
| :- | :- | :- | :- | :- | :- |
| `EVAL-ORDER` | a result depends on an unspecified evaluation order | `rule:T-M25-R13-2` (v0.4.0): an expression whose operands write and read the same object; `card:8.32` (v0.4.0): Rule 13.2 with dynamic evidence; `lane:kampe` (v0.4.1): a Kampe machine profile executes it; `gate:L4-eval-order-diff` (v0.4.1): the interpreter flags read/write conflicts between unordered operands, naming the expression |  |  |  |

## float

| Class | Definition | Catchers (release) | Also proposed | Exception | Needed by |
| :- | :- | :- | :- | :- | :- |
| `FLT-X87` | results assume no excess precision (FLT_EVAL_METHOD 2, double rounding) | `lane:dos16` (v0.4.0): x87 evaluation; `lane:dos32` (v0.4.0): x87 evaluation; `gate:L4-fp-modes` (v0.4.1): i386 -mfpmath=387 rerun |  |  |  |
| `FLT-NONIEEE` | IEEE 754 formats assumed | `lane:c3x` (v0.4.1): TI's own float format |  |  |  |
| `FLT-DBL32` | double assumed wider than binary32 | `lane:L3-avr` (v0.4.1): avr-gcc's 32-bit double |  |  |  |
| `FLT-FTZ` | subnormals assumed present | `lane:c3x` (v0.4.1): a float format with no subnormals (B14) |  |  |  |
| `FLT-FMA` | results depend on whether a*b+c is contracted | `rule:T-L4-ASM-FUSED-OP` (v0.4.0): no fused instruction in the machine code; `flag:fp-contract-off` (v0.4.0): contraction off on every lane, recorded in the profile |  |  |  |
| `FLT-ROUND` | round-to-nearest assumed | `gate:L4-fp-modes` (v0.4.1): all four rounding modes |  |  |  |
| `FLT-TRAP` | floating-point traps assumed off | `gate:L4-fp-modes` (v0.4.1): one run with the traps for invalid, divide-by-zero and overflow on |  |  |  |
| `FLT-LDBL-DD` | long double assumed IEEE (IBM double-double) | `rule:no-long-double` (v0.4.1): Tier 0 uses no long double; `lane:ppc64be` (v0.4.1): double-double executed |  |  |  |
| `FLT-TOINT` | a float converted to an integer type out of range | `gate:L4-asan-ubsan` (v0.4.0): float-cast-overflow on executed paths; `lib:total-numeric` (v0.4.1): checked float-to-integer conversion |  |  |  |
| `FLT-EXACT` | floats are compared as if equal values had equal bits, or as if nothing had been rounded | `rule:T-L1-FLOAT-EQ` (v0.4.0): == and != on floating-point values; `rule:repr-reliance` (v0.4.1): a float compared through its bytes |  |  |  |

## abi

| Class | Definition | Catchers (release) | Also proposed | Exception | Needed by |
| :- | :- | :- | :- | :- | :- |
| `ABI-ASM` | hand assembly breaks the calling convention or clobbers state | `gate:L4-asm-check` (v0.4.0): assembly checks; `gate:L1-asm-isolation` (v0.4.0): isolated .S only; `gate:L4-diff-exec` (v0.4.0): outputs equal across lanes; `card:9.14` (v0.4.0): generated register-clobber test per ABI row |  |  |  |
| `ABI-SYMNAME` | assembly symbols assume one name decoration | `lane:dos16` (v0.4.0): Watcom trailing underscore; `lane:win-llp64-mingw` (v0.4.0): PE/COFF names; `check:macho-static` (v0.4.1): Mach-O leading underscore |  |  |  |
| `ABI-REGWIN` | flat register file assumed (register windows) | `lane:leon3-bare` (v0.4.0): SPARC register windows; `lane:sparc64-user` (v0.4.0): SPARC V9 windows; `card:9.14` (v0.4.0): SPARC window-flush row in the ABI table, clobber test on SPARC |  |  |  |
| `ABI-RESERVEDREG` | hand assembly uses a register the platform reserves (x18 on Apple and Windows arm64) | `check:macho-static` (v0.4.1): no x18 in arm64 assembly |  |  |  |
| `ABI-LANDING` | an assembly function reached through a pointer has no landing mark (endbr64, bti c) | `rule:T-L4-ASM-LANDING` (v0.4.0): the first instruction of every global x86_64 function; `card:9.14` (v0.4.0): L4-asm-check reads the first instruction of every global x86_64 function; `lane:L3-aarch64-user` (v0.4.1): its tests run under qemu-aarch64 -cpu max, which stops a pointer call to an unmarked function |  |  |  |
| `ABI-MIXEDCOMP` | a caller and callee built by different compilers disagree on the ABI (narrow-argument extension, struct return, double alignment, long double width) | `gate:mixed-link` (v0.4.1): cross-linked builds, outputs diffed |  |  | `pilot:msvcrt` (v0.5.0) |
| `ABI-STACK` | stack depth exceeds the target's stack | `rule:T-L1-STACK-CALLGRAPH` (v0.4.0): the deepest chain of calls against each budget; `rule:T-L1-STACK-FRAME` (v0.4.0): frame size cap; `card:9.10` (v0.4.0): cumulative call graph; `rule:T-L1-NO-RECURSION` (v0.4.0): no recursion; `card:arch-facts` (v0.4.1): bound against each lane real stack from the memory-map table; LEON3 guard region |  |  |  |
| `ABI-STACKUP` | the stack assumed to grow towards lower addresses | `lane:c3x` (v0.4.1): its stack grows upwards; a planned overflow must be caught; `lane:c28x` (v0.4.1): the same, for those who opt in |  |  |  |
| `TRAP-BEFORE-INIT` | a trap handler runs before static storage is initialised | `rule:port-kit-startup` (v0.4.1): port-kit startup rule, checked per lane; `card:arch-facts` (v0.4.1): trap order as a startup-generator invariant, generated self-test per lane |  |  |  |
| `KERNEL-FLOAT` | floating point used in kernel context | `rule:T-L1-KERNEL-NO-FLOAT` (v0.4.0): kernel slices use no float |  |  |  |

## memspace

| Class | Definition | Catchers (release) | Also proposed | Exception | Needed by |
| :- | :- | :- | :- | :- | :- |
| `MEM-HARVARD` | constant data assumed in the data address space | none |  | `cp821g-P6a`: constants stay in RAM (MCU ruling b); Ambrosia makes memory spaces part of its type system |  |
| `MEM-OFFLINE` | code or constants used while the memory that holds them is switched off | `rule:reach-offline` (v0.4.1): what an interrupt handler reaches lies in memory that stays on; `lane:L3-riscv32-bare` (v0.4.1): runs a handler while its flash is being written |  |  |  |
| `MEM-TINY` | more RAM or a larger segment assumed than the target has | `lane:dos16` (v0.4.0): 64 KiB segments; `lane:L3-avr` (v0.4.1): a few KiB of SRAM; `gate:L4-size` (v0.4.0): size budget per lane; `rule:T-L1-NO-MALLOC` (v0.4.0): no heap in Tier 0 |  |  |  |
| `MEM-SPACE-MIX` | an address from one memory (physical, a user program's, a device's) used as if it belonged to another | `rule:address-kinds` (v0.4.1): each kind of address has a C type of its own, and only declared places convert |  |  |  |
| `MEM-LOCALSTORE` | one flat memory assumed (local store with explicit transfers, Cell SPU) | none |  | `cp821g-P6a`: Tier 0 keeps one flat memory; Ambrosia makes memory spaces part of its type system |  |

## os-seam

| Class | Definition | Catchers (release) | Also proposed | Exception | Needed by |
| :- | :- | :- | :- | :- | :- |
| `OS-SYSCALL` | system-call ABI differences per kernel | `gate:L3-kernel` (v0.4.0): real kernels on i386, sparc and sparc64; `lane:bsd-exec` (v0.4.1): OpenBSD stops a system call made outside the C library; Linux numbers fail on every BSD |  |  |  |
| `OS-STACKMEM` | a stack placed in ordinary memory (OpenBSD accepts only memory marked as a stack) | `lane:bsd-exec` (v0.4.1): t_ctx on OpenBSD |  |  |  |
| `OS-ONECPU` | a thread waits in a loop without giving the processor away, as if every machine had two | `lane:bsd-exec` (v0.4.1): one run with a single processor and a time limit |  |  |  |
| `OS-WIN-CRT` | Windows imports beyond kernel32 and msvcrt | `card:12.8` (v0.4.0): PE import check under Wine; `card:12.13` (v0.4.0): native Windows |  |  | `pilot:msvcrt` (v0.5.0) |
| `OS-FAULTS` | system calls assumed to succeed whole (EINTR, short reads and writes, ENOSPC, EAGAIN) | `gate:hostile-os-seam` (v0.4.1): every call fails once, short I/O |  |  | `pilot:msvcrt` (v0.5.0) |
| `OS-Y2038` | a 32-bit time_t or a monotonic clock assumed | `gate:hostile-os-seam` (v0.4.1): a clock past 2038 and one going backwards |  |  |  |
| `OS-MACOS` | Linux and Windows assumed to be the only hosts (Mach-O, libSystem-only system calls, signing) | `lane:darling` (v0.4.1): executes the shipped Mach-O artefact and libSystem backend; `check:macho-static` (v0.4.1): imports, system calls, signature; `kampe:os-side` (v0.4.1): macOS-like personality |  |  |  |
| `OS-FSNAMES` | file names assumed case-sensitive and unrestricted (case-insensitive, reserved names, 8.3, path limits) | `kampe:os-side` (v0.4.1): macOS-, Windows- and DOS-like name rules; `card:12.8` (v0.4.0): Wine's case-insensitive names |  |  | `pilot:msvcrt` (v0.5.0) |
| `OS-PAGESIZE` | a 4096-byte page assumed | `kampe:os-side` (v0.4.1): 16 KiB and 64 KiB pages |  |  |  |
| `OS-TEXTMODE` | LF line ends assumed for text I/O (CRLF translation) | `kampe:os-side` (v0.4.1): CRLF personalities |  |  | `pilot:msvcrt` (v0.5.0) |
| `OS-TEXT` | a file name, an argument or an environment value given to the system in another encoding than it reads | `card:12.9` (v0.4.0): UTF-8 inside, the wide functions of Windows at the edge, and a name that cannot be converted exactly is refused |  |  |  |

## toolchain

| Class | Definition | Catchers (release) | Also proposed | Exception | Needed by |
| :- | :- | :- | :- | :- | :- |
| `TC-LINEAGE` | a construct every GCC, Clang and Open Watcom accepts beyond C89, or a behaviour they share by accident | `gate:L1-gcc` (v0.4.0): strict C89 compile; `gate:L1-clang` (v0.4.0): strict C89 compile; `lane:tinycc` (v0.4.1): a fourth lineage executes every slice |  |  |  |
| `TC-UBOPT` | the optimiser exploits undefined behaviour | `gate:L4-gcc-O2` (v0.4.0): optimised build; `gate:L4-clang-O2` (v0.4.0): optimised build; `gate:L4-asan-ubsan` (v0.4.0): UB on executed paths; `gate:L5-cbmc` (v0.4.0): all inputs |  |  |  |
| `TC-OPTEQUIV` | behaviour changes between optimisation levels | `gate:L4-diff-exec` (v0.4.0): gcc -O2, clang -O2 and the other lanes give equal outputs; the -O0 runs are compared from CP 12.22 on (not today) |  |  |  |
| `TC-HOSTENV` | a verdict depends on the host (locale, time zone, paths, directory order, CPU count) | `check:reproducible-build` (v0.4.0): reproducible builds; `gate:repro-contortion` (v0.4.1): verdicts bit-identical across host settings |  |  |  |
| `LINK-MISMATCH` | two places disagree about the type of one function or object: a pointer to it has another type, or a file declares it on its own | `gate:L1-clang` (v0.4.0): warnings as errors; `gate:L1-gcc` (v0.4.0): warnings as errors; `rule:T-M25-R11-1` (v0.4.0): a function pointer of another type, C89 to C17 |  |  |  |
| `NAME-OWNED` | a program defines, removes or declares a name that belongs to the compiler or to the C library | `rule:T-M25-R5-10` (v0.4.0): a declaration, C89 to C17; `rule:T-M25-R20-15` (v0.4.0): #define and #undef, C89 to C17; `rule:T-L1-NO-FN-MACRO` (v0.4.0): #undef, every tier; `gate:L1-gcc` (v0.4.0): warnings as errors |  |  |  |
| `LIB-VARIES` | a library function is relied on where C libraries differ in its result or its failure | `rule:T-L1-BANNED-LIBC` (v0.4.0): atoi, strtok, qsort, rand and their like |  |  |  |

## charset

| Class | Definition | Catchers (release) | Also proposed | Exception | Needed by |
| :- | :- | :- | :- | :- | :- |
| `CS-EBCDIC` | an ASCII execution character set assumed | `kampe:charset` (v0.4.1): literals re-encoded to EBCDIC, output compared after converting back |  |  |  |
| `TEXT-HIDDEN` | source text that shows as nothing, or in another order or on another line than the compiler reads it (direction controls, invisible characters, control characters, line separators) | `rule:T-L1-UNICODE-BIDI` (v0.4.0): every character of every C, C++ and assembly text of a slice, from the Unicode properties Bidi_Control and Default_Ignorable_Code_Point and the controls; `card:9.15` (v0.4.0): fixture 165 and the passing twin testdata/bidi_ok |  |  |  |
| `TEXT-ENCODING` | source bytes that are no UTF-8, so each editor and compiler guesses another character | `rule:T-L1-TEXT-UTF8` (v0.4.0): the same search decodes every character; fixture 166 |  |  |  |
| `TEXT-LOOKALIKE` | two names, numbers or signs that look the same and are different characters | `rule:T-L1-TEXT-ASCII` (v0.4.0): only ASCII outside comments and quoted text; fixture 167. Letters inside a string, and names behind a comment sign in assembly: docs/v0.4.1/details.md, Gates, rows 23 and 28 |  |  |  |
| `TEXT-UNCHECKED` | bytes from outside taken for valid text without a check, so a second spelling of a character passes a filter | `lib:utf8` (v0.4.1): reports the first mistake of a text; compared with an independent decoder over every code point and every ill-formed form; `rule:text-kinds` (v0.4.1): only the check makes checked text out of raw bytes |  |  |  |
| `TEXT-SPLIT` | a character cut in the middle: at a length limit, at the end of a chunk, or between the two units of a UTF-16 pair | `gate:text-contortion` (v0.4.1): characters of every length moved through every limit and chunk border; the output is still valid text or an error; `lib:utf8` (v0.4.1): cuts only between characters and carries one over a border |  |  |  |
| `TEXT-UNIT` | one unit taken for one character: a byte of UTF-8, a UTF-16 unit, or a wchar_t thought to have 16 or 32 bits | `rule:text-kinds` (v0.4.1): no wchar_t and no wide literal in Tier 0; a UTF-16 unit has a type of its own, and <ctype.h> takes no byte of a checked text |  |  |  |
| `TEXT-MARK` | the byte order of UTF-16 text assumed, or the mark at the start of a text read as its first character | `lib:utf8` (v0.4.1): the caller names the byte order, and the check reports a mark at the start; `gate:text-contortion` (v0.4.1): outside text that starts with U+FEFF |  |  |  |
| `TEXT-NUL` | a zero byte inside a counted text that ends it for one reader and not for another | `rule:text-kinds` (v0.4.1): a counted text becomes a C string only in a conversion that refuses a zero byte; `gate:text-contortion` (v0.4.1): a zero byte in the middle of every outside text |  |  |  |
| `TEXT-CONTROL` | control characters from outside reach a terminal or a log and move the cursor, hide a line or forge one | `rule:text-kinds` (v0.4.1): a function that writes to a terminal or a log takes text whose control characters were made visible; `gate:text-contortion` (v0.4.1): control characters in every outside text |  |  |  |

## limits

| Class | Definition | Catchers (release) | Also proposed | Exception | Needed by |
| :- | :- | :- | :- | :- | :- |
| `LIM-C89` | identifiers, literals or nesting beyond C89's 31/509/15 limits | `rule:T-MISRA-5.1` (v0.4.0): 31 significant characters; `card:8.28` (v0.4.0): Rule 5.1 fixture; `rule:c89-limits` (v0.4.1): 509 and 15 |  |  |  |
| `LIM-EXT6` | external names distinct beyond 6 case-insensitive characters | `kampe:ext6` (v0.4.1): a generated 6-character map, proven to link |  |  |  |

## timing

| Class | Definition | Catchers (release) | Also proposed | Exception | Needed by |
| :- | :- | :- | :- | :- | :- |
| `TIME-CT` | secret-dependent branch or index | `gate:constant-time` (v0.4.1): constant-time gate |  |  |  |

## ub-core

| Class | Definition | Catchers (release) | Also proposed | Exception | Needed by |
| :- | :- | :- | :- | :- | :- |
| `UB-SIGNED-OVF` | signed overflow | `gate:L4-asan-ubsan` (v0.4.0): UBSan; `gate:L5-cbmc` (v0.4.0): --signed-overflow-check; `rule:T-L1-DIV-INT-MIN` (v0.4.0): -n, abs, div and n * -1 of the smallest number, in C23, in C++ and behind a pointer too |  |  |  |
| `UB-SHIFT` | shift by the width or more, or by a negative count | `gate:L4-asan-ubsan` (v0.4.0): UBSan; `lib:total-numeric` (v0.4.1): total shifts |  |  |  |
| `UB-UNINIT` | read of uninitialised storage | `gate:L4-msan` (v0.4.0): MemorySanitizer; `rule:T-MISRA-9.1` (v0.4.0): read before set; `gate:poison-fill` (v0.4.1): poison-fill diff-exec on every lane |  |  |  |
| `UB-TEMPORAL` | use after free or after the object's lifetime | `gate:L4-asan-ubsan` (v0.4.0): AddressSanitizer; `rule:T-L1-NO-MALLOC` (v0.4.0): no heap in Tier 0 |  |  |  |
| `UB-UNSEQ` | a scalar modified twice, or modified and read for another purpose, between sequence points | `card:8.32` (v0.4.0): Rule 13.2 static detector; `gate:L4-eval-order-diff` (v0.4.1): the interpreter tracks accesses between sequence points |  |  |  |
| `UB-ALIAS` | access through an incompatible type (effective type) | `gate:L4-tysan` (v0.4.0): TypeSanitizer |  |  |  |
| `UB-OOB` | out-of-bounds access | `gate:L4-asan-ubsan` (v0.4.0): AddressSanitizer; `gate:L5-cbmc` (v0.4.0): --bounds-check, --pointer-check; `lane:cheriot` (v0.4.1): bounds trap |  |  | `pilot:msvcrt` (v0.5.0) |
| `UB-SUBOBJECT` | a pointer to one member or one row of an object is used to reach the part beside it: inside the same memory, so no tool sees a wrong address | `rule:member-bounds` (v0.4.1): the size of the member against the count that goes with its address |  |  |  |
| `UB-DIV0` | division by zero, or INT_MIN / -1 | `gate:L5-cbmc` (v0.4.0): --div-by-zero-check; `card:9.19` (v0.4.0): T-L1-DIV-INT-MIN; `rule:T-L1-DIV-INT-MIN` (v0.4.0): the smallest number divided by -1, in C23, in C++ and behind a pointer too, where no proof is made; `lib:total-numeric` (v0.4.1): checked division |  |  |  |
| `UB-NULL` | a null pointer is dereferenced, or a null result is used unchecked | `gate:L4-asan-ubsan` (v0.4.0): UBSan and the fault report; `gate:L5-cbmc` (v0.4.0): --pointer-check |  |  |  |
| `UB-OVERLAP` | an object is copied or assigned onto an overlapping object | `card:8.34` (v0.4.0): static overlap rule plus CBMC evidence |  |  |  |
| `UB-QUALIFIER` | an object that is const or volatile, or a string literal, is used through a pointer that dropped the qualifier | `gate:L1-clang` (v0.4.0): -Wcast-qual, -Wwrite-strings; `gate:L1-gcc` (v0.4.0): -Wcast-qual, -Wwrite-strings; `gate:L1-cppcheck-misra` (v0.4.0): Rules 7.4 and 11.8, not in C23 |  |  |  |

## resource

| Class | Definition | Catchers (release) | Also proposed | Exception | Needed by |
| :- | :- | :- | :- | :- | :- |
| `RES-EXHAUST` | resources assumed available | `rule:T-L1-NO-MALLOC` (v0.4.0): no heap in Tier 0; `gate:hostile-os-seam` (v0.4.1): ENOSPC and allocation failure from the OS |  |  |  |
| `RES-HANDLE-LEAK` | an OS handle is still open when its program ends | `card:8.21a` (v0.4.0): t_os_halt marker on every executed lane, L5 balance on the posix backend, Dir 4.13 lint |  |  |  |
| `RES-PAIR-MEM` | something that was taken (a lock, a page pin, a pool record, an arena mark, a thread) is not given back on some path, or its handle is overwritten while it is still open | `card:mem-resource-pairs` (v0.4.0): Dir 4.13 lint on every declared pair; `horkos:resource-contracts` (v0.5.0): per-function proof of each declared pair |  |  | `pilot:msvcrt` (v0.5.0) |
| `RES-SECRET-WIPE` | a secret is left in memory on some exit path, or its wipe is optimised away | `card:9.21` (v0.4.0): T-L1-SECRET-WIPE |  |  |  |
| `RES-WORK-GROWTH` | chosen input makes the work grow far faster than its size (colliding map keys, worst-case sort) | `gate:work-growth` (v0.4.1): counted work against a declared bound |  |  |  |
| `STATE-PARTIAL` | a failed call leaves caller-visible state half-updated | `gate:state-on-failure` (v0.4.1): each failure path checked by test and CBMC |  |  |  |
| `STATE-ORDER` | calls made in the wrong order: use before init, use after close, close twice | `card:mem-resource-pairs` (v0.4.0): given back twice, or used after it was given back, for every declared pair; `gate:call-order` (v0.4.1): each forbidden order must be refused |  |  |  |
| `ERR-SILENT` | a failure that nobody sees: the status that reports it is thrown away, or overwritten before anything reads it | `rule:T-M25-R17-7` (v0.4.0): a result thrown away without a cast to void, C89 to C17; `rule:T-L1-RESULT-IGNORED` (v0.4.0): the same in C23; `gate:L1-clang-tidy` (v0.4.0): a status that is stored and never read |  |  |  |

## harness

| Class | Definition | Catchers (release) | Also proposed | Exception | Needed by |
| :- | :- | :- | :- | :- | :- |
| `HARN-LAYERSKIP` | a check silently skips a whole layer | `test:selection-golden` (v0.4.0): frozen gate selection; `test:e2e-gate-counts` (v0.4.0): gate counts per run in E2E; `audit:gcs-missing-evidence` (v0.4.0): tartarus audit: missing gate evidence; `audit:mode-aware` (v0.4.1): per run: the audit samples the layers the run's mode executes |  |  | `pilot:msvcrt` (v0.5.0) |
| `HARN-VACUOUS` | a proof or test passes vacuously (unreachable site, killed prover, empty test) | `gate:L0-amend-nonvacuous` (v0.4.0): vacuous amendments refused; `gate:L4-negprobe` (v0.4.0): negative probes; `gate:vacuity` (v0.4.1): unreachable sites report not_checked |  |  |  |
| `HARN-CACHE` | a cached verdict is replayed for changed inputs | `audit:T-CACHE-AUDIT` (v0.4.0): sampled re-runs of reuse decisions |  |  |  |
| `HARN-UNPROVEN-GROWTH` | validated-but-unproven code grows silently, or a known gap rots | `rule:gap-ledger` (v0.4.1): counted per component, grows only through the signed ledger; stale gap rows fail |  |  |  |
| `HARN-TIMING-LAYOUT` | a per-process code or stack layout regime decides a timing verdict | `card:8.21k` (v0.4.0): rounds in fresh processes with a warm-up round |  |  |  |
| `HARN-TIMING-SHORT` | a 10-30-cycle routine flips between speed states, so its measured verdict is noise | `gate:pipeline-model` (v0.4.1): instruction counts plus a static pipeline model |  |  |  |
| `HARN-TIMING-BUSYHOST` | a timing step shares the host with other work and fails as inconclusive | `card:8.21k` (v0.4.0): exclusive quiet mode |  |  |  |
| `HARN-WEAK-TEST` | the tests pass on code that computes a wrong result | `card:10.12` (v0.4.0): full mutation audit; `card:10.13` (v0.4.0): changed functions mutated on every verify |  |  |  |

## trust

| Class | Definition | Catchers (release) | Also proposed | Exception | Needed by |
| :- | :- | :- | :- | :- | :- |
| `TRUST-REFETCH` | a value that the other side can change is checked and then read again | `gate:shared-refetch` (v0.4.1): each read of shared memory gives a new value in the proof; `lane:L3-armv8m` (v0.4.1): the other side changes the value between two reads |  |  |  |
| `TRUST-PTR` | a pointer from the less trusted side used without a check that it points into that side's memory | `lane:L3-armv8m` (v0.4.1): the other side passes a pointer into trusted memory |  |  |  |
| `TRUST-REGS` | secrets left in registers when control returns to the less trusted side | `lane:L3-armv8m` (v0.4.1): the other side reads every register after the return |  |  |  |
| `TRUST-OLD-BYTES` | bytes that this program never wrote leave it: a member that nobody set, the rest of an array, a buffer that is sent longer than it was filled | `rule:T-L1-OLD-BYTES` (v0.4.0): what a function wrote is compared with what it sends; `rule:filled-count` (v0.4.1): the count that a filling function returned, followed to the sink |  |  |  |

## source

| Class | Definition | Catchers (release) | Also proposed | Exception | Needed by |
| :- | :- | :- | :- | :- | :- |
| `SRC-SLIP` | legal code that does not do what it looks like: = for ==, a missing break or brace, a statement without effect, an operand that never runs | `gate:L1-clang` (v0.4.0): warnings as errors; `gate:L1-gcc` (v0.4.0): warnings as errors; `gate:L1-clang-tidy` (v0.4.0): assignment in a condition, indentation; `gate:L1-cppcheck-misra` (v0.4.0): Rules 13.3, 13.4, 15.6 and 16.3, not in C23 |  |  |  |
| `SRC-DEAD` | code that never runs, a condition that always gives the same answer, or a value that nobody reads | `gate:L1-clang` (v0.4.0): unreachable code, conditions that contradict each other; `gate:L1-clang-tidy` (v0.4.0): dead stores; `gate:L1-cppcheck-misra` (v0.4.0): the same three, not in C23 |  |  |  |
| `SRC-GAP` | a path or a value for which the code has no answer: a switch without a default or a case, a function that ends without its result | `gate:L1-clang` (v0.4.0): missing return, missing case; `gate:L1-gcc` (v0.4.0): missing return, missing case; `gate:L1-clang-tidy` (v0.4.0): switch without a default; `gate:L1-cppcheck-misra` (v0.4.0): Rule 16.4, not in C23 |  |  |  |
| `SRC-UNIT` | a size or offset counted in the wrong unit: the pointer for its target, bytes for elements | `rule:T-L1-SIZEOF-POINTER` (v0.4.0): a call that is given a pointer and the size of that pointer; `rule:T-M25-R12-5` (v0.4.0): sizeof of an array parameter, C89 to C17; `gate:L1-clang` (v0.4.0): warnings as errors; `gate:L1-gcc` (v0.4.0): warnings as errors; `gate:L1-clang-tidy` (v0.4.0): a sizeof that divides a pointer |  |  |  |
| `SRC-ARG-MIX` | two arguments of one type stand in each other's place, or the wrong object is passed | `gate:L1-clang-tidy` (v0.4.0): the names of the arguments are the names of the parameters, crossed; `card:10.13` (v0.4.0): mutated call arguments |  |  |  |
| `SRC-PREPROC` | the text after preprocessing is not what the source shows: an unknown name counts as 0, pasted tokens make a name that nobody wrote | `gate:L1-clang` (v0.4.0): -Wundef; `gate:L1-gcc` (v0.4.0): -Wundef; `rule:T-L1-NO-FN-MACRO` (v0.4.0): no macro with parameters, no ## |  |  |  |

## Risks and their owners

Design risks that must have an owner landing by a given point (`by`). `plan-coherence.sh` fails if the owner is missing or lands later.

| Risk | Definition | Owner (release) | By |
| :- | :- | :- | :- |
| `CLIFF-ALIAS-KEY` | a module-wide alias summary inside a function's proof key: any edit re-proves every function | `cache:per-function` (v0.5.0) | ambrosia-stage1 |
| `CLIFF-CONTRACT-TEXT` | contract digests over raw text: reformatting a contract re-proves every caller | `horkos:z2-canonical` (v0.5.0) | ambrosia-stage1 |
| `CLIFF-SOLVER` | solver-encoding instability: a trivially different encoding turns a fast proof into a timeout | `horkos:certificates` (v0.5.0) | ambrosia-stage1 |
| `CLIFF-GLOBAL-KEY` | global settings (image ID, timeout) inside a per-function key: every image rebuild re-proves everything | `cache:per-function` (v0.5.0) | ambrosia-stage1 |

## Decisions cited

| Id | Source | Summary | Superseded by |
| :- | :- | :- | :- |
| `rev83-Q8` | `docs/v0.4.0/STATE.md` | v0.4.1 keeps one executed lane (C3x); the other wave-1 lanes move to wave 2 | cp821g-P3 |
| `rev83-Q2` | `docs/v0.4.0/STATE.md` | 18 breadth cards (WASM, user-mode lanes, HPC/GPU) to wave 2 |  |
| `v041-B1` | `docs/v0.4.1/grill_me_questions_decisions.md` | Tier 0 integer types minimum-width in storage, exact in value |  |
| `v041-B2-amended` | `docs/v0.4.1/grill_me_questions_decisions.md` | byte-width lint rule and core-slice audit in v0.4.1 |  |
| `v041-B3` | `docs/v0.4.1/grill_me_questions_decisions.md` | L3-avr to wave 1 (later moved to wave 2 by Rev 8.3 Q8) | cp821g-P3 |
| `v041-B4` | `docs/v0.4.1/grill_me_questions_decisions.md` | L2-x86-bare32 in v0.4.1 (later moved to wave 2 by Rev 8.3 Q8) | cp821g-P3 |
| `v041-B2a` | `docs/v0.4.1/grill_me_questions_decisions.md` | opt-in cl2000 compile lane (later moved to wave 2 by Rev 8.3 Q8) | cp821g-P3 |
| `v041-B2b` | `docs/v0.4.1/grill_me_questions_decisions.md` | executed C28x (later moved to wave 2 by Rev 8.3 Q8) | cp821g-P3 |
| `v041-B5` | `docs/v0.4.1/grill_me_questions_decisions.md` | lane tiers inner|full |  |
| `v041-B6` | `docs/v0.4.1/grill_me_questions_decisions.md` | crt0, trap table and linker script are port-kit files |  |
| `v041-B8-leon3` | `docs/v0.4.1/grill_me_questions_decisions.md` | port-kit startup rule: no trap handler before static storage is initialised |  |
| `v041-B9` | `docs/v0.4.1/grill_me_questions_decisions.md` | 32-bit-byte gate: the C3x lane (kept by Rev 8.3 Q8) |  |
| `v041-B9-sharc` | `docs/v0.4.1/grill_me_questions_decisions.md` | SHARC gen-1 lane (moved to wave 2 by Rev 8.3 Q8) | cp821g-P3 |
| `v041-B10` | `docs/v0.4.1/grill_me_questions_decisions.md` | Tier 0 assumes an ASCII-compatible execution character set | cp821g-P6a |
| `v041-B11` | `docs/v0.4.1/grill_me_questions_decisions.md` | no small independent compiler lane; a different lineage arrives with the owned compiler | cp821g-P6b |
| `v041-B12` | `docs/v0.4.1/grill_me_questions_decisions.md` | capability-hardware lane, CHERIoT first (moved to wave 2 by Q8, returned 2026-12-16) | cheri-2026-12-16 |
| `v041-B13` | `docs/v0.4.1/grill_me_questions_decisions.md` | C89 translation limits 31/509/15 in v0.4.1; the 6-character external limit is a recorded gap |  |
| `v041-B14` | `docs/v0.4.1/grill_me_questions_decisions.md` | no separate flush-to-zero rerun: the C3x lane executes a float format without subnormals |  |
| `v041-B15` | `docs/v0.4.1/grill_me_questions_decisions.md` | constant-time gate in v0.4.1 |  |
| `v041-A13` | `docs/v0.4.1/grill_me_questions_decisions.md` | vacuity gate for every assertion in v0.4.1 |  |
| `gua-Q2` | `docs/research/go-until-ambrosia_decisions.md` | Go until Ambrosia: the after-Go-retirement gate hold is lifted; gates land in Go once their prerequisite exists |  |
| `gua-Q4` | `docs/research/go-until-ambrosia_decisions.md` | Go until Ambrosia: v0.6.0 Tempering; microkernel PoC and weak memory to v0.6.x |  |
| `rev9-R1` | `docs/research/path-to-ambrosia_decisions.md` | Ambrosia Stage 1 entry: the C mastery gate, Firewall and the readiness set |  |
| `ambrosia-R7` | `docs/research/path-to-ambrosia_decisions.md` | nine rules keep Ambrosia a portable assembler, as a direction: one size budget, nothing hidden, the bare machine first, a way down that is said out loud |  |
| `rev9-v041` | `docs/research/path-to-ambrosia_decisions.md` | Rev 9 v0.4.1 placements: kept-in-v0.6.x items with covering catchers; additions |  |
| `cheri-2026-12-16` | `docs/v0.4.1/details.md` | CHERIoT and Morello, full tier, in v0.4.1 |  |
| `contortion-2026-12-16` | `docs/v0.4.1/details.md` | every remaining bug class caught by gates and lanes in v0.4.1; Kampe, contortion gates, litmus lane |  |
| `closure-gates-2026-12-13` | `docs/roadmap.md` | bug-class closure gates table |  |
| `mcu-rulings-2026-12-10` | `docs/roadmap.md` | MCU lane rulings: AVR constants in RAM, MSP430 dropped |  |
| `rev82-plan` | `docs/v0.4.0/STATE.md` | the v0.4.0 plan pack (cards in docs/v0.4.0/checkpoints) |  |
| `cp821h-layer-skip` | `docs/v0.4.0/STATE.md` | layer-skip class carried to CP 8.21g; mode-aware audit sampling proposed |  |
| `cp821f-timing` | `docs/v0.4.0/STATE.md` | both timing-method items placed and costed at CP 8.21g |  |
| `kampe-profiles-2026-12-16` | `docs/v0.4.0/STATE.md` | Kampe profiles chosen by pairwise coverage; CHAR_BIT 24 a costed candidate |  |
| `cp821g-P1` | `docs/research/cp8.21g-plan-coherence_decisions.md` | Kampe as a Tier 0 slice on the owned front end; static representation rules; Horkos symbolic machine model |  |
| `cp821g-P2a` | `docs/research/cp8.21g-plan-coherence_decisions.md` | Kampe byte widths 8, 9, 16, 24, 32, 36 |  |
| `cp821g-P2b` | `docs/research/cp8.21g-plan-coherence_decisions.md` | Kampe coverage: pairwise every run, three-way at close, growing seeded set |  |
| `cp821g-P3` | `docs/research/cp8.21g-plan-coherence_decisions.md` | the five Q8 wave-2 lanes return to v0.4.1 |  |
| `cp821g-G1` | `docs/research/cp8.21g-plan-coherence_decisions.md` | forge-agnostic: no GitHub-only catcher |  |
| `cp821g-P4` | `docs/research/cp8.21g-plan-coherence_decisions.md` | macOS the Wine way: Darling oracle, static Mach-O checks, remote --ssh |  |
| `cp821g-P4b` | `docs/research/cp8.21g-plan-coherence_decisions.md` | macOS a supported target in v0.4.1; Kampe OS side |  |
| `cp821g-P5` | `docs/research/cp8.21g-plan-coherence_decisions.md` | no long double; ppc64 BE and ARMv5 lanes in v0.4.1 |  |
| `cp821g-P6a` | `docs/research/cp8.21g-plan-coherence_decisions.md` | exceptions: Harvard, Cell local store, unratified RISC-V CHERI; EBCDIC and 6-char names caught by Kampe |  |
| `cp821g-P6b` | `docs/research/cp8.21g-plan-coherence_decisions.md` | TinyCC diff-exec lane and mixed-compiler link gate |  |
| `cp821g-P7` | `docs/research/cp8.21g-plan-coherence_decisions.md` | per-run layer-skip catcher in v0.4.1 m1 |  |
| `cp821g-P8` | `docs/research/cp8.21g-plan-coherence_decisions.md` | timing: layout spread and quiet mode in CP 8.21k; pipeline model in v0.4.1 m4 |  |
| `cp821g-P9` | `docs/research/cp8.21g-plan-coherence_decisions.md` | full-source bootstrap rung before the Stage 3 lock, one ISA |  |
| `cp821g-P10` | `docs/research/cp8.21g-plan-coherence_decisions.md` | S5 unverified-path rule, S7 Kampe-tax test, R1 owned compiler role, R2 caller preconditions |  |
| `cp821g-P11` | `docs/research/cp8.21g-plan-coherence_decisions.md` | proof-latency homes and owners of the four latency cliffs |  |
| `cp821g-I1` | `docs/research/cp8.21g-plan-coherence_decisions.md` | two layered images: base and dev-ext |  |
| `cp821g-D1a` | `docs/research/cp8.21g-plan-coherence_decisions.md` | image diet through Ambrosia tools |  |
| `cp821g-P12` | `docs/research/cp8.21g-plan-coherence_decisions.md` | L4-eval-order-diff in v0.4.1 as a C89 interpreter (runnable semantics document) |  |
| `cp821a-R4` | `docs/v0.4.0/STATE.md` | only t_os declares a resource pair now; arena marks, pool handles and pool page pins wait for Horkos contracts (v0.5.0) |  |
| `cp821a-R3` | `docs/v0.4.0/STATE.md` | program-level resource balance in L5's model OS now; per-function proofs in Horkos |  |
| `cp821a-R5` | `docs/v0.4.0/STATE.md` | memory resource pairs get a v0.4.1 card, caught before the msvcrt.dll stress test | cp913d-R3 |
| `cp913d-R3` | `docs/v0.4.0/STATE.md` | every resource pair is checked in v0.4.0 by CP 9.16; no separate v0.4.1 card |  |
| `asm-A1` | `docs/v0.4.0/STATE.md` | CP 9.5 atomics generated from an arch/ machine-operations table; DOS through intrinsics; twin diff on every lane; litmus inputs from the same rows |  |
| `asm-A2` | `docs/v0.4.0/STATE.md` | CP 9.14 stack switch generated per ABI from an arch/ ABI table, DOS as a generated .asm; generated register-clobber test; L5 save/restore model |  |
| `asm-A3` | `docs/v0.4.0/STATE.md` | one startup generator for every bare lane, LEON3 included: hand-written product assembly 156 -> 0 lines; generated startup self-test per lane |  |
| `asm-A4` | `docs/v0.4.0/STATE.md` | whole memory maps in arch/, linker scripts generated; 9.10 stack bound against each lane real stack; LEON3 guard region |  |
| `v041-A19` | `docs/v0.4.1/grill_me_questions_decisions.md` | work per input size, half-updated state and call order each get a catcher in v0.4.1 |  |
| `v041-uefi` | `docs/v0.4.1/grill_me_questions_decisions.md` | a UEFI start lands in v0.4.1: bare metal needs it |  |
| `v041-macos-asm` | `docs/v0.4.1/grill_me_questions_decisions.md` | the macOS plan includes the atomics and t_ctx |  |
| `v041-aarch64` | `docs/v0.4.1/grill_me_questions_decisions.md` | the ARM64 user-mode lane (CP 12.5) returns to v0.4.1 |  |
| `v041-thumb2-riscv64` | `docs/v0.4.1/grill_me_questions_decisions.md` | the Thumb-2 and RISC-V 64 user-mode lanes (CP 12.6, 12.7) return to v0.4.1; WebAssembly stays in v0.6.x |  |
| `v041-bsd` | `docs/v0.4.1/grill_me_questions_decisions.md` | OpenBSD, FreeBSD and NetBSD lanes in v0.4.1, on a t_os that calls the C library |  |
| `v041-bios` | `docs/v0.4.1/grill_me_questions_decisions.md` | a legacy BIOS start lands in v0.4.1 |  |
| `rev83-Q6` | `docs/v0.4.0/STATE.md` | audit --tiers and audit --ai-trace (CP 8.42, 8.43) move past v0.6.0 |  |
| `rev9-reproducible` | `docs/research/path-to-ambrosia_decisions.md` | L0-reproducible covers the C slices and the seed path, in v0.6.0 / v0.6.1 |  |
| `rev9-faultsweep` | `docs/research/path-to-ambrosia_decisions.md` | the fault sweeps cover the C slices and the prover, in v0.6.0 / v0.6.1 |  |
| `rev9-crucible` | `docs/research/path-to-ambrosia_decisions.md` | all four gates of v0.7.0 stay there; their subject is the C slices and the seed path, then user slices |  |
| `rev9-firewall` | `docs/research/path-to-ambrosia_decisions.md` | test provenance, tautology detection and the other checks of v0.8.0 stay there |  |
| `v041-riscv32` | `docs/v0.4.1/grill_me_questions_decisions.md` | L3-riscv32-bare lands in v0.4.1 |  |
| `v041-three-classes` | `docs/v0.4.1/grill_me_questions_decisions.md` | memory that is switched off, a shared value read twice and a stack that grows upwards are caught in v0.4.1 |  |
| `v041-weak-order` | `docs/v0.4.1/grill_me_questions_decisions.md` | the tests of the concurrent cores run under weak memory order in v0.4.1; L3-aarch64be-bare is dropped |  |
| `v041-armv8m` | `docs/v0.4.1/grill_me_questions_decisions.md` | L3-armv8m lands in v0.4.1 with two classes at the border between its two sides |  |
| `bare16-later` | `docs/v0.4.1/grill_me_questions_decisions.md` | L2-x86-bare16 stays in v0.6.x |  |
| `ebpf-with-horkos` | `docs/v0.4.1/grill_me_questions_decisions.md` | eBPF is asked at the v0.5.1 grill-me |  |
| `v041-address-kinds` | `docs/v0.4.1/grill_me_questions_decisions.md` | a class and a v0.4.1 rule for an address of one memory used in another |  |
| `v041-class-sources` | `docs/v0.4.1/grill_me_questions_decisions.md` | the class register is checked against outside lists in v0.4.1 m0 |  |
| `spin-block-9.23` | `docs/v0.4.1/grill_me_questions_decisions.md` | CP 9.23 also finds a blocking call under a spinlock |  |
| `v041-runtime-text` | `docs/v0.4.1/grill_me_questions_decisions.md` | seven classes for text that a program handles, with a slice, a rule and a gate in v0.4.1 m8, and the edge to Windows in CP 12.9 |  |

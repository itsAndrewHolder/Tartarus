# Ordinary C that our own lint lets through (2026-12-22)

A review read the checkers of `tools/tartarus-lint` for 15 rules and wrote one short program per
rule that breaks it. All 15 were then run through the tool in `tartarus:dev`: **13 pass without the
rule's finding,** two are caught (13.2 and the comparison of structs). The programs compile as C89.

| Rule | The program | Why it passes |
| :- | :- | :- |
| `T-M25-R21-15`, `T-M25-R21-18`, `T-L1-BANNED-LIBC` | `memcpy`, `memset` or `qsort` called through a constant function pointer | only a direct call is looked at |
| `T-M25-R21-19`, `T-M25-R21-20` | the result of `getenv` or `strerror` kept in a struct member or a static object | only whole local variables are followed |
| `T-M25-R22-2` | `free(b->p)` twice | the same |
| `T-M25-D4-13` | a handle opened into a struct member and never closed | the same |
| `T-M25-R22-4` | `fopen(path, k_mode)` with a constant array holding "r", then a write | only a literal mode is read |
| `T-M25-R22-5` | a `FILE` copied with `memcpy` | only `*`, `->` and `[]` count |
| `T-M25-R14-1` | a loop counted by a `double` in an array element | an array element is no object to the rule |
| `T-L1-CTYPE-CAST` | `isdigit(flag ? s[i] : '0')` | the operator has made it an `int` already |
| `T-L1-NO-MALLOC` | `strdup` | not in the list; the rule for freed memory has it |
| `T-L1-PP-ALLOWLIST` | a macro that names an object in upper case | the spelling is trusted. `T-L1-OBJ-MACRO-ENUM` catches it for core slices |

**What it means.** In a portable slice most of these fail another rule: the library headers are
refused, and so are function pointers that are not constant and memory from the heap. The holes
matter for the other tiers and for adopted code, and for the sentence "every guideline is
checked": a rule that is proved with one failing example is proved for that shape only.

**Two patterns are behind seven of the thirteen:** a direct call only (three), and a whole local
variable only (four). The second needs one change, since the rule for overlapping unions already
knows a place as a variable and the path into it.

**Also seen:** on a file with a struct member of an incomplete type the tool ends with a
segmentation fault. The compilers refuse that file first.

**Proposal.** CP 13.6a and 13.6b prove each rule with a failing example. Ask for one example per
*shape*: through a pointer, through a member, through an array element, through a conditional,
in an initializer, at file scope. The list is short and the same for every rule, so a script can
say which shapes a rule has no example for. The thirteen programs are the first of them; they
become fixtures with the fix (CP 9.16 needs the member case for handles anyway).

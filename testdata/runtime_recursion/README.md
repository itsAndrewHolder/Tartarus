# runtime_recursion (CP 0.13)

A copy of `arch/dos/tartarus_dos_runtime.c` with the pre-0.13 recursion restored
(`com1_putc` calls itself for `'\n'`). `scripts/lint-runtimes.sh --dir
testdata/runtime_recursion` must exit non-zero with `T-L1-NO-RECURSION`.

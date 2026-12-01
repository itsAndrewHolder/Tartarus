OUTPUT_FORMAT("elf32-sparc")
ENTRY(_start)

MEMORY
{
    RAM (rwx) : ORIGIN = 0x40000000, LENGTH = 64M
}

SECTIONS
{
    . = 0x40000000;

    .text.boot : ALIGN(4096)
    {
        KEEP(*(.text.boot))
    } > RAM

    .text : ALIGN(8)
    {
        *(.text*)
    } > RAM

    .rodata : ALIGN(8)
    {
        *(.rodata*)
    } > RAM

    .data : ALIGN(8)
    {
        *(.data*)
    } > RAM

    .bss : ALIGN(8)
    {
        __bss_start = .;
        *(.bss*)
        *(COMMON)
        __bss_end = .;
    } > RAM

    . = ALIGN(4096);
    _trap_stack_bottom = .;
    . += 4096;
    _trap_stack_top = .;

    . = ALIGN(4096);
    _stack_limit = .;
    . += 65536;
    . = ALIGN(16);
    _stack_top = .;
}

OUTPUT_FORMAT("elf32-sparc")
ENTRY(_start)

/* GRLIB device register blocks on the Tartarus LEON3 board (CP 6.10c). C
 * reaches them as extern volatile struct objects at these addresses
 * (docs/misra/mechanisms.md): no integer becomes a pointer in C. */
t_leon3_apbuart0 = 0x80000100; /* APBUART0: data, status, control */
t_leon3_gptimer1 = 0x80000310; /* GPTIMER timer 1: value, reload, control */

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
        /* The .bss size in words, read by t_leon3_start's zero loop: C gets a
         * count instead of comparing pointers to different objects. */
        . = ALIGN(4);
        t_leon3_bss_words = .;
        LONG((__bss_end - __bss_start) / 4)
    } > RAM

    .data : ALIGN(8)
    {
        *(.data*)
    } > RAM

    .bss : ALIGN(8)
    {
        __bss_start = .;
        t_leon3_bss = .;
        *(.bss*)
        *(COMMON)
        . = ALIGN(4);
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

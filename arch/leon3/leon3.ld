OUTPUT_FORMAT("elf32-sparc")
ENTRY(_start)

/* GRLIB device register blocks on the Tartarus LEON3 board (CP 6.10c). C
 * reaches them as extern volatile struct objects at these addresses
 * (docs/misra/mechanisms.md): no integer becomes a pointer in C. */
t_leon3_apbuart0 = 0x80000100; /* APBUART0: data, status, control */
t_leon3_gptimer1 = 0x80000310; /* GPTIMER timer 1: value, reload, control */

/* The C names the compiler calls for a copy, a fill or a compare (CP 8.27).
 * The C source cannot declare them, since the library owns them (MISRA
 * C:2025 Rule 5.10), so the linker binds them to the runtime's routines. */
memcpy = t_leon3_memcpy;
memset = t_leon3_memset;
memcmp = t_leon3_memcmp;
strlen = t_leon3_strlen;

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
        /* The lowest address of the stack that runs: the window-overflow trap
         * of crt0.S stops a program whose newest frame is below it. It begins as
         * the main stack's; core/t_ctx changes it together with the stack (CP
         * 9.14). Its SPARC file has a weak word of this name, for a program that
         * is linked without this script. */
        . = ALIGN(4);
        t_leon3_stack_limit = .;
        LONG(_stack_limit)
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

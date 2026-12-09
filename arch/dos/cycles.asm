; @tartarus-asm arch=dos reason=latch PIT channel 0 and read the DOS BIOS tick symbols=t_cycles_lo,t_cycles_hi
; Latch channel 0 through 43h, then read both bytes through 40h. Combine
; the low BIOS tick word (0040:006Ch) and inverted PIT count. This gives
; a 32-bit phase proxy with BIOS tick wrap and mode-dependent PIT phase.
; An IRQ0 pending at the latch can leave the BIOS word one tick behind.
; Preserve interrupt state and all registers except the Watcom result
; (DX:AX in large model, EAX in flat DOS/32A). C89 has no port I/O.
IFDEF T_RT_FLAT
        .386
        .MODEL  FLAT
        .CODE
        PUBLIC  t_cycles_lo_
        PUBLIC  t_cycles_hi_

t_cycles_lo_ PROC NEAR
        pushfd
        cli
        xor     eax, eax
        out     43h, al
        in      al, 40h
        mov     ah, al
        in      al, 40h
        xchg    al, ah
        not     ax
        shl     eax, 16
        mov     ax, [046Ch]
        rol     eax, 16
        popfd
        ret
t_cycles_lo_ ENDP

t_cycles_hi_ PROC NEAR
        mov     eax, 0
        ret
t_cycles_hi_ ENDP
ELSE
        .MODEL  LARGE
        .CODE
        PUBLIC  t_cycles_lo_
        PUBLIC  t_cycles_hi_

t_cycles_lo_ PROC FAR
        push    es
        pushf
        cli
        mov     ax, 0040h
        mov     es, ax
        mov     al, 0
        out     43h, al
        in      al, 40h
        mov     ah, al
        in      al, 40h
        xchg    al, ah
        not     ax
        mov     dx, es:[006Ch]
        popf
        pop     es
        ret
t_cycles_lo_ ENDP

t_cycles_hi_ PROC FAR
        mov     ax, 0
        mov     dx, 0
        ret
t_cycles_hi_ ENDP
ENDIF
        END

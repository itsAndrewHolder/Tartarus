; @tartarus-asm arch=dos reason=runtime assert output and stop on the DOS lanes (CP 3.5, Q39) symbols=t_rt_write,t_rt_trap
; DOS runtime primitives declared in include/tartarus_rt_asm.h, for Open
; Watcom's register calling convention (names end in '_'; the callee keeps
; every register except the return value). Assembled by wasm, with
; -dT_RT_FLAT for the 32-bit DOS/32A lane.
;   16-bit large model: fd in AX, buf in CX:BX, n pushed on the stack (the
;   callee pops it), result in DX:AX.
;   32-bit flat model: fd in EAX, buf in EDX, n in EBX, result in EAX.
; t_rt_write: sends n bytes to COM1 (data 3F8h, line status 3FDh), each
;   after a bounded wait for the transmit holding register (bit 20h); '\n'
;   goes out as "\r\n", as com1_putc does. fd is ignored. Returns n.
; t_rt_trap: writes 13h to the QEMU exit port F4h (the lane's assert exit
;   code, as qemu_halt_code(0x13)), then spins; it never returns.

IFDEF T_RT_FLAT

        .386
        .MODEL  FLAT
        .CODE
        PUBLIC  t_rt_write_
        PUBLIC  t_rt_trap_

com1_tx32 PROC NEAR
        mov     ah, al
        mov     dx, 3FDh
        mov     ecx, 100000
tx32_wait:
        in      al, dx
        test    al, 20h
        jnz     tx32_send
        loop    tx32_wait
tx32_send:
        mov     al, ah
        mov     dx, 3F8h
        out     dx, al
        ret
com1_tx32 ENDP

t_rt_write_ PROC NEAR
        push    ecx
        push    edx
        push    esi
        push    edi
        mov     esi, edx
        mov     edi, ebx
w32_next:
        test    edi, edi
        jz      w32_done
        mov     al, [esi]
        cmp     al, 10
        jne     w32_plain
        push    eax
        mov     al, 13
        call    com1_tx32
        pop     eax
w32_plain:
        call    com1_tx32
        inc     esi
        dec     edi
        jmp     w32_next
w32_done:
        mov     eax, ebx
        pop     edi
        pop     esi
        pop     edx
        pop     ecx
        ret
t_rt_write_ ENDP

t_rt_trap_ PROC NEAR
        mov     al, 13h
        out     0F4h, al
trap32_spin:
        jmp     trap32_spin
t_rt_trap_ ENDP

ELSE

        .MODEL  LARGE
        .CODE
        PUBLIC  t_rt_write_
        PUBLIC  t_rt_trap_

com1_tx16 PROC NEAR
        mov     ah, al
        mov     dx, 3FDh
        mov     cx, 0FFFFh
tx16_wait:
        in      al, dx
        test    al, 20h
        jnz     tx16_send
        loop    tx16_wait
tx16_send:
        mov     al, ah
        mov     dx, 3F8h
        out     dx, al
        ret
com1_tx16 ENDP

t_rt_write_ PROC FAR
        push    bp
        mov     bp, sp
        push    bx
        push    cx
        push    si
        push    di
        push    es
        mov     es, cx
        mov     si, [bp+6]
        mov     di, [bp+8]
w16_next:
        mov     ax, si
        or      ax, di
        jz      w16_done
        mov     al, es:[bx]
        cmp     al, 10
        jne     w16_plain
        push    ax
        mov     al, 13
        call    com1_tx16
        pop     ax
w16_plain:
        call    com1_tx16
        inc     bx
        sub     si, 1
        sbb     di, 0
        jmp     w16_next
w16_done:
        mov     ax, [bp+6]
        mov     dx, [bp+8]
        pop     es
        pop     di
        pop     si
        pop     cx
        pop     bx
        pop     bp
        retf    4
t_rt_write_ ENDP

t_rt_trap_ PROC FAR
        mov     al, 13h
        out     0F4h, al
trap16_spin:
        jmp     trap16_spin
t_rt_trap_ ENDP

ENDIF

        END

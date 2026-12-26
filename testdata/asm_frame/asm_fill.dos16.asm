; @tartarus-asm arch=dos16 reason=fixture for the frame of an assembly function (CP 9.14a) symbols=t_frame_fill
    .8086
_TEXT segment word public 'CODE'
    assume cs:_TEXT
    public t_frame_fill_
; dx:ax dst, cx:bx n, v on the stack; the answer in dx:ax
t_frame_fill_:
    push bp
    mov bp, sp
    push di
    push cx
    push bx
    mov es, dx
    mov di, ax
Lnext:
    mov ax, bx
    or ax, cx
    je Ldone
    mov ax, word ptr [bp+6]
    mov word ptr es:[di], ax
    mov ax, word ptr [bp+8]
    mov word ptr es:[di+2], ax
    add di, 4
    sub bx, 1
    sbb cx, 0
    jmp Lnext
Ldone:
    pop ax
    pop dx
    pop di
    pop bp
    retf 4
_TEXT ends
    end

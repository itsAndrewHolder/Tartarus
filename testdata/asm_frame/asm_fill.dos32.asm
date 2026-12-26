; @tartarus-asm arch=dos32 reason=fixture for the frame of an assembly function (CP 9.14a) symbols=t_frame_fill
    .386
_TEXT segment dword public use32 'CODE'
    assume cs:_TEXT
    public t_frame_fill_
; eax dst, edx n, ebx v; the answer in eax
t_frame_fill_:
    push edx
    test edx, edx
    je Ldone
Lnext:
    mov dword ptr [eax], ebx
    add eax, 4
    dec edx
    jne Lnext
Ldone:
    pop eax
    ret
_TEXT ends
    end

package ctxgen

import (
	"fmt"
	"slices"
)

// The probe's argument is ctx_clobber_probe_t of testdata/ctx_clobber/ctx_clobber.h:
// two contexts, the twin to switch with (0: the real switch), and the side.
//
// Every frame of a probe is on its own stack, because both sides of a switch
// stand in the same function at once.

// twin is the label of the switch that forgets row k (from 1).
func (b *body) twin(k int) string { return b.local(fmt.Sprintf("without_%d", k)) }

func (b *body) twins(rows []string, emit func(*body, string)) {
	for i, r := range rows {
		b.note("the switch without %s", r)
		b.label(b.twin(i + 1))
		emit(b, r)
	}
}

// flatFrame are the offsets of a flat probe's own words: two outgoing words,
// the answer, the arguments, the caller's control words and the stack limit.
type flatFrame struct{ self, peer, bits, which, side, word, caller, limit, size int }

func (f *flat) probeFrame() flatFrame {
	p := f.c.PointerBytes
	n := 4 * p
	o := flatFrame{self: 2 * p, peer: 3 * p, bits: n, which: n + 4, side: n + 8, word: n + 12, caller: n + 16, limit: n + 24, size: n + 32}
	// The switch is called with the stack pointer where the convention wants it.
	for (f.c.Stack.AtEntry-p*len(f.kept())-o.size-p-f.c.Stack.AtEntry)%f.c.Stack.Align != 0 {
		o.size += p
	}
	return o
}

// kept are the registers that a probe puts back for its own caller: a call
// with one pointer leaves the second register of Open Watcom to the caller.
func (f *flat) kept() []string {
	if f.intel {
		return append([]string{f.c.Args[1]}, f.c.Saved...)
	}
	return f.c.Saved
}

// four is an instruction on 32 bits, whatever the pointer's size is.
func (f *flat) four(b *body, insn, dst, src string) {
	if f.intel {
		b.op("%s %s, %s", insn, dst, src)
		return
	}
	b.op("%sl %s, %s", insn, src, dst)
}

// low is the 32-bit name of a register.
func (f *flat) low(r string) string {
	if f.c.PointerBytes == 8 {
		return "%e" + r[2:]
	}
	return r
}

func (f *flat) probe(b *body) {
	c, p, o := f.c, f.c.PointerBytes, f.probeFrame()
	rows := c.Rows()
	acc, exp := "eax", "edx" // free after a call in all three conventions
	if !f.intel {
		acc, exp = "%eax", "%edx"
	}
	if p == 8 {
		acc, exp = "%rax", "%rdx"
	}
	in := func(off int) string { return f.mem(f.sp, off) }
	zero := f.imm(0)
	wide := func(dst string, v uint64) {
		switch {
		case p == 8:
			b.op("movabsq $0x%x, %s", v, dst)
		case f.intel:
			b.op("mov %s, 0%xh", dst, uint32(v))
		default:
			b.op("movl $0x%x, %s", uint32(v), dst)
		}
	}
	// mask is zero on side 0, and on side 1 every bit but the lowest (pattern).
	mask := func() {
		f.four(b, "mov", f.low(acc), in(o.side))
		f.one(b, "neg", acc)
		f.two(b, "add", acc, acc)
	}

	b.begin(ProbeSymbol)
	arg := c.Args[0]
	if !f.onRegs {
		arg = f.from
		b.op("movl %s, %s", c.Args[0], arg)
	}
	kept := f.kept()
	for _, r := range kept {
		f.one(b, "push", r)
	}
	f.two(b, "sub", f.sp, f.imm(int64(o.size)))
	b.note("copy the arguments, keep the caller's control words and the stack limit")
	for _, m := range [][2]int{{0, o.self}, {p, o.peer}} {
		f.two(b, "mov", exp, f.mem(arg, m[0]))
		f.two(b, "mov", in(m[1]), exp)
	}
	for _, m := range [][2]int{{2 * p, o.which}, {2*p + 4, o.side}} {
		f.four(b, "mov", f.low(exp), f.mem(arg, m[0]))
		f.four(b, "mov", in(m[1]), f.low(exp))
	}
	f.four(b, "mov", in(o.bits), zero)
	f.control(b, false, "", f.sp, o.caller)
	if c.Stack.LimitWord != "" {
		f.two(b, "mov", exp, f.limit())
		f.two(b, "mov", in(o.limit), exp)
	}

	b.note("fill every row; the other side has the opposite bits")
	for _, w := range c.Control {
		done := b.fresh()
		f.four(b, "mov", in(o.word), f.imm(int64(w.Patterns[0])))
		f.four(b, "cmp", in(o.side), zero)
		b.op("je %s", done)
		f.four(b, "mov", in(o.word), f.imm(int64(w.Patterns[1])))
		b.label(done)
		b.op("%s %s", w.Load, f.sized(size(w), f.sp, o.word))
	}
	mask()
	for i, r := range c.Saved {
		wide(r, pattern(i))
		f.two(b, "xor", r, acc)
	}

	b.note("switch, with the real one or with a twin that forgets a row")
	back := b.local("back")
	for k := range rows {
		f.four(b, "cmp", in(o.which), f.imm(int64(k+1)))
		b.op("je %s", b.local(fmt.Sprintf("call_%d", k+1)))
	}
	call := func(target string) {
		if f.onRegs {
			f.two(b, "mov", c.Args[0], in(o.self))
			f.two(b, "mov", c.Args[1], in(o.peer))
		} else {
			for i, off := range []int{o.self, o.peer} {
				f.two(b, "mov", acc, in(off))
				f.two(b, "mov", in(i*p), acc)
			}
		}
		b.op("call %s", target)
	}
	call(b.symbol(SwapSymbol))
	b.op("jmp %s", back)
	for k := range rows {
		b.label(b.local(fmt.Sprintf("call_%d", k+1)))
		call(b.twin(k + 1))
		b.op("jmp %s", back)
	}
	b.label(back)

	b.note("a bit for every row that is not what this side put there")
	bit := func(row string) {
		f.four(b, "or", in(o.bits), f.imm(1<<slices.Index(rows, row)))
	}
	mask()
	for i, r := range c.Saved {
		ok := b.fresh()
		wide(exp, pattern(i))
		f.two(b, "xor", exp, acc)
		f.two(b, "cmp", exp, r)
		b.op("je %s", ok)
		bit(r)
		b.label(ok)
	}
	for _, w := range c.Control {
		ok, first := b.fresh(), b.fresh()
		f.four(b, "mov", f.low(exp), f.imm(int64(w.Patterns[0]&w.Keep)))
		f.four(b, "cmp", in(o.side), zero)
		b.op("je %s", first)
		f.four(b, "mov", f.low(exp), f.imm(int64(w.Patterns[1]&w.Keep)))
		b.label(first)
		f.four(b, "mov", in(o.word), zero)
		b.op("%s %s", w.Store, f.sized(size(w), f.sp, o.word))
		f.four(b, "and", in(o.word), f.imm(int64(w.Keep)))
		f.four(b, "cmp", in(o.word), f.low(exp))
		b.op("je %s", ok)
		bit(w.Name)
		b.label(ok)
	}
	if c.Stack.LimitWord != "" {
		ok := b.fresh()
		f.two(b, "mov", exp, in(o.limit))
		f.two(b, "cmp", exp, f.limit())
		b.op("je %s", ok)
		bit(LimitRow)
		f.two(b, "mov", f.limit(), exp)
		b.label(ok)
	}

	b.note("give the caller its own back")
	f.control(b, true, "", f.sp, o.caller)
	f.four(b, "mov", f.low(acc), in(o.bits))
	f.two(b, "add", f.sp, f.imm(int64(o.size)))
	for _, r := range slices.Backward(kept) {
		f.one(b, "pop", r)
	}
	b.op("ret")
	b.twins(rows, f.swapBody)
}

func size(w Control) string {
	if w.Bytes == 2 {
		return "word"
	}
	return "dword"
}

// small are the short probes: how many rows there are, which of them threads
// share, how far the stack pointer is from where the convention wants it at a
// function's first instruction, and the kept bits of the control words.
func (f *flat) small(b *body) {
	c, p := f.c, f.c.PointerBytes
	b.begin(RowsSymbol)
	f.four(b, "mov", f.low(c.Result), f.imm(int64(len(c.Rows()))))
	b.op("ret")
	b.begin(SharedSymbol)
	f.four(b, "mov", f.low(c.Result), f.imm(int64(c.Shared())))
	b.op("ret")
	b.begin(AlignSymbol)
	acc := map[int]string{8: "%rax", 4: c.Result}[c.PointerBytes]
	f.two(b, "mov", acc, f.sp)
	f.two(b, "sub", acc, f.imm(int64(c.Stack.AtEntry)))
	f.two(b, "and", acc, f.imm(int64(c.Stack.Align-1)))
	b.op("ret")
	b.begin(ControlSymbol)
	low, word := f.low(c.Result), f.sized("dword", f.sp, 0)
	f.two(b, "sub", f.sp, f.imm(int64(p)))
	f.four(b, "mov", low, f.imm(0))
	for _, w := range c.Control {
		f.four(b, "shl", low, f.imm(16))
		f.four(b, "mov", word, f.imm(0))
		b.op("%s %s", w.Store, f.sized(size(w), f.sp, 0))
		f.four(b, "and", word, f.imm(int64(w.Keep)))
		f.four(b, "or", low, word)
	}
	f.two(b, "add", f.sp, f.imm(int64(p)))
	b.op("ret")
}

// The words of a 16-bit probe below its saved registers, from sp.
const (
	l16Self   = 0
	l16Peer   = 4
	l16Which  = 8
	l16Side   = 10
	l16Bits   = 12
	l16Word   = 14
	l16Caller = 16
	l16Limit  = 18
	l16Size   = 20
)

func (l *large) probe(b *body) {
	c := l.c
	rows := c.Rows()
	in := func(off int) string { return fmt.Sprintf("word ptr ss:[bx+%d]", off) }
	chosen := b.local("chosen")
	b.note("which switch to call: read at once, so both sides can share it")
	b.lines = append(b.lines, "_TEXT ends", "_DATA segment")
	b.lines = append(b.lines, chosen+" dw 0", "_DATA ends", "_TEXT segment")
	which := "word ptr ss:" + chosen
	at := func() { b.op("mov bx, sp") }

	b.begin(ProbeSymbol)
	for _, r := range append([]string{"bx", "cx"}, c.Saved...) {
		b.op("push %s", r)
	}
	b.op("sub sp, %d", l16Size)
	at()
	b.op("mov es, dx")
	b.op("mov di, ax")
	b.note("copy the arguments, keep the caller's control word and the stack limit")
	for i := range 6 { // the two far pointers, which and side
		from, to := 2*i, 2*i
		if i == 5 {
			from = 12
		}
		b.op("mov ax, es:[di+%d]", from)
		b.op("mov %s, ax", in(to))
	}
	b.op("mov %s, 0", in(l16Bits))
	b.op("%s %s", c.Control[0].Store, in(l16Caller))
	b.op("mov ax, %s", l.limit())
	b.op("mov %s, ax", in(l16Limit))
	b.op("mov ax, %s", in(l16Which))
	b.op("mov %s, ax", which)

	b.note("fill every row; the other side has the opposite bits")
	w := c.Control[0]
	first := b.fresh()
	b.op("mov %s, %d", in(l16Word), w.Patterns[0])
	b.op("cmp %s, 0", in(l16Side))
	b.op("je %s", first)
	b.op("mov %s, %d", in(l16Word), w.Patterns[1])
	b.label(first)
	b.op("lea bp, [bx+%d]", l16Word)
	b.op("%s", w.Load)
	b.op("mov ax, %s", in(l16Side))
	b.op("neg ax")
	b.op("add ax, ax")
	for i, r := range c.Saved {
		b.op("mov cx, 0%xh", uint16(pattern(i)))
		b.op("xor cx, ax")
		b.op("mov %s, cx", r)
	}

	b.note("switch, with the real one or with a twin that forgets a row")
	b.op("mov ax, %s", in(l16Self))
	b.op("mov dx, %s", in(l16Self+2))
	b.op("mov cx, %s", in(l16Peer+2))
	b.op("mov bx, %s", in(l16Peer))
	back := b.local("back")
	for k := range rows {
		next := b.fresh()
		b.op("cmp %s, %d", which, k+1)
		b.op("jne %s", next)
		b.op("call far ptr %s", b.twin(k+1))
		b.op("jmp %s", back)
		b.label(next)
	}
	b.op("call far ptr %s", b.symbol(SwapSymbol))
	b.label(back)

	b.note("a bit for every row that is not what this side put there")
	at()
	b.op("mov ax, %s", in(l16Side))
	b.op("neg ax")
	b.op("add ax, ax")
	bit := func(row string) { b.op("or %s, %d", in(l16Bits), 1<<slices.Index(rows, row)) }
	for i, r := range c.Saved {
		ok := b.fresh()
		b.op("mov cx, 0%xh", uint16(pattern(i)))
		b.op("xor cx, ax")
		b.op("mov dx, %s", r)
		b.op("cmp cx, dx")
		b.op("je %s", ok)
		bit(r)
		b.label(ok)
	}
	ok, side0 := b.fresh(), b.fresh()
	b.op("mov cx, %d", w.Patterns[0]&w.Keep)
	b.op("cmp %s, 0", in(l16Side))
	b.op("je %s", side0)
	b.op("mov cx, %d", w.Patterns[1]&w.Keep)
	b.label(side0)
	b.op("%s %s", w.Store, in(l16Word))
	b.op("mov dx, %s", in(l16Word))
	b.op("and dx, %d", w.Keep)
	b.op("cmp dx, cx")
	b.op("je %s", ok)
	bit(w.Name)
	b.label(ok)
	same := b.fresh()
	b.op("mov dx, %s", in(l16Limit))
	b.op("cmp dx, %s", l.limit())
	b.op("je %s", same)
	bit(LimitRow)
	b.op("mov %s, dx", l.limit())
	b.label(same)

	b.note("give the caller its own back")
	b.op("lea bp, [bx+%d]", l16Caller)
	b.op("%s", w.Load)
	b.op("mov ax, %s", in(l16Bits))
	b.op("xor dx, dx")
	b.op("add sp, %d", l16Size)
	for _, r := range slices.Backward(append([]string{"bx", "cx"}, c.Saved...)) {
		b.op("pop %s", r)
	}
	b.op("retf")
	b.twins(rows, l.swapBody)
}

func (l *large) small(b *body) {
	b.begin(RowsSymbol)
	b.op("mov ax, %d", len(l.c.Rows()))
	b.op("xor dx, dx")
	b.op("retf")
	b.begin(SharedSymbol)
	b.op("mov ax, %d", l.c.Shared())
	b.op("xor dx, dx")
	b.op("retf")
	b.begin(AlignSymbol)
	b.op("mov ax, sp")
	b.op("and ax, %d", l.c.Stack.Align-1)
	b.op("xor dx, dx")
	b.op("retf")
	b.begin(ControlSymbol)
	w := l.c.Control[0]
	b.op("push bp")
	b.op("sub sp, 2")
	b.op("mov bp, sp")
	b.op("%s word ptr [bp]", w.Store)
	b.op("mov ax, word ptr [bp]")
	b.op("and ax, %d", w.Keep)
	b.op("xor dx, dx")
	b.op("add sp, 2")
	b.op("pop bp")
	b.op("retf")
}

// windowDepth is how many windows of a SPARC probe hold patterns when it
// switches; WindowBit is its answer when one of them came back wrong.
const (
	windowDepth = 3
	WindowBit   = 16
)

// probe fills the locals and ins of windowDepth windows, so the frames above
// the switch are looked at as well: they are the registers that a called
// function keeps on this machine.
func (s *sparc) probe(b *body) {
	c, p := s.c, s.c.PointerBytes
	rows := c.Rows()
	const (
		bits = 0
		word = 1
		back = 2
		hold = 3
		more = 4
	)
	frame := (c.Stack.FrameMin + 8*more + c.Stack.Align - 1) / c.Stack.Align * c.Stack.Align
	// value puts the pattern of register n at depth d into reg.
	value := func(reg string, d, n int) {
		b.op("set 0x%x, %s", uint32(pattern(8*d+n)), reg)
		if s.wide() {
			b.op("sllx %s, 32, %%g1", reg)
			b.op("or %s, %%g1, %s", reg, reg)
		}
		b.op("xor %s, %%o5, %s", reg, reg)
	}
	held := func(d int) []string {
		var regs []string
		for i := range 8 {
			regs = append(regs, fmt.Sprintf("%%l%d", i))
		}
		if d > 0 { // %i0 has the argument, and of the first window the caller owns the others
			for i := 1; i < 6; i++ {
				regs = append(regs, fmt.Sprintf("%%i%d", i))
			}
		}
		return regs
	}
	side := func() {
		b.op("ld %s, %%o5", at("%i0", 2*p+4))
		b.op("sub %%g0, %%o5, %%o5")
		b.op("add %%o5, %%o5, %%o5")
	}

	b.begin(ProbeSymbol)
	for d := range windowDepth {
		b.op("save %%sp, -%d, %%sp", frame)
		side()
		for n, r := range held(d) {
			value(r, d, n)
		}
		if d+1 < windowDepth {
			b.op("mov %%i0, %%o0")
		}
	}
	k := c.Control[0]
	b.op("%s %%%s, %s", k.Store, k.Name, at("%sp", s.own(back)))
	b.op("st %%g0, %s", at("%sp", s.own(bits)))
	if c.Stack.LimitWord != "" {
		b.op("set %s, %%o4", c.Stack.LimitWord)
		b.op("ld [%%o4], %%o3")
		b.op("st %%o3, %s", at("%sp", s.own(hold)))
	}
	b.note("the control word of this side")
	s.choose(b, k, "%o3")
	s.storeWord(b, "%o3", s.own(word))
	b.op("%s %s, %%%s", k.Load, at("%sp", s.own(word)), k.Name)

	b.note("switch, with the real one or with a twin that forgets a row")
	b.op("ld %s, %%o3", at("%i0", 2*p))
	b.op("%s [%%i0], %%o0", s.ld())
	b.op("%s %s, %%o1", s.ld(), at("%i0", p))
	done := b.local("back")
	for i := range rows {
		next := b.fresh()
		b.op("cmp %%o3, %d", i+1)
		b.op("bne %s", next)
		b.op("nop")
		b.op("call %s", b.twin(i+1))
		b.op("nop")
		b.op("ba %s", done)
		b.op("nop")
		b.label(next)
	}
	b.op("call %s", SwapSymbol)
	b.op("nop")
	b.label(done)

	b.note("a bit for every row that is not what this side put there")
	bit := func(n int) {
		b.op("ld %s, %%o2", at("%sp", s.own(bits)))
		b.op("set %d, %%o3", 1<<n)
		b.op("or %%o2, %%o3, %%o2")
		b.op("st %%o2, %s", at("%sp", s.own(bits)))
	}
	b.op("%s %%%s, %s", k.Store, k.Name, at("%sp", s.own(word)))
	low := s.own(word)
	if s.wide() {
		low += 4
	}
	b.op("ld %s, %%o4", at("%sp", low))
	b.op("set 0x%x, %%o3", k.Keep)
	b.op("and %%o4, %%o3, %%o4")
	s.choose(b, k, "%o3")
	ok := b.fresh()
	b.op("cmp %%o4, %%o3")
	b.op("be %s", ok)
	b.op("nop")
	bit(slices.Index(rows, k.Name))
	b.label(ok)
	b.op("%s %s, %%%s", k.Load, at("%sp", s.own(back)), k.Name)
	if c.Stack.LimitWord != "" {
		same := b.fresh()
		b.op("set %s, %%o4", c.Stack.LimitWord)
		b.op("ld [%%o4], %%o3")
		b.op("ld %s, %%o2", at("%sp", s.own(hold)))
		b.op("cmp %%o3, %%o2")
		b.op("be %s", same)
		b.op("st %%o2, [%%o4]")
		bit(slices.Index(rows, LimitRow))
		b.label(same)
	}
	b.note("then every window on the way out")
	for d := windowDepth - 1; d >= 0; d-- {
		side()
		b.op("mov 0, %%o4")
		for n, r := range held(d) {
			value("%o3", d, n)
			b.op("xor %%o3, %s, %%o3", r)
			b.op("or %%o4, %%o3, %%o4")
		}
		if s.wide() {
			b.op("srlx %%o4, 32, %%o3")
			b.op("or %%o4, %%o3, %%o4")
		}
		fine := b.fresh()
		b.op("cmp %%o4, 0")
		b.op("be %s", fine)
		b.op("nop")
		bit(WindowBit + d)
		b.label(fine)
		b.op("ld %s, %%i0", at("%sp", s.own(bits)))
		if d > 0 {
			b.note("the window above gets the answer so far")
			b.op("restore")
			b.op("st %%o0, %s", at("%sp", s.own(bits)))
		}
	}
	b.op("ret")
	b.op("restore")
	b.twins(rows, s.swapBody)
}

// choose puts the kept bits of this side's control word into reg; %i0 is the
// probe's argument.
func (s *sparc) choose(b *body, k Control, reg string) {
	first := b.fresh()
	b.op("ld %s, %%o2", at("%i0", 2*s.c.PointerBytes+4))
	b.op("cmp %%o2, 0")
	b.op("sethi %%hi(0x%x), %s", k.Patterns[0]&k.Keep, reg)
	b.op("be %s", first)
	b.op("nop")
	b.op("sethi %%hi(0x%x), %s", k.Patterns[1]&k.Keep, reg)
	b.label(first)
}

// storeWord stores a 32-bit value as the control word is laid out.
func (s *sparc) storeWord(b *body, reg string, off int) {
	b.op("%s %s, %s", s.st(), reg, at("%sp", off))
}

func (s *sparc) small(b *body) {
	b.begin(RowsSymbol)
	b.op("retl")
	b.op("mov %d, %%o0", len(s.c.Rows()))
	b.begin(SharedSymbol)
	b.op("retl")
	b.op("mov %d, %%o0", s.c.Shared())
	b.begin(AlignSymbol)
	if s.c.Stack.Bias != 0 {
		b.op("add %%sp, %d, %%o0", s.c.Stack.Bias)
	} else {
		b.op("mov %%sp, %%o0")
	}
	b.op("retl")
	b.op("and %%o0, %d, %%o0", s.c.Stack.Align-1)
	b.begin(ControlSymbol)
	k, low := s.c.Control[0], s.own(0)
	if s.wide() { // the low half of the word
		low += 4
	}
	b.op("save %%sp, -%d, %%sp", (s.c.Stack.FrameMin+8+s.c.Stack.Align-1)/s.c.Stack.Align*s.c.Stack.Align)
	b.op("%s %%%s, %s", k.Store, k.Name, at("%sp", s.own(0)))
	b.op("ld %s, %%i0", at("%sp", low))
	b.op("set 0x%x, %%l0", k.Keep)
	b.op("and %%i0, %%l0, %%i0")
	b.op("ret")
	b.op("restore")
}

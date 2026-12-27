package osgen

import (
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/asmframe"
)

// Param kinds of a seam function. The seam names no libc type (watch item
// (b) of Andrew's ruling on CP 7.13): Tartarus types in, one signed result
// word out, so the same header serves the owned libc later.
const (
	ParamPtr = iota // a pointer: already a full register on every CPU
	ParamI32        // t_i32
	ParamU32        // t_u32
)

// Param is one seam parameter. Wide means the kernel reads it as a full
// register (size_t, off_t): on x86_64 the thunk widens the 32-bit value
// first (zero-extends a t_u32, sign-extends a t_i32), since the SysV ABI
// leaves the upper half of a 32-bit argument undefined. On sparc64 the V9
// ABI has the caller extend, and the thunk extends again (one instruction):
// the kernel never reads a register the thunk did not fill. Every other
// argument is an int, a mode_t or a descriptor, which the kernel's own
// system-call entry truncates to its declared width, so it is not wide
// (review A3: open's flags and mode).
type Param struct {
	Name  string
	CType string
	Kind  int
	Wide  bool
}

// Func is one seam function t_os_sys_<Stem>: its os_decl name (Decl), its
// parameters, the libc headers and call of its wrapper, and what the
// result means. The result is t_isys (tartarus_sys.h, CP 8.13), a long,
// the width of the kernel's result
// register on every Linux CPU (32 bits on i386 and sparc, 64 on x86_64
// and sparc64):
// below 0 means the OS refused, and nothing else is promised (a raw call
// returns -errno, the C library -1). A function without a strict-C89 libc
// wrapper leaves Call empty and can interpret -errno.
type Func struct {
	Decl     string
	Stem     string
	Params   []Param
	Headers  []string
	Call     string
	NoReturn bool
	Result   string
	// RestorerArg (CP 7.15), when above 0, is the 0-based position at which
	// the SPARC kernels (sparc and sparc64) take the signal restorer's
	// address less 8 as an extra argument that is not a seam argument (their
	// rt_sigaction has five): the thunk shifts the seam arguments from that
	// position up one register and loads the generated restorer there.
	RestorerArg int
	// Writes (CP 9.14a) is the frame: how much the kernel may write behind each
	// pointer that is not const. The prover's stand-in for the typed label writes
	// that and nothing else, and the test on every lane that has the assembly
	// (internal/gates/asmframe.go) puts a pattern around it.
	Writes asmframe.Frame
}

// Symbol is the seam function's name.
func (f Func) Symbol() string { return "t_os_sys_" + f.Stem }

// Prototype is the seam declaration, without the trailing semicolon.
func (f Func) Prototype() string {
	ret := "t_isys "
	if f.NoReturn {
		ret = "void "
	}
	if len(f.Params) == 0 {
		return ret + f.Symbol() + "(void)"
	}
	ps := make([]string, len(f.Params))
	for i, p := range f.Params {
		sep := " "
		if strings.HasSuffix(p.CType, "*") {
			sep = ""
		}
		ps[i] = p.CType + sep + p.Name
	}
	prefix := ret + f.Symbol() + "("
	prototype := prefix + strings.Join(ps, ", ") + ")"
	if len(ps) > 1 && len(prototype) > 98 {
		i := len(ps) / 2
		prototype = prefix + strings.Join(ps[:i], ", ") + ",\n" +
			strings.Repeat(" ", len(prefix)) + strings.Join(ps[i:], ", ") + ")"
	}
	return prototype
}

// LibcPath is the generated wrapper of f.
func (f Func) LibcPath() string { return SliceDir + "/" + f.Symbol() + "_libc.c" }

// HasLibc reports whether the generator can emit a strict-C89 libc wrapper.
func (f Func) HasLibc() bool { return f.Call != "" }

// Funcs is the seam, in lanes.OSDeclFuncs order (TestSeamMatchesOSDecls).
var Funcs = []Func{
	{
		Decl: "open", Stem: "open",
		Params: []Param{{"path", "const char *", ParamPtr, false}, {"flags", "t_i32", ParamI32, false}, {"mode", "t_u32", ParamU32, false}},
		// sys/types.h: mode_t (strict C89 declares it there on glibc and musl).
		Headers: []string{"fcntl.h", "sys/types.h"},
		Call:    "(t_isys)open(path, (int)flags, (mode_t)mode)",
		Result:  "the new descriptor",
	},
	{
		Decl: "read", Stem: "read",
		Params:  []Param{{"fd", "t_i32", ParamI32, false}, {"buf", "t_u8 *", ParamPtr, false}, {"n", "t_u32", ParamU32, true}},
		Headers: []string{"unistd.h"},
		Call:    "(t_isys)read((int)fd, buf, (size_t)n)",
		Result:  "the count read, at most n",
		Writes:  asmframe.Frame{"buf": "n"},
	},
	{
		Decl: "write", Stem: "write",
		Params:  []Param{{"fd", "t_i32", ParamI32, false}, {"buf", "const t_u8 *", ParamPtr, false}, {"n", "t_u32", ParamU32, true}},
		Headers: []string{"unistd.h"},
		Call:    "(t_isys)write((int)fd, buf, (size_t)n)",
		Result:  "the count written, at most n",
	},
	{
		Decl: "close", Stem: "close",
		Params:  []Param{{"fd", "t_i32", ParamI32, false}},
		Headers: []string{"unistd.h"},
		Call:    "(t_isys)close((int)fd)",
		Result:  "0",
	},
	{
		Decl: "lseek", Stem: "lseek",
		Params: []Param{{"fd", "t_i32", ParamI32, false}, {"off", "t_i32", ParamI32, true}, {"whence", "t_i32", ParamI32, false}},
		// sys/types.h: off_t, the C library's own width; the result fits
		// long on every Linux CPU (the kernel's off_t is long).
		Headers: []string{"sys/types.h", "unistd.h"},
		Call:    "(t_isys)lseek((int)fd, (off_t)off, (int)whence)",
		Result:  "the new position",
	},
	{
		Decl: "unlink", Stem: "unlink",
		Params:  []Param{{"path", "const char *", ParamPtr, false}},
		Headers: []string{"unistd.h"},
		Call:    "(t_isys)unlink(path)",
		Result:  "0",
	},
	{
		Decl: "getpid", Stem: "getpid",
		Headers: []string{"unistd.h"},
		Call:    "(t_isys)getpid()",
		Result:  "the process id",
	},
	{
		// _exit's stem drops the underscore: t_os_sys__exit would begin a
		// double underscore inside the name.
		Decl: "_exit", Stem: "exit",
		Params:   []Param{{"code", "t_i32", ParamI32, false}},
		Headers:  []string{"unistd.h"},
		Call:     "_exit((int)code)",
		NoReturn: true,
		Result:   "never returns; ends the process with status code (no atexit, no flush)",
	},
	{
		Decl: "clock_gettime", Stem: "clock_gettime",
		Params: []Param{{"id", "t_i32", ParamI32, false}, {"tp", "t_isys *", ParamPtr, false}},
		Result: "0 with seconds and nanoseconds in tp[0] and tp[1]",
		Writes: asmframe.Frame{"tp": "2"},
	},
	{
		Decl: "nanosleep", Stem: "nanosleep",
		Params: []Param{{"req", "const t_isys *", ParamPtr, false}, {"rem", "t_isys *", ParamPtr, false}},
		Result: "0 after a relative delay; req and optional rem are seconds/nanoseconds pairs",
		Writes: asmframe.Frame{"rem": "2"},
	},
	{
		// WAIT and WAKE, all that core/t_os asks for, only read the words, and so the
		// pointers are const. The operations with priority inheritance and WAKE_OP
		// write there: one that is ever used needs a prototype and a frame of its own.
		Decl: "futex", Stem: "futex",
		Params: []Param{
			{"word", "const volatile t_u32 *", ParamPtr, false}, {"op", "t_i32", ParamI32, false},
			{"val", "t_u32", ParamU32, false}, {"timeout", "const t_isys *", ParamPtr, false},
			{"word2", "const volatile t_u32 *", ParamPtr, false}, {"val3", "t_u32", ParamU32, false},
		},
		Result: "0 when woken or the number notified; WAIT takes a seconds/nanoseconds pair",
	},
	{
		// CP 7.15. act and old point to the kernel's rt_sigaction record
		// (t_os_sys_sigact_t: handler, flags, restorer, 64-bit mask, the
		// same order on every Linux CPU here); size is that mask's byte
		// count, 8. The records are generated per CPU (t_os_sys_sigact).
		Decl: "rt_sigaction", Stem: "rt_sigaction",
		Params: []Param{
			{"sig", "t_i32", ParamI32, false}, {"act", "const void *", ParamPtr, false},
			{"old", "void *", ParamPtr, false}, {"size", "t_u32", ParamU32, true},
		},
		Result:      "0 after the action of sig is replaced by *act (when act is not NULL) and the previous one stored in *old (when old is not NULL)",
		RestorerArg: 3,
		Writes:      asmframe.Frame{"old": "3*word + 8"},
	},
	{
		// CP 9.16: t_os_raise sends to the thread that calls it, so the signal
		// is handled before the call returns, however many threads run.
		Decl: "gettid", Stem: "gettid",
		Params: nil,
		Result: "the id of the calling thread",
	},
	{
		Decl: "tgkill", Stem: "tgkill",
		Params: []Param{{"pid", "t_i32", ParamI32, false}, {"tid", "t_i32", ParamI32, false}, {"sig", "t_i32", ParamI32, false}},
		Result: "0 after the kernel signal number sig is sent to thread tid of process pid",
	},
	{
		Decl: "pipe2", Stem: "pipe2",
		Params: []Param{{"fds", "t_i32 *", ParamPtr, false}, {"flags", "t_i32", ParamI32, false}},
		Result: "0 with the read end in fds[0] and the write end in fds[1]",
		Writes: asmframe.Frame{"fds": "2"},
	},
	// CP 7.17: sockets and readiness. addr and its length are the kernel's
	// sockaddr bytes (the Linux sockaddr_in or sockaddr_in6 layout, packed
	// by t_os_addr_pack in t_os.c); no libc type crosses the seam. The
	// socket calls are direct system calls on every CPU here (i386 since
	// Linux 4.3, SPARC always), so no socketcall multiplexer; accept4,
	// because i386 has no plain accept.
	{
		Decl: "socket", Stem: "socket",
		Params: []Param{{"domain", "t_i32", ParamI32, false}, {"type", "t_i32", ParamI32, false}, {"protocol", "t_i32", ParamI32, false}},
		Result: "the new socket descriptor",
	},
	{
		Decl: "bind", Stem: "bind",
		Params: []Param{{"fd", "t_i32", ParamI32, false}, {"addr", "const void *", ParamPtr, false}, {"len", "t_u32", ParamU32, false}},
		Result: "0 after the socket fd is bound to the len bytes of addr",
	},
	{
		Decl: "listen", Stem: "listen",
		Params: []Param{{"fd", "t_i32", ParamI32, false}, {"backlog", "t_i32", ParamI32, false}},
		Result: "0 after the socket fd accepts connections",
	},
	{
		Decl: "accept4", Stem: "accept4",
		Params: []Param{
			{"fd", "t_i32", ParamI32, false}, {"addr", "void *", ParamPtr, false},
			{"len", "t_u32 *", ParamPtr, false}, {"flags", "t_i32", ParamI32, false},
		},
		Result: "the connection's new descriptor, with the peer's address in addr and its length in *len (at most the *len given)",
		Writes: asmframe.Frame{"addr": "*len", "len": "1"},
	},
	{
		Decl: "connect", Stem: "connect",
		Params: []Param{{"fd", "t_i32", ParamI32, false}, {"addr", "const void *", ParamPtr, false}, {"len", "t_u32", ParamU32, false}},
		Result: "0 once the socket fd is connected to the len bytes of addr",
	},
	{
		Decl: "sendto", Stem: "sendto",
		Params: []Param{
			{"fd", "t_i32", ParamI32, false}, {"buf", "const t_u8 *", ParamPtr, false},
			{"n", "t_u32", ParamU32, true}, {"flags", "t_i32", ParamI32, false},
			{"addr", "const void *", ParamPtr, false}, {"len", "t_u32", ParamU32, false},
		},
		Result: "the count sent, at most n, to addr (NULL with len 0: the connected peer)",
	},
	{
		Decl: "recvfrom", Stem: "recvfrom",
		Params: []Param{
			{"fd", "t_i32", ParamI32, false}, {"buf", "t_u8 *", ParamPtr, false},
			{"n", "t_u32", ParamU32, true}, {"flags", "t_i32", ParamI32, false},
			{"addr", "void *", ParamPtr, false}, {"len", "t_u32 *", ParamPtr, false},
		},
		Result: "the count received, at most n, with the sender's address in addr and its length in *len when addr is not NULL",
		Writes: asmframe.Frame{"buf": "n", "addr": "*len", "len": "1"},
	},
	{
		Decl: "shutdown", Stem: "shutdown",
		Params: []Param{{"fd", "t_i32", ParamI32, false}, {"how", "t_i32", ParamI32, false}},
		Result: "0 after the socket fd's reading, writing or both are shut down",
	},
	{
		// The level and name of SO_ERROR differ on SPARC: t_os_sys_sockopt
		// holds them per CPU (generated into this function's file).
		Decl: "getsockopt", Stem: "getsockopt",
		Params: []Param{
			{"fd", "t_i32", ParamI32, false}, {"level", "t_i32", ParamI32, false},
			{"name", "t_i32", ParamI32, false}, {"val", "void *", ParamPtr, false},
			{"len", "t_u32 *", ParamPtr, false},
		},
		Result: "0 with the option's value in val and its length in *len",
		// A few options, such as TCP_ZEROCOPY_RECEIVE, take an address inside val and
		// write there too. The frame does not hold for those; core/t_os asks for
		// SO_ERROR alone, which writes the one int.
		Writes: asmframe.Frame{"val": "*len", "len": "1"},
	},
	{
		// arg is a number for F_GETFL and F_SETFL, all that core/t_os asks for. The
		// commands that take an address there cannot go through this prototype.
		Decl: "fcntl", Stem: "fcntl",
		Params:  []Param{{"fd", "t_i32", ParamI32, false}, {"cmd", "t_i32", ParamI32, false}, {"arg", "t_u32", ParamU32, true}},
		Headers: []string{"fcntl.h"},
		// The C library reads the variadic argument as a full word.
		Call:   "(t_isys)fcntl((int)fd, (int)cmd, (unsigned long)arg)",
		Result: "the result of command cmd (F_GETFL: the status flags; F_SETFL: 0)",
	},
	{
		// fds is an array of n kernel pollfd records (int descriptor,
		// short events, short revents; the same layout on every Linux CPU).
		// Thunk-only (CP 7.17): a C library path would convert the
		// untyped array back to struct pollfd (MISRA C:2025 Rule 11.5),
		// and the thunk reads -errno (EINTR).
		Decl: "poll", Stem: "poll",
		Params: []Param{{"fds", "void *", ParamPtr, false}, {"n", "t_u32", ParamU32, false}, {"timeout", "t_i32", ParamI32, false}},
		Result: "the number of records with events in revents, 0 on timeout (timeout in milliseconds, -1: none)",
		// The whole records: the kernel writes revents alone, and a size has no
		// way to say "these two bytes of every eight".
		Writes: asmframe.Frame{"fds": "n*8"},
	},
	{
		Decl: "sched_getaffinity", Stem: "sched_getaffinity",
		Params: []Param{{"pid", "t_i32", ParamI32, false}, {"size", "t_u32", ParamU32, true}, {"mask", "t_usys *", ParamPtr, false}},
		Result: "number of mask bytes written",
		Writes: asmframe.Frame{"mask": "size bytes"},
	},
	{
		Decl: "sched_setaffinity", Stem: "sched_setaffinity",
		Params: []Param{{"pid", "t_i32", ParamI32, false}, {"size", "t_u32", ParamU32, true}, {"mask", "const t_usys *", ParamPtr, false}},
		Result: "zero on success",
	},
}

// Frames are the frames of the typed labels, by the label's name.
func Frames() asmframe.Frames {
	out := asmframe.Frames{}
	for _, f := range Funcs {
		if len(f.Writes) > 0 {
			out[f.LabelSymbol()] = f.Writes
		}
	}
	return out
}

// Unframed are the functions of the CPU files that write where no frame can say,
// each with the place. A proof may not call one (internal/gates/asmframe.go).
func Unframed() map[string]string {
	out := map[string]string{"t_os_sys_call": "behind an address that it gets as an integer"}
	for _, s := range FlagSignals() {
		out[s.Symbol()] = "through t_os_sys_sigslot"
	}
	return out
}

// FuncByDecl returns the seam function of an os_decl name.
func FuncByDecl(decl string) (Func, bool) {
	for _, f := range Funcs {
		if f.Decl == decl {
			return f, true
		}
	}
	return Func{}, false
}

// Signal is one signal core/t_os can watch, ignore or raise (CP 7.15,
// Q39b): a handler row per CPU names it, and its number on that CPU is the
// kernel's (SPARC numbers USR1 and USR2 differently), derived from the
// image's UAPI signal header like the system-call numbers. A Flag signal
// has a generated handler body t_os_sys_<Stem> whose only effect is to
// store 1 into the flag word C registered in its slot; the others can only
// be ignored, restored to the default or raised.
type Signal struct {
	Stem   string
	Kernel string
	Flag   bool
}

// Symbol is the handler body's name (Flag signals only).
func (s Signal) Symbol() string { return "t_os_sys_" + s.Stem }

// Signals is the signal model, in t_os_signal_t order (core/t_os/t_os.h):
// the generated number table and the C enum share it. The six Flag
// signals come first, so slot i and record i belong to signal i.
var Signals = []Signal{
	{"sig_int", "SIGINT", true},
	{"sig_term", "SIGTERM", true},
	{"sig_hup", "SIGHUP", true},
	{"sig_usr1", "SIGUSR1", true},
	{"sig_usr2", "SIGUSR2", true},
	{"sig_alrm", "SIGALRM", true},
	{"sig_pipe", "SIGPIPE", false},
}

// The restorer (CP 7.15): the kernel returns from a handler into it, and it
// makes the rt_sigreturn call. Its row is a handler row with target
// restorer, and its file also holds the per-CPU signal tables.
const (
	RestorerStem = "sigreturn"
	RestorerCall = "rt_sigreturn"
)

// RestorerSymbol is the restorer's name.
func RestorerSymbol() string { return "t_os_sys_" + RestorerStem }

// SARestorer is the sa_flags bit that tells the kernel to return through the
// record's restorer field, per CPU; 0 where the kernel takes the restorer as
// a call argument instead (SPARC, Func.RestorerArg) and has no such bit.
// The doctor probe doc-os-syscalls checks each value against the image's
// UAPI signal header (SA_RESTORER defined with this value, or not defined).
var SARestorer = map[string]uint32{
	"x86_64":  0x04000000,
	"i386":    0x04000000,
	"sparc":   0,
	"sparc64": 0,
}

// SASigInfo is the sa_flags bit that makes the kernel build the rt signal
// frame rt_sigreturn unwinds, per CPU (CP 7.15). The i386 and 32-bit SPARC
// kernels build the old frame without it, which the restorer's
// rt_sigreturn cannot unwind; x86_64 and sparc64 always build the rt frame,
// and the bit is set there too for one rule. doc-os-syscalls checks each
// value against the CPU's UAPI signal header, or asm-generic/signal-defs.h
// where the CPU's header takes the generic value.
var SASigInfo = map[string]uint32{
	"x86_64":  0x4,
	"i386":    0x4,
	"sparc":   0x200,
	"sparc64": 0x200,
}

// SAFlags is the sa_flags of a CPU's flag records: SA_SIGINFO, and
// SA_RESTORER where the kernel reads the restorer from the record.
func SAFlags(cpu string) uint32 { return SASigInfo[cpu] | SARestorer[cpu] }

// FlagSignals returns the Flag signals, in Signals order.
func FlagSignals() []Signal {
	var out []Signal
	for _, s := range Signals {
		if s.Flag {
			out = append(out, s)
		}
	}
	return out
}

// SignalByStem returns the signal of a handler row's function name.
func SignalByStem(stem string) (Signal, bool) {
	for _, s := range Signals {
		if s.Stem == stem {
			return s, true
		}
	}
	return Signal{}, false
}

package osgen

import "strings"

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
// result means. The result is long, the width of the kernel's result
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
}

// Symbol is the seam function's name.
func (f Func) Symbol() string { return "t_os_sys_" + f.Stem }

// Prototype is the seam declaration, without the trailing semicolon.
func (f Func) Prototype() string {
	ret := "long "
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
		Call:    "(long)open(path, (int)flags, (mode_t)mode)",
		Result:  "the new descriptor",
	},
	{
		Decl: "read", Stem: "read",
		Params:  []Param{{"fd", "t_i32", ParamI32, false}, {"buf", "t_u8 *", ParamPtr, false}, {"n", "t_u32", ParamU32, true}},
		Headers: []string{"unistd.h"},
		Call:    "(long)read((int)fd, buf, (size_t)n)",
		Result:  "the count read, at most n",
	},
	{
		Decl: "write", Stem: "write",
		Params:  []Param{{"fd", "t_i32", ParamI32, false}, {"buf", "const t_u8 *", ParamPtr, false}, {"n", "t_u32", ParamU32, true}},
		Headers: []string{"unistd.h"},
		Call:    "(long)write((int)fd, buf, (size_t)n)",
		Result:  "the count written, at most n",
	},
	{
		Decl: "close", Stem: "close",
		Params:  []Param{{"fd", "t_i32", ParamI32, false}},
		Headers: []string{"unistd.h"},
		Call:    "(long)close((int)fd)",
		Result:  "0",
	},
	{
		Decl: "lseek", Stem: "lseek",
		Params: []Param{{"fd", "t_i32", ParamI32, false}, {"off", "t_i32", ParamI32, true}, {"whence", "t_i32", ParamI32, false}},
		// sys/types.h: off_t, the C library's own width; the result fits
		// long on every Linux CPU (the kernel's off_t is long).
		Headers: []string{"sys/types.h", "unistd.h"},
		Call:    "(long)lseek((int)fd, (off_t)off, (int)whence)",
		Result:  "the new position",
	},
	{
		Decl: "unlink", Stem: "unlink",
		Params:  []Param{{"path", "const char *", ParamPtr, false}},
		Headers: []string{"unistd.h"},
		Call:    "(long)unlink(path)",
		Result:  "0",
	},
	{
		Decl: "getpid", Stem: "getpid",
		Headers: []string{"unistd.h"},
		Call:    "(long)getpid()",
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
		Params: []Param{{"id", "t_i32", ParamI32, false}, {"tp", "long *", ParamPtr, false}},
		Result: "0 with seconds and nanoseconds in tp[0] and tp[1]",
	},
	{
		Decl: "nanosleep", Stem: "nanosleep",
		Params: []Param{{"req", "const long *", ParamPtr, false}, {"rem", "long *", ParamPtr, false}},
		Result: "0 after a relative delay; req and optional rem are seconds/nanoseconds pairs",
	},
	{
		Decl: "futex", Stem: "futex",
		Params: []Param{
			{"word", "const volatile t_u32 *", ParamPtr, false}, {"op", "t_i32", ParamI32, false},
			{"val", "t_u32", ParamU32, false}, {"timeout", "const long *", ParamPtr, false},
			{"word2", "const volatile t_u32 *", ParamPtr, false}, {"val3", "t_u32", ParamU32, false},
		},
		Result: "0 when woken or the number notified; WAIT takes a seconds/nanoseconds pair",
	},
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

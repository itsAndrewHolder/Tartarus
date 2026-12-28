package e2e

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

// TestDivIntMinRandom holds the check against what really happens (CP 9.19): it
// writes random functions, runs each with every combination of numbers at the
// ends of its types, and wants a finding wherever the smallest number met a
// minus or a -1. It found what no reviewer had seen: case -1 of an unsigned
// number. The other direction is not asked, because no run shows that something
// can never happen.
func TestDivIntMinRandom(t *testing.T) {
	t.Parallel()
	_, image, _ := requireE2E(t)
	for name, one := range map[string]struct {
		cxx                              bool
		compliance, std, compiler, other string
		text                             string // what GCC calls a source without macros: it names their lines in the header
	}{
		"C":   {false, contract.ComplianceGNU17Linux, "gnu17", "clang-20", "gcc", "cpp-output"},
		"C++": {true, contract.ComplianceGnuxx20Linux, "gnu++20", "clang++-20", "g++", "c++-cpp-output"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			const functions = 700
			source, drive := randomDivisions(919, functions, one.cxx)
			release := acquireProcessSlot(t)
			defer release()
			said := map[int]bool{}
			for _, d := range lintProbe(t, image, one.compliance, one.std, "pure", divHeader, source) {
				if d.RuleID == divIntMin || d.RuleID == "T-M25-D4-14" { // the second one names an unchecked divisor
					said[d.Line] = true
				}
			}
			dir, ext := t.TempDir(), ".c"
			if one.cxx {
				ext = ".cpp"
			}
			for file, body := range map[string]string{"probe.h": divHeader, "probe" + ext: source, "drive" + ext: drive} {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			// The sanitizer ends a run at any other fault. A place that Clang or GCC works out by itself is refused there.
			with := " -std=" + one.std + " -I/opt/tartarus/include/lanes/analysis -I/opt/tartarus/include"
			compile := one.compiler + with
			out, stderr, err := runTool(t, 5*time.Minute, image, dir, "sh", "-c", "cd /workspace/src && "+
				compile+" -DRUN -O1 -w -fsanitize=signed-integer-overflow,shift,integer-divide-by-zero -fsanitize-trap=all probe"+ext+" drive"+ext+" -o /tmp/run && /tmp/run && "+
				"{ "+compile+" -fsyntax-only -Winteger-overflow probe"+ext+"; "+one.other+with+" -E probe"+ext+" | "+one.other+with+" -fsyntax-only -x "+one.text+" -; } 2>&1 | sed -n 's/^probe[^:]*:\\([0-9]*\\):.*overflow in expression.*/refused \\1/p'")
			if err != nil {
				t.Fatalf("%v: %.2000s", err, stderr)
			}
			var met []int
			for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
				what, number, _ := strings.Cut(line, " ")
				at, err := strconv.Atoi(number)
				if err != nil {
					t.Fatalf("%q", line)
				}
				if what == "refused" {
					said[at] = true
				} else {
					met = append(met, at)
				}
			}
			if len(met) < functions/10 {
				t.Errorf("only %d places met the fault: the functions ask too little", len(met))
			}
			lines := strings.Split(source, "\n")
			for _, at := range met {
				if said[at] {
					continue
				}
				from, to := at-1, at
				for !divRandomTop.MatchString(lines[from]) {
					from--
				}
				for to < len(lines) && !divRandomTop.MatchString(lines[to]) {
					to++
				}
				t.Errorf("a run met the smallest number here, and there is no finding: %s\n%s", lines[at-1], strings.Join(lines[from:to], " "))
			}
		})
	}
}

var divRandomTop = regexp.MustCompile(`^t_i32 f\d+\(`)

// divHeader has the three operations. In a run each one notes its line and stops
// where the fault would be.
const divHeader = `#include "tartarus_types.h"
typedef long t_i64;
typedef unsigned long t_u64;
struct pair { t_i32 x; t_i32 y; };
union mix { t_i32 w; t_u32 u; t_i16 h[2]; };
struct row { t_i32 x; t_i32 : 5; t_i32 y; t_i32 z; };
#ifdef __cplusplus
struct kid : pair { t_i32 z; };
struct deep : kid { t_i32 w; };
struct cut : pair { t_i32 u; t_i32 : 3; t_i32 v; };
#endif
#ifdef RUN
#include <setjmp.h>
extern sigjmp_buf out;
extern int hit[];
#define t_assert(c) ((c) ? (void)0 : siglongjmp(out, 1))
#define SIGNED(T) ((T)-1 < (T)1)
#define SMALLEST(T) ((T)((unsigned __int128)1 << (sizeof(T) * 8 - 1)))
#define MET(line) (hit[line] = 1, siglongjmp(out, 1))
#define ENDS siglongjmp(out, 1)
#define BOTH(a, b, op) (__extension__({ __typeof__(+(a)) a_ = (a); __typeof__(+(b)) b_ = (b); typedef __typeof__(a_ / b_) C_; if (b_ == 0) siglongjmp(out, 1); if (SIGNED(C_) && (C_)a_ == SMALLEST(C_) && (C_)b_ == (C_)-1) MET(__LINE__); a_ op b_; }))
#define DIV(a, b) BOTH(a, b, /)
#define REM(a, b) BOTH(a, b, %)
#define NEG(a) (__extension__({ __typeof__(+(a)) a_ = (a); if (SIGNED(__typeof__(a_)) && a_ == SMALLEST(__typeof__(a_))) MET(__LINE__); -a_; }))
#else
void t_assert(int c);
#define ENDS for (;;) { }
#define DIV(a, b) ((a) / (b))
#define REM(a, b) ((a) % (b))
#define NEG(a) (-(a))
#endif
`

const divHelpers = `#include "probe.h"
static t_i32 g;
t_i32 sink;
static const struct row one1 = {5, -1, 7};
static const struct row rows1[3] = {{1, -1, 3}, {2, 5, 4}, {9, 6, 2}};
#ifdef __cplusplus
constexpr cut one2 = {{4, -1}, 7, -1};
constexpr cut rows2[3] = {{{1, 1}, 2, -1}, {{3, 1}, 3, 5}, {{-1, 1}, 4, 6}};
struct pick { t_i32 k; t_i32 operator()(t_i32 a, t_i32 b) const { return (a > k) ? b : 1; } };
struct even { virtual t_i32 up(t_i32 v) const { return (v > 0) ? v : 1; } virtual ~even() = default; };
struct odd final : even { t_i32 up(t_i32 v) const override { return v; } };
static const odd both{};
static const even &seen = both;
struct guard { t_i32 v; ~guard() { g = v; } };
#endif
static t_i32 h0(t_i32 v) { return (v > 0) ? v : 1; }
static t_i32 h1(t_i32 v) { if (v < -5) { return -5; } return v; }
static t_i32 h2(t_i32 v) { return (t_i32)((v != -1) && (v != 0)); }
static t_i32 h3(t_i32 v) { t_i32 k = v; if (v == 7) { k = -1; } return k; }
static t_i32 h4(t_i32 v) { static t_i32 last; const t_i32 o = last; last = v; return o; }
static t_i32 h5(t_i32 v) { if (v < 3) { v = 3; } if (v > 90) { return -v; } return v - 4; }
static t_bool k0(t_i32 a, t_i32 b) { return (t_bool)((b != 0) && !((b == -1) && (a < -2147483647))); }
static t_bool k1(t_i32 a, t_i32 b) { if (a <= b) { return 0; } return (t_bool)(b >= 0); }
static t_bool k2(t_u32 a, t_i32 b) { return (t_bool)((a > 1U) || (b > 1)); }
static void w0(t_i32 *v) { if (*v < 0) { *v = 0; } }
static void w1(t_i32 *v) { *v = -1; }
static void stop(void) { sink = 3; ENDS; }
static void z0(t_i32 v) { if (v <= 0) { stop(); } }
static void z1(t_i32 v) { if (v == -1) { sink = 1; ENDS; } }
static void z2(t_i32 v) { if (v > 3) { stop(); } }
void reset(void);
void reset(void) { g = 1; sink = 0; }
`

// The numbers in the functions, and those that they are called with.
var (
	divNumbers = strings.Fields("0 1 2 3 5 7 -1 -2 -3 -7 8 127 -128 255 2147483647 -2147483647 (-2147483647-1) 1U 0U 4294967295U 2147483648U 6U -1L 0L 2147483648L '\\1'")
	divSmall   = strings.Fields("0 1 2 3 -1 -2 5 1U 2U")
	divTypes   = strings.Fields("t_i32 t_i32 t_i32 t_i32 t_i32 t_i32 t_u32 t_u32 t_u32 t_i8 t_u8 t_i16 t_u16 t_i64 t_u64")
	divConst   = strings.Fields("one1.x one1.y one1.z rows1[(t_u32)p0%3U].x rows1[(t_u32)p1%3U].y rows1[(t_u32)p2%3U].z one2.u one2.v rows2[(t_u32)p0%3U].u rows2[(t_u32)p1%3U].v")
	divGiven   = map[string]string{
		"t_i32": "0 1 2 3 5 6 7 8 127 255 -1 -2 -3 -7 -128 2147483647 -2147483647 -2147483647-1",
		"t_u32": "0 1 2 3 5 6 7 8 127 255 2147483647 2147483648U 4294967295U 4294967294U 2147483649U",
		"t_i8":  "0 1 2 5 7 127 -1 -2 -7 -128",
		"t_u8":  "0 1 2 5 7 127 128 254 255",
		"t_i16": "0 1 2 7 255 -1 -2 -128 32767 -32768",
		"t_u16": "0 1 2 7 255 65535 32768",
		"t_i64": "0 1 2 7 -1 -2 2147483647 -2147483648L 2147483648L 9223372036854775807L -9223372036854775807L-1",
		"t_u64": "0 1 2 7 255 4294967295U 2147483648U 18446744073709551615UL 9223372036854775808UL",
	}
)

// randomDivisions writes the functions, each division on a line of its own, and
// the program that calls them. The same seed gives the same text.
func randomDivisions(seed uint64, count int, cxx bool) (source, drive string) {
	random := rand.New(rand.NewPCG(seed, 19))
	var functions, calls, declared strings.Builder
	functions.WriteString(divHelpers)
	for i := range count {
		w := &divWriter{Rand: random, cxx: cxx}
		var params, types []string
		for k := range 3 {
			kind, name := w.pick(divTypes), fmt.Sprintf("p%d", k)
			w.declare(kind, name)
			params, types = append(params, kind+" "+name), append(types, kind)
		}
		if w.chance(60) { // a place in a constant table
			known := w.pick(divConst[:6])
			if cxx {
				known = w.pick(divConst)
			}
			w.places, w.fixed = append(w.places, known), append(w.fixed, known)
		}
		body := w.statements(3 + w.IntN(6))
		fmt.Fprintf(&functions, "t_i32 f%d(%s) { %s%s return (t_i32)(%s); }\n", i, strings.Join(params, ", "), w.top.String(), body, w.target())
		fmt.Fprintf(&declared, "t_i32 f%d(%s);\n", i, strings.Join(types, ", "))
		calls.WriteString("    {\n        volatile unsigned i0, i1, i2;\n")
		loops := ""
		for k, kind := range types {
			fmt.Fprintf(&calls, "        static const %[1]s x%[2]d[] = {(%[1]s)(%[3]s)};\n", kind, k, strings.ReplaceAll(divGiven[kind], " ", "), ("+kind+")("))
			loops += fmt.Sprintf("for (i%[1]d = 0; i%[1]d < sizeof x%[1]d / sizeof x%[1]d[0]; i%[1]d = i%[1]d + 1) ", k)
		}
		fmt.Fprintf(&calls, "        %s{ reset(); if (sigsetjmp(out, 0) == 0) (void)f%d(x0[i0], x1[i1], x2[i2]); }\n    }\n", loops, i)
	}
	source = functions.String()
	places := strings.Count(source, "\n") + 2
	drive = fmt.Sprintf(`#include "probe.h"
#include <signal.h>
#include <stdio.h>
#include <string.h>
sigjmp_buf out;
int hit[%[1]d];
void reset(void);
static void ended(int s) { (void)s; siglongjmp(out, 1); }
%[2]sint main(void)
{
    struct sigaction sa;
    int i;
    memset(&sa, 0, sizeof sa);
    sa.sa_handler = ended;
    sa.sa_flags = SA_NODEFER;
    sigaction(SIGILL, &sa, 0);
    sigaction(SIGTRAP, &sa, 0);
    sigaction(SIGFPE, &sa, 0);
%[3]s    for (i = 0; i < %[1]d; i++) if (hit[i]) printf("met %%d\n", i);
    return 0;
}
`, places, declared.String(), calls.String())
	return source, drive
}

// divWriter writes one function. What a block declares ends with the block.
type divWriter struct {
	*rand.Rand
	cxx          bool
	names, loops int
	depth        int
	places       []string // what can be read, and
	fixed        []string // what of it nobody writes to
	ints         []string // the variables of type t_i32
	objects      []string // the objects with base classes
	pairs        []string // the plain structs that can be copied as a whole
	top          strings.Builder
}

func (w *divWriter) pick(from []string) string      { return from[w.IntN(len(from))] }
func (w *divWriter) one(from ...string) string      { return w.pick(from) }
func (w *divWriter) chance(percent int) bool        { return w.IntN(100) < percent }
func (w *divWriter) name(kind string) string        { w.names++; return kind + strconv.Itoa(w.names) }
func (w *divWriter) small(d int) string             { return w.number(max(d, 1)) }
func (w *divWriter) f(form string, a ...any) string { return fmt.Sprintf(form, a...) }

func (w *divWriter) declare(kind, name string) {
	w.places = append(w.places, name)
	if kind == "t_i32" {
		w.ints = append(w.ints, name)
	}
}

// target is what a write may go to, or nothing.
func (w *divWriter) writable() string {
	for range 20 {
		if p := w.pick(w.places); !slices.Contains(w.fixed, p) {
			return p
		}
	}
	return "g"
}

func (w *divWriter) addressed() string {
	for range 20 {
		if len(w.ints) == 0 {
			break
		}
		if p := w.pick(w.ints); !slices.Contains(w.fixed, p) {
			return p
		}
	}
	return "g"
}

func (w *divWriter) number(d int) string {
	r := w.IntN(1000)
	switch {
	case d > 2 || r < 420:
		return w.pick(w.places)
	case r >= 905 && r < 950 && w.cxx: // calls whose body or first argument is not where it seems to be
		form := w.one("pick{2}((t_i32)%s, (t_i32)%s)", "[](t_i32 a, t_i32 b) { return (a != -1) ? b : a; }((t_i32)%s, (t_i32)%s)",
			"(seen.up((t_i32)%s) + (t_i32)(0 * %s))", "(both.up((t_i32)%s) | (t_i32)(0 & %s))")
		return w.f(form, w.number(d+1), w.number(d+1))
	case r < 550:
		return w.pick(divNumbers)
	case r < 600:
		return w.f("(%s %s %s)", w.number(d+1), w.one("/", "%"), w.one("2", "3", "-2", "5", "7", "-7", "2U", "8"))
	case r < 800:
		right := w.pick(divNumbers)
		if w.chance(40) {
			right = w.number(d + 1)
		}
		return w.f("(%s %s %s)", w.number(d+1), w.one("+", "-", "*", "&", "|", "^", "-", "&", "|"), right)
	case r < 840:
		return w.f("(%s %s %s)", w.number(d+1), w.one("<<", ">>"), w.one("1", "2", "7", "1U"))
	case r < 900:
		return w.f("((%s)%s)", w.pick(divTypes), w.number(d+1))
	case r < 930:
		return w.f("(~%s)", w.number(d+1))
	case r < 960:
		return w.f("(%s ? %s : %s)", w.truth(d+1), w.number(d+1), w.number(d+1))
	case r < 975:
		return w.f("h%d(%s)", w.IntN(6), w.number(d+1))
	case r < 985 && d == 0:
		p := w.writable()
		return w.one("("+p+")++", "("+p+")--", "++("+p+")", "("+p+" = "+w.number(2)+")", "("+p+" -= "+w.pick(divSmall)+")")
	}
	return w.f("((t_bool)(%s))", w.truth(d+1))
}

func (w *divWriter) truth(d int) string {
	r := w.IntN(1000)
	switch {
	case d > 3:
		return w.pick(w.places)
	case r < 12 && w.cxx:
		return w.f("(guard{(t_i32)%s}.v > 0)", w.number(2))
	case r < 30:
		return w.f("((t_bool)(%s) %s %s)", w.truth(d+1), w.one("==", "!="), w.one("1", "0", "1U"))
	case r < 50:
		return w.f("(%s ? %s : %s)", w.truth(d+1), w.truth(d+1), w.truth(d+1))
	case r < 60:
		return w.f("k%d(%s, %s)", w.IntN(3), w.number(2), w.number(2))
	case r < 75 && d == 0:
		return w.f("((%s = %s) %s %s)", w.writable(), w.number(1), w.one(">", "!=", "<", "=="), w.pick(divSmall))
	case r < 320 && d < 2:
		return w.f("(%s %s %s)", w.truth(d+1), w.one("&&", "||"), w.truth(d+1))
	case r < 360:
		return w.f("(!%s)", w.truth(d+1))
	case r < 420:
		return w.f("(%s)", w.number(2))
	}
	left, right := w.small(0), w.pick(divNumbers)
	if w.chance(40) {
		right = w.small(0)
	}
	if w.chance(15) {
		left, right = right, left
	}
	return w.f("(%s %s %s)", left, w.one("<", "<=", ">", ">=", "==", "!="), right)
}

func (w *divWriter) target() string {
	side := func() string {
		if w.chance(75) {
			return w.pick(w.places)
		}
		return w.number(1)
	}
	if w.chance(35) {
		return w.f("\nNEG(%s)\n", side())
	}
	return w.f("\n%s(%s, %s)\n", w.one("DIV", "DIV", "DIV", "REM", "REM"), side(), side())
}

func (w *divWriter) statements(n int) string {
	var out strings.Builder
	for range n {
		out.WriteString(w.statement() + " ")
	}
	return out.String()
}

func (w *divWriter) block(most int) string {
	places, fixed, ints, objects, pairs := len(w.places), len(w.fixed), len(w.ints), len(w.objects), len(w.pairs)
	w.depth++
	out := "{ " + w.statements(1+w.IntN(most)) + "}"
	w.depth--
	w.places, w.fixed, w.ints = w.places[:places:places], w.fixed[:fixed:fixed], w.ints[:ints:ints]
	w.objects, w.pairs = w.objects[:objects:objects], w.pairs[:pairs:pairs]
	return out
}

func (w *divWriter) statement() string {
	r := w.IntN(1000)
	switch deep := w.depth > 2; {
	case r >= 962 && r < 974 && len(w.pairs) > 1:
		if w.cxx && len(w.objects) > 0 && w.chance(40) {
			return w.f("static_cast<pair &>(%s) = %s;", w.pick(w.objects), w.pick(w.pairs))
		}
		return w.f("%s = %s;", w.pick(w.pairs), w.pick(w.pairs))
	case r >= 455 && r < 470 && w.cxx: // a name of a number that takes more than its letters
		form := w.one("static_cast<t_i32 &>(%[1]s) = (t_i32)%[3]s;", "(sink++, %[1]s) = (t_i32)%[3]s;", "((sink > 1) ? %[1]s : %[2]s) = (t_i32)%[3]s;", "(%[1]s = (t_i32)%[3]s) -= 1;")
		return w.f(form+" (void)%[2]s;", w.addressed(), w.addressed(), w.number(1))
	case r >= 872 && r < 882:
		return w.f("z%d((t_i32)%s);", w.IntN(3), w.number(0))
	case r >= 882 && r < 890 && !deep:
		return w.f("if (%s) { stop(); }", w.truth(0))
	case r >= 890 && r < 900 && w.cxx && !deep:
		return w.f("{ const guard %s{(t_i32)%s}; %s }", w.name("o"), w.number(1), w.block(3))
	case r < 200:
		kind, value, name := w.pick(divTypes), w.number(0), w.name("v")
		w.declare(kind, name)
		if w.chance(25) {
			w.fixed = append(w.fixed, name)
			return w.f("const %s %s = %s;", kind, name, value)
		}
		return w.f(w.one("%[1]s %[2]s = %[3]s;", "%[1]s %[2]s; %[2]s = %[3]s;"), kind, name, value)
	case r < 240:
		kind, name := w.pick(divTypes), w.name("a")
		out := w.f("%[1]s %[2]s[2]; %[2]s[0] = %[3]s; %[2]s[1] = %[4]s;", kind, name, w.number(1), w.number(1))
		w.places = append(w.places, name+"[0]", name+"[1]")
		return out
	case r < 280:
		name := w.name("s")
		out := w.f("struct pair %[1]s; %[1]s.x = %[2]s; %[1]s.y = %[3]s;", name, w.number(1), w.number(1))
		w.places, w.pairs = append(w.places, name+".x", name+".y"), append(w.pairs, name)
		if w.cxx && w.chance(70) {
			first, second, how := w.name("v"), w.name("v"), w.one("auto", "auto", "auto&", "const auto")
			w.places = append(w.places, first, second)
			if how == "const auto" {
				w.fixed = append(w.fixed, first, second)
			}
			out += w.f(" %s [%s, %s] = %s;", how, first, second, name)
		}
		return out
	case r < 290 && w.cxx && w.chance(70):
		if len(w.objects) > 0 && w.chance(45) {
			of, name := w.pick(w.objects), w.name("b")
			w.places = append(w.places, name+".x", name+".y")
			out := w.one("pair &%[1]s = %[2]s;", "const pair &%[1]s = %[2]s;", "pair *%[1]s_ = &%[2]s; pair &%[1]s = *%[1]s_;", "pair %[1]s = %[2]s;")
			if strings.HasPrefix(out, "const") {
				w.fixed = append(w.fixed, name+".x", name+".y")
			}
			return w.f(out, name, of)
		}
		name := w.name("d")
		out := w.f("deep %[1]s{}; %[1]s.x = %[2]s; %[1]s.y = %[3]s; %[1]s.z = %[4]s; %[1]s.w = %[5]s;", name, w.number(1), w.number(1), w.number(1), w.number(1))
		w.places, w.objects = append(w.places, name+".x", name+".y", name+".z", name+".w"), append(w.objects, name)
		return out
	case r < 290:
		name := w.name("u")
		out := w.f("union mix %[1]s; %[1]s.w = %[2]s;", name, w.number(1))
		w.places = append(w.places, name+".w", name+".u", name+".h[0]", name+".h[1]")
		return out
	case r < 300 && w.cxx:
		of, name := w.addressed(), w.name("r")
		w.declare("t_i32", name)
		return w.f("t_i32 &%s = %s;", name, of)
	case r < 310:
		of, name := w.addressed(), w.name("q")
		w.places = append(w.places, "*"+name)
		return w.f("t_i32 *%s = &%s;", name, of)
	case r < 470:
		return w.f("%s %s %s;", w.writable(), w.one("=", "=", "=", "+=", "-=", "*=", "&=", "|=", "^="), w.number(1))
	case r < 520:
		return w.f(w.one("(%s)++;", "--(%s);", "++(%s);"), w.writable())
	case r < 540:
		return w.f("t_assert(%s);", w.truth(1))
	case r < 550 && w.depth == 0:
		name := w.name("n")
		w.top.WriteString("t_i32 " + name + "; ")
		return w.f("%[1]s = 0; L%[1]s: %[1]s++; %[2]s if ((%[1]s < 3) && %[3]s) { goto L%[1]s; }", name, w.block(2), w.truth(0))
	case r < 565 && w.depth < 2 && w.loops < 2:
		w.loops++
		name, body := w.name("m"), w.block(2)
		w.loops--
		return w.f(w.one("{ t_i32 %[1]s = 0; while ((++%[1]s < 4) && %[3]s) %[2]s }", "{ t_i32 %[1]s = 0; do %[2]s while ((++%[1]s < 3) && %[3]s); }"), name, body, w.truth(0))
	case r < 570 && w.loops > 0:
		return w.f("if (%s) { %s; }", w.truth(0), w.one("break", "continue"))
	case r < 620 && !deep:
		return w.f("if (%s) { return 0; }", w.truth(0))
	case r < 760 && !deep:
		out := w.f("if (%s) %s", w.truth(0), w.block(2))
		if w.chance(40) {
			out += " else " + w.block(2)
		}
		return out
	case r < 820 && w.depth < 2 && w.loops < 2:
		w.loops++
		name := w.name("i")
		places, fixed := len(w.places), len(w.fixed)
		w.places, w.fixed = append(w.places, name), append(w.fixed, name)
		out := w.f("{ t_i32 %[1]s; for (%[1]s = 0; %[1]s < 3; %[1]s++) %[2]s }", name, w.block(3))
		w.places, w.fixed = w.places[:places:places], w.fixed[:fixed:fixed]
		w.loops--
		return out
	case r < 870 && w.depth < 2:
		of := w.pick(w.places)
		if w.cxx {
			of = "(t_i32)" + of // C++ refuses case -1 of an unsigned number
		}
		out := w.f("switch (%s) { ", of)
		if w.chance(20) {
			out += w.f("case %s: %s break; ", w.one("-7 ... -1", "-1 ... 5", "1 ... 5", "2 ... 127"), w.block(1))
		} else {
			labels := strings.Fields("-7 -1 0 1 2 5 127")
			w.Shuffle(len(labels), func(i, j int) { labels[i], labels[j] = labels[j], labels[i] })
			for _, label := range labels[:3] {
				out += w.f("case %s: %s %s", label, w.block(1), w.one("break; ", "break; ", "break; ", ""))
			}
		}
		return out + "default: " + w.block(1) + " }"
	case r < 900:
		return w.f("w%d(&%s);", w.IntN(2), w.addressed())
	case r < 960:
		return w.f("sink = (t_i32)(%s);", w.target())
	case r < 980:
		return w.f("g = %s;", w.number(1))
	}
	return w.f("if (g > 0) { sink = (t_i32)(%s); }", w.target())
}

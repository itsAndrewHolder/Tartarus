package gates

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The trap order of the port kit (v0.4.1 grill-me B8, CP 8.21c): no trap
// handler runs before static storage is set up, on every lane that installs
// one.
//
// LEON3: crt0.S leaves PSR.ET clear, and only t_leon3_enable_traps sets it,
// called from C right after .bss is zeroed; a trap before then puts the CPU
// in error mode, so no handler runs. C runs with traps off until that call,
// so it must not overflow the register windows: crt0 sets WIM to window 1
// at CWP 0, which leaves six saves, and the C call depth up to the enable
// call (counted one window per function, an upper bound) must stay within.
//
// DOS: Open Watcom's startup sets up static storage before it calls main;
// the one handler (the 16-bit divide error) is installed from the runtime's
// main, before the slice's code runs.

// leon3TrapsOffWindows is the saves C may make with traps off: WIM=2 at
// CWP=0 marks window 1 invalid, so windows 7 down to 2 are free.
const leon3TrapsOffWindows = 6

// asmLabelRe is a label at the start of an assembly line.
var asmLabelRe = regexp.MustCompile(`^([A-Za-z_.][A-Za-z0-9_.]*):`)

// cDefRe is a C function definition at column 0: its name and its body.
var cDefRe = regexp.MustCompile(`(?m)^[A-Za-z_][A-Za-z0-9_ \t\*]*?\b([a-z_][a-z0-9_]*)\s*\([^;{]*\)\s*\n\{`)

// cCallRe is a call: a name followed by an opening parenthesis.
var cCallRe = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*)\s*\(`)

var cKeywords = map[string]bool{"if": true, "for": true, "while": true, "switch": true, "return": true, "sizeof": true}

// cFunctions maps each function defined in src (comments stripped) to its
// body, and returns the calls in each body in source order.
func cFunctions(src string) map[string][]string {
	code := stripCComments(src)
	out := map[string][]string{}
	locs := cDefRe.FindAllStringSubmatchIndex(code, -1)
	for i, loc := range locs {
		name := code[loc[2]:loc[3]]
		end := len(code)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		body := code[loc[1]:end]
		if j := strings.Index(body, "\n}\n"); j >= 0 {
			body = body[:j]
		}
		var calls []string
		for _, m := range cCallRe.FindAllStringSubmatch(body, -1) {
			if !cKeywords[m[1]] {
				calls = append(calls, m[1])
			}
		}
		out[name] = calls
	}
	return out
}

func testTrapOrder(t *testing.T) {
	t.Run("leon3", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join(portKitRoot, "arch", "leon3", "crt0.S"))
		if err != nil {
			t.Fatal(err)
		}
		// 1. Only t_leon3_enable_traps sets PSR.ET, and every constant
		// written to %psr leaves it clear.
		code := stripCComments(string(raw))
		label := ""
		var setters []string
		// What each register holds, per label: "clear" (a constant or a
		// PSR copy with ET cleared), "set" (ET set) or "psr" (a PSR copy).
		// A %psr write must come from one register in a known state;
		// any other form (an immediate XOR operand, a copied register)
		// is refused, so ET cannot be set by a form the check misses.
		state := map[string]string{}
		psrWrites := 0
		orET := regexp.MustCompile(`^or\s+(%\w+),\s*0x20,\s*(%\w+)$`)
		andnET := regexp.MustCompile(`^andn\s+(%\w+),\s*0x20,\s*(%\w+)$`)
		setConst := regexp.MustCompile(`^set\s+(0x[0-9A-Fa-f]+),\s*(%\w+)$`)
		rdPSR := regexp.MustCompile(`^rd\s+%psr,\s*(%\w+)$`)
		wrPSR := regexp.MustCompile(`^wr\s+(.+?),\s*%psr$`)
		oneReg := regexp.MustCompile(`^%\w+$`)
		lastOperand := regexp.MustCompile(`,\s*(%\w+)$`)
		for _, line := range strings.Split(code, "\n") {
			s := strings.TrimSpace(line)
			if m := asmLabelRe.FindStringSubmatch(s); m != nil {
				label = m[1]
				state = map[string]string{}
				continue
			}
			switch m := setConst.FindStringSubmatch(s); {
			case m != nil:
				v, err := strconv.ParseInt(m[1], 0, 64)
				if err != nil {
					t.Fatal(err)
				}
				state[m[2]] = "clear"
				if v&0x20 != 0 {
					state[m[2]] = "set"
				}
				continue
			}
			if m := rdPSR.FindStringSubmatch(s); m != nil {
				state[m[1]] = "psr"
				continue
			}
			if m := andnET.FindStringSubmatch(s); m != nil {
				known := state[m[1]] == "psr" || state[m[1]] == "set" || state[m[1]] == "clear"
				state[m[2]] = ""
				if known {
					state[m[2]] = "clear"
				}
				continue
			}
			if m := orET.FindStringSubmatch(s); m != nil {
				setters = append(setters, label)
				state[m[2]] = "set"
				continue
			}
			if m := wrPSR.FindStringSubmatch(s); m != nil {
				psrWrites++
				src := strings.TrimSpace(m[1])
				switch {
				case !oneReg.MatchString(src):
					t.Errorf("crt0.S %s: %q writes %%psr from an operand form the check cannot follow", label, s)
				case state[src] == "set" && label != "t_leon3_enable_traps":
					t.Errorf("crt0.S %s: %q sets ET outside t_leon3_enable_traps", label, s)
				case state[src] != "clear" && state[src] != "set":
					t.Errorf("crt0.S %s: %q writes %%psr from %s, whose value the check does not know", label, s, src)
				}
				continue
			}
			if m := lastOperand.FindStringSubmatch(s); m != nil {
				delete(state, m[1])
			}
		}
		if len(setters) != 1 || setters[0] != "t_leon3_enable_traps" {
			t.Errorf("crt0.S sets PSR.ET in %v; want only t_leon3_enable_traps", setters)
		}
		if psrWrites < 3 {
			t.Errorf("crt0.S writes %%psr %d times; the check found too few writes to be reading the file right", psrWrites)
		}
		if !regexp.MustCompile(`(?m)^_start:\n(?:.*\n)*?\s+set 0x000010C0, %g1\n\s+wr\s+%g1, %psr`).MatchString(code) {
			t.Error("crt0.S _start does not begin by writing 0x10C0 (ET clear) to the PSR")
		}

		// 2. C zeroes .bss, then enables traps, before anything else runs,
		// and nothing else enables them.
		rt, err := os.ReadFile(filepath.Join(portKitRoot, "arch", "leon3", "leon3_runtime.c"))
		if err != nil {
			t.Fatal(err)
		}
		fns := cFunctions(string(rt))
		start := fns["t_leon3_start"]
		if len(start) == 0 || start[0] != "leon3_board_init" {
			t.Fatalf("t_leon3_start calls %v; want leon3_board_init first", start)
		}
		board := fns["leon3_board_init"]
		if len(board) < 2 || board[0] != "leon3_zero_bss" || board[1] != "t_leon3_enable_traps" {
			t.Fatalf("leon3_board_init calls %v; want leon3_zero_bss, then t_leon3_enable_traps", board)
		}
		var enablers []string
		for name, calls := range fns {
			for _, c := range calls {
				if c == "t_leon3_enable_traps" {
					enablers = append(enablers, name)
				}
			}
		}
		for _, name := range enablers {
			if name != "leon3_board_init" && name != "t_leon3_report_trap" {
				t.Errorf("%s enables traps; only leon3_board_init (after .bss) and the fatal-trap report may", name)
			}
		}

		// 3. The window depth with traps off: t_leon3_start, then
		// leon3_board_init, then every call before the enable call, each
		// with its whole call tree, one window per C function.
		var full func(name string, seen map[string]bool) int
		full = func(name string, seen map[string]bool) int {
			if name == "t_leon3_enable_traps" {
				return 0 // the crt0 leaf: no save
			}
			calls, ok := fns[name]
			if !ok {
				t.Errorf("%s runs with traps off but is not defined in leon3_runtime.c: its window depth is unknown", name)
				return leon3TrapsOffWindows + 1
			}
			if seen[name] {
				t.Errorf("%s recurses with traps off", name)
				return leon3TrapsOffWindows + 1
			}
			seen[name] = true
			deepest := 0
			for _, c := range calls {
				if d := full(c, seen); d > deepest {
					deepest = d
				}
			}
			delete(seen, name)
			return 1 + deepest
		}
		depth := 2 // t_leon3_start and leon3_board_init
		for _, c := range board[:1] {
			if d := 2 + full(c, map[string]bool{}); d > depth {
				depth = d
			}
		}
		if depth > leon3TrapsOffWindows {
			t.Errorf("C runs %d windows deep with traps off; crt0 leaves %d before a window overflow, which with traps off stops the CPU", depth, leon3TrapsOffWindows)
		}
		t.Logf("LEON3: C runs at most %d of %d windows deep before traps are enabled", depth, leon3TrapsOffWindows)
	})
	t.Run("dos", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join(portKitRoot, "arch", "dos", "tartarus_dos_runtime.c"))
		if err != nil {
			t.Fatal(err)
		}
		fns := cFunctions(string(raw))
		var installers []string
		for name, calls := range fns {
			for _, c := range calls {
				if c == "t_dos_fault_install" || c == "t_dos_set_vector" {
					installers = append(installers, name+"->"+c)
				}
			}
		}
		if len(installers) != 1 || installers[0] != "main->t_dos_fault_install" {
			t.Errorf("DOS handlers are installed from %v; want only main -> t_dos_fault_install", installers)
		}
		main := fns["main"]
		user := -1
		install := -1
		for i, c := range main {
			switch c {
			case "t_dos_user_main":
				user = i
			case "t_dos_fault_install":
				install = i
			}
		}
		if install < 0 || user < 0 || install > user {
			t.Errorf("main calls %v; want t_dos_fault_install before t_dos_user_main", main)
		}
		// The vector is set only by the fault file, through the port kit.
		for _, f := range []string{"t_dos_fault16.c", "t_dos_fault32.c"} {
			src, err := os.ReadFile(filepath.Join(portKitRoot, "arch", "dos", f))
			if err != nil {
				t.Fatal(err)
			}
			for name, calls := range cFunctions(string(src)) {
				for _, c := range calls {
					if c == "t_dos_set_vector" && name != "t_dos_fault_install" {
						t.Errorf("%s: %s sets an interrupt vector; only t_dos_fault_install may", f, name)
					}
				}
			}
		}
	})
}

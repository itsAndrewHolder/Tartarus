// Package frameprobe writes the program that asks the machine whether a system call
// writes what its frame says (CP 9.14a). No proof can check a frame, since it is a
// claim about assembly and the kernel behind it. The program is a test of a small
// slice on core/t_os, so every lane that has the assembly builds and runs it
// (internal/e2e, TestSystemCallFrames).
package frameprobe

import (
	_ "embed"
	"fmt"
	"regexp"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/asmframe"
	"github.com/itsAndrewHolder/Tartarus/internal/osgen"
)

//go:embed frames.c.in
var text string

// checkRe is one question in the text: @check call pointer area name=value ...@
var checkRe = regexp.MustCompile(`@check (\w+) (\w+) ([abc])((?: \*?\w+=\w+)*)@`)

// Pointers are the pointers that the program asks about, as "call pointer", in the
// order of the numbers that it reports them with.
func Pointers() []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range checkRe.FindAllStringSubmatch(text, -1) {
		if key := m[1] + " " + m[2]; !seen[key] {
			seen[key] = true
			out = append(out, key)
		}
	}
	return out
}

// Program is the C program for frames (osgen.Frames). With shrunk, every frame is one
// element too small, and the program ends well only when it finds that out for each.
func Program(frames asmframe.Frames, shrunk bool) (string, error) {
	number := map[string]int{}
	for i, p := range Pointers() {
		number[p] = i
	}
	var wrong error
	out := checkRe.ReplaceAllStringFunc(text, func(line string) string {
		m := checkRe.FindStringSubmatch(line)
		call, ok := osgen.FuncByDecl(m[1])
		if !ok {
			wrong = fmt.Errorf("no system call %s", m[1])
			return line
		}
		values := map[string]string{}
		for _, v := range strings.Fields(m[4]) {
			name, value, _ := strings.Cut(v, "=")
			values[name] = value
		}
		size, element, err := sizeOf(call, m[2], frames[call.LabelSymbol()][m[2]], values)
		if err != nil {
			wrong = fmt.Errorf("%s: %s: %w", m[1], m[2], err)
			return line
		}
		if shrunk {
			size = "(" + size + ") - " + element
		}
		return fmt.Sprintf("probe_check(%dU, &%s, &%s_was, %s, %s);", number[m[1]+" "+m[2]], m[3], m[3], size, element)
	})
	if wrong != nil {
		return "", wrong
	}
	word := "0"
	if shrunk {
		word = "1"
	}
	return strings.NewReplacer("@COUNT@", fmt.Sprint(len(number)), "@SHRUNK@", word).Replace(out), nil
}

// sizeOf is a frame's size in bytes and that of its element, as C text. values are
// what the names in it stand for at the call.
func sizeOf(call osgen.Func, pointer, text string, values map[string]string) (size, element string, err error) {
	parsed, err := asmframe.Parse(text)
	if err != nil {
		return "", "", err
	}
	element = "1UL"
	for _, p := range call.Params {
		if p.Name == pointer && !parsed.Bytes && p.CType != "void *" {
			element = "(t_usys)sizeof(" + strings.TrimSuffix(p.CType, " *") + ")"
		}
	}
	var sum []string
	for _, product := range parsed.Sum {
		factors := []string{element}
		for _, f := range product {
			name := f.Name
			if f.Behind {
				name = "*" + name
			}
			switch value, given := values[name]; {
			case given:
				factors = append(factors, "(t_usys)"+value)
			case f.Name == "" || f.Name == asmframe.Word:
				factors = append(factors, f.C("t_usys"))
			default:
				return "", "", fmt.Errorf("the program does not say what %s is", name)
			}
		}
		sum = append(sum, "("+strings.Join(factors, " * ")+")")
	}
	return strings.Join(sum, " + "), element, nil
}

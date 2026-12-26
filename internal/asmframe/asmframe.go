// Package asmframe holds what an assembly function may write (CP 9.14a): for each
// pointer that it can write through, a size. The size is stated once, by the
// function's name: for a system call beside its prototype (internal/osgen), for the
// assembly of a slice in its manifest (asm_writes). The prover's stand-in for the
// function and the test on the machine are both made from it. It is a leaf: it
// imports only the standard library, so the manifest may use it.
package asmframe

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Word is the size of an address in bytes, a name that a size may use.
const Word = "word"

// Bytes at the end of a size says that it counts bytes behind any pointer.
const Bytes = "bytes"

// Frame is one function's: the size behind each pointer, by the parameter's name. A
// size counts elements of what the pointer points to; behind a void pointer, or with
// "bytes" at its end, it counts bytes. It is a sum of products of numbers, integer
// parameters, word, and the value behind another pointer (*len), which is the one
// before the call.
type Frame map[string]string

// Frames are the frames of functions, by name.
type Frames map[string]Frame

// Size is a parsed size: a sum of products.
type Size struct {
	Sum   [][]Factor
	Bytes bool
}

// Factor is a number, or a parameter's name, or (Behind) what the parameter
// points to.
type Factor struct {
	Number uint64
	Name   string
	Behind bool
}

// Parse reads a size.
func Parse(text string) (Size, error) {
	bad := func(why string) (Size, error) {
		return Size{}, fmt.Errorf("size %q: %s (a size is a number, an integer parameter such as n, or *len for the value behind len, joined with * and +, and may end in bytes)", text, why)
	}
	var out Size
	sums := text
	if head, ok := strings.CutSuffix(strings.TrimSpace(text), " "+Bytes); ok {
		sums, out.Bytes = head, true
	}
	for _, sum := range strings.Split(sums, "+") {
		var product []Factor
		behind := false
		rest := strings.TrimSpace(sum)
		for wantFactor := true; rest != "" || wantFactor; {
			switch {
			case rest == "":
				return bad("something is missing")
			case wantFactor && rest[0] == '*' && !behind:
				behind, rest = true, strings.TrimSpace(rest[1:])
				continue
			case !wantFactor && rest[0] == '*':
				wantFactor, rest = true, strings.TrimSpace(rest[1:])
				continue
			}
			end := 0
			for end < len(rest) && isWordByte(rest[end]) {
				end++
			}
			if !wantFactor || end == 0 {
				return bad("unexpected " + strconv.Quote(rest))
			}
			word := rest[:end]
			rest = strings.TrimSpace(rest[end:])
			f := Factor{Name: word, Behind: behind}
			if word[0] >= '0' && word[0] <= '9' {
				n, err := strconv.ParseUint(word, 10, 31)
				if err != nil || n == 0 || behind {
					return bad(word + " is no size")
				}
				f = Factor{Number: n}
			} else if word == Bytes || word == Word && behind {
				return bad(word + " is no parameter")
			}
			product = append(product, f)
			wantFactor, behind = false, false
		}
		out.Sum = append(out.Sum, product)
	}
	return out, nil
}

func isWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// Names are the parameters that the size reads: integers, and pointers to one.
func (s Size) Names() (values, behind []string) {
	for _, product := range s.Sum {
		for _, f := range product {
			switch {
			case f.Name == "" || f.Name == Word:
			case f.Behind:
				behind = append(behind, f.Name)
			default:
				values = append(values, f.Name)
			}
		}
	}
	return values, behind
}

// UsesWord says whether the size counts in addresses.
func (s Size) UsesWord() bool {
	return slices.ContainsFunc(s.Sum, func(product []Factor) bool {
		return slices.ContainsFunc(product, func(f Factor) bool { return f.Name == Word })
	})
}

// C is the factor as a C expression of the integer type in which the size is worked
// out.
func (f Factor) C(integer string) string {
	switch {
	case f.Name == "":
		return fmt.Sprintf("(%s)%d", integer, f.Number)
	case f.Name == Word:
		return fmt.Sprintf("(%s)sizeof(void *)", integer)
	case f.Behind:
		return fmt.Sprintf("(%s)*%s", integer, f.Name)
	}
	return fmt.Sprintf("(%s)%s", integer, f.Name)
}

// Check says what is wrong with the sizes of a frame, whatever the function is.
func (f Frame) Check() error {
	for _, p := range f.Pointers() {
		if _, err := Parse(f[p]); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
	}
	return nil
}

// Pointers are the names in the frame, sorted.
func (f Frame) Pointers() []string {
	out := make([]string, 0, len(f))
	for p := range f {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}

// String is the frame in one line, for a report and for a proof's key.
func (f Frame) String() string {
	parts := f.Pointers()
	for i, p := range parts {
		parts[i] = p + ": " + f[p]
	}
	return strings.Join(parts, ", ")
}

// Names are the functions that have a frame, sorted.
func (f Frames) Names() []string {
	out := make([]string, 0, len(f))
	for n := range f {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

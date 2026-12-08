package gen

import (
	"fmt"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"math"
	"strconv"
	"strings"
)

// PortableIntMax is the largest int a portable Tier 0 lane offers: the 16-bit
// DOS int ceiling. An anonymous enumerator initialised with a value in
// [-PortableIntMax-1, PortableIntMax] is a valid ISO C89 constant expression on
// every lane in the registry, so the typing rule bounds enums by this instead of
// the host's int (CP 5.12a, Q1/Q5).
const PortableIntMax int64 = 32767

// constMaxU32 is the widest value the t_u32 typed forms can hold; only the u64
// kind may exceed it.
const constMaxU32 uint64 = 0xFFFFFFFF

// ConstKind names the role a Tier 0 constant plays at its use site. The role,
// not the spelling of the retired macro, picks the C form the emitter produces
// (Q1).
type ConstKind string

const (
	// ConstCount is an element or iteration count.
	ConstCount ConstKind = "count"

	// ConstSize is a byte, word or buffer size.
	ConstSize ConstKind = "size"

	// ConstDiscriminant is an enum-like tag, including signed sentinels such as
	// -1, and needs no cast at an integer use site.
	ConstDiscriminant ConstKind = "discriminant"

	// ConstUnsignedValue is a plain unsigned value: a limit, a port, a word.
	ConstUnsignedValue ConstKind = "unsigned_value"

	// ConstMask is a bit mask or flag set combined with | or &.
	ConstMask ConstKind = "mask"

	// ConstFloat is a floating-point value, emitted only through the t_const
	// form (Q3).
	ConstFloat ConstKind = "float"

	// ConstU64 is a 64-bit integer value, gated on the lane providing t_u64.
	ConstU64 ConstKind = "u64"

	// ConstCryptoTable is an algorithm-derived table (S-boxes, round constants)
	// that must never become an enumerator.
	ConstCryptoTable ConstKind = "crypto_table"
)

// ConstRow is one row of the Tier 0 constant symbol table: the single source of
// truth that both the emitter and `tartarus gen check` read (CP 5.12a).
type ConstRow struct {
	// Name is the C89 identifier and the enumerator the constant becomes.
	Name string `json:"name"`
	// Kind is the constant's role, spelled as a ConstKind value.
	Kind string `json:"kind"`
	// Value is the C literal the retired macro spelled: an integer literal for
	// the integer kinds, a double literal for the float kind.
	Value string `json:"value"`
	// Scope is "header" for a value exported from a header and "file" for a
	// value private to the one .c file that defines it.
	Scope string `json:"scope"`
	// Funcs is the number of functions in the defining file that use the
	// constant; 1 means a block-scope declaration is enough.
	Funcs int `json:"funcs"`
	// Doc is an optional one-line comment emitted above the declaration.
	Doc string `json:"doc"`
}

// ConstForm is the C89 form the emitter picked for one row. It is exactly what
// the generator writes, so a reviewer can diff the decision instead of the text.
type ConstForm string

const (
	// FormEnum is an anonymous enumerator, valid only inside the lane int.
	FormEnum ConstForm = "enum"

	// FormExternConst is extern const t_u32 in the header plus const t_u32 in the
	// source: Rule 8.9 exempt, no unused-object warning, literal-folded per lane
	// (Q5).
	FormExternConst ConstForm = "extern_const"

	// FormStaticConstBlock is a static const t_u32 declared inside the one
	// function that uses it.
	FormStaticConstBlock ConstForm = "static_const_block"

	// FormStaticConstFile is a file-scope static const t_u32 shared by two or more
	// functions of the defining file.
	FormStaticConstFile ConstForm = "static_const_file"

	// FormTConstFloat is static const double t_const_<name>, plus a c99 inline
	// accessor when the export targets C99.
	FormTConstFloat ConstForm = "t_const_float"

	// FormTU64 is the opaque 64-bit form, gated on the lane having t_u64.
	FormTU64 ConstForm = "t_u64"
)

// StaticCheck is one proof obligation the emitted file carries, so bit-exactness
// is checked by the compiler instead of asserted in a comment. For integer rows
// Bits is the integer value; for float rows it is the IEEE-754 double pattern.
type StaticCheck struct {
	// Name is the constant the check proves.
	Name string `json:"name"`
	// Literal is the literal text that was parsed for the check.
	Literal string `json:"literal"`
	// Bits is the exact bit pattern of the initializer.
	Bits uint64 `json:"bits"`
	// Kind is the ConstKind that chose the emitted form.
	Kind string `json:"kind"`
	// Form is the C form the row was emitted as; it picks the manifest check.
	Form ConstForm `json:"form"`
}

// cIntLiteral is a parsed C89 integer constant. The sign is kept apart from the
// magnitude so -1 and 0xFFFFFFFF both stay exact while remaining distinguishable.
type cIntLiteral struct {
	text string // the literal as written, suffixes included
	neg  bool
	mag  uint64
}

// ClassifyConst applies the 16-bit-safe typing rule to one row and returns the C
// form it must be emitted as. Counts, sizes and discriminants inside the lane int
// become enumerators; unsigned values and masks become enumerators only when they
// are non-negative and fit, and otherwise become the typed const Q5 prescribes
// (extern when exported, block-scope when a single function uses them, file-scope
// otherwise). Values above 0xFFFFFFFF are rejected unless the kind is u64.
func ClassifyConst(r ConstRow, intMax int64) (ConstForm, error) {
	if intMax <= 0 {
		return "", fmt.Errorf("%w: lane int max %d must be positive", ErrUsage, intMax)
	}
	name := strings.TrimSpace(r.Name)
	if err := validateC89Ident(name, "constant", 31); err != nil {
		return "", err
	}
	scope, err := constScope(r)
	if err != nil {
		return "", err
	}
	value := strings.TrimSpace(r.Value)
	laneMax := uint64(intMax)

	switch kind := ConstKind(strings.TrimSpace(r.Kind)); kind {
	case ConstCount, ConstSize, ConstDiscriminant:
		lit, perr := parseCIntLiteral(value)
		if perr != nil {
			return "", fmt.Errorf("constant %s: %w", name, perr)
		}
		if lit.neg {
			if lit.mag > laneMax+1 {
				return "", fmt.Errorf("%w: %s %s = %s does not fit the lane int; compose 16-bit-safe enum operands or use gen table (lane int range %d..%d)",
					ErrUsage, kind, name, value, -intMax-1, intMax)
			}
			return FormEnum, nil
		}
		if lit.mag > laneMax {
			return "", fmt.Errorf("%w: %s %s = %s does not fit the lane int; compose 16-bit-safe enum operands or use gen table (lane int max %d)",
				ErrUsage, kind, name, value, intMax)
		}
		return FormEnum, nil
	case ConstUnsignedValue, ConstMask, ConstCryptoTable:
		lit, perr := parseCIntLiteral(value)
		if perr != nil {
			return "", fmt.Errorf("constant %s: %w", name, perr)
		}
		if lit.neg {
			return "", fmt.Errorf("%w: %s %s = %s: an unsigned constant cannot be negative; declare it as the discriminant kind",
				ErrUsage, kind, name, value)
		}
		if lit.mag > constMaxU32 {
			return "", fmt.Errorf("%w: %s %s = %s exceeds 0xFFFFFFFF; only the u64 kind may exceed 32 bits",
				ErrUsage, kind, name, value)
		}
		if kind != ConstCryptoTable && lit.mag <= laneMax {
			return FormEnum, nil
		}
		if scope == "header" {
			return FormExternConst, nil
		}
		if r.Funcs <= 1 {
			return FormStaticConstBlock, nil
		}
		return FormStaticConstFile, nil
	case ConstFloat:
		if _, ferr := parseFloatLiteral(value); ferr != nil {
			return "", fmt.Errorf("constant %s: %w", name, ferr)
		}
		return FormTConstFloat, nil
	case ConstU64:
		lit, perr := parseCIntLiteral(value)
		if perr != nil {
			return "", fmt.Errorf("constant %s: %w", name, perr)
		}
		if lit.neg {
			return "", fmt.Errorf("%w: u64 %s = %s: t_u64 is unsigned, so the value must be non-negative", ErrUsage, name, value)
		}
		return FormTU64, nil
	case "":
		return "", fmt.Errorf("%w: constant %s has no kind", ErrUsage, name)
	default:
		return "", fmt.Errorf("%w: constant %s has unknown kind %q", ErrUsage, name, r.Kind)
	}
}

// EmitConsts renders the header and source bodies for rows and returns one
// StaticCheck per row. Enum rows stay cast-free literals in the header, exported
// unsigned constants become extern const t_u32 plus a const t_u32 definition,
// file-private ones become static const t_u32 (block-scope rows are reported in a
// comment, because the generator cannot place a declaration inside a function it
// does not own), floats become t_const_<name> and u64 rows are gated on haveU64.
// std selects the export target: only "c99" adds the inline accessor. No row ever
// emits a macro definition.
func EmitConsts(rows []ConstRow, intMax int64, haveU64 bool, std string) (header, source string, checks []StaticCheck, err error) {
	if intMax <= 0 {
		return "", "", nil, fmt.Errorf("%w: lane int max %d must be positive", ErrUsage, intMax)
	}
	switch strings.TrimSpace(std) {
	case "", "c89":
		std = "c89"
	case "c99":
		std = "c99"
	default:
		return "", "", nil, fmt.Errorf("%w: --std %q must be c89 or c99", ErrUsage, std)
	}

	var hdr, src strings.Builder
	seen := make(map[string]bool, len(rows))
	checks = make([]StaticCheck, 0, len(rows))

	for i := range rows {
		r := rows[i]
		name := strings.TrimSpace(r.Name)
		form, cerr := ClassifyConst(r, intMax)
		if cerr != nil {
			return "", "", nil, cerr
		}
		if seen[name] {
			return "", "", nil, fmt.Errorf("%w: constant %s is declared twice", ErrUsage, name)
		}
		seen[name] = true
		value := strings.TrimSpace(r.Value)

		switch form {
		case FormEnum:
			lit, perr := parseCIntLiteral(value)
			if perr != nil {
				return "", "", nil, fmt.Errorf("constant %s: %w", name, perr)
			}
			writeConstDoc(&hdr, r)
			fmt.Fprintf(&hdr, "enum { %s = %s };\n", name, stripIntSuffix(value))
			checks = append(checks, StaticCheck{Name: name, Literal: stripIntSuffix(value), Bits: integerBits(lit), Kind: r.Kind, Form: form})
		case FormExternConst:
			lit, perr := parseCIntLiteral(value)
			if perr != nil {
				return "", "", nil, fmt.Errorf("constant %s: %w", name, perr)
			}
			writeConstDoc(&hdr, r)
			fmt.Fprintf(&hdr, "extern const t_u32 %s;\n", name)
			writeConstDoc(&src, r)
			fmt.Fprintf(&src, "const t_u32 %s = %s;\n", name, hexUL(lit))
			checks = append(checks, StaticCheck{Name: name, Literal: hexUL(lit), Bits: lit.mag, Kind: r.Kind, Form: form})
		case FormStaticConstFile:
			lit, perr := parseCIntLiteral(value)
			if perr != nil {
				return "", "", nil, fmt.Errorf("constant %s: %w", name, perr)
			}
			writeConstDoc(&src, r)
			fmt.Fprintf(&src, "static const t_u32 %s = %s;\n", name, hexUL(lit))
			checks = append(checks, StaticCheck{Name: name, Literal: hexUL(lit), Bits: lit.mag, Kind: r.Kind, Form: form})
		case FormStaticConstBlock:
			lit, perr := parseCIntLiteral(value)
			if perr != nil {
				return "", "", nil, fmt.Errorf("constant %s: %w", name, perr)
			}
			fmt.Fprintf(&src, "/* %s: declare 'static const t_u32 %s = %s;' inside its one function */\n", name, name, hexUL(lit))
			checks = append(checks, StaticCheck{Name: name, Literal: hexUL(lit), Bits: lit.mag, Kind: r.Kind, Form: form})
		case FormTConstFloat:
			v, perr := parseFloatLiteral(value)
			if perr != nil {
				return "", "", nil, fmt.Errorf("constant %s: %w", name, perr)
			}
			bits := math.Float64bits(v)
			back, rerr := strconv.ParseFloat(strconv.FormatFloat(v, 'g', -1, 64), 64)
			if rerr != nil || math.Float64bits(back) != bits {
				return "", "", nil, fmt.Errorf("%w: float %s = %s does not round-trip bit-exactly through the double literal", ErrUsage, name, value)
			}
			lower := strings.ToLower(name)
			writeConstDoc(&src, r)
			fmt.Fprintf(&src, "static const double t_const_%s = %s;\n", lower, value)
			if std == "c99" {
				fmt.Fprintf(&src, "static inline double t_%s(void) { return t_const_%s; }\n", lower, lower)
			}
			checks = append(checks, StaticCheck{Name: name, Literal: value, Bits: bits, Kind: r.Kind, Form: form})
		case FormTU64:
			if !haveU64 {
				return "", "", nil, fmt.Errorf("%w: %s: t_u64 is not available on this lane yet (CP 6.4/6.5)", ErrUsage, name)
			}
			lit, perr := parseCIntLiteral(value)
			if perr != nil {
				return "", "", nil, fmt.Errorf("constant %s: %w", name, perr)
			}
			writeConstDoc(&src, r)
			fmt.Fprintf(&src, "static const t_u64 t_const_%s = %s;\n", strings.ToLower(name), stripIntSuffix(value))
			checks = append(checks, StaticCheck{Name: name, Literal: stripIntSuffix(value), Bits: lit.mag, Kind: r.Kind, Form: form})
		default:
			return "", "", nil, fmt.Errorf("%w: constant %s has no emitting form", ErrUsage, name)
		}
	}

	header, source = hdr.String(), src.String()
	if strings.Contains(header, "#define") || strings.Contains(source, "#define") {
		return "", "", nil, fmt.Errorf("internal error: const emitter produced a macro definition; Tier 0 keeps only #include and its include guard")
	}
	return header, source, checks, nil
}

// constScope normalises a row's scope: a value nobody declares exported is
// file-private, so an empty scope means "file".
func constScope(r ConstRow) (string, error) {
	switch scope := strings.TrimSpace(r.Scope); scope {
	case "":
		return "file", nil
	case "header", "file":
		return scope, nil
	default:
		return "", fmt.Errorf("%w: constant %s has unknown scope %q (want header or file)", ErrUsage, r.Name, r.Scope)
	}
}

// writeConstDoc appends the row's documentation as a banner-safe one-line
// comment, and nothing when the row carries no documentation.
func writeConstDoc(b *strings.Builder, r ConstRow) {
	if doc := sanitizeBannerComment(r.Doc); doc != "" {
		fmt.Fprintf(b, "/* %s */\n", doc)
	}
}

// parseCIntLiteral parses a decimal, hexadecimal (0x/0X) or octal C89 integer
// literal with an optional leading '-' and any case and order of the U and L
// suffixes. Expressions and casts are rejected: the emitter must be able to
// reproduce the value exactly.
func parseCIntLiteral(s string) (cIntLiteral, error) {
	lit := cIntLiteral{text: strings.TrimSpace(s)}
	if lit.text == "" {
		return lit, fmt.Errorf("%w: empty integer literal", ErrUsage)
	}
	body := lit.text
	if body[0] == '-' {
		lit.neg = true
		body = strings.TrimSpace(body[1:])
	}
	end := len(body)
	for end > 0 && strings.IndexByte("uUlL", body[end-1]) >= 0 {
		end--
	}
	digits := body[:end]
	if digits == "" {
		return lit, fmt.Errorf("%w: %q is not a C integer literal", ErrUsage, lit.text)
	}
	base := 10
	switch {
	case strings.HasPrefix(digits, "0x") || strings.HasPrefix(digits, "0X"):
		base, digits = 16, digits[2:]
	case len(digits) > 1 && digits[0] == '0':
		base = 8
	}
	if digits == "" {
		return lit, fmt.Errorf("%w: %q is not a C integer literal", ErrUsage, lit.text)
	}
	mag, err := strconv.ParseUint(digits, base, 64)
	if err != nil {
		return lit, fmt.Errorf("%w: %q is not a C integer literal: %v", ErrUsage, lit.text, err)
	}
	lit.mag = mag
	return lit, nil
}

// parseFloatLiteral parses a C89 double literal and returns its host value; the
// emitted text always stays the literal as written, so no lane sees a rounded
// spelling.
func parseFloatLiteral(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("%w: empty floating literal", ErrUsage)
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %q is not a C89 double literal: %v", ErrUsage, s, err)
	}
	return v, nil
}

// stripIntSuffix returns the literal without its U/L suffix and without any cast,
// keeping the spelling the macro had so an enumerator initializer stays a pure
// literal.
func stripIntSuffix(s string) string {
	s = strings.TrimSpace(s)
	end := len(s)
	for end > 0 && strings.IndexByte("uUlL", s[end-1]) >= 0 {
		end--
	}
	if end == 0 {
		return s
	}
	return s[:end]
}

// hexUL renders lit as a hexadecimal literal with a U suffix, the form the
// typed t_u32 definitions use: a UL suffix would make the initializer an
// unsigned long, which narrows into t_u32 on LP64 lanes (Rule 10.3).
func hexUL(lit cIntLiteral) string {
	return "0x" + strings.ToUpper(strconv.FormatUint(lit.mag, 16)) + "U"
}

// ManifestCheck renders c as a tartarus.json static_checks entry, a C89
// integer constant expression the static-check gate compiles on every lane.
// An enumerator is compared with its literal. A typed const object is not a
// constant expression in C89, so its check proves the literal fits t_u32 with
// no narrowing on any lane, and a t_const float's check proves the lane's double
// is the 8-byte IEEE form whose bit pattern Bits records (the emitter refuses a
// literal that does not round-trip, so the pattern is exact on such a lane).
func (c StaticCheck) ManifestCheck() contract.StaticCheck {
	why := fmt.Sprintf("gen const: %s keeps the bit pattern 0x%X", c.Name, c.Bits)
	switch c.Form {
	case FormEnum:
		return contract.StaticCheck{Expr: fmt.Sprintf("%s == %s", c.Name, c.Literal), Why: why}
	case FormTConstFloat:
		return contract.StaticCheck{Expr: "sizeof(double) == 8U", Why: why}
	default:
		return contract.StaticCheck{Expr: fmt.Sprintf("%sL <= 0xFFFFFFFFUL", c.Literal), Why: why}
	}
}

// integerBits returns the exact bit pattern of lit for the generated static check:
// a negative value keeps its two's-complement form.
func integerBits(lit cIntLiteral) uint64 {
	if lit.neg {
		if v, ok := lit.signedValue(); ok {
			return uint64(v)
		}
	}
	return lit.mag
}

// signedValue returns the literal as a signed value and reports whether it fits an
// int64.
func (l cIntLiteral) signedValue() (int64, bool) {
	if l.neg {
		if l.mag > uint64(math.MaxInt64)+1 {
			return 0, false
		}
		if l.mag == uint64(math.MaxInt64)+1 {
			return math.MinInt64, true
		}
		return -int64(l.mag), true
	}
	if l.mag > math.MaxInt64 {
		return 0, false
	}
	return int64(l.mag), true
}

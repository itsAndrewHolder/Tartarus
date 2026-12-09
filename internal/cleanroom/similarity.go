package cleanroom

import (
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	// DefaultK is the token n-gram length for winnowing (Rev 8.2 Q4).
	DefaultK = 5
	// DefaultW is the winnowing window size (Rev 8.2 Q4).
	DefaultW = 4
	// DefaultMaxTokenContainment is the winnowed token containment fail threshold
	// (empirically calibrated: catches verbatim/structural copies while passing independent C).
	DefaultMaxTokenContainment = 0.25
	// DefaultMaxIdentJaccard is the non-generic identifier Jaccard fail threshold
	// (empirically calibrated: a structurally derived slice scored 0.167 against its
	// reference header, while independent C slices score < 0.03).
	DefaultMaxIdentJaccard = 0.12
)

// SimilarityThresholds holds the fail thresholds for T-L0-CLEANROOM-SIMILARITY.
type SimilarityThresholds struct {
	MaxTokenContainment float64
	MaxIdentJaccard     float64
}

// DefaultThresholds returns the empirically calibrated Rev 8.2 Q4 defaults.
func DefaultThresholds() SimilarityThresholds {
	return SimilarityThresholds{
		MaxTokenContainment: DefaultMaxTokenContainment,
		MaxIdentJaccard:     DefaultMaxIdentJaccard,
	}
}

// SimilarityResult reports both metrics and the overlapping identifiers.
type SimilarityResult struct {
	TokenContainment      float64  `json:"token_containment"`
	TokenJaccard          float64  `json:"token_jaccard"`
	IdentJaccard          float64  `json:"ident_jaccard"`
	SharedIdentifiers     []string `json:"shared_identifiers,omitempty"`
	CandidateFingerprints int      `json:"candidate_fingerprints"`
	UpstreamFingerprints  int      `json:"upstream_fingerprints"`
	Passed                bool     `json:"passed"`
	Reason                string   `json:"reason,omitempty"`
}

// CompareSources computes dual-metric similarity between candidate C/H sources
// and upstream C/H sources using winnowed normalized C token n-grams and
// non-generic identifier Jaccard (Rev 8.2 Q4).
func CompareSources(candidateSources, upstreamSources []string, thresh SimilarityThresholds) SimilarityResult {
	if thresh.MaxTokenContainment <= 0 {
		thresh.MaxTokenContainment = DefaultMaxTokenContainment
	}
	if thresh.MaxIdentJaccard <= 0 {
		thresh.MaxIdentJaccard = DefaultMaxIdentJaccard
	}

	candFP := make(map[uint64]bool)
	upFP := make(map[uint64]bool)
	candRawIdents := make(map[string]bool)
	upRawIdents := make(map[string]bool)

	for _, src := range candidateSources {
		toks, idents := lexC(src)
		for h := range winnow(toks, DefaultK, DefaultW) {
			candFP[h] = true
		}
		for id := range idents {
			candRawIdents[id] = true
		}
	}
	for _, src := range upstreamSources {
		toks, idents := lexC(src)
		for h := range winnow(toks, DefaultK, DefaultW) {
			upFP[h] = true
		}
		for id := range idents {
			upRawIdents[id] = true
		}
	}

	tokInter := 0
	for h := range candFP {
		if upFP[h] {
			tokInter++
		}
	}
	tokContainment := 0.0
	if len(candFP) > 0 {
		tokContainment = float64(tokInter) / float64(len(candFP))
	}
	tokUnion := len(candFP) + len(upFP) - tokInter
	tokJaccard := 0.0
	if tokUnion > 0 {
		tokJaccard = float64(tokInter) / float64(tokUnion)
	}

	candNorm := normalizeIdentSet(candRawIdents)
	upNorm := normalizeIdentSet(upRawIdents)
	var shared []string
	for id := range candNorm {
		if upNorm[id] {
			shared = append(shared, id)
		}
	}
	sort.Strings(shared)

	identUnion := len(candNorm) + len(upNorm) - len(shared)
	identJaccard := 0.0
	if identUnion > 0 {
		identJaccard = float64(len(shared)) / float64(identUnion)
	}

	res := SimilarityResult{
		TokenContainment:      tokContainment,
		TokenJaccard:          tokJaccard,
		IdentJaccard:          identJaccard,
		SharedIdentifiers:     shared,
		CandidateFingerprints: len(candFP),
		UpstreamFingerprints:  len(upFP),
		Passed:                true,
	}

	var reasons []string
	if tokContainment >= thresh.MaxTokenContainment {
		reasons = append(reasons, fmt.Sprintf("token containment %.3f >= %.3f", tokContainment, thresh.MaxTokenContainment))
	}
	if identJaccard >= thresh.MaxIdentJaccard {
		reasons = append(reasons, fmt.Sprintf("non-generic identifier Jaccard %.3f >= %.3f (%d shared)", identJaccard, thresh.MaxIdentJaccard, len(shared)))
	}
	if len(reasons) > 0 {
		res.Passed = false
		res.Reason = strings.Join(reasons, "; ")
	}
	return res
}

// ReadCSources loads all .c and .h files from a file or directory path.
func ReadCSources(path string) ([]string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		return []string{string(b)}, nil
	}
	var out []string
	err = filepath.WalkDir(path, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "test" || name == "tests" || name == "example" || name == "examples" {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if ext == ".c" || ext == ".h" {
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			out = append(out, string(b))
		}
		return nil
	})
	return out, err
}

// lexC tokenizes C source into normalized structural tokens (comments/whitespace
// stripped, identifiers -> "ID", literals -> "NUM"/"STR"/"CHR", long constant
// tables collapsed to "CONST_TABLE") and returns the raw non-keyword identifiers.
func lexC(src string) ([]string, map[string]bool) {
	var rawToks []string
	idents := make(map[string]bool)
	n := len(src)
	i := 0
	for i < n {
		c := src[i]
		// Whitespace
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f' || c == '\v' {
			i++
			continue
		}
		// Block comment
		if c == '/' && i+1 < n && src[i+1] == '*' {
			i += 2
			for i+1 < n && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			if i+1 < n {
				i += 2
			}
			continue
		}
		// Line comment
		if c == '/' && i+1 < n && src[i+1] == '/' {
			i += 2
			for i < n && src[i] != '\n' {
				i++
			}
			continue
		}
		// String literal
		if c == '"' {
			i++
			for i < n && src[i] != '"' {
				if src[i] == '\\' && i+1 < n {
					i += 2
				} else {
					i++
				}
			}
			if i < n {
				i++
			}
			rawToks = append(rawToks, "STR")
			continue
		}
		// Char literal
		if c == '\'' {
			i++
			for i < n && src[i] != '\'' {
				if src[i] == '\\' && i+1 < n {
					i += 2
				} else {
					i++
				}
			}
			if i < n {
				i++
			}
			rawToks = append(rawToks, "CHR")
			continue
		}
		// Number literal
		if c >= '0' && c <= '9' {
			i++
			for i < n && (isIdentCont(src[i]) || src[i] == '.') {
				i++
			}
			rawToks = append(rawToks, "NUM")
			continue
		}
		// Identifier or keyword
		if isIdentStart(c) {
			start := i
			i++
			for i < n && isIdentCont(src[i]) {
				i++
			}
			word := src[start:i]
			if cKeywords[word] {
				rawToks = append(rawToks, word)
			} else {
				rawToks = append(rawToks, "ID")
				idents[word] = true
			}
			continue
		}
		// Multi-char operators
		if i+1 < n {
			two := src[i : i+2]
			switch two {
			case "==", "!=", "<=", ">=", "&&", "||", "<<", ">>", "->", "++", "--", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=":
				rawToks = append(rawToks, two)
				i += 2
				continue
			}
		}
		rawToks = append(rawToks, string(c))
		i++
	}
	return collapseConstTables(rawToks), idents
}

// collapseConstTables replaces brace-enclosed lists of >= 8 numeric constants
// (such as FIPS 180-4 K[64] or 256-entry lookup tables) with a single token so
// standard-dictated tables do not distort structural token similarity.
func collapseConstTables(toks []string) []string {
	out := make([]string, 0, len(toks))
	i := 0
	for i < len(toks) {
		if toks[i] == "{" {
			j := i + 1
			nums := 0
			onlyNums := true
			for j < len(toks) && toks[j] != "}" {
				t := toks[j]
				if t == "NUM" {
					nums++
				} else if t != "," && t != "-" && t != "+" && t != "(" && t != ")" && t != "ID" {
					onlyNums = false
					break
				}
				j++
			}
			if onlyNums && j < len(toks) && toks[j] == "}" && nums >= 8 {
				out = append(out, "{", "CONST_TABLE", "}")
				i = j + 1
				continue
			}
		}
		out = append(out, toks[i])
		i++
	}
	return out
}

func winnow(toks []string, k, w int) map[uint64]bool {
	fps := make(map[uint64]bool)
	if len(toks) < k {
		return fps
	}
	hashes := make([]uint64, 0, len(toks)-k+1)
	for i := 0; i <= len(toks)-k; i++ {
		h := fnv.New64a()
		for j := 0; j < k; j++ {
			_, _ = h.Write([]byte(toks[i+j]))
			_, _ = h.Write([]byte{0})
		}
		hashes = append(hashes, h.Sum64())
	}
	if len(hashes) <= w {
		minH := hashes[0]
		for _, h := range hashes[1:] {
			if h < minH {
				minH = h
			}
		}
		fps[minH] = true
		return fps
	}
	for i := 0; i <= len(hashes)-w; i++ {
		minH := hashes[i]
		for j := 1; j < w; j++ {
			if hashes[i+j] < minH {
				minH = hashes[i+j]
			}
		}
		fps[minH] = true
	}
	return fps
}

// normalizeIdentSet strips common project/Tartarus prefixes (e.g. t_json_,
// t_sha256_, lib_) and drops C keywords, Tartarus primitive types, short
// loop variables, and ultra-generic C names so translated symbols collide.
func normalizeIdentSet(raw map[string]bool) map[string]bool {
	// Detect dominant prefix (like "lib_" or "t_json_") to normalize translated names.
	prefixCounts := make(map[string]int)
	for id := range raw {
		low := strings.ToLower(id)
		if strings.HasPrefix(low, "t_") {
			rest := low[2:]
			if idx := strings.IndexByte(rest, '_'); idx > 0 {
				prefixCounts["t_"+rest[:idx+1]]++
			}
		} else if idx := strings.IndexByte(low, '_'); idx >= 2 && idx <= 8 {
			prefixCounts[low[:idx+1]]++
		}
	}
	dominantPrefix := ""
	dominantCount := 0
	for p, c := range prefixCounts {
		if c >= 4 && c > dominantCount {
			dominantPrefix = p
			dominantCount = c
		}
	}

	out := make(map[string]bool)
	for id := range raw {
		low := strings.ToLower(id)
		if isIgnoredIdent(low) {
			continue
		}
		if dominantPrefix != "" && strings.HasPrefix(low, dominantPrefix) {
			stripped := strings.TrimPrefix(low, dominantPrefix)
			if !isIgnoredIdent(stripped) {
				out[stripped] = true
				continue
			}
		}
		out[low] = true
	}
	return out
}

func isIgnoredIdent(low string) bool {
	if len(low) <= 2 {
		return true
	}
	if cKeywords[low] || genericIdents[low] || tartarusPrimitives[low] {
		return true
	}
	return false
}

func isIdentStart(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
}

func isIdentCont(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}

var cKeywords = map[string]bool{
	"auto": true, "break": true, "case": true, "char": true, "const": true,
	"continue": true, "default": true, "do": true, "double": true, "else": true,
	"enum": true, "extern": true, "float": true, "for": true, "goto": true,
	"if": true, "inline": true, "int": true, "long": true, "register": true,
	"restrict": true, "return": true, "short": true, "signed": true, "sizeof": true,
	"static": true, "struct": true, "switch": true, "typedef": true, "union": true,
	"unsigned": true, "void": true, "volatile": true, "while": true,
	"include": true, "define": true, "ifdef": true, "ifndef": true, "endif": true,
	"undef": true, "pragma": true, "elif": true, "defined": true,
}

var tartarusPrimitives = map[string]bool{
	"t_u8": true, "t_i8": true, "t_u16": true, "t_i16": true,
	"t_u32": true, "t_i32": true, "t_u64": true, "t_i64": true, "t_q15": true, "t_q31": true,
	"t_bool": true, "t_true": true, "t_false": true, "t_assert": true,
	"t_static_assert": true, "t_secure_zero": true, "t_secure_zero_u32": true,
	"t_wrap_add_u32": true, "t_wrap_sub_u32": true, "t_wrap_mul_u32": true,
	"t_rotl_u32": true, "t_rotr_u32": true, "t_emit_u32": true, "t_emit_i32": true,
	"t_le16_read": true, "t_le16_write": true, "t_le32_read": true, "t_le32_write": true,
	"t_be16_read": true, "t_be16_write": true, "t_be32_read": true, "t_be32_write": true,
	"t_bits_get_u32": true, "t_bits_set_u32": true,
	"t_clz_u32": true, "t_ctz_u32": true, "t_popcnt_u32": true,
	"size_t": true, "uint8_t": true, "uint16_t": true, "uint32_t": true, "uint64_t": true,
	"int8_t": true, "int16_t": true, "int32_t": true, "int64_t": true,
	"null": true, "true": true, "false": true,
	"__cplusplus": true, "stddef": true, "stdint": true, "string": true,
}

var genericIdents = map[string]bool{
	"init": true, "main": true, "len": true, "buf": true, "src": true, "dst": true,
	"out": true, "err": true, "res": true, "val": true, "idx": true, "off": true,
	"cap": true, "max": true, "min": true, "ret": true, "tmp": true, "cur": true,
	"end": true, "pos": true, "ptr": true, "str": true, "num": true, "cnt": true,
	"key": true, "arg": true, "data": true, "size": true, "type": true, "code": true,
	"next": true, "prev": true, "start": true, "count": true, "state": true,
	"index": true, "error": true, "flags": true, "mode": true, "limit": true,
	"depth": true, "bytes": true, "value": true, "input": true, "output": true,
	"status": true, "result": true, "memcpy": true, "memset": true, "memcmp": true,
	"strlen": true, "ctx": true, "len_in": true, "out_len": true, "out_count": true,
}

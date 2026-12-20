package contract

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// FeatureMacroRuleID is the L0 rule reported when a Tier 0 manifest or build
// flag sets a feature-test macro (CP 8.44, Q39b).
const FeatureMacroRuleID = "T-L0-FEATURE-MACRO"

// FeatureTestMacros is the single canonical list of feature-test macro names
// rejected in Tier 0 manifests, build flags, and C source (CP 8.27, CP 8.44,
// Q39b). tools/tartarus-lint/src/feature_macros_gen.h is generated from this
// list and FeatureTestMacroPrefixes; TestFeatureTestMacrosHeaderInSync fails
// if the two diverge.
var FeatureTestMacros = []string{
	"_ALL_SOURCE",
	"_ATFILE_SOURCE",
	"_BSD_SOURCE",
	"_DARWIN_C_SOURCE",
	"_DEFAULT_SOURCE",
	"_DYNAMIC_STACK_SIZE_SOURCE",
	"_FILE_OFFSET_BITS",
	"_FORTIFY_SOURCE",
	"_GNU_SOURCE",
	"_LARGEFILE64_SOURCE",
	"_LARGEFILE_SOURCE",
	"_NETBSD_SOURCE",
	"_OPENBSD_SOURCE",
	"_POSIX_C_SOURCE",
	"_POSIX_SOURCE",
	"_REENTRANT",
	"_SVID_SOURCE",
	"_THREAD_SAFE",
	"_TIME_BITS",
	"_XOPEN_SOURCE",
	"_XOPEN_SOURCE_EXTENDED",
	"__BSD_VISIBLE",
	"__EXTENSIONS__",
}

// FeatureTestMacroPrefixes lists reserved prefixes for families of
// feature-test macros (ISO C standard and Annex K feature macros).
var FeatureTestMacroPrefixes = []string{
	"_ISOC",
	"__STDC_WANT_",
}

var featureTestMacroSet map[string]bool

func init() {
	featureTestMacroSet = make(map[string]bool, len(FeatureTestMacros))
	for _, name := range FeatureTestMacros {
		featureTestMacroSet[name] = true
	}
}

// FeatureMacroError (CP 8.44, Q39b) reports a feature-test macro in a Tier 0
// manifest defines list or build flag.
type FeatureMacroError struct {
	Macro string
	Where string
}

func (e *FeatureMacroError) Error() string {
	return fmt.Sprintf("feature-test macro '%s' is forbidden in Tier 0 %s: capabilities must come from the lane qualification probe (arch/<lane>/os_decls.json) and core/t_os",
		e.Macro, e.Where)
}

// IsFeatureTestMacro reports whether name is a feature-test macro from
// FeatureTestMacros or matches one of FeatureTestMacroPrefixes.
func IsFeatureTestMacro(name string) bool {
	if name == "" {
		return false
	}
	if featureTestMacroSet[name] {
		return true
	}
	for _, p := range FeatureTestMacroPrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// FeatureTestMacroFromDefine extracts the macro name from a NAME or NAME=VALUE
// define string and reports whether it is a feature-test macro.
func FeatureTestMacroFromDefine(def string) (string, bool) {
	name := def
	if eq := strings.IndexByte(def, '='); eq >= 0 {
		name = def[:eq]
	}
	name = strings.TrimSpace(name)
	if IsFeatureTestMacro(name) {
		return name, true
	}
	return "", false
}

// FindFeatureTestMacroInFlags scans compiler flag tokens for any -D, -U, or
// preprocessor pass-through flag (-Wp,-D..., -Wp,-U..., -Xpreprocessor) that
// sets or unsets a feature-test macro. It returns the macro name and the flag
// token that carried it.
func FindFeatureTestMacroInFlags(flags []string) (macro, flag string, ok bool) {
	var tokens []string
	for _, raw := range flags {
		if strings.ContainsAny(raw, " \t\r\n") {
			tokens = append(tokens, strings.Fields(raw)...)
		} else if raw != "" {
			tokens = append(tokens, raw)
		}
	}
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if tok == "-Xpreprocessor" && i+1 < len(tokens) {
			i++
			tok = tokens[i]
		}
		if strings.HasPrefix(tok, "-Wp,") {
			parts := strings.Split(tok[4:], ",")
			for j := 0; j < len(parts); j++ {
				p := parts[j]
				if (p == "-D" || p == "-U") && j+1 < len(parts) {
					if m, matched := FeatureTestMacroFromDefine(parts[j+1]); matched {
						return m, tok, true
					}
					j++
					continue
				}
				if (strings.HasPrefix(p, "-D") || strings.HasPrefix(p, "-U")) && len(p) > 2 {
					if m, matched := FeatureTestMacroFromDefine(p[2:]); matched {
						return m, tok, true
					}
				}
			}
			continue
		}
		if (tok == "-D" || tok == "-U") && i+1 < len(tokens) {
			if m, matched := FeatureTestMacroFromDefine(tokens[i+1]); matched {
				return m, tok + " " + tokens[i+1], true
			}
			i++
			continue
		}
		if (strings.HasPrefix(tok, "-D") || strings.HasPrefix(tok, "-U")) && len(tok) > 2 {
			if m, matched := FeatureTestMacroFromDefine(tok[2:]); matched {
				return m, tok, true
			}
			continue
		}
		if !strings.HasPrefix(tok, "-") {
			if m, matched := FeatureTestMacroFromDefine(tok); matched {
				return m, tok, true
			}
		}
	}
	return "", "", false
}

// isManifestFlagKey reports whether a tartarus.json key names a compiler-flag
// or extra-flag field (cflags, c_flags, extra_flags, cppflags, build_flags, …).
func isManifestFlagKey(key string) bool {
	return strings.Contains(strings.ToLower(key), "flag")
}

// checkManifestFlagFields inspects raw tartarus.json for any cflags/extra-flag
// field containing a feature-test macro on a Tier 0 (portable) slice. Tiers
// 1-3 keep their flags.
func checkManifestFlagFields(data []byte, compliance string) error {
	if compliance != CompliancePortable {
		return nil
	}
	var v interface{}
	if err := json.Unmarshal(data, &v); err != nil {
		return nil
	}
	return walkManifestFlagFields(v, "")
}

func walkManifestFlagFields(v interface{}, path string) error {
	switch t := v.(type) {
	case map[string]interface{}:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			subPath := k
			if path != "" {
				subPath = path + "." + k
			}
			if isManifestFlagKey(k) {
				if flags := extractFlagStrings(t[k]); len(flags) > 0 {
					if macro, _, ok := FindFeatureTestMacroInFlags(flags); ok {
						return &FeatureMacroError{Macro: macro, Where: subPath}
					}
				}
			}
			if err := walkManifestFlagFields(t[k], subPath); err != nil {
				return err
			}
		}
	case []interface{}:
		for i, elem := range t {
			if err := walkManifestFlagFields(elem, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	}
	return nil
}

func extractFlagStrings(v interface{}) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []interface{}:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

// RenderFeatureMacrosHeader renders tools/tartarus-lint/src/feature_macros_gen.h
// directly from FeatureTestMacros and FeatureTestMacroPrefixes so the C++ lint
// and Go contract validator share one canonical list.
func RenderFeatureMacrosHeader() string {
	var b strings.Builder
	b.WriteString("// Code generated from internal/contract/features.go; DO NOT EDIT.\n")
	b.WriteString("// Regenerate with: TARTARUS_UPDATE_FEATURE_MACROS=1 go test ./internal/contract -run '^TestFeatureTestMacrosHeaderInSync$'\n")
	b.WriteString("#ifndef TARTARUS_LINT_FEATURE_MACROS_GEN_H\n")
	b.WriteString("#define TARTARUS_LINT_FEATURE_MACROS_GEN_H\n\n")
	b.WriteString("#include <cstddef>\n\n")
	b.WriteString("namespace tartarus {\n\n")
	b.WriteString("static const char *const kFeatureTestMacroPrefixes[] = {\n")
	for _, p := range FeatureTestMacroPrefixes {
		fmt.Fprintf(&b, "    %q,\n", p)
	}
	b.WriteString("};\n")
	b.WriteString("static const std::size_t kFeatureTestMacroPrefixCount =\n")
	b.WriteString("    sizeof(kFeatureTestMacroPrefixes) / sizeof(kFeatureTestMacroPrefixes[0]);\n\n")
	b.WriteString("static const char *const kFeatureTestMacros[] = {\n")
	for _, name := range FeatureTestMacros {
		fmt.Fprintf(&b, "    %q,\n", name)
	}
	b.WriteString("};\n")
	b.WriteString("static const std::size_t kFeatureTestMacroCount =\n")
	b.WriteString("    sizeof(kFeatureTestMacros) / sizeof(kFeatureTestMacros[0]);\n\n")
	b.WriteString("} // namespace tartarus\n\n")
	b.WriteString("#endif // TARTARUS_LINT_FEATURE_MACROS_GEN_H\n")
	return b.String()
}

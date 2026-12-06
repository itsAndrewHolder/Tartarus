package diag

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
	"regexp"
	"strings"
)

// LoadSchemaFile reads a JSON Schema (schemas/report.v2.json) as generic JSON.
func LoadSchemaFile(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("parse schema %s: %w", path, err)
	}
	return root, nil
}

// ValidateJSON checks a decoded JSON document against root with the
// stdlib-only validator below (CP 1.1: no JSON-schema library). It returns
// one message per violation; an empty result means the document is valid.
func ValidateJSON(root map[string]any, doc any) []string {
	var errs []string
	validateValue(root, root, doc, "$", &errs)
	return errs
}

// validateValue checks value against a schema node for the JSON Schema subset
// the report schema uses: type (including type arrays), required, enum,
// properties, additionalProperties:false, items, $ref to #/$defs/X, minimum,
// minLength, minItems, pattern and if/then.
func validateValue(root map[string]any, node, value any, at string, errs *[]string) {
	schema, ok := node.(map[string]any)
	if !ok {
		*errs = append(*errs, fmt.Sprintf("%s: schema node is not an object", at))
		return
	}

	if ref, ok := schema["$ref"].(string); ok {
		target, err := resolveRef(root, ref)
		if err != nil {
			*errs = append(*errs, fmt.Sprintf("%s: %v", at, err))
			return
		}
		validateValue(root, target, value, at, errs)
		return
	}

	if want, ok := schema["type"]; ok && !matchesType(want, value) {
		*errs = append(*errs, fmt.Sprintf("%s: want type %v, got %T (%v)", at, want, value, value))
		return
	}

	if enum, ok := schema["enum"].([]any); ok && !containsJSON(enum, value) {
		*errs = append(*errs, fmt.Sprintf("%s: %v is not one of %v", at, value, enum))
	}

	if min, ok := schema["minimum"].(float64); ok {
		if n, isNum := toFloat(value); isNum && n < min {
			*errs = append(*errs, fmt.Sprintf("%s: %v is below minimum %v", at, value, min))
		}
	}

	if minLen, ok := schema["minLength"].(float64); ok {
		if s, isStr := value.(string); isStr && float64(len(s)) < minLen {
			*errs = append(*errs, fmt.Sprintf("%s: string shorter than minLength %v", at, minLen))
		}
	}

	if pat, ok := schema["pattern"].(string); ok {
		s, isStr := value.(string)
		if !isStr {
			*errs = append(*errs, fmt.Sprintf("%s: pattern requires a string, got %T", at, value))
		} else {
			re, err := regexp.Compile(pat)
			if err != nil {
				*errs = append(*errs, fmt.Sprintf("%s: invalid pattern %q: %v", at, pat, err))
			} else if !re.MatchString(s) {
				*errs = append(*errs, fmt.Sprintf("%s: %q does not match %q", at, s, pat))
			}
		}
	}

	// if/then (CP 3.6): when value matches `if`, it must also match `then`.
	if cond, ok := schema["if"]; ok {
		if then, ok := schema["then"]; ok {
			var probe []string
			validateValue(root, cond, value, at, &probe)
			if len(probe) == 0 {
				validateValue(root, then, value, at, errs)
			}
		}
	}

	if obj, isObj := value.(map[string]any); isObj {
		props, _ := schema["properties"].(map[string]any)
		if req, ok := schema["required"].([]any); ok {
			for _, want := range req {
				name, _ := want.(string)
				if _, present := obj[name]; !present {
					*errs = append(*errs, fmt.Sprintf("%s: missing required property %q", at, name))
				}
			}
		}
		for name, sub := range props {
			if v, present := obj[name]; present {
				validateValue(root, sub, v, at+"."+name, errs)
			}
		}
		if allowed, isBool := schema["additionalProperties"].(bool); isBool && !allowed {
			for name := range obj {
				if _, known := props[name]; !known {
					*errs = append(*errs, fmt.Sprintf("%s: unexpected property %q", at, name))
				}
			}
		}
	}

	if arr, isArr := value.([]any); isArr {
		if minItems, ok := schema["minItems"].(float64); ok && float64(len(arr)) < minItems {
			*errs = append(*errs, fmt.Sprintf("%s: array shorter than minItems %v", at, minItems))
		}
		if items, ok := schema["items"]; ok {
			for i, v := range arr {
				validateValue(root, items, v, fmt.Sprintf("%s[%d]", at, i), errs)
			}
		}
	}
}

// resolveRef resolves a local "#/$defs/<name>" reference.
func resolveRef(root map[string]any, ref string) (any, error) {
	const prefix = "#/$defs/"
	if !strings.HasPrefix(ref, prefix) {
		return nil, fmt.Errorf("unsupported $ref %q (only %s<name> is supported)", ref, prefix)
	}
	name := strings.TrimPrefix(ref, prefix)
	defs, ok := root["$defs"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("schema has no $defs for $ref %q", ref)
	}
	def, ok := defs[name]
	if !ok {
		return nil, fmt.Errorf("unresolved $ref %q", ref)
	}
	return def, nil
}

// matchesType reports whether value satisfies a "type" keyword, which may be a
// single type name or an array of type names.
func matchesType(want, value any) bool {
	switch w := want.(type) {
	case string:
		return matchesTypeName(w, value)
	case []any:
		for _, item := range w {
			if name, ok := item.(string); ok && matchesTypeName(name, value) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func matchesTypeName(name string, value any) bool {
	switch name {
	case "object":
		_, ok := value.(map[string]any)
		return ok
	case "array":
		_, ok := value.([]any)
		return ok
	case "string":
		_, ok := value.(string)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "null":
		return value == nil
	case "integer":
		n, isNum := toFloat(value)
		return isNum && n == math.Trunc(n)
	case "number":
		_, isNum := toFloat(value)
		return isNum
	default:
		return false
	}
}

func toFloat(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		f, err := v.Float64()
		if err != nil {
			return 0, false
		}
		return f, true
	default:
		return 0, false
	}
}

func containsJSON(list []any, value any) bool {
	for _, item := range list {
		if jsonEqual(item, value) {
			return true
		}
	}
	return false
}

func jsonEqual(a, b any) bool {
	if af, ok := toFloat(a); ok {
		if bf, ok2 := toFloat(b); ok2 {
			return af == bf
		}
		return false
	}
	return reflect.DeepEqual(a, b)
}

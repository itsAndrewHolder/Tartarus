package contract

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// checkNoMisraClaim (CP 4.4, CP 9.13c, Q6/U9) refuses a manifest that states a
// MISRA claim itself. Tartarus computes the claim from the tier and the
// findings, so no manifest key may state one; for a tier MISRA C:2025 does not
// cover (C23, C++) the error says that such a claim could not be true.
func checkNoMisraClaim(data []byte, compliance string) error {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return nil // the parse reports malformed JSON
	}
	keys := make([]string, 0, len(top))
	for k := range top {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		lk := strings.ToLower(k)
		if !strings.Contains(lk, "misra") && lk != "claim" && !strings.HasSuffix(lk, "_claim") {
			continue
		}
		if why := noMisraScope(compliance); why != "" {
			return fmt.Errorf("key %q claims MISRA conformance, but compliance %q can make no MISRA claim: %s; remove the key", k, compliance, why)
		}
		return fmt.Errorf("key %q states a MISRA claim, but the claim is computed from the compliance tier and the findings, never declared; remove the key", k)
	}
	return nil
}

// noMisraScope says why MISRA C:2025 does not cover a tier, or "".
func noMisraScope(compliance string) string {
	switch {
	case compliance == ComplianceC23Strict:
		return "C23 is outside MISRA C:2025, which covers C90, C99 and C11/C17"
	case IsCxxTier(compliance):
		return "MISRA C:2025 does not cover C++"
	}
	return ""
}

// checkManifestKeys (CP 9.13c) refuses a key the manifest does not have, at
// any depth: a misspelled one ("stack_buget") used to be ignored, so the
// limit, probe or oracle it meant to set was silently absent.
func checkManifestKeys(data []byte) error {
	var m Manifest
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return fmt.Errorf("parse %s: %w (docs/manifest.md lists the keys)", ManifestFilename, err)
	}
	if err := keysAsWritten(data, reflect.TypeFor[Manifest]()); err != nil {
		return fmt.Errorf("parse %s: %w", ManifestFilename, err)
	}
	return nil
}

// keysAsWritten (CP 9.13m) refuses a key that differs from the manifest's only in
// case. Go's decoder takes "Proof_Gaps" for proof_gaps, and what reads the file as
// text (scripts/strictness-check.sh, jq) does not.
func keysAsWritten(data []byte, t reflect.Type) error {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Slice:
		var parts []json.RawMessage
		if json.Unmarshal(data, &parts) != nil {
			return nil // a type with a form of its own, which reads itself
		}
		for _, part := range parts {
			if err := keysAsWritten(part, t.Elem()); err != nil {
				return err
			}
		}
	case reflect.Struct:
		var keys map[string]json.RawMessage
		if json.Unmarshal(data, &keys) != nil {
			return nil
		}
		for i := range t.NumField() {
			field := t.Field(i)
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if name == "" || name == "-" {
				continue
			}
			for key, value := range keys {
				if !strings.EqualFold(key, name) {
					continue
				}
				if key != name {
					return fmt.Errorf("%q is written %s", key, name)
				}
				if err := keysAsWritten(value, field.Type); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

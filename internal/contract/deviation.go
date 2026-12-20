package contract

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DeviationError (CP 2.11, Q39) reports that a Tier 0 slice records a
// deviation or permit. Tier 0 is zero-deviation: there is no way to record
// one. Every slice is Tier 0 until manifest v2 (CP 3.1) adds tiers.
type DeviationError struct {
	Where string
}

func (e *DeviationError) Error() string {
	return fmt.Sprintf("Tier 0 slices may not record deviations or permits: %s (fix the findings instead)", e.Where)
}

// ManifestRuleID is the rule a LoadManifest error is reported under.
func ManifestRuleID(err error) string {
	var de *DeviationError
	if errors.As(err, &de) {
		return "T-L0-DEVIATION-FORBIDDEN"
	}
	var fm *FeatureMacroError
	if errors.As(err, &fm) {
		return FeatureMacroRuleID
	}
	var tr *TierRegressionError
	if errors.As(err, &tr) {
		return TierRegressionRuleID
	}
	return "T-L0-MANIFEST"
}

// checkNoDeviations fails when sliceDir has a deviations/ directory or the
// manifest JSON has a key, at any depth, naming a deviation or permit.
func checkNoDeviations(sliceDir string, data []byte) error {
	if fi, err := os.Stat(filepath.Join(sliceDir, "deviations")); err == nil && fi.IsDir() {
		return &DeviationError{Where: "deviations/ directory"}
	}
	var v interface{}
	if err := json.Unmarshal(data, &v); err != nil {
		return nil // the strict parse reports malformed JSON
	}
	if key := findDeviationKey(v); key != "" {
		return &DeviationError{Where: fmt.Sprintf("%s key %q", ManifestFilename, key)}
	}
	return nil
}

func findDeviationKey(v interface{}) string {
	switch t := v.(type) {
	case map[string]interface{}:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			lk := strings.ToLower(k)
			if strings.Contains(lk, "deviation") || strings.Contains(lk, "permit") {
				return k
			}
			if found := findDeviationKey(t[k]); found != "" {
				return found
			}
		}
	case []interface{}:
		for _, e := range t {
			if found := findDeviationKey(e); found != "" {
				return found
			}
		}
	}
	return ""
}

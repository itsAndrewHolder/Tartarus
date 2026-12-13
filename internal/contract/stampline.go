package contract

import (
	"fmt"
	"regexp"
	"strings"
)

// LineV1 renders a schema=1 stamp.
func StampLineV1(version, env, mem string) string {
	return fmt.Sprintf("/* @tartarus-file version=%s schema=1 env=%s mem=%s */", version, env, mem)
}

// LineV2 renders the CP 3.8 schema=2 stamp: compliance=portable, or
// compliance=non_portable with the tier as profile and the reason on one line,
// never able to close the comment early.
func StampLineV2(version, env, mem, compliance, reason string) string {
	if compliance == "" || compliance == "portable" {
		return fmt.Sprintf("/* @tartarus-file version=%s schema=2 env=%s mem=%s compliance=portable */", version, env, mem)
	}
	r := strings.Join(strings.Fields(reason), " ")
	r = strings.ReplaceAll(r, "*/", "* /")
	return fmt.Sprintf("/* @tartarus-file version=%s schema=2 env=%s mem=%s compliance=non_portable profile=%s reason=%s */",
		version, env, mem, compliance, r)
}

// V1Fields returns env and mem of a schema=1 stamp line.
func StampV1Fields(line string) (env, mem string, ok bool) {
	m := stampV1Line.FindStringSubmatch(strings.TrimRight(line, "\r"))
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

var stampV1Line = regexp.MustCompile(`^/\* @tartarus-file version=\S+ schema=1 env=(\S+) mem=(\S+) \*/$`)

// UpgradeStampLine updates a v1 stamp to v2, or changes only the version of
// an existing v2 stamp. A removed storage policy in mem= becomes the policy
// tartarus upgrade writes into the manifest (CP 7.1). Preserve the file's
// line ending.
func UpgradeStampLine(line, version, compliance, reason string) (string, bool) {
	if env, mem, ok := StampV1Fields(line); ok {
		if next, legacy := UpgradeMemoryPolicy(mem); legacy {
			mem = next
		}
		next := StampLineV2(version, env, mem, compliance, reason)
		if strings.HasSuffix(line, "\r") {
			next += "\r"
		}
		return next, true
	}
	body := strings.TrimSuffix(line, "\r")
	if v := stampV2Version.FindStringSubmatchIndex(body); v != nil {
		mem := body[v[4]:v[5]]
		if next, legacy := UpgradeMemoryPolicy(mem); legacy {
			mem = next
		}
		return body[:v[2]] + version + body[v[3]:v[4]] + mem + body[v[5]:] + line[len(body):], true
	}
	return line, false
}

// StampMem returns the mem= value of a v1 or v2 stamp line.
func StampMem(line string) (string, bool) {
	if _, mem, ok := StampV1Fields(line); ok {
		return mem, true
	}
	if v := stampV2Version.FindStringSubmatch(strings.TrimRight(line, "\r")); v != nil {
		return v[2], true
	}
	return "", false
}

// CheckStampMem compares a stamp's mem= with the manifest's storage policy
// (CP 7.1). It mirrors the tartarus-lint T-L1-PROVENANCE-STAMP comparison:
// a stamp that parses and names another policy is a mismatch; a missing or
// malformed stamp is reported by the stamp checks themselves.
func CheckStampMem(line, memory string) error {
	mem, ok := StampMem(line)
	if !ok || mem == memory {
		return nil
	}
	return fmt.Errorf("T-L1-PROVENANCE-STAMP: stamp declares mem=%s, but tartarus.json declares memory %s", mem, memory)
}

var stampV2Version = regexp.MustCompile(`^/\* @tartarus-file version=(\S+) schema=2 env=\S+ mem=(\S+) compliance=.* \*/?$`)

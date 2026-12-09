// Package sites defines the identity and build metadata of an assertion.
package sites

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

const Filename = "assert_sites.json"

type Site struct {
	File     string `json:"file"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
	Function string `json:"function"`
	Ordinal  int    `json:"ordinal"`
	CondText string `json:"cond_text"`
	Kind     string `json:"kind"`
	ID       uint32 `json:"-"`
}

type Table struct {
	Schema string          `json:"schema"`
	Image  string          `json:"image"`
	Sites  map[string]Site `json:"sites"`
}

func NewTable(image string) *Table {
	return &Table{Schema: "assert-sites/2", Image: image, Sites: make(map[string]Site)}
}

func (table *Table) Add(site Site) error {
	key := fmt.Sprintf("%08x", site.ID)
	if prior, exists := table.Sites[key]; exists {
		return CheckCollision(prior, site)
	}
	table.Sites[key] = site
	return nil
}

func CheckCollision(first, second Site) error {
	return fmt.Errorf("assertion site collision %08x at %s:%d and %s:%d; set site_salts[%q] to a small integer",
		second.ID, first.File, first.Line, second.File, second.Line,
		SaltKey(second.File, second.Function, second.Ordinal))
}

func SaltKey(file, function string, ordinal int) string {
	return fmt.Sprintf("%s:%s:%d", normalizePath(file), function, ordinal)
}

func ID(file, function string, ordinal int, cond []byte) uint32 {
	return hashID(file, function, ordinal, cond, "")
}

func SaltedID(file, function string, ordinal int, cond []byte, salts map[string]int) uint32 {
	salt, exists := salts[SaltKey(file, function, ordinal)]
	if !exists {
		return ID(file, function, ordinal, cond)
	}
	return hashID(file, function, ordinal, cond, "\x00"+strconv.Itoa(salt))
}

func hashID(file, function string, ordinal int, cond []byte, suffix string) uint32 {
	key := strings.Join([]string{normalizePath(file), function, strconv.Itoa(ordinal), normalizeCondition(string(cond))}, "\x00")
	sum := sha256.Sum256([]byte(key + suffix))
	id := binary.BigEndian.Uint32(sum[:4])
	if id == 0 {
		return 1
	}
	return id
}

func normalizePath(file string) string {
	return path.Clean(strings.ReplaceAll(file, "\\", "/"))
}

// Normalize whitespace and comments outside character and string literals.
func normalizeCondition(cond string) string {
	var normalized strings.Builder
	space := false
	for i := 0; i < len(cond); {
		switch {
		case strings.ContainsRune(" \t\r\n\v\f", rune(cond[i])):
			i++
			space = true
			continue
		case strings.HasPrefix(cond[i:], "/*"):
			end := strings.Index(cond[i+2:], "*/")
			if end < 0 {
				return normalized.String()
			}
			i += end + 4
			space = true
			continue
		case strings.HasPrefix(cond[i:], "//"):
			end := strings.IndexByte(cond[i+2:], '\n')
			if end < 0 {
				return normalized.String()
			}
			i += end + 3
			space = true
			continue
		}
		if space && normalized.Len() != 0 {
			normalized.WriteByte(' ')
		}
		space = false
		start := i
		quote := cond[i]
		i++
		if quote == '"' || quote == '\'' {
			for i < len(cond) {
				char := cond[i]
				i++
				if char == quote {
					break
				}
				if char == '\\' && i < len(cond) {
					i++
				}
			}
		}
		normalized.WriteString(cond[start:i])
	}
	return normalized.String()
}

// Write publishes a complete table atomically in an existing directory.
func (table *Table) Write(dir string) error {
	raw, err := json.MarshalIndent(table, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".assert-sites-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	// CreateTemp makes the file 0600; dependency slices are bind-mounted
	// read-only into sandboxes that may run as another uid, so publish the
	// table world-readable like the lock and state files.
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	_, writeErr := tmp.Write(append(raw, '\n'))
	closeErr := tmp.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, Filename))
}

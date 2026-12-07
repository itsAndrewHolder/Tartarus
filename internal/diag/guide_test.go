package diag

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// personaCanonicalOrder is the exact display order pinned by CP 4.14. Any
// reorder, rename, addition, or removal must be a deliberate, reviewed edit.
var personaCanonicalOrder = []string{
	"portable",
	"embedded",
	"driver",
	"kernel",
	"hpc",
	"linux-gnu",
	"wasm",
	"adopt",
	"cxx",
	"gnu-kernel",
}

var personaStatusRe = regexp.MustCompile(`^(available now|arrives in M[0-9]+)$`)

// TestPersonaTableComplete pins the exact persona catalogue, the status table,
// the lookup paths, and the human renderings so the catalogue and the status
// table cannot drift apart.
func TestPersonaTableComplete(t *testing.T) {
	want := personaCanonicalOrder

	// PersonaIDs() must be exactly the canonical order.
	ids := PersonaIDs()
	if len(ids) != len(want) {
		t.Fatalf("PersonaIDs() returned %d IDs, want %d: %v", len(ids), len(want), ids)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("PersonaIDs()[%d] = %q, want %q (order drift)", i, ids[i], want[i])
		}
	}

	// ListPersonas() must match, in the same order.
	personas := ListPersonas()
	if len(personas) != len(want) {
		t.Fatalf("ListPersonas() returned %d personas, want %d", len(personas), len(want))
	}
	for i := range want {
		if personas[i].ID != want[i] {
			t.Fatalf("ListPersonas()[%d].ID = %q, want %q", i, personas[i].ID, want[i])
		}
	}

	// Pin both keys AND expected statuses so flipping an M12 lane to
	// "available now" (or vice versa) cannot slip past tests.
	wantStatus := map[string]PersonaStatus{
		"portable":   PersonaStatusAvailableNow,
		"embedded":   PersonaStatusArrivesInM12,
		"driver":     PersonaStatusArrivesInM12,
		"kernel":     PersonaStatusAvailableNow,
		"hpc":        PersonaStatusArrivesInM12,
		"linux-gnu":  PersonaStatusAvailableNow,
		"wasm":       PersonaStatusArrivesInM12,
		"adopt":      PersonaStatusAvailableNow,
		"cxx":        PersonaStatusAvailableNow,
		"gnu-kernel": PersonaStatusAvailableNow,
	}
	if len(personaStatusTable) != len(wantStatus) {
		t.Fatalf("personaStatusTable has %d keys, want %d: %v", len(personaStatusTable), len(wantStatus), personaStatusTable)
	}
	for id, wantSt := range wantStatus {
		gotSt, ok := personaStatusTable[id]
		if !ok {
			t.Fatalf("personaStatusTable missing %q", id)
		}
		if gotSt != wantSt {
			t.Fatalf("personaStatusTable[%q] = %q, want %q", id, gotSt, wantSt)
		}
	}

	for _, p := range personas {
		// Status is derived, so PersonaStatusFor must agree bit for bit.
		st, ok := PersonaStatusFor(p.ID)
		if !ok {
			t.Fatalf("PersonaStatusFor(%q) not found", p.ID)
		}
		if st != p.Status {
			t.Fatalf("PersonaStatusFor(%q) = %q, but persona Status = %q", p.ID, st, p.Status)
		}
		if !personaStatusRe.MatchString(string(p.Status)) {
			t.Fatalf("persona %q has status %q, want /%s/", p.ID, p.Status, personaStatusRe)
		}

		// LookupPersona must resolve every canonical persona.
		got, ok := LookupPersona(p.ID)
		if !ok {
			t.Fatalf("LookupPersona(%q) not found", p.ID)
		}
		if got.ID != p.ID || got.Status != p.Status {
			t.Fatalf("LookupPersona(%q) = {%q,%q}, want {%q,%q}", p.ID, got.ID, got.Status, p.ID, p.Status)
		}

		// Every persona must render a non-empty card that states its status.
		human := p.FormatHuman()
		if strings.TrimSpace(human) == "" {
			t.Fatalf("persona %q FormatHuman() is empty", p.ID)
		}
		if wantLine := "Status: " + string(p.Status); !strings.Contains(human, wantLine) {
			t.Fatalf("persona %q FormatHuman() missing %q:\n%s", p.ID, wantLine, human)
		}
		isPlanned := strings.Contains(human, "Planned, not shipped today")
		if p.Status == PersonaStatusArrivesInM12 {
			if !isPlanned {
				t.Fatalf("planned persona %q must explicitly say %q", p.ID, "Planned, not shipped today")
			}
			if !strings.HasPrefix(p.DeliveredBy, "M12") {
				t.Fatalf("planned persona %q DeliveredBy = %q, want M12 prefix", p.ID, p.DeliveredBy)
			}
		} else if isPlanned {
			t.Fatalf("available persona %q must not say %q", p.ID, "Planned, not shipped today")
		}
	}

	if _, ok := LookupPersona("nonexistent"); ok {
		t.Fatalf("LookupPersona(\"nonexistent\") unexpectedly succeeded")
	}

	// The list rendering must have each canonical persona in column 1, in order
	// (exact token check prevents substring masking like "kernel" inside "gnu-kernel").
	list := FormatPersonaList()
	lines := strings.Split(strings.TrimRight(list, "\n"), "\n")
	if len(lines) != len(want) {
		t.Fatalf("FormatPersonaList() has %d lines, want %d:\n%s", len(lines), len(want), list)
	}
	for i, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != want[i] {
			t.Fatalf("FormatPersonaList() line %d = %q, want first column %q", i, line, want[i])
		}
	}
}

// TestPersonaCxxAndGnuKernelOpening pins the shared opening sentence: a C++ or
// GNU C team must read the same promise first, verbatim.
func TestPersonaCxxAndGnuKernelOpening(t *testing.T) {
	for _, id := range []string{"cxx", "gnu-kernel"} {
		p, ok := LookupPersona(id)
		if !ok {
			t.Fatalf("LookupPersona(%q) not found", id)
		}
		if p.Opening != SharedMeetUsersOpening {
			t.Fatalf("persona %q Opening = %q, want SharedMeetUsersOpening %q", id, p.Opening, SharedMeetUsersOpening)
		}
		firstLine := strings.SplitN(p.FormatHuman(), "\n", 2)[0]
		if firstLine != SharedMeetUsersOpening {
			t.Fatalf("persona %q first line = %q, want %q", id, firstLine, SharedMeetUsersOpening)
		}
	}
}

// TestPersonaNoPermitOrDeviation keeps the marketing vocabulary out of persona
// cards: no permits, no deviations, no DP- escape hatches.
func TestPersonaNoPermitOrDeviation(t *testing.T) {
	banned := []string{"permit", "deviation", "dp-"}
	for _, p := range ListPersonas() {
		blob, err := json.Marshal(p)
		if err != nil {
			t.Fatalf("marshal persona %q: %v", p.ID, err)
		}
		for _, surface := range []struct {
			name string
			text string
		}{
			{"FormatHuman", p.FormatHuman()},
			{"json", string(blob)},
		} {
			lower := strings.ToLower(surface.text)
			for _, word := range banned {
				if strings.Contains(lower, word) {
					t.Fatalf("persona %q %s output contains banned token %q:\n%s", p.ID, surface.name, word, surface.text)
				}
			}
		}
	}
}

// --- MISRA deny-list helpers, byte-identical to internal/misra/table_test.go ---

var personaNonWord = regexp.MustCompile(`[^a-z0-9 ]+`)

// normalizePersonaText mirrors normalize() in internal/misra/table_test.go:
// lowercase, drop the fi/fl/ff ligature letters the PDF extraction loses, and
// keep only [a-z0-9 ] so both sides compare equal.
func normalizePersonaText(s string) string {
	s = strings.ToLower(s)
	for _, lig := range []string{"ffi", "ffl", "fi", "fl", "ff"} {
		s = strings.ReplaceAll(s, lig, "")
	}
	return strings.Join(strings.Fields(personaNonWord.ReplaceAllString(s, " ")), " ")
}

func personaHash6(w []string) string {
	sum := sha256.Sum256([]byte(strings.Join(w, " ")))
	return hex.EncodeToString(sum[:])[:16]
}

func loadPersonaDeny(t *testing.T) map[string]bool {
	t.Helper()
	f, err := os.Open("../misra/testdata/deny.sha256")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l != "" && !strings.HasPrefix(l, "#") {
			out[l] = true
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("scan deny list: %v", err)
	}
	if len(out) < 1000 {
		t.Fatalf("deny list has %d hashes, want >= 1000 (did testdata load?)", len(out))
	}
	return out
}

// TestNormalizePersonaText pins normalization parity with internal/misra/table_test.go.
func TestNormalizePersonaText(t *testing.T) {
	if got := normalizePersonaText("Identifier-Defined, FILE"); got != "identier dened le" {
		t.Fatalf("normalizePersonaText = %q, want %q", got, "identier dened le")
	}
}

// TestPersonaNoMisraText keeps persona prose free of MISRA headline text so the
// standard's wording is never paraphrased into our own docs.
func TestPersonaNoMisraText(t *testing.T) {
	deny := loadPersonaDeny(t)
	for _, p := range ListPersonas() {
		words := strings.Fields(normalizePersonaText(p.FormatHuman()))
		for i := 0; i+6 <= len(words); i++ {
			window := words[i : i+6]
			if deny[personaHash6(window)] {
				t.Fatalf("persona %q contains MISRA headline text: %q", p.ID, strings.Join(window, " "))
			}
		}
	}
}

// TestPersonaRulesExist keeps every persona actionable: at least one rule, and
// every named rule must resolve so `tartarus explain <ID>` works.
func TestPersonaRulesExist(t *testing.T) {
	for _, p := range ListPersonas() {
		if len(p.Rules) < 1 {
			t.Fatalf("persona %q has no rules", p.ID)
		}
		for _, id := range p.Rules {
			if strings.TrimSpace(id) == "" {
				t.Fatalf("persona %q has an empty rule ID", p.ID)
			}
			if _, ok := LookupRule(id); !ok {
				t.Fatalf("persona %q references unknown rule %q", p.ID, id)
			}
		}
	}
}

// TestPersonaRecursionPolicy pins Q22 wording: recursion is banned everywhere
// except in adopted (brownfield) code, and every card says so explicitly.
func TestPersonaRecursionPolicy(t *testing.T) {
	for _, p := range ListPersonas() {
		lower := strings.ToLower(p.FormatHuman())
		if !strings.Contains(lower, "recursion") {
			t.Fatalf("persona %q never mentions recursion", p.ID)
		}
		if p.ID == "adopt" {
			if !strings.Contains(lower, "allowed only in adopted code") {
				t.Fatalf("adopt persona must state recursion is allowed only in adopted code:\n%s", p.FormatHuman())
			}
			continue
		}
		if !strings.Contains(lower, "recursion is banned in tiers 0-3 and allowed only in adopted code") {
			t.Fatalf("persona %q must state exact Q22 recursion policy:\n%s", p.ID, p.FormatHuman())
		}
	}
}

// personaSubcommandRe matches lowercase command invocations only, so prose such
// as "Tartarus" or mid-sentence capitalisation is ignored.
var personaSubcommandRe = regexp.MustCompile(`\btartarus\s+([a-z][a-z0-9-]*)`)

// personaCmdTokenRe matches a real subcommand token in the usage table.
var personaCmdTokenRe = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

var personaGateNameRe = regexp.MustCompile(`^L[0-5]-[a-z0-9-]+$`)

// validatePersonaSubcommands proves every command a persona tells a user to run
// actually exists in the CLI and uses valid enum values for key flags.
func validatePersonaSubcommands(p PersonaGuide, valid map[string]bool) error {
	for i, cmd := range p.FirstCommands {
		fields := strings.Fields(cmd)
		if len(fields) < 2 {
			return fmt.Errorf("%s: FirstCommands[%d] %q is not a runnable tartarus command", p.ID, i, cmd)
		}
		if fields[0] != "tartarus" {
			return fmt.Errorf("%s: FirstCommands[%d] %q does not start with \"tartarus\"", p.ID, i, cmd)
		}
		if !valid[fields[1]] {
			return fmt.Errorf("%s: FirstCommands[%d] uses unknown subcommand %q", p.ID, i, fields[1])
		}
		if err := validateCommandArgs(p.ID, i, fields[1], fields[2:]); err != nil {
			return err
		}
	}
	for _, m := range personaSubcommandRe.FindAllStringSubmatch(p.FormatHuman(), -1) {
		if !valid[m[1]] {
			return fmt.Errorf("%s: prose references unknown subcommand %q", p.ID, m[1])
		}
	}
	return nil
}

func validateCommandArgs(id string, idx int, sub string, args []string) error {
	switch sub {
	case "ratchet":
		if len(args) == 0 || (args[0] != "init" && args[0] != "status") {
			return fmt.Errorf("%s: FirstCommands[%d] ratchet action must be init|status", id, idx)
		}
	case "check":
		for j := 0; j < len(args); j++ {
			if args[j] == "--phase" && j+1 < len(args) {
				if args[j+1] != "contract" && args[j+1] != "verify" {
					return fmt.Errorf("%s: FirstCommands[%d] invalid --phase %q", id, idx, args[j+1])
				}
			}
			if args[j] == "--only" && j+1 < len(args) {
				if !personaGateNameRe.MatchString(args[j+1]) {
					return fmt.Errorf("%s: FirstCommands[%d] invalid --only gate %q", id, idx, args[j+1])
				}
			}
		}
	case "build":
		for j := 0; j < len(args); j++ {
			if args[j] == "--target" && j+1 < len(args) {
				switch args[j+1] {
				case "native", "dos", "sparc":
				default:
					return fmt.Errorf("%s: FirstCommands[%d] invalid --target %q", id, idx, args[j+1])
				}
			}
		}
	}
	return nil
}

// TestPersonaNamesExistingSubcommands parses cmd/tartarus/main.go so the persona
// catalogue can never tell a user to run a command that does not exist.
func TestPersonaNamesExistingSubcommands(t *testing.T) {
	valid := collectPrintUsageSubcommands(t)

	// Anti-vacuity: a parser regression must fail loudly, not silently pass.
	if len(valid) < 18 {
		t.Fatalf("parsed only %d subcommands from printUsage, want >= 18: %v", len(valid), valid)
	}
	for _, must := range []string{"guide", "check", "adopt", "explain", "build"} {
		if !valid[must] {
			t.Fatalf("parsed subcommand set missing %q: %v", must, valid)
		}
	}

	for _, p := range ListPersonas() {
		if err := validatePersonaSubcommands(p, valid); err != nil {
			t.Fatalf("%v", err)
		}
	}

	t.Run("rejects_nonexistent_subcommand", func(t *testing.T) {
		synthetic := PersonaGuide{
			ID: "synthetic",
			FirstCommands: [3]string{
				"tartarus frobnicate --now",
				"tartarus check x --phase verify",
				"tartarus explain T-L1-NO-RECURSION",
			},
			Pitfalls: []string{"Do not run tartarus nonexistent-cmd; it is not a real command."},
		}
		err := validatePersonaSubcommands(synthetic, valid)
		if err == nil {
			t.Fatalf("expected error for synthetic FirstCommands with unknown subcommand")
		}
		if !strings.Contains(err.Error(), "frobnicate") {
			t.Fatalf("error %q must mention frobnicate", err.Error())
		}

		proseOnly := PersonaGuide{
			ID: "synthetic-prose",
			FirstCommands: [3]string{
				"tartarus check x --phase verify",
				"tartarus explain T-L1-NO-RECURSION",
				"tartarus guide",
			},
			Pitfalls: []string{"Never type tartarus nonexistent-cmd --help; it does not exist."},
		}
		err = validatePersonaSubcommands(proseOnly, valid)
		if err == nil {
			t.Fatalf("expected error for synthetic Pitfalls naming an unknown subcommand")
		}
		if !strings.Contains(err.Error(), "nonexistent-cmd") {
			t.Fatalf("error %q must mention nonexistent-cmd", err.Error())
		}
	})
}

// collectPrintUsageSubcommands parses printUsage from cmd/tartarus/main.go and
// returns the switch cases plus the "Commands:" block in its default branch.
func collectPrintUsageSubcommands(t *testing.T) map[string]bool {
	t.Helper()
	fset := token.NewFileSet()
	src := "../../cmd/tartarus/main.go"
	f, err := parser.ParseFile(fset, src, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse %s: %v", src, err)
	}

	var fn *ast.FuncDecl
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Recv != nil || fd.Name == nil || fd.Name.Name != "printUsage" {
			continue
		}
		fn = fd
		break
	}
	if fn == nil || fn.Body == nil {
		t.Fatalf("func printUsage not found in %s", src)
	}

	var sw *ast.SwitchStmt
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if sw != nil {
			return false
		}
		if s, ok := n.(*ast.SwitchStmt); ok {
			if ident, ok := s.Tag.(*ast.Ident); ok && ident.Name == "sub" {
				sw = s
				return false
			}
		}
		return true
	})
	if sw == nil {
		t.Fatalf("no switch statement in printUsage")
	}

	valid := map[string]bool{}
	var defaultClause *ast.CaseClause
	for _, stmt := range sw.Body.List {
		cc, ok := stmt.(*ast.CaseClause)
		if !ok {
			continue
		}
		if cc.List == nil {
			defaultClause = cc
			continue
		}
		for _, e := range cc.List {
			lit, ok := e.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				continue
			}
			name, uerr := strconv.Unquote(lit.Value)
			if uerr != nil {
				t.Fatalf("unquote usage case %s: %v", lit.Value, uerr)
			}
			valid[name] = true
		}
	}
	if defaultClause == nil {
		t.Fatalf("printUsage has no default branch with the Commands: list")
	}

	// The default branch prints one raw string template holding the Commands:
	// table; the `%s` slots are filled with the CLI version at run time.
	var template string
	for _, stmt := range defaultClause.Body {
		ast.Inspect(stmt, func(n ast.Node) bool {
			if template != "" {
				return false
			}
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s, uerr := strconv.Unquote(lit.Value)
			if uerr != nil || !strings.Contains(s, "Commands:") {
				return true
			}
			template = s
			return false
		})
	}
	if template == "" {
		t.Fatalf("printUsage default branch has no template containing \"Commands:\"")
	}

	inCommands := false
	for _, line := range strings.Split(template, "\n") {
		trimmed := strings.TrimSpace(line)
		if !inCommands {
			if trimmed == "Commands:" {
				inCommands = true
			}
			continue
		}
		// The table ends at the first blank line.
		if trimmed == "" {
			break
		}
		fields := strings.Fields(trimmed)
		if len(fields) == 0 || !personaCmdTokenRe.MatchString(fields[0]) {
			break
		}
		valid[fields[0]] = true
	}
	if !inCommands {
		t.Fatalf("printUsage default branch has no \"Commands:\" line")
	}
	return valid
}

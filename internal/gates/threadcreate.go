package gates

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/scanner"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

const threadCreateRule = "T-L1-THREAD-CREATE"

type threadCreateSite struct {
	CallerID string `json:"caller_id"`
	Callee   string `json:"callee"`
	Kind     string `json:"kind"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
}

type tuThreadCreateFile struct {
	TU    string             `json:"tu"`
	Sites []threadCreateSite `json:"sites"`
}

func isThreadCreator(name string) bool {
	switch name {
	case "pthread_create", "thrd_create", "CreateThread", "_beginthread", "_beginthreadex", "clone", "t_os_thread_create":
		return true
	}
	return false
}

// Read one artifact per production TU, including TUs with zero sites. A
// missing file, stale image or collision in the sanitized names fails closed.
// Extra inputs for test, model or fix generation are outside this check.
func runThreadCreateMerge(outDir, sliceDir string, m *contract.Manifest, adj map[string][]string) ([]diag.Diagnostic, error) {
	var sites []threadCreateSite
	for _, src := range sliceSourcePaths(sliceDir, m, "") {
		rel, err := filepath.Rel(sliceDir, src)
		if err != nil {
			return nil, err
		}
		tu := filepath.ToSlash(rel)
		base := "threadcreate." + strings.NewReplacer("/", "__", "\\", "__").Replace(tu) + ".json"
		raw, err := os.ReadFile(filepath.Join(outDir, base))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", base, err)
		}
		var doc tuThreadCreateFile
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, fmt.Errorf("parse %s: %w", base, err)
		}
		if doc.TU != tu || doc.Sites == nil {
			return nil, fmt.Errorf("%s: expected tu %q and a sites array", base, tu)
		}
		for i, site := range doc.Sites {
			if site.File == "" || site.Line < 1 || site.Column < 1 || site.Callee == "" ||
				(site.Kind != "call" && site.Kind != "address") {
				return nil, fmt.Errorf("%s: invalid site %d", base, i)
			}
			sites = append(sites, site)
		}
	}
	return checkThreadCreation(m, adj, sites), nil
}

// The stack merge sorts neighbors. BFS therefore selects one deterministic
// shortest witness even for cycles, joins and alternative backend definitions.
func threadParents(adj map[string][]string, root string) map[string]string {
	parents := make(map[string]string)
	if _, ok := adj[root]; !ok {
		return parents
	}
	parents[root] = ""
	queue := []string{root}
	for i := 0; i < len(queue); i++ {
		for _, child := range adj[queue[i]] {
			if _, seen := parents[child]; !seen {
				parents[child] = queue[i]
				queue = append(queue, child)
			}
		}
	}
	return parents
}

func threadPath(parents map[string]string, site threadCreateSite) string {
	path := []string{site.Callee}
	for id := site.CallerID; id != ""; id = parents[id] {
		name := id
		if strings.HasPrefix(id, "static:") {
			name = id[strings.LastIndexByte(id, ':')+1:]
		}
		path = append(path, name)
	}
	slices.Reverse(path)
	return strings.Join(path, " -> ")
}

func checkThreadCreation(m *contract.Manifest, adj map[string][]string, sites []threadCreateSite) []diag.Diagnostic {
	if len(sites) == 0 {
		return nil
	}
	gate, severity := "L1-tartarus-lint", "error"
	if m.Triage == "foreign_quarantine" {
		gate, severity = "L1-quarantine-shell", "info"
	} else if m.Mode == contract.ModeAdopted {
		gate, severity = "adopt-thread-create", "info"
	} else if contract.IsCxxTier(m.EffectiveCompliance()) {
		// Dir 5.3 policy covers C Tiers 0-3 (and adopted/quarantine info); C++ Tiers 4-5
		// are consumer-only / adopted sibling slices.
		return nil
	}
	initParents := threadParents(adj, "t_threads_init")
	startParents := threadParents(adj, "t_threads_start")
	var ds []diag.Diagnostic
	for _, site := range sites {
		if !isThreadCreator(site.Callee) {
			continue
		}
		_, fromInit := initParents[site.CallerID]
		_, fromStart := startParents[site.CallerID]
		var reason string
		switch {
		case severity == "info":
			reason = "foreign code is outside Dir 5.3 enforcement"
		case site.Callee != "t_os_thread_create":
			if m.Name == "t_os" {
				continue
			}
			reason = "only core/t_os may use native thread creation"
		case m.Name != "t_threads":
			reason = "only core/t_threads may use t_os_thread_create"
		case site.Kind == "address":
			reason = "t_os_thread_create address must not escape; call directly from t_threads_init"
		case fromStart:
			reason = "thread creation is reachable from t_threads_start"
		case !fromInit:
			reason = "thread creation is not reachable from t_threads_init"
		default:
			continue
		}
		action := "call to "
		if site.Kind == "address" {
			action = "address taken of "
		}
		msg := fmt.Sprintf("Dir 5.3: %s%s (%s)", action, site.Callee, reason)
		if fromStart {
			msg += " via " + threadPath(startParents, site)
		}
		ds = append(ds, diag.Diagnostic{
			Gate: gate, Tool: "tartarus", RuleID: threadCreateRule, Severity: severity,
			File: site.File, Line: site.Line, Column: site.Column, Message: msg,
			Hint: "Create workers during pool initialization and submit work with t_threads_start.",
		})
	}
	return ds
}

// Adopted C has no lint AST. This lexical inventory is best effort: comments
// and quoted literals are skipped, directives are not expanded, and no
// finding contributes to the adopted baseline or the analyzer counters.
func adoptedThreadSites(file string, src []byte) []threadCreateSite {
	var lex scanner.Scanner
	lex.Init(bytes.NewReader(src))
	lex.Mode = scanner.ScanIdents | scanner.ScanStrings | scanner.ScanChars | scanner.ScanComments | scanner.SkipComments
	lex.Error = func(*scanner.Scanner, string) {} // The compiler owns C syntax errors.
	var out []threadCreateSite
	var prev string
	var prevTok rune
	for tok := lex.Scan(); tok != scanner.EOF; {
		name, pos := lex.TokenText(), lex.Position
		next := lex.Scan()
		if tok == scanner.Ident && isThreadCreator(name) {
			// Ignore ordinary prototypes, definitions and member accesses.
			expr := prevTok != scanner.Ident || prev == "return"
			kind := ""
			switch {
			case prev == "&":
				kind = "address"
			case expr && prev != "." && prev != ">" && next == '(':
				kind = "call"
			case (prev == "=" || prev == "(" || prev == "," || prev == "return") &&
				(next == ';' || next == ',' || next == ')'):
				kind = "address"
			}
			if kind != "" {
				out = append(out, threadCreateSite{
					Callee: name, Kind: kind, File: file, Line: pos.Line, Column: pos.Column,
				})
			}
		}
		prev, prevTok, tok = name, tok, next
	}
	return out
}

func reportAdoptedThreadCreation(rep *AdoptReport, tus []adoptTU) {
	seen := make(map[string]bool)
	var sites []threadCreateSite
	unreadable := 0
	var want, read []string
	for _, tu := range tus {
		if tu.lang != "c" || seen[tu.relFile] {
			continue
		}
		seen[tu.relFile] = true
		want = append(want, tu.relFile)
		raw, err := os.ReadFile(tu.absFile)
		if err != nil {
			unreadable++
			continue
		}
		read = append(read, tu.relFile)
		sites = append(sites, adoptedThreadSites(tu.relFile, raw)...)
	}
	if len(seen) == 0 {
		return
	}
	ds := checkThreadCreation(&contract.Manifest{Mode: contract.ModeAdopted}, nil, sites)
	rep.Diagnostics = append(rep.Diagnostics, ds...)
	rep.shown(diag.GateResult{
		Name:    "adopt-thread-create",
		Summary: fmt.Sprintf("scanned %d adopted C TU(s), %d unreadable, %d informational site(s)", len(seen)-unreadable, unreadable, len(ds)),
	}, want, read, nil)
}

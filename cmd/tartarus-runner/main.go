package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/gates"
)

func emitReport(rep diag.Report) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep); err != nil {
		fmt.Fprintf(os.Stderr, "encode report: %v\n", err)
		return 2
	}
	if rep.Status != diag.StatusPass {
		return 1
	}
	return 0
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: tartarus-runner <doctor|contract|amend|verify|verify-fast|triage> [--slice-dir=/workspace/src]")
		os.Exit(2)
	}

	ctx := context.Background()
	sub := os.Args[1]

	switch sub {
	case "doctor":
		rep := gates.RunDoctor(ctx)
		os.Exit(emitReport(rep))

	case "triage":
		fs := flag.NewFlagSet("triage", flag.ExitOnError)
		rootDir := fs.String("root", "/workspace/src", "root directory to scan")
		_ = fs.Parse(os.Args[2:])
		tr := gates.RunTriage(ctx, *rootDir)
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(tr); err != nil {
			fmt.Fprintf(os.Stderr, "encode triage report: %v\n", err)
			os.Exit(2)
		}
		if tr.Status != diag.StatusPass {
			os.Exit(1)
		}
		os.Exit(0)

	case "contract", "amend", "verify", "verify-fast":
		fs := flag.NewFlagSet(sub, flag.ExitOnError)
		sliceDir := fs.String("slice-dir", "/workspace/src", "slice directory inside container")
		_ = fs.Parse(os.Args[2:])

		m, err := contract.LoadManifest(*sliceDir)
		if err != nil {
			rep := diag.Report{
				Status: diag.StatusFail,
				Phase:  sub,
				Diagnostics: []diag.Diagnostic{{
					Gate:     "L0-manifest",
					Tool:     "tartarus-runner",
					RuleID:   "T-L0-MANIFEST",
					Severity: "error",
					Message:  err.Error(),
				}},
			}
			os.Exit(emitReport(rep))
		}

		var rep diag.Report
		switch sub {
		case "contract":
			rep = gates.RunContract(ctx, *sliceDir, m)
		case "amend":
			rep = gates.RunAmend(ctx, *sliceDir, m)
		case "verify-fast":
			rep = gates.RunVerifyFast(ctx, *sliceDir, m)
		default:
			rep = gates.RunVerify(ctx, *sliceDir, m)
		}
		os.Exit(emitReport(rep))

	default:
		fmt.Fprintf(os.Stderr, "unknown runner subcommand %q\n", sub)
		os.Exit(2)
	}
}

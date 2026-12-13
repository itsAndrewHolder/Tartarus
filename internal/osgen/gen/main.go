// Command gen writes core/t_os's generated OS-call seam (CP 7.13): run it
// with `go generate ./internal/osgen` (from internal/osgen, the repository
// root is ../..).
//
//	gen                        regenerate the header, wrappers, thunks and port-kit rows
//	gen -numbers-from <root>   first re-derive arch/os/syscall_numbers.tbl from the
//	                           UAPI headers under <root> (a copy of the image's
//	                           /usr/include tree; the doctor probe doc-os-syscalls
//	                           checks the committed file against the image itself)
//	gen -hooks-from <root>     first re-derive arch/os/syscall_hooks.tbl from the
//	                           sanitizer header under <root> (a copy of the image's
//	                           tree holding osgen.HooksHeader; the doctor probe
//	                           doc-os-hooks checks the committed file against the
//	                           image itself)
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/osgen"
)

func main() {
	root := flag.String("root", "../..", "repository root")
	numbersFrom := flag.String("numbers-from", "", "derive the syscall numbers from the UAPI headers under this root (image paths)")
	hooksFrom := flag.String("hooks-from", "", "derive the sanitizer hooks from the header under this root (image paths)")
	flag.Parse()
	if err := run(*root, *numbersFrom, *hooksFrom); err != nil {
		fmt.Fprintln(os.Stderr, "osgen:", err)
		os.Exit(1)
	}
}

func run(root, numbersFrom, hooksFrom string) error {
	if hooksFrom != "" {
		tbl, err := os.ReadFile(filepath.Join(root, osgen.TablePath))
		if err != nil {
			return err
		}
		rows, err := osgen.ParseTable(tbl)
		if err != nil {
			return err
		}
		header, err := os.ReadFile(filepath.Join(hooksFrom, strings.TrimPrefix(osgen.HooksHeader, "/")))
		if err != nil {
			return err
		}
		hooks, err := osgen.DeriveHooks(rows, header)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(root, osgen.HooksPath), osgen.RenderHooks(hooks), 0o644); err != nil {
			return err
		}
	}
	if numbersFrom != "" {
		tbl, err := os.ReadFile(filepath.Join(root, osgen.TablePath))
		if err != nil {
			return err
		}
		rows, err := osgen.ParseTable(tbl)
		if err != nil {
			return err
		}
		nums, err := osgen.DeriveNumbers(rows, func(cpu string) ([]byte, error) {
			p, ok := osgen.UAPIHeaders[cpu]
			if !ok {
				return nil, fmt.Errorf("no UAPI header for %s", cpu)
			}
			return os.ReadFile(filepath.Join(numbersFrom, strings.TrimPrefix(p, "/")))
		}, func(cpu string) ([]byte, error) {
			p, ok := osgen.SignalHeaders[cpu]
			if !ok {
				return nil, fmt.Errorf("no UAPI signal header for %s", cpu)
			}
			return os.ReadFile(filepath.Join(numbersFrom, strings.TrimPrefix(p, "/")))
		})
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(root, osgen.NumbersPath), osgen.RenderNumbers(nums), 0o644); err != nil {
			return err
		}
	}
	files, err := osgen.Generate(root)
	if err != nil {
		return err
	}
	owned, err := osgen.Owned(root)
	if err != nil {
		return err
	}
	for _, p := range owned {
		if _, ok := files[p]; !ok {
			if err := os.Remove(filepath.Join(root, filepath.FromSlash(p))); err != nil {
				return err
			}
			fmt.Println("removed", p)
		}
	}
	for _, p := range osgen.SortedPaths(files) {
		dst := filepath.Join(root, filepath.FromSlash(p))
		if old, err := os.ReadFile(dst); err == nil && string(old) == string(files[p]) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, files[p], 0o644); err != nil {
			return err
		}
		fmt.Println("wrote", p)
	}
	return nil
}

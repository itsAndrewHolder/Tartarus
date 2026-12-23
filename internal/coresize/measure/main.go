// Command measure compares every core's own size with docs/core-size.json, or
// records it (CP 9.13g). Start it with `make core-sizes` and
// `make core-sizes-record CORES="t_x ..." REASON="..."` (CORES=all: every core).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/itsAndrewHolder/Tartarus/internal/coresize"
)

// jobs is how many cores are measured side by side; each check takes its CPU
// and memory from the host-wide budget.
const jobs = 3

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "core-sizes: "+err.Error())
		os.Exit(1)
	}
}

func run() error {
	record := flag.String("record", "", "the cores to record, separated by spaces, or all")
	reason := flag.String("reason", "", "why a core that changed grew")
	image := flag.String("image", "tartarus:dev", "the image that measures")
	flag.Parse()
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	cores, err := coresize.Cores(root)
	if err != nil {
		return err
	}
	table, err := coresize.Load(root)
	if os.IsNotExist(err) && *record != "" {
		table, err = coresize.NewTable(), nil
	}
	if err != nil {
		return err
	}
	names := strings.Fields(*record)
	if *record == "" || *record == "all" {
		names = names[:0]
		for name := range cores {
			names = append(names, name)
		}
		slices.Sort(names)
	}

	work, err := os.MkdirTemp("", "core-sizes-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	if err := coresize.Stage(root, work); err != nil {
		return err
	}
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		slots = make(chan struct{}, jobs)
		got   = map[string]coresize.Measured{}
		bad   []string
	)
	for _, name := range names {
		if _, ok := cores[name]; !ok {
			return fmt.Errorf("%s is not a core", name)
		}
	}
	for _, name := range names {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			m, err := coresize.Measure(context.Background(), filepath.Join(root, "bin", "tartarus"), *image, filepath.Join(work, "core", name))
			mu.Lock()
			defer mu.Unlock()
			got[name] = m
			if err != nil {
				bad = append(bad, err.Error())
			}
		}()
	}
	wg.Wait()
	if len(bad) == 0 && *record != "" {
		if err := table.Record(names, *reason, cores, got); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(coresize.TableRel)), table.Format(), 0o644); err != nil {
			return err
		}
		fmt.Printf("core-sizes: recorded %d cores in %s\n", len(names), coresize.TableRel)
		return nil
	}
	bad = append(bad, table.CheckRows(cores)...)
	for _, name := range names {
		bad = append(bad, table.CheckSizes(name, cores[name], got[name], coresize.HasSDK())...)
	}
	if len(bad) > 0 {
		slices.Sort(bad)
		return fmt.Errorf("%d differences from %s:\n  %s", len(bad), coresize.TableRel, strings.Join(slices.Compact(bad), "\n  "))
	}
	rows := 0
	for _, name := range names {
		rows += len(got[name].Lanes)
	}
	fmt.Printf("core-sizes: %d cores, %d rows, as recorded in %s\n", len(names), rows, coresize.TableRel)
	return nil
}

package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"time"

	"split/internal/diverge"
	"split/internal/lab"
	"split/internal/profile"
	"split/internal/record"
)

// opened lists the paths a recorded run read or executed successfully.
func opened(dir, home string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "run.json"))
	if err != nil {
		return nil, err
	}
	var m record.Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	sets, err := load(dir, home, "/tmp")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, proc := range procsOf(sets[0]) {
		for _, it := range diverge.Steps(sets[0], proc) {
			if it.Outcome == "ok" && (it.Op == "open" || it.Op == "exec") {
				out = append(out, it.Path)
			}
		}
	}
	return out, nil
}

func procsOf(s profile.Set) []string {
	seen := map[string]bool{}
	for it := range s {
		seen[it.Proc] = true
	}
	var out []string
	for p := range seen {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}

func prove(args []string) error {
	f := flag.NewFlagSet("prove", flag.ContinueOnError)
	good := f.String("good", "", "image where the command passes")
	bad := f.String("bad", "", "image where the command fails")
	work := f.String("work", "/app", "working directory in the images")
	home := f.String("home", "/root", "home directory in the images")
	candidates := f.String("candidates", "", "file written by rank -json")
	badRun := f.String("bad-run", "", "a recording of the failing run")
	k := f.Int("repeat", 3, "trials per question")
	limit := f.Duration("timeout", time.Minute, "time allowed per trial")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *good == "" || *bad == "" || *candidates == "" || *badRun == "" || *k < 1 || f.NArg() == 0 {
		return errors.New("prove needs -good, -bad, -candidates, -bad-run and a command after --")
	}
	data, err := os.ReadFile(*candidates)
	if err != nil {
		return err
	}
	var ranked []diverge.Candidate
	if err := json.Unmarshal(data, &ranked); err != nil {
		return err
	}
	used, err := opened(*badRun, *home)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	d := lab.Docker{Good: *good, Work: *work, Command: f.Args(), Timeout: *limit}
	if err := lab.Baseline(ctx, d, *good, *bad, *k); err != nil {
		return err
	}
	suspects, err := lab.Suspects(ctx, *good, *bad, *work, *home, ranked, used)
	if err != nil {
		return err
	}
	fmt.Printf("baseline holds. testing %d changes one at a time\n", len(suspects))
	for _, c := range suspects {
		v, err := lab.Try(ctx, d, *bad, []lab.Change{c}, *k)
		if err != nil {
			fmt.Printf("  %-10s %s: %v\n", "ERROR", c, err)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			continue
		}
		fmt.Printf("  %-10s %s\n", v, c)
		if v == lab.Fixes {
			fmt.Printf("proven: %q makes the failing image pass %d of %d times\n", c, *k, *k)
			return nil
		}
	}
	return errors.New("no single change fixed the failure")
}

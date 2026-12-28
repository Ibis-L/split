package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"time"

	"split/internal/diverge"
	"split/internal/lab"
	"split/internal/report"
	"split/internal/search"
)

func solve(args []string) (err error) {
	f := flag.NewFlagSet("solve", flag.ContinueOnError)
	good := f.String("good", "", "image where the command passes")
	bad := f.String("bad", "", "image where the command fails")
	work := f.String("work", "/app", "working directory in the images")
	home := f.String("home", "/root", "home directory in the images")
	candidates := f.String("candidates", "", "file written by rank -json")
	goodRun := f.String("good-run", "", "a recording of the passing run")
	badRun := f.String("bad-run", "", "a recording of the failing run")
	k := f.Int("repeat", 3, "trials per question")
	confirm := f.Int("confirm", 10, "trials for the final answer")
	parallel := f.Int("parallel", 4, "questions asked at once")
	limit := f.Duration("timeout", time.Minute, "time allowed per trial")
	logFile := f.String("log", "", "write progress here for split serve")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *good == "" || *bad == "" || *candidates == "" || *goodRun == "" || *badRun == "" ||
		*k < 1 || *confirm < 1 || f.NArg() == 0 {
		return errors.New("solve needs -good, -bad, -candidates, -good-run, -bad-run and a command after --")
	}
	var events *report.Log // nil means no logging
	if *logFile != "" {
		// Not "err": that would hide the named result from the defer.
		file, openErr := os.OpenFile(*logFile, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if openErr != nil {
			return openErr
		}
		defer file.Close()
		events = report.NewLog(file)
		defer func() { // tell the browser why it stopped
			if err != nil {
				events.Add(report.Event{Type: "error", Message: err.Error()})
			}
		}()
		split, timelineErr := timeline(*goodRun, *badRun, *home)
		if timelineErr != nil {
			return timelineErr
		}
		events.Add(split)
	}
	data, err := os.ReadFile(*candidates)
	if err != nil {
		return err
	}
	var ranked []diverge.Candidate
	if err := json.Unmarshal(data, &ranked); err != nil {
		return err
	}
	// Files either run used may matter. A program missing from the bad
	// image never gets far enough to ask for its own libraries.
	used, err := opened(*badRun, *home)
	if err != nil {
		return err
	}
	more, err := opened(*goodRun, *home)
	if err != nil {
		return err
	}
	used = append(used, more...)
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
	fmt.Printf("baseline holds. searching %d possible changes\n", len(suspects))
	position := map[lab.Change]int{}
	var labels []string
	for i, c := range suspects {
		position[c] = i
		labels = append(labels, c.String()) // names only, never values
	}
	events.Add(report.Event{Type: "start", Suspects: labels})
	start := time.Now()
	s := &search.Searcher[lab.Change]{
		Items:    suspects,
		Parallel: *parallel,
		Test: func(ctx context.Context, c []lab.Change) (bool, error) {
			ok, err := lab.Passes(ctx, d, *bad, c, *k)
			if err == nil {
				fmt.Printf("  tried %3d changes: passes=%v\n", len(c), ok)
				set := make([]int, len(c))
				for i, change := range c {
					set[i] = position[change]
				}
				events.Add(report.Event{Type: "trial", Set: set, Passed: ok})
			}
			return ok, err
		},
	}
	found, err := s.Minimize(ctx)
	if err != nil {
		return err
	}
	var cause []lab.Change
	for _, i := range found {
		cause = append(cause, suspects[i])
	}
	passed, err := lab.Count(ctx, d, *bad, cause, *confirm)
	if err != nil {
		return err
	}
	// Every part must be needed: leaving any one out must not pass.
	needed := true
	for skip := range found {
		rest := slices.Delete(slices.Clone(found), skip, skip+1)
		if len(rest) == 0 {
			continue // the baseline already showed this
		}
		ok, err := s.Passes(ctx, rest)
		if err != nil {
			return err
		}
		needed = needed && !ok
	}
	verdict := "PROVEN"
	switch {
	case passed < *confirm:
		verdict = "FLAKY"
	case !needed:
		verdict = "FIXES, BUT NOT MINIMAL"
	}
	events.Add(report.Event{Type: "done", Verdict: verdict, OK: passed, Of: *confirm, Set: found})
	fmt.Printf("\n%s: passed %d of %d with %d change(s):\n", verdict, passed, *confirm, len(cause))
	for _, c := range cause {
		fmt.Println("  " + c.String())
	}
	fmt.Printf("%d sets tested in %s\n", s.Tests, time.Since(start).Round(time.Second))
	if verdict == "FLAKY" {
		return errors.New("the fix is not reliable")
	}
	return nil
}

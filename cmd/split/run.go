package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"

	"split/internal/lab"
)

// runAll records both images, ranks and solves: the whole pipeline.
func runAll(args []string) error {
	f := flag.NewFlagSet("run", flag.ContinueOnError)
	good := f.String("good", "", "image where the command passes")
	bad := f.String("bad", "", "image where the command fails")
	work := f.String("work", "/app", "working directory in the images")
	home := f.String("home", "/root", "home directory in the images")
	parallel := f.Int("parallel", 4, "questions asked at once")
	log := f.String("log", "", "write progress here for split serve")
	keep := f.String("keep", "", "keep the recordings in this new folder")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *good == "" || *bad == "" || f.NArg() == 0 {
		return errors.New("run needs -good, -bad and a command after --")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	dir := *keep
	if dir == "" {
		if dir, err = os.MkdirTemp("", "split-*"); err != nil {
			return err
		}
		defer os.RemoveAll(dir) // traces may hold private paths
	} else if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	runs := map[string]string{"good1": *good, "good2": *good, "bad1": *bad, "bad2": *bad}
	for _, name := range []string{"good1", "good2", "bad1", "bad2"} {
		fmt.Println("recording", name)
		if err := lab.Record(ctx, runs[name], *work, self, filepath.Join(dir, name), f.Args()); err != nil {
			stop()
			return err
		}
	}
	stop() // solve installs its own handler
	path := func(name string) string { return filepath.Join(dir, name) }
	candidates := path("candidates.json")
	err = rank([]string{"-home", *home, "-json", candidates,
		"-good", path("good1") + "," + path("good2"),
		"-bad", path("bad1") + "," + path("bad2")})
	if err != nil {
		return err
	}
	next := []string{"-good", *good, "-bad", *bad, "-work", *work, "-home", *home,
		"-candidates", candidates, "-good-run", path("good1"), "-bad-run", path("bad1"),
		"-parallel", strconv.Itoa(*parallel), "-log", *log, "--"}
	return solve(append(next, f.Args()...))
}

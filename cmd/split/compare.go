package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"split/internal/profile"
	"split/internal/record"
)

// load reads a comma-separated list of run directories.
func load(list, home, temp string) ([]profile.Set, error) {
	var sets []profile.Set
	for _, dir := range strings.Split(list, ",") {
		data, err := os.ReadFile(filepath.Join(dir, "run.json"))
		if err != nil {
			return nil, err
		}
		var m record.Manifest
		if err := json.Unmarshal(data, &m); err != nil {
			return nil, err
		}
		events, err := record.Load(dir)
		if err != nil {
			return nil, err
		}
		roots := profile.Roots{Work: m.Dir, Home: home, Temp: temp}
		sets = append(sets, profile.Build(profile.Resolve(events, m.Dir), roots))
	}
	return sets, nil
}

func compare(args []string) error {
	f := flag.NewFlagSet("compare", flag.ContinueOnError)
	good := f.String("good", "", "comma-separated runs that passed")
	bad := f.String("bad", "", "comma-separated runs that failed")
	home := f.String("home", os.Getenv("HOME"), "home directory to abstract")
	temp := f.String("temp", "/tmp", "temporary directory to abstract")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *good == "" || *bad == "" {
		return errors.New("compare needs -good and -bad")
	}
	g, err := load(*good, *home, *temp)
	if err != nil {
		return err
	}
	b, err := load(*bad, *home, *temp)
	if err != nil {
		return err
	}
	show := func(title string, items []profile.Item) {
		fmt.Printf("--- only %s (%d) ---\n", title, len(items))
		for _, i := range items {
			fmt.Printf("%-22s %-5s %-7s %q\n", i.Proc, i.Op, i.Outcome, i.Path)
		}
	}
	show("good", profile.Only(g, b))
	show("bad", profile.Only(b, g))
	return nil
}

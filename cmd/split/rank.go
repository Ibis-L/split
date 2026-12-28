package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"

	"split/internal/diverge"
	"split/internal/profile"
)

func rank(args []string) error {
	f := flag.NewFlagSet("rank", flag.ContinueOnError)
	good := f.String("good", "", "comma-separated runs that passed")
	bad := f.String("bad", "", "comma-separated runs that failed")
	home := f.String("home", os.Getenv("HOME"), "home directory to abstract")
	temp := f.String("temp", "/tmp", "temporary directory to abstract")
	out := f.String("json", "", "also write candidates to this file")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *good == "" || *bad == "" {
		return errors.New("rank needs -good and -bad")
	}
	g, err := load(*good, *home, *temp)
	if err != nil {
		return err
	}
	b, err := load(*bad, *home, *temp)
	if err != nil {
		return err
	}
	res := diverge.Rank(g, b)
	if len(res.Candidates) == 0 {
		fmt.Println("no stable differences in the traced calls")
	} else {
		fmt.Println("suspects, most likely first:")
	}
	for i, c := range res.Candidates {
		fmt.Printf("%2d. [tier %d] %-4s %q good=%s bad=%s (%s)\n",
			i+1, c.Tier, c.Op, c.Path, orDash(c.Good), orDash(c.Bad), c.Proc)
	}
	if len(res.Candidates) > 0 {
		showSplit(res, res.Candidates[0].Proc)
	}
	if *out == "" {
		return nil
	}
	data, err := json.MarshalIndent(res.Candidates, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(*out, data, 0o600)
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// showSplit prints the rows around the first stable difference.
func showSplit(res diverge.Result, proc string) {
	rows := diverge.Sequences(diverge.Steps(res.Good, proc), diverge.Steps(res.Bad, proc))
	at := diverge.FirstSplit(rows, res.Stable)
	if at < 0 {
		return
	}
	side := func(it *profile.Item) string {
		if it == nil {
			return ""
		}
		s := it.Outcome + " " + it.Path
		if len(s) > 34 {
			s = "..." + s[len(s)-31:]
		}
		return s
	}
	fmt.Printf("\nwhere %s splits (good | bad):\n", proc)
	for i := max(at-2, 0); i < min(at+4, len(rows)); i++ {
		mark := " "
		if i == at {
			mark = ">"
		}
		fmt.Printf("%s %-34s | %s\n", mark, side(rows[i].Good), side(rows[i].Bad))
	}
}

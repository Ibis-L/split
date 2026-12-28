// Command split records, compares, and proves root causes of environment failures.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"split/internal/record"
)

// version is set by the release build.
var version = "dev"

const usage = `usage:
  split record <run-dir> -- <command> [args...]
  split record-ebpf <run-dir> -- <command> [args...]
  split failures <run-dir>
  split compare -good a,b -bad c,d
  split rank -good a,b -bad c,d [-json out.json]
  split prove -good img -bad img -candidates c.json -bad-run dir -- cmd
  split solve -good img -bad img -candidates c.json -good-run dir -bad-run dir [-log f] -- cmd
  split serve -log f [-port n]
  split run -good img -bad img [-log f] -- cmd
  split version`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "split:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	switch {
	case len(args) >= 4 && (args[0] == "record" || args[0] == "record-ebpf") && args[2] == "--":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		recorder := record.Run
		if args[0] == "record-ebpf" {
			recorder = record.RunEBPF
		}
		m, err := recorder(ctx, args[1], args[3:])
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "split: exit code %d, %d events\n", m.ExitCode, m.Events)
		return nil
	case len(args) == 2 && args[0] == "failures":
		events, err := record.Load(args[1])
		if err != nil {
			return err
		}
		for _, e := range events {
			if e.Failed() {
				fmt.Printf("%d\t%s\t%s\t%q\n", e.PID, e.Syscall, e.Errno, e.Target)
			}
		}
		return nil
	case len(args) >= 1 && args[0] == "compare":
		return compare(args[1:])
	case len(args) >= 1 && args[0] == "rank":
		return rank(args[1:])
	case len(args) >= 1 && args[0] == "prove":
		return prove(args[1:])
	case len(args) >= 1 && args[0] == "solve":
		return solve(args[1:])
	case len(args) >= 1 && args[0] == "serve":
		return serve(args[1:])
	case len(args) >= 1 && args[0] == "run":
		return runAll(args[1:])
	case len(args) == 1 && args[0] == "version":
		fmt.Println("split", version)
		return nil
	default:
		return fmt.Errorf("bad arguments\n%s", usage)
	}
}

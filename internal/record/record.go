// Package record runs a command under strace or eBPF and saves what happened.
package record

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"split/internal/ebpftrace"
	"split/internal/event"
	"split/internal/strace"
)

// Manifest describes one recorded run.
type Manifest struct {
	Command  []string `json:"command"`
	Dir      string   `json:"dir"`
	ExitCode int      `json:"exit_code"`
	Events   int      `json:"events"`
}

// Run records command into the new directory out.
func Run(ctx context.Context, out string, command []string) (Manifest, error) {
	var m Manifest
	if len(command) == 0 {
		return m, errors.New("no command given")
	}
	if _, err := exec.LookPath("strace"); err != nil {
		return m, errors.New("strace is not installed")
	}
	// Traces can hold secrets, and an old run must not be overwritten.
	if err := os.Mkdir(out, 0o700); err != nil {
		return m, err
	}
	raw := filepath.Join(out, "strace.txt")
	args := []string{"-f", "-ttt", "-y", "-s", "4096",
		"-e", "trace=%file,%process,connect,fchdir", "-o", raw, "--"}
	cmd := exec.CommandContext(ctx, "strace", append(args, command...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	var exit *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &exit) {
		return m, fmt.Errorf("start strace: %w", err)
	}
	dir, err := os.Getwd()
	if err != nil {
		return m, err
	}
	m = Manifest{Command: command, Dir: dir, ExitCode: cmd.ProcessState.ExitCode()}
	in, err := os.Open(raw)
	if err != nil {
		return m, fmt.Errorf("strace wrote no trace: %w", err)
	}
	defer in.Close()
	var events []event.Event
	err = strace.Parse(in, func(e event.Event) error {
		events = append(events, e)
		return nil
	})
	if err != nil {
		return m, err
	}
	return save(out, m, events)
}

// RunEBPF records command with the kernel tracer instead of strace.
func RunEBPF(ctx context.Context, out string, command []string) (Manifest, error) {
	var m Manifest
	if len(command) == 0 {
		return m, errors.New("no command given")
	}
	if err := os.Mkdir(out, 0o700); err != nil {
		return m, err
	}
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	events, err := ebpftrace.Run(cmd)
	if err != nil {
		return m, err
	}
	dir, err := os.Getwd()
	if err != nil {
		return m, err
	}
	m = Manifest{Command: command, Dir: dir, ExitCode: cmd.ProcessState.ExitCode()}
	return save(out, m, events)
}

// save writes the two files that every later stage reads.
func save(out string, m Manifest, events []event.Event) (Manifest, error) {
	m.Events = len(events)
	if m.Events == 0 {
		return m, errors.New("no events recorded: is tracing blocked here?")
	}
	f, err := os.OpenFile(filepath.Join(out, "events.jsonl"), os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return m, err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	for _, e := range events {
		if err := enc.Encode(e); err != nil {
			return m, err
		}
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return m, err
	}
	return m, os.WriteFile(filepath.Join(out, "run.json"), data, 0o600)
}

// Load reads the events of a recorded run.
func Load(dir string) ([]event.Event, error) {
	f, err := os.Open(filepath.Join(dir, "events.jsonl"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var events []event.Event
	dec := json.NewDecoder(f)
	for dec.More() {
		var e event.Event
		if err := dec.Decode(&e); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, nil
}

package lab

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Docker runs trials as throwaway containers.
type Docker struct {
	Good    string // image that files are copied from
	Work    string // working directory inside the containers
	Command []string
	Timeout time.Duration
}

// docker runs one docker command and returns what it printed.
func docker(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	var out, errOut bytes.Buffer
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, &out, &errOut
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("docker %s: %w: %s", args[0], err, strings.TrimSpace(errOut.String()))
	}
	return out.Bytes(), nil
}

// create makes a stopped container and returns its ID and a cleanup.
func create(ctx context.Context, args ...string) (string, func(), error) {
	out, err := docker(ctx, nil, append([]string{"create"}, args...)...)
	if err != nil {
		return "", nil, err
	}
	id := strings.TrimSpace(string(out))
	return id, func() {
		// A fresh context, so that Ctrl+C still cleans up.
		docker(context.Background(), nil, "rm", "-f", "-v", id)
	}, nil
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// createArgs builds the "docker create" arguments for one trial.
func (d Docker) createArgs(image string, changes []Change) ([]string, error) {
	args := []string{"--network", "none", "-w", d.Work}
	var deletes, unsets []string
	for _, c := range changes {
		switch c.Kind {
		case "setenv":
			args = append(args, "-e", c.Name+"="+c.Value)
		case "unsetenv":
			if !envName.MatchString(c.Name) {
				return nil, fmt.Errorf("unsafe variable name %q", c.Name)
			}
			unsets = append(unsets, c.Name)
		case "delete":
			if c.Path == "/" || c.Path == "" {
				return nil, errors.New("refusing to delete /")
			}
			deletes = append(deletes, c.Path)
		}
	}
	if len(deletes)+len(unsets) == 0 {
		return append(append(args, "--entrypoint", d.Command[0], image), d.Command[1:]...), nil
	}
	// Paths travel as arguments, never inside the script text.
	script := `n=$1; shift; while [ "$n" -gt 0 ]; do rm -rf -- "$1"; shift; n=$((n-1)); done; `
	if len(unsets) > 0 {
		script += "unset " + strings.Join(unsets, " ") + "; "
	}
	script += `exec "$@"`
	args = append(args, "--entrypoint", "/bin/sh", image, "-c", script, "split", strconv.Itoa(len(deletes)))
	return append(append(args, deletes...), d.Command...), nil
}

// Trial implements Runner.
func (d Docker) Trial(ctx context.Context, image string, changes []Change) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, d.Timeout)
	defer cancel()
	args, err := d.createArgs(image, changes)
	if err != nil {
		return 0, err
	}
	id, remove, err := create(ctx, args...)
	if err != nil {
		return 0, err
	}
	defer remove()
	var source string
	for _, c := range changes {
		if c.Kind != "copy" {
			continue
		}
		if source == "" {
			src, removeSource, err := create(ctx, d.Good, "true")
			if err != nil {
				return 0, err
			}
			defer removeSource()
			source = src
		}
		if err := copyPath(ctx, source, id, c.Path, 0); err != nil {
			return 0, err
		}
	}
	// "start -a" fails when the command fails, so ask for the state.
	docker(ctx, nil, "start", "-a", id)
	if ctx.Err() != nil {
		return 0, fmt.Errorf("trial stopped: %w", ctx.Err())
	}
	out, err := docker(ctx, nil, "inspect", "-f", "{{.State.Status}} {{.State.ExitCode}} {{.State.Error}}", id)
	if err != nil {
		return 0, err
	}
	f := strings.SplitN(strings.TrimSpace(string(out)), " ", 3)
	if len(f) < 2 || f[0] != "exited" || len(f) == 3 && f[2] != "" {
		return 0, fmt.Errorf("container did not run: %s", out)
	}
	return strconv.Atoi(f[1])
}

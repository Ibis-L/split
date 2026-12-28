package lab

import (
	"context"
	"fmt"
)

// Record traces command inside a fresh container and copies the run
// folder to out. self is a statically linked split binary. The image
// must contain strace.
func Record(ctx context.Context, image, work, self, out string, command []string) error {
	args := []string{"--network", "none", "--cap-add", "SYS_PTRACE", "-w", work,
		"--entrypoint", "/usr/local/bin/split", image, "record", "/tmp/run", "--"}
	id, remove, err := create(ctx, append(args, command...)...)
	if err != nil {
		return err
	}
	defer remove()
	if _, err := docker(ctx, nil, "cp", self, id+":/usr/local/bin/split"); err != nil {
		return err
	}
	// split record exits 0 even when the traced command fails, so an
	// error here means the recording itself did not work.
	if _, err := docker(ctx, nil, "start", "-a", id); err != nil {
		return fmt.Errorf("recording in %s (does it have strace?): %w", image, err)
	}
	_, err = docker(ctx, nil, "cp", id+":/tmp/run", out)
	return err
}

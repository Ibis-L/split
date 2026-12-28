// Package lab tests suspects by changing a fresh container and rerunning.
package lab

import (
	"context"
	"strings"
)

// Change is one edit that moves the bad environment toward the good one.
type Change struct {
	Kind  string `json:"kind"` // "copy", "delete", "setenv" or "unsetenv"
	Path  string `json:"path,omitempty"`
	Name  string `json:"name,omitempty"`
	Value string `json:"-"` // may be a secret: never written out
}

func (c Change) String() string {
	return strings.TrimSpace(c.Kind + " " + c.Path + c.Name)
}

// Runner runs the command once in a fresh copy of image with changes
// applied, and returns the exit code. An error means the trial itself
// could not be carried out.
type Runner interface {
	Trial(ctx context.Context, image string, changes []Change) (int, error)
}

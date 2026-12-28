package lab

import (
	"context"
	"fmt"
)

// Verdict describes what repeated trials showed.
type Verdict string

const (
	Fixes    Verdict = "FIXES"
	NoEffect Verdict = "no effect"
	Flaky    Verdict = "FLAKY"
)

// Try runs k trials and classifies them.
func Try(ctx context.Context, r Runner, image string, changes []Change, k int) (Verdict, error) {
	passed := 0
	for i := range k {
		code, err := r.Trial(ctx, image, changes)
		if err != nil {
			return "", fmt.Errorf("trial %d: %w", i+1, err)
		}
		if code == 0 {
			passed++
		}
	}
	switch passed {
	case k:
		return Fixes, nil
	case 0:
		return NoEffect, nil
	}
	return Flaky, nil
}

// Baseline refuses to continue unless good passes and bad fails every
// time. Without that, no later result means anything.
func Baseline(ctx context.Context, r Runner, good, bad string, k int) error {
	for _, side := range []struct {
		name, image string
		want        Verdict
	}{{"good", good, Fixes}, {"bad", bad, NoEffect}} {
		got, err := Try(ctx, r, side.image, nil, k)
		if err != nil {
			return err
		}
		if got != side.want {
			return fmt.Errorf("baseline: the %s image does not behave consistently as %s", side.name, side.name)
		}
	}
	return nil
}

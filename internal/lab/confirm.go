package lab

import "context"

// Passes reports whether all k trials succeed. It stops at the first
// failure, which saves most of the work during a search.
func Passes(ctx context.Context, r Runner, image string, changes []Change, k int) (bool, error) {
	for range k {
		code, err := r.Trial(ctx, image, changes)
		if err != nil {
			return false, err
		}
		if code != 0 {
			return false, nil
		}
	}
	return true, nil
}

// Count runs every one of n trials and returns how many passed.
func Count(ctx context.Context, r Runner, image string, changes []Change, n int) (int, error) {
	passed := 0
	for range n {
		code, err := r.Trial(ctx, image, changes)
		if err != nil {
			return passed, err
		}
		if code == 0 {
			passed++
		}
	}
	return passed, nil
}

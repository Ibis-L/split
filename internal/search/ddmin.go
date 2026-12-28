// Package search finds a smallest set of changes that passes a test.
package search

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
)

// ErrNotReproduced means even all changes together do not pass.
var ErrNotReproduced = errors.New("all changes together still do not fix the failure")

// Searcher runs a test on subsets of items, caching every answer.
type Searcher[T any] struct {
	Items    []T
	Test     func(context.Context, []T) (bool, error)
	Parallel int
	mu       sync.Mutex
	cache    map[string]bool
	Tests    int // subsets actually tested
}

// Passes reports whether the items at these positions pass together.
func (s *Searcher[T]) Passes(ctx context.Context, set []int) (bool, error) {
	key := fmt.Sprint(set)
	s.mu.Lock()
	ok, hit := s.cache[key]
	s.mu.Unlock()
	if hit {
		return ok, nil
	}
	subset := make([]T, len(set))
	for i, n := range set {
		subset[i] = s.Items[n]
	}
	ok, err := s.Test(ctx, subset)
	if err != nil {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cache == nil {
		s.cache = map[string]bool{}
	}
	s.cache[key] = ok
	s.Tests++
	return ok, nil
}

// first tests several sets at once and returns the position of the
// first one, in list order, that passes, or -1.
func (s *Searcher[T]) first(ctx context.Context, sets [][]int) (int, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ok := make([]bool, len(sets))
	errs := make([]error, len(sets))
	slots := make(chan struct{}, max(s.Parallel, 1))
	var wg sync.WaitGroup
	for i, set := range sets {
		slots <- struct{}{} // wait for a free slot
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			ok[i], errs[i] = s.Passes(ctx, set)
			if errs[i] != nil {
				cancel()
			}
		}()
	}
	wg.Wait()
	// Report the real error, not the cancellations it caused.
	var failed error
	for _, err := range errs {
		if err != nil && (failed == nil || errors.Is(failed, context.Canceled)) {
			failed = err
		}
	}
	if failed != nil {
		return -1, failed
	}
	return slices.Index(ok, true), nil
}

// chunks cuts set into n nearly equal pieces.
func chunks(set []int, n int) [][]int {
	var out [][]int
	for i := range n {
		out = append(out, set[i*len(set)/n:(i+1)*len(set)/n])
	}
	return out
}

func complements(parts [][]int) [][]int {
	out := make([][]int, len(parts))
	for skip := range parts {
		for i, p := range parts {
			if i != skip {
				out[skip] = append(out[skip], p...)
			}
		}
	}
	return out
}

// ddmin shrinks a passing set until no single item can be removed.
func (s *Searcher[T]) ddmin(ctx context.Context, set []int) ([]int, error) {
	n := 2
	for len(set) >= 2 {
		parts := chunks(set, n)
		i, err := s.first(ctx, parts)
		if err != nil {
			return nil, err
		}
		if i >= 0 {
			set, n = parts[i], 2
			continue
		}
		if n > 2 { // with two parts, complements are the parts
			rest := complements(parts)
			i, err = s.first(ctx, rest)
			if err != nil {
				return nil, err
			}
			if i >= 0 {
				set, n = rest[i], max(n-1, 2)
				continue
			}
		}
		if n >= len(set) {
			break
		}
		n = min(2*n, len(set))
	}
	return set, nil
}

// Minimize returns the positions of a smallest passing set it can find.
// Items should be listed most likely first.
func (s *Searcher[T]) Minimize(ctx context.Context) ([]int, error) {
	all := make([]int, len(s.Items))
	var singles [][]int
	for i := range all {
		all[i] = i
		singles = append(singles, []int{i})
	}
	if len(all) == 0 {
		return nil, ErrNotReproduced
	}
	// The cheap win: one of the top suspects is enough by itself.
	top := min(max(s.Parallel, 1), len(singles))
	i, err := s.first(ctx, singles[:top])
	if err != nil {
		return nil, err
	}
	if i >= 0 {
		return singles[i], nil
	}
	ok, err := s.Passes(ctx, all)
	if err != nil {
		return nil, err
	}
	if !ok {
		// Some change may spoil the others, so try each alone.
		if i, err = s.first(ctx, singles); err != nil {
			return nil, err
		}
		if i >= 0 {
			return singles[i], nil
		}
		return nil, ErrNotReproduced
	}
	return s.ddmin(ctx, all)
}

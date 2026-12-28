package search

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// needs builds a test that passes only if every cause is present.
func needs(causes ...int) func(context.Context, []int) (bool, error) {
	return func(_ context.Context, set []int) (bool, error) {
		for _, c := range causes {
			if !slices.Contains(set, c) {
				return false, nil
			}
		}
		return true, nil
	}
}

func items(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

func TestFindsEveryCombination(t *testing.T) {
	for _, causes := range [][]int{{0}, {63}, {5, 40}, {1, 2, 3}, {0, 21, 42, 63}} {
		for _, par := range []int{1, 8} {
			s := &Searcher[int]{Items: items(64), Test: needs(causes...), Parallel: par}
			got, err := s.Minimize(context.Background())
			if err != nil || !slices.Equal(got, causes) {
				t.Fatalf("causes %v: got %v, %v", causes, got, err)
			}
			t.Logf("causes %v parallel %d: %d tests", causes, par, s.Tests)
		}
	}
}

func TestSpoilerAndNoFix(t *testing.T) {
	// Item 9 fixes it, but item 3 breaks everything it touches.
	spoiled := func(_ context.Context, set []int) (bool, error) {
		return slices.Contains(set, 9) && !slices.Contains(set, 3), nil
	}
	s := &Searcher[int]{Items: items(16), Test: spoiled, Parallel: 2}
	if got, err := s.Minimize(context.Background()); err != nil || !slices.Equal(got, []int{9}) {
		t.Fatalf("got %v, %v", got, err)
	}
	s = &Searcher[int]{Items: items(4), Test: needs(99)}
	if _, err := s.Minimize(context.Background()); !errors.Is(err, ErrNotReproduced) {
		t.Fatal(err)
	}
}

func TestErrorStopsSearch(t *testing.T) {
	boom := errors.New("docker is gone")
	s := &Searcher[int]{
		Items:    items(8),
		Parallel: 4,
		Test:     func(context.Context, []int) (bool, error) { return false, boom },
	}
	if _, err := s.Minimize(context.Background()); !errors.Is(err, boom) {
		t.Fatal(err)
	}
}

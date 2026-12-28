package diverge

import (
	"cmp"
	"slices"

	"split/internal/profile"
)

// Row is one line of a side-by-side view. A nil side is a gap.
type Row struct{ Good, Bad *profile.Item }

// Steps returns one process's items in the order they happened.
func Steps(s profile.Set, proc string) []profile.Item {
	var out []profile.Item
	for it := range s {
		if it.Proc == proc {
			out = append(out, it)
		}
	}
	slices.SortFunc(out, func(a, b profile.Item) int { return cmp.Compare(s[a], s[b]) })
	return out
}

// weight says how good it is to put two steps on one row.
func weight(a, b profile.Item) int {
	switch {
	case a.Op != b.Op || a.Path != b.Path:
		return 0 // never pair them
	case a.Outcome == b.Outcome:
		return 2
	default:
		return 1 // same question, different answer
	}
}

// Sequences lines up two step lists with the highest total weight.
func Sequences(a, b []profile.Item) []Row {
	// best[i][j] is the best total for a[i:] and b[j:].
	best := make([][]int, len(a)+1)
	for i := range best {
		best[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			best[i][j] = max(best[i+1][j], best[i][j+1])
			if w := weight(a[i], b[j]); w > 0 {
				best[i][j] = max(best[i][j], w+best[i+1][j+1])
			}
		}
	}
	var rows []Row
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && weight(a[i], b[j]) > 0 && best[i][j] == weight(a[i], b[j])+best[i+1][j+1]:
			rows = append(rows, Row{&a[i], &b[j]})
			i, j = i+1, j+1
		case j == len(b) || i < len(a) && best[i][j] == best[i+1][j]:
			rows = append(rows, Row{Good: &a[i]})
			i++
		default:
			rows = append(rows, Row{Bad: &b[j]})
			j++
		}
	}
	return rows
}

// FirstSplit is the index of the first row that differs and is listed
// in stable, or -1. The filter keeps random noise from counting.
func FirstSplit(rows []Row, stable map[profile.Item]bool) int {
	for i, r := range rows {
		if r.Good != nil && stable[*r.Good] || r.Bad != nil && stable[*r.Bad] {
			return i
		}
	}
	return -1
}

// Package diverge finds where two runs stop behaving alike.
package diverge

import (
	"cmp"
	"slices"
	"strings"

	"split/internal/profile"
)

// fact is an item without its process, so processes can be compared.
type fact struct{ Op, Path, Outcome string }

// behaviour groups a run's facts by process name.
func behaviour(s profile.Set) map[string]map[fact]bool {
	out := map[string]map[fact]bool{}
	for it := range s {
		if out[it.Proc] == nil {
			out[it.Proc] = map[fact]bool{}
		}
		out[it.Proc][fact{it.Op, it.Path, it.Outcome}] = true
	}
	return out
}

// jaccard is the size of the intersection over the size of the union.
func jaccard(a, b map[fact]bool) float64 {
	both := 0
	for f := range a {
		if b[f] {
			both++
		}
	}
	if union := len(a) + len(b) - both; union > 0 {
		return float64(both) / float64(union)
	}
	return 0
}

// split "a#1/cat#2" into parent "a#1" and program "cat".
func splitName(name string) (parent, program string) {
	last := name
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		parent, last = name[:i], name[i+1:]
	}
	if i := strings.LastIndexByte(last, '#'); i >= 0 {
		last = last[:i]
	}
	return parent, last
}

// Align renames the processes of other so that processes which behave
// alike share a name with ref. Parents are matched before children.
func Align(ref, other profile.Set) profile.Set {
	r, o := behaviour(ref), behaviour(other)
	byDepth := func(a, b string) int {
		return cmp.Or(cmp.Compare(strings.Count(a, "/"), strings.Count(b, "/")), cmp.Compare(a, b))
	}
	var refNames, otherNames []string
	for n := range r {
		refNames = append(refNames, n)
	}
	for n := range o {
		otherNames = append(otherNames, n)
	}
	slices.SortFunc(refNames, byDepth)
	slices.SortFunc(otherNames, byDepth)
	rename := map[string]string{"": ""}
	taken := map[string]bool{}
	for depth, start := 0, 0; start < len(otherNames); depth++ {
		end := start
		for end < len(otherNames) && strings.Count(otherNames[end], "/") == depth {
			end++
		}
		type pair struct {
			from, to string
			score    float64
		}
		var pairs []pair
		for _, from := range otherNames[start:end] {
			parent, program := splitName(from)
			if mapped, ok := rename[parent]; ok {
				parent = mapped
			}
			for _, to := range refNames {
				p, prog := splitName(to)
				if strings.Count(to, "/") == depth && p == parent && prog == program {
					pairs = append(pairs, pair{from, to, jaccard(o[from], r[to])})
				}
			}
		}
		// Best pairs first. Equal scores keep name order.
		slices.SortStableFunc(pairs, func(a, b pair) int { return cmp.Compare(b.score, a.score) })
		for _, p := range pairs {
			if _, done := rename[p.from]; !done && !taken[p.to] {
				rename[p.from], taken[p.to] = p.to, true
			}
		}
		for _, from := range otherNames[start:end] {
			if _, done := rename[from]; !done {
				parent, _ := splitName(from)
				last := from[strings.LastIndexByte(from, '/')+1:]
				if mapped, ok := rename[parent]; ok {
					parent = mapped
				}
				rename[from] = strings.TrimPrefix(parent+"/"+last+"?", "/")
			}
		}
		start = end
	}
	out := profile.Set{}
	for it, seq := range other {
		it.Proc = rename[it.Proc]
		out[it] = seq
	}
	return out
}

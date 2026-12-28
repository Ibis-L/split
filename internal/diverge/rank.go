package diverge

import (
	"cmp"
	"slices"
	"strings"

	"split/internal/profile"
)

// Candidate is a suspected cause for the experiment engine to test.
type Candidate struct {
	Proc string `json:"proc"`
	Op   string `json:"op"`
	Path string `json:"path"`
	Good string `json:"good,omitempty"` // outcome in good runs
	Bad  string `json:"bad,omitempty"`  // outcome in bad runs
	Tier int    `json:"tier"`           // lower is more suspicious
	When int    `json:"when"`           // position in the run it was seen in
}

// Result is everything found by comparing the two sides.
type Result struct {
	Candidates []Candidate
	Good, Bad  profile.Set // the reference run of each side, aligned
	Stable     map[profile.Item]bool
}

// tier encodes what we believe about causes and consequences.
func tier(c Candidate) int {
	t := 4 // appears only in the bad run: usually a consequence
	switch {
	case c.Good == "ok" && c.Bad != "" && c.Bad != "ok":
		t = 1 // worked before, fails now
	case c.Good == "ok" && c.Bad == "":
		t = 2 // the bad run never did this
	case c.Good != "" && c.Bad == "ok":
		t = 3 // failed before, works now
	case c.Good != "":
		t = 4
	}
	if strings.HasPrefix(c.Path, "$TMP/") || strings.HasPrefix(c.Path, "/proc/") {
		t += 4 // rarely something a user can copy across
	}
	return t
}

// Rank aligns every run to the first good one, keeps the differences
// that are stable across repeats and orders them by suspicion.
func Rank(good, bad []profile.Set) Result {
	ref := good[0]
	var g, b []profile.Set
	for _, s := range good {
		g = append(g, Align(ref, s))
	}
	for _, s := range bad {
		b = append(b, Align(ref, s))
	}
	res := Result{Good: g[0], Bad: b[0], Stable: map[profile.Item]bool{}}
	type key struct{ proc, op, path string }
	found := map[key]*Candidate{}
	var order []key
	add := func(items []profile.Item, seen profile.Set, isGood bool) {
		for _, it := range items {
			res.Stable[it] = true
			k := key{it.Proc, it.Op, it.Path}
			c := found[k]
			if c == nil {
				c = &Candidate{Proc: it.Proc, Op: it.Op, Path: it.Path, When: seen[it]}
				found[k] = c
				order = append(order, k)
			}
			if isGood {
				c.Good = it.Outcome
			} else {
				c.Bad = it.Outcome
			}
		}
	}
	add(profile.Only(g, b), g[0], true)
	add(profile.Only(b, g), b[0], false)
	// A process that ran on one side only is one difference, not dozens.
	inGood, inBad := behaviour(res.Good), behaviour(res.Bad)
	for _, k := range order {
		c := found[k]
		lone := inGood[c.Proc] == nil || inBad[c.Proc] == nil
		if lone && c.Op != "exec" {
			continue
		}
		c.Tier = tier(*c)
		res.Candidates = append(res.Candidates, *c)
	}
	slices.SortStableFunc(res.Candidates, func(a, b Candidate) int {
		return cmp.Or(cmp.Compare(a.Tier, b.Tier), cmp.Compare(a.When, b.When))
	})
	return res
}

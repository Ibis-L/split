package main

import (
	"split/internal/diverge"
	"split/internal/profile"
	"split/internal/report"
)

// timeline builds the side-by-side rows of the process that holds the
// top suspect, or of the first process when there is no suspect.
func timeline(goodRun, badRun, home string) (report.Event, error) {
	g, err := load(goodRun, home, "/tmp")
	if err != nil {
		return report.Event{}, err
	}
	b, err := load(badRun, home, "/tmp")
	if err != nil {
		return report.Event{}, err
	}
	res := diverge.Rank(g, b)
	proc := ""
	if len(res.Candidates) > 0 {
		proc = res.Candidates[0].Proc
	} else if names := procsOf(res.Good); len(names) > 0 {
		proc = names[0]
	}
	rows := diverge.Sequences(diverge.Steps(res.Good, proc), diverge.Steps(res.Bad, proc))
	at := diverge.FirstSplit(rows, res.Stable)
	text := func(it *profile.Item) string {
		if it == nil {
			return ""
		}
		return it.Op + " " + it.Path + " → " + it.Outcome
	}
	e := report.Event{Type: "timeline", Proc: proc}
	for i, r := range rows {
		e.Rows = append(e.Rows, report.Row{Good: text(r.Good), Bad: text(r.Bad), Split: i == at})
	}
	return e, nil
}

package diverge

import (
	"testing"

	"split/internal/profile"
)

func item(proc, path, outcome string) profile.Item {
	return profile.Item{Proc: proc, Op: "open", Path: path, Outcome: outcome}
}

func TestAlignSwappedSiblings(t *testing.T) {
	ref := profile.Set{item("m#1", "/m", "ok"): 0, item("m#1/cat#1", "/a", "ok"): 1, item("m#1/cat#2", "/b", "ok"): 2}
	other := profile.Set{item("m#1", "/m", "ok"): 0, item("m#1/cat#1", "/b", "ok"): 1, item("m#1/cat#2", "/a", "ok"): 2}
	got := Align(ref, other)
	for it := range ref {
		if _, ok := got[it]; !ok {
			t.Errorf("missing %+v in %v", it, got)
		}
	}
}

func TestSequences(t *testing.T) {
	a := []profile.Item{item("p", "/1", "ok"), item("p", "/2", "ok"), item("p", "/3", "ok")}
	b := []profile.Item{item("p", "/1", "ok"), item("p", "/2", "ENOENT"), item("p", "/err", "ok")}
	rows := Sequences(a, b)
	if len(rows) != 4 || rows[1].Good == nil || rows[1].Bad == nil {
		t.Fatalf("got %d rows", len(rows))
	}
	stable := map[profile.Item]bool{b[1]: true}
	if i := FirstSplit(rows, stable); i != 1 {
		t.Fatalf("first split %d", i)
	}
}

func TestRankPutsCauseFirst(t *testing.T) {
	good := profile.Set{item("p", "/cfg", "ok"): 5, item("p", "/data", "ok"): 9}
	bad := profile.Set{item("p", "/cfg", "ENOENT"): 5, item("p", "/messages", "ok"): 6}
	got := Rank([]profile.Set{good}, []profile.Set{bad}).Candidates
	if len(got) != 3 || got[0].Path != "/cfg" || got[1].Path != "/data" || got[2].Path != "/messages" {
		t.Fatalf("got %+v", got)
	}
}

func TestLoneProcessIsOneSuspect(t *testing.T) {
	good := profile.Set{item("p", "/a", "ok"): 0}
	run := profile.Item{Proc: "p/x#1", Op: "exec", Path: "/bin/x", Outcome: "ok"}
	bad := profile.Set{item("p", "/a", "ok"): 0, run: 1, item("p/x#1", "/lib", "ok"): 2}
	got := Rank([]profile.Set{good}, []profile.Set{bad}).Candidates
	if len(got) != 1 || got[0].Op != "exec" {
		t.Fatalf("got %+v", got)
	}
}

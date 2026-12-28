package profile

import (
	"testing"

	"split/internal/event"
)

func TestResolveChildBeforeVforkReturns(t *testing.T) {
	events := []event.Event{
		{PID: 1, Start: 1, Time: 1, Syscall: "execve", Target: "./app.sh"},
		{PID: 1, Start: 2, Time: 2, Syscall: "chdir", Target: "sub"},
		// The child speaks before the parent's vfork line appears.
		{PID: 2, Start: 4, Time: 4, Syscall: "execve", Target: "/bin/cat"},
		{PID: 1, Start: 3, Time: 5, Syscall: "vfork", Result: 2},
		{PID: 2, Start: 6, Time: 6, Syscall: "access", Target: "c.ini"},
	}
	got := Resolve(events, "/w")
	last := got[len(got)-1]
	if last.Proc != "app.sh#1/cat#1" || last.Path != "/w/sub/c.ini" {
		t.Fatalf("got %q %q", last.Proc, last.Path)
	}
}

func TestNormalize(t *testing.T) {
	r := Roots{Work: "/home/a/proj", Home: "/home/a", Temp: "/tmp"}
	for in, want := range map[string]string{
		"/home/a/proj/x": "$WORK/x",
		"/home/a/.rc":    "$HOME/.rc",
		"/home/ab/x":     "/home/ab/x",
		"/proc/812/maps": "/proc/$PID/maps",
	} {
		if got := r.normalize(in); got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
}

func TestOnlyDropsNoise(t *testing.T) {
	cause := Item{"a", "open", "$WORK/c", "ENOENT"}
	bad := []Set{{cause: 1, {"a", "open", "/tmp/x1", "ok"}: 2}, {cause: 1, {"a", "open", "/tmp/x2", "ok"}: 2}}
	if got := Only(bad, []Set{{}}); len(got) != 1 || got[0] != cause {
		t.Fatalf("got %v", got)
	}
}

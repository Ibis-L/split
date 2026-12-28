package lab

import (
	"archive/tar"
	"bytes"
	"context"
	"slices"
	"testing"
)

// fake passes on the good image, or on the bad one once fixed.
type fake struct {
	calls int
	every int // if set, only every n-th fixed trial passes
}

func (f *fake) Trial(_ context.Context, image string, changes []Change) (int, error) {
	if image == "good" {
		return 0, nil
	}
	for _, c := range changes {
		if c.Path == "/cause" {
			f.calls++
			if f.every == 0 || f.calls%f.every == 0 {
				return 0, nil
			}
		}
	}
	return 1, nil
}

func TestVerdicts(t *testing.T) {
	ctx := context.Background()
	cause := []Change{{Kind: "copy", Path: "/cause"}}
	if err := Baseline(ctx, &fake{}, "good", "bad", 3); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		changes []Change
		every   int
		want    Verdict
	}{{cause, 0, Fixes}, {nil, 0, NoEffect}, {cause, 2, Flaky}} {
		if got, _ := Try(ctx, &fake{every: c.every}, "bad", c.changes, 4); got != c.want {
			t.Errorf("got %s, want %s", got, c.want)
		}
	}
	if Baseline(ctx, &fake{}, "good", "good", 1) == nil {
		t.Error("a passing bad image was accepted")
	}
}

func TestReroot(t *testing.T) {
	var in, out bytes.Buffer
	w := tar.NewWriter(&in)
	w.WriteHeader(&tar.Header{Name: "f", Typeflag: tar.TypeReg, Size: 2, Mode: 0o644})
	w.Write([]byte("hi"))
	w.Close()
	if _, err := reroot(&out, &in, "/a/b/f"); err != nil {
		t.Fatal(err)
	}
	h, err := tar.NewReader(&out).Next()
	if err != nil || h.Name != "a/b/f" {
		t.Fatalf("got %+v, %v", h, err)
	}
}

func TestEnvAndPaths(t *testing.T) {
	got := envChanges(map[string]string{"A": "1", "B": "2"}, map[string]string{"B": "x", "C": "3"})
	var names []string
	for _, c := range got {
		names = append(names, c.String())
	}
	if !slices.Equal(names, []string{"setenv A", "setenv B", "unsetenv C"}) {
		t.Fatal(names)
	}
	if p, ok := realPath("$WORK/c", "/app", "/root"); !ok || p != "/app/c" {
		t.Fatal(p)
	}
	if _, ok := realPath("/proc/$PID/maps", "/app", "/root"); ok {
		t.Fatal("accepted a virtual path")
	}
}

func TestCreateArgsKeepPathsOutOfScript(t *testing.T) {
	d := Docker{Work: "/w", Command: []string{"./t"}}
	args, err := d.createArgs("img", []Change{{Kind: "delete", Path: "/x; rm -rf /"}})
	if err != nil {
		t.Fatal(err)
	}
	i := slices.Index(args, "-c")
	if i < 0 || bytes.Contains([]byte(args[i+1]), []byte("/x;")) || !slices.Contains(args, "/x; rm -rf /") {
		t.Fatal(args)
	}
}

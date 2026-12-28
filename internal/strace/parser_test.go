package strace

import "testing"

func TestLine(t *testing.T) {
	cases := []struct {
		name, line, syscall, target, errno string
		result                             int64
	}{
		{"missing file", `7 1.5 openat(AT_FDCWD, "/a/config.ini", O_RDONLY) = -1 ENOENT (No such file or directory)`,
			"openat", "/a/config.ini", "ENOENT", -1},
		{"padding", `7 1.5 access("/etc/x", R_OK) = 0`,
			"access", "/etc/x", "", 0},
		{"equals in name", `7 1.5 openat(AT_FDCWD, "a = b", O_RDONLY) = 3`,
			"openat", "a = b", "", 3},
		{"escapes", `7 1.5 openat(AT_FDCWD, "q\"\303\251", O_RDONLY) = 3`,
			"openat", "q\"é", "", 3},
		{"network", `7 1.5 connect(3, {sa_family=AF_INET, sin_port=htons(5432), sin_addr=inet_addr("127.0.0.1")}, 16) = -1 ECONNREFUSED (Connection refused)`,
			"connect", "127.0.0.1 port 5432", "ECONNREFUSED", -1},
		{"never returned", `7 1.5 exit_group(0) = ?`,
			"exit_group", "", "", 0},
	}
	for _, c := range cases {
		ev, ok := NewParser().Line(c.line)
		if !ok {
			t.Fatalf("%s: not parsed", c.name)
		}
		if ev.Syscall != c.syscall || ev.Target != c.target || ev.Errno != c.errno || ev.Result != c.result {
			t.Errorf("%s: got %+v", c.name, ev)
		}
	}
}

func TestInterleaved(t *testing.T) {
	p := NewParser()
	if _, ok := p.Line(`10 1.0 openat(AT_FDCWD, "/slow", O_RDONLY <unfinished ...>`); ok {
		t.Fatal("unfinished call emitted")
	}
	if ev, ok := p.Line(`11 1.1 access("/fast", F_OK) = 0`); !ok || ev.PID != 11 {
		t.Fatal("other process lost")
	}
	ev, ok := p.Line(`10 1.2 <... openat resumed>) = 4`)
	if !ok || ev.Target != "/slow" || ev.Result != 4 {
		t.Fatalf("got %+v ok=%v", ev, ok)
	}
}

func TestQuoteInDirectory(t *testing.T) {
	ev, ok := NewParser().Line(`7 1.5 openat(AT_FDCWD</tmp/q\"d>, "f", O_RDONLY) = 3</tmp/q\"d/f>`)
	if !ok || ev.Dir != `/tmp/q"d` || ev.Target != "f" {
		t.Fatalf("got %+v ok=%v", ev, ok)
	}
}

// The parser must survive any input, including a trace cut off mid-line.
func FuzzLine(f *testing.F) {
	f.Add(`7 1.5 openat(AT_FDCWD, "x\`)
	f.Add(`7 1.5 <... openat resumed>) = 4`)
	f.Fuzz(func(t *testing.T, s string) { NewParser().Line(s) })
}

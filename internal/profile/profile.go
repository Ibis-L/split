package profile

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// Item is one fact about a run: who did what to which path, and how it went.
type Item struct {
	Proc    string
	Op      string
	Path    string
	Outcome string // "ok" or an errno name
}

// Set is the behaviour of one run. The value is when the item first appeared.
type Set map[Item]int

var ops = map[string]string{
	"open": "open", "openat": "open", "openat2": "open",
	"stat": "stat", "lstat": "stat", "newfstatat": "stat", "statx": "stat",
	"access": "stat", "faccessat": "stat", "faccessat2": "stat",
	"execve": "exec", "execveat": "exec",
	"readlink": "readlink", "readlinkat": "readlink",
	"chdir": "chdir", "fchdir": "chdir", "connect": "connect",
}

var procPID = regexp.MustCompile(`^/proc/[0-9]+(/|$)`)

// Roots are directories whose location differs between environments.
type Roots struct{ Work, Home, Temp string }

func (r Roots) normalize(p string) string {
	p = procPID.ReplaceAllString(p, "/proc/$$PID$1")
	// Longest first, so a work directory inside home wins over home.
	pairs := [][2]string{{r.Work, "$WORK"}, {r.Home, "$HOME"}, {r.Temp, "$TMP"}}
	slices.SortFunc(pairs, func(a, b [2]string) int { return cmp.Compare(len(b[0]), len(a[0])) })
	for _, pair := range pairs {
		root, name := pair[0], pair[1]
		if root == "" || root == "/" {
			continue
		}
		if rest, ok := strings.CutPrefix(p, root); ok && (rest == "" || rest[0] == '/') {
			return name + rest
		}
	}
	return p
}

// Build reduces resolved events to a set of comparable items.
func Build(events []Resolved, roots Roots) Set {
	set := Set{}
	for _, e := range events {
		op := ops[e.Syscall]
		if op == "" || e.Path == "" {
			continue
		}
		outcome := "ok"
		if e.Failed() {
			outcome = e.Errno
		}
		item := Item{e.Proc, op, roots.normalize(e.Path), outcome}
		if _, seen := set[item]; !seen {
			set[item] = e.Seq
		}
	}
	return set
}

// Only returns the items found in every run of side and in no run of
// other, in the order the first run of side met them.
func Only(side, other []Set) []Item {
	var out []Item
	if len(side) == 0 {
		return out
	}
next:
	for item := range side[0] {
		for _, s := range side[1:] {
			if _, ok := s[item]; !ok {
				continue next
			}
		}
		for _, o := range other {
			if _, ok := o[item]; ok {
				continue next
			}
		}
		out = append(out, item)
	}
	slices.SortFunc(out, func(a, b Item) int { return cmp.Compare(side[0][a], side[0][b]) })
	return out
}

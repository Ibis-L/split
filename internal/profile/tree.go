// Package profile turns one run's events into facts that can be
// compared with another run.
package profile

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"sort"

	"split/internal/event"
)

// change records that the current directory became dir at time at.
type change struct {
	at  float64
	dir string
}

type process struct {
	parent   *process
	name     string         // stable name, such as "app.sh#1/cat#1"
	children map[string]int // how many children ran each program
	cwd      []change
	fds      map[int]string // what each open descriptor points to
}

// dirAt returns the current directory as it was at time t.
func (p *process) dirAt(t float64) string {
	i := sort.Search(len(p.cwd), func(i int) bool { return p.cwd[i].at > t })
	return p.cwd[max(i-1, 0)].dir
}

type spawn struct {
	parent int
	start  float64
	thread bool
}

// spawns finds who created whom. It is a separate pass because a child's
// first events can appear before its parent's clone or vfork returns.
func spawns(events []event.Event) map[int]spawn {
	out := map[int]spawn{}
	for _, e := range events {
		switch e.Syscall {
		case "clone", "clone3", "fork", "vfork":
			if e.Result > 0 {
				out[int(e.Result)] = spawn{e.PID, e.Start, e.Thread}
			}
		}
	}
	return out
}

// Resolved is an event with its process name and absolute path.
type Resolved struct {
	Proc string
	Path string
	event.Event
}

// Resolve names every process and makes every path absolute.
// startDir is the directory the recorded command started in.
func Resolve(events []event.Event, startDir string) []Resolved {
	born := spawns(events)
	procs := map[int]*process{}
	var lookup func(pid int, now float64) *process
	lookup = func(pid int, now float64) *process {
		if p := procs[pid]; p != nil {
			return p
		}
		s, child := born[pid]
		if !child { // the root process
			p := &process{
				children: map[string]int{},
				cwd:      []change{{now, startDir}},
				fds:      map[int]string{},
			}
			procs[pid] = p
			return p
		}
		delete(born, pid) // guards against a loop if a PID is reused
		parent := lookup(s.parent, s.start)
		if s.thread { // threads are part of their process
			procs[pid] = parent
			return parent
		}
		// Until it execs, a child is still running its parent's program.
		p := &process{
			parent:   parent,
			name:     parent.name,
			children: map[string]int{},
			cwd:      []change{{s.start, parent.dirAt(s.start)}},
			fds:      maps.Clone(parent.fds),
		}
		procs[pid] = p
		return p
	}
	var out []Resolved
	for _, e := range events {
		p := lookup(e.PID, e.Start)
		full := e.Target
		switch {
		case e.Syscall == "fchdir":
			full = cmp.Or(e.Dir, p.fds[e.DirFD])
		case e.Syscall == "connect" || full == "" || path.IsAbs(full):
		default:
			base := e.Dir // the kernel's own answer, when strace gave one
			if base == "" && e.DirFD > 0 { // the eBPF tracer gives a number
				base = cmp.Or(p.fds[e.DirFD], "$FD")
			}
			if base == "" {
				base = p.dirAt(e.Start)
			}
			full = path.Join(base, full)
		}
		if !e.Failed() {
			switch e.Syscall {
			case "chdir", "fchdir":
				p.cwd = append(p.cwd, change{e.Time, full})
			case "dup", "dup2", "dup3", "fcntl": // a copy points to the same place
				if target, known := p.fds[e.DirFD]; known {
					p.fds[int(e.Result)] = target
				} else {
					delete(p.fds, int(e.Result))
				}
			case "open", "openat", "openat2":
				p.fds[int(e.Result)] = full
			case "execve", "execveat":
				prefix, seen := "", p.children
				if p.parent != nil {
					prefix, seen = p.parent.name+"/", p.parent.children
				}
				base := path.Base(full)
				seen[base]++
				p.name = fmt.Sprintf("%s%s#%d", prefix, base, seen[base])
			}
		}
		out = append(out, Resolved{Proc: p.name, Path: full, Event: e})
	}
	return out
}

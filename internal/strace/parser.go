// Package strace turns the text written by "strace -f -ttt" into events.
package strace

import (
	"bufio"
	"io"
	"strconv"
	"strings"

	"split/internal/event"
)

const (
	unfinished = "<unfinished ...>"
	resumed    = " resumed>"
)

type half struct {
	head  string
	start float64
}

// Parser remembers calls that have started but not finished.
type Parser struct {
	pending map[int]half
	seq     int
}

func NewParser() *Parser { return &Parser{pending: map[int]half{}} }

// Line consumes one line. ok is true when the line completes a system call.
func (p *Parser) Line(line string) (ev event.Event, ok bool) {
	pidText, rest, found := strings.Cut(line, " ")
	if !found {
		return ev, false
	}
	pid, err := strconv.Atoi(pidText)
	if err != nil {
		return ev, false
	}
	stamp, body, found := strings.Cut(strings.TrimLeft(rest, " "), " ")
	if !found {
		return ev, false
	}
	when, err := strconv.ParseFloat(stamp, 64)
	if err != nil {
		return ev, false
	}
	// A thread other than the leader called execve and took over its PID.
	if old, is := strings.CutPrefix(body, "+++ superseded by execve in pid "); is {
		if n, err := strconv.Atoi(strings.TrimSuffix(old, " +++")); err == nil {
			p.pending[pid] = p.pending[n]
			delete(p.pending, n)
		}
		return ev, false
	}
	if strings.HasPrefix(body, "+++") || strings.HasPrefix(body, "---") {
		return ev, false // exit notices and signals
	}
	if head, cut := strings.CutSuffix(body, unfinished); cut {
		p.pending[pid] = half{head, when}
		return ev, false
	}
	start := when
	if strings.HasPrefix(body, "<... ") {
		i := strings.Index(body, resumed)
		old, have := p.pending[pid]
		if i < 0 || !have {
			return ev, false
		}
		delete(p.pending, pid)
		body, start = old.head+body[i+len(resumed):], old.start
	}
	open := strings.IndexByte(body, '(')
	eq := strings.LastIndex(body, " = ")
	if open <= 0 || eq < open {
		return ev, false
	}
	call := strings.TrimRight(body[:eq], " ")
	if !strings.HasSuffix(call, ")") {
		return ev, false
	}
	fields := strings.Fields(body[eq+3:])
	if len(fields) == 0 {
		return ev, false
	}
	ev = event.Event{PID: pid, Start: start, Time: when, Syscall: body[:open]}
	if fields[0] != "?" { // "?" means the call never returned
		number, _, _ := strings.Cut(fields[0], "<")
		n, err := strconv.ParseInt(number, 0, 64)
		if err != nil {
			// Addresses can exceed the int64 range.
			u, uerr := strconv.ParseUint(number, 0, 64)
			if uerr != nil {
				return event.Event{}, false
			}
			n = int64(u)
		}
		ev.Result = n
		if n == -1 && len(fields) > 1 {
			ev.Errno = fields[1]
		}
	}
	dir, args := splitDir(call[open+1 : len(call)-1])
	ev.Dir = dir
	ev.Target = target(ev.Syscall, args)
	ev.Thread = strings.HasPrefix(ev.Syscall, "clone") && strings.Contains(args, "CLONE_THREAD")
	ev.Seq = p.seq
	p.seq++
	return ev, true
}

// splitDir removes a leading "AT_FDCWD</path>" or "3</path>" and returns
// the decoded path. strace writes a literal ">" inside it as \76.
func splitDir(args string) (dir, rest string) {
	open := strings.IndexByte(args, '<')
	if open <= 0 || strings.Trim(args[:open], "0123456789") != "" && args[:open] != "AT_FDCWD" {
		return "", args
	}
	end := strings.IndexByte(args[open:], '>')
	if end < 0 {
		return "", args
	}
	// strace has already escaped any quote, so wrapping the path in
	// quotes lets the C string decoder handle it.
	dir, _ = quotedAfter(`"`+args[open+1:open+end]+`"`, "")
	return dir, args[open+end+1:]
}

// target picks the most useful string out of the argument list.
func target(syscall, args string) string {
	if syscall == "connect" {
		if path, ok := quotedAfter(args, "sun_path="); ok {
			return path
		}
		ip, ok := quotedAfter(args, "inet_addr(")
		if !ok {
			ip, ok = quotedAfter(args, "inet_pton(AF_INET6, ")
		}
		if ok {
			if _, after, found := strings.Cut(args, "htons("); found {
				port, _, _ := strings.Cut(after, ")")
				return ip + " port " + port
			}
			return ip
		}
		return ""
	}
	s, _ := quotedAfter(args, "")
	return s
}

// quotedAfter decodes the first C string literal that follows marker.
func quotedAfter(s, marker string) (string, bool) {
	i := strings.Index(s, marker)
	if i < 0 {
		return "", false
	}
	s = s[i+len(marker):]
	start := strings.IndexByte(s, '"')
	if start < 0 {
		return "", false
	}
	var out []byte
	for i := start + 1; i < len(s); i++ {
		c := s[i]
		if c == '"' {
			return string(out), true
		}
		if c != '\\' {
			out = append(out, c)
			continue
		}
		i++
		if i >= len(s) {
			break
		}
		switch e := s[i]; e {
		case 'n':
			out = append(out, '\n')
		case 't':
			out = append(out, '\t')
		case 'r':
			out = append(out, '\r')
		case 'v':
			out = append(out, '\v')
		case 'f':
			out = append(out, '\f')
		case '0', '1', '2', '3', '4', '5', '6', '7':
			// One to three octal digits stand for one byte.
			v, n := 0, 0
			for n < 3 && i < len(s) && s[i] >= '0' && s[i] <= '7' {
				v = v*8 + int(s[i]-'0')
				i, n = i+1, n+1
			}
			i--
			out = append(out, byte(v))
		default:
			out = append(out, e) // \" and \\
		}
	}
	return "", false
}

// Parse reads a whole trace and calls emit for each event.
func Parse(r io.Reader, emit func(event.Event) error) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024) // execve lines can be long
	p := NewParser()
	for sc.Scan() {
		if ev, ok := p.Line(sc.Text()); ok {
			if err := emit(ev); err != nil {
				return err
			}
		}
	}
	return sc.Err()
}

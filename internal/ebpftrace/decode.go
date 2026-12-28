// Package ebpftrace records system calls with a program in the kernel.
package ebpftrace

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net/netip"
	"syscall"

	"golang.org/x/sys/unix"

	"split/internal/event"
)

const (
	header      = 64 // bytes before the path in struct rec
	kindSpawn   = 1
	cloneThread = 0x00010000
)

var names = map[uint32]string{
	2: "open", 4: "stat", 6: "lstat", 21: "access", 42: "connect", 59: "execve",
	80: "chdir", 81: "fchdir", 89: "readlink", 257: "openat", 262: "newfstatat",
	267: "readlinkat", 269: "faccessat", 322: "execveat", 332: "statx",
	437: "openat2", 439: "faccessat2",
	32: "dup", 33: "dup2", 72: "fcntl", 292: "dup3",
}

var atCalls = map[string]bool{
	"openat": true, "openat2": true, "newfstatat": true, "statx": true,
	"faccessat": true, "faccessat2": true, "readlinkat": true, "execveat": true,
}

// fdCalls take a descriptor and no path.
var fdCalls = map[string]bool{
	"fchdir": true, "dup": true, "dup2": true, "dup3": true, "fcntl": true,
}

// decode turns one kernel record into an Event.
func decode(b []byte) (event.Event, error) {
	var e event.Event
	if len(b) < header {
		return e, fmt.Errorf("short record: %d bytes", len(b))
	}
	le := binary.LittleEndian
	e.Start = float64(le.Uint64(b[0:])) / 1e9
	e.Time = float64(le.Uint64(b[8:])) / 1e9
	e.Result = int64(le.Uint64(b[16:]))
	e.PID = int(le.Uint32(b[40:]))
	if le.Uint32(b[56:]) == kindSpawn {
		e.Syscall = "clone"
		e.Thread = le.Uint64(b[24:])&cloneThread != 0
		return e, nil
	}
	name, ok := names[le.Uint32(b[44:])]
	if !ok {
		return e, fmt.Errorf("unknown syscall %d", le.Uint32(b[44:]))
	}
	e.Syscall = name
	if e.Result < 0 && e.Result > -4096 { // the kernel returns -errno
		e.Errno = unix.ErrnoName(syscall.Errno(-e.Result))
		e.Result = -1
	}
	n := min(int(le.Uint32(b[52:])), len(b)-header)
	data := b[header : header+n]
	if name == "connect" {
		e.Target = address(data)
		return e, nil
	}
	path, _, _ := bytes.Cut(data, []byte{0})
	e.Target = string(path)
	// -100 is AT_FDCWD: the path is relative to the current directory.
	if fd := int32(le.Uint32(b[48:])); fd != -100 && (atCalls[name] || fdCalls[name]) {
		e.DirFD = int(fd)
	}
	return e, nil
}

// address formats a struct sockaddr the way the strace parser does.
func address(sa []byte) string {
	if len(sa) < 2 {
		return ""
	}
	port := func() uint16 { return binary.BigEndian.Uint16(sa[2:]) }
	switch binary.LittleEndian.Uint16(sa) {
	case unix.AF_UNIX:
		path, _, _ := bytes.Cut(sa[2:], []byte{0})
		return string(path)
	case unix.AF_INET:
		if len(sa) >= 8 {
			return fmt.Sprintf("%s port %d", netip.AddrFrom4([4]byte(sa[4:8])), port())
		}
	case unix.AF_INET6:
		if len(sa) >= 24 {
			return fmt.Sprintf("%s port %d", netip.AddrFrom16([16]byte(sa[8:24])), port())
		}
	}
	return ""
}

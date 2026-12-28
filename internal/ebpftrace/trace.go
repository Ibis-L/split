package ebpftrace

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/link"
	"github.com/cilium/ebpf/ringbuf"
	"github.com/cilium/ebpf/rlimit"

	"split/internal/event"
)

//go:embed trace.bpf.o
var object []byte

// load prepares the kernel program and tells it who we are.
func load() (*ebpf.Collection, error) {
	// Only kernels before 5.11 need this limit raised. Where it cannot
	// be raised, carry on: loading reports any real problem.
	_ = rlimit.RemoveMemlock()
	var ns syscall.Stat_t
	if err := syscall.Stat("/proc/self/ns/pid", &ns); err != nil {
		return nil, err
	}
	spec, err := ebpf.LoadCollectionSpecFromReader(bytes.NewReader(object))
	if err != nil {
		return nil, err
	}
	err = spec.RewriteConstants(map[string]any{
		"ns_dev": uint64(ns.Dev), "ns_ino": uint64(ns.Ino), "launcher": uint32(os.Getpid()),
	})
	if err != nil {
		return nil, err
	}
	return ebpf.NewCollection(spec)
}

// Run runs cmd and returns the system calls made by it and its children.
// The exit status is left in cmd.ProcessState.
func Run(cmd *exec.Cmd) ([]event.Event, error) {
	coll, err := load()
	if err != nil {
		return nil, fmt.Errorf("load eBPF (are you root?): %w", err)
	}
	defer coll.Close()
	for _, t := range []struct{ group, name, program string }{
		{"raw_syscalls", "sys_enter", "on_enter"},
		{"raw_syscalls", "sys_exit", "on_exit_call"},
		{"task", "task_newtask", "on_newtask"},
		{"sched", "sched_process_exit", "on_task_exit"},
	} {
		l, err := link.Tracepoint(t.group, t.name, coll.Programs[t.program], nil)
		if err != nil {
			return nil, fmt.Errorf("attach %s (is tracefs mounted?): %w", t.name, err)
		}
		defer l.Close()
	}
	reader, err := ringbuf.NewReader(coll.Maps["events"])
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	// Read while the command runs, or the ring fills up.
	var finished atomic.Int64 // when the command ended, 0 until then
	var events []event.Event
	done := make(chan error, 1)
	go func() {
		for {
			reader.SetDeadline(time.Now().Add(100 * time.Millisecond))
			record, err := reader.Read()
			end := finished.Load()
			// Background children may never stop talking, so give up
			// a second after the command ends.
			if end != 0 && (errors.Is(err, os.ErrDeadlineExceeded) || time.Since(time.Unix(0, end)) > time.Second) {
				done <- nil
				return
			}
			if errors.Is(err, os.ErrDeadlineExceeded) {
				continue
			}
			if err != nil {
				done <- err
				return
			}
			e, err := decode(record.RawSample)
			if err != nil {
				done <- err
				return
			}
			events = append(events, e)
		}
	}()
	asCaller(cmd)
	runErr := cmd.Run()
	finished.Store(time.Now().UnixNano())
	if err := <-done; err != nil {
		return nil, err
	}
	var exit *exec.ExitError
	if runErr != nil && !errors.As(runErr, &exit) {
		return nil, runErr
	}
	var lost uint64
	if err := coll.Maps["drops"].Lookup(uint32(0), &lost); err != nil {
		return nil, err
	}
	if lost > 0 { // an incomplete trace would mislead every later stage
		return nil, fmt.Errorf("%d events were lost", lost)
	}
	return fromExec(events), nil
}

// asCaller runs the command as the user who typed sudo, not as root.
func asCaller(cmd *exec.Cmd) {
	uid, err1 := strconv.Atoi(os.Getenv("SUDO_UID"))
	gid, err2 := strconv.Atoi(os.Getenv("SUDO_GID"))
	if err1 == nil && err2 == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{
			Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)},
		}
	}
}

// fromExec drops what the new child did before it became the command,
// and numbers the rest.
func fromExec(events []event.Event) []event.Event {
	for i, e := range events {
		if e.Syscall == "execve" && e.Errno == "" {
			events = events[i:]
			for n := range events {
				events[n].Seq = n
			}
			return events
		}
	}
	return nil
}

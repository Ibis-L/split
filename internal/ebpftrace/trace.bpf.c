//go:build ignore

// Kernel side of the Split tracer. x86-64 only.
#include <linux/bpf.h>
#include <bpf/bpf_helpers.h>
#include <asm/unistd_64.h>

#define PATH_LEN 4096
#define CLONE_THREAD 0x00010000
#define F_DUPFD 0
#define F_DUPFD_CLOEXEC 1030

enum { KIND_SYSCALL, KIND_SPAWN };

// One record. The Go decoder relies on these offsets.
struct rec {
	__u64 start, end;
	__s64 ret;
	__u64 flags;
	__u64 ptr; // user address of the path, for a second try
	__u32 pid, nr;
	__s32 dirfd;
	__u32 len; // bytes used in path
	__u32 kind, pad;
	char path[PATH_LEN];
};

// Set by the loader before the program is loaded.
const volatile __u64 ns_dev, ns_ino;
const volatile __u32 launcher;

struct {
	__uint(type, BPF_MAP_TYPE_HASH);
	__uint(max_entries, 10240);
	__type(key, __u32);
	__type(value, __u8);
} tracked SEC(".maps"); // thread IDs we follow

struct {
	__uint(type, BPF_MAP_TYPE_HASH);
	__uint(max_entries, 2048);
	__type(key, __u64);
	__type(value, struct rec);
} pending SEC(".maps"); // calls entered but not finished

struct {
	__uint(type, BPF_MAP_TYPE_PERCPU_ARRAY);
	__uint(max_entries, 1);
	__type(key, __u32);
	__type(value, struct rec);
} scratch SEC(".maps"); // too big for the 512-byte stack

struct {
	__uint(type, BPF_MAP_TYPE_RINGBUF);
	__uint(max_entries, 1 << 24);
} events SEC(".maps");

struct {
	__uint(type, BPF_MAP_TYPE_ARRAY);
	__uint(max_entries, 1);
	__type(key, __u32);
	__type(value, __u64);
} drops SEC(".maps");

static __always_inline void count_drop(void)
{
	__u32 zero = 0;
	__u64 *n = bpf_map_lookup_elem(&drops, &zero);
	if (n)
		__sync_fetch_and_add(n, 1);
}

static __always_inline void send(struct rec *r)
{
	__u32 len = r->len;
	if (len > PATH_LEN)
		len = PATH_LEN;
	if (bpf_ringbuf_output(&events, r, __builtin_offsetof(struct rec, path) + len, 0))
		count_drop();
}

static __always_inline struct rec *blank(void)
{
	__u32 zero = 0;
	struct rec *r = bpf_map_lookup_elem(&scratch, &zero);
	if (r) {
		r->start = r->end = bpf_ktime_get_ns();
		r->ret = 0;
		r->flags = r->ptr = 0;
		r->pid = (__u32)bpf_get_current_pid_tgid();
		r->nr = r->len = r->pad = 0;
		r->dirfd = 0;
		r->kind = KIND_SYSCALL;
	}
	return r;
}

// A successful execve from a second thread changes the thread ID, so
// exec calls are filed under the process ID instead.
static __always_inline __u64 pending_key(long nr)
{
	__u64 id = bpf_get_current_pid_tgid();
	if (nr == __NR_execve || nr == __NR_execveat)
		return (id >> 32) << 32 | (id >> 32);
	return id;
}

struct enter_ctx { __u64 common; long id; unsigned long args[6]; };
struct exit_ctx { __u64 common; long id; long ret; };
struct newtask_ctx { __u64 common; int pid; char comm[16]; unsigned long clone_flags; };

SEC("tracepoint/raw_syscalls/sys_enter")
int on_enter(struct enter_ctx *ctx)
{
	__u32 tid = (__u32)bpf_get_current_pid_tgid();
	if (!bpf_map_lookup_elem(&tracked, &tid))
		return 0; // every other process leaves here

	long nr = ctx->id;
	__s32 dirfd = 0;
	__u64 path = 0;
	switch (nr) {
	case __NR_openat: case __NR_openat2: case __NR_newfstatat: case __NR_statx:
	case __NR_faccessat: case __NR_faccessat2: case __NR_readlinkat: case __NR_execveat:
		dirfd = ctx->args[0];
		path = ctx->args[1];
		break;
	case __NR_open: case __NR_stat: case __NR_lstat: case __NR_access:
	case __NR_readlink: case __NR_execve: case __NR_chdir:
		path = ctx->args[0];
		break;
	case __NR_fchdir:
		dirfd = ctx->args[0];
		break;
	case __NR_dup: case __NR_dup2: case __NR_dup3:
		dirfd = ctx->args[0];
		break;
	case __NR_fcntl: // only the commands that copy a descriptor
		if (ctx->args[1] != F_DUPFD && ctx->args[1] != F_DUPFD_CLOEXEC)
			return 0;
		dirfd = ctx->args[0];
		break;
	case __NR_connect:
		break;
	default:
		return 0;
	}

	struct rec *r = blank();
	if (!r)
		return 0;
	r->nr = nr;
	r->dirfd = dirfd;
	if (path) {
		r->ptr = path;
		long n = bpf_probe_read_user_str(r->path, PATH_LEN, (void *)path);
		if (n > 0)
			r->len = n;
	} else if (nr == __NR_connect) {
		__u32 len = ctx->args[2];
		if (len > 128)
			len = 128;
		if (!bpf_probe_read_user(r->path, len, (void *)ctx->args[1]))
			r->len = len;
	}

	__u64 key = pending_key(nr);
	if (bpf_map_update_elem(&pending, &key, r, BPF_ANY))
		count_drop();
	return 0;
}

SEC("tracepoint/raw_syscalls/sys_exit")
int on_exit_call(struct exit_ctx *ctx)
{
	__u64 key = pending_key(ctx->id);
	struct rec *r = bpf_map_lookup_elem(&pending, &key);
	if (!r)
		return 0;
	r->end = bpf_ktime_get_ns();
	r->ret = ctx->ret;
	// The path's page may not have been in memory on entry. The kernel
	// has read it by now, so try once more.
	if (r->ptr && !r->len) {
		long n = bpf_probe_read_user_str(r->path, PATH_LEN, (void *)r->ptr);
		if (n > 0)
			r->len = n;
	}
	send(r);
	bpf_map_delete_elem(&pending, &key);
	return 0;
}

SEC("tracepoint/task/task_newtask")
int on_newtask(struct newtask_ctx *ctx)
{
	__u32 tid = (__u32)bpf_get_current_pid_tgid();
	__u32 child = ctx->pid;
	int followed = bpf_map_lookup_elem(&tracked, &tid) != 0;

	// Is this our loader starting the command? Compare inside its own
	// PID namespace, so that it works in a container too.
	struct bpf_pidns_info me = {};
	int starting = !(ctx->clone_flags & CLONE_THREAD) &&
		!bpf_get_ns_current_pid_tgid(ns_dev, ns_ino, &me, sizeof(me)) &&
		me.tgid == launcher;
	if (!followed && !starting)
		return 0;

	__u8 one = 1;
	if (bpf_map_update_elem(&tracked, &child, &one, BPF_ANY))
		count_drop();
	if (!followed)
		return 0;

	// Reported here, before the child has run a single instruction.
	struct rec *r = blank();
	if (!r)
		return 0;
	r->kind = KIND_SPAWN;
	r->ret = child;
	r->flags = ctx->clone_flags;
	send(r);
	return 0;
}

SEC("tracepoint/sched/sched_process_exit")
int on_task_exit(void *ctx)
{
	__u32 tid = (__u32)bpf_get_current_pid_tgid();
	bpf_map_delete_elem(&tracked, &tid); // the ID may be reused
	return 0;
}

char LICENSE[] SEC("license") = "GPL";

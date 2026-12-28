package ebpftrace

import (
	"encoding/binary"
	"testing"
)

func record(nr uint32, ret int64, dirfd int32, data string) []byte {
	b := make([]byte, header)
	le := binary.LittleEndian
	le.PutUint64(b[16:], uint64(ret))
	le.PutUint32(b[40:], 7)
	le.PutUint32(b[44:], nr)
	le.PutUint32(b[48:], uint32(dirfd))
	le.PutUint32(b[52:], uint32(len(data)))
	return append(b, data...)
}

func TestDecode(t *testing.T) {
	e, err := decode(record(257, -2, -100, "a.ini\x00"))
	if err != nil || e.Syscall != "openat" || e.Target != "a.ini" || e.Errno != "ENOENT" || e.Result != -1 || e.DirFD != 0 {
		t.Fatalf("got %+v, %v", e, err)
	}
	if e, _ = decode(record(257, 4, 3, "b\x00")); e.DirFD != 3 || e.Result != 4 {
		t.Fatalf("got %+v", e)
	}
	e, _ = decode(record(42, -111, 0, "\x02\x00\x15\x38\x7f\x00\x00\x01"))
	if e.Target != "127.0.0.1 port 5432" || e.Errno != "ECONNREFUSED" {
		t.Fatalf("got %+v", e)
	}
	if _, err := decode([]byte{1, 2}); err == nil {
		t.Fatal("accepted a short record")
	}
}

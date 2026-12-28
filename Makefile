.PHONY: bpf web build test

bpf:
	clang -O2 -g -target bpf -I/usr/include/x86_64-linux-gnu \
		-c internal/ebpftrace/trace.bpf.c -o internal/ebpftrace/trace.bpf.o

web:
	cd web && npm install && npm run build

build: bpf web
	CGO_ENABLED=0 go build -o split ./cmd/split

test: bpf
	go test ./cmd/... ./internal/...

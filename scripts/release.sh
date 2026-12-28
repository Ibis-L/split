#!/bin/sh
# Usage: scripts/release.sh v0.1.0
set -eu
v=${1:?give a version such as v0.1.0}
make bpf web
rm -rf release && mkdir release
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
  -ldflags "-s -w -X main.version=$v" -o release/split ./cmd/split
cp README.md LICENSE release/ 2>/dev/null || echo "warning: add README.md and LICENSE" >&2
tar -C release -czf "split-$v-linux-amd64.tar.gz" .
sha256sum "split-$v-linux-amd64.tar.gz" > "split-$v-linux-amd64.tar.gz.sha256"

#!/bin/sh
# Five real causes hidden among forty irrelevant differences.
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"; docker rmi -f split-good split-bad >/dev/null 2>&1 || true' EXIT

CGO_ENABLED=0 go build -o "$tmp/split" ./cmd/split

# image <name> <good|bad>
image() {
  d="$tmp/$1"
  mkdir -p "$d/etc" "$d/tool"
  cat > "$d/test.sh" <<'APP'
#!/bin/sh
for f in /etc/app/noise*; do . "$f"; done
. /etc/app/port.ini
. /etc/app/user.ini
/opt/tool/check || exit 1
[ "$port" = 8080 ] && [ "$user" = app ] && [ "$MODE" = ok ]
APP
  chmod +x "$d/test.sh"
  for i in $(seq 20); do echo "n$i=$1" > "$d/etc/noise$i"; done
  env="MODE=ok"
  for i in $(seq 20); do env="$env EXTRA$i=$1"; done
  if [ "$2" = good ]; then
    echo port=8080 > "$d/etc/port.ini"
    echo user=app > "$d/etc/user.ini"
    printf '#!/bin/sh\n. /opt/tool/lib.sh\n' > "$d/tool/check"
    echo ': ready' > "$d/tool/lib.sh"
    chmod +x "$d/tool/check"
  else
    echo port=9999 > "$d/etc/port.ini"
    env="MODE=broken ${env#MODE=ok }"
  fi
  cat > "$d/Dockerfile" <<DOCKER
FROM split-base
COPY test.sh /app/test.sh
COPY etc/ /etc/app/
COPY tool/ /opt/tool/
ENV $env
DOCKER
  docker build -q -t "$1" "$d" >/dev/null
}

image split-good good
image split-bad bad

record() {
  id=$(docker create --network none --cap-add SYS_PTRACE -w /app "$1" \
    /usr/local/bin/split record /tmp/run -- ./test.sh)
  docker cp "$tmp/split" "$id:/usr/local/bin/split"
  docker start -a "$id" >/dev/null 2>&1
  docker cp "$id:/tmp/run" "$tmp/$2"
  docker rm "$id" >/dev/null
}

record split-good good1
record split-good good2
record split-bad bad1
record split-bad bad2

"$tmp/split" rank -home /root -good "$tmp/good1,$tmp/good2" \
  -bad "$tmp/bad1,$tmp/bad2" -json "$tmp/c.json" >/dev/null
"$tmp/split" solve -good split-good -bad split-bad -candidates "$tmp/c.json" \
  -good-run "$tmp/good1" -bad-run "$tmp/bad1" -- ./test.sh

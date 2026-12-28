#!/bin/sh
# Usage: scripts/containers.sh missing|content|env
set -eu
kind=${1:-missing}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"; docker rmi -f split-good split-bad >/dev/null 2>&1 || true' EXIT

CGO_ENABLED=0 go build -o "$tmp/split" ./cmd/split
cat > "$tmp/test.sh" <<'APP'
#!/bin/sh
. /etc/app/settings.ini || exit 1
[ "$port" = 8080 ] && [ "${MODE:-}" != broken ]
APP
chmod +x "$tmp/test.sh"

# image <name> <port or "none"> <MODE>
image() {
  d="$tmp/$1"
  mkdir -p "$d"
  cp "$tmp/test.sh" "$d/"
  {
    echo "FROM split-base"
    echo "COPY test.sh /app/test.sh"
    echo "ENV MODE=$3 BUILD=$1"
    if [ "$2" != none ]; then
      echo "port=$2" > "$d/settings.ini"
      echo "COPY settings.ini /etc/app/settings.ini"
    fi
  } > "$d/Dockerfile"
  docker build -q -t "$1" "$d" >/dev/null
}

image split-good 8080 ok
case $kind in
  missing) image split-bad none ok ;;
  content) image split-bad 9999 ok ;;
  env)     image split-bad 8080 broken ;;
  *)       echo "unknown kind" >&2; exit 2 ;;
esac

# record <image> <run name>: trace the command inside a container.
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
  -bad "$tmp/bad1,$tmp/bad2" -json "$tmp/c.json"
echo
"$tmp/split" prove -good split-good -bad split-bad -candidates "$tmp/c.json" \
  -bad-run "$tmp/bad1" -- ./test.sh

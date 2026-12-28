#!/bin/sh
# Two runs of one command; only a config file differs.
set -eu
root=$(pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

go build -o "$tmp/split" ./cmd/split
mkdir "$tmp/app"
printf '#!/bin/sh\ncat config.ini >/dev/null\n' > "$tmp/app/app.sh"
chmod +x "$tmp/app/app.sh"
cd "$tmp/app"

echo 'port=8080' > config.ini
"$tmp/split" record "$tmp/good" -- ./app.sh
rm config.ini
"$tmp/split" record "$tmp/bad" -- ./app.sh

for r in good bad; do
  "$tmp/split" failures "$tmp/$r" | cut -f2- | sort -u > "$tmp/$r.failed"
done
echo "--- failures seen only in the bad run ---"
comm -13 "$tmp/good.failed" "$tmp/bad.failed"

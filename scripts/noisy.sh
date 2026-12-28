#!/bin/sh
# Like demo.sh, but the program also makes a random temporary file.
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

go build -o "$tmp/split" ./cmd/split
mkdir "$tmp/app"
cat > "$tmp/app/app.sh" <<'APP'
#!/bin/sh
scratch=$(mktemp)
cat config.ini > "$scratch"
status=$?
rm -f "$scratch"
exit $status
APP
chmod +x "$tmp/app/app.sh"
cd "$tmp/app"

echo 'port=8080' > config.ini
"$tmp/split" record "$tmp/good1" -- ./app.sh
"$tmp/split" record "$tmp/good2" -- ./app.sh
rm config.ini
"$tmp/split" record "$tmp/bad1" -- ./app.sh
"$tmp/split" record "$tmp/bad2" -- ./app.sh

"$tmp/split" compare -good "$tmp/good1,$tmp/good2" -bad "$tmp/bad1,$tmp/bad2"

#!/bin/sh
# One missing file causes extra work (error path) and skipped work.
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

go build -o "$tmp/split" ./cmd/split
mkdir "$tmp/app"
cat > "$tmp/app/app.sh" <<'APP'
#!/bin/sh
if ! cat settings.ini >/dev/null 2>&1; then
  cat help.txt >/dev/null
  cat contacts.txt >/dev/null
  exit 1
fi
cat data.txt >/dev/null
APP
chmod +x "$tmp/app/app.sh"
cd "$tmp/app"

touch settings.ini help.txt contacts.txt data.txt
"$tmp/split" record "$tmp/good1" -- ./app.sh
"$tmp/split" record "$tmp/good2" -- ./app.sh
rm settings.ini
"$tmp/split" record "$tmp/bad1" -- ./app.sh
"$tmp/split" record "$tmp/bad2" -- ./app.sh

"$tmp/split" rank -good "$tmp/good1,$tmp/good2" -bad "$tmp/bad1,$tmp/bad2"

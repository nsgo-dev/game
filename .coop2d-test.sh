set -e
d=$(mktemp -d)/coop2dgame
mkdir -p "$d"
cp -R template/coop2d/template/. "$d"
sed 's|{{.Module}}|example.com/coop2dgame|' "$d/go.mod.tmpl" > "$d/go.mod"
rm "$d/go.mod.tmpl"
cd "$d"
export GOWORK=off
set +e
echo "== nsgo test"; go tool nsgo test ./... ; echo "→ test exit $?"
echo "== build web"; go tool nsgo build -target web -output "$d/../web" . >/dev/null; echo "→ web exit $?"
echo "== vet"; go vet ./... ; echo "→ vet exit $?"
echo "== vet js"; GOOS=js GOARCH=wasm go vet ./... ; echo "→ vet js exit $?"
echo "== build linux"; GOOS=linux GOARCH=amd64 go build -o /dev/null . ; echo "→ linux exit $?"
rm -rf "$(dirname "$d")"

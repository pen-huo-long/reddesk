#!/usr/bin/env bash
set -euo pipefail
bash tools/version.sh
name="reddesk-$VERSION-windows-amd64"
mkdir -p bin dist
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
out="$stage/$name"
mkdir -p "$out/licenses"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 GOAMD64=v1 go build -p "${JOBS:-24}" -trimpath -buildvcs=false \
    -ldflags="-s -w -H=windowsgui -X reddesk/internal/buildinfo.Version=$VERSION" \
    -o bin/reddesk.exe ./cmd/reddesk
install -m 755 bin/reddesk.exe "$out/reddesk.exe"
install -m 644 README.md "$out/"
cp "$(go env GOROOT)/LICENSE" "$out/licenses/Go-LICENSE"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' ./cmd/reddesk |
    sort -u | while read -r module dir; do
        [[ -n $module ]] || continue
        dest="$out/licenses/$module"
        mkdir -p "$dest"
        cp "$dir/LICENSE" "$dest/"
        for file in NOTICE THIRD_PARTY_NOTICES.md; do
            if [[ -f $dir/$file ]]; then cp "$dir/$file" "$dest/"; fi
        done
    done
python3 - "$stage" "$name" "dist/$name.zip" <<'PY'
import os, sys, zipfile

stage, name, out_zip = sys.argv[1], sys.argv[2], sys.argv[3]
root = os.path.join(stage, name)
entries = []
for dirpath, dirnames, filenames in os.walk(root):
    dirnames.sort()
    filenames.sort()
    for fname in filenames:
        full = os.path.join(dirpath, fname)
        rel = os.path.relpath(full, stage).replace(os.sep, "/")
        entries.append((full, rel))
entries.sort(key=lambda item: item[1])

tmp = out_zip + ".tmp"
with zipfile.ZipFile(tmp, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=9) as zf:
    for full, rel in entries:
        info = zipfile.ZipInfo(rel, date_time=(1980, 1, 1, 0, 0, 0))
        info.compress_type = zipfile.ZIP_DEFLATED
        info.create_system = 3
        mode = 0o100755 if rel.endswith(".exe") else 0o100644
        info.external_attr = mode << 16
        with open(full, "rb") as f:
            zf.writestr(info, f.read(), compress_type=zipfile.ZIP_DEFLATED, compresslevel=9)
os.replace(tmp, out_zip)
PY
test -f "dist/$name.zip"

#!/usr/bin/env bash
set -euo pipefail
bash tools/version.sh
[[ $(go env GOOS) == linux && $(go env GOARCH) == amd64 ]] || {
    echo 'Packaging currently requires Linux amd64' >&2
    exit 1
}
name="reddesk-$VERSION-linux-amd64"
mkdir -p dist
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
out="$stage/$name"
mkdir -p "$out/licenses"
install -m 755 bin/reddesk "$out/reddesk"
install -m 644 README.md "$out/"
cp "$(go env GOROOT)/LICENSE" "$out/licenses/Go-LICENSE"
CGO_ENABLED=0 go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' ./cmd/reddesk |
    sort -u | while read -r module dir; do
        [[ -n $module ]] || continue
        dest="$out/licenses/$module"
        mkdir -p "$dest"
        cp "$dir/LICENSE" "$dest/"
        for file in NOTICE THIRD_PARTY_NOTICES.md; do
            if [[ -f $dir/$file ]]; then cp "$dir/$file" "$dest/"; fi
        done
    done
tar --sort=name --mtime=@0 --owner=0 --group=0 --numeric-owner --mode=u+rwX,go+rX,go-w --format=gnu -C "$stage" -cf - "$name" | gzip -n > "dist/$name.tar.gz"
cd dist
sha256sum "$name.tar.gz" > "$name.tar.gz.sha256"
sha256sum -c "$name.tar.gz.sha256"

#!/usr/bin/env bash
# Package the same executable and notices as the portable Linux archive.
set -euo pipefail
umask 022
export LC_ALL=C SOURCE_DATE_EPOCH=0
bash tools/version.sh
version=${VERSION#v}
if [[ $VERSION == snapshot ]]; then version='0~snapshot'; fi
name="reddesk-$VERSION-linux-amd64"
deb="reddesk_${version}_amd64.deb"
(cd dist && sha256sum -c "$name.tar.gz.sha256")
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
root="$stage/root"
tar --no-same-owner -xzf "dist/$name.tar.gz" -C "$stage"
install -Dm755 "$stage/$name/reddesk" "$root/usr/bin/reddesk"
CGO_ENABLED=0 GOAMD64=v1 go build -p "${JOBS:-24}" -trimpath -buildvcs=false -ldflags="-s -w" -o "$stage/reddesk-update" ./cmd/reddesk-update
install -Dm755 "$stage/reddesk-update" "$root/usr/lib/reddesk/reddesk-update"
install -Dm644 packaging/debian/reddesk.desktop "$root/usr/share/applications/reddesk.desktop"
install -Dm644 packaging/debian/reddesk.svg "$root/usr/share/icons/hicolor/scalable/apps/reddesk.svg"
docs="$root/usr/share/doc/reddesk"
mkdir -p "$docs" "$root/DEBIAN"
cp -r "$stage/$name/licenses" "$docs/"
install -m644 "$stage/$name/README.md" "$docs/README.md"
cat > "$root/DEBIAN/control" <<CONTROL
Package: reddesk
Version: $version
Section: devel
Priority: optional
Architecture: amd64
Maintainer: RedDesk <75197029+pen-huo-long@users.noreply.github.com>
Homepage: https://github.com/pen-huo-long/reddesk
Installed-Size: $(find "$root/usr" -type f -printf "%s\n" | awk '{n+=int(($1+1023)/1024)} END{print n}')
Depends: apt, pkexec | policykit-1, libc6, ca-certificates, libxcb1, libxcb-render0, libxcb-randr0, libxcb-shape0, libxcb-xfixes0, libxcb-sync1, libxcb-xinput0, libxcursor1, libfontconfig1, libcairo2, libpango-1.0-0, libpangocairo-1.0-0, libpangoft2-1.0-0, librsvg2-common, hicolor-icon-theme
Recommends: fonts-noto-cjk, ffmpeg, libsecret-tools
Description: Desktop client for Redmine
 Browse issues and their history, search Wiki pages and save local filters.
CONTROL
(cd "$root" && find usr -type f -print0 | sort -z | xargs -0 md5sum > DEBIAN/md5sums)
dpkg-deb --root-owner-group -Zgzip -z9 --build "$root" "dist/$deb"
dpkg-deb --extract "dist/$deb" "$stage/check"
cmp "$stage/check/usr/bin/reddesk" "$stage/$name/reddesk"
cmp "$stage/check/usr/lib/reddesk/reddesk-update" "$stage/reddesk-update"
test "$(stat -c %a "$stage/check/usr/lib/reddesk/reddesk-update")" = 755
(cd dist && sha256sum "$deb" > "$deb.sha256" && sha256sum -c "$deb.sha256")

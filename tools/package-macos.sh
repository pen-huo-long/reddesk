#!/usr/bin/env bash
set -euo pipefail
bash tools/version.sh
[[ $(uname -s) == Darwin ]] || { echo 'Requires a macOS host' >&2; exit 1; }
export GOOS=darwin GOARCH="$(go env GOHOSTARCH)" CGO_ENABLED=1
export MACOSX_DEPLOYMENT_TARGET=12.0
case "$GOARCH" in
    arm64) cpu=arm64 ;;
    amd64) cpu=x86_64 ;;
    *) echo "Unsupported architecture: $GOARCH" >&2; exit 1 ;;
esac

stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
app="$stage/image/RedDesk.app"
resources="$app/Contents/Resources"
exe="$app/Contents/MacOS/RedDesk"
mkdir -p "$app/Contents/MacOS" "$resources/licenses" dist
go build -p "${JOBS:-24}" -trimpath -buildvcs=false \
    -ldflags="-s -w -X reddesk/internal/buildinfo.Version=$VERSION" \
    -o "$exe" ./cmd/reddesk
test "$(lipo -archs "$exe")" = "$cpu"

number=${VERSION#v}
if [[ $VERSION == snapshot ]]; then number=0.0.0; fi
cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
    <key>CFBundleIdentifier</key><string>com.github.pen-huo-long.reddesk</string>
    <key>CFBundleName</key><string>RedDesk</string>
    <key>CFBundleExecutable</key><string>RedDesk</string>
    <key>CFBundlePackageType</key><string>APPL</string>
    <key>CFBundleIconFile</key><string>RedDesk.icns</string>
    <key>CFBundleShortVersionString</key><string>$number</string>
    <key>CFBundleVersion</key><string>$number</string>
    <key>LSMinimumSystemVersion</key><string>$MACOSX_DEPLOYMENT_TARGET</string>
    <key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST
plutil -lint "$app/Contents/Info.plist"

icons="$stage/RedDesk.iconset"
mkdir "$icons"
for size in 16 32 128 256 512; do
    base="$icons/icon_${size}x${size}"
    rsvg-convert -w "$size" -o "$base.png" packaging/debian/reddesk.svg
    rsvg-convert -w "$((size * 2))" -o "$base@2x.png" packaging/debian/reddesk.svg
done
iconutil -c icns "$icons" -o "$resources/RedDesk.icns"

cp README.md "$resources/"
cp "$(go env GOROOT)/LICENSE" "$resources/licenses/Go-LICENSE"
go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' ./cmd/reddesk |
    sort -u | while read -r module dir; do
        [[ -n $module ]] || continue
        dest="$resources/licenses/$module"
        mkdir -p "$dest"
        cp "$dir/LICENSE" "$dest/"
        for file in NOTICE THIRD_PARTY_NOTICES.md; do
            if [[ -f $dir/$file ]]; then cp "$dir/$file" "$dest/"; fi
        done
    done

codesign --force --sign - --timestamp=none "$app"
codesign --verify --strict --verbose "$app"
test "$("$exe" -version)" = "RedDesk $VERSION"
ln -s /Applications "$stage/image/Applications"
dmg="reddesk-$VERSION-macos-$GOARCH.dmg"
hdiutil create -volname RedDesk -srcfolder "$stage/image" -format UDZO "$stage/$dmg"
hdiutil verify "$stage/$dmg"
mv "$stage/$dmg" "dist/$dmg"
(cd dist && shasum -a 256 "$dmg" > "$dmg.sha256")

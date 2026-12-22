#!/usr/bin/env bash
set -euo pipefail
bash tools/version.sh
[[ $VERSION != snapshot ]]
a_linux="reddesk-$VERSION-linux-amd64.tar.gz"
a_deb="reddesk_${VERSION#v}_amd64.deb"
a_win="reddesk-$VERSION-windows-amd64.zip"
rm -f dist/*.sha256 dist/*.sha256.sig
(
    cd dist
    test -f "$a_linux" && test -f "$a_deb" && test -f "$a_win"
    sha256sum "$a_linux" "$a_deb" "$a_win" > SHA256SUMS
    sha256sum -c SHA256SUMS
)
mode=${1:-}
case "$mode" in
  tag)
    openssl pkeyutl -sign -rawin -inkey "${SIGNING_KEY_FILE:?missing local key path}" \
      -in dist/SHA256SUMS -out dist/SHA256SUMS.sig
    openssl pkeyutl -verify -rawin -pubin -inkey internal/updater/release.pub \
      -in dist/SHA256SUMS -sigfile dist/SHA256SUMS.sig
    [[ -z $(git status --porcelain) ]] || { echo 'Commit changes before tagging' >&2; exit 1; }
    git tag -a "$VERSION" -m "RedDesk-SHA256SUMS-Ed25519: $(base64 -w0 dist/SHA256SUMS.sig)"
    ;;
  verify)
    git for-each-ref --format='%(contents)' "refs/tags/$VERSION" |
      sed -n 's/^RedDesk-SHA256SUMS-Ed25519: //p' | base64 -d > dist/SHA256SUMS.sig
    openssl pkeyutl -verify -rawin -pubin -inkey internal/updater/release.pub \
      -in dist/SHA256SUMS -sigfile dist/SHA256SUMS.sig
    ;;
  *) exit 2 ;;
esac

#!/usr/bin/env bash
set -euo pipefail
bash tools/version.sh
[[ $VERSION != snapshot ]]
signatures=()
check_asset() {
    local file="dist/$1" label=$2
    (cd dist && sha256sum -c "$1.sha256")
    case "$mode" in
      tag)
        openssl pkeyutl -sign -rawin -inkey "${SIGNING_KEY_FILE:?missing local key path}" \
          -in "$file.sha256" -out "$file.sha256.sig"
        signatures+=(-m "$label: $(base64 -w0 "$file.sha256.sig")")
        ;;
      verify)
        git for-each-ref --format='%(contents)' "refs/tags/$VERSION" |
          sed -n "s/^$label: //p" | base64 -d > "$file.sha256.sig"
        ;;
      *) exit 2 ;;
    esac
    openssl pkeyutl -verify -rawin -pubin -inkey internal/updater/release.pub \
      -in "$file.sha256" -sigfile "$file.sha256.sig"
}
mode=${1:-}
check_asset "reddesk-$VERSION-linux-amd64.tar.gz" RedDesk-Ed25519
check_asset "reddesk_${VERSION#v}_amd64.deb" RedDesk-Deb-Ed25519
if [[ $mode == tag ]]; then
    [[ -z $(git status --porcelain) ]] || { echo 'Commit changes before tagging' >&2; exit 1; }
    git tag -a "$VERSION" "${signatures[@]}"
fi

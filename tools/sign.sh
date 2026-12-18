#!/usr/bin/env bash
set -euo pipefail
bash tools/version.sh
[[ $VERSION != snapshot ]]
file="dist/reddesk-$VERSION-linux-amd64.tar.gz"
(cd dist && sha256sum -c "${file#dist/}.sha256")
case "${1:-}" in
  tag)
    # Only the detached signature is stored in the annotated tag.
    openssl pkeyutl -sign -rawin -inkey "${SIGNING_KEY_FILE:?missing local key path}" \
      -in "$file.sha256" -out "$file.sha256.sig"
    ;;
  verify)
    git for-each-ref --format='%(contents:subject)' "refs/tags/$VERSION" |
      sed -n 's/^RedDesk-Ed25519: //p' | base64 -d > "$file.sha256.sig"
    ;;
  *) exit 2 ;;
esac
openssl pkeyutl -verify -rawin -pubin -inkey internal/updater/release.pub \
  -in "$file.sha256" -sigfile "$file.sha256.sig"
if [[ $1 == tag ]]; then
    [[ -z $(git status --porcelain) ]] || { echo 'Commit changes before tagging' >&2; exit 1; }
    git tag -a "$VERSION" -m "RedDesk-Ed25519: $(base64 -w0 "$file.sha256.sig")"
fi

#!/usr/bin/env bash
set -eu
part='(0|[1-9][0-9]{0,8})'
if [[ $VERSION != snapshot && ! $VERSION =~ ^v$part\.$part\.$part$ ]]; then
    echo 'VERSION must be snapshot or vMAJOR.MINOR.PATCH' >&2
    exit 1
fi

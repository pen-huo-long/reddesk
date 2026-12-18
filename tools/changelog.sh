#!/usr/bin/env bash
set -euo pipefail

ver="${1:-${VERSION:-}}"
if [[ -z $ver ]]; then
    echo "usage: $0 vX.Y.Z" >&2
    exit 1
fi

changelog_file="${CHANGELOG_FILE:-CHANGELOG.md}"
if [[ ! -f $changelog_file ]]; then
    echo "missing $changelog_file" >&2
    exit 1
fi

notes=$(awk -v ver="$ver" '
    $0 ~ "^## \\[" ver "\\]" {
        in_section = 1
        next
    }
    in_section && $0 ~ "^## \\[" {
        exit
    }
    in_section {
        lines[++n] = $0
    }
    END {
        if (!in_section) {
            exit 2
        }
        start = 1
        while (start <= n && lines[start] ~ /^[[:space:]]*$/) start++
        end = n
        while (end >= start && lines[end] ~ /^[[:space:]]*$/) end--
        for (i = start; i <= end; i++) {
            print lines[i]
        }
    }
' "$changelog_file") || {
    echo "version $ver section not found in $changelog_file" >&2
    exit 1
}

if [[ -z ${notes//[[:space:]]/} ]]; then
    echo "version $ver section is empty in $changelog_file" >&2
    exit 1
fi

printf '%s\n' "$notes"

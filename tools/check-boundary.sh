#!/usr/bin/env bash
set -euo pipefail
files=$(mktemp)
trap 'rm -f "$files"' EXIT
if [[ -e .git ]]; then
    git ls-files -z --cached --others --exclude-standard > "$files"
else
    find . -type f -printf '%P\0' -o -type l -printf '%P\0' > "$files"
fi
while IFS= read -r -d '' file; do
    if [[ -L $file ]]; then
        echo "Symlink in source tree: $file" >&2
        exit 1
    fi
    case "$file" in
        .env.example) ;;
        local/*|artifacts/*|design/*|prototypes/*|handoff/*|references/*|.env*|*/.env*|*.key|*.pem|*.p12|*.sqlite*|*.db|*.db-*|*.log|go.work|go.work.sum)
            echo "Private file in source tree: $file" >&2
            exit 1 ;;
    esac
done < "$files"
go list -deps ./internal/workbench > "$files"
if grep -E '^(github.com/vivaui/|reddesk/internal/ui)' "$files"; then
    echo 'Workbench must stay UI-independent' >&2
    exit 1
fi
go list -deps ./cmd/reddesk > "$files"
if grep -E '^(net/http/httptest|reddesk/tools/|github.com/vivaui/viva/headless(/|$))' "$files"; then
    echo 'Development dependency in release' >&2
    exit 1
fi

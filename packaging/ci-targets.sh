#!/bin/sh
set -eu

# Compare the full push or the PR merge against its base. On first pushes,
# manual runs and unavailable commits, run everything.
changed() {
    if [ -n "${BASE:-}" ] && git cat-file -e "$BASE^{commit}" 2>/dev/null &&
        git diff --quiet --no-renames "$BASE" HEAD -- . \
            ':(exclude)docs/' ':(exclude)README.md' ':(exclude)AGENTS.md' \
            ":(exclude)$1"; then
        echo false
    else
        echo true
    fi
}

echo "desktop=$(changed packages/mobile/android/)"
echo "android=$(changed cmd/dense-notes/)"

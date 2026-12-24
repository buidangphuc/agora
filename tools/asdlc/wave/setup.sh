#!/usr/bin/env bash
set -euo pipefail
if [ $# -eq 0 ]; then
  echo "usage: [SRC=<checkout with dependencies>] setup.sh <worktree>..." >&2
  exit 2
fi
SRC=${SRC:-$(git worktree list --porcelain | sed -n '1s/^worktree //p')}
for need in e2e/.venv node_modules packages/go/gen; do
  if [ ! -d "$SRC/$need" ]; then
    echo "$SRC has no $need: set SRC to a checkout of the current layout with its dependencies installed" >&2
    exit 2
  fi
done
VENV=$(cd "$SRC/e2e/.venv" && pwd -P)
contract() {
  if [ -n "$(git -C "$1" status --porcelain -- contracts)" ]; then echo dirty; return; fi
  git -C "$1" rev-parse "HEAD:contracts"
}

for arg in "$@"; do
  WT=$(cd "$arg" && pwd -P)
  [ -e "$WT/e2e/.venv" ] || ln -s "$VENV" "$WT/e2e/.venv"

  want=$(contract "$WT")
  if [ "$want" != dirty ] && [ "$(cat "$SRC/packages/go/gen/.contract" 2>/dev/null)" = "$want" ]; then
    mkdir -p "$WT/packages/go/gen"
    cp -cR "$SRC/packages/go/gen/." "$WT/packages/go/gen/"
  else
    echo "the Go stubs of $SRC are not known to match the contract of $WT: generating them"
    make -C "$WT" proto
    echo "$want" > "$WT/packages/go/gen/.contract"
  fi

  if [ ! -d "$WT/node_modules" ]; then
    if cmp -s "$SRC/package-lock.json" "$WT/package-lock.json"; then
      (cd "$SRC" && find . -maxdepth 5 -name node_modules -type d -prune) | while read -r dir; do
        [ -d "$WT/$(dirname "$dir")" ] || continue
        [ -d "$WT/$dir" ] || cp -cR "$SRC/$dir" "$WT/$dir"
      done
    else
      (cd "$WT" && npm ci --ignore-scripts --no-audit --no-fund --prefer-offline)
    fi
  fi
  (cd "$WT" && npm run -s proto -w buyer)
  echo "ready $WT $(git -C "$WT" branch --show-current) dirty=$(git -C "$WT" status --short | wc -l | tr -d ' ')"
done

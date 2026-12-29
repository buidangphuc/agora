#!/usr/bin/env bash
set -euo pipefail
cd "${1:-.}"
WT="$(git rev-parse --show-toplevel)"
cd "${WT}"

clone() { cp -cR "$1" "$2" 2>/dev/null || cp -R "$1" "$2"; }
checkouts() { git worktree list --porcelain | sed -n 's/^worktree //p' | grep -vxF "${WT}" || true; }

stubs_from() {
  local want source
  want="$(git rev-parse HEAD:contracts)"
  while read -r source; do
    if [ "$(cat "${source}/packages/go/gen/.contract" 2>/dev/null)" = "${want}" ]; then
      echo "${source}"
      return
    fi
  done < <(checkouts)
}

modules_from() {
  local source
  while read -r source; do
    if [ -d "${source}/node_modules" ] && cmp -s "${source}/package-lock.json" package-lock.json; then
      echo "${source}"
      return
    fi
  done < <(checkouts)
}

if [ ! -d node_modules ]; then
  source="$(modules_from)"
  if [ -n "${source}" ]; then
    (cd "${source}" && find . -maxdepth 5 -name node_modules -type d -prune) | while read -r dir; do
      if [ -d "$(dirname "${dir}")" ] && [ ! -e "${dir}" ]; then clone "${source}/${dir}" "${dir}"; fi
    done
  else
    npm ci --ignore-scripts --no-audit --no-fund --prefer-offline
  fi
fi

if [ ! -d packages/go/gen ]; then
  source="$(stubs_from)"
  if [ -n "${source}" ]; then
    mkdir -p packages/go/gen
    clone "${source}/packages/go/gen/." packages/go/gen/
    make -s proto-web
  else
    make -s proto
  fi
fi

[ -e e2e/.venv ] || uv sync -q --frozen --all-extras --project e2e
echo "ready ${WT}"

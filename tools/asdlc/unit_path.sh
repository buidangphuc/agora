#!/usr/bin/env bash
# Directory of a unit or shared path of units.yaml, for scripts that run before a Python with PyYAML is known.
#   unit_path.sh <id> [root]     id: map key, final id (target_id) or shared id. Exit 1 when the map has none.
set -euo pipefail
root="${2:-$(cd "$(dirname "$0")/../.." && pwd)}"
[ -f "$root/units.yaml" ] || { echo "unit_path: no units.yaml in $root" >&2; exit 1; }
found="$(awk -v want="$1" '
  /^[^ ]/ { listed = ($1 == "units:" || $1 == "shared:") }
  !listed { next }
  /^  [^ ]/ { key = $1; sub(/:$/, "", key); keys[++n] = key }
  /^    path:/ { path[key] = $2 }
  /^    target_id:/ { target[key] = $2 }
  /^    merge: true/ { merged[key] = 1 }
  END {
    if (want in path) { print path[want]; exit }
    for (i = 1; i <= n; i++) if (target[keys[i]] == want && !merged[keys[i]]) { print path[keys[i]]; exit }
  }
' "$root/units.yaml")"
[ -n "$found" ] || { echo "unit_path: units.yaml has no $1" >&2; exit 1; }
printf '%s\n' "$found"

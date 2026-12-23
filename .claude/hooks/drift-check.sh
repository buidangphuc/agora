#!/usr/bin/env bash
# PostToolUse(Edit|Write): when a coherence-anchor file changes (compose, the
# AGENTS.md port table, the unit map, a .proto, or a buf.gen.yaml), run repo_doctor and speak
# ONLY if it finds drift. Silent when clean, so it never nags. Advisory, never
# blocks the edit: ❌ (runtime-breaking) → stderr + exit 2 (Claude sees + acts);
# ⚠️ (doc/wiring drift) → stdout + exit 0. No PyYAML → stderr + exit 1,
# a notice for the user: the check is off.
set -uo pipefail

payload="$(cat)"
f="$(printf '%s' "$payload" | jq -r '.tool_input.file_path // empty' 2>/dev/null)"
[ -z "$f" ] && exit 0

case "$f" in
  *infra/compose/services.yaml|*/AGENTS.md|*/units.yaml|*.proto|*buf.gen.yaml) ;;
  *) exit 0 ;;
esac

root="${CLAUDE_PROJECT_DIR:-.}"
py="$root/$(bash "$root/tools/asdlc/unit_path.sh" e2e "$root" 2>/dev/null)/.venv/bin/python"
[ -x "$py" ] || py=python3
"$py" -c 'import yaml' 2>/dev/null || {
  printf 'repo-doctor did not run after editing %s: %s has no PyYAML. Create e2e/.venv: make -C e2e install\n' "$f" "$py" >&2
  exit 1
}
out="$(cd "$root" && "$py" tools/asdlc/repo_doctor.py --root . 2>/dev/null)" || true

if printf '%s\n' "$out" | grep -q '❌'; then
  printf 'repo-doctor found drift after editing %s:\n%s\n' "$f" "$out" >&2
  exit 2
elif printf '%s\n' "$out" | grep -q '⚠️'; then
  printf 'repo-doctor (advisory) after editing %s:\n%s\n' "$f" "$out"
fi
exit 0

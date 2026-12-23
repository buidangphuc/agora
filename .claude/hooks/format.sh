#!/usr/bin/env bash
# PostToolUse(Edit|Write) auto-format. Self-activating and non-fatal:
# each formatter runs only if it is on PATH, so this no-ops cleanly when the
# Go toolchain / ruff are absent (e.g. formatting done inside Docker).
set -uo pipefail

payload="$(cat)"
f="$(printf '%s' "$payload" | jq -r '.tool_input.file_path // empty' 2>/dev/null)"
[ -z "$f" ] && exit 0
[ -f "$f" ] || exit 0

case "$f" in
  *.go)
    command -v gofmt    >/dev/null 2>&1 && gofmt -w "$f"    || true
    command -v goimports >/dev/null 2>&1 && goimports -w "$f" || true
    ;;
  *.py)
    command -v ruff >/dev/null 2>&1 && ruff format "$f" >/dev/null 2>&1 || true
    ;;
esac
exit 0

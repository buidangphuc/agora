#!/usr/bin/env bash
set -uo pipefail
if [ $# -lt 2 ]; then
  echo "usage: [LOG_DIR=<dir>] [WORKERS=6] e2e.sh <worktree> <env id> [parallel|overlays|destructive]..." >&2
  exit 2
fi
cd "$1" || exit 2
ENV_ID=$2
shift 2
[ $# -gt 0 ] || set -- parallel overlays destructive
LOG_DIR=${LOG_DIR:-$(mktemp -d "${TMPDIR:-/tmp}/agora-e2e.XXXXXX")}
mkdir -p "$LOG_DIR"

STEPS=tests/e2e/step_definitions
OVERLAYS=$(grep -rhoE '@overlay_[a-z0-9_]+' e2e/tests --include='*.feature' | sort -u | sed 's/^@//' | paste -sd'|' - | sed 's/|/ or /g')
if [ -z "$OVERLAYS" ]; then
  echo "no @overlay_ tag found under e2e/tests" >&2
  exit 2
fi
LEFT_OUT="not langfuse and not needs_langfuse"
SLOW=(--ignore tests/e2e/static/test_pft_deploy.py)
runner() { e2e/.venv/bin/python tools/devenv/agora_env.py e2e "$@"; }

failed=0
for part in "$@"; do
  log="$LOG_DIR/$part.log"
  case "$part" in
    parallel)
      runner "$ENV_ID" -- tests/e2e "${SLOW[@]}" -n "${WORKERS:-6}" --dist loadfile \
        -m "not destructive and $LEFT_OUT and not ($OVERLAYS)" --junitxml="$LOG_DIR/$part.xml" > "$log" 2>&1 ;;
    overlays)
      runner --with-overlays "$ENV_ID" "$STEPS" -m "($OVERLAYS) and not langfuse and not needs_langfuse" > "$log" 2>&1 ;;
    destructive)
      runner "$ENV_ID" -- "$STEPS" -m "destructive and $LEFT_OUT and not ($OVERLAYS)" --junitxml="$LOG_DIR/$part.xml" > "$log" 2>&1 ;;
    *)
      echo "unknown part: $part" >&2
      exit 2 ;;
  esac
  rc=$?
  if [ "$part" = overlays ] && [ $rc -eq 5 ]; then
    echo "overlays: nothing to run $log"
    continue
  fi
  [ $rc -eq 0 ] || failed=1
  echo "$part rc=$rc $(grep -E '(passed|failed|error).* in ' "$log" | tr '\n' ';') $log"
  grep -hE '^(FAILED|ERROR)' "$log" | cut -c1-240
done
echo "left out: scenarios marked langfuse or needs_langfuse, and test_pft_deploy.py"
exit $failed

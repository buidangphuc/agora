#!/usr/bin/env bash
set -uo pipefail
if [ $# -lt 2 ]; then
  echo "usage: [LOG_DIR=<dir>] [WORKERS=6] e2e.sh <worktree> <env id> [parallel|destructive|ops]..." >&2
  exit 2
fi
cd "$1" || exit 2
ENV_ID=$2
shift 2
[ $# -gt 0 ] || set -- parallel destructive
LOG_DIR=${LOG_DIR:-$(mktemp -d "${TMPDIR:-/tmp}/agora-e2e.XXXXXX")}
mkdir -p "$LOG_DIR"

STEPS=tests/e2e/step_definitions
runner() { e2e/.venv/bin/python tools/devenv/agora_env.py e2e "$@"; }

failed=0
for part in "$@"; do
  log="$LOG_DIR/$part.log"
  case "$part" in
    parallel)
      runner "$ENV_ID" -- tests/e2e -n "${WORKERS:-6}" --dist loadfile \
        -m "not destructive and not ops" --junitxml="$LOG_DIR/$part.xml" > "$log" 2>&1 ;;
    destructive)
      runner "$ENV_ID" -- "$STEPS" -m "destructive and not ops" --junitxml="$LOG_DIR/$part.xml" > "$log" 2>&1 ;;
    ops)
      runner --with-overlays "$ENV_ID" "$STEPS" -m ops > "$log" 2>&1 ;;
    *)
      echo "unknown part: $part" >&2
      exit 2 ;;
  esac
  rc=$?
  if [ $rc -eq 5 ] && [ "$part" = destructive ]; then
    echo "$part: nothing to run $log"
    continue
  fi
  [ $rc -eq 0 ] || failed=1
  echo "$part rc=$rc $(grep -E '(passed|failed|error).* in ' "$log" | tr '\n' ';') $log"
  grep -hE '^(FAILED|ERROR)' "$log" | cut -c1-240
done
echo "left out of the default parts: the operations suite (part ops)"
exit $failed

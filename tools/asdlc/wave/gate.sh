#!/usr/bin/env bash
set -uo pipefail
if [ $# -lt 2 ]; then
  echo "usage: [BASE=origin/main] [LOG_DIR=<dir>] gate.sh <worktree> <ci_local job>..." >&2
  exit 2
fi
LOCK=$(cd "$(dirname "$0")" && pwd)/buildlock.sh
WT=$(cd "$1" && pwd) || exit 2
shift
cd "$WT" || exit 2
if [ ! -x e2e/.venv/bin/python ]; then
  echo "$WT has no e2e/.venv: run setup.sh first" >&2
  exit 2
fi
LOG_DIR=${LOG_DIR:-$(mktemp -d "${TMPDIR:-/tmp}/agora-gate.XXXXXX")}
mkdir -p "$LOG_DIR"
export BASE=${BASE:-origin/main} PATH="$WT/e2e/.venv/bin:$PATH"
if [ -z "${DOCKER_HOST:-}" ]; then
  DOCKER_HOST=$(docker context inspect --format '{{.Endpoints.docker.Host}}') || exit 2
  export DOCKER_HOST
fi
export TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE=/var/run/docker.sock GO_SDK_REQUIRE_DOCKER=1
unset PYSPARK_PYTHON PYSPARK_DRIVER_PYTHON

case " $* " in
  *" tdd "*)
    if ! git diff --quiet "$BASE...HEAD" -- contexts/ai/recsys contexts/ai/featurestore; then
      (cd contexts/ai/recsys && uv sync -q --frozen --all-extras --python 3.11) || exit 2
      (cd contexts/ai/featurestore && uv sync -q --frozen --all-extras --python 3.12) || exit 2
    fi ;;
esac

run_job() {
  if [ "$1" = tdd ] && [ -x contexts/ai/recsys/.venv/bin/python ]; then
    export PYSPARK_PYTHON="$WT/contexts/ai/recsys/.venv/bin/python"
    export PYSPARK_DRIVER_PYTHON="$PYSPARK_PYTHON"
  fi
  case "$1" in
    specs|features|repo|proto) tools/asdlc/ci_local.sh "$1" ;;
    *) "$LOCK" tools/asdlc/ci_local.sh "$1" ;;
  esac > "$LOG_DIR/$1.log" 2>&1
}

jobs_run=("$@")
pids=()
for job in "${jobs_run[@]}"; do
  run_job "$job" &
  pids+=("$!")
done
failed=0
for i in "${!pids[@]}"; do
  job=${jobs_run[$i]}
  if wait "${pids[$i]}"; then rc=0; else rc=$?; failed=1; fi
  echo "$job rc=$rc $(sed -n '/^---- summary/,$p' "$LOG_DIR/$job.log" | sed 1d | tr -s ' ' | tr '\n' ';') $LOG_DIR/$job.log"
done
echo "commit $(git rev-parse --short HEAD) dirty=$(git status --short | wc -l | tr -d ' ')"
exit $failed

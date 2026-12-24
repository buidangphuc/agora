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

prepare_python() {
  local id=$1 path=$2 args
  local -a watched=("$path")
  case "$id" in
    recsys) args="--python 3.11 --all-extras"; watched+=(contexts/ai/featurestore) ;;
    featurestore) args="--python 3.12 --all-extras"; watched+=(contexts/ai/recsys) ;;
    modelserve|langfuse-setup) args="--python 3.12 --all-extras" ;;
    modelregistry) args="--python 3.10 --all-extras" ;;
    forecast) args="--python 3.12 --extra dev" ;;
    finetune) args="--python 3.11 --extra dev --extra cpu" ;;
    ai) args="--python 3.12 --dev --all-extras" ;;
    *) echo "gate.sh does not know the Python environment of $id" >&2; return 1 ;;
  esac
  git diff --quiet "$BASE...HEAD" -- "${watched[@]}" && return 0
  (cd "$path" && uv sync -q --frozen $args)
}

case " $* " in
  *" tdd "*)
    units=$(python tools/asdlc/units.py --list --kind python) || exit 2
    registry=$(python tools/asdlc/units.py --path modelregistry) || exit 2
    while read -r id path <&3; do
      prepare_python "$id" "$path" || exit 2
    done 3<<< "$units
modelregistry $registry" ;;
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

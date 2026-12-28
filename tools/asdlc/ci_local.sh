#!/usr/bin/env bash
# The gate: every check of a change, on this machine. There is no hosted CI. Job list: docs/asdlc/ci.md.
#   ci_local.sh [--docker-tools] [job...]      jobs: specs features repo proto tests-asdlc tdd security go python web
#   go, python and web run the suites of the units of units.yaml that changed vs BASE, one after another;
#   a change to docs only (README, AGENTS, CLAUDE, CHANGELOG, .md under docs/ and FEATURES.yaml) selects no unit.
#   UNITS="order search" names units instead (map key, final id or shared id), UNITS=all takes every one;
#   a named unit that no selected job tests is a FAIL. --docker-tools also builds the web and finetune images.
# Default: all jobs except mutation and security-review, which are advisory and never fail the gate.
# env: BASE (default origin/main; PR base ref, an unknown ref fails), ALLOW_DIRTY=1 (let the tdd job ignore uncommitted changes). --docker-tools runs gitleaks/trivy/semgrep via official images.
set -uo pipefail
ROOT=$(git rev-parse --show-toplevel) || exit 2
cd "$ROOT"
BASE="${BASE:-origin/main}"
DOCKER_TOOLS=0
JOBS=()
for a in "$@"; do
  case "$a" in
    --docker-tools) DOCKER_TOOLS=1 ;;
    -h|--help) sed -n 2,9p "$0"; exit 0 ;;
    *) JOBS+=("$a") ;;
  esac
done
[ ${#JOBS[@]} -eq 0 ] && JOBS=(specs features repo proto tests-asdlc tdd security go python web)

git rev-parse --verify -q "$BASE^{commit}" >/dev/null || { echo "unknown base ref: $BASE" >&2; exit 2; }

PY=python3
[ -x e2e/.venv/bin/python ] && PY="$ROOT/e2e/.venv/bin/python"
BASE_SHA=$(git merge-base "$BASE" HEAD 2>/dev/null || echo "$BASE")

names=(); results=()
have() { command -v "$1" >/dev/null 2>&1; }
record() { names+=("$1"); results+=("$2"); }
# run_job name cmd... : runs in a subshell, records PASS/FAIL
run_job() {
  local name="$1"; shift
  echo "=== $name"
  ( set -e; "$@" ); local rc=$?   # plain statement: set -e stays active inside the subshell
  if [ $rc -eq 0 ]; then record "$name" PASS; else record "$name" FAIL; fi
}
skip() { echo "SKIP $1: $2"; record "$1" "SKIP ($2)"; }

changed() { git diff --name-only "$BASE_SHA" 2>/dev/null; git ls-files --others --exclude-standard; }
DOCS_RE='(^|/)(README|AGENTS|CLAUDE|CHANGELOG)\.md$|(^|/)docs/.*\.md$|(^|/)FEATURES\.yaml$'
changed_units() { changed | sort -u | { grep -vE "$DOCS_RE" || true; }; }

job_specs() {
  # strict spec_sync only for finished and archived changes
  PY="$PY" INCLUDE_UNTRACKED=1 bash tools/asdlc/spec_job.sh "$BASE_SHA"
}
job_features() { make -C e2e features-check; }
job_repo() {
  $PY tools/asdlc/units.py --check
  $PY tools/asdlc/repo_doctor.py
  $PY tools/devenv/pipeline.py check
  $PY tools/asdlc/spec_proofs.py
  $PY tools/asdlc/sql_check.py --base "$BASE_SHA"
  local d
  for d in $(changed | sed -n 's#^\(plans/[^_/][^/]*/\).*#\1#p' | sort -u); do
    [ -f "$d/slices.yaml" ] || continue
    $PY tools/asdlc/validate_plan.py "$d"
  done
  $PY tools/asdlc/asdlc_config.py --check
  $PY -m pytest -q "$($PY tools/asdlc/units.py --path gitops)/tests"
}
job_proto() {
  local dir=contracts base_dir
  base_dir=$(dirname "$(git ls-tree -r --name-only "$BASE_SHA" | grep -E '(^|/)buf\.yaml$' | head -1)")
  buf lint "$dir" \
    && git archive --format=tar "$BASE_SHA" "$base_dir" | buf breaking "$dir" --against "-#format=tar,subdir=$base_dir"
}
job_tests_asdlc() {
  local workers=()
  if $PY -c 'import xdist' 2>/dev/null; then workers=(-n "${TEST_WORKERS:-6}"); fi
  $PY -m pytest -q ${workers[@]+"${workers[@]}"} --ignore-glob="*/fixtures/*" tools/asdlc/tests e2e/scripts/tests tools/seed/tests infra/observability/tests
  bash .claude/hooks/tests/test_guard_tests.sh
  bash tools/asdlc/tests/test_red_first.sh
}
job_tdd() {
  # a dirty tree is refused (uncommitted tests/code are not in base..HEAD); ALLOW_DIRTY=1 to override locally
  bash tools/asdlc/red_first.sh --base "$BASE_SHA" ${ALLOW_DIRTY:+--allow-dirty}
  $PY tools/asdlc/no_self_mock.py --base "$BASE"
}
job_security() {
  if [ "$DOCKER_TOOLS" -ne 1 ]; then
    for t in gitleaks trivy semgrep; do
      if have "$t"; then echo "have $t"; else echo "SKIP $t: not installed (use --docker-tools)"; fi
    done
  fi
  local rc=0
  if have gitleaks; then gitleaks detect --source . --config .gitleaks.toml --no-banner || rc=1
  elif [ "$DOCKER_TOOLS" -eq 1 ] && have docker; then
    docker run --rm -v "$ROOT:/repo" ghcr.io/gitleaks/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f detect --source /repo --config /repo/.gitleaks.toml --no-banner || rc=1
  fi
  if have trivy; then trivy fs --severity HIGH,CRITICAL --ignore-unfixed --ignorefile .trivyignore.yaml --exit-code 1 . || rc=1
  elif [ "$DOCKER_TOOLS" -eq 1 ] && have docker; then
    docker run --rm -v "$ROOT:/repo" aquasec/trivy:latest@sha256:8f6bb947dbc528902e11f2f5be52f7b519f6a39d5d148f41166f2040499768fb fs --severity HIGH,CRITICAL --ignore-unfixed --ignorefile /repo/.trivyignore.yaml --exit-code 1 /repo || rc=1
  fi
  # semgrep is advisory: its rule pack has no clean baseline yet
  if have semgrep; then semgrep scan --config p/default --metrics=off || echo "semgrep: findings (advisory)"
  elif [ "$DOCKER_TOOLS" -eq 1 ] && have docker; then
    docker run --rm -v "$ROOT:/src" semgrep/semgrep:latest@sha256:6e1b04340e60e910fbb4ddbf3c857ab0918f064417ad5ac530014ccb3cf8c8f1 semgrep scan --config p/default --metrics=off || echo "semgrep: findings (advisory)"
  fi
  return $rc
}

UNITS_RUN=$(mktemp "${TMPDIR:-/tmp}/ci-units.XXXXXX")
trap 'rm "$UNITS_RUN"' EXIT
run_unit_job() { # run_unit_job name cmd : SKIP when the job tested no unit
  local before
  before=$(wc -l < "$UNITS_RUN")
  run_job "$1" "$2"
  if [ "${results[${#results[@]}-1]}" = PASS ] && [ "$(wc -l < "$UNITS_RUN")" -eq "$before" ]; then
    results[${#results[@]}-1]="SKIP (no unit selected)"
  fi
}
named_units() { [ "${UNITS:-changed}" != all ] && [ "${UNITS:-changed}" != changed ]; }
wanted_paths() {
  local wanted
  for wanted in $UNITS; do $PY tools/asdlc/units.py --path "$wanted" || return 1; done
}
# units_of KIND... : `<final id> <path>` of the units to test, from the map
units_of() {
  local k args=() id path wanted
  for k in "$@"; do args+=(--kind "$k"); done
  case "${UNITS:-changed}" in
    all) $PY tools/asdlc/units.py --list "${args[@]}" ;;
    changed) changed_units | $PY tools/asdlc/units.py --affected "${args[@]}" ;;
    *) wanted=$(wanted_paths) || return 1
       $PY tools/asdlc/units.py --list "${args[@]}" | while read -r id path; do
         if grep -qxF "$path" <<< "$wanted"; then echo "$id $path"; fi
       done ;;
  esac
}
shared_selected() { # shared_selected ID [FILE...] : a shared path of the map is named, it or a FILE changed, or UNITS=all
  local path wanted files
  path=$($PY tools/asdlc/units.py --path "$1") || exit 1
  shift
  case "${UNITS:-changed}" in
    all) return 0 ;;
    changed) files=$(changed_units)
       grep -q "^$path/" <<< "$files" || { [ $# -gt 0 ] && grep -qxF "$(printf '%s\n' "$@")" <<< "$files"; } ;;
    *) wanted=$(wanted_paths) || exit 1
       grep -qxF "$path" <<< "$wanted" ;;
  esac
}
# check_unit FUNCTION ID PATH : a plain statement, so set -e stays active in the subshell; a failure sets UNIT_RC
UNIT_RC=0
check_unit() {
  local rc
  echo "--- $2 ($3)"
  echo "$3" >> "$UNITS_RUN"
  set +e
  ( set -e; "$1" "$2" "$3" )
  rc=$?
  set -e
  if [ $rc -eq 0 ]; then echo "--- $2: PASS"; else echo "--- $2: FAIL"; UNIT_RC=1; fi
}
each_unit() { # each_unit FUNCTION KIND... : one unit after another; every unit runs
  local check="$1" list id path
  shift
  list=$(units_of "$@")
  [ -n "$list" ] || { echo "no $* unit selected (UNITS=${UNITS:-changed}, base $BASE)"; return 0; }
  while read -r id path <&3; do check_unit "$check" "$id" "$path"; done 3<<< "$list"
}
go_stubs() { # local plugins, because unauthenticated BSR plugins are rate-limited
  local template
  cd "$ROOT/$($PY "$ROOT/tools/asdlc/units.py" --path proto)"
  [ -f buf.gen.yaml ] || return 0
  template=$(mktemp -d "${TMPDIR:-/tmp}/ci-buf.XXXXXX")
  sed -E -e 's#remote: buf.build/protocolbuffers/go([: ].*)?$#local: protoc-gen-go#' \
    -e 's#remote: buf.build/grpc/go([: ].*)?$#local: protoc-gen-go-grpc#' \
    -e 's#remote: buf.build/connectrpc/go([: ].*)?$#local: protoc-gen-connect-go#' buf.gen.yaml > "$template/buf.gen.yaml"
  PATH="$HOME/go/bin:$PATH" buf generate --template "$template/buf.gen.yaml"
  rm -r "$template"
}
check_go() {
  local unformatted
  cd "$2"
  ( go_stubs )
  unformatted=$(git ls-files -z '*.go' | xargs -0 gofmt -l)
  [ -z "$unformatted" ] || { echo "gofmt: $unformatted"; return 1; }
  go vet ./...
  if [ -z "${OPENSEARCH_TEST_URL:-}" ] && git grep -q OPENSEARCH_TEST_URL -- '*_test.go'; then
    echo "SKIP real OpenSearch tests of $1: OPENSEARCH_TEST_URL is not set"
  fi
  go test -race -timeout 20m -p 2 ./...
}
check_contract_scans() {
  ( go_stubs )
  cd "$2"
  go test .
}
scanned_code_changed() {
  [ "${UNITS:-changed}" = changed ] &&
    grep -qE '^(contexts|edge)/.*\.(go|py)$' <<< "$(changed_units | { grep -vE '_test\.go$|/tests/.*\.py$' || true; })"
}
check_contracts() {
  ( cd "$2"; buf generate --template buf.gen.languages.yaml )
  check_go "$1" "$2"
}
job_go() {
  local compose
  if [ -z "${DOCKER_HOST:-}" ] && have docker; then
    DOCKER_HOST=$(docker context inspect --format '{{.Endpoints.docker.Host}}'); export DOCKER_HOST
  fi
  export TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE=/var/run/docker.sock GO_SDK_REQUIRE_DOCKER=1
  compose=$($PY tools/asdlc/units.py --path compose)
  if shared_selected go-sdk go.mod go.sum "$compose/postgres-init/10-create-service-databases.sh"; then check_unit check_go go-sdk "$($PY tools/asdlc/units.py --path go-sdk)"; fi
  if shared_selected contracts; then check_unit check_contracts contracts "$($PY tools/asdlc/units.py --path contracts)"
  elif scanned_code_changed; then check_unit check_contract_scans contracts "$($PY tools/asdlc/units.py --path contracts)"; fi
  each_unit check_go go
  return $UNIT_RC
}
py_env() { # py_env VERSION [ARGS...] : a throwaway venv first on PATH, filled from uv.lock with `uv sync --frozen ARGS`
  local version="$1"
  shift
  VENV_DIR=$(mktemp -d "${TMPDIR:-/tmp}/ci-venv.XXXXXX")
  trap 'rm -r "$VENV_DIR"' EXIT
  export UV_PYTHON="$version" UV_PROJECT_ENVIRONMENT="$VENV_DIR" PATH="$VENV_DIR/bin:$PATH"
  uv venv -q --allow-existing "$VENV_DIR"
  uv sync -q --frozen "$@"
}
real_redis_tests() { # against REAL_REDIS_URL, else a throwaway container
  if [ -z "${REAL_REDIS_URL:-}" ]; then
    have docker || { echo "SKIP real Redis tests: REAL_REDIS_URL is not set and docker is missing"; return 0; }
    REDIS_ID=$(docker run -d --rm -p 127.0.0.1::6379 redis:7.4.11-alpine@sha256:d9436322172a5b482c187bf1f363d3c4fea086fcca6b9c8a94de8f0f39ed3193)
    trap 'docker stop "$REDIS_ID" >/dev/null 2>&1 || true' EXIT
    local tries=0
    until docker exec "$REDIS_ID" redis-cli ping >/dev/null 2>&1; do
      tries=$((tries + 1))
      [ "$tries" -lt 50 ] || { echo "the throwaway Redis did not answer after $tries pings"; return 1; }
      sleep 0.2
    done
    REAL_REDIS_URL="redis://$(docker port "$REDIS_ID" 6379/tcp | head -1)/15"
    export REAL_REDIS_URL
  fi
  uv run --all-extras pytest -q -p tests.plugins.real_redis tests/unit/modules/test_rate_limit.py tests/unit/modules/test_quota.py
}
check_python() {
  cd "$2"
  case "$1" in
    ai)
      uv sync -q --frozen --dev --all-extras
      uv run --all-extras python -m scripts.gen_proto
      uv run ruff format --check app tests scripts
      uv run ruff check app tests scripts
      uv run --all-extras pyright --project pyproject.toml
      uv run --all-extras python -m scripts.check_env_example
      uv run --all-extras pytest -q --cov=app --cov-report=term-missing --cov-fail-under=80
      ( real_redis_tests )
      make eval UV_RUN="uv run --env-file .env.example --all-extras"
      py_env 3.12 --no-dev
      uv run --no-dev --env-file .env.example python -c "import main; print('boots on core dependencies only')" ;;
    recsys)
      py_env 3.10 --all-extras
      make compile lint check-env test-host eval PY=python ;;
    modelserve)
      py_env 3.12 --all-extras
      make lint test ;;
    finetune)
      py_env 3.11 --extra dev --extra cpu
      python -m pytest tests -q ;;
    forecast)
      py_env 3.12 --extra dev
      python -m pytest tests -q ;;
    modelregistry)
      py_env 3.10 --all-extras
      ruff check .
      mypy src
      pytest -q ;;
    featurestore|langfuse-setup)
      uv run --frozen --all-extras pytest -q ;;
    *) echo "no check is defined for the python unit $1"; return 1 ;;
  esac
}
build_image() { docker build -t "agora-$1:ci" "$2"; }
job_python() {
  local finetune
  have uv || { echo "uv is not installed"; return 1; }
  if shared_selected modelregistry "$($PY tools/asdlc/units.py --path compose)/infra.yaml"; then check_unit check_python modelregistry "$($PY tools/asdlc/units.py --path modelregistry)"; fi
  each_unit check_python python
  finetune=$($PY tools/asdlc/units.py --path finetune)
  if [ "$DOCKER_TOOLS" -eq 1 ] && grep -qxF "$finetune" "$UNITS_RUN"; then check_unit build_image finetune "$finetune"; fi
  return $UNIT_RC
}
check_web() {
  cd "$2"
  npm run proto
  npm run check
  if [ "$1" = web ]; then
    npm run build -w @fe-platform/app
    return 0
  fi
  npm run build
  if [ "$DOCKER_TOOLS" -eq 1 ]; then docker build -t "agora-$1:ci" -f Dockerfile "$ROOT"; fi
}
job_web() {
  local list
  list=$(units_of web web-packages)
  if [ -n "$list" ] && [ ! -d node_modules ]; then npm ci --ignore-scripts --no-audit --no-fund; fi
  each_unit check_web web web-packages
  return $UNIT_RC
}

changed_sources() { # changed_sources PATH SUFFIX_RE : changed non-test files under PATH, relative to it
  changed | sort -u | sed -n "s#^$1/##p" | grep -E "$2" | grep -vE '(^|/)tests?/|_test\.go$|\.test\.tsx?$|(^|/)test_[^/]*\.py$' || true
}
mutate() { # mutate ID PATH : mutation testing of the changed files of one unit
  local files
  cd "$2"
  case "$1" in
    ai)
      files=$(cd "$ROOT" && changed_sources "$2" '\.py$' | paste -sd, -)
      [ -n "$files" ] || { echo "no changed module"; return 0; }
      uv sync -q --frozen --dev --all-extras
      uv run --all-extras python -m scripts.gen_proto
      uv run --all-extras --with mutmut mutmut run --paths-to-mutate "$files"
      uv run --all-extras --with mutmut mutmut results ;;
    buyer)
      files=$(cd "$ROOT" && changed_sources "$2" '\.tsx?$' | paste -sd, -)
      [ -n "$files" ] || { echo "no changed module"; return 0; }
      npx --yes @stryker-mutator/core@8 run --inPlace --mutate "$files" ;;
    *) go run github.com/go-gremlins/gremlins/cmd/gremlins@v0.6.0 unleash . ;;
  esac
}
job_mutation() { # advisory: read the scores, a weak score is not a failure
  local id path
  { units_of go; units_of python | grep '^ai ' || true; units_of web | grep '^buyer ' || true; } |
    while read -r id path; do
      echo "--- $id ($path)"
      echo "$path" >> "$UNITS_RUN"
      ( mutate "$id" "$path" < /dev/null ) || echo "$id: mutation run failed (advisory)"
    done
}
job_security_review() { claude -p "/security-review" || echo "security-review: failed (advisory)"; }

for j in "${JOBS[@]}"; do
  case "$j" in
    specs) run_job specs job_specs ;;
    features) run_job features job_features ;;
    repo) run_job repo job_repo ;;
    proto) have buf && run_job proto job_proto || skip proto "buf not installed" ;;
    tests-asdlc) run_job tests-asdlc job_tests_asdlc ;;
    tdd) run_job tdd job_tdd ;;
    security)
      if [ "$DOCKER_TOOLS" -ne 1 ] && ! have gitleaks && ! have trivy; then
        job_security; skip security "gitleaks/trivy not installed; --docker-tools to use images"
      else run_job security job_security; fi ;;
    go) run_unit_job go job_go ;;
    python) run_unit_job python job_python ;;
    web) run_unit_job web job_web ;;
    mutation) run_job mutation job_mutation ;;
    security-review) have claude && run_job security-review job_security_review || skip security-review "claude not installed" ;;
    *) echo "unknown job: $j" >&2; record "$j" "FAIL (unknown)" ;;
  esac
done

if named_units; then
  for wanted in $UNITS; do
    path=$($PY tools/asdlc/units.py --path "$wanted") && grep -qxF "$path" "$UNITS_RUN" ||
      record "$wanted" "FAIL (no selected job tests it)"
  done
fi

echo; echo "---- summary (base=$BASE) ----"
rc=0
for i in "${!names[@]}"; do
  printf '%-14s %s\n' "${names[$i]}" "${results[$i]}"
  [[ "${results[$i]}" == FAIL* ]] && rc=1
done
exit $rc

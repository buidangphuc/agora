#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
CONTEXT=kind-marketplace
STORES_NS=marketplace
BROWSER_GATEWAY_PORT=8080

case "${1:-}" in
  local) EDGE_NS=marketplace; SITE=marketplace.localtest.me; API=api.localtest.me;;
  staging) EDGE_NS=marketplace-staging; SITE=marketplace-staging.localtest.me; API=api.staging.localtest.me;;
  *) echo "usage: smoke.sh local|staging" >&2; exit 2;;
esac

if ! kubectl config get-contexts -o name | grep -qx "${CONTEXT}"; then
  echo "no kube context ${CONTEXT}: run make -C infra/cluster cluster-up" >&2; exit 1
fi
SERVER="$(kubectl --context "${CONTEXT}" config view --minify -o jsonpath='{.clusters[0].cluster.server}')"
if ! [[ "${SERVER}" =~ ^https://(127\.0\.0\.1|localhost):[0-9]+$ ]]; then
  echo "context ${CONTEXT} is not a cluster on this machine" >&2; exit 1
fi
if nc -z localhost "${BROWSER_GATEWAY_PORT}" >/dev/null 2>&1; then
  echo "localhost:${BROWSER_GATEWAY_PORT} is in use: stop the compose gateway first, the buyer image sends its tracking there" >&2; exit 1
fi

LOGS="$(mktemp -d)"
PIDS=()
cleanup() {
  local pid
  for pid in ${PIDS[@]+"${PIDS[@]}"}; do
    kill "${pid}" 2>/dev/null || true
    wait "${pid}" 2>/dev/null || true
  done
  find "${LOGS}" -type f -delete
  rmdir "${LOGS}"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

forward() {
  local ns="$1" svc="$2" ports="$3" log="${LOGS}/$2" pid
  kubectl --context "${CONTEXT}" -n "${ns}" port-forward "svc/${svc}" "${ports}" >"${log}" 2>&1 &
  pid=$!
  PIDS+=("${pid}")
  for _ in $(seq 1 100); do
    PORT="$(sed -n 's/^Forwarding from 127\.0\.0\.1:\([0-9]*\) .*/\1/p' "${log}" | head -1)"
    [ -z "${PORT}" ] || return 0
    kill -0 "${pid}" 2>/dev/null || break
    sleep 0.2
  done
  echo "port-forward to ${svc} in ${ns} failed: $(cat "${log}")" >&2
  return 1
}

forward "${EDGE_NS}" gateway "${BROWSER_GATEWAY_PORT}:8080"
forward "${STORES_NS}" qdrant :6333
QDRANT_PORT="${PORT}"
forward "${STORES_NS}" valkey :6379
VALKEY_PORT="${PORT}"

cd "${ROOT}/e2e"
AGORA_ENV="cluster-${SITE}" BASE_URL="https://${SITE}" GATEWAY_URL="http://${API}" HEADLESS=true \
  QDRANT_URL="http://127.0.0.1:${QDRANT_PORT}" \
  FSM_REDIS_HOST=127.0.0.1 FSM_REDIS_PORT="${VALKEY_PORT}" \
  .venv/bin/python -m pytest -m smoke --slowmo 500 -q

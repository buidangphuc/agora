#!/usr/bin/env bash
# Bootstrap the local deploy plane (EKS/ECR/ALB/ArgoCD stand-ins).
# Idempotent: safe to re-run. See infra/cluster/README.md for the map to AWS.
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
CLUSTER=marketplace
NODE="${CLUSTER}-control-plane"
REG_NAME=kind-registry
REG_PORT=5001
INGRESS_VERSION=controller-v1.11.2
INGRESS_CONFIG="${HERE}/../../gitops/platform/ingress-nginx/configmap.yaml"

log() { printf '\n\033[1;36m== %s\033[0m\n' "$*"; }

kubectl() { command kubectl --context "kind-${CLUSTER}" "$@"; }

node_ready() {
  local status="" heartbeat=""
  read -r status heartbeat < <(kubectl get node "${NODE}" --request-timeout=5s \
    -o jsonpath='{range .status.conditions[?(@.type=="Ready")]}{.status} {.lastHeartbeatTime}{end}' 2>/dev/null) || true
  [[ "${status}" == True && "${heartbeat}" > "$1" ]]
}

wait_for_node() {
  local started
  started="$(docker inspect -f '{{.State.StartedAt}}' "${NODE}")"
  for _ in {1..90}; do
    if node_ready "${started%%.*}"; then
      return
    fi
    sleep 2
  done
  echo "bootstrap.sh: ${NODE} runs, but the node did not get ready (docker logs ${NODE})" >&2
  exit 1
}

log "1/4 local registry (ECR stand-in) on localhost:${REG_PORT}"
if [ "$(docker inspect -f '{{.State.Running}}' ${REG_NAME} 2>/dev/null || true)" != "true" ]; then
  docker run -d --restart=always -e REGISTRY_STORAGE_DELETE_ENABLED=true -v kind-registry-data:/var/lib/registry -p "127.0.0.1:${REG_PORT}:5000" --network bridge --name "${REG_NAME}" registry:2@sha256:a3d8aaa63ed8681a604f1dea0aa03f100d5895b6a58ace528858a7b332415373
fi

log "2/4 kind cluster (EKS stand-in): ${CLUSTER}"
CLUSTERS="$(kind get clusters)"
if ! grep -qx "${CLUSTER}" <<<"${CLUSTERS}"; then
  kind create cluster --name "${CLUSTER}" --config "${HERE}/kind-config.yaml"
else
  if [ "$(docker inspect -f '{{.State.Running}}' "${NODE}")" != "true" ]; then
    docker start "${NODE}"
  fi
  wait_for_node
fi
# Join the registry to the kind network so nodes can pull from it.
docker network connect kind "${REG_NAME}" 2>/dev/null || true
kubectl apply -f - <<'EOF'
apiVersion: v1
kind: ConfigMap
metadata:
  name: local-registry-hosting
  namespace: kube-public
data:
  localRegistryHosting.v1: |
    host: "localhost:5001"
    help: "https://kind.sigs.k8s.io/docs/user/local-registry/"
EOF

log "3/4 ingress-nginx (ALB stand-in)"
bash "${HERE}/../ingress-cert.sh"
curl -fsSL "https://raw.githubusercontent.com/kubernetes/ingress-nginx/${INGRESS_VERSION}/deploy/static/provider/kind/deploy.yaml" |
  yq '(select(.kind == "Deployment") | .spec.template.spec.containers[0].args) += ["--default-ssl-certificate=ingress-nginx/default-certificate"]' |
  CONFIG="${INGRESS_CONFIG}" yq '(select(.kind == "ConfigMap" and .metadata.name == "ingress-nginx-controller") | .data) = load(strenv(CONFIG)).data' |
  kubectl apply -f -
kubectl -n ingress-nginx wait --for=condition=available deploy/ingress-nginx-controller --timeout=240s || \
  kubectl -n ingress-nginx rollout status deploy/ingress-nginx-controller --timeout=240s || true
kubectl -n ingress-nginx wait --for=condition=complete job --all --timeout=240s
kubectl -n ingress-nginx wait --for=condition=ready pod -l app.kubernetes.io/component=controller --timeout=240s

log "4/4 ArgoCD (GitOps CD engine)"
kubectl create namespace argocd --dry-run=client -o yaml | kubectl apply -f -
# --server-side avoids the "metadata.annotations: Too long" error on ArgoCD's big CRDs.
kubectl apply --server-side -n argocd -f https://raw.githubusercontent.com/argoproj/argo-cd/v3.6.7/manifests/install.yaml
kubectl -n argocd rollout status deploy/argocd-server --timeout=360s || true

log "done. Next: infra/cluster/gitea/bootstrap-gitea.sh"

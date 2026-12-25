#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../../.." && pwd)"
GITEA="${ROOT}/tools/devenv/gitea.py"

python3 "${GITEA}" up
python3 "${GITEA}" connect
bash "${ROOT}/infra/cluster/gitea/publish-gitops.sh"
kubectl --context kind-marketplace apply -f "${ROOT}/infra/cluster/argocd/${ROOT_APP:-environments-root-app.yaml}"
echo "ArgoCD admin password: make -C infra/cluster argocd-ui"

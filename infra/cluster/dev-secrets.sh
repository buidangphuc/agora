#!/usr/bin/env bash
set -euo pipefail
K=(kubectl --context kind-marketplace)
SETTINGS="$(cd "$(dirname "$0")/../gitops/envs/dev/services" && pwd)"

"${K[@]}" create namespace agora-dev --dry-run=client -o yaml | "${K[@]}" apply -f - >/dev/null
for file in "${SETTINGS}"/*.yaml; do
  svc="$(basename "${file}" .yaml)"
  [ "$(yq '.secrets.existingSecret // ""' "${file}")" = "${svc}-dev" ] || continue
  if "${K[@]}" -n agora-dev get secret "${svc}-dev" >/dev/null 2>&1; then
    echo "secret ${svc}-dev exists"
    continue
  fi
  literals=("--from-literal=DATABASE_URL=postgres://${svc}_svc:${svc}_pass@postgres:5432/${svc}_db?sslmode=disable")
  if [ "${svc}" = identity ]; then
    key="$(openssl genpkey -quiet -algorithm RSA -pkeyopt rsa_keygen_bits:2048)"
    "${K[@]}" -n agora-dev create secret generic identity-dev "${literals[@]}" --from-literal=JWT_KID=dev \
      --from-file=JWT_PRIVATE_KEY=<(printf '%s\n' "${key}") \
      --from-file=REFRESH_TOKEN_HMAC_SECRET=<(openssl rand -hex 32 | tr -d '\n')
  else
    "${K[@]}" -n agora-dev create secret generic "${svc}-dev" "${literals[@]}"
  fi
done

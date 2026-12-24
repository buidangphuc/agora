#!/usr/bin/env bash
set -euo pipefail
K=(kubectl --context kind-marketplace)

"${K[@]}" create namespace agora-dev --dry-run=client -o yaml | "${K[@]}" apply -f - >/dev/null
if "${K[@]}" -n agora-dev get secret identity-dev >/dev/null 2>&1; then
  echo "secret identity-dev exists"
  exit 0
fi
openssl genpkey -quiet -algorithm RSA -pkeyopt rsa_keygen_bits:2048 |
  "${K[@]}" -n agora-dev create secret generic identity-dev \
    --from-file=JWT_PRIVATE_KEY=/dev/stdin \
    --from-literal=JWT_KID=dev \
    --from-file=REFRESH_TOKEN_HMAC_SECRET=<(openssl rand -hex 32 | tr -d '\n')

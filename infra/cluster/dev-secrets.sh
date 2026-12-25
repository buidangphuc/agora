#!/usr/bin/env bash
set -euo pipefail
K=(kubectl --context kind-marketplace)
GITOPS="$(cd "$(dirname "$0")/../gitops" && pwd)"

generate() {
  case "$2" in
    DATABASE_URL) printf 'postgres://%s_svc:%s_pass@postgres:5432/%s_db?sslmode=disable' "$1" "$1" "$1" ;;
    JWT_KID) printf dev ;;
    JWT_PRIVATE_KEY) openssl genpkey -quiet -algorithm RSA -pkeyopt rsa_keygen_bits:2048 ;;
    ERASURE_TOMBSTONE_SECRET | LOG_KEY_FP_SECRET | REFRESH_TOKEN_HMAC_SECRET) openssl rand -hex 32 | tr -d '\n' ;;
    *)
      echo "dev-secrets.sh cannot generate $2 of $1" >&2
      return 1
      ;;
  esac
}

"${K[@]}" create namespace agora-dev --dry-run=client -o yaml | "${K[@]}" apply -f - >/dev/null
for file in "${GITOPS}"/envs/dev/services/*.yaml; do
  svc="$(basename "${file}" .yaml)"
  [ "$(yq '.secrets.enabled // false' "${file}")" = true ] || continue
  if "${K[@]}" -n agora-dev get secret "${svc}-env" >/dev/null 2>&1; then
    echo "secret ${svc}-env exists"
    continue
  fi
  keys="$(yq '.secrets.keys[]' "${GITOPS}/services/${svc}.yaml")"
  manifest="$(printf 'apiVersion: v1\nkind: Secret\nmetadata:\n  name: %s-env\ndata:' "${svc}")"
  for key in ${keys}; do
    value="$(generate "${svc}" "${key}" | base64 | tr -d '\n')"
    manifest+=$'\n'"  ${key}: ${value}"
  done
  "${K[@]}" -n agora-dev create -f - <<<"${manifest}"
done

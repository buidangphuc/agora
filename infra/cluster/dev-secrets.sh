#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
GITOPS="${HERE}/../gitops"
. "${HERE}/secrets.sh"

generate() {
  case "$2" in
    JWT_KID) printf dev ;;
    JWT_PRIVATE_KEY) openssl genpkey -quiet -algorithm RSA -pkeyopt rsa_keygen_bits:2048 ;;
    ERASURE_TOMBSTONE_SECRET | LOG_KEY_FP_SECRET | REFRESH_TOKEN_HMAC_SECRET) openssl rand -hex 32 | tr -d '\n' ;;
    *)
      echo "dev-secrets.sh cannot generate $2 of $1" >&2
      return 1
      ;;
  esac
}

services=()
for file in "${GITOPS}"/envs/dev/services/*.yaml; do
  services+=("$(basename "${file}" .yaml)")
done
bash "${HERE}/db-secrets.sh" agora-dev "${services[@]}"

for svc in "${services[@]}"; do
  [ "$(yq '.secrets.enabled // false' "${GITOPS}/envs/dev/services/${svc}.yaml")" = true ] || continue
  keys="$(yq '.secrets.keys[]' "${GITOPS}/services/${svc}.yaml")"
  missing="$(missing_keys agora-dev "${svc}-env" ${keys})"
  data=""
  for key in ${missing}; do
    value="$(generate "${svc}" "${key}" | base64 | tr -d '\n')"
    data+="  ${key}: ${value}"$'\n'
  done
  add_to_secret agora-dev "${svc}-env" "${data}"
done

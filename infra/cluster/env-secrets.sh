#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
ENVS="${HERE}/../gitops/envs"
. "${HERE}/secrets.sh"
GENERATED="ERASURE_TOMBSTONE_SECRET JWT_KID JWT_PRIVATE_KEY LOG_KEY_FP_SECRET REFRESH_TOKEN_HMAC_SECRET SEED_ADMIN_ENABLED SEED_ADMIN_PASSWORD"

env="${1:-}"
if [ "$#" -ne 1 ] || [ ! -f "${ENVS}/${env}/stores.yaml" ]; then
  echo "usage: env-secrets.sh <env>, a folder of infra/gitops/envs with a stores.yaml" >&2
  exit 1
fi
namespace="agora-${env}"

generate() {
  case "$1" in
    JWT_KID) printf '%s' "${env}" ;;
    JWT_PRIVATE_KEY) openssl genpkey -quiet -algorithm RSA -pkeyopt rsa_keygen_bits:2048 ;;
    SEED_ADMIN_ENABLED) printf true ;;
    *) openssl rand -hex 32 | tr -d '\n' ;;
  esac
}

keys_of() {
  yq '.secrets.keys[]' "${ENVS}/../services/$1.yaml"
  yq '.secrets.extraKeys[]' "${ENVS}/${env}/services/$1.yaml"
}

services=()
readers=()
for file in "${ENVS}/${env}"/services/*.yaml; do
  service="$(basename "${file}" .yaml)"
  services+=("${service}")
  if [ "$(yq '.secrets.enabled // false' "${file}")" = true ]; then
    readers+=("${service}")
  fi
done
bash "${HERE}/db-secrets.sh" "${namespace}" "${services[@]}"

wanted=""
unknown=""
for service in ${readers[@]+"${readers[@]}"}; do
  keys="$(keys_of "${service}")"
  missing="$(missing_keys "${namespace}" "${service}-env" ${keys})"
  for key in ${missing}; do
    wanted+="${service} ${key}"$'\n'
    [[ " ${GENERATED} " == *" ${key} "* ]] || unknown+=" ${service}-env/${key}"
  done
done
if [ -n "${unknown}" ]; then
  echo "env-secrets.sh: nobody can generate these keys, add them to their Secret in ${namespace}:${unknown}" >&2
  exit 1
fi

for service in ${readers[@]+"${readers[@]}"}; do
  data=""
  for key in $(sed -n "s/^${service} //p" <<<"${wanted}"); do
    value="$(generate "${key}" | base64 | tr -d '\n')"
    data+="  ${key}: ${value}"$'\n'
  done
  add_to_secret "${namespace}" "${service}-env" "${data}"
done

#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
ENVS="${HERE}/../gitops/envs"
. "${HERE}/secrets.sh"
GENERATED="AUTH_API_KEYS ERASURE_TOMBSTONE_SECRET GA4_API_SECRET GA4_USER_ID_HMAC_KEY JWT_KID JWT_PRIVATE_KEY LOG_KEY_FP_SECRET MOCK_PROVIDER_SECRET"
GENERATED+=" REFRESH_TOKEN_HMAC_SECRET SEED_ADMIN_ENABLED SEED_ADMIN_PASSWORD"

env="${1:-}"
if [ "$#" -ne 1 ] || [ ! -f "${ENVS}/${env}/stores.yaml" ]; then
  echo "usage: env-secrets.sh <env>, a folder of infra/gitops/envs with a stores.yaml" >&2
  exit 1
fi
namespace="agora-${env}"
minio=""
if grep -q 'infra/minio\.yaml' "${ENVS}/${env}/stores.yaml"; then
  minio=yes
  GENERATED+=" STORAGE_ACCESS_KEY STORAGE_SECRET_KEY"
fi

generate() {
  case "$1" in
    AUTH_API_KEYS) printf 'nobody::%s' "$(openssl rand 32 | openssl dgst -sha256 -r | cut -d' ' -f1)" ;;
    JWT_KID) printf '%s' "${env}" ;;
    JWT_PRIVATE_KEY) openssl genpkey -quiet -algorithm RSA -pkeyopt rsa_keygen_bits:2048 ;;
    MINIO_KMS_SECRET_KEY) kms_key ;;
    SEED_ADMIN_ENABLED) printf true ;;
    STORAGE_ACCESS_KEY) sed -n 's/^MINIO_ROOT_USER //p' <<<"${credentials}" | base64 -d ;;
    STORAGE_SECRET_KEY) sed -n 's/^MINIO_ROOT_PASSWORD //p' <<<"${credentials}" | base64 -d ;;
    *) openssl rand -hex 32 | tr -d '\n' ;;
  esac
}

add_keys() {
  local secret="$1" data="" key value
  shift
  for key in "$@"; do
    value="$(generate "${key}" | base64 | tr -d '\n')"
    data+="  ${key}: ${value}"$'\n'
  done
  add_to_secret "${namespace}" "${secret}" "${data}"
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

if [ -n "${minio}" ]; then
  missing="$(missing_keys "${namespace}" minio-credentials ${MINIO_KEYS})"
  add_keys minio-credentials ${missing}
  credentials="$(secret_data "${namespace}" minio-credentials)"
fi

for service in ${readers[@]+"${readers[@]}"}; do
  add_keys "${service}-env" $(sed -n "s/^${service} //p" <<<"${wanted}")
done

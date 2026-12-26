#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
UNITS="${HERE}/../../units.yaml"
. "${HERE}/secrets.sh"

if [ "$#" -lt 2 ]; then
  echo "usage: db-secrets.sh <namespace> <service>..." >&2
  exit 1
fi
namespace="$1"
shift

known="$(yq '.units | to_entries | .[] | .value.name // .key' "${UNITS}")"
databases="$(yq '.units | to_entries | .[] | select(.value.db) | .value.name // .key' "${UNITS}")"
for service in "$@"; do
  if ! grep -qx -- "${service}" <<<"${known}"; then
    echo "db-secrets.sh: units.yaml has no service ${service}" >&2
    exit 1
  fi
done

found="$("${K[@]}" get namespace "${namespace}" --ignore-not-found -o name)"
[ -n "${found}" ] || "${K[@]}" create namespace "${namespace}"

roles="postgres eval_ro"
for unit in ${databases}; do
  roles+=" ${unit}_migrator ${unit}_app"
done
missing="$(missing_keys "${namespace}" postgres-passwords ${roles})"
data=""
for role in ${missing}; do
  value="$(openssl rand -hex 24 | tr -d '\n' | base64)"
  data+="  ${role}: ${value}"$'\n'
done
add_to_secret "${namespace}" postgres-passwords "${data}"

if [[ "${namespace}" == e2e-* ]]; then
  missing="$(missing_keys "${namespace}" minio-credentials ${MINIO_KEYS})"
  data=""
  for key in ${missing}; do
    value=minioadmin
    [ "${key}" != MINIO_KMS_SECRET_KEY ] || value="$(kms_key)"
    data+="  ${key}: $(printf '%s' "${value}" | base64)"$'\n'
  done
  add_to_secret "${namespace}" minio-credentials "${data}"
fi

passwords="$(secret_data "${namespace}" postgres-passwords)"
for service in "$@"; do
  grep -qx -- "${service}" <<<"${databases}" || continue
  for login in env:app migrate:migrator; do
    secret="${service}-${login%%:*}"
    role="${service}_${login##*:}"
    data=""
    missing="$(missing_keys "${namespace}" "${secret}" DATABASE_URL)"
    if [ -n "${missing}" ]; then
      password="$(printf '%s\n' "${passwords}" | sed -n "s/^${role} //p" | base64 -d)"
      value="$(printf 'postgres://%s:%s@postgres:5432/%s_db?sslmode=disable' "${role}" "${password:?}" "${service}" | base64 | tr -d '\n')"
      data="  DATABASE_URL: ${value}"$'\n'
    fi
    add_to_secret "${namespace}" "${secret}" "${data}"
  done
done

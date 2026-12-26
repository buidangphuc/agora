#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
. "${HERE}/secrets.sh"
FOLDER="${HOME}/.config/agora/tls"
NAMESPACE=ingress-nginx
NAME=default-certificate
RENEW_SECONDS=$((30 * 24 * 3600))
AUTHORITY_CONFIG='[req]
distinguished_name = dn
x509_extensions = ext
[dn]
[ext]
basicConstraints = critical, CA:TRUE, pathlen:0
keyUsage = critical, keyCertSign, cRLSign
subjectKeyIdentifier = hash
nameConstraints = critical, permitted;DNS:localtest.me'

umask 077
mkdir -p "${FOLDER}"
new="$(mktemp -d "${FOLDER}/.new.XXXXXX")"
trap 'rm -f "${new}"/*; rmdir "${new}"' EXIT

if [ ! -f "${FOLDER}/ca.key" ] || [ ! -f "${FOLDER}/ca.crt" ]; then
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -noenc -days 3650 -subj "/CN=agora local authority" \
    -config <(printf '%s\n' "${AUTHORITY_CONFIG}") -keyout "${new}/ca.key" -out "${new}/ca.crt" 2>/dev/null
  mv "${new}/ca.key" "${new}/ca.crt" "${FOLDER}/"
  echo "new certificate authority: ${FOLDER}/ca.crt"
fi

hosts=""
for stores in "${HERE}"/../gitops/envs/*/stores.yaml; do
  env="$(basename "$(dirname "${stores}")")"
  hosts+="${hosts:+,}DNS:${env}.localtest.me,DNS:*.${env}.localtest.me"
done

is_current() {
  local leaf="${FOLDER}/tls.crt"
  [ -f "${leaf}" ] && [ -f "${FOLDER}/tls.key" ] &&
    openssl verify -CAfile "${FOLDER}/ca.crt" "${leaf}" >/dev/null 2>&1 &&
    openssl x509 -in "${leaf}" -noout -checkend "${RENEW_SECONDS}" >/dev/null &&
    [ "$(openssl x509 -in "${leaf}" -noout -ext subjectAltName | tail -n 1 | tr -d ' ')" = "${hosts}" ]
}

if ! is_current; then
  openssl req -new -newkey ec -pkeyopt ec_paramgen_curve:P-256 -noenc -subj "/CN=agora local ingress" -keyout "${new}/tls.key" -out "${new}/tls.csr" 2>/dev/null
  openssl x509 -req -in "${new}/tls.csr" -CA "${FOLDER}/ca.crt" -CAkey "${FOLDER}/ca.key" -days "${LEAF_DAYS:-820}" -out "${new}/tls.crt" 2>/dev/null \
    -extfile <(printf '%s\n' "subjectAltName = ${hosts}" "basicConstraints = critical, CA:FALSE" "keyUsage = critical, digitalSignature" \
      "extendedKeyUsage = serverAuth" "subjectKeyIdentifier = hash" "authorityKeyIdentifier = keyid")
  mv "${new}/tls.key" "${new}/tls.crt" "${FOLDER}/"
  echo "new certificate for ${hosts//DNS:/}"
fi

if [ -z "$("${K[@]}" get namespace "${NAMESPACE}" --ignore-not-found -o name)" ]; then
  "${K[@]}" create namespace "${NAMESPACE}"
fi
"${K[@]}" -n "${NAMESPACE}" create secret tls "${NAME}" --cert="${FOLDER}/tls.crt" --key="${FOLDER}/tls.key" --dry-run=client -o yaml |
  "${K[@]}" apply --server-side --force-conflicts -f -

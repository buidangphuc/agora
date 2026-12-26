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
nameConstraints = critical, permitted;DNS:localtest.me, excluded;IP:0.0.0.0/0.0.0.0, excluded;IP:0:0:0:0:0:0:0:0/0:0:0:0:0:0:0:0'

stop() {
  echo "ingress-cert.sh: $*" >&2
  exit 1
}

quiet() {
  local shown
  shown="$("$@" 2>&1)" || stop "$1 $2 failed: ${shown}"
}

belong_together() {
  [ "$(openssl pkey -in "$1.key" -pubout)" = "$(openssl x509 -in "$1.crt" -noout -pubkey)" ]
}

[[ "$(openssl version)" =~ ^OpenSSL\ ([3-9]|[1-9][0-9])\. ]] || stop "needs OpenSSL 3 or later first on PATH (brew install openssl), found $(openssl version)"

umask 077
mkdir -p "${FOLDER}"
new="$(mktemp -d "${FOLDER}/.new.XXXXXX")"
trap 'rm -f "${new}"/*; rmdir "${new}"' EXIT

if [ ! -f "${FOLDER}/ca.key" ] && [ ! -f "${FOLDER}/ca.crt" ]; then
  printf '%s\n' "${AUTHORITY_CONFIG}" >"${new}/ca.cnf"
  quiet openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -noenc -days 3650 -subj "/CN=agora local authority" \
    -config "${new}/ca.cnf" -keyout "${new}/ca.key" -out "${new}/ca.crt"
  mv "${new}/ca.key" "${new}/ca.crt" "${FOLDER}/"
  echo "new certificate authority: ${FOLDER}/ca.crt"
fi
for file in ca.key ca.crt; do
  [ -f "${FOLDER}/${file}" ] || stop "${FOLDER}/${file} is missing; restore it, or remove the other file of the authority to get a new one"
done
belong_together "${FOLDER}/ca" || stop "${FOLDER}/ca.key and ca.crt do not belong together; restore the right pair, or remove both to get a new authority"

hosts=""
for stores in "${HERE}"/../gitops/envs/*/stores.yaml; do
  env="$(basename "$(dirname "${stores}")")"
  hosts+="${hosts:+,}DNS:${env}.localtest.me,DNS:*.${env}.localtest.me"
done

is_current() {
  local leaf="${FOLDER}/tls.crt"
  [ -f "${leaf}" ] && [ -f "${FOLDER}/tls.key" ] && belong_together "${FOLDER}/tls" &&
    openssl verify -CAfile "${FOLDER}/ca.crt" "${leaf}" >/dev/null 2>&1 &&
    openssl x509 -in "${leaf}" -noout -checkend "${RENEW_SECONDS}" >/dev/null &&
    [ "$(openssl x509 -in "${leaf}" -noout -ext subjectAltName | tail -n 1 | tr -d ' ')" = "${hosts}" ]
}

if ! is_current; then
  printf '%s\n' "subjectAltName = ${hosts}" "basicConstraints = critical, CA:FALSE" "keyUsage = critical, digitalSignature" \
    "extendedKeyUsage = serverAuth" "subjectKeyIdentifier = hash" "authorityKeyIdentifier = keyid" >"${new}/tls.cnf"
  quiet openssl req -new -newkey ec -pkeyopt ec_paramgen_curve:P-256 -noenc -subj "/CN=agora local ingress" -keyout "${new}/tls.key" -out "${new}/tls.csr"
  quiet openssl x509 -req -in "${new}/tls.csr" -CA "${FOLDER}/ca.crt" -CAkey "${FOLDER}/ca.key" -days "${LEAF_DAYS:-820}" -extfile "${new}/tls.cnf" -out "${new}/tls.crt"
  mv "${new}/tls.key" "${new}/tls.crt" "${FOLDER}/"
  echo "new certificate for ${hosts//DNS:/}"
fi

if [ -z "$("${K[@]}" get namespace "${NAMESPACE}" --ignore-not-found -o name)" ]; then
  "${K[@]}" create namespace "${NAMESPACE}"
fi
"${K[@]}" -n "${NAMESPACE}" create secret tls "${NAME}" --cert="${FOLDER}/tls.crt" --key="${FOLDER}/tls.key" --dry-run=client -o yaml |
  "${K[@]}" apply --server-side --force-conflicts -f -

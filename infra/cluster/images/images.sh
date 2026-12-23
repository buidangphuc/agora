#!/usr/bin/env bash
# Retag the locally built service images, push them to the local registry (ECR stand-in) and write the tag
# into infra/gitops. Never commits; publish with `make -C infra/cluster gitops-push`.
#
#   images.sh push      tag = sha-<12 hex of the image id> unless TAG is set; writes envs/local.yaml
#   images.sh release   tag = short commit sha unless TAG is set; writes the RELEASE_ENV file (staging|local)
#
# The list of images is `images:` of infra/gitops/envs/local.yaml. An image is built by compose as
# <key>:local unless `imageSources:` of the same file names another one. The tag of an image that a
# raw-manifest app runs is also written to platform/*/kustomization.yaml (local only).
# A release to staging only touches the images staging deploys. DRY_RUN=1 prints the plan of either command.
# A release from a dirty tree is refused (the tag would lie) unless ALLOW_DIRTY=1.
# Portable to macOS bash 3.2 (no associative arrays).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../../.." && pwd)"
REG="${REG:-localhost:5001}"
GITOPS="${ROOT}/infra/gitops"
SOURCE="${GITOPS}/envs/local.yaml"
SRC_PREFIXES="${SRC_PREFIXES:-agora- -}"
DRY_RUN="${DRY_RUN:-0}"
TAG="${TAG:-}"

case "${1:-}" in
  push) ENV_NAME=local;;
  release)
    ENV_NAME="${RELEASE_ENV:-staging}"
    TAG="${TAG:-$(git -C "${ROOT}" rev-parse --short=12 HEAD)}"
    [[ "${TAG}" =~ ^[0-9a-f]{7,40}$ ]] || { echo "TAG must be a hex commit sha (got '${TAG}')" >&2; exit 2; }
    if [ "${ALLOW_DIRTY:-0}" != 1 ] && [ -n "$(git -C "${ROOT}" status --porcelain --untracked-files=all -- . ':!infra/gitops' ':!docs' ':!infra/cluster' ':!scripts' ':!.claude' 2>/dev/null)" ]; then
      echo "working tree has uncommitted service changes: tag ${TAG} would not match the built code. Commit first or ALLOW_DIRTY=1." >&2
      exit 3
    fi
    ;;
  *) echo "usage: images.sh push|release" >&2; exit 2;;
esac
case "${ENV_NAME}" in
  local) VALUES="${SOURCE}";;
  staging) VALUES="${GITOPS}/envs/staging/values.yaml";;
  *) echo "RELEASE_ENV must be staging|local (got '${ENV_NAME}')" >&2; exit 2;;
esac

resolve_src() {
  local compose_image="$1" best="" best_created="" p cand created
  for p in ${SRC_PREFIXES}; do
    [ "${p}" = "-" ] && p=""
    cand="${p}${compose_image}"
    created="$(docker image inspect --format '{{.Created}}' "${cand}" 2>/dev/null)" || continue
    if [ -z "${best}" ] || [[ "${created}" > "${best_created}" ]]; then best="${cand}"; best_created="${created}"; fi
  done
  printf '%s' "${best}"
}

set_kustomize_tag() {
  local f
  for f in "${GITOPS}"/platform/*/kustomization.yaml; do
    [ -f "${f}" ] || continue
    name="${REG}/$1" tag="$2" yq -i '(.images[] | select(.name == env(name))).newTag = strenv(tag)' "${f}"
  done
}

LIST="$(yq '.imageSources as $s | .images | keys | .[] | . + " " + ($s[.] // (. + ":local"))' "${SOURCE}")"
n=0
while read -r key compose_image; do
  [ -z "${key}" ] && continue
  if [ "${ENV_NAME}" != local ] && [ "$(key="${key}" yq '.images | has(env(key))' "${VALUES}")" != true ]; then continue; fi
  if [ "${DRY_RUN}" = 1 ]; then
    echo "[dry-run] ${compose_image} -> ${REG}/${key}:${TAG:-sha-<image id>}; ${VALUES#"${ROOT}"/}: images.${key}"
    n=$((n+1)); continue
  fi
  src="$(resolve_src "${compose_image}")"
  if [ -z "${src}" ]; then
    echo "skip ${key} (no local image ${compose_image}, tried prefixes: '${SRC_PREFIXES}')"
    continue
  fi
  tag="${TAG:-sha-$(docker image inspect --format '{{.Id}}' "${src}" | sed 's/^sha256://' | cut -c1-12)}"
  docker tag "${src}" "${REG}/${key}:${tag}"
  docker push "${REG}/${key}:${tag}" >/dev/null && echo "pushed ${REG}/${key}:${tag} (from ${src})"
  key="${key}" tag="${tag}" yq -i '.images[env(key)] = strenv(tag)' "${VALUES}"
  if [ "${ENV_NAME}" = local ]; then set_kustomize_tag "${key}" "${tag}"; fi
  n=$((n+1))
done <<EOF2
${LIST}
EOF2
echo "$1: ${n} image(s) in ${VALUES#"${ROOT}"/}$([ "${DRY_RUN}" = 1 ] && echo ' (dry-run, nothing changed)'). Publish: make -C infra/cluster gitops-push"

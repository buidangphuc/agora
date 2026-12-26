#!/usr/bin/env bash
# What the gate proved, per commit, in .git/agora-gate/<commit>.
#   gate_stamp.sh write JOB RESULT    called by ci_local.sh; a tree with changes proves no commit
#   gate_stamp.sh check               called by the pre-push hook with the refs on stdin
set -euo pipefail
FOLDER="$(git rev-parse --path-format=absolute --git-common-dir)/agora-gate"
ALL="specs features repo proto tests-asdlc tdd security go python web"
LIGHT="specs features repo"
DOCS_RE='(^|/)(README|AGENTS|CLAUDE|CHANGELOG)\.md$|(^|/)docs/.*\.md$|^plans/.*\.md$|^openspec/.*\.md$|(^|/)FEATURES\.yaml$'

write() {
  [ -z "$(git status --porcelain)" ] || return 0
  mkdir -p "${FOLDER}"
  printf '%s %s\n' "$1" "$2" >>"${FOLDER}/$(git rev-parse HEAD)"
}

last_result() {
  [ -f "${FOLDER}/$2" ] || return 0
  sed -n "s/^$1 //p" "${FOLDER}/$2" | tail -n 1
}

missing_jobs() {
  local commit="$1" base="$2" jobs="${ALL}" job result
  if ! git diff --name-only "${base}" "${commit}" | grep -qvE "${DOCS_RE}"; then
    jobs="${LIGHT}"
  fi
  for job in ${jobs}; do
    result="$(last_result "${job}" "${commit}")"
    case "${result}" in
      PASS | "SKIP (no unit selected)") ;;
      "") echo "${job} (not run)" ;;
      *) echo "${job} (${result})" ;;
    esac
  done
}

check() {
  local commit remote_ref base missing red=0
  while read -r _ commit remote_ref _; do
    [[ "${commit}" =~ ^0+$ ]] && continue
    [[ "${remote_ref}" == refs/heads/* ]] || continue
    if [[ "$(git log -1 --format=%s "${commit}")" =~ ^wip ]]; then
      echo "pre-push: a wip commit is a backup, the gate is not asked; it is no PR" >&2
      continue
    fi
    base="$(git merge-base origin/main "${commit}" 2>/dev/null || true)"
    [ -n "${base}" ] || base="$(git hash-object -t tree /dev/null)"
    [ "${base}" != "${commit}" ] || continue
    missing="$(missing_jobs "${commit}" "${base}")"
    if [ -n "${missing}" ]; then
      red=1
      echo "pre-push: the gate did not pass on ${commit:0:9}:" >&2
      sed 's/^/  /' <<<"${missing}" >&2
      echo "  run: tools/asdlc/ci_local.sh --docker-tools <job>...   (jobs may run at the same time; a green one counts for this commit)" >&2
    fi
    if git diff --name-only "${base}" "${commit}" | grep -qE '^(contexts|edge|apps)/.*\.(go|py|tsx?|sql)$' &&
      ! git diff --name-only "${base}" "${commit}" | grep -q '^openspec/'; then
      echo "pre-push: note: code of a unit changed without an OpenSpec change; right only when no behaviour changes (phase 2)" >&2
    fi
  done
  return "${red}"
}

case "${1:-}" in
  write) write "$2" "$3" ;;
  check) check ;;
  *)
    echo "usage: gate_stamp.sh write JOB RESULT | check" >&2
    exit 2
    ;;
esac

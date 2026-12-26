#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
current="$(git config --get core.hooksPath || true)"
case "${current}" in
  tools/githooks) ;;
  "") git config core.hooksPath tools/githooks && echo "git hooks of this repository are on (tools/githooks)" ;;
  *) echo "core.hooksPath is ${current}, so the hooks of this repository are off; to use them: git config core.hooksPath tools/githooks" >&2 ;;
esac

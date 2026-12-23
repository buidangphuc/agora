#!/usr/bin/env bash
set -u
here="$(cd "$(dirname "$0")" && pwd)"
ROOT="${REPO_ROOT:-$(cd "$here/../../.." && pwd)}"
BUF="${BUF:-buf}"
export PATH="$HOME/go/bin:$PATH"

fail=0
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT

gen() {
  local d="$1" t
  if [ -f "$d/package.json" ]; then
    (cd "$d" && PATH="$ROOT/node_modules/.bin:$PATH" $BUF generate) >"$tmp/gen.log" 2>&1
    return
  fi
  t="$tmp/gen-$(basename "$d").yaml"
  sed -E -e 's#remote: buf.build/protocolbuffers/go.*#local: protoc-gen-go#' \
      -e 's#remote: buf.build/grpc/go.*#local: protoc-gen-go-grpc#' \
      -e 's#remote: buf.build/connectrpc/go.*#local: protoc-gen-connect-go#' \
      "$d/buf.gen.yaml" > "$t" || return 1
  (cd "$d" && $BUF generate --clean --template "$t") >"$tmp/gen.log" 2>&1
}

consumers() {
  local marker="$1" f d
  for f in "$ROOT"/packages/go/buf.gen.yaml "$ROOT"/team-*/buf.gen.yaml "$ROOT"/fe-platform/packages/*/buf.gen.yaml; do
    [ -f "$f" ] || continue
    d="$(dirname "$f")"
    if [ -f "$d/$marker" ] || { [ "$marker" = go.mod ] && [ "$d" = "$ROOT/packages/go" ]; }; then echo "$d"; fi
  done
}

uses() { ! grep -q "^ *paths:" "$1/buf.gen.yaml" && [ "$1" = "$ROOT/packages/go" ] || grep -q "platform-core/packages/proto/platform/$2/v1\$" "$1/buf.gen.yaml"; }

stubs() { if [ "$1" = "$ROOT/packages/go" ]; then echo gen; else echo "$2"; fi; }

tree_sum() {
  (cd "$1/$(stubs "$1" generated)" && find . -type f | LC_ALL=C sort | while read -r f; do shasum "$f"; done | shasum | cut -d' ' -f1)
}

n=0; build_ok=1; regen_ok=1
for r in $(consumers go.mod); do
  n=$((n+1)); u="$(basename "$r")"
  gen "$r" || { echo "FAIL consumers-build: codegen $u: $(head -3 "$tmp/gen.log" | tr '\n' ' ')"; build_ok=0; continue; }
  a="$(tree_sum "$r")"
  gen "$r" || { echo "FAIL regen-reproducible: second codegen $u"; regen_ok=0; continue; }
  b="$(tree_sum "$r")"
  [ -n "$a" ] && [ "$a" = "$b" ] || { echo "FAIL regen-reproducible: generated tree differs between runs in $u"; regen_ok=0; }
  (cd "$r" && if [ -f go.mod ]; then go build ./...; else cd "$ROOT" && go build ./...; fi >"$tmp/b.log" 2>&1) || { echo "FAIL consumers-build: go build $u: $(head -3 "$tmp/b.log" | tr '\n' ' ')"; build_ok=0; }
done
[ "$n" -gt 0 ] || { echo "FAIL consumers-build: no Go consumers discovered"; build_ok=0; }
if [ "$build_ok" = 1 ]; then echo "ok   consumers-build: $n Go consumers"; else fail=1; fi
if [ "$regen_ok" = 1 ] && [ "$n" -gt 0 ]; then echo "ok   regen-reproducible: $n Go consumers"; else fail=1; fi

for r in $(consumers package.json); do
  u="$(basename "$r")"
  if [ ! -d "$ROOT/node_modules" ]; then echo "FAIL consumers-build: $u has no root node_modules (npm ci)"; fail=1; continue; fi
  if ! gen "$r"; then echo "FAIL consumers-build: codegen $u: $(head -3 "$tmp/gen.log" | tr '\n' ' ')"; fail=1; continue; fi
  if (cd "$r" && npm run typecheck >"$tmp/b.log" 2>&1); then echo "ok   consumers-build: $u typecheck"
  else echo "FAIL consumers-build: typecheck $u: $(tail -3 "$tmp/b.log" | tr '\n' ' ')"; fail=1; fi
  for app in "$ROOT"/team-frontend*; do
    if (cd "$app" && npm run typecheck >"$tmp/b.log" 2>&1); then echo "ok   consumers-build: $(basename "$app") typecheck"
    else echo "FAIL consumers-build: typecheck $(basename "$app"): $(tail -3 "$tmp/b.log" | tr '\n' ' ')"; fail=1; fi
  done
done

exposes() {
  local check="$1" dom="$2" marker="$3" out="$4" r sym m=0 bad=0
  shift 4
  for r in $(consumers "$marker"); do
    uses "$r" "$dom" || continue
    m=$((m+1))
    for sym in "$@"; do
      grep -rqw "$sym" "$r/$(stubs "$r" "$out")/platform/$dom/v1" 2>/dev/null || { echo "FAIL $check: $(basename "$r") lacks $sym"; bad=1; }
    done
  done
  [ "$m" -gt 0 ] || { echo "FAIL $check: no consumer discovered ($marker)"; bad=1; }
  if [ "$bad" = 0 ]; then echo "ok   $check: $m consumers ($marker)"; else fail=1; fi
}
exposes promotion-builds promotion go.mod generated DeactivateVoucher UpdateVoucher
exposes promotion-builds promotion package.json src/generated listCampaigns cancelCampaign updateCampaign
exposes identity-builds identity go.mod generated CreateHandoffCode RedeemHandoffCode PeekHandoffCode BecomeSeller
exposes identity-builds identity package.json src/generated createHandoffCode redeemHandoffCode peekHandoffCode becomeSeller
exposes reviewhidden-builds engagement go.mod generated ReviewHidden

rejects() {
  local check="$1" dom="$2" sym="$3" out
  mkdir -p "$tmp/$dom/team-a/generated/platform/$dom/v1"
  touch "$tmp/$dom/team-a/go.mod"
  echo "      - ../platform-core/packages/proto/platform/$dom/v1" > "$tmp/$dom/team-a/buf.gen.yaml"
  echo "type Other struct{}" > "$tmp/$dom/team-a/generated/platform/$dom/v1/$dom.pb.go"
  out="$(ROOT="$tmp/$dom"; exposes "$check" "$dom" go.mod generated "$sym")"
  if [ "$out" = "FAIL $check: team-a lacks $sym" ]; then echo "ok   $check: missing symbol rejected"
  else echo "FAIL $check: missing symbol not rejected by name: $out"; fail=1; fi
}
rejects promotion-builds promotion UpdateVoucher
rejects identity-builds identity BecomeSeller
rejects reviewhidden-builds engagement ReviewHidden
exit $fail

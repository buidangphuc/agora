#!/usr/bin/env bash
set -u
here="$(cd "$(dirname "$0")" && pwd)"
ROOT="${REPO_ROOT:-$(cd "$here/.." && pwd)}"
BUF="${BUF:-buf}"
export PATH="$HOME/go/bin:$PATH"

fail=0
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
GO_GEN="$ROOT/packages/go/gen"

gen_go() {
  local t="$tmp/gen-go.yaml"
  sed -E -e 's#remote: buf.build/protocolbuffers/go.*#local: protoc-gen-go#' \
      -e 's#remote: buf.build/grpc/go.*#local: protoc-gen-go-grpc#' \
      -e 's#remote: buf.build/connectrpc/go.*#local: protoc-gen-connect-go#' \
      "$ROOT/contracts/buf.gen.yaml" > "$t" || return 1
  (cd "$ROOT/contracts" && $BUF generate --clean --template "$t") >"$tmp/gen.log" 2>&1
}

tree_sum() {
  (cd "$1" && find . -type f | LC_ALL=C sort | while read -r f; do shasum "$f"; done | shasum | cut -d' ' -f1)
}

if ! gen_go; then echo "FAIL consumers-build: Go codegen: $(head -3 "$tmp/gen.log" | tr '\n' ' ')"; fail=1
else
  a="$(tree_sum "$GO_GEN")"
  gen_go; b="$(tree_sum "$GO_GEN")"
  if [ -n "$(find "$GO_GEN" -name '*.pb.go' | head -1)" ] && [ "$a" = "$b" ]; then echo "ok   regen-reproducible: packages/go/gen"
  else echo "FAIL regen-reproducible: packages/go/gen is empty or differs between runs"; fail=1; fi
  if (cd "$ROOT" && go build ./...) >"$tmp/b.log" 2>&1; then echo "ok   consumers-build: root Go module"
  else echo "FAIL consumers-build: go build: $(head -3 "$tmp/b.log" | tr '\n' ' ')"; fail=1; fi
fi

web_consumers() {
  local f d
  for f in "$ROOT"/fe-platform/packages/*/buf.gen.yaml; do
    [ -f "$f" ] || continue
    d="$(dirname "$f")"
    if [ -f "$d/package.json" ]; then echo "$d"; fi
  done
}

for r in $(web_consumers); do
  u="$(basename "$r")"
  if [ ! -d "$ROOT/node_modules" ]; then echo "FAIL consumers-build: $u has no root node_modules (npm ci)"; fail=1; continue; fi
  if ! (cd "$r" && PATH="$ROOT/node_modules/.bin:$PATH" $BUF generate) >"$tmp/gen.log" 2>&1; then
    echo "FAIL consumers-build: codegen $u: $(head -3 "$tmp/gen.log" | tr '\n' ' ')"; fail=1; continue
  fi
  if (cd "$r" && npm run typecheck >"$tmp/b.log" 2>&1); then echo "ok   consumers-build: $u typecheck"
  else echo "FAIL consumers-build: typecheck $u: $(tail -3 "$tmp/b.log" | tr '\n' ' ')"; fail=1; fi
  for app in "$ROOT"/team-frontend*; do
    if (cd "$app" && npm run typecheck >"$tmp/b.log" 2>&1); then echo "ok   consumers-build: $(basename "$app") typecheck"
    else echo "FAIL consumers-build: typecheck $(basename "$app"): $(tail -3 "$tmp/b.log" | tr '\n' ' ')"; fail=1; fi
  done
done

exposes() { # exposes CHECK DOMAIN GENERATED_DIR SYMBOL...
  local check="$1" dom="$2" dir="$3" name sym bad=0
  name="${dir#"$ROOT"/}"; name="${name#"$tmp"/}"
  shift 3
  for sym in "$@"; do
    grep -rqw "$sym" "$dir/platform/$dom/v1" 2>/dev/null || { echo "FAIL $check: $name lacks $sym"; bad=1; }
  done
  if [ "$bad" = 0 ]; then echo "ok   $check: $name"; else fail=1; fi
}
[ -n "$(web_consumers)" ] || { echo "FAIL consumers-build: no web consumer discovered"; fail=1; }
exposes promotion-builds promotion "$GO_GEN" DeactivateVoucher UpdateVoucher
exposes identity-builds identity "$GO_GEN" CreateHandoffCode RedeemHandoffCode PeekHandoffCode BecomeSeller
exposes reviewhidden-builds engagement "$GO_GEN" ReviewHidden
for r in $(web_consumers); do
  exposes promotion-builds promotion "$r/src/generated" listCampaigns cancelCampaign updateCampaign
  exposes identity-builds identity "$r/src/generated" createHandoffCode redeemHandoffCode peekHandoffCode becomeSeller
done

rejects() {
  local check="$1" dom="$2" sym="$3" out
  mkdir -p "$tmp/$dom/unit/gen/platform/$dom/v1"
  echo "type Other struct{}" > "$tmp/$dom/unit/gen/platform/$dom/v1/$dom.pb.go"
  out="$(exposes "$check" "$dom" "$tmp/$dom/unit/gen" "$sym")"
  if [ "$out" = "FAIL $check: $dom/unit/gen lacks $sym" ]; then echo "ok   $check: missing symbol rejected"
  else echo "FAIL $check: missing symbol not rejected by name: $out"; fail=1; fi
}
rejects promotion-builds promotion UpdateVoucher
rejects identity-builds identity BecomeSeller
rejects reviewhidden-builds engagement ReviewHidden
exit $fail

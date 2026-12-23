#!/usr/bin/env bash
# Task 1 - capability "Hardening contract" (change pah-contract). Scenarios:
#   "Hardening contract: ReviewHidden has the agreed fields"
#   "Hardening contract: ReviewHidden carries no user data"
#   "Hardening contract: Change is backward compatible (guard)"       (Red-First-Exempt)
#   "Hardening contract: Removing a ReviewHidden field is rejected"
#   "Hardening contract: Source protos lint clean"
#   "Hardening contract: Catalogue has 18 actions"
#   "Hardening contract: Audit wire format is unchanged (guard)"      (Red-First-Exempt)
#   "Hardening contract: Catalogue count mismatch is rejected"
#   "Hardening contract: Generated ReviewHidden type exists in consumers"
# Usage: [REPO_ROOT=...] [BASE_REF=<commit>] [PY=python3] PATH=$HOME/go/bin:$PATH bash pah_contract_test.sh
set -u
here="$(cd "$(dirname "$0")" && pwd)"
ROOT="${REPO_ROOT:-$(cd "$here/.." && pwd)}"
PY="${PY:-python3}"
PROTO_REL="contracts"
SRC="$ROOT/$PROTO_REL"
EV="platform/engagement/v1/events.proto"
AU="platform/audit/v1/audit.proto"

tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
fail=0
ok()  { echo "ok   $*"; }
bad() { echo "FAIL $*"; fail=1; }

# --- helpers -----------------------------------------------------------
# msg_fields <proto-module-dir> <proto-path> <Message>: prints "name type number" per field ("" + rc 1 if message missing)
msg_fields() {
  local dir="$1" path="$2" msg="$3"
  (cd "$dir" && buf build --path "$path" --exclude-source-info -o -#format=json 2>/dev/null) | "$PY" -c '
import json,sys
msg=sys.argv[1]
img=json.load(sys.stdin)
for f in img.get("file",[]):
    for m in f.get("messageType",[]):
        if m.get("name")==msg and f.get("package")=="platform.engagement.v1":
            for x in m.get("field",[]):
                print(x["name"],x.get("typeName",x.get("type")),x["number"])
            sys.exit(0)
sys.exit(1)' "$msg"
}

# check_catalogue <audit.proto>: header count must equal distinct listed actions; non-zero + "mismatch" on disagreement
check_catalogue() {
  "$PY" - "$1" <<'PY'
import re,sys
t=open(sys.argv[1]).read().splitlines()
hdr=None; acts=[]
for i,l in enumerate(t):
    m=re.match(r'\s*//\s*Action catalogue \((\d+)\):',l)
    if m:
        hdr=int(m.group(1))
        for l2 in t[i+1:]:
            if not re.match(r'\s*//\s{2,}\S',l2): break
            acts+= [a.strip() for a in l2.split('//',1)[1].split(',') if a.strip()]
        break
if hdr is None: print("mismatch: no 'Action catalogue (N):' header"); sys.exit(1)
if hdr!=18: print("mismatch: header says (%d), want (18)"%hdr); sys.exit(1)
if len(set(acts))!=len(acts) or len(acts)!=hdr:
    print("mismatch: header (%d) but %d listed (%d distinct)"%(hdr,len(acts),len(set(acts)))); sys.exit(1)
if "voucher.admin_create" not in acts: print("mismatch: voucher.admin_create missing"); sys.exit(1)
PY
}

git_common="$(git -C "$ROOT" rev-parse --git-common-dir 2>/dev/null)"
case "$git_common" in /*) ;; *) git_common="$ROOT/$git_common";; esac
# Baseline = the commit just before implementation: the "test(1): red" commit if it
# exists, else HEAD. (main can lag the slice base, so it is not used by default.)
if [ -z "${BASE_REF:-}" ]; then
  BASE_REF="$(git -C "$ROOT" log --format=%H --grep='^test(1): red' --diff-filter=A -1 -- "$PROTO_REL/pah_contract_test.sh" 2>/dev/null)"
  BASE_REF="${BASE_REF:-$(git -C "$ROOT" rev-parse HEAD)}"
fi
BASE_DIR="$(dirname "$(git -C "$ROOT" ls-tree -r --full-tree --name-only "$BASE_REF" | grep -E '(^|/)buf\.yaml$' | head -1)")"
BASE_URL="$git_common#ref=$BASE_REF,subdir=$BASE_DIR"

# --- Scenario: ReviewHidden has the agreed fields -----------------------
got="$(msg_fields "$SRC" "$EV" ReviewHidden)"
want="$(printf 'review_id TYPE_STRING 1\nlisting_id TYPE_STRING 2\nhidden_at .google.protobuf.Timestamp 3')"
if [ "$got" = "$want" ]; then ok "ReviewHidden has the agreed fields"
else bad "ReviewHidden fields: got [$(echo "$got" | tr '\n' ';')] want [$(echo "$want" | tr '\n' ';')]"; fi

# --- Scenario: ReviewHidden carries no user data ------------------------
if [ -z "$got" ]; then bad "no-user-data: ReviewHidden not found"
elif echo "$got" | awk '{print $1}' | grep -Eqx 'user_id|reviewer_id|text|title|body'; then bad "ReviewHidden has a forbidden field"
else ok "ReviewHidden carries no user data"; fi

# --- Scenario: Change is backward compatible (guard) --------------------
if out="$(cd "$SRC" && buf breaking --against "$BASE_URL" 2>&1)"; then ok "buf breaking vs $BASE_REF: 0 findings"
else bad "buf breaking vs $BASE_REF: $(echo "$out" | head -3 | tr '\n' ' ')"; fi

# --- Scenario: Removing a ReviewHidden field is rejected ----------------
# Mutate a synthetic copy of the real module; buf breaking (real source as the
# baseline) must flag the removal / renumbering.
for variant in drop-listing-id renumber-hidden-at; do
  rm -rf "$tmp/syn"; mkdir -p "$tmp/syn"
  cp -R "$SRC/platform" "$SRC/buf.yaml" "$tmp/syn/"
  if "$PY" - "$tmp/syn/$EV" "$variant" <<'PY'
import re,sys
p,v=sys.argv[1:3]
s=open(p).read()
m=re.search(r'message ReviewHidden \{.*?\n\}',s,re.S)
if not m: sys.exit(3)
b=m.group(0)
if v=="drop-listing-id": nb=re.sub(r'[^\n]*\blisting_id\b[^\n]*\n','',b)
else: nb=re.sub(r'(hidden_at\s*=\s*)3',r'\g<1>9',b)
if nb==b: sys.exit(4)
open(p,'w').write(s.replace(b,nb))
PY
  then
    if (cd "$tmp/syn" && buf breaking --against "$SRC" >"$tmp/br.out" 2>&1); then bad "breaking accepted $variant"
    elif [ -s "$tmp/br.out" ]; then ok "breaking rejects $variant"
    else bad "breaking $variant: non-zero but no findings"; fi
  else bad "breaking $variant: could not build synthetic tree (ReviewHidden missing from source?)"; fi
done

# --- Scenario: Source protos lint clean ---------------------------------
# (lint alone is green at base; require ReviewHidden to exist so it covers the new message)
if (cd "$SRC" && buf lint >"$tmp/lint.out" 2>&1) && [ -n "$got" ]; then ok "buf lint clean incl. ReviewHidden"
else bad "buf lint / ReviewHidden: $(head -3 "$tmp/lint.out" | tr '\n' ' ') ${got:+}${got:-(ReviewHidden absent)}"; fi

# --- Scenario: Catalogue has 18 actions ---------------------------------
if out="$(check_catalogue "$SRC/$AU")"; then ok "catalogue has 18 actions incl. voucher.admin_create"
else bad "catalogue: $out"; fi

# --- Scenario: Audit wire format is unchanged (guard) -------------------
cur="$(cd "$SRC" && buf build --path "$AU" --exclude-source-info -o -#format=json 2>&1)"
base="$(buf build "$BASE_URL" --path "$AU" --exclude-source-info -o -#format=json 2>&1)"
if [ -n "$cur" ] && [ "$cur" = "$base" ]; then ok "audit.proto descriptor identical to $BASE_REF"
else bad "audit.proto descriptor differs from $BASE_REF (or build failed)"; fi

# --- Scenario: Catalogue count mismatch is rejected ---------------------
# synthetic file: header (18) over a 17-action list
cat > "$tmp/aud17.proto" <<'P'
// Action catalogue (18):
//   review.hide, kyc.review, dispute.resolve, listing.admin_update,
//   listing.admin_delete, order.force_fail, order.admin_status_update,
//   return.admin_status_update, shipment.admin_create, payment.admin_refund,
//   voucher.platform_create, flash_sale.admin_create, ad_campaign.admin_create,
//   listing.moderate, user.set_status, report.resolve, return.dispute_refund
message WriteAuditEventRequest {}
P
if out="$(check_catalogue "$tmp/aud17.proto")"; then bad "catalogue (18) over 17 actions accepted"
elif echo "$out" | grep -qi mismatch; then ok "catalogue count mismatch rejected"
else bad "catalogue mismatch rejected without naming it: $out"; fi

# --- Scenario: Generated ReviewHidden type exists in consumers ----------
# Uses local plugins when present (BSR rate limits), the template otherwise.
tpl="$SRC/buf.gen.yaml"
if command -v protoc-gen-go >/dev/null 2>&1 && command -v protoc-gen-go-grpc >/dev/null 2>&1 && command -v protoc-gen-connect-go >/dev/null 2>&1; then
  tpl="$tmp/go.gen.yaml"
  sed -E -e 's#remote: buf.build/protocolbuffers/go.*#local: protoc-gen-go#' \
      -e 's#remote: buf.build/grpc/go.*#local: protoc-gen-go-grpc#' \
      -e 's#remote: buf.build/connectrpc/go.*#local: protoc-gen-connect-go#' "$SRC/buf.gen.yaml" > "$tpl"
fi
if ! (cd "$SRC" && buf generate --template "$tpl" >"$tmp/g.out" 2>&1); then bad "buf generate: $(head -3 "$tmp/g.out" | tr '\n' ' ')"
else
  gf="$ROOT/packages/go/gen/$EV"; gf="${gf%.proto}.pb.go"
  miss=""
  for pat in 'type ReviewHidden struct' 'ReviewHidden) GetReviewId()' 'ReviewHidden) GetListingId()' 'ReviewHidden) GetHiddenAt()'; do
    grep -q "$pat" "$gf" 2>/dev/null || miss="$miss [$pat]"
  done
  if [ -n "$miss" ]; then bad "generated Go code lacks:$miss"; fi
  for r in contexts/community/engagement contexts/analytics/analytics; do
    if (cd "$ROOT" && go build "./$r/..." >"$tmp/b.out" 2>&1); then ok "generated ReviewHidden, go build of $r ok"
    else bad "go build $r: $(head -3 "$tmp/b.out" | tr '\n' ' ')"; fi
  done
fi

exit $fail

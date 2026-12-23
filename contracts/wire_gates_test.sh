#!/usr/bin/env bash
set -u
here="$(cd "$(dirname "$0")" && pwd)"
ROOT="${REPO_ROOT:-$(cd "$here/.." && pwd)}"
SRC_MOD="$ROOT/contracts"
BASE_REF="${BASE_REF:-origin/main}"
FE_CONTRACT="$ROOT/fe-platform/packages/contract"
FE_GEN="$FE_CONTRACT/src/generated/platform"

ORDER="platform/order/v1/order.proto"
PAYMENT="platform/payment/v1/payment.proto"
PROMOTION="platform/promotion/v1/promotion.proto"
LISTING="platform/listing/v1/listing.proto"
SEARCH="platform/search/v1/search.proto"
ANALYTICS="platform/analytics/v1/analytics.proto"

fail=0
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT

renum() {
  local label="$1" rel="$2" expr="$3" name="$4"
  rm -rf "$tmp/mod"; mkdir -p "$tmp/mod"; cp -R "$SRC_MOD/buf.yaml" "$SRC_MOD/platform" "$tmp/mod/"
  if sed -i.bak -E "$expr" "$tmp/mod/$rel" && ! cmp -s "$tmp/mod/$rel" "$SRC_MOD/$rel"; then
    if (cd "$tmp/mod" && buf breaking --against "$SRC_MOD") >"$tmp/renum.out" 2>&1; then echo "FAIL renumbering $label accepted by buf breaking"; fail=1
    elif grep -q "$name" "$tmp/renum.out"; then echo "ok   renumbering $label rejected and names $name"
    else echo "FAIL renumbering $label rejected without naming $name: $(head -3 "$tmp/renum.out" | tr '\n' ' ')"; fail=1; fi
  else echo "FAIL renumbering $label: could not mutate scratch copy (element missing from source)"; fail=1; fi
}

renum "GetDemandForecastResponse.generated_at" "$ANALYTICS" '/^message GetDemandForecastResponse /,/^}/ s/(generated_at = )8;/\118;/' "generated_at"
renum "SearchHit.stock" "$SEARCH" '/^message SearchHit /,/^}/ s/(stock = )3;/\18;/' "SearchHit"
renum "DELETED" "$LISTING" 's/(LISTING_STATUS_DELETED = )7;/\18;/' "ListingStatus"
renum "listing_ids" "$SEARCH" '/^message GetListingStockRequest /,/^}/ s/(listing_ids = )1;/\19;/' "listing_ids"
renum "ListingStock.listing_id" "$SEARCH" '/^message ListingStock /,/^}/ s/(listing_id = )1;/\19;/' "listing_id"
renum "ListingStock.stock" "$SEARCH" '/^message ListingStock /,/^}/ s/(stock = )2;/\19;/' "stock"
renum "listings" "$SEARCH" '/^message GetListingStockResponse /,/^}/ s/(listings = )1;/\19;/' "listings"
renum "items_subtotal" "$ORDER" '/^message OrderPaidEvent /,/^}/ s/(items_subtotal = )9;/\119;/' "items_subtotal"
renum "COMMISSION" "$PAYMENT" 's/(WALLET_TRANSACTION_TYPE_COMMISSION = )4;/\114;/' "WalletTransactionType"
renum "ChargeSellerFeeRequest.amount" "$PAYMENT" '/^message ChargeSellerFeeRequest /,/^}/ s/(amount = )2;/\119;/' "amount"
renum "term_days" "$PROMOTION" '/^message Plan /,/^}/ s/(term_days = )5;/\119;/' "term_days"
renum "impression_token" "$PROMOTION" '/^message SponsoredSlot /,/^}/ s/(impression_token = )3;/\119;/' "impression_token"
renum "PAUSED_BUDGET" "$PROMOTION" 's/(AD_CAMPAIGN_STATUS_PAUSED_BUDGET = )4;/\114;/' "AdCampaignStatus"
renum "FlashSaleCampaign.seller_id" "$PROMOTION" '/^message FlashSaleCampaign /,/^}/ s/(seller_id = )11;/\119;/' "seller_id"
renum "ListMyListingsRequest.statuses" "$LISTING" '/^message ListMyListingsRequest /,/^}/ s/(statuses = )2;/\19;/' "statuses"
renum "ListMyListingsRequest.query" "$LISTING" '/^message ListMyListingsRequest /,/^}/ s/(query = )3;/\19;/' "query"

fe_ok=1
(cd "$FE_CONTRACT" && PATH="$ROOT/node_modules/.bin:$PATH" buf generate) >"$tmp/fe.out" 2>&1 || { echo "FAIL fe-platform contract: codegen: $(head -3 "$tmp/fe.out" | tr '\n' ' ')"; fail=1; fe_ok=0; }
fe_has() { grep -q "$2" "$FE_GEN/$1" 2>/dev/null || { echo "FAIL fe-platform contract: $1 lacks $2"; fail=1; fe_ok=0; }; }
fe_has order/v1/order_connect.ts addBundleToCart
fe_has order/v1/order_pb.ts OrderStatusCount
fe_has listing/v1/listing_pb.ts statuses
fe_has listing/v1/listing_pb.ts query
[ "$fe_ok" = 1 ] && echo "ok   fe-platform contract exposes the seller centre contract"

if (cd "$SRC_MOD" && buf lint) >"$tmp/lint.out" 2>&1; then echo "ok   buf lint"; else echo "FAIL buf lint: $(head -3 "$tmp/lint.out" | tr '\n' ' ')"; fail=1; fi
gitdir="$(cd "$ROOT" && cd "$(git rev-parse --git-common-dir)" && pwd)"
base_sha="$(git -C "$ROOT" rev-parse -q --verify "$BASE_REF^{commit}")"
base_dir="$(dirname "$(git -C "$ROOT" ls-tree -r --full-tree --name-only "$base_sha" | grep -E '(^|/)buf\.yaml$' | head -1)")"
if [ -n "$base_sha" ] && (cd "$SRC_MOD" && buf breaking --against "$gitdir#ref=$base_sha,subdir=$base_dir") >"$tmp/brk.out" 2>&1; then echo "ok   buf breaking vs $BASE_REF"
else echo "FAIL buf breaking vs $BASE_REF: $(head -3 "$tmp/brk.out" 2>/dev/null | tr '\n' ' ')"; fail=1; fi
exit $fail

#!/usr/bin/env bash
# Seed the marketplace with realistic data through the GATEWAY (so it flows the
# full pipeline: the listing service write → Kafka → the search service index). Idempotent-ish:
# registering an existing shop is ignored; listings are always appended.
#
# Usage: GATEWAY_URL=http://localhost:8080 PER_SHOP=10 tools/seed/seed-marketplace.sh
set -euo pipefail

GW="${GATEWAY_URL:-http://localhost:8080}"
PER_SHOP="${PER_SHOP:-10}"
PASSWORD="pass123"
TERMS_VERSION="${LEGAL_TERMS_VERSION:-2026-11}"
PRIVACY_VERSION="${PRIVACY_POLICY_VERSION:-2026-11}"
SHOPS=("0900000131|Shop Thanh Lý" "0900000132|Shop Điện Máy" "0900000133|Shop Thời Trang")

# Product name pools by loose category.
declare -a PHONES=("iPhone 13" "iPhone 14 Pro" "Samsung Galaxy S23" "Xiaomi Redmi Note 12" "Oppo Reno8" "Vivo Y36" "Realme C55")
declare -a LAPTOPS=("MacBook Pro M2" "MacBook Air M1" "Dell XPS 13" "Asus ROG Strix" "Lenovo ThinkPad X1" "HP Pavilion 15" "Acer Nitro 5")
declare -a VEHICLES=("Honda Wave Alpha" "Yamaha Exciter 155" "Honda SH Mode" "Xe đạp thể thao Giant" "Vespa Sprint")
declare -a FASHION=("Áo khoác dù nam" "Giày Nike Air Force" "Túi xách nữ da" "Đồng hồ Casio" "Balo laptop chống sốc")
declare -a HOME=("Nồi chiên không dầu Lock&Lock" "Máy lọc nước Kangaroo" "Quạt điều hòa Sunhouse" "Robot hút bụi Xiaomi" "Bếp từ đôi")
declare -a CONDITIONS=("mới 100%" "likenew 99%" "đã qua sử dụng" "chính hãng còn bảo hành" "fullbox")

ALL=("${PHONES[@]}" "${LAPTOPS[@]}" "${VEHICLES[@]}" "${FASHION[@]}" "${HOME[@]}")

login() { # phone, display name -> token (register first, ignore if exists)
  local phone="$1" name="$2"
  curl -s "$GW/platform.identity.v1.AuthService/Register" -H 'Content-Type: application/json' \
    -d "{\"phone\":\"$phone\",\"displayName\":\"$name\",\"password\":\"$PASSWORD\",\"role\":\"seller\",\"termsVersion\":\"$TERMS_VERSION\",\"privacyVersion\":\"$PRIVACY_VERSION\"}" >/dev/null || true
  curl -s "$GW/platform.identity.v1.AuthService/Login" -H 'Content-Type: application/json' \
    -d "{\"identifier\":\"$phone\",\"password\":\"$PASSWORD\"}" | grep -o '"token":"[^"]*"' | cut -d'"' -f4
}

ADMIN_EMAIL="${ADMIN_EMAIL:-admin@agora.test}"
ADMIN_PASSWORD="${ADMIN_PASSWORD:-admin-dev-password-123}"
S3_ENDPOINT="${KYC_S3_ENDPOINT:-http://localhost:9000}"
VSVC="$GW/platform.verification.v1.VerificationService"

json_field() { { grep -o "\"$1\":\"[^\"]*\"" || true; } | head -1 | cut -d'"' -f4; }

verify_seller() { # token -> KYC verified through the real RPC sequence, idempotent
  local token="$1" status grant url ref host path_q sub
  status="$(curl -s "$VSVC/GetVerificationStatus" -H 'Content-Type: application/json' -H "Authorization: bearer $token" -d '{}' | json_field status)"
  [ "$status" = "VERIFICATION_STATUS_VERIFIED" ] && return 0
  local body="agora-seed-kyc"
  grant="$(curl -s "$VSVC/CreateKycUploadUrl" -H 'Content-Type: application/json' -H "Authorization: bearer $token" \
    -d "{\"contentType\":\"image/jpeg\",\"sizeBytes\":${#body}}")"
  url="$(echo "$grant" | json_field uploadUrl)"; ref="$(echo "$grant" | json_field docRef)"
  [ -z "$ref" ] && { echo "! no KYC upload slot"; return 1; }
  host="$(echo "$url" | sed -E 's#^[a-z]+://([^/]+)/.*#\1#')"
  path_q="$(echo "$url" | sed -E 's#^[a-z]+://[^/]+(/.*)$#\1#')"
  curl -s -o /dev/null -X PUT -H "Host: $host" -H 'Content-Type: image/jpeg' --data-binary "$body" "$S3_ENDPOINT$path_q"
  sub="$(curl -s "$VSVC/SubmitKyc" -H 'Content-Type: application/json' -H "Authorization: bearer $token" \
    -d "{\"documentType\":\"KYC_DOCUMENT_TYPE_NATIONAL_ID\",\"docRef\":\"$ref\"}" | json_field id)"
  [ -z "$sub" ] && { echo "! SubmitKyc failed"; return 1; }
  curl -s -o /dev/null "$VSVC/ReviewKyc" -H 'Content-Type: application/json' -H "Authorization: bearer $ADMIN_TOKEN" \
    -d "{\"id\":\"$sub\",\"reviewDecision\":\"KYC_DECISION_APPROVE\"}"
}

open_shop() { # token, name -> a shop with that name exists; the answer is printed when it does not
  local answer
  answer="$(curl -s "$GW/platform.shop.v1.ShopService/CreateShop" -H 'Content-Type: application/json' -H "Authorization: bearer $1" \
    -d "{\"name\":\"$2\",\"province\":\"PROVINCE_HA_NOI\",\"wardCode\":\"00008\"}")" || true
  [ -n "$(echo "$answer" | json_field shopId)" ] || { echo "! could not open a shop for $2: $answer" >&2; return 1; }
}

ADMIN_TOKEN="$(curl -s "$GW/platform.identity.v1.AuthService/Login" -H 'Content-Type: application/json' \
  -d "{\"identifier\":\"$ADMIN_EMAIL\",\"password\":\"$ADMIN_PASSWORD\"}" | json_field token)"

created=0
for entry in "${SHOPS[@]}"; do
  shop="${entry#*|}"
  token="$(login "${entry%%|*}" "$shop")"
  [ -z "$token" ] && { echo "! could not log in $shop"; continue; }
  open_shop "$token" "$shop" || exit 1
  verify_seller "$token" || echo "! could not verify $shop"
  added=0
  for _ in $(seq 1 "$PER_SHOP"); do
    name="${ALL[$((RANDOM % ${#ALL[@]}))]}"
    cond="${CONDITIONS[$((RANDOM % ${#CONDITIONS[@]}))]}"
    title="$name"
    desc="$name - $cond, giá tốt tại $shop"
    price=$(( (RANDOM % 40 + 1) * 500000 ))     # 0.5M .. 20M
    status="LISTING_STATUS_PUBLISHED"
    [ $((RANDOM % 6)) -eq 0 ] && status="LISTING_STATUS_DRAFT"  # ~1/6 drafts
    answer="$(curl -s "$GW/platform.listing.v1.ListingService/CreateListing" \
      -H 'Content-Type: application/json' -H "Authorization: bearer $token" \
      -d "{\"listing\":{\"title\":\"$title\",\"description\":\"$desc\",\"price\":$price,\"currency\":\"VND\",\"stock\":20,\"status\":\"$status\"}}")"
    id="$(echo "$answer" | json_field id)"
    [ -z "$id" ] && { echo "! $shop: $(echo "$answer" | json_field message)"; break; }
    if [ "$status" = "LISTING_STATUS_PUBLISHED" ]; then
      curl -s -o /dev/null "$GW/platform.listing.v1.ListingService/ModerateListing" \
        -H 'Content-Type: application/json' -H "Authorization: bearer $ADMIN_TOKEN" \
        -d "{\"listingId\":\"$id\",\"decision\":\"MODERATION_DECISION_APPROVE\"}"
    fi
    created=$((created + 1)); added=$((added + 1))
  done
  echo "seeded $added listings for $shop"
done
echo "done: $created listings created via $GW"

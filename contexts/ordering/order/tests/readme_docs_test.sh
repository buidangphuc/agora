#!/usr/bin/env bash
# task 11 (order-receipt-completion) + task 1.8 (order-go-sdk-v1): README documents the migrated service.
set -u
d="$(dirname "$0")/.."
f="$d/README.md"; rc=0
need() { grep -qF -- "$1" "$f" || { echo "FAIL: README missing: $1"; rc=1; }; }
gone() { grep -qF -- "$1" "$f" && { echo "FAIL: README still mentions: $1"; rc=1; }; return 0; }
for k in AUTO_COMPLETE_AFTER OrderCompleted; do need "$k"; done
for k in "contexts/ordering/migrations/order" "agora-ordering-migrations" "liveness" "0001_initial" "PreSync" "7 days" \
  "audit trail unavailable" "internal/rpc" "internal/order" "internal/store" "internal/events" \
  "GRPC_REFLECTION_ENABLED" "UPSTREAM_PROMOTION_ADDR" "UPSTREAM_AUDIT_ADDR"; do need "$k"; done
for k in DATABASE_ENABLED KAFKA_ENABLED OUTBOX_ENABLED FEATURE_FLAGS_ENABLED "in-memory" "internal/handler" \
  "internal/service" "internal/repository" "internal/consumer" "internal/bootstrap" "internal/grpcserver" "internal/interceptor"; do gone "$k"; done
grep -qi "ignored without .UPSTREAM_PROMOTION_ADDR\|no vouchers" "$f" && { echo "FAIL: README keeps promotion-less voucher mode"; rc=1; }
grep -q "GRPC_REFLECTION_ENABLED. | .false" "$f" || { echo "FAIL: README must show reflection default false"; rc=1; }
exit $rc

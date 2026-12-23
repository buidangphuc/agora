## 1. Code track

- [x] 1.1 Red tests: shipment created by `UpdateOrderStatus`, no invented tracking code, duplicate refused
- [x] 1.2 Migration 0032 and one shared ship step for `CreateShipment` and `UpdateOrderStatus`
- [x] 1.3 Red tests: partial refund keeps the count, concurrent partial refunds reverse it once
- [x] 1.4 Compare refunded returns with the goods value under the order row lock
- [x] 1.5 Seller app: reason text for a tracking number already in use
- [x] 1.6 README and FEATURES.yaml

## 2. Verification

- [x] 2.1 `gofmt`, `go vet ./...` and `go test ./...` green in `order`
- [x] 2.2 `npm run check` and `npm run build` green in `seller`
- [x] 2.3 `openspec validate order-shipment-and-partial-refund --strict` and `spec_sync.py order-shipment-and-partial-refund --strict`
- [x] 2.4 e2e green in the full run at the end of the agora next plan (2026-12-23, full run of track D)

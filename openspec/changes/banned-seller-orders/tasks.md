## 1. Contract

- [x] 1.1 Red descriptor tests, then `CANCEL_REASON_SELLER_UNAVAILABLE`

## 2. Order

- [x] 2.1 A cancel calls promotion only for an owed flash release
- [x] 2.2 The stale checkout sweep stops calling promotion after the first missing answer
- [x] 2.3 Migration 0003 and the stored status, deleted by the user erasure
- [x] 2.4 `UserStatusChanged` in the `identity.events` handler
- [x] 2.5 Transition table: the enforcement actor
- [x] 2.6 Ban pass in the lifecycle sweep, with the race tests against shipping and payment
- [x] 2.7 No payment reminder for an order of a banned seller
- [x] 2.8 README, CONTEXT_MAP and FEATURES.yaml

## 3. Payment and notification

- [x] 3.1 Settlement tests with the new reason
- [x] 3.2 Buyer notification

## 4. Web

- [x] 4.1 Buyer: neutral reason on the order detail
- [x] 4.2 Admin: warning in the status form

## 5. e2e

- [x] 5.1 [e2e] capability: order-lifecycle-guards scenario: "Seller ban: A ban ends the seller's unshipped orders and no other order"
- [x] 5.2 [e2e] capability: order-lifecycle-guards scenario: "Seller ban: A suspended seller keeps the unshipped orders"

## 6. Verification

- [x] 6.1 `gofmt`, `go vet` and `go test` green in `contracts`, `order`, `payment` and `notification`
- [x] 6.2 `npm run check` and `npm run build` green in `buyer` and `admin`
- [x] 6.3 `openspec validate banned-seller-orders --strict` and `spec_sync.py banned-seller-orders --strict`
- [ ] 6.4 e2e green for `order/banned_seller_orders.feature` and the order, cancel and enforcement features

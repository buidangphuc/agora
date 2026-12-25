## 1. Contract

- [x] 1.1 Red descriptor test, then `OrderShipReminder`

## 2. Order

- [x] 2.1 Migration 0004: the stamp and its index
- [x] 2.2 Late shipment read and once-only stamp with the outbox row, on Postgres and in the fake
- [x] 2.3 The pass in the lifecycle sweep, wired in the service
- [x] 2.4 README and FEATURES.yaml
- [x] 2.5 `order-receipt-completion`: a passed ship-by date writes the reminder and nothing else

## 3. Notification

- [x] 3.1 The shipped notification without a tracking code
- [x] 3.2 The reminder to the seller
- [x] 3.3 `payment` and `analytics` skip the new type

## 4. Web

- [x] 4.1 Shared order view: bundle id and discount per line
- [x] 4.2 Seller: bundle lines on the order page and the packing slip
- [x] 4.3 Buyer: the shared checkout label

## 5. e2e

- [x] 5.1 [e2e] capability: notification-order-work scenario: "Order work: A late seller is reminded once and ships without a tracking code"

## 6. Verification

- [x] 6.1 `openspec validate order-visibility-fixes --strict` and `spec_sync.py order-visibility-fixes --strict`
- [x] 6.2 Gate jobs `specs`, `features`, `repo`, `proto`, `tdd`, `go` and `web`; in `go` only `TestRevenueIsTheSumOfEveryPaidLineHoweverTheEventsArrive` of `analytics` is red, which fails without this change too

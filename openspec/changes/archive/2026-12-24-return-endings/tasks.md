## 1. Contract

- [x] 1.1 Red descriptor tests, then `RETURN_STATUS_SETTLED_OUTSIDE` and `OrderReturn.auto_refund_at`

## 2. Order

- [x] 2.1 `RETURN_AUTO_REFUND_AFTER`: config test, setting, README, e2e overlay value
- [x] 2.2 Migration 0002 and the deadline stamp in both writes that approve, cleared by every other move
- [x] 2.3 Transition table: the system refund and the outside settlement
- [x] 2.4 Refund pass in the lifecycle sweep, with the race test against seller answers
- [x] 2.5 Paid check in the store, `UpdateReturnStatus` to SETTLED_OUTSIDE, date on the wire, admin audit
- [x] 2.6 Sold count for outside settlements, before and after completion
- [x] 2.7 Obligations per party
- [x] 2.8 Dispute consumer treats an outside settlement as closed
- [x] 2.9 README and FEATURES.yaml

## 3. Web

- [x] 3.1 `packages/web/contract`: status text, `mapReturn` with the date
- [x] 3.2 Badge maps of both apps
- [x] 3.3 Seller: refund date, `Đã hoàn tiền ngoài hệ thống` action in place of the COD note, server action
- [x] 3.4 Buyer: refund date and label
- [x] 3.5 FEATURES.yaml of the apps

## 4. e2e

- [x] 4.1 [e2e] capability: return-refund-settlement scenario: "Return endings: A silent seller's approved return reaches the buyer's payment"
- [x] 4.2 [e2e] capability: order-user-obligations scenario: "Return endings: A closed cash-on-delivery return is no obligation of either party"

## 5. Verification

- [x] 5.1 `gofmt`, `go vet` and `go test ./...` green in `order` and `contracts`
- [x] 5.2 `npm run check` and `npm run build` green in `buyer` and `seller`
- [x] 5.3 `openspec validate return-endings --strict` and `spec_sync.py return-endings --strict`
- [x] 5.4 e2e green for the return, dispute and obligations features

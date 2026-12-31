Needs `payment-answers-contract`. Runs beside `undo-reconciliation` and `order-reads-answers`, before `undo-answers`.

## 1. Funds

- [x] 1.1 Red: `store/holdback_test.go` with the tests of the `VERIFIED BY` lines, sales written through `books` (integration)
- [x] 1.2 `queryFunds`, `Balance`, `PayoutObligations`; `store/fake/ledger.go` on batches; `TestFundsOfAManyOrderSellerAreFast` (integration)

## 2. Payouts and fees

- [x] 2.1 Red: `store/payout_tx_test.go`, `store/ledger_fee_integration_test.go`: batches in the place of rows, the payout without its batch (integration)
- [x] 2.2 `payout_tx.go`, `seller_fee.go`, `fake/payout_tx.go`

## 3. Lists and views

- [x] 3.1 Red: `store/ledger_lines_test.go` (every kind and account has a line or is named as none; property: lines add up to the balance), `rpc/wallet_ledger_test.go`, `rpc/get_order_settlement_test.go`, `store/xu_income_test.go` (unit, property, integration)
- [x] 3.2 `ledger_lines.go`, `ListEntries`, `order_settlement.go`, `xu_income.go`; the functions that the old writers call stay (design, "Writes")

## 4. Codes

- [x] 4.1 Red: `events/account_status_test.go` with every value of `UserStatus`; `sqlguard` over the files of this change (unit)
- [x] 4.2 The enums of the contract in `store/wallet.go`, `account_status.go`, `obligations.go`

## 5. Apps

- [x] 5.1 Red then green: `OrderSettlementCard.test.tsx`, `apps/seller/src/lib/gateway/payment.test.ts`, `PaymentView.test.tsx` with a compensation and a voucher part (vitest, axe)

## 6. Manifests and proof

- [x] 6.1 `FEATURES.yaml` of `payment`, `seller` and `admin`: one entry per scenario; entries of the store rules that go, with the commit trailer `Counts-Fall`
- [x] 6.2 README of `payment`: wallet, hold, payouts, fees
- [ ] 6.3 `go vet ./contexts/payment/...`; the tests of this change green; `make check UNIT=payment` with no other red test than those that the design names; `npm run check` in the two apps
- [x] 6.4 `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

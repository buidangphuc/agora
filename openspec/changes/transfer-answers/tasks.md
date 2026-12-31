Needs `undo-answers`. Runs beside `order-reads-answers`. Group 3 can run beside 1 and 2.

## 1. Transfers and late money

- [ ] 1.1 Red: `payment/provider_refund_test.go`, `payment/late_money_test.go`, the race of a sweep and a booking in `store/undo_booking_pg_test.go` (integration)
- [ ] 1.2 `store/undo_progress.go`; `SaveRefundTry`, `DecideProviderRefund` and `SettleReceipt` with the answer in their transaction; `payment_id` with the late money
- [ ] 1.3 Red then green: `rpc/payment_refunds_test.go`: a plain unpaid cancel lists no refund, late money lists one
- [ ] 1.4 The gauge, `store/refund_metrics_test.go` (integration)

## 2. The bank reference and the codes

- [ ] 2.1 Red then green: `rpc/provider_refund_test.go`: `bank_reference` in the RPC, the list and the audit entry
- [ ] 2.1a The migration that adds `provider_refunds_by_hand_check`, up and down, with `store/schema_pg_test.go` (integration)
- [ ] 2.2 `store/words.go`, the enums and sets of the files of this change; `store/sql_words_test.go` over the whole unit (unit)

## 3. Admin

- [ ] 3.1 Red then green: `RefundsView.test.tsx`, `refundActions.test.ts` (vitest, axe)

## 4. Manifests and proof

- [ ] 4.1 `FEATURES.yaml` of `payment` and `admin`, one entry per scenario; README of `payment`: transfers and their answers
- [ ] 4.2 `make check UNIT=payment` green with no skipped test; `npm run check` in `apps/admin`
- [ ] 4.3 `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

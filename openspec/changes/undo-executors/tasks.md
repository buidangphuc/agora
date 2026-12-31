## 1. Payment

- [x] 1.1 Red: `settlement/goodwill_test.go` with the tests of the `VERIFIED BY` lines (unit with the fake; the refund of 0 and the credit after the undo also with a real store)
- [x] 1.2 Migration `0005_goodwill_refunds` up and down (integration, `store/schema_pg_test.go`)
- [x] 1.3 `BookUndo`, `impossibleUndo`, `classify`, `BookUndo` in `Applier`; `store/fake`
- [x] 1.4 Red: rows with `goods_paid` 0 in `store/undo_targets_test.go`; then the first rule of `refundTargets` (unit)
- [x] 1.5 Goodwill refunds in the generators of `settlement/undo_property_test.go` and `store/undo_agreement_test.go` with and without vouchers that paid all goods (property)
- [x] 1.6 Red then green: `return_refund` by `undo_id`, `reconcile/money_test.go` `TestAGoodwillRefundWithoutABookingIsFound` (integration)

## 2. Promotion

- [ ] 2.1 Red: `voucher/voucher_test.go` and `voucher/voucher_concurrency_test.go` with the tests of the `VERIFIED BY` lines; `TestCommitReleaseRaceHasOneWinner` expects one end state (unit, integration)
- [ ] 2.2 Migration `0004_voucher_used_check` up and down; `Release` in `store/reservation.go` and in the in-memory store; the comments in `voucher/voucher_reserve.go` and `promotion.proto`. `TestNoSQLOfTheServiceTypesACodeValue` stays green

## 3. Proof and docs

- [ ] 3.1 `make check UNIT=payment` and `make check UNIT=promotion` with no skipped test
- [ ] 3.2 `FEATURES.yaml` of both units: one entry per new scenario, `status: not-testable`, tag `undo-executors`; the text of the changed ones
- [ ] 3.3 README of `promotion` (redemption) and of `payment` (table of refund keys)
- [ ] 3.4 `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

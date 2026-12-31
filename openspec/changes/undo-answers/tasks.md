Needs `undo-reconciliation` and `balanced-ledger`. Runs beside `order-reads-answers`. 1 first; 2 to 4 one after another.

## 1. e2e track

- [ ] 1.1 Red: `features/payment/undo_answers.feature` with its steps, the edits of the table "e2e"; `pytest --collect-only`

## 2. Booking and answers

- [ ] 2.1 Red: `settlement/undo_answer_test.go`, `settlement/undo_test.go`, `settlement/goodwill_test.go`, `settlement/agora_bears_test.go`: every row of "Worked numbers", every code, every channel, a cash order without xu and voucher (unit with the fake, integration with Postgres)
- [ ] 2.2 Red: `store/undo_booking_pg_test.go`: races of the table, a failed write at each step, a booked undo with other parts (integration)
- [ ] 2.3 `store/undo.go`, `store/undo_ledger.go`, the `AnswerFn` on `events.BuildUndoMoneyChanged`, the handler with its two new types, `ErrUndoDiffers`; `CancelUnpaid` in the transaction of its caller
- [ ] 2.4 The credits with the undos before them; the repeated event after a change of the rate; the event without a breakdown is parked (integration)
- [ ] 2.5 Red then green: `CreatePaidTx` after a booked cancel (`settlement/zero_total_test.go`, integration)
- [ ] 2.6 The list "What goes" of the design. The tests that call the old functions are ported before their function goes. Main specs that this change does not touch name tests such as `TestApplyRefund_TwoRefundsBeforeTheCredit`: they keep their names and run on `BookUndo`; `tools/asdlc/spec_proofs.py` finds a lost one

## 3. Series

- [ ] 3.1 `settlement/undo_property_test.go` and `store/undo_agreement_test.go` with refusals, retries, bearers, cash states, cash orders without xu and voucher and the credit at any place; the comparison after every step (property)
- [ ] 3.2 `settlement/order_seam_test.go` on `contracts/testdata/undo-series.json`: no refusal, every payment undone in full reads REFUNDED; once with 60000 orders through `UNDO_SERIES_FILE`, the result in the record of the wave (property, as in step M2)

## 4. Reads and codes

- [ ] 4.1 Red then green: `rpc/payment_refunds_test.go` on `payment_undos`; the join of `ListProviderRefunds`
- [ ] 4.2 Enums and sets of the files of this change; `sqlguard` over them

## 5. Manifests and proof

- [ ] 5.1 `contracts/event_types_contract_test.go`: `payment` reads `UndoMoneyRepeated` and `UndoProgressed`
- [ ] 5.2 `FEATURES.yaml` of `payment`; README of `payment`: events, undos, refusals, lock order
- [ ] 5.3 `make check UNIT=payment` green with no skipped test: the tests that were red in `undo-reconciliation` and `balanced-ledger` are green here
- [ ] 5.4 `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

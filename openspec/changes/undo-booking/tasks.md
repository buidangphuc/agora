## 1. Store

- [x] 1.1 Red: table test of `refundTargets` with the worked example of the design, the free order and the unseen direct refund (unit, `store/clawback_test.go`)
- [x] 1.2 Migration `0004_undo_parts` up and down; the columns in `refundColumns`, `scanRefund` and `recordRefund` (integration, `schema_pg_test.go`)
- [x] 1.3 `UndoSums`, `RefundRequest.Value` and `Undo`, `Plan` in clamp mode, `refundTargets`, the new `RefundEntries` in `bookRefund`, `bookEarlyRefunds` and `store/fake`; every present test of a direct refund stays green unchanged (unit)

## 2. Consumer

- [x] 2.1 Red: `settlement/undo_test.go`, the tests of the `VERIFIED BY` lines (unit with the fake; the replay in both orders and the credit after the undo also with a real store)
- [x] 2.2 Red: `settlement/undo_property_test.go`: random series end at 0 (property)
- [x] 2.3 `payment/undo.go`, `handleUndoDecided`, the interface `UndoBooker`; `UndoDecided` in the list of `contexts/payment/payment` in `contracts/event_types_contract_test.go` (contract)

## 3. Reconciliation

- [x] 3.1 Red: `TestRefundsByGoodsAndByValueAreBothRight` and undos in `TestConsistentBooksGiveNoItem` (integration, real store)
- [x] 3.2 The second read and the fold in `store/reconcile.go`

- [x] 3.3 A direct refund that `order` had not seen counts to the goods: `undo_value_undone` in 0004, `refundTargets`, tests on both stores
- [x] 3.4 Only direct refunds count as unseen (`RefundSums.Direct`), so an undo booked after a later one takes nothing for it; the unseen shipping voucher is a named limit

## 4. Proof and docs

- [x] 4.1 `make check UNIT=payment` with no skipped test. It needs Docker: run it when the disk has room, and before the merge
- [x] 4.2 `FEATURES.yaml` of `payment`: one entry per new scenario next to `payment.cod-claims-a-settlement-outside-moves-no-money`, `status: not-testable`, tag `undo-booking`; the present entries of the four modified capabilities keep their ids. No e2e feature changes here: `order` does not write the event yet
- [x] 4.3 `contexts/payment/payment/README.md` (table of refund keys at line 148, consumed events at 64, share reversal at 117), `docs/architecture/DATA_ARCHITECTURE.md`, `docs/runbooks/reconciliation.md` (`refund_entry`)
- [x] 4.4 `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

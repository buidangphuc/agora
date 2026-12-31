## Why

A return paid online and one paid in cash are two processes with two final statuses, and the cash one ends when the seller claims that he paid. A seller who stays silent about the cash is paid his platform share, and
nobody but the buyer follows it. `order` also keeps no record of what a cancel or a return took back. This is the second half of step M2 of `plans/money-flows/plan.md` (ADR-0029, finding 3).

## What Changes

- Every cancel and every decided return writes one row in `order_undos` with final amounts and sends `UndoDecided`, before the older events, which stay. Direct refunds of `payment` count as undone.
- Goods and shipping that were paid and that are undone are columns of the order with a CHECK. They replace the sums over returns.
- `DecideReturn` (approve, reject, refund now) replaces `UpdateReturnStatus`, for online and cash returns. The system decides both 72 hours after the approval. The final status is `REFUND_DECIDED`.
- The cash of a return has its own states: owed, reported as paid, owed by ruling, done, closed. The seller reports, the buyer confirms, staff close with a note.
- Open cash holds the release of the order and blocks the deletion of the seller's account.
- A ruling decides the refund in one transaction instead of two.
- **BREAKING** (contract, no production): `UpdateReturnStatus`, `RETURN_STATUS_REFUNDED` and `RETURN_STATUS_SETTLED_OUTSIDE` go in the last task.

## Capabilities

### New Capabilities
- `undo-record`: the row, the caps and the decision of an undo in `order`.
- `cash-refund-claims`: the states of the cash of a decided return and who moves them.

### Modified Capabilities
- `return-refund-settlement`, `cod-platform-share`, `order-dispute-refund`: one decision for both ways of paying, one transaction for a ruling.
- `order-receipt-completion`, `order-user-obligations`, `order-user-erasure`: release, dispute, account deletion and masking follow the cash.
- `seller-cod-flags`, `order-listing-sales`, `money-reconciliation`, `order-direct-refunds`, `order-facts`, `order-lifecycle-guards`: read the undo instead of the old statuses.
- `order-admin-audit`, `order-staff-access`, `order-service-runtime`, `return-read-access`: the new calls.
- `seller-return-refund-ui`, `dispute-cases-ui`, `ui-orders`, `frontend-quality`: the new status, the buttons, one refusal less.

## Impact

`contexts/ordering/order`, `contexts/ordering/migrations/order/0006_order_undos`, `packages/go/pkg/{undocalc,auditx}`, `edge/gateway`, `apps/{buyer,seller,admin}`, `packages/web/contract`, `contracts` (last task), `e2e`,
docs. No new topic, setting or call between services. `analytics`, `notification`, `referral` and `promotion` are not edited.

## Non-goals

- `CreateGoodwillRefund`, the voucher rule, xu of online undos through `order`, new readers in `analytics`, `notification` and `referral`, removal of the older events (M3).
- Answers of `payment` and `booking_state` (M4). Stages, `ListOrderUndos`, `QuoteUndo`, new notices (M5). Lines, shipping by fault, restock (M6). Dispute hold, a ruling on decided cash, `cash_debts` (M7).
- A code for a rejection: no enum exists for it yet.

## Non-functional requirements

- The undo, the status, the caps and the events commit or roll back together, under the lock of the order row.
- `UndoDecided` is the first event of a decision in the outbox, with the key of the older event.
- A repeated click of seller or buyer changes nothing and is not an error.
- The sweep keeps its limit of 100 per pass; its queries use an index.
- `order` calls no other service to decide.

## Data classification

personal data: ids of buyer and seller, as today. New typed text: `cash_close_note`, written by staff; it is masked when the buyer or the seller is erased, and is neither logged, audited nor sent in an event.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Money of an order | Tampering: two decisions, or a decision and a direct refund, give back more than was paid | Lock of the order row, CHECK on `orders`, one undo per return and per cancel; `payment` cuts to what is left |
| Cash of the buyer | Repudiation: the seller says he paid | The report starts 7 days in which the buyer can dispute; the money of the order is held meanwhile |
| State of the cash | Elevation of privilege: somebody else moves it | The report is for the seller of the return, the confirmation for its buyer, the close for `return.decide`; probes in `rpc/cash_claim_test.go` |
| Action of staff | Repudiation | `return.cash_close` and `return.admin_status_update` are audited first and fail closed |

## Rollout and rollback

1. `undo-contract` and `undo-booking` are released, `payment` runs. 2. `order` with migration 0006; the development data of `order_db` and `payment_db` is reset with it. 3. Gateway and the three apps. 4. The removal of
the old contract as the last pull request.
Between 2 and 3 the old apps still approve and reject through `UpdateReturnStatus`; a refund through it answers `RETURN_STATUS_NOT_ALLOWED` until 3.
`order` cannot be rolled back across this release: migration 0006 drops five columns of `order_returns`, so the `order` image of before this release cannot run on schema 0006, and `deploy.py --rollback` of `ordering` to
it is therefore not possible. Down files are for tests only. A fault is fixed forward, in dev, with the data reset; staging is off.

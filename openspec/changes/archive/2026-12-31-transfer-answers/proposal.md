## Why

`undo-answers` tells `order` that a refund is on its way. Whether it arrived, got stuck or was paid by hand stays inside `payment`, and money that comes after an unpaid cancel goes back without a word on its undo. Staff can record a refund as paid by hand without saying by which transfer.
This is the other half of the answers of step M4 of `plans/money-flows/plan.md`, sections 6.2 and 8, payment findings 1 and 4.

## What Changes

- The answer changes with the transfer: on its way, stuck, sent again, paid, paid by hand, each in the transaction that changes the transfer.
- Money that arrives after an unpaid cancel is reported on its undo, and the buyer's payment lists it.
- A transfer paid by hand needs a bank reference; the admin dialog asks for it.
- A gauge counts failed transfers of money that belongs to no undo.
- No SQL of `payment` names a status or a type by hand; a test over the whole unit holds that.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `undo-booking`: the answer follows the money.
- `payment-cumulative-refunds`: a refund paid by hand names its transfer.
- `admin-payout-queue-ui`: the dialog asks for the bank reference and the list shows it.

## Impact

`contexts/payment/payment/internal`: `store/{provider_refund,receipt,attempt,mock_provider}.go`, new `store/{undo_progress,words,refund_metrics}.go`, `payment/{provider_refund,attempt}.go`, `rpc/provider_refund.go`, `store/fake/attempts.go`, `app/app.go`; `apps/admin` (dialog of a refund paid by hand). No migration of its own (0007 is in `payment-answers-contract`), no topic, no setting.

## Non-goals

- Booking an undo and refusing it (`undo-answers`); `order` reading the answers and the alert rules (`order-reads-answers`).
- The words of a stuck transfer for the buyer (M5: until then he reads "Đang chuyển tiền về", as today), and the raw error of the provider on the staff page (M5).

## Non-functional requirements

- The state of a transfer, of the undo and the answer change in one transaction. A crash leaves all or nothing.
- A try that fails and will be repeated sends no message.
- No answer, log line or metric holds a buyer id or a bank reference.

## Data classification

personal data: the bank reference of a refund paid by hand is an identifier of a transfer of a buyer. Staff with `refund.view` read it, it is in no event and no log, and the audit entry says only that it was given.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Buyer's money | Repudiation: a refund is marked as paid by hand and nobody can find the transfer | The bank reference is required, and the call is audited first |
| Buyer's money | Tampering: late money goes back twice, as money without an order and through the undo | One transfer for each receipt row; the undo only points to it |
| Status | Tampering: an older state of a transfer overwrites a newer one in `order` | The version rises with every change, under the row lock of the undo |
| Bank reference | Information disclosure | Never in an event, a log line or the audit entry |

## Rollout and rollback

One release with the whole step. No way back (owner, 2026-12-31); faults are fixed forward in `dev`.

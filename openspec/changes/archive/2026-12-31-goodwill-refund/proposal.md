## Why

Three services still decide what goes back to a buyer. A refund by a seller or by staff is decided in `payment`, which does not know the open returns of the order, so it can take the value of a return that waits for its answer. It can also
give a whole order back before it is shipped and leave it shippable. The xu of a paid cancel, an online return and a direct refund come back only when `payment` announces them. And a used voucher is lost when a paid order is cancelled, while
it comes back when an unpaid one is. This is the main part of step M3 of `plans/money-flows/plan.md` (ADR-0029, findings 2, 8 and 10, decisions D1 and D5).

## What Changes

- `CreateGoodwillRefund` in `order` replaces `RefundPayment` for the seller and for staff with `payment.refund`. It is one more undo: same lock, same calculation, same cap, same event.
- On a cash-on-delivery order it writes a claim on the cash, so the buyer can confirm or dispute it.
- A ruling on a rejected return gives what is left of the order. Today it is refused as a whole when 1 dong is missing, so a small refund by the seller would stop it.
- `order` returns the xu of **every** undo itself, with one mark and one sweep.
- A cancel gives the vouchers of the order back however it was paid. A platform voucher comes back when every order of its checkout is cancelled (D1).
- `order` writes `ReturnChanged` and `UndoProgressed`, and `OrderReturnsClosed` says whether all goods were undone. The older events still go out beside them.
- The admin app sends goods and shipping separately, from the payment page and, for orders paid in cash too, from the order page.
- `order` stops reading `PaymentRefunded`. `orders.direct_refunded_amount`, `orders.xu_release_owed`, `order_direct_refunds` and `OrderRefundRecorded` go.

## Capabilities

### New Capabilities
- `goodwill-refunds`: who may give money back without a request, how much, and what it writes.

### Modified Capabilities
- `undo-record`, `order-listing-sales`, `return-refund-settlement`, `order-direct-refunds`, `xu-refunds`, `checkout-xu-hold`: the goodwill undo in place of the direct refund, the xu of every undo.
- `order-lifecycle-guards`, `order-multishop-checkout`: the voucher of a cancelled order.
- `order-dispute-refund`, `order-service-runtime`: a ruling is cut to what is left, and parked only when nothing is.
- `order-receipt-completion`, `seller-cod-flags`, `order-user-erasure`: the new field of the closing event, what the flag counts, the masked note.
- `admin-refund-audit` and `payment-refund-audit-id`: retired, their rules are in `goodwill-refunds`.
- `finance-staff-access`, `order-staff-access`, `admin-finance-lookup-ui`: right, button and form move with the refund.

## Impact

`contexts/ordering/order`, `contexts/ordering/migrations/order/0008_goodwill_refunds`, `edge/gateway`, `apps/{admin,buyer,seller}`, `packages/go/pkg/auditx`, `contracts/testdata`, `infra/observability` (the text of one alert test), `e2e`.
`payment`, `promotion`, `analytics`, `notification` and `referral` are not edited.

## Non-goals

- A compensation by Agora: staff cannot choose Agora as the bearer until M4 can book it.
- The answer of `payment` on the screen, stages, `QuoteUndo`, `ListOrderUndos`, the seller's inbox and the staff area (M4, M5). Until M5 no screen shows the note of a goodwill refund.
- Lines, a claim for money only by the buyer, restock (M6). A ruling on decided cash (M7).
- "Has bought" as completed with something kept. No step of the plan names it yet.
- Telling the buyer whether a voucher came back (M5).

## Non-functional requirements

- The undo, the claim, the caps, the sold count and the events commit or roll back together under the lock of the order row.
- A caller waits at most 2 seconds for `promotion`, also when it hangs.
- `order` calls no other service to decide. Xu and voucher follow after the commit, and a sweep repeats them until they are done.
- A repeat of a refund id writes nothing. The gateway makes one attempt.
- The sweeps handle at most 100 rows per pass, use an index and stop while `promotion` is down.

## Data classification

personal data: ids of buyer and seller, as today. New typed text: the note of a goodwill refund, up to 200 characters, written by a seller or by staff. It is kept with the undo, masked when the buyer or the seller of the order is erased, and is
neither logged, audited, answered nor sent in an event.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Money of an order | Tampering: a refund beside open returns gives back more than was paid | Lock of the order row, reservation of the open returns, CHECK on `orders` |
| Money of an order | Elevation of privilege: the buyer or another seller refunds it | The seller of the order or `payment.refund`; probes in `rpc/goodwill_test.go` |
| Ruling for a buyer | Tampering: the seller refunds 1 dong so that the ruling no longer fits | The ruling is cut to what is left and refused only when nothing is |
| Flag on cash refunds | Repudiation: a seller answers cash claims with goodwill refunds, reports them as paid and is never flagged | Goodwill refunds that he decided himself count for the flag |
| Refund by staff | Repudiation | `order.goodwill_refund` is audited first and fails closed |
| Address of the buyer | Information disclosure: staff without `order.view` refund an order to read it | The answer holds the undo and its parts only |
| Refund id | Spoofing: a caller probes ids of other orders | An id of another order answers `ALREADY_EXISTS` without a detail, after the right on the named order was checked |
| Voucher | Tampering: cancel and pay again to use a voucher twice | The use comes back only with a cancelled order; the reservation of a new order counts it again |

## Rollout and rollback

After `undo-executors`. In one release with `undo-readers`, because the figures and notices of a direct refund change their source in it, and with the development data of `order_db` and `payment_db` reset. `order` cannot go back over this
release: migration 0008 drops two columns and a table that the image before it reads. Migrations of `order_db` after it need a number above 0008. Down files are for tests. A fault is fixed forward, in dev; staging is off.
Between this change and the gateway and admin image, `RefundPayment` still answers, but `order` no longer sees its refunds: the images go out together.

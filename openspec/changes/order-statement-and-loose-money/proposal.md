## Why

A seller and staff can read what an order did to the wallet only when it was paid online. A cash order answers "not found" for ever, and the older read folds the entries into named sums that leave out every new kind, a correction first of all.
Money that the provider sends and that fits no order goes back by itself, and nobody tells the buyer: not that it came, not why it did not pay his order, not that the return is stuck.
This is the part "statement, and money that fits no order" of step M8 of `plans/money-flows/plan.md`, sections 8 and 9.

initiative: money-flows

## What Changes

- `GetOrderStatement` answers all wallet lines of an order, oldest first, with totals by type, the net, the commission rate, the part paid with xu and the time of the release. It works for cash orders too: what the seller got and gave back in cash stands in a block of its own, outside the net.
- It is for the seller of the order and for staff with `payment.view`. Everybody else, the buyer included, gets the same NOT_FOUND as for an unknown order.
- `payment` writes `UnmatchedMoneyChanged` when it stores money that fits no order, and again at each change of its way back. The event carries a version.
- It writes none for money without a known payer, and none for the late money that the cancel of an order already tells.
- `GetOrderSettlement` stays as it is until `seller-money-e2e-and-removals`.

## Capabilities

### New Capabilities
- `order-statement`: what an order did to the wallet of its seller, line by line, cash orders too.
- `loose-money`: what is told about money that fits no order, and when.

### Modified Capabilities

None. Which money fits no order, and that it goes back in full, stays in `payment-service-runtime`, `payment-cumulative-refunds` and `undo-booking`.

## Impact

`contexts/payment/payment/internal`: new `store/order_statement.go`, `store/fake/order_statement.go`, `rpc/order_statement.go`; `store/{settlement,receipt,provider_refund,undo_progress}.go`, `store/fake/{settlement,attempts}.go`, `payment/settlement.go`; own blocks in `README.md` and `FEATURES.yaml` of `payment`. No migration, topic or setting: `provider_refunds.version`, the message and the outbox row are in `seller-money-contract`.

## Non-goals

- The route in `gateway` (`seller-money-access`), the cards in the apps, and the notices 160 to 163 (`notices-of-seller-money`).
- Held money in the statement. `queryFunds` stays the only calculation of it; the statement says only whether the order is released.
- A statement for the buyer. He has `GetPayment` and `ListOrderUndos`.
- An order that `order` knows and `payment` does not, such as one that is paid and not credited yet. It is NOT_FOUND, and `payment` does not ask `order`.
- Any change in how loose money is found or sent back.

## Non-functional requirements

- A statement costs two reads in one read-only snapshot, whatever the number of batches, and no call to another service.
- A sweep that only tries again costs no further statement. A change of state costs one read, and the write of the event when there is one.
- A row of loose money, its transfer and its event are stored in one transaction. A crash leaves all or nothing.
- A parked event of loose money holds back no answer to an undo.

## Data classification

personal data: the statement has the id of the seller and of his order, read by him and by staff with `payment.view`. The event names the buyer in `buyer_id` and nobody else. Neither has an account number, a bank reference, a note, the error of the provider or the name of a member of staff. Log lines name orders and transfers, never the buyer.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Seller's income | Information disclosure: a buyer or another seller reads commission and net of an order | The caller is compared with the seller in the books of `payment`; any other caller gets the answer of an unknown order, word for word |
| Seller's income | Elevation of privilege: a member of staff without the permission reads it | `payment.view` is checked in `payment`, not only at the edge; `wallet.view` alone does not open it |
| Trust in the numbers | Tampering: statement and wallet differ | Both use the one table of lines and one way to build a line; a kind without a line fails the call instead of leaving a gap |
| Buyer | Repudiation: money was taken and nobody says what became of it | An event in the same transaction as the row, and one for each later state |
| Buyer | Spoofing: the same money is told twice, by `order` and by `payment` | One rule, the oldest cancelled receipt of a payment, decides who tells it, and it gives the same answer before and after |
| Erased buyer | Information disclosure: his id leaves the service long after the erasure | `TellUnmatched` writes nothing for a person in `erased_accounts` |

## Rollout and rollback

One release with the step. `notification` starts first, because it acknowledges a type that it does not know and the notice would be lost. Loose money that is on its way at the release gets its next event with version 2 and no first notice. There is no production and no real data. A fault is fixed forward.

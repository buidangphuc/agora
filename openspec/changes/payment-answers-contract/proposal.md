## Why

`order` decides every undo since step M3, but it never learns whether `payment` booked it. A parked `UndoDecided` is seen by nobody, the seller's money can be released although a refund was never taken from it, and `payment` applies less
than it was asked in silence. Step M4 of `plans/money-flows/plan.md` lets `payment` answer every undo and puts its books on a balanced ledger (ADR-0029, decision D8). This is the part that the other changes of the step share.
It goes first, so that they can be built side by side.

## What Changes

- New event `UndoMoneyChanged` on `payment.events`: booked or refused with a code, where the transfer is, what the seller got back and paid, with a version.
- New event `UndoMoneyRepeated` on `order.events`: the same `UndoDecided` again, with the number of the ask.
- `UndoDecided.platform_voucher_goods = 31`: the part of the voucher that paid goods. `undocalc` computes it.
- New RPC `OrderService.RetryUndoBooking`. It answers `UNIMPLEMENTED` until `order-reads-answers`.
- `OrderMoney` names every undo of an order with all parts and its state, and when the order was released.
- New values and fields for the later changes: four provider states in `UndoMoneyState`, `WALLET_TRANSACTION_TYPE_COMPENSATION`, `GetOrderSettlementResponse.compensation`, `bank_reference` of a refund paid by hand, `GetUserObligationsResponse.open_refunds`.
- `payment` gets the empty tables of its new books beside the old ones, and the package `books` with the one function that writes a batch. Nothing calls it yet.
- What the later changes share, so that none waits for another: the golden files of the answer, a file of undos that `order` really decides, and one in-memory ledger for the unit tests.

## Capabilities

### New Capabilities
- `balanced-ledger`: batches, accounts, keys and the rule that every batch sums to 0.

### Modified Capabilities
- `undo-contract`: the answer, the repeat, the new field, the undos of an order and the file of decided undos.
- `undo-calculation`: the goods part of the voucher.

## Impact

`contracts/platform/{order,payment}/v1`, `contracts/testdata/undo-vectors.json`, `packages/go/pkg/undocalc`, `packages/web/contract/src/views/{orders,ledger-labels}.ts`, `contexts/ordering/order` (event builder and golden files),
`contexts/payment/migrations/payment/0007_books`, `contexts/payment/payment/internal/books` (new), `events/undo_money.go` and `store/fake/books.go` (new), `contracts/testdata/undo-series.json` (new), three moves of functions between files of `payment`, `edge/gateway` (list of internal RPCs).

## Non-goals

- Writing or reading one of the new events, tables or fields, `platform_voucher_goods` excepted (the other changes of the step).
- Removing a field, a table or an enum value (`old-books-removal`).
- Stages, `QuoteUndo`, `ListOrderUndos` and notices (M5), lines (M6), `cash_debts` and dispute holds (M7), payout states, adjustments and debts (M8). No table or value is made for them.
- `UNDO_ACTOR_DELIVERY = 7` and `RETURN_STATUS_CLOSED = 7`: logistics writes them in its own step. The numbers stay free.

## Non-functional requirements

- `buf breaking` against `main` passes without a new exception.
- The migration only adds tables and one column with a default, and works with the running version of `payment`.
- A batch of at most 8 entries costs at most 3 statements.
- No number of the change is in use on `origin/main` or on a branch of logistics.

## Data classification

personal data: ids of orders, undos and sellers, as today. No event of the change carries a buyer id except the copy of `UndoDecided` inside `UndoMoneyRepeated`. No typed text.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Seller's wallet | Tampering: a writer adds money without a counter entry | One function writes, it refuses a sum other than 0, and a deferred constraint trigger of the database refuses the commit |
| Seller's wallet | Tampering: a refund id is chosen so that its batch key equals the one of another batch | Fixed prefixes and suffixes; the test of the keys walks refund ids that end in `:compensation` |
| Books of Agora | Repudiation: an entry is changed later | Entries are only inserted; a test refuses UPDATE and DELETE on both tables in the code |
| Buyer | Information disclosure: the answer or the refusal reaches a reader with text of a person | Codes are enums, and no event has a note |

## Rollout and rollback

First of the step, in one release with the others. Nothing depends on it before them. No way back across the step is needed (owner, 2026-12-31): a fault is fixed forward in `dev`.

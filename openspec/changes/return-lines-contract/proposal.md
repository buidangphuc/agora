## Why

A return says how much money the buyer wants and not which goods come back. So nobody knows what was returned, the same unit can be claimed twice, and the stock of a returned product is lost for ever (finding 9 of `plans/money-flows/plan.md`).
Step M6 "Lines" makes a return name order lines and units, adds a claim for money without goods, and lets the seller put returned units back on sale. This is the part that the other changes of the step share. It goes first, so that they can be built side by side.

initiative: money-flows

## What Changes

- `CreateReturnRequest` carries a kind (goods, or refund only), lines with units, a required reason and a request key. `refund_amount` is only for a refund without goods, and never holds the shipping fee.
- `QuoteUndo` takes the same kind, reason, lines and amount, and answers per line how many units can still be returned, the highest amount without goods, and whether a claim without goods blocks a return of goods.
- `RecordGoodsBack`: the seller says for each returned line how many units can be sold again. It answers `UNIMPLEMENTED` until `returns-name-their-lines`.
- `ReturnStock` of `listing`: a part of a committed reservation goes back once. It answers `UNIMPLEMENTED` until `stock-comes-back-by-part`.
- `OrderUndo` carries the kind of the claim, its lines, the state of the stock and its part for shipping; `UndoDecided` and `ReturnChanged` carry the lines.
- The notice codes 120 and 121 and the parameter `units`.
- The words of all of it in `packages/web/contract`, the table of reasons that fit a kind, and one list with a quantity for each line in `packages/web/ui`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `undo-contract`: a claim by lines, the quote of it, the lines in the two events, `RecordGoodsBack`.
- `undo-words`: the words of a claim without goods, of the stock and of a refund of 0.
- `notification-contract`: two codes and one parameter.

## Impact

`contracts/platform/{order,listing,notification}/v1`, `contracts/testdata/return-asks.json` (new), `contracts/{FEATURES.yaml,README.md}`, `packages/web/contract/src/views`, `packages/web/ui/src/adapters`. For this one commit also the few files of other lanes that stop compiling or count the contract; the design names them.
No service changes its behaviour.

## Non-goals

- Writing or reading one of the new fields (the other changes of the step).
- Dispute holds, an awarded part, cash debts (M7); payouts, corrections, statements (M8); goods on the way back (logistics wave 3).
- A new stage. The stage tells about money, and no money state is new.
- Removing a field, an RPC or a code. Nothing of the contract goes in this step.

## Non-functional requirements

- `buf breaking` against `main` passes without a new exception.
- No number of this change is in use on `origin/main` or in the blocks of M7 and M8.
- `packages/web/contract` stays free of react, next and `packages/web/ui`.

## Data classification

personal data: ids of orders, lines, listings, buyers and sellers, as today. The titles of the products in `OrderUndo.lines` tell what a person bought; only the parties and staff with `return.view` get them, as with the note of the buyer. Events and notices carry ids and numbers of lines and no title.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| What a person bought | Information disclosure: a title gets into an event or a notice and outlives an erasure | The descriptor test walks the line messages of both events too and allows only ids as strings |
| Terms between seller and Agora | Information disclosure: the buyer reads how many units go back on sale | The comment of `OrderUndo` names the reader of each field; `returns-name-their-lines` tests it per reader |
| Stock | Tampering: a browser calls `ReturnStock` | The comment says service only; the gateway test keeps it unrouted from the first commit |

## Rollout and rollback

First of the step. Nothing reads it before the other changes. A fault is fixed forward; there is no production and no real data.

## Why

A seller hears "yêu cầu trả hàng 200.000đ" and not how many products. A claim for money without goods would be told as a return, so he would wait for goods that never come. A buyer whose vouchers paid the goods would get a notice that cannot be shown, because it names neither money nor xu.

initiative: money-flows

## What Changes

- The notice of a new return and those about a decided one tell the seller how many units come back.
- A claim without goods has its own notice to the seller.
- A return that gives nothing back has its own notice to the buyer, once.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `money-notices`: the notices of a claim say what comes back.

## Impact

`contexts/messaging/notification`: `internal/events/undo_notices.go` and its tests. No table, no migration. The words are in `return-lines-contract`.

## Non-goals

- A notice that the stock is back: the seller did it himself. A reminder for a seller who does not answer about the stock.
- Names of products in a notice. Notices outlive an erasure, and the page behind the link shows the lines.
- Rulings, holds and cash debts (M7), payouts and debts (M8).

## Non-functional requirements

- An event from before, without lines and kind, gives the notices of today.
- One event still gives at most one notice per reader.

## Data classification

personal data: the recipient's id, as today. The new parameter is a count.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| What a person bought | Information disclosure: a product name in a notice | Only the count is taken from the lines; the contract test allows no text |
| Trust of the buyer | Repudiation: "nothing is paid back" without a reason | The text of 121 names the vouchers, and the page shows the same |

## Rollout and rollback

Before `order`, so that no new event meets an older reader. Rollback: the older version tells a claim without goods as a return.

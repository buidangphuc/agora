## Why

`analytics`, `notification` and `referral` learn what was taken back of a sale from five older events of `order`. These carry the asked amount and not the decided one, one of them exists only for refunds that `payment` decided, and a mere
request of a return already ends the referral reward. `UndoDecided` has the decided parts since step M2, and `one-decider-contract` adds what was missing. This change moves the three readers. Step M3 of `plans/money-flows/plan.md`, the amount in
finding 1 and the referral rule of section 10.

## What Changes

- `analytics` takes every correction of a sale from `UndoDecided` and from nothing else.
- `notification` takes the money notices and the two cancel notices from `UndoDecided`, the request of a return from `ReturnChanged` and the cash report from `UndoProgressed`. The amounts are the money and the xu of the undo, and the words say
  "đã được chấp nhận hoàn" and not "đã được hoàn".
- A goodwill refund of a cash order tells the buyer that the seller owes him the cash, and tells the seller when staff made it.
- `referral` waits for `OrderReturnsClosed`. The reward is void only when all goods were undone, and it is released only after the order can no longer be returned.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `order-facts`: one source of corrections.
- `notification-order-work`: sources, amounts and words of six notices, two new ones.
- `referral-service`, `referral-user-erasure`: the event that ends or frees a reward.

## Impact

`contexts/analytics/analytics` (`internal/events`), `contexts/messaging/notification` (`internal/events`), `contexts/growth/referral` (`internal/consumer`, `internal/store`), `contexts/growth/migrations/referral/0002_returns_closed`, the lists of the three
units in `contracts/event_types_contract_test.go`, `e2e/features/referral`. No new topic, group, setting or call between services.

## Non-goals

- Codes and parameters in the place of sentences, stages, the seller's inbox, notices for an approval, a rejection, a ruling or a cash decision of a return (M5).
- "Has bought" as completed with something kept.
- Counting the orders that an invitee completed while the reward of the first one waited.
- The date "Dự kiến nhận" on the referral page: it stays the earliest day.

## Non-functional requirements

- An event that comes twice changes nothing more: the id of an envelope is stable per decision, per status and per cash state.
- An event about an order that was never paid online is normal and is not a decode failure.
- No figure and no notice is made twice: every old handler goes in the commit that adds its successor.

## Data classification

personal data: ids of buyer and seller, as today. `referral_closed_orders` holds an order id and no user. No text typed by a person is read.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Referral reward | Tampering: an invitee buys, lets the reward go out and returns everything | The release waits for the event that ends every return, dispute time and open cash of the order |
| Referral reward | Tampering: an invitee returns all but one cheap item | Accepted by the plan: something was bought. The signals that hold a reward for review stay |
| Buyer | Spoofing: a notice says that money arrived although nothing was booked | The words name the decision only, and for cash they name the seller as the one who owes it |
| Revenue of a seller | Tampering: a cancel is subtracted twice | One source of corrections; a test names the older events and expects no row |

## Rollout and rollback

In one release with `goodwill-refund`, which writes `ReturnChanged`, `UndoProgressed` and the goodwill undo. Start the three readers before `order`: an older event that no reader takes any more is only skipped. The order facts, the notices and the referral
database of development are reset with the release, because the old and the new event of one decision have different ids and their topic holds both since M2. Topics are not replayed.
Rollback is the previous version of a reader, again with a reset; migration 0002 of `referral` works with the previous version.

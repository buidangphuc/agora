## Why

An approval, a rejection, a staff cancel, a stuck transfer and money that arrived tell nobody. A seller hears of no cancel at all. What is told are Vietnamese sentences written by the service, with "3 ngày" and "7 ngày" in them. A notice for a seller lands in the buyer app, "mark all as read" there clears both, and a person who switched order notices off hears nothing about the own money.
This is the part of step M5 of `plans/money-flows/plan.md` (section 9) that belongs to `notification`.

initiative: money-flows

## What Changes

- `notification` builds the notices of claims, refunds and cancels from the stage in the events of `order`, by one table: event, stage, reader, code.
- Whoever acted gets no notice about the own act. One event can give two notices, one per reader, written together.
- **BREAKING** Every notice of an order is a code with parameters. The service writes no sentence any more.
- The type MONEY cannot be switched off.
- Every notice has an audience, buyer or seller. The list, the unread count and "mark all as read" can be asked for one of them.
- An erased person gets no notice any more, also when money or the parcel of an old order still moves.

## Capabilities

### New Capabilities
- `money-notices`: who is told what about a claim, a refund and a cancel, and once.
- `notice-audience`: which inbox a notice belongs to.

### Modified Capabilities
- `notification-order-work`: the notices of an order are codes; the requirements about refunds, returns and cancels move to `money-notices`.
- `notification-service-runtime`: audience in list, count and mark; MONEY in the preferences and in the gate of the handlers.
- `notification-user-erasure`: no notice after an erasure.
- `typed-app-values`: no exception for the notices of orders.

## Impact

`contexts/messaging/notification`, `contexts/messaging/migrations/notification/0004_notice_audience`. `contexts/messaging/chat` does not change. No new consumer, topic or setting; `notification` still reads refunds from `order.events` only. The consumer of `logistics.events` that L3 added gets the audience and the guard for erased readers.

## Non-goals

- Notices of rulings, disputes and holds (M7), payouts, balances, debts and money that fits no order (M8).
- Pushing a notice to an open page, mails, a digest. The page reads the list when it loads, as today.
- The pages (`feedback-in-apps`) and the words (`undo-feedback-contract`).
- Dropping the columns `title` and `body` (`feedback-removals`).

## Non-functional requirements

- The notices of one event and its duplicate mark are one transaction; a failure stores none and is retried.
- List, count and mark for one audience stay under 100 ms (p95) with 10000 notices of one user.
- A notice that is lost changes no screen: every page reads the stage from `order`.

## Data classification

personal data: the user id of the reader, order id, amounts, times and enums, for as long as notices are kept today. No typed text, no bank data, no name.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Person | Repudiation: "nobody told me about my money" | MONEY ignores a stored switch, and `UpdateNotificationPrefs` refuses to switch it off |
| Seller and buyer in one account | Information disclosure: a notice for the shop shows in the buyer app that another person of the family uses | The audience is stored with the notice and filtered in SQL |
| Erased person | Information disclosure: a notice is stored for an id after its erasure and nothing deletes it | The event says that a party was erased, without an end (`order-tells-the-stage`); a parcel event then has a hash in place of the id, which is recognised by its form; for events from before, the reader is checked against the erased ids under the same lock that the eraser takes |
| Logs | Information disclosure: ids of people | A skipped notice logs the code and the event type, no user id and no order id |

## Rollout and rollback

Released before `order` of the same step: an event without a stage gives no notice and is acknowledged, so the topic from before is harmless. The words are in `packages/web` of the same release; the apps are released first, or a reader sees the text of an unknown notice for some minutes.
The migration empties `notifications`: the older rows are sentences without an audience. It is development data. A fault is fixed forward.

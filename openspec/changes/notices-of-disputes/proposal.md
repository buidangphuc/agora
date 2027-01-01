## Why

Nobody is told of a dispute or of a ruling. A seller learns that his money is held when he looks for it, and a buyer whose cash return is decided by a ruling gets no notice at all, because the stage SELLER_OWES_RULED is in no table of `notification`.
This is the part of step M7 of `plans/money-flows/plan.md` (section 9) that belongs to `notification`. It writes the codes 130 to 137 of `dispute-contract`.

initiative: money-flows

## What Changes

- The seller is told when a dispute is announced (130), with what is disputed.
- Both parties are told how it ends: a refund by ruling (131, 132), cash that the seller must pay by ruling (133, 134), or a dispute that was not upheld (135, 136), with what became of the cash: still owed, reported as paid, or no longer owed.
- The seller is told when the buyer confirms the cash and ends the dispute with it (137).
- These take the place of the notices of M5 for the same event: a ruling no longer reads as an accepted refund (106, 107) or as a cash that staff closed (114, 115), and the end of a dispute repeats neither "từ chối" (105) nor the report of paid cash (110).
- At the merge with M6, the notices of a ruling to the seller (132, 134) also ask for the returned units, as those of M6 do (107, 109).

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `money-notices`: who is told of a dispute, a ruling and the end of a dispute, and which notices they replace.

## Impact

`contexts/messaging/notification`: one new file `internal/events/dispute_notices.go`, one call in each of the three builders of `internal/events/undo_notices.go`, tests, `README.md`, `FEATURES.yaml`.
The merge with M6 also changes two comments of `notification.proto`, the words of 132 and 134 in `packages/web/contract` and two golden files of `order`; the design lists them under "After M6".
No new consumer, topic, group, setting, table or migration. `notification` reads `order.events` as before and does not read `engagement.events`.

## Non-goals

- Codes, parameters, words and links: they are fixed in `dispute-contract`.
- The stage, the events and the hold (`dispute-holds-in-order`), the pages (`disputes-in-apps`).
- Notices of returns by line (M6), of payouts, corrections and debts (M8), and of the conversation in a dispute (N-43).
- Mails, and pushing a notice to an open page.

## Non-functional requirements

- The notices of one event and its duplicate mark are one transaction; a failure stores none and is retried.
- No new query: an event of a dispute costs what an event of a refund costs today.
- A lost notice changes no screen and no money: every page reads the stage from `order`.

## Data classification

personal data: the user id of the reader, order id, amounts, a deadline, a flag and the state of the cash, for as long as notices are kept today. No typed text: neither the complaint of the buyer nor the note of staff reaches `notification`. The dispute id is not stored with a notice.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Seller | Repudiation: "nobody told me that my money is held" | The type is MONEY, which no preference stops |
| Trust in a ruling | Spoofing: a notice tells a ruling that was not applied | Only events that `order` writes in the transaction of the ruling are read, never `DisputeChanged` |
| Complaint of the buyer | Information disclosure: typed text in the inbox of the seller | The events have no text, and the parameters allow only an id, numbers, a time, a flag and an enum |
| Erased person | Information disclosure: a notice is stored for an id after its erasure | The marks of the event and the erasure hash are asked as for every other notice |
| Logs | Information disclosure: ids of people | No new log line; those of today name code and event type only |

## Rollout and rollback

One release with the step. `notification` goes before `order`: with the older one, the end of a dispute about a rejection would be told as a second rejection. Before `order` sends the new stages this change tells nobody anything new. A fault is fixed forward.

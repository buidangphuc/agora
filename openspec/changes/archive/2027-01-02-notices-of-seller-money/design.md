## Context

`N` = `contexts/messaging/notification/internal`, `P` = `contexts/payment/payment/internal`. Lines read at `3b676138f`; no file of `notification` changed up to `63a3d75f5`. Codes, parameters, links, words in both languages and the table event -> notice are in the design of `seller-money-contract`, which is binding. This file says how `notification` builds them and how the topic reaches it.

What is there and is used as it is:

| Fact | Where |
|---|---|
| `apply` puts the duplicate mark and the effect into one transaction; an empty event id is permanent | `N/events/events.go:59` |
| `codedOrderNotice` sets type, audience and link of a coded notice from arguments; it takes the link as it gets it | `N/events/order.go:89` |
| Every code from 100 on has the type MONEY | `kindOf`, `N/events/undo_notices.go:56` |
| The audience comes from the end of the name of the code | `audienceOf`, `N/events/order.go:78` |
| MONEY does not read the preferences | `N/events/events.go:89` |
| `forPeopleNotErased` takes the lock of the eraser and drops an erased reader with a log line without an id | `N/events/events.go:105` |
| One list of topic, dead letters, group and handler | `N/app/app.go:163` |
| One record per poll, retries for 25 s, then the dead letters | `N/events/consumer.go:13` |

What is not used: `tell` and `linkOf`. They expect an event of an order with two parties, and `linkOf` adds `?tab=returns` to every code that it does not name.

## The consumer

| Setting | Variable | Default |
|---|---|---|
| `PaymentTopic` | `PAYMENT_EVENTS_TOPIC` | `payment.events` |
| `PaymentDLQTopic` | `PAYMENT_EVENTS_DLQ_TOPIC` | `payment.events.notification.dlq` |
| `PaymentConsumerGroup` | `NOTIFICATION_PAYMENT_CONSUMER_GROUP` | `notification.payment` |

The name in `processed_events` is `notification.payment`. Compose and the chart set none of the three, because a file repeats no code default. `payment.events.dlq` belongs to `order`; the two are never shared.

The group has no committed offset at its first start and then reads the topic from its beginning (`packages/go/pkg/kafkax/kafkax.go:173`; the client library starts there unless it is told otherwise). It meets every `PaymentSettled` and `UndoMoneyChanged` that the topic still holds and acknowledges them without a statement.

## The handler (`N/events/payment.go`, new)

```go
func NewPaymentHandler(pool TxBeginner, logger *slog.Logger) consume.Handler
```

1. Decode the envelope. A record that is none is permanent.
2. `PayoutChanged`, `SellerBalanceChanged` and `UnmatchedMoneyChanged`, each by its full name as a constant. Every other type returns without an error and before the database is asked.
3. In `apply`: unmarshal, `paymentNotice`, `forPeopleNotErased`, `notifyRespectingPrefs`.

## The builder (`N/events/payment_notices.go`, new)

```go
type letter struct {
	reader string
	link   string
	notice
}
func paymentNotice(msg proto.Message) (*letter, error) // nil: nobody is told
```

A pure function with one switch for each event. An event has one reader, so it gives one notice or none.

| Event | Condition | Reader | Code | Parameters | Link |
|---|---|---|---|---|---|
| `PayoutChanged` | PROCESSING | `seller_id` | 150 | amount | `/seller/wallet` |
| | COMPLETED | `seller_id` | 151 | amount | `/seller/wallet` |
| | FAILED | `seller_id` | 152 | amount, payout_failure | `/seller/wallet` |
| | REJECTED | `seller_id` | 153 | amount, payout_reject_reason | `/seller/wallet` |
| `SellerBalanceChanged` | ORDER_RELEASED | `seller_id` | 154 | order_id, amount | `/seller/orders/<order>` |
| | DEBT_OPENED | `seller_id` | 155 | amount, debt_cause, order_id if set | `/seller/wallet` |
| | DEBT_CLOSED | `seller_id` | 156 | amount, adjustment_reason if set | `/seller/wallet` |
| | CORRECTED, amount above 0 | `seller_id` | 157 | amount, adjustment_reason, order_id if set | `/seller/wallet` |
| | CORRECTED, amount below 0 | `seller_id` | 158 | amount without its sign, adjustment_reason, order_id if set | `/seller/wallet` |
| `UnmatchedMoneyChanged` | ON_THE_WAY and version 1 | `buyer_id` | 160 | amount, unmatched_reason, order_id if set | `/account/orders/<order>`, without an order `/account/orders` |
| | PAID | `buyer_id` | 161 | amount, payment_method, order_id if set | the same |
| | PAID_BY_HAND | `buyer_id` | 162 | amount, order_id if set | the same |
| | STUCK and version 2 | `buyer_id` | 163 | amount, order_id if set | the same |
| each | every other | - | - | - | - |

- The amount is the one of the event. The only thing that is computed is the sign of 158, because the word "trừ" already says it.
- "If set" means a string that is not empty and an enum that is not UNSPECIFIED. The parameter then stays unset, and the page leaves out the phrase.
- A reason that a row demands is always set, also when it is UNSPECIFIED or a number from a newer version. The page then reads "chưa rõ lý do". A notice without it would read as an unknown notice, and the seller would not learn that the money is back.
- The reason of 160 goes on as it came. WRONG_AMOUNT does not say whether the order is paid: `payment` compares the amount before it looks at the attempt or the order (`PlanReceipt`, `P/store/receipt.go`). So neither the notice nor its words say anything about the order, and the link opens the order, which shows its own state.
- A repayment or write-off may cover only a part of a debt. Then it gives 157, and only DEBT_CLOSED gives 156. No rule here derives the end of a debt from a reason.
- Nobody can decide about his own payout: `payment` refuses it. So `PayoutChanged` does not say who acted, and no row asks for it.
- No currency is set, as for the notices of M5.
- A repayment above the debt gives the one notice of the debt that it closes, with the highest debt and the reason; one without a debt gives 157 with its whole amount. The words say what the transfer was meant for.
- The seller reads in 151 that the transfer code is in his payout history. The event has none, and the notice links to the page.

**Versions.** An item of loose money is ON_THE_WAY with version 1, and its first STUCK has version 2, because only STUCK, PAID and PAID_BY_HAND can follow version 1. So the two conditions name the first announcement and the first delay. A retry by staff (version 3, ON_THE_WAY) and a second failure (version 4, STUCK) match no row. PAID and PAID_BY_HAND end an item and come once, whatever the version.

## Who is told nothing

| Case | What happens | Log |
|---|---|---|
| a type that this consumer does not read | acknowledged, no mark | none |
| a state, change or version without a row, UNSPECIFIED, and a correction of 0 | acknowledged with its mark | INFO with the event type |
| no `seller_id` or `buyer_id` | acknowledged with its mark. `payment` writes no event when it does not know the payer, so this is a fault of the producer that a retry does not heal | WARN with the event type |
| a reader whom the erasure hash names | acknowledged with its mark | INFO with code and event type, as today |
| ORDER_RELEASED without an order | permanent: the text and the link would be wrong | as every dead letter |
| a payload that is not the message of its type | permanent | as every dead letter |

No line names a person, an order, a payout or an amount.

**Erased readers.** `payment` writes no event for a reader in its table `erased_accounts`, without an end. What is left are events that were written before `payment` heard of the erasure. The hash of `notification` is kept for 14 days. A record lives at most 7 days on the topic (default of the broker) and 7 more as a dead letter, so the hash is still there when the last such event is read. Only a dead letter that a person puts back starts a new period on the topic, so the README says to put back an event only within 14 days after its `changed_at`.

## Duplicates and order

| Case | What stops a second notice |
|---|---|
| the same event twice, or put back from the dead letters of `order` or of `notification` | the event id in `processed_events`, in the transaction of the notice |
| the same fact announced twice by `payment` | the event id follows from the fact: `payout-changed:<payout>:<version>`, `seller-balance:<change>:<id>`, `unmatched-money:<id>:<version>` |
| a repeated `ResolvePayout` | `payment` writes no event |
| late money that the cancel carries | `payment` writes no event; `order` tells it with 113, 111, 112 or 117 |
| a refund that takes the wallet below 0 | 107 and 155 are two facts: the refund was decided, and the wallet is below 0 |
| a correction that opens or closes a debt | `payment` writes one event, and its reason stands in 156 |

So no mark of its own is needed, as for late money of M5 (`onceOf`). The event ids name a payout, an order, a debt, an adjustment or a receipt and never a person, so an erasure leaves nothing behind in `processed_events`.
The events of one seller have one key and arrive in their order. When one of them waits in the dead letters, a later one is told before it. Each notice is true alone, so nothing compares versions between notices.

## Transaction, locks and queries

One transaction for each event: mark (`INSERT ... ON CONFLICT DO NOTHING` on the primary key of `processed_events`), advisory lock of the reader, look-up of the hash by primary key, insert, commit. No new query, table or index, and no migration.

## Topic and broker

| File | Change |
|---|---|
| `infra/compose/topics.txt` | `payment.events.notification.dlq` after `payment.events.dlq` |
| `infra/gitops/platform/infra/redpanda.yaml` | the topic in the loop with 7 days; access list: `payment.events` CONSUME "allow groups order.payment, notification.payment", and a line "payment.events.notification.dlq - PRODUCE/CONSUME: allow ONLY notification"; the overview names `notification (+ .notification.dlq)` |
| `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` | the topic in `test_dlq_topics_have_seven_day_retention`; the text of its entry in `infra/gitops/FEATURES.yaml` |
| `tools/asdlc/tests/test_compose_go_services.py` | the topic in the list of dead letters |

`infra/gitops/tests/test_config_agreement.py:208` compares both lists, so one without the other is red.

## Documents

| File | Change |
|---|---|
| `contexts/messaging/notification/README.md` | the row of the topic, the paragraph "Notices about money" (codes 150 to 158, 160 to 163, the version rule), erased readers with the 14 days for putting an event back, consumer name, "shared by all eight", three settings, number of features |
| `docs/architecture/CONTEXT_MAP.md` | `payment.events`: notification (`PayoutChanged`, `SellerBalanceChanged`, `UnmatchedMoneyChanged`); Payment among the contexts that feed Messaging |
| `docs/architecture/DATA_ARCHITECTURE.md` | `notification.payment` with its dead letters in the topic catalog |
| `docs/architecture/ARCHITECTURE.md` | the types of `payment.events` and their two readers |
| `docs/adr/0009-payment-order-event-integration.md` | addendum: five types, two groups, each with its own dead letters; the new types have aggregates of their own, so they never hold back an `UndoMoneyChanged` |

## Shared files

| File | Who else | How the conflict stays small |
|---|---|---|
| `N/events/audience_test.go` | M7, M6 | `codesWithoutAWriter` goes with this change, `notYetWritten` with that of M7. Whoever merges second keeps one exception list until both are empty. Three steps in `TestEveryNoticeHasAnAudience` |
| `N/events/undo_notices.go`, `order.go` | M7, M6 | not touched |
| `N/store/notice_code_pg_test.go` | M7, M6 | not touched: `seller-money-contract` makes it compare with the descriptor |
| `contracts/event_types_contract_test.go` | M7 (`DisputeChanged` at `order`) | three lines at `notification` |
| `README.md`, `FEATURES.yaml` of `notification` | M7, M6 | one paragraph, one block at the end; the number of features is counted again at the merge |
| `units.yaml` | M7, M6 | not touched, see decision 4 |

## Decisions

1. **One consumer for the three events.** They come on one topic, and two groups on it would each read and skip what the other tells.
2. **A builder of its own and not a case in `tell`.** `tell` is about two parties of an order. M7 and M6 change it at the same time.
3. **The golden test does not name files.** It reads every golden file in `P/events/testdata` and finds the expected row by type and state. A golden file without a row fails. The ten that change 1 writes must be there: a payout approved, paid, failed and rejected, an order released, a debt opened and closed, a correction (157 or 158 by its sign), loose money on its way and arrived. 162, 163 and the other sign of a correction have no golden file; the table test covers them.
4. **No input in `units.yaml`.** The golden files of `payment` would be an input of `notification`, but `tools/devenv/pipeline.py` refuses an input from another context that is not in its list `BORROWED`, and no change of M8 may touch that file (checked: `independence_errors` names the line). The golden files of `order` are read without an input today as well. What is lost: a pull request that changes only a golden file of `payment` does not start the tests of `notification`.
5. **No mark for "told once".** The version says it. A mark would be a second memory of the same fact.

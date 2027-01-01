## Why

A seller is told nothing about his own money: not that a payout was paid, failed or was rejected, not that his wallet fell below 0, and not that Agora changed it. A buyer who paid twice or paid a wrong amount is not told that the money goes back.
`payment` announces these facts on `payment.events` from step M8 of `plans/money-flows/plan.md` on (section 9), and nobody reads them there. This is the part of the step that belongs to `notification`. It writes the codes 150 to 158 and 160 to 163 of `seller-money-contract`.

initiative: money-flows

## What Changes

- `notification` gets a consumer of its own for `payment.events`, with the group `notification.payment` and the dead letters `payment.events.notification.dlq`.
- The seller is told of each step of a payout (150 to 153), of an order whose money is no longer held (154), of a debt that opens and closes (155, 156) and of a correction (157, 158).
- The buyer is told of money that fits no order: that it goes back, that it arrived, that Agora transferred it by hand, and once that it takes longer (160 to 163).
- A retry by staff tells nothing a second time. A member of staff who decides about his own payout gets no notice of it.
- These notices have the type MONEY, which cannot be switched off.

## Capabilities

### New Capabilities
- `payment-notices`: who is told what about payouts, wallets and money that fits no order, and once.

### Modified Capabilities
- `money-notices`: the type MONEY also covers payouts, wallets and money that fits no order.
- `notification-service-runtime`: a sixth consumer, with its settings and its group.
- `deploy-runtime`: the new dead-letter topic keeps its records for seven days.

## Impact

`contexts/messaging/notification`: new `internal/events/payment.go` and `internal/events/payment_notices.go`, settings, wiring, tests, `README.md`, `.env.example`, `FEATURES.yaml`.
`contracts/event_types_contract_test.go`, `infra/compose/topics.txt`, `infra/gitops/platform/infra/redpanda.yaml`, `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` with its entry in `infra/gitops/FEATURES.yaml`, `tools/asdlc/tests/test_compose_go_services.py`, `docs/architecture/{ARCHITECTURE,CONTEXT_MAP,DATA_ARCHITECTURE}.md`, `docs/adr/0009-payment-order-event-integration.md`.
No migration, no RPC, no synchronous call. `contexts/messaging/chat` does not change.

## Non-goals

- Codes, parameters, links and words: they are fixed in `seller-money-contract`.
- The facts themselves and when `payment` announces them (`payout-states`, `wallet-corrections`, `order-statement-and-loose-money`).
- The pages that the links open (`seller-money-in-seller-app`).
- Notices of disputes and rulings (M7) and of returns by line (M6); both come from `order.events`.
- A notice for staff, a mail, a daily summary, and pushing a notice to an open page.

## Non-functional requirements

- The notice of an event and its duplicate mark are one transaction; a failure stores neither and is retried for 25 s, as for every consumer of the service.
- An event that tells somebody costs 4 statements (mark, lock, erasure check, insert). An event of another type costs none, because the group reads the whole topic at its first start.
- A notice is in the inbox within 30 s after its event is on the topic.
- A lost notice changes no money and no screen: every page reads `payment`.

## Data classification

personal data: the user id of the one reader, ids of orders, amounts and enums, for as long as notices are kept today. The dead letters hold the event with `seller_id` or `buyer_id` for 7 days. No account number, no name, no bank reference, no note and no id of a member of staff reaches `notification`.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Seller | Repudiation: "nobody told me that the transfer failed" | The type is MONEY, which no preference stops |
| Trust in a notice | Spoofing: another service writes "your money was transferred" to the topic | Only `payment` may produce to `payment.events`; the access list of the broker says so, and is enforced when the broker gets authentication (ADR-0010) |
| Bank details | Information disclosure: a bank reference or an account number stands in an inbox | The events have no field for them, and the parameters are an order id, amounts and enums |
| Erased person | Information disclosure: a notice is stored under an id after its erasure | `payment` writes no event for an erased reader; for an event from before, the erasure hash is asked under the lock of the eraser |
| Logs | Information disclosure: ids of people | Log lines name the event type and the code only; the key of a record is logged as a fingerprint |
| Inbox of the buyer | Denial of service: a transfer that staff retry many times fills it | Only the first announcement and the first delay are told |

## Rollout and rollback

One release with the step. The topic `payment.events.notification.dlq` stands first, then `notification` starts, then `payment`: a version without this consumer leaves the events unread, and they would all be told at once when it starts. Before `payment` writes the new types the consumer tells nobody anything. A fault is fixed forward.

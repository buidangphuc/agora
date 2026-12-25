## Why

- A seller may ship without a tracking code. The buyer then gets a notification with the body "Mã vận đơn: " and nothing after it.
- `order` stamps a ship-by date on every order, but nothing happens when it passes. The seller is never told.
- A seller cannot see which lines of an order were sold as a bundle. The line totals of such an order do not add up to its goods
  amount, because that amount already contains the bundle discount.
- One checkout with several shops becomes several orders, and the buyer's list does not say that they belong together.

## What Changes

- The shipped notification leaves out the tracking code when there is none and names the order instead.
- A seller is reminded once when the ship-by date of an unshipped order passes. Nothing is cancelled (owner decision, 2026-12-23).
- Contract: the event `OrderShipReminder {order_id, seller_id, ship_by}` on `order.events`.
- The seller's order page and packing slip tag the lines of a bundle, show the bundle discount per line, and take it off the line
  total.
- The buyer's order list labels the orders of the shown page that share a checkout.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `buyer-notifications`: the text of the shipped notification.
- `order-lifecycle-guards`: the late shipment pass.
- `order-receipt-completion`: a passed ship-by date still leaves the order as it is, but it now reminds the seller.
- `order-lifecycle-contract`: the new event.
- `notification-order-work`: the notification to the seller.
- `ui-seller`, `ui-orders`: bundle lines and the shared checkout.

## Impact

- `contracts`, `order` (migration `0004`, no setting), `notification`, `packages/web/contract`, `seller`, `buyer`.
- `payment`, `analytics`, `referral` and the other consumers of `order.events` skip the new type. No topic, consumer group or DLQ is
  added.

## Non-goals

An automatic cancel of a late order, a second reminder, a signal from a carrier, return windows per category, a preference of its
own for the reminder, and bundle details on the buyer's order pages. The label does not name the other orders of the checkout, and
it does not see orders on another page of the list.

## Non-functional requirements

- One reminder per order on any number of replicas: the stamp is a compare-and-set, and the event is written in its transaction.
- At most 100 orders per sweep tick, read through a partial index that holds only unshipped orders without a reminder.
- A failed pass is logged and stops no other pass of the tick.
- The web pages make no extra request.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| `ship_reminder_sent_at` | `orders` (`order`) | internal | send the reminder once | with the order |
| `order_id`, `seller_id`, `ship_by` | `OrderShipReminder` on `order.events` | personal (`seller_id`) | address the notification | that of the topic |

The event does not carry the buyer. Logs hold the order id, never a user id.

## Threat model

| Threat | Mitigation |
|---|---|
| Spoofing: a caller triggers reminders | no RPC exists; only the lifecycle sweep writes the event |
| Tampering: a redelivered event notifies twice | the event id is stable per order, and `notification` records it |
| Repudiation: a seller denies the reminder | the order keeps the time of the reminder |
| Information disclosure: the reminder reaches another user | the recipient is the `seller_id` of the order, and the event has no buyer data |
| Denial of service: many late orders block the sweep | one batch per tick and a partial index |
| Elevation: the reminder changes an order | the pass writes only its stamp; status, stock and money stay |

## Rollout and rollback

- `0004` adds a nullable column and an index. Orders that are late already get one reminder after the deployment.
- Rolling back drops both. A later deployment would remind the orders that are still late again.

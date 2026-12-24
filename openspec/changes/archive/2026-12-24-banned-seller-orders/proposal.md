## Why

A ban signs the seller out and hides the listings, but the open orders stay. Nobody can ship them: a paid order keeps the
buyer's money, and an unpaid one can still be paid. The buyer hears nothing.

## What Changes

- When a seller is `BANNED`, the lifecycle sweep of `order` cancels every order that is not shipped, including unpaid online
  and cash-on-delivery orders (owner decision, 2026-12-23). `payment` refunds the paid ones once, through the path of every
  cancel; the unpaid and cash-on-delivery ones move no money. `SUSPENDED` and `RESTRICTED` change nothing.
- `order` stores the newest status of a user from `UserStatusChanged` and cancels in the sweep, not in the consumer. A crash,
  an order placed before the listings are hidden and an order paid after the ban are covered.
- Shipped orders, their returns and the orders of other sellers go on. Lifting the ban restores nothing.
- The buyer gets one notification and a neutral reason on the order detail. The admin form warns before a ban.
- A buyer is not reminded to pay an order of a banned seller.
- Two defects of the sweep and cancel path that a ban makes worse: a cancel calls promotion only when the order owes a flash
  release, and the stale checkout sweep stops calling promotion after the first missing answer of a tick.
- Contract: `CANCEL_REASON_SELLER_UNAVAILABLE = 8`, set by the system only.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `order-lifecycle-guards`: the ban pass, the stored status and the enforcement actor.
- `order-advertised-price`, `order-multishop-checkout`: when promotion is called on a cancel and in the stale checkout sweep.
- `order-unpaid-expiry`: no reminder for a banned seller's order; one more reserved reason.
- `order-lifecycle-contract`: the new reason.
- `order-user-erasure`: the stored status is deleted.
- `notification-order-work`, `ui-orders`, `admin-user-enforcement-ui`: the texts.

## Impact

- `contracts`, `order` (one migration, no setting), `notification`, `buyer`, `admin`, `docs/architecture/CONTEXT_MAP.md`.
- `payment` has no code change, only tests with the new reason.
- `identity.events` gets no new consumer group and no new DLQ.

## Non-goals

An undo of cancelled orders after a ban by mistake; a refund by the seller's own hand; recovery of money that was already
paid out to the seller; the voucher of a paid order, which stays used as with every cancel of a paid order.

## Non-functional requirements

- One cancel per order: the status compare-and-set and the `OrderCancelled` row commit in one transaction, on any number of
  replicas. `payment` applies one refund key per order.
- At most 100 orders per tick. A pass makes no promotion call. When `listing` does not answer, one order costs at most the
  2 seconds of an inline release, and the reservation sweep retries.
- An unshipped order ends within one sweep interval after the event for up to 100 orders of banned sellers.
- An event that is older than the stored status changes nothing.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| `seller_id`, `banned`, `changed_at` | `seller_enforcement` (`order`) | personal | decide which orders to end | until `UserErased` |

The event names no role, so a row exists for every user whose status an admin changed. The reason code, the note and the end
time of the enforcement are not stored. Logs hold the event id and the order id, never the user id.

## Threat model

| Threat | Mitigation |
|---|---|
| Spoofing: a caller cancels a paid order as the system | the reason is refused for buyers with `PERMISSION_DENIED`, and no RPC gives the enforcement actor |
| Tampering: an old ban delivered again ends new orders | only a newer `changed_at` replaces the stored status |
| Repudiation: who ended the orders | the ban is audited by `identity` before it applies; each order stores the reason and one event |
| Information disclosure: the buyer learns about the enforcement | neutral text in the notification and on the order detail |
| Denial of service: a seller with many orders blocks the sweep | one batch per tick, no promotion call, bounded stock release |
| Elevation: payment expiry cancels paid orders through the new right | the right belongs to a separate actor, and a test covers it |

Residual risk: a ban by mistake cannot be undone for cancelled orders, so the admin form warns. A refund after a payout makes
the seller's balance negative, and the platform carries that loss.

## Rollout and rollback

- `0003` adds a table. A ban from before this change has no stored row; there is no production data.
- Rolling back drops the table. Cancelled orders stay cancelled, and older code shows the reason as unspecified.

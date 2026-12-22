## Why

A review of `team-order` found twelve defects in how an order is shipped, how its voucher hold lives, and how a failed checkout is undone. Each is a money or quota leak that tests do not catch today.

- `CreateShipment` writes the status change (transaction 1) and the shipment row with its `OrderShipped` outbox row (transaction 2) separately. A duplicate `tracking_code` (UNIQUE) or a crash between them leaves an order `Shipped` with no shipment and no `OrderShipped` fact.
- A `Pending` order may be shipped whatever its payment method. An online-pay order that is unpaid can be handed over to the carrier, through `CreateShipment` or through `UpdateOrderStatus(SHIPPED)`. The second door also writes no `OrderShipped` fact.
- A voucher hold is never bound to its order, so it expires on a 15 minute TTL while the order is still alive. A cash-on-delivery order has no settlement event, so its shop and platform voucher are never committed anywhere. Every commit and release is one inline call whose failure is final.
- Saga compensation and the reservation sweep release only `RESERVED` and `RELEASE_FAILED` reservations. When the local `RESERVED` write fails after `ReserveStock` succeeded (`order/saga.go:180-185`) the row stays `PENDING` and the stock stays held until `team-domain` expires it.
- When voucher resolution fails midway, `resolveVouchers` returns an empty result, so the holds taken before the error are never released by `CreateOrder` compensation or by `PreviewCheckout`.
- `bundleStillHolds` indexes `lines[0]` on a possibly empty slice when the second cart read no longer contains the bundle lines.

Decisions by the user (2026-12-18, rounds 1 and 2), not reopened here: COD-only from `Pending` under one guard shared by both shipping paths; `UpdateOrderStatus(SHIPPED)` stays and now emits `OrderShipped`; a hold is bound before placement; voucher settlement is durable.

## What Changes

- `CreateShipment` runs the status compare-and-set, the shipment row, its checkpoints and the `OrderShipped` outbox row in ONE store transaction. A failed shipment insert leaves the order unshipped.
- `Pending -> Shipped` requires `payment_method` COD, enforced inside the compare-and-set `WHERE`, and the SAME guard serves `CreateShipment` and `UpdateOrderStatus(SHIPPED)`. `payment_method = 0` (legacy) counts as COD. `Paid -> Shipped` is unchanged. An online-pay `Pending` order gets `FAILED_PRECONDITION` from both.
- `UpdateOrderStatus(SHIPPED)` is NOT refused. It now writes the `OrderShipped` outbox row in the same transaction as the status change and still creates no shipment row. A later `CreateShipment` on such an order fails with `FAILED_PRECONDITION` (the status write loses), so each order has exactly one `OrderShipped` row. `order-admin-audit` and `seller-bulk-ship` are unchanged.
- Before `PlaceOrders`, `team-order` calls `BindReservation` (proto contract C1, packet 0) for each voucher hold with the order ids already generated for the seller groups (`order/order.go`, `uuid.NewString()` per group, used as the reservation id of the shop hold): the shop hold `<order id>` of each applied voucher and the platform hold `platform:<checkout id>` once, bound to the first order. A bind failure is an ordinary saga failure: compensation releases stock and all holds, nothing is placed, no order is cancelled. A placement failure after binding releases the bound holds through the same compensation.
- Durable voucher settlement (migration 0027, `orders.voucher_settle_state` 0 none, 1 commit owed, 2 release owed, written by the `UPDATE` inside `UpdateOrderStatusFrom`, the only statement that changes `orders.status`, so the marker and the status change are one statement: 1 for Paid, 1 for Completed COD or legacy 0, 2 for Cancelled with `paid_at` null, only when a voucher code is set; migration 0027 adds the column and a partial index on `voucher_settle_state <> 0` only, no trigger). The inline `CommitReservation` / `ReleaseReservation` call stays; the lifecycle sweep retries owed orders (100 per tick) until success and then clears the state with a compare-and-set. `FAILED_PRECONDITION` from promotion counts as settled. Orders that predate the migration read as 0 (not backfilled).
- COD voucher commit: when a COD order reaches `Completed` the state is 1 and the commit is attempted inline and then by the sweep. Online orders keep committing inline in the `PaymentSettled` consumer, which still returns its error for redelivery; the sweep is the backstop.

- Saga compensation and the reservation sweep also release `PENDING` reservations (release is idempotent on an unknown id in `team-domain`).
- `resolveVouchers` returns the holds taken so far together with the error; `CreateOrder` compensation and `PreviewCheckout` release them, including the hold of the call that failed.
- A bundle whose lines are gone at the second cart read is reported as dropped; the caller returns the existing price-changed error and nothing panics.

Found, no code change needed (verified in code): the voucher release on cancel is `order/order.go:705` (shop hold, hold id = order id) and `:708` (platform hold through `releasePlatformVoucherIfCheckoutCancelled`); the unpaid expiry sweep reaches the same lines because `order/lifecycle.go:106` calls `CancelOrderWithReason(PAYMENT_EXPIRED)`. Where a COD order reaches `Completed`: three paths, all through `UpdateOrderStatusFrom(..., Completed, ...)` and all landing on the new settlement state and inline commit: the seller through `UpdateOrderStatus` (`order/order.go:623-640`), the buyer through `ConfirmReceipt` (`order/order.go:639`), the system through `AutoCompleteShipped` (`order/lifecycle.go:55`, run by `SweepLifecycle`).

initiative: none (standalone money and quota integrity round; sibling changes `payment-money-integrity`, `promotion-quota-integrity`)

## Shared contracts consumed (owned by packet 0, not by this change)

- C1 `platform.promotion.v1.VoucherService.BindReservation(reservation_id, order_id) -> (bound bool)`, service-to-service, same caller rule as `CommitReservation`, idempotent on `reservation_id`, expired hold refused, unknown id not found. `team-order` calls it as its service principal with scope `promotion.reserve`.
- No other proto change. This change adds no RPC or event; it adds one migration (0027, `team-order`).

## NFR

- Latency: `CreateShipment` stays one DB transaction (target p95 under 300 ms as today). Bind adds at most one promotion call per voucher hold (at most one per order plus one platform hold) before placement, each under a 2 s deadline. The settlement pass adds at most 100 orders per sweep tick.
- Availability: bind failure fails the checkout through compensation; commit and release failures after the order state change are logged, never fail the state change, and are retried by the sweep until they succeed.
- Limits: sweep batches stay at 100 reservations per tick; no new config key.

## Data classification

No personal or sensitive field is added, stored, logged or sent. The new column holds a small integer state (purpose: durable voucher settlement; no consent basis needed; retention follows the order row). Calls carry reservation ids and order ids only. Logs name order ids and reservation ids, never user ids or addresses. Retention is unchanged.

## Threat model

- Assets: stock held by reservations, voucher quota and per-user limits, the integrity of `Shipped` as "a carrier has the parcel".
- Abuse cases: a seller ships an unpaid online order through either shipping path to get a `Shipped` fact before payment; a buyer holds a voucher on a COD order that is never committed (free quota reuse); a failed checkout pins stock or a voucher until a TTL; a voucher commit or release lost to a transient promotion failure.
- Authz rule: unchanged. Seller of the order or admin may call `CreateShipment`; seller or admin classes call `UpdateOrderStatus`; the promotion calls use the service principal. `BindReservation` is never callable by a user principal (enforced by promotion).

## Operational notes

- Migration 0027 adds a column with a default and a partial index; existing orders are not backfilled, so a Completed COD order or Paid order that predates the deploy is never settled by the sweep. Real environments that want that must run a one-off update of `voucher_settle_state` for such orders first (check: orders with a voucher code, status Completed with payment method COD or 0, or Paid, whose hold is still `reserved` in promotion).
- Deploy order: packet 0 (proto) and `team-promotion` `BindReservation` before `team-order`; an order service that binds against a promotion service without the RPC fails every voucher checkout with `UNAVAILABLE`.

## Open questions

1. The platform hold is bound to the first order of the checkout (group order). If that order is cancelled while siblings live, the hold stays bound to a cancelled order id; promotion keys by reservation id, so behaviour is correct and the order id is informational.
2. Order ids are generated before any hold is taken (verified in code), so the bind-before-placement step needs no new id mechanism. The platform hold id is `platform:<saga id>`, equal to the checkout id used at cancel (`CheckoutID: saga.ID`).
3. A promotion refusal (`FAILED_PRECONDITION`) on commit or release is treated as settled to stop endless retry; a commit refused because the hold expired would then silently leave the voucher uncounted. This cannot happen for a bound hold (never expires) but can for a legacy unbound one.
4. Refusal code on bind `FAILED_PRECONDITION` surfaces as the existing voucher-rejected error; confirm the buyer message is acceptable.

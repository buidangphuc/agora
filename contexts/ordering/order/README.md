# order

Go gRPC service that owns the **cart, order lifecycle, purchase saga, shipments and returns (RMA)** bounded context. It is a deployed service (compose: `order`, gRPC `:50055`, no host port published) with its own Postgres database `order_db` (Rule 3, database per service). It reserves and releases stock in `listing`, reads addresses from `identity`, holds vouchers and flash stock in `promotion`, moves orders to PAID from `PaymentSettled` events, and publishes order facts through a transactional outbox.

Go 1.26, package `github.com/buidangphuc/agora/contexts/ordering/order` of the root module (`go.mod` at the repository root, ADR-0023). The image is built by `infra/docker/go.Dockerfile` with `UNIT=contexts/ordering/order` and holds only `/server`.

## Contract

Served from `contracts/platform/order/v1/order.proto`. The principal comes from gateway-forwarded metadata `x-principal-id`, `x-principal-type`, `x-principal-scopes` (`internal/rpc`). `RequirePrincipal` rejects missing, `anonymous` and ANONYMOUS-type principals. "Owner or admin" and "admin" below mean the named user or a principal of type user holding the staff permission of the call (`packages/go/pkg/staffperm`): `order.view` for `GetOrder`, `GetShipmentTracking` and `GetSagaState`, `order.edit` for `UpdateOrderStatus` and `CreateShipment`, `return.view` for `GetReturnRequest`, `return.view` or `refund.view` for `ListOrderUndos` and `ListUndoWork`, `return.decide` for `DecideReturn` and `CloseCashClaim`, `shipment.view` for `GetDeliveryDetails`. The scopes `admin` and `order.admin` open none of them, and a permission in the token of a service counts for nothing. A change made with the permission is audited first, also by the seller. `GetOrder` writes `order.staff_view` before it answers a user who is neither buyer nor seller, and fails `Unavailable` when that write fails. `order.read` is checked only for service principals; no RPC checks `order.write`.

### CartService (`internal/rpc/cart.go`)

| RPC | Authorization |
|---|---|
| `GetCart`, `ClearCart` | authenticated; acts on the caller's own cart |
| `AddToCart` | authenticated; price, title, seller and shop are read from the listing via `listing` `GetListing`; a repeated add refreshes them. `CartItem.shop_id` returns the shop |
| `AddBundleToCart` | authenticated; reads the bundle via `listing` `GetBundle` and each listing via `GetListing`, then adds one line per listing tagged with `bundle_id` and its allocated `bundle_discount` (see Bundle pricing). Empty `bundle_id` or quantity outside 1-99 -> `InvalidArgument`; unknown bundle -> `NotFound`; a listing missing, unpublished, of another seller, with variants or short of stock, or a bundle price not below the listing total -> `FailedPrecondition` |
| `UpdateCartItem`, `RemoveFromCart` | authenticated; scoped to the caller's cart; an item id not in the caller's cart -> `NotFound`. Changing or removing a bundle line drops the bundle tag from all its lines |
| `Reorder` | authenticated; caller must be the buyer of the source order (else `PermissionDenied`) |

### OrderService (`internal/rpc/order.go`, `checkout.go`, `seller_orders.go`, `return.go`, `shipment.go`, `saga.go`)

| RPC | Authorization / behaviour |
|---|---|
| `PreviewCheckout` | USER principal only. Quotes the selected cart lines per seller group (items subtotal, shipping, shop discount, platform share, total, ETA) and holds no stock: vouchers are held under a `preview:` id and released at once, and no stock or flash hold is made. It runs the same price check as checkout, so it can re-price cart lines and refuse with `price changed`. An invalid voucher is reported with its `VoucherRefusal` (that of `promotion`, or `UNAVAILABLE`, `NOT_IN_CHECKOUT` or `WRONG_SLOT` of `order` itself) and the totals are quoted without it. Empty selection or unknown address id -> `FailedPrecondition`. |
| `CreateOrder` | USER principal only (`PermissionDenied` otherwise). After the voucher fields are checked it evaluates Flipt flag `checkout-enabled` (off -> `FailedPrecondition`). Optional `idempotency-key` metadata (see below). Runs the purchase saga below. Returns one order per seller, all or none. Reads `shop_vouchers` (one per seller) and `platform_voucher_code`; the legacy `voucher_code` is the platform slot only and may not be combined with `platform_voucher_code`. A voucher named twice or two shop vouchers for one seller -> `InvalidArgument` before any promotion call; a rejected voucher -> `FailedPrecondition`; a promotion outage -> `Unavailable`. |
| `GetOrder` | Principal required (`Unauthenticated` otherwise). Allowed: the order's buyer or seller, a user with `order.view`, or a `service` principal with `order.read` (used by `payment` and `engagement`); others get `PermissionDenied`. `Order.shop_id` is the shop of the listing read at checkout (else of the cart line), empty for orders placed before migration `0004`; orders stay split by seller. `Order.ship_from_province`, `ship_from_name` and `estimated_delivery_at` are the sending province used for the fee and the delivery time quoted at placement; they never change and are unset on orders placed before migration `0005`. `Order.paid_at` is set when the order moved to PAID through a payment; unset means it was never paid online (e.g. cash on delivery). |
| `HasCompletedOrder` | `service` principal with scope `order.read` only; users (admin included), other-scope services and anonymous callers are refused (`PermissionDenied` / `Unauthenticated`). Empty `buyer_id` -> `InvalidArgument`. Returns `has_completed` (true when the buyer has at least one COMPLETED order, by anyone); no orders is `false` with OK. A store failure is `Internal`/`Unavailable`, never `false`. Logs carry no buyer id. |
| `ListBuyerOrders`, `ListSellerOrders` | authenticated; lists the caller's orders, optional status filter |
| `ListSellerOrders` paging | optional `page` (cursor over `created_at DESC, id DESC`, page size capped at 100, index `orders_seller_status_created_idx`), `query` (trimmed, case-insensitive match on order id and item title; over 100 runes -> `InvalidArgument`) and `statuses` (wins over `status_filter`; `ORDER_STATUS_UNSPECIFIED` -> `InvalidArgument`). A paged response carries `status_counts` per status with the query applied and the status filters ignored; an undecodable cursor -> `InvalidArgument`. Without `page` the full list is returned as before (`internal/rpc/seller_orders.go:21`) |
| `UpdateOrderStatus` | `RequirePrincipal`; the order's seller or admin only (`PermissionDenied` otherwise; buyers cancel via `CancelOrder`). Follows the transition table below: a target the seller may never request (PAID, PENDING, COMPLETED, CANCELLED) -> `PermissionDenied`; a permitted target from the wrong status -> `FailedPrecondition`. `SHIPPED` is allowed under the same guard as `CreateShipment` (a `Paid` order, or a `Pending` COD order); it ships through the same `ShipOrder` transaction, so it creates the shipment with a new parcel code and a later `CreateShipment` on that order fails with `FailedPrecondition`; a `tracking_number` that is not blank is refused for every target with `InvalidArgument` / `TRACKING_CODE_NOT_ACCEPTED`, before the audit. |
| `CancelOrder` | authenticated; buyer only. Claims CANCELLED from PENDING or PAID (else `FailedPrecondition`, nothing released), then releases the order's reservations by id, its voucher hold and its owed flash holds. A buyer who sends a reserved reason (`PAYMENT_EXPIRED`, `ADMIN_FORCE_FAIL`, `SELLER_UNAVAILABLE`) gets `PermissionDenied`. A failed delivery cancels through the same path (`EndByParcel`). |
| `ConfirmReceipt` | buyer of the order only (`PermissionDenied` otherwise). Completes a delivered SHIPPED order as completed by the buyer (without a delivery: `ORDER_NOT_DELIVERED`); an open (PENDING or APPROVED) return does not block it; an order not SHIPPED -> `FailedPrecondition`. Emits `OrderCompleted` (`completed_by` BUYER). |
| `CalculateShippingFee` | none. Takes `ship_from_province` and `province`. Free at subtotal >= 500000; 20000 in the same province, 30000 in the same region, otherwise 35000, also when the sending province is unknown (`internal/order/province_fee.go`). Also returns the mock ETA, see below. |
| `GetSagaState` | owner or admin (buyer). Built from the order, its reservations and `paid_at` (see Saga view). |
| `ForceFailSaga` | staff permission `order.force_cancel` only (owners get `PermissionDenied`). `fail_step` must be empty, `payment` or `shipping` (`InvalidArgument`). Cancels via `CancelOrder`, also a SHIPPED order that has no delivery and was handed over more than 14 days ago (use it only when no parcel exists or it is returned or cancelled); `success=false` when a stock release is parked. |
| `CreateReturnRequest` | authenticated; buyer of the order; the order must be delivered (`ORDER_NOT_DELIVERED`) and SHIPPED, or COMPLETED with its return window (`RETURN_WINDOW`) still open (`FailedPrecondition` otherwise). **Return cap:** `refund_amount` may not exceed the order's returnable remainder, the order value (`total_amount + xu_amount`) minus its goodwill refunds and the `refund_amount` of the order's returns that are not REJECTED (`InvalidArgument`, also when the remainder is 0). No amount (`<= 0`) defaults to the remainder; no amount with a remainder of 0 is `FailedPrecondition`. The check and the insert run under the order row lock (`SELECT ... FOR UPDATE`), so concurrent requests never exceed the total; a rejected return frees its amount. |
| `GetReturnRequest` | buyer or seller of the return, admin, or a `service` principal with `order.read` |
| `DecideReturn` | seller of the return or staff with `return.decide` (the buyer gets `PermissionDenied`). APPROVE: PENDING -> APPROVED; REJECT: PENDING or APPROVED -> REJECTED, with a `reject_reason` (missing, unknown, or given with another decision is `InvalidArgument`); REFUND_NOW: APPROVED -> REFUND_DECIDED, for an order paid online or not. Anything else is `FailedPrecondition` with `RETURN_STATUS_NOT_ALLOWED`; no decision is `InvalidArgument`. REJECTED, REFUND_DECIDED and CLOSED (the order was cancelled) are terminal for this call. REFUND_DECIDED writes the undo, `UndoDecided` and the older event in one transaction. The refund deadline is set only while the return is APPROVED; `ListOrderUndos` gives it as `deadline_at`. `order` never calls `payment` to refund. |
| `ReportCashPaid`, `ConfirmCashReceived` | only the seller, and only the buyer, of the return; staff get `PermissionDenied`. A repeated call returns the return without a write; a return paid online or not decided is `RETURN_STATUS_NOT_ALLOWED` |
| `CloseCashClaim` | staff with `return.decide`; note of 1 to 500 characters; audited first as `return.cash_close` |
| `CreateGoodwillRefund` | the seller of the order, or a user with `payment.refund` (staff, also on an own order; audited first as `order.goodwill_refund`, fail-closed); others and services `PermissionDenied`. Gives back goods and shipping amounts with a note and a caller-chosen `refund_id`: at most what is left without the open returns (`REFUND_ABOVE_REST`), only once the buyer has paid, or, for cash, once the order is delivered (`ORDER_NOT_REFUNDABLE`), and never all goods of a PAID order (`CANCEL_ORDER_INSTEAD`). Borne by the seller unless staff name Agora (`borne_by`; a seller who names Agora is refused). A repeat of an applied id answers the stored refund, another use of it is `AlreadyExists` `REFUND_ID_TAKEN`. Writes the undo `rpc:<refund_id>`, and for an order never paid online a REFUND_ONLY claim on the cash |
| `RetryUndoBooking` | staff with `refund.decide`; audited first as `order.undo_retry`, fail-closed. An empty `undo_id` is `InvalidArgument`, an unknown one `NotFound`, an undo without a stored body `FailedPrecondition` `UNDO_NOT_REPEATABLE`. A refused undo goes back to waiting and keeps its last refusal code until the next answer, and `payment` is asked once with the stored body; open for every booking state |
| `ListOrderUndos` | buyer or seller of the order, or a user with `return.view` or `refund.view` (else `PermissionDenied`; unknown order `NotFound`). Every claim with its refund and every cancel and goodwill refund without one, newest first, with stage, deadline, channel (that of the way of paying while undecided), amounts (estimated while undecided, `parts_unknown` when they cannot be calculated), the actions of the caller and, for the buyer, whether a return can be requested or the order cancelled. The seller also gets bearer, voucher part and net; staff also actor, booking, refusal and note. |
| `QuoteUndo` | what a refund would give back now, calculated as the decision; writes, locks and audits nothing. New return and cancel: the buyer; a claim: the seller or `return.decide`; goodwill: the seller or `payment.refund`. Refuses with the reasons of the call it previews. |
| `ListUndoWork` | a user with `return.view` (queues `WAITING_SELLER`, `SELLER_OWES`, `OWES_RULED`) or `refund.view` (`NOT_BOOKED`, `REFUSED`, `STUCK`, `ON_THE_WAY`); oldest first, 20 rows a page (100 at most), with a count up to 1000 per queue the caller may open. Late: a waiting claim after its deadline, not booked after 15 minutes, on the way or owed by a ruling after 3 days, cash owed after its dispute date; refused and stuck always. |
| `CreateShipment` | seller of the order or admin. Ships through the `OrderShipper` (`ShipOrder`) in ONE store transaction: the status compare-and-set to SHIPPED, the shipment and the `OrderShipped` outbox row commit together or not at all. Allowed from PAID, or from PENDING only for a cash-on-delivery order (`payment_method` COD; legacy `0` counts as COD); an unpaid online-pay PENDING order, or any other status -> `FailedPrecondition`, no shipment. `order` makes the parcel code (`CC`, 9 random digits, Luhn digit) and stores it on the order and the shipment; a taken code is made again, 5 tries, then `Internal`. No carrier and no checkpoint. A `tracking_code` that is not blank -> `InvalidArgument` / `TRACKING_CODE_NOT_ACCEPTED`; the `carrier` of a request is ignored. The event needs the shop and both provinces: the shop and the sending province of an older order are read from its listing as `service-order`, without changing the order; when one is still missing -> `FailedPrecondition` / `SHIP_FROM_UNKNOWN` (counter `order.ship_from_unknown`), and a `listing` outage keeps its own status. |
| `GetUserObligations` | SERVICE principal with scope `order.internal.read` only (USER or other scopes `PermissionDenied`, no principal `Unauthenticated`, empty `user_id` `InvalidArgument`). Returns `open_buyer_orders` (buyer, PENDING/PAID/SHIPPED), `open_seller_orders` (seller, same statuses) and `open_returns` (buyer or seller, PENDING/APPROVED; an APPROVED return of an order never paid online counts for the seller only; a decided return with open cash counts for the seller; returns of a cancelled order are not counted) and `open_refunds` (undos of the user, as buyer or seller, that are not booked, and as buyer those with money on its way or stuck); zeros for an unknown user. A store failure returns an error and no counts. Not routed by the gateway (501). |
| `ListOrderMoney` | SERVICE principal with scope `order.internal.read` only. Status, method, money, xu, seller, discounts, `paid_online`, every undo (`undos`), `returns_closed_at` of the orders that changed, or were released, or whose returns or undos changed, in a period (500 a page) or of at most 200 named orders, without buyer and address. `payment` calls it for its nightly comparison. Not routed at the gateway |
| `ListSellerCodFlags`, `ResolveSellerCodFlag` | Staff permission `cod_flag.view` and `cod_flag.decide` (`PermissionDenied` otherwise). The first lists the OPEN or RESOLVED seller flags, oldest first, with both counts and up to 20 of the seller's latest returns with reported cash. The second closes an OPEN flag with DISMISSED or ACTIONED and a note (1 to 500 characters), audited first as `return.cod_flag_resolve`; a closed flag is `FailedPrecondition` with `COD_FLAG_NOT_OPEN`. Neither touches the account of the seller |
| `ListOrdersForStaff`, `ListReturnsForStaff` | Staff permission `order.view` and `return.view`. Filters combined with AND, keyset pages (20 by default, 100 at most), `total` -1; an unknown cursor or status, or `created_to` before `created_from`, is `InvalidArgument`. Orders are newest first, without name, phone, address or product title; a row of the returns, oldest first, holds the return as `ListOrderUndos` gives it to staff |
| `GetShipmentTracking` | Same readers as `GetOrder`: buyer or seller of the order, admin, or a `service` principal with `order.read` (`Unauthenticated` without a principal, `PermissionDenied` for others). By `tracking_code`, `shipment_id` or `order_id`, in that order |
| `GetDeliveryDetails` | A user with `shipment.view` only, for the shipping app. Answers name, phone, street, ward, province and the items (title, variant, quantity, no price) of an order in SHIPPED; any other status is `FailedPrecondition` / `ORDER_NOT_HANDED_OVER`. `order.delivery_view` is audited first, else `Unavailable` and no answer. A buyer who deleted the account answers `erased` with empty texts. The response is never logged or cached |

The gRPC server also registers `grpc.health.v1` and, when `GRPC_REFLECTION_ENABLED=true`, reflection.

### Refusal reasons (`internal/rpc/errors.go`)

A refusal that a user can hit carries a `google.rpc.ErrorInfo` detail with domain `order`. Clients branch on the reason, never on the message.

| Area | Reasons |
|---|---|
| Checkout | `PRICE_CHANGED`, `FLASH_BUYER_LIMIT` (metadata `allowed` when the number is known), `ADDRESS_CHANGED`, `ADDRESS_NOT_FOUND`, `ADDRESS_UNAVAILABLE`, `CART_EMPTY`, `OWN_LISTING`, `OUT_OF_STOCK`, `RESERVATION_LOST`, `VOUCHER_REJECTED`, `VOUCHER_COMBINATION_INVALID`, `PROMOTION_UNAVAILABLE`, `CHECKOUT_DISABLED`, `CHECKOUT_IN_PROGRESS`, `SHIP_FROM_UNKNOWN` |
| Cart | `LISTING_NOT_FOUND` (also at checkout), `CART_ITEM_NOT_FOUND`, `BUNDLE_NOT_FOUND`, `BUNDLE_UNAVAILABLE` |
| Order and shipment | `ORDER_STATUS_NOT_ALLOWED`, `ORDER_NOT_HANDED_OVER`, `ORDER_NOT_DELIVERED`, `SHIP_FROM_UNKNOWN`, `TRACKING_CODE_NOT_ACCEPTED` |
| Returns | `RETURN_WINDOW_CLOSED`, `ORDER_NOT_RETURNABLE`, `NOTHING_TO_RETURN`, `REFUND_AMOUNT_INVALID`, `RETURN_STATUS_NOT_ALLOWED` |
| Goodwill refunds | `ORDER_NOT_REFUNDABLE`, `REFUND_ABOVE_REST` (metadata `goods_left`, `shipping_left`), `CANCEL_ORDER_INSTEAD`, `REFUND_ID_TAKEN` |

The SDK logs the full error behind a reason at Info, so never format a user id, contact data or user-written text into it.

### Multi-shop voucher routing and lifecycle (`internal/order/redemption.go`, `checkoutquote.go`)

- A shop voucher discounts only its own seller group; a platform voucher in a shop slot (or the reverse), or a shop voucher for a seller outside the selection, is refused. The scope and seller id echoed by promotion are checked.
- The platform voucher is reserved once, on the selection's items subtotal (so `min_spend` is checked on the whole selection), under the id `platform:<checkout_id>`. Its discount is split across groups by `items_subtotal` with integer division (`proRata`, no overflow); the remainder goes to the largest group, ties to the lowest seller id, and what would exceed the items of that group moves to the next largest. A group may carry its shop voucher and its platform share; the share is cut at what the group still costs, so the figures of every order add up.
- Every order of a checkout stores `checkout_id`, `platform_voucher_code` and `platform_discount_amount`. The sum of the placed `total_amount` equals the preview total.
- The platform voucher is committed on the first paid order of the checkout. It is released when every order of the checkout is cancelled, paid or not, including the system cancel of an unpaid order (`CancelOrderWithReason`).

### Voucher holds and settlement (`internal/order/voucher_settle.go`)

- **Bind before placement.** Order ids are generated for the seller groups first. After the holds are taken and before `PlaceOrders`, `order` calls promotion `BindReservation` (service principal, scope `promotion.reserve`) for every hold: each shop hold `<order id>` and the platform hold `platform:<checkout id>` once, bound to the first group's order. A bound hold no longer expires on the 15 minute TTL. `bound=false` or promotion `FailedPrecondition`/`NotFound` -> the voucher-rejected error; any other error -> `Unavailable`. A bind failure is a saga failure: compensation releases stock and every hold, nothing is placed. A placement failure after binding releases the bound holds the same way. Hold ids are recorded on `order_sagas.voucher_holds` before the first bind; a release that fails keeps its id there, each id is removed only after its release succeeded, and the saga is marked COMPENSATED only once every recorded hold is released. The reservation sweep releases the recorded holds of a stale PENDING saga that has no order, so a hold bound before a crash or an unknown placement outcome is not leaked. An idempotent replay of a completed checkout does not bind again; `PreviewCheckout` never binds.
- **Holds returned on error.** `resolveVouchers` returns the holds taken so far together with its error, so `CreateOrder` compensation and `PreviewCheckout` release them, including the hold of the call that failed.
- **Durable settlement state.** `orders.voucher_settle_state` (0 none, 1 commit owed, 2 release owed) is written by the same `UPDATE` that changes `orders.status` (`UpdateOrderStatusFrom`), only when the order has a shop or platform voucher code: 1 on Paid, 1 on Completed for a COD order (`payment_method` COD or legacy 0), 2 on every move to Cancelled, so a paid order that is cancelled owes a release. The sweep stops its pass when `promotion` does not answer.
- **Commit and release.** The inline `CommitReservation`/`ReleaseReservation` attempt stays, bounded by a detached timeout, and clears the state with a compare-and-set on success. Online orders commit in the `PaymentSettled` consumer (its error is still returned for redelivery). A COD order commits at `Completed`, from `UpdateOrderStatus`, `ConfirmReceipt` or the auto-complete sweep; the platform hold is committed with it, idempotently in promotion. A failing settlement call never fails the status change.
- **Sweep.** Each lifecycle sweep tick (`LIFECYCLE_SWEEP_INTERVAL`) retries the orders with a non-zero state (oldest `updated_at` first, paged by an `(updated_at, id)` cursor in batches of 100 so failing rows cannot starve newer ones) until the call succeeds, then clears the state. Promotion answers a refusal as success with `committed=false` / `released=false`; that counts as settled (warning logged without ids), so a refused call is not retried forever. A transport error keeps the state for the next tick.
- **Deploy.** Promotion with `BindReservation` must be live before this service, else every voucher checkout fails `Unavailable`.

### Xu (`internal/order/xu.go`)

- `CreateOrder.xu_amount` is the last reduction: after flash price, bundle discount, vouchers and shipping fee. Each order takes `floor(X * payable / total)` xu, and the rest goes one by one to the largest fractions, ties by seller id (`splitXu`). `total_amount` is the money still to pay; the value of an order is `total_amount + xu_amount`.
- More xu than the balance is `XU_SHORT`. More than the orders cost, a total other than `expected_total_amount`, and a hold that ended before the bind are `XU_AMOUNT_CHANGED`. Nothing is lowered silently and nothing stays held.
- The saga sets `order_sagas.xu_held`, calls promotion `HoldXu` with the saga id and one share per order, and `BindXu` after the vouchers. A checkout without `xu_amount` makes no xu call.
- A checkout that placed no order calls `ReleaseXu` by its saga id. When that fails the saga stays PENDING and the sweep repeats it. An unknown placement result releases nothing.
- Every undo with xu (cancel, return or goodwill refund, on any channel) sets `order_undos.xu_owed`. `order` calls `ReturnXu` with the undo id as the refund key: inline after a single cancel, a decision and a goodwill refund (at most 2 s for the caller), and from `SweepOwedReleases` until it succeeds. The ban pass and a ruling leave it to the sweep, which handles owed flash releases and then owed xu and stops a tick at the first answer that promotion is down.
- A buyer can use xu only after a `COMPLETED` order with `total_amount` above 0 (`HasMoneyPurchase`); a cash-on-delivery order counts, one that a voucher or xu paid in full does not. Before that `CreateOrder` with xu is `XU_FIRST_PURCHASE_NEEDED`, before anything is reserved, and the preview answers `xu_usable` 0 with `xu_refusal`.
- The gauge `order.undos_open{state}` counts undos that wait for more than 15 minutes (`waiting`), are `refused`, `stuck`, or `on_the_way` for more than 3 days; the alerts are `UndoNotBooked`, `UndoRefused`, `RefundStuck` and `RefundOnTheWayTooLong`. The gauge `order.xu_owed{kind}` counts per kind (`cancel`, `return`, `goodwill`) the undos whose xu have waited for more than an hour; the alert is `XuReturnOwed`.
- The counter `order.parcel_events_refused` counts parcel events refused for good (alert `ParcelEventRefused`). The gauge `order.parcel_event_age` is the age of the parcel event that fails now, 0 when none does (alert `ParcelEventWaiting`).
- `PreviewCheckout` reads the balance (at most 1 s), shows `xu_usable` and prices with at most that. Without an answer `xu_available` is false and the quote is without xu.
- An order whose `total_amount` is 0, by xu or by a voucher, gets `PAYMENT_METHOD_NOT_NEEDED` and the normal payment deadline, whatever the buyer chose; the other orders of the checkout keep the chosen method (`paymentTerms`). `payment` settles it from `OrderPlaced`. A request that names this method is `InvalidArgument`. It gets no payment reminder.

### Purchase saga (`CreateOrdersFromCart`: `internal/order/checkout.go`, `saga.go`, `idempotency.go`, `redemption.go`)

A checkout places **every order or none** (design D6 of `port-order-inventory-correctness`):

1. Load the cart (optionally only `item_ids`); empty -> `FailedPrecondition`; buying your own listing -> `FailedPrecondition`; a line whose listing names no shop or no sending province -> `SHIP_FROM_UNKNOWN`, before anything is held (`PreviewCheckout` still quotes it). Group items by `seller_id`, **sorted**, one pre-generated order id per group.
2. Persist an `order_sagas` header (one per attempt). Reservation ids are `sha1(saga_id | cart item | listing | variant | qty)`: every attempt holds its own reservations.
3. **Phase A, reserve:** per item persist an `order_reservations` row (PENDING) **before** `listing` `ReserveStock`, then RESERVED. Short stock, or any other `ReserveStock` failure, -> `ResourceExhausted`. Then the flash holds of the group's flash lines. After every group is reserved, the vouchers are held: each `shop_vouchers` entry on its own group, and `platform_voucher_code` (or the legacy `voucher_code`, the same slot) once on the whole selection. A rejected voucher -> `FailedPrecondition`.
4. **Phase B, commit:** `CommitReservation` for every hold in `listing` (its TTL sweep then never restores them). A hold already released -> `FailedPrecondition` ("item no longer reserved"); any other commit error fails the checkout too.
5. **Phase C, place:** one `order_db` transaction inserts every order and its items, binds each reservation RESERVED -> COMMITTED with its `order_id`, and marks the saga COMPLETED (`OrderPlacer`, `internal/store/placer.go`).
6. Any failure in A/B, or a definite failure in C, compensates on a fresh context: every held reservation released by id (3 attempts; a failure is parked RELEASE_FAILED for the sweep), the voucher and flash holds released, saga COMPENSATED (it stays PENDING for the sweep while a voucher or flash release is still owed, but gives up its idempotency key once every owed hold is recorded on the saga). An ambiguous C error is reconciled by looking the order ids up: all present -> placed; none -> compensate; partial -> `Internal`, nothing released.
7. The cart is cleared after C (best effort).
8. Payment is **not** a synchronous step. The order moves PENDING -> PAID when `PaymentSettled` arrives (see Events).

The code runs this as the ordered `checkoutSteps` list (`reserve_groups`, `resolve_vouchers`, `quote`, `hold_xu`, `record_flash_holds`, `commit_flash`, `commit_stock`, `record_voucher_holds`, `bind_vouchers`, `bind_xu`, `place_orders`). A failed checkout logs `checkout step failed` with `saga_id` and `step`. `internal/order/testdata/checkout_sequence.golden` pins the call order, clean and with a failure at each call; after an intended change, rewrite it with `UPDATE_GOLDEN=1 go test ./internal/order -run TestCheckoutCallSequence` and review its diff.

**Bundle pricing** (`internal/order/bundle.go`). A bundle adds one cart line per listing at the listing price; the discount `(sum of listing prices - bundle_price) x quantity` is split pro rata to price, each share floored and the remainder on the last line, or on the line before it when a discount would exceed its line value, so the line discounts sum exactly to the bundle discount. Line, cart (`bundle_discount_total`), preview and order subtotals are `unit_price x quantity - bundle_discount`. Adding the same bundle again raises every line, and the discount is split for the quantity that the add itself wrote, so concurrent adds keep the whole discount; a bundle line never merges with a plain line of the same listing. Dropping a tag (quantity change, removal, or at checkout) clears `bundle_id` and `bundle_discount` on all the bundle's lines and merges each into an existing plain line of the same listing. Before pricing a checkout or a checkout preview, a bundle whose lines are not all selected with one common quantity, or whose bundle, listings, prices or allocation changed, is untagged and the checkout is refused with `price changed` like a flash re-price. Order items keep `bundle_id` and `bundle_discount`.

**Flash pricing** (`internal/order/flashprice.go`). Before the saga is created, each selected line's advertised price is re-derived (domain `GetListing` regular price, one `GetActiveFlashSale` per listing, same rule as AddToCart). Any line whose cart price differs is re-priced in the cart and the checkout is refused with `FailedPrecondition` "price changed" (nothing held; retry charges the new price). If the flash lookup fails: a cart price above regular is re-priced (`price changed`), equal to regular proceeds, below regular -> `Unavailable`. A listing with no known regular price (0) is not compared. In Phase A each flash line then gets one `ReserveFlashSaleStock` (hold id `<order_id>:<listing_id>:<variant_id>`, expected price = the charged price) after the stock reservation and before the vouchers (which are priced on the flash subtotal); a refused hold re-prices that line and fails with `price changed`, a transport error with `Unavailable`, and everything is released. Phase B records the hold ids on `order_sagas.flash_holds` and then commits the holds **before** the domain commit; a failure compensates and releases them. Each id is removed only after its release succeeded, and the saga stays PENDING while one is left, so the reservation sweep retries it. Placement stores on `orders.flash_held` whether the order took a flash hold. The claim to CANCELLED sets `orders.flash_release_owed` in the same write, unless `flash_held` is false (NULL = not known, so marked); `CancelOrder` then releases every item's flash hold and clears the mark once all succeeded. A failure never fails the cancel: the flash release sweep repeats the releases of orders that still carry the mark. The flash lines of one campaign are added up, variants included; more than `buyer_remaining` is `ErrFlashBuyerLimit` before anything is held, in the preview too, and the prices stay. `ReserveFlashSaleStock` names the buyer, and a hold refused with `buyer_limit` ends in the same error without a number.

**Delivery ETA (mock).** `CalculateShippingFee` returns `estimated_delivery_days` and `estimated_delivery_at` (`now + days x 24h`; the frontend shows the calendar date in Asia/Ho_Chi_Minh). Days follow the same pair of provinces as the fee. `PreviewCheckout` and `CreateOrder` take the sending province of each shop from the listings they read (the first known one in line order), never from the request or the stored cart line, and the order stores it with the quoted instant. A request without a known province yields no delivery date (no days, no instant).

| Sending province and delivery province | Fee | ETA days |
|---|---|---|
| same known province | 20000 | 2 |
| same region (`contracts/admin-units`) | 30000 | 3 |
| otherwise, also with an unknown sending province | 35000 | 4 |

**Address resolution.** `CreateOrder` resolves the shipping address after the principal check, kill-switch and idempotency key, and before anything is reserved. A non-empty `address_id` must equal one of the buyer's addresses; an empty one selects the `is_default` address. There is no first-address fallback. No match, no addresses, no default for an empty id, or a resolved address without a known province or a ward code -> `FailedPrecondition` "address not found" (unknown and foreign ids are indistinguishable). An identity error -> `Unavailable`. If the request carries `confirmed_address`, its recipient_name, phone, street, province and ward_code are compared with the resolved address; any difference -> `FailedPrecondition` "address changed" (`id`, `user_id`, `is_default` and the names of the units are not compared). The order keeps codes and names of the units. No confirmed address means no comparison. Refusals are logged with the address id only, never address details.

**Idempotency.** `CreateOrder` reads the `idempotency-key` metadata (the gateway forwards `Idempotency-Key`), trimmed, 1-255 printable ASCII bytes, else `InvalidArgument` before anything is reserved. Keys are unique per buyer on `order_sagas` (`(buyer_id, idempotency_key)` partial unique index). A repeat of a COMPLETED checkout returns its orders and retries the cart clear; one still running, or whose placement outcome is unknown -> `Aborted` (retry); a failed checkout that placed no order frees its key, also while a recorded voucher or flash release is still owed (when the owed hold could not be recorded the key waits for the sweep). No key = a fresh checkout every time.

**Status changes** follow one table (`internal/order/transitions.go`) written with a compare-and-set (`UpdateOrderStatusFrom`: `UPDATE ... WHERE status = ANY(allowed)`):

| From | To | Who |
|---|---|---|
| Pending | Paid | payment consumer only (records `paid_at`) |
| Pending | Shipped | seller, COD orders only (`payment_method` COD or legacy 0), via `UpdateOrderStatus` or `CreateShipment`; the guard is in the compare-and-set `WHERE`, an online-pay order is refused |
| Paid | Shipped | seller |
| Shipped | Completed | buyer (`ConfirmReceipt`), system (auto-complete sweep); only once delivered |
| Shipped | Cancelled | delivery (the parcel failed, only while not delivered), staff (`ForceFailSaga`, only a hand-over older than 14 days without a delivery) |
| Pending, Paid | Cancelled | buyer (`CancelOrder`), staff (`ForceFailSaga`), the lifecycle sweep for a banned seller (`SELLER_UNAVAILABLE`) |
| Pending | Cancelled | system (payment deadline passed) |

An admin acts as the seller on `UpdateOrderStatus`; neither completes an order. A target the caller may never request -> `PermissionDenied`; a permitted target from the wrong status -> `FailedPrecondition`. `CancelOrder` claims Cancelled first; only the winner releases the order's own reservations (by id), its voucher hold and, when the order owes them (`flash_release_owed`), its flash holds. `CreateShipment` claims Shipped inside the same transaction as the shipment, so a lost claim creates no shipment. The `orders_status_check` constraint rejects any status outside 1..5.

**A failed delivery** (`internal/order/parcel.go`). `EndByParcel` cancels a shipped order for the reasons parcel returned, lost, damaged or pickup failed, with the tracking code of the order, as actor DELIVERY. A cancel closes the PENDING and APPROVED claims (CLOSED) before its undo. Lost and damaged goods are borne by Agora and their reservations are written off instead of released; the other reasons are borne by the seller. `MarkDelivered` stamps `delivered_at` once and starts the auto-complete window.

**Return status changes** follow the `returnTransitions` table in the same file (`CheckReturnTransition`), written with a compare-and-set from the status that was read:

| From | To | Who |
|---|---|---|
| Pending | Approved | seller or admin, system (answer window passed), dispute |
| Pending | Rejected | seller or admin |
| Approved | Rejected | seller or admin |
| Approved | Refund decided | seller or admin, system (refund deadline passed), dispute resolved for the buyer |
| Pending, Rejected | Refund decided | dispute resolved for the buyer |

**Automatic refund.** Every approval of a return stamps `auto_refund_at` (`RETURN_AUTO_REFUND_AFTER` after the approval), however the order was paid; every other move clears it. The lifecycle sweep decides at most 100 returns past that deadline per tick, oldest first, after the auto-approve pass. It uses `RefundReturn` with the actor system, so the undo, the events, the sales count and the single winner are those of a seller's decision; a lost race is skipped. The decision does not wait for the seller's balance.

**Claims on cash returns.** `can_escalate` (`internal/order/return.go`) lets the buyer open a dispute on a rejection (while the order is shipped, inside the return window, or for 7 days), on owed cash (from the third day after the approval) and on reported cash (for 7 days). An approved return that is not decided cannot be disputed. A won dispute on decided cash changes nothing here: the service holds no cash.

**Stages** (`internal/store/stage.go`, `stage_change.go`). One function gives the stage of a claim, a cancel or a refund. A change of the stage of a decided undo (a move of the cash, an answer of `payment`, a repeat by staff) raises `order_undos.version` and writes one `UndoProgressed` with the event id `undo-progressed:<undo_id>:<version>`. `ReturnChanged`, `UndoDecided` and `UndoProgressed` carry the stage, its deadline, whether the buyer or the seller acted and whether the account of either was erased; `UndoDecided.closes_goods` marks the one undo that closes the goods of the order.

**The undo of a decision** (`internal/store/undo.go`). A cancel, a decided return and a goodwill refund write one `order_undos` row, under the order row lock, with the split into money, xu and platform voucher (`packages/go/pkg/undocalc`) and the goods and shipping taken back. A cancel writes `OrderCancelled` too, the fact about the order, which moves no money. A return takes goods before shipping; a goodwill refund takes the amounts the caller names. A ruling on a rejected return gives what is left of its claim. A return is decided by the seller or staff (`DecideReturn` with REFUND_NOW), by the lifecycle sweep `RETURN_AUTO_REFUND_AFTER` after the approval, or by a ruling for the buyer. The xu of every undo go back with promotion `ReturnXu` under the undo id, at once or by `SweepOwedReleases` while `order_undos.xu_owed` is set. `OrderReturn` of an order never paid online shows the parts it would have now until they are final.

**Lists and quotes** (`internal/store/undo_input.go`, `undo_actions.go`, `undo_work.go`). A decision, a quote and an estimate read the same input (the order, its claims, its undos) and call the same functions. The actions of a row come from the rules that guard the writes. The queues read partial indexes, and their limits are the constants of the `order.undos_open` gauge.

**Following an undo** (`internal/store/undo_answer.go`, `undo_ask.go`). `payment` answers every `UndoDecided` with `UndoMoneyChanged`: `order` keeps on the undo whether it is booked (`booking_state`), where the money is (`money_state`), what the seller got or gave, and the version of the answer, and applies only a higher version, under a lock on the undo row. An undo without an end is asked about again with `UndoMoneyRepeated`, which carries the stored body: after 10 minutes, then every hour while it waits, every 24 hours while money is on its way or stuck, and until `payment` says that it knows the cash of a refund that Agora bears. A refused undo is asked again only by staff (`RetryUndoBooking`).

**Cancelled orders.** A cancelled order takes no more returns: approving, refunding, a ruling and both sweeps refuse or skip it; rejecting stays possible. A cancel carries a bearer (`WithCancelBearer`, default the seller).

**Cash states** (`internal/store/cash_claim.go`). The money of a decided cash return starts in SELLER_OWES, or SELLER_OWES_RULED after a ruling. `ReportCashPaid` (seller) moves SELLER_OWES to SELLER_SAYS_PAID; each move is a change of stage; `ConfirmCashReceived` (buyer) ends every open state in CASH_DONE; `CloseCashClaim` (staff) ends the two owed states in CASH_CLOSED; the sweep ends SELLER_SAYS_PAID after 7 days. An open state keeps the returns of the order open and is an obligation of the seller.

**Seller flag** (`internal/store/cod_flag.go`). `ReportCashPaid` takes an advisory lock on the seller before the order row, then counts in the same transaction: distinct orders with reported cash and delivered cash orders since the later of now minus `COD_REFUND_FLAG_WINDOW` and the last resolved flag. At `COD_REFUND_FLAG_MIN` orders and above `COD_REFUND_FLAG_PERCENT` percent it creates or refreshes the open flag. A decision of the system alone does not count. A goodwill refund in cash counts when the seller made it, not when staff did. An admin decides; nothing is automatic.

**Sweep.** Every `RESERVATION_SWEEP_INTERVAL` (default 1m): releases reservations older than `RESERVATION_TTL` (default 15m) that no order owns (PENDING, RESERVED or parked RELEASE_FAILED; a PENDING row is the leftover of a failed local RESERVED write after `ReserveStock` succeeded, and release is idempotent on an unknown id in `listing`; saga compensation releases PENDING rows too). The sweep first claims such a row by moving it to RELEASE_FAILED, which `PlaceOrders` refuses, and skips a row that an order has bound meanwhile, so a checkout slower than the TTL never places an order whose stock is back on sale. A checkout whose row was claimed before `ReserveStock` answered releases that stock again by id and fails with `FailedPrecondition` ("item no longer reserved"). It also releases stock still held by Cancelled orders (a crash between a cancel's claim and its release, or a failed release) and compensates checkout attempts still PENDING a full TTL after they started, their recorded voucher and flash holds included (freeing their key once nothing is owed). After the first `Unavailable` or `DeadlineExceeded` from `promotion`, the tick makes no further promotion call but still returns stock and settles attempts without promotion holds. Both values are logged at sweeper start (`reservation sweeper starting`).

**Lifecycle sweep.** Every `LIFECYCLE_SWEEP_INTERVAL` the passes run in this order, each on at most 100 rows: cancel unpaid orders past their deadline, emit payment reminders, remind the sellers of late orders, auto-complete delivered shipped orders (not while the order has a PENDING return, or an APPROVED one on an order paid online), auto-approve returns, auto-refund returns, finish the cash reported as paid 7 days ago, close the returns of completed and of cancelled orders (`OrderReturnsClosed`, each with its own batch of 100), cancel the unshipped orders of banned sellers, release owed vouchers, ask `payment` again about undos. A failing pass never stops the next one.

**Late shipments** (`internal/store/late_shipment.go`). An order that is Paid, or Pending with cash on delivery, and whose `ship_by` has passed gets one `OrderShipReminder`, earliest `ship_by` first. The stamp `ship_reminder_sent_at` repeats every condition of the read, so an order that is shipped, cancelled or reminded by another replica in between is skipped. Orders of a banned seller get none. Nothing is cancelled: the buyer can still cancel the order.

**Stock comparison** (`internal/reconcile`, `packages/go/pkg/reconcile`). Every night at 02:30 Vietnam time one replica compares the reservations of the orders of the last 3 days with `listing`: a cancelled order holds no stock (`cancelled_order_stock`), any other order has a committed reservation of its quantity (`live_order_stock`). A written-off reservation (parcel lost or damaged) must stay committed, also on a cancelled order. A third rule, `undelivered_order`, is not bound to the period: it lists every SHIPPED order handed over more than 14 days ago without a delivery. Differences go to `reconciliation_items` and are never repaired. `server reconcile -from <day> -to <day>` checks any period. See `docs/runbooks/reconciliation.md`.

**Banned sellers** (`internal/order/banned_seller.go`). The `identity.events` consumer stores the newest `UserStatusChanged` of a user in `seller_enforcement` and changes no order. Each lifecycle sweep tick cancels up to 100 Pending or Paid orders of banned sellers, oldest first and whatever the payment method, with reason `SELLER_UNAVAILABLE`. It returns stock inline and leaves vouchers and flash units to the sweeps. `payment` refunds the paid ones from `OrderCancelled`. Shipped orders and their returns go on; `SUSPENDED` and `RESTRICTED` cancel nothing; lifting the ban restores nothing. Orders of a banned seller get no payment reminder and no ship reminder.

**Flash release sweep.** Its own component on the same interval, so a slow `promotion` never delays the stock release of Cancelled orders through this pass. Each tick repeats the flash releases owed by at most 100 orders cancelled at least one release timeout (30s) ago, and stops at the first `Unavailable` or `DeadlineExceeded`. The next tick continues after the last order tried and wraps around; the position is kept in memory per replica.

**Saga view.** `GetSagaState` is built from the order row, its reservations and `paid_at` (no invented times). Each step carries `kind` and `step_status` enums; the app names them. `ForceFailSaga` accepts `fail_step` "", `payment` or `shipping`, cancels through `CancelOrder` (a shipped order only when it hangs, see above), and answers `success=false` ("stock release is pending retry") when a release is parked.

### Consumes (upstream)

| Upstream | Calls | Used by |
|---|---|---|
| `listing` (`UPSTREAM_LISTING_ADDR`) | `GetListing`, `GetBundle`, `ReserveStock`, `CommitReservation`, `ReleaseStock`, `BatchGetReservations` | cart add, bundle add and checkout re-check, checkout, hand-over, cancel, compensation, sweep, nightly stock comparison |
| `identity` (`UPSTREAM_IDENTITY_ADDR`) | `ListAddresses` | `CreateOrder` shipping address, fail-closed (see Address resolution) |
| `audit` (`UPSTREAM_AUDIT_ADDR`) | `WriteAuditEvent` as `service-order` with only `audit.write` | admin audit and dispute refunds (`return.dispute_refund`), written before the change; failure -> `Unavailable`, no change |
| `promotion` (`UPSTREAM_PROMOTION_ADDR`) | `ValidateAndReserve`, `BindReservation`, `CommitReservation`, `ReleaseReservation`, `GetActiveFlashSale`, `ReserveFlashSaleStock`, `CommitFlashSaleStock`, `ReleaseFlashSaleStock` | voucher hold, bind before placement, commit on settle or COD completion, release on saga failure or cancel; flash price and flash stock holds |

`ReserveStock`, `CommitReservation` and `ReleaseStock` always go to `listing` as the service principal `service-order` (type `service`) with exactly the scope `listing.write`, never the end user's principal; voucher saga RPCs carry only `promotion.reserve`. Other upstream calls forward the incoming principal metadata unchanged; `GetListing` and `GetBundle` without a principal use the same service principal with only `listing.read` (`internal/upstream/domain.go`). The hand-over reads the listing as that principal even in the request of a user.

## Events

| Direction | Topic | Type (`EventEnvelope.type`) | Key | Trigger |
|---|---|---|---|---|
| consume | `payment.events` (`PAYMENT_EVENTS_TOPIC`) | `platform.payment.v1.PaymentSettled` | n/a | Sets a PENDING order to PAID (compare-and-set, records `paid_at`) when the payment status is PAID; an order in any other status is left unchanged and logged. Commits the voucher hold only for an order that reached PAID, returns the commit error for redelivery, and clears the order's `voucher_settle_state` once the commit succeeds. Other payment statuses are ignored. |
| consume | `payment.events` | `platform.payment.v1.UndoMoneyChanged` | n/a | The answer to an undo, see Following an undo. An unknown undo or booking state is parked; an older version is acknowledged. It shares the consumer and the retry budget of `PaymentSettled` |
| consume | `engagement.events` (`ENGAGEMENT_EVENTS_TOPIC`) | `platform.engagement.v1.DisputeResolved` | n/a | Only a RESOLVED dispute with a BUYER_FAVOUR ruling and a `return_id` acts: the refund of the return is decided, whether it was pending, approved or rejected and however the order was paid; a return that is already decided, or a return of a cancelled order, is acknowledged. Audited as `return.dispute_refund` with the resolver as actor |
| consume | `identity.events` | `platform.identity.v1.UserErased` | n/a | Masks the buyer's personal data and deletes the cart, see `ORDER_ERASURE_CONSUMER_GROUP` |
| consume | `logistics.events` (`LOGISTICS_EVENTS_TOPIC`) | `platform.logistics.v1.ParcelMoved` | n/a | Only a parcel to the buyer in a final state acts: `DELIVERED` marks a SHIPPED or COMPLETED order delivered at `occurred_at`; `RETURNED`, `CANCELLED`, `LOST` and `DAMAGED` cancel a SHIPPED order without delivery with reason `PARCEL_RETURNED`, `PICKUP_FAILED`, `PARCEL_LOST` or `PARCEL_DAMAGED`. A repeat changes nothing. A parcel with another code than the order, or a state that does not fit the order, is refused |
| produce | `order.events` (`ORDER_EVENTS_TOPIC`) | `platform.order.v1.OrderPaidEvent` | `order_id` | Outbox row written in the same transaction as the first transition to PAID. The breakdown fields `items_subtotal`, `shipping_fee`, `shop_discount_amount`, `platform_discount_amount` (`OrderPaidEvent` in `contracts/platform/order/v1/order.proto`) are set by `applyPaidBreakdown` (`internal/events/order_paid.go`); when the amounts and the xu do not add up they are omitted and `order_paid_breakdown_skipped_total` is incremented. `xu_amount` is always set |
| produce | `order.events` | `platform.order.v1.OrderShipped` | `order_id` | Outbox row written in the same transaction as the won SHIPPED compare-and-set, by `CreateShipment` or `UpdateOrderStatus(SHIPPED)`, with the shipment; the event id derives from the order id and an order ships once, so each order emits one. It carries the parcel code as `tracking_code`, shop, both provinces, payment method, amount to collect, goods value, currency and promised time; no carrier |
| produce | `order.events` | `platform.order.v1.UndoDecided` | `order_id` | Outbox row written in the same transaction as the undo of a cancel, a decided return or a goodwill refund, Carries the undo with its parts and who bears it; event id `undo-decided:<undo_id>`. `cash_sale_at` is the completion of an order that was not paid online; unset before it |
| produce | `order.events` | `platform.order.v1.UndoMoneyRepeated` | `order_id` | The same undo again when no answer came or money is still on its way; event id `undo-money-repeated:<undo_id>:<ask>` |
| produce | `order.events` | `platform.order.v1.OrderCancelled` | `order_id` | Outbox row written in the same transaction as the compare-and-set claim to CANCELLED (`CancelOrder`, `ForceFailSaga`, the unpaid expiry, the ban of the seller, the end of a parcel), only when the claim wins. `previous_status` is `ORDER_STATUS_SHIPPED` when the order was handed over (it has `shipped_at`), else `ORDER_STATUS_PAID` when it has `paid_at`, else `ORDER_STATUS_PENDING`. Carries the order lines, and `paid_at` (the sale time) when the order was paid |
| produce | `order.events` | `platform.order.v1.ReturnChanged` | `order_id` | Written for a new claim of a buyer and for every change of its state, with the actor. A goodwill claim written by `order` itself sends none |
| produce | `order.events` | `platform.order.v1.UndoProgressed` | `order_id` | Written for every change of the stage of a decided undo; event id `undo-progressed:<undo_id>:<version>` |
| produce | `order.events` | `platform.order.v1.OrderCompleted` | `order_id` | Outbox row written in the same transaction as the won SHIPPED -> COMPLETED compare-and-set, whether by buyer `ConfirmReceipt` or the auto-complete timer (`completed_by` says which); concurrent confirms emit one. Carries the full `xu_amount` and `platform_discount_amount`, which `payment` pays the seller of a cash order. Carries buyer, seller, total, currency, `completed_at`, `return_window_ends_at` and `paid_online` (false for cash on delivery) For an order that was not paid online it also carries the lines, `goods_paid`, `goods_undone`, `goods_closed` and `placed_at` (the time the buyer placed the order), read under the order row lock: `analytics` takes the sale from it. |
| produce | `order.events` | `platform.order.v1.OrderReturnsClosed` | `order_id` | Once per order: outbox row written in the same transaction as `orders.returns_closed_at`, by the lifecycle sweep, when the order is COMPLETED, its `return_window_ends_at` has passed, no return is open and every undo is booked; or when the order is CANCELLED, has an undo and every undo of it is booked. Open is PENDING; APPROVED; REJECTED less than 7 days ago; a decided return with open cash. Carries the order and seller ids, `closed_at` and `all_goods_undone`; event id `order-returns-closed:<order_id>`. `payment` holds the proceeds of the order until it arrives, so deploy `payment` first |
| produce | `order.events` | `platform.order.v1.OrderPlaced` | `order_id` | Outbox row written in the same transaction as order placement (`PlaceOrders`) |
| produce | `order.events` | `platform.order.v1.ListingSalesChanged` | `listing_id` | Outbox row written in the same transaction as the transition to PAID (counts the order's items per listing), the SHIPPED -> COMPLETED compare-and-set of a COD order (counts it once; online-paid orders are counted at PAID only), a cancel of a counted order, or the decision of a return once all goods of the order are undone (read under the order row lock); a smaller, partial refund leaves the count (both reverse the count once). A COD order undone in full before its completion is never counted. One row per listing whose `sold_count` changed, carrying the new absolute `sold_count` (never below 0) and `changed_at`. |
| produce | `order.events` | `platform.order.v1.OrderPaymentReminder` | `order_id` | Outbox row written in the same transaction as the once-only reminder stamp, when a Pending order enters its reminder window (`PAYMENT_REMINDER_BEFORE` before its deadline). The lifecycle sweeper also cancels Pending orders past their payment deadline with reason code `PAYMENT_EXPIRED` (emits `OrderCancelled`) and releases their stock |
| produce | `order.events` | `platform.order.v1.OrderShipReminder` | `order_id` | Outbox row written in the same transaction as the once-only `ship_reminder_sent_at` stamp, by the first lifecycle sweep after `ship_by` of an unshipped order. Carries the seller and `ship_by`, not the buyer. Consumed by `notification` |
| produce | `payment.events.dlq` (`PAYMENT_EVENTS_DLQ_TOPIC`) | original record | original key | Poison records, or records that exhausted retries |
| produce | `engagement.events.order.dlq` (`ENGAGEMENT_EVENTS_DLQ_TOPIC`), `identity.events.order.dlq` (`ORDER_ERASURE_DLQ_TOPIC`) | original record | original key | Poison records of the dispute and erasure consumers |
| produce | `logistics.events.order.dlq` (`LOGISTICS_EVENTS_DLQ_TOPIC`) | original record | original key | Refused parcel events |

- The payment consumer commits offsets only after a record is applied or dead-lettered (auto-commit disabled), retries a record for a 25 s budget, dedupes on `processed_events` (consumer `order.payment`), and is always on. The dispute consumer dedupes the same way (`order.dispute`); it and the erasure consumer retry a transient error without a limit (backoff up to 5 s). The parcel consumer (`order.logistics`) does the same: only an outage is tried again, a refused event (unreadable, not fitting its order, an undo that cannot be calculated, or a database error of class 22, 23 or 54) goes to its dead-letter topic. The consumers (`PaymentSettled`, `DisputeResolved`, `UserErased`, `ParcelMoved`) and the outbox relayer live in `internal/events`, built on the SDK `consume` and `outbox` packages.
- The outbox relayer claims rows with a lease, publishes the stored envelope verbatim, retries a transient failure with backoff (1s doubling to 5m) without a limit, and parks a row (`status='failed'`) only on an error that is permanent for the record; a parked row blocks later rows of its order. It is always on, and a purger deletes published rows older than 7 days.
- Event ids are deterministic: `order-completed:<order_id>` and `undo-decided:<undo_id>` for those facts, UUIDv5s for others (per order for paid, cancelled and shipped, per listing, `sold_count` and source transition for `ListingSalesChanged`, namespace `agora/order/order.events/<Type>`). Consumers in this workspace include `analytics` (`OrderPaidEvent`), `search` (`ListingSalesChanged`, indexer group `search.indexer`), `notification` (`order.events`), `referral` (`OrderCompleted`, `OrderReturnsClosed`) and `payment` (consumer group `payment.settlement`: `OrderPaidEvent` credits the seller, `OrderPlaced` settles a free order, `UndoDecided` books every refund and `OrderReturnsClosed` releases the held money).

## Data

Postgres `order_db` (role `order_app`, which reads and writes rows only; shared Postgres host `postgres:5432`). The migrations `0001_initial`, `0002_returns_closed`, `0003_staff_lists` (indexes of the staff lists), `0004_shop_id` (`shop_id` of `cart_items` and `orders`, default `''`, no backfill) `0005_ship_from` (`ship_from_province` default 0 and nullable `estimated_delivery_at` of `orders`, no backfill), `0006_order_undos`, `0008_goodwill_refunds`, `0009_undo_answers`, `0010_parcel` and `0011_undo_stages` in `contexts/ordering/migrations/order/` (golang-migrate, `.up.sql` / `.down.sql`) create the schema:

| Table | Notes |
|---|---|
| `cart_items` | One line per `(user_id, listing_id, variant_id, bundle_id)` (`cart_items_unique_user_item_bundle`); `bundle_id` default `''`, `bundle_discount` default 0 |
| `orders` | `orders_status_check` keeps the status in 1..5. `delivered_at` is when the parcel reached the buyer; `0010_parcel` set it for the SHIPPED and COMPLETED orders of that day, at their hand-over, emptied the typed `tracking_number` values and made a non-empty one unique. `ship_from_province` (0 = unknown) and `estimated_delivery_at` are written once at placement and are not touched by buyer erasure. `payment_due_at` is NULL for COD orders, which are never auto-expired. `voucher_settle_state` (default 0) and `flash_release_owed` (default false) mark work the sweeps still owe; `flash_held` is NULL when it is not known whether the order took a flash hold. `goods_paid`, `shipping_paid`, `undone_goods` and `undone_shipping` cap the undos; the database derives the first two from the total, the xu and the shipping fee. `returns_closed_at` marks an order that can no longer be returned; `CreateReturnRequest` refuses it ("return window closed"). Partial indexes back each sweep; `(seller_id, status, created_at DESC, id DESC)` backs the paged seller list; `(created_at, id)` and `(status, created_at, id)` on `orders` and `order_returns` back the staff lists; `orders (returns_closed_at, id)` of released orders backs `ListOrderMoney` |
| `order_items` | Lines of an order, with `bundle_id` and `bundle_discount` |
| `order_returns` | Returns (`kind` goods or refund_only), with `reason_code`, `reject_code`, `goods_amount` and `shipping_amount`, `auto_approve_at` and `auto_refund_at` (set only while APPROVED) |
| `order_undos` | One row per cancel, decided return and goodwill refund (with who bears it and the note of the staff or seller): the split into money, xu and voucher, goods and shipping, channel, actor, money state with its time, the cash report, the close note and `xu_owed`; and the follow-up: `booking_state`, `answer_version`, `answer_code`, what `payment` answered, the stored body `decided_event`, `ask_count`, `next_ask_at` and `updated_at`; and `version` (stages counted from 1) and `booking_state_at` |
| `shipments`, `shipment_checkpoints` | `shipments.tracking_code` is the parcel code, unique when present; NULL only on rows of an older version |
| `order_sagas`, `order_reservations` | Purchase saga: `idempotency_key` unique per buyer when set, `voucher_holds` and `flash_holds` (`TEXT[]`, default empty), `xu_held`, stock reservations (WRITTEN_OFF: lost or damaged goods, never released) |
| `reconciliation_items`, `reconciliation_runs` | differences between orders and `listing` with first and last sighting, and the successful runs |
| `listing_sales`, `listing_sales_orders` | `sold_count` >= 0 per listing and the per `(order_id, listing_id)` ledger, state `counted` / `reversed` |
| `seller_enforcement` | Newest status of a user by `changed_at`: `banned` is true only for `BANNED`. Written by the `identity.events` consumer, read by the ban pass and both reminder passes, deleted on `UserErased` |
| `seller_cod_flags` | Sellers with an unusual share of cash refunds settled outside: both counts, `window_start`, status, outcome, note. At most one open row per seller (partial unique index), deleted on `UserErased` |
| `processed_events` | Consumer dedupe ledger, primary key `(consumer, event_id)` |
| `order_outbox_events` | SDK outbox table (status `pending` / `published` / `failed`); published rows are purged after 7 days |

**Repair of the release window.** An old pod that runs next to `0010_parcel` hands orders over without `delivered_at`. Run `scripts/repair_release_window.sql` once after the old pods are gone, and again after a rollback was rolled forward: `kubectl -n agora-$ENV exec -i deploy/postgres -- psql -U postgres -d order_db < contexts/ordering/order/scripts/repair_release_window.sql`. It marks the SHIPPED and COMPLETED orders without `delivered_at` whose tracking number is not a system code (`CC` and 10 digits), and gives a SHIPPED one without a timer 7 days. Do not run the statement of the migration again: it would mark parcels on the road as delivered.

The service holds no migration, does **not** migrate on boot and refuses any argument except the command `reconcile` (`docs/runbooks/reconciliation.md`). The image `agora-ordering-migrations` (`infra/docker/migrations.Dockerfile`) applies the SQL as the role `order_owner`, and exits non-zero on failure or a dirty state; compose runs it as the one-shot `order-migrate` job, which `order` depends on, and gitops runs it as an Argo PreSync Job.

**Health.** The gRPC server registers `grpc.health.v1` with two services: the default (readiness, checks `postgres`) and `liveness` (process only); gitops sets `probes.livenessService: liveness`.


## Configuration

Read by `internal/config/config.go` (struct tags are the source of truth). Defaults below are the code defaults, not `.env.example` values.

| Variable | Default | Notes |
|---|---|---|
| `ENV` | required | No default; staging and production apply the boot guards (reflection off, `DATABASE_URL` set, every upstream address set) |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`; anything else is info |
| `LOG_JSON` | `true` | |
| `GRPC_HOST` / `GRPC_PORT` | `0.0.0.0` / required | Compose and the chart set `50055` |
| `GRPC_REFLECTION_ENABLED` | `false` | Reflection; staging and production refuse to start with `true` |
| `SHUTDOWN_GRACE` / `SHUTDOWN_DRAIN_DELAY` | `10s` / `0s` | Go durations |
| `DATABASE_URL` | required | Startup fails when unset or Postgres is unreachable |
| `DB_MAX_CONNS` | `10` | |
| `UPSTREAM_LISTING_ADDR` | required | `listing`; startup fails when empty |
| `UPSTREAM_IDENTITY_ADDR` | required | `identity`; startup fails when empty |
| `UPSTREAM_PROMOTION_ADDR` | required | Vouchers, flash pricing and holds; startup fails when empty |
| `UPSTREAM_AUDIT_ADDR` | required | `audit` address; startup fails when empty, an unreachable audit service makes the audited admin actions (`ForceFailSaga`, admin `UpdateOrderStatus`, `DecideReturn`, `CloseCashClaim`, `CreateShipment`) fail with `Unavailable` ("audit trail unavailable") and no change |
| `LOG_KEY_FP_SECRET` | a built-in development value when `ENV` is local or test | Secret for the log key fingerprints of Kafka record keys; required in staging and production |
| `OTEL_ENABLED` | `false` | Read by the SDK `otelx` setup |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | empty | OTLP endpoint |
| `OTEL_SERVICE_NAME` | empty (then `order`) | Service name for traces |
| `FLIPT_ADDR` | `localhost:9000` | Flipt gRPC address |
| `FEATURE_FLAGS_EVAL_TIMEOUT` | `500ms` | Go duration |
| `KAFKA_BROKERS` | `localhost:9092` when `ENV` is local or test | Comma-separated; required in staging and production. The payment, dispute, erasure and parcel consumers and the outbox relayer are always on |
| `ORDER_PAYMENT_CONSUMER_GROUP` | `order.payment` | |
| `PAYMENT_EVENTS_TOPIC` | `payment.events` | |
| `PAYMENT_EVENTS_DLQ_TOPIC` | `payment.events.dlq` | |
| `ENGAGEMENT_EVENTS_TOPIC` | `engagement.events` | Dispute-resolution consumer topic |
| `ORDER_DISPUTE_CONSUMER_GROUP` | `order.dispute` | |
| `ENGAGEMENT_EVENTS_DLQ_TOPIC` | `engagement.events.order.dlq` | |
| `ORDER_ERASURE_CONSUMER_GROUP` | `order.erasure` | Consumer on `identity.events`. `UserErased`: masks the buyer's `shipping_address` fields and return reasons as `Đã xóa` marks the orders of the person (`buyer_erased`, `seller_erased`) and deletes the cart and the stored enforcement status, in one transaction. `UserStatusChanged`: stores whether the user is banned. Idempotent; malformed events go to the DLQ |
| `ORDER_ERASURE_DLQ_TOPIC` | `identity.events.order.dlq` | |
| `ORDER_EVENTS_TOPIC` | `order.events` | |
| `LOGISTICS_EVENTS_TOPIC` | `logistics.events` | Parcel consumer topic |
| `ORDER_LOGISTICS_CONSUMER_GROUP` | `order.logistics` | |
| `LOGISTICS_EVENTS_DLQ_TOPIC` | `logistics.events.order.dlq` | |
| `OUTBOX_POLL_INTERVAL` | `1s` | Go duration; `0` means 1s, an invalid or negative value stops startup |
| `OUTBOX_BATCH_SIZE` | `100` | |
| `OUTBOX_CLAIM_LOCK` | `60s` | Go duration |
| `RESERVATION_TTL` | `15m` | Go duration: stock-hold lifetime before the sweep releases it; also how long an unfinished checkout attempt may stay pending. Empty, invalid or non-positive falls back to the default with a WARN; boot never fails |
| `RESERVATION_SWEEP_INTERVAL` | `1m` | Go duration: cadence of the reservation sweep and of the flash release sweep. Same fallback rule |
| `PAYMENT_DEADLINE` | `24h` | Go duration: how long a non-COD order may stay unpaid before the lifecycle sweeper cancels it with `PAYMENT_EXPIRED`. Invalid or non-positive falls back with a WARN |
| `PAYMENT_REMINDER_BEFORE` | `2h` | Go duration: how long before the deadline the `OrderPaymentReminder` is emitted. Same fallback rule |
| `LIFECYCLE_SWEEP_INTERVAL` | `1m` | Go duration: lifecycle sweep cadence. Same fallback rule |
| `AUTO_COMPLETE_AFTER` | `168h` | Go duration: how long after the delivery an order auto-completes (`OrderCompleted`, completed by the timer). Strict: malformed, zero or negative stops startup |
| `RETURN_WINDOW` | `360h` | Go duration: how long after completion a return may be requested. Strict, same rule |
| `RETURN_AUTO_APPROVE_AFTER` | `72h` | Go duration: how long a return waits before it is auto-approved. Strict, same rule |
| `RETURN_AUTO_REFUND_AFTER` | `72h` | Go duration: how long after its approval a return waits for the seller before the system decides its refund, however the order was paid. Stamped at the approval. Strict, same rule |
| `SHIP_BY_AFTER` | `48h` | Go duration: the seller's ship-by deadline after payment, or after placement for cash on delivery; the seller is reminded once when it passes. Strict, same rule |
| `COD_REFUND_FLAG_WINDOW` | `720h` | Go duration: how far back the seller flag counts. Strict, same rule |
| `COD_REFUND_FLAG_MIN` | `5` | settled orders that raise the flag at the earliest; below 1 stops startup |
| `COD_REFUND_FLAG_PERCENT` | `20` | the share of the delivered cash orders must be above this; outside 1 to 100 stops startup |

Drift gate: `TestEnvExampleInSync` (`internal/config/config_test.go`) fails if `.env.example` and the declared env keys differ in either direction (run by `make check-env UNIT=contexts/ordering/order`). `.env.example` points `DATABASE_URL` at `localhost:5437`; compose uses `postgres:5432`.

### Feature flag: checkout kill-switch

Boolean flag `checkout-enabled` (the SDK `flags` package), evaluated through OpenFeature with the Flipt provider at the start of `CreateOrder`. It **fails open**: if Flipt is unreachable, errors, or exceeds `FEATURE_FLAGS_EVAL_TIMEOUT`, checkout stays enabled. Only an explicit OFF in Flipt returns `FailedPrecondition: checkout is temporarily unavailable`. Flip it in the Flipt UI; no redeploy is needed.

## Run locally

Root compose (preferred), from the repo root:

```bash
docker compose up -d --build            # whole stack: shared infra + services + migrate jobs
docker compose up -d --build order # this service and its dependencies (order-migrate, redpanda-init, Postgres)
```

`order` is wired in `infra/compose/services.yaml` with Flipt at `flipt:9000`, promotion at `promotion:50061`, and topics created by `redpanda-init`. Its gRPC port is reachable only on the compose network as `order:50055`; use the gateway from the host.

Standalone (no compose): generate code (below), run `make migrate UNIT=contexts/ordering/order` against a Postgres with a `DATABASE_URL` of the login `order_migrator`, then, in this directory:

```bash
set -a; . ./.env; set +a   # from .env.example; the process reads the environment and does not load .env itself
go run ./cmd/server
```


## Build, test and lint

```bash
make proto   # writes packages/go/gen; once, and after a proto change
make build UNIT=contexts/ordering/order                  # go build ./...
make check UNIT=contexts/ordering/order                  # vet + lint + test (-race, Docker required) + check-env
GO_SDK_REQUIRE_DOCKER=1 make test UNIT=contexts/ordering/order
docker compose build order
```

The targets come from the root `Makefile`, run from the repository root; lint uses the SDK `.golangci.yml`. Tests that need Postgres or Kafka use the SDK `testkit` containers and fail, not skip, when `GO_SDK_REQUIRE_DOCKER=1` and Docker is missing.

## Spec and verification

- `FEATURES.yaml` (in this directory) lists the user-facing features and their e2e coverage in `e2e`.
- Verify from the repo root: `make -C e2e features-check` (manifests and coverage) and `make -C e2e spec-check CHANGE=<id>` (every scenario of an OpenSpec change is green).
- Changes go through OpenSpec (`openspec/changes/<id>` at the repo root): propose, implement code and e2e together, verify, archive. See the root `README.md` (ASDLC).

## Gotchas

- The stubs in `packages/go/gen` are shared by every Go unit and gitignored. Run `make proto` after a clone and after a proto change;
  the build, the tests and the image build fail without them. Never hand-edit them.
- The contract is `contracts` (ADR-0021). Change it there and regenerate; `contracts/buf.gen.yaml` covers every package.
- `coverage.out` and `coverage.summary` in the directory are stray test artifacts, not part of the build.

## Known gaps

- `CalculateShippingFee` is unauthenticated.
- Accepted: the scope `order.read` is for service principals only, and no role holds an `order.write` scope. For users, authorization is only the ownership and admin-scope checks above. Principal metadata is trusted as forwarded.
- `reserveStock` (`internal/order/saga.go`) reports every `ReserveStock` failure as `OUT_OF_STOCK`, so a `listing` outage reads as short stock to the buyer.
- A failed `PaymentSettled` leaves the order PENDING until the lifecycle sweeper cancels it at `payment_due_at` (`PAYMENT_EXPIRED`).

## Links

- Rules and recipe: root `AGENTS.md`.
- ADRs in `docs/adr/`: 0001 proto distribution, 0002 async broker, 0003 / 0006 / 0010 auth and zero trust, 0007 durable saga and compensation, 0008 inventory reservation model, 0009 payment-order event integration, 0013 seller demand forecasting and order warehouse integration (order events).

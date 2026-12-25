## REMOVED Requirements

### Requirement: Seller ship-by deadline is stamped at payment or COD placement

**Reason**: its scenario "A passed ship_by changes nothing" expects no event, but a late seller is now reminded once.
**Migration**: replaced by "Seller ship-by deadline is stamped once and never cancels an order", which keeps the other scenarios unchanged.

## ADDED Requirements

### Requirement: Seller ship-by deadline is stamped once and never cancels an order

When an order moves to PAID, `order` SHALL set `ship_by` to `paid_at` plus `SHIP_BY_AFTER` (default 48 hours), and the `OrderPaidEvent` row written in the same transaction SHALL carry `seller_id` and `ship_by`. When a cash-on-delivery order is placed, `ship_by` SHALL be `created_at` plus `SHIP_BY_AFTER` and the `OrderPlaced` event SHALL carry it; an online-pay order SHALL have no `ship_by` until paid. A cancelled order SHALL keep whatever `ship_by` it had. `ship_by` SHALL NOT change after it is set. When `ship_by` passes, nothing SHALL cancel the order or change its status or `updated_at`; the only effects SHALL be the once-only `ship_reminder_sent_at` stamp and its `OrderShipReminder` event, defined in `order-lifecycle-guards`.

#### Scenario: Order receipt: Payment stamps ship_by and the paid event carries it
- **WHEN** an online order is paid at time T
- **THEN** the order reads `ship_by` equal to T plus the configured value and its `OrderPaidEvent` carries the same `ship_by` and the order's `seller_id`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/confirm_receipt_test.go` `TestGetOrder_LifecycleDeadlinesOnTheWire`

#### Scenario: Order receipt: A cash-on-delivery order gets ship_by at placement
- **WHEN** a buyer places a COD order
- **THEN** the order reads `ship_by` equal to its creation time plus the configured value and its `OrderPlaced` carries the same `ship_by`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/confirm_receipt_test.go` `TestGetOrder_LifecycleDeadlinesOnTheWire`

#### Scenario: Order receipt: An unpaid online order has no ship_by
- **WHEN** a buyer places an online-pay order that is still PENDING
- **THEN** the order reads no `ship_by` and its `OrderPlaced` carries none
- **VERIFIED BY**: `contexts/ordering/order/internal/store/order_completion_test.go` `TestOrderCompletion`

#### Scenario: Order receipt: A passed ship_by only reminds the seller
- **WHEN** a PAID order's `ship_by` passes without a shipment and the sweep runs
- **THEN** the order stays PAID with the same `ship_by` and `updated_at`, and the sweep writes one `OrderShipReminder` row for it and no other row
- **VERIFIED BY**: `contexts/ordering/order/internal/order/sweep_receipt_test.go` `TestPassedShipByDoesNotChangeOrder`

#### Scenario: Order receipt: A changed config does not move an existing ship_by
- **WHEN** `SHIP_BY_AFTER` is changed after an order was paid
- **THEN** that order still reads its original `ship_by`
- **VERIFIED BY**: `order` `internal/store` `TestShipByIsSnapshottedAtPayment`

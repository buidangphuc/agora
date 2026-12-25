## MODIFIED Requirements

### Requirement: An incoherent breakdown degrades to the old event shape and never blocks payment

`order` SHALL attach fields 9-12 only when `items_subtotal + shipping_fee - shop_discount_amount - platform_discount_amount - xu_amount == total_amount` and both discount shares are >= 0. `xu_amount` (field 13) SHALL always be the xu of the order. Otherwise it SHALL publish the event with fields 9-12 absent, SHALL still complete the PAID transition, and SHALL increment the counter `order_paid_breakdown_skipped_total` and log one error line without raw ids.

#### Scenario: Platform share larger than the discount is skipped
- **WHEN** an order with discount_amount 10000 and platform_discount_amount 30000 moves to PAID
- **THEN** the transition succeeds, the event has presence false on fields 9-12 and the counter increases by 1
- **VERIFIED BY**: `order` `internal/events` `TestPaidEventSkipsNegativeShopShare`

#### Scenario: Amounts that do not sum to the total are skipped
- **WHEN** an order whose items_subtotal + shipping_fee - discount_amount differs from total_amount moves to PAID
- **THEN** the transition succeeds, the event has presence false on fields 9-12 and the counter increases by 1
- **VERIFIED BY**: `order` `internal/events` `TestPaidEventSkipsIncoherentTotal`

#### Scenario: Outbox rows enqueued before deploy are not rewritten
- **WHEN** a pending `order_outbox_events` row written by the previous build is relayed after the new build starts
- **THEN** the published payload is byte-identical to the stored payload and has presence false on fields 9-12
- **VERIFIED BY**: `order` `internal/store` `TestPendingLegacyPaidRowRelayedUnchanged`

#### Scenario: Re-emitted PAID fact collapses to one row
- **WHEN** the PAID transition is replayed for an order whose event already exists
- **THEN** exactly one `order_outbox_events` row exists for the order and its payload is the first one written
- **VERIFIED BY**: `order` `internal/store` `TestPaidReplayKeepsSingleBreakdownRow`

#### Scenario: An order with xu keeps its breakdown
- **WHEN** an order with items_subtotal 200000, shipping_fee 30000, xu_amount 40000 and total_amount 190000 moves to PAID, and one whose 230000 are all xu
- **THEN** both events carry fields 9-12 and their xu_amount
- **VERIFIED BY**: `contexts/ordering/order/internal/events/paid_breakdown_test.go` `TestPaidEventOfAnOrderWithXuKeepsItsBreakdown`

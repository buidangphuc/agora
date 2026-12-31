## ADDED Requirements

### Requirement: An order that is cancelled owes its xu back

The write that cancels an order with xu SHALL mark the xu of its undo as owed (`xu-refunds`), whether the order was paid or not. A single cancel SHALL call `ReturnXu` for the order within the 2 s that it also has for stock and voucher. The cancel of the orders of a banned seller SHALL leave it to the sweep. The sweep SHALL repeat until the return is done. `ReleaseXu` SHALL be used only for a checkout that placed no order.

#### Scenario: XUH-16 Every unpaid ending returns the xu of its order
- **WHEN** an unpaid order with xu is cancelled by its buyer, by the payment deadline, by an admin or because its seller is banned, and a cash-on-delivery order is cancelled
- **THEN** the order returns its xu once, the other order of the checkout keeps its xu, and nothing is owed after the sweep
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_cancel_pg_test.go` `TestEveryUnpaidEndingReturnsTheXuOfItsOrder`

#### Scenario: XUH-17 A cancel owes only the xu that are left
- **WHEN** a paid order with xu of which a goodwill refund gave some back, and an unpaid order without xu, are cancelled
- **THEN** the first returns the rest of its xu under `cancel:<order_id>`, the second makes no call, and `ReleaseXu` is not called
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_cancel_pg_test.go` `TestACancelOwesOnlyTheXuThatAreLeft`

## REMOVED Requirements

### Requirement: An order that ends unpaid owes its xu back

**Reason**: The rule no longer depends on whether the order was paid.

**Migration**: "An order that is cancelled owes its xu back" of this capability.

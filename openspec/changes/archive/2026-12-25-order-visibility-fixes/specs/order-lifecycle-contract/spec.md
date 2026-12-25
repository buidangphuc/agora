## ADDED Requirements

### Requirement: order.events carries the ship reminder

`order.proto` SHALL define `OrderShipReminder {order_id=1, seller_id=2 (string), ship_by=3 (Timestamp)}`. Its comment SHALL state that it goes through the outbox to `order.events` with `EventEnvelope.type` as the dispatch key, that it is emitted once per order after `ship_by`, and that it cancels nothing. Its event id SHALL be stable per order.

#### Scenario: Order lifecycle contract: The ship reminder has fixed fields and documented semantics
- **WHEN** the descriptor test reads `OrderShipReminder`
- **THEN** its fields equal the list above without any other field, so it does not name the buyer, a message with every field set round-trips, and the comment states the rules above
- **VERIFIED BY**: `contracts/platform/order/v1/lifecycle_compat_test.go` `TestLifecycleContract_ShipReminderIsFixedAndDocumented`

#### Scenario: Order lifecycle contract: The ship reminder envelope matches the contract
- **WHEN** `order` builds the outbox row of a reminded order
- **THEN** the envelope type is the full message name, the key is the order id, the occurrence time is the stamp and the event id is the same for every build of that order
- **VERIFIED BY**: `contexts/ordering/order/internal/events/envelope_test.go` `TestShipReminderEnvelopeMatchesContract`

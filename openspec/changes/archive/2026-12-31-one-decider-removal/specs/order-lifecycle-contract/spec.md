## ADDED Requirements

### Requirement: order.events carries three lifecycle messages

`order.proto` SHALL define, with exactly these field numbers:
- `OrderPlaced {order_id=1, buyer_id=2, seller_id=3 (string), payment_method=4 (platform.payment.v1.PaymentMethod), total_amount=5 (int64), currency=6, placed_at=7, payment_due_at=8, ship_by=9 (Timestamp)}`
- `OrderPaymentReminder {order_id=1, buyer_id=2, total_amount=3 (int64), currency=4, payment_due_at=5 (Timestamp)}`
- `OrderCompleted {order_id=1, buyer_id=2, seller_id=3, total_amount=4 (int64), currency=5, completed_by=6 (CompletedBy), completed_at=7, return_window_ends_at=8 (Timestamp), paid_online=9 (bool)}`

The comments SHALL state: events go through the order outbox to `order.events` keyed by order id with `EventEnvelope.type` equal to the full message name; `OrderPlaced` is emitted for every placed order, `payment_due_at` is unset for COD and `ship_by` is set for COD only; `OrderPaymentReminder` is emitted once per order at `payment_due_at - 2h`; `OrderCompleted` is emitted once per order and is consumed by the referral reward and by dispute escalation. A created return is announced by `ReturnChanged` (`undo-contract`).

#### Scenario: Order lifecycle contract: New event messages have fixed fields
- **WHEN** the descriptor test reads `OrderPlaced`, `OrderPaymentReminder` and `OrderCompleted`
- **THEN** every field name, number and type equals the list above and no other field exists
- **VERIFIED BY**: Go descriptor test `lifecycle_compat_test.go` (tasks 2.1)

#### Scenario: Order lifecycle contract: Completed event round-trips
- **WHEN** an `OrderCompleted` with `completed_by` `COMPLETED_BY_SYSTEM`, `paid_online` true, `total_amount` 9223372036854775807 and both timestamps set is serialised and parsed
- **THEN** every field parses back equal and the int64 is unchanged (no float or narrowing)
- **VERIFIED BY**: Go round-trip test `lifecycle_compat_test.go` (tasks 2.1)

#### Scenario: Order lifecycle contract: COD placed event round-trips without a deadline
- **WHEN** an `OrderPlaced` with `payment_method` `PAYMENT_METHOD_COD`, `ship_by` set and `payment_due_at` unset is serialised and parsed
- **THEN** `ship_by` parses back equal and `payment_due_at` is unset (`has` is false)
- **VERIFIED BY**: Go round-trip test `lifecycle_compat_test.go` (tasks 2.1)

#### Scenario: Order lifecycle contract: The reminder event round-trips
- **WHEN** an `OrderPaymentReminder` with every field set is serialised and parsed
- **THEN** every field parses back equal
- **VERIFIED BY**: Go round-trip test `lifecycle_compat_test.go` (tasks 2.1)

#### Scenario: Order lifecycle contract: Event semantics are documented
- **WHEN** a reader opens the comments of the three messages
- **THEN** they state the outbox/`order.events` key and envelope type rule, "every placed order", "unset for COD" for `payment_due_at`, "COD only" for `ship_by`, and "once per order" for reminder and completed
- **VERIFIED BY**: comment-text assertion in `lifecycle_compat_test.go` (tasks 2.1)

## MODIFIED Requirements

### Requirement: Cancel and refund events carry the lines and the time of the sale

`order.proto` SHALL define, with exactly these numbers and without a change to an earlier field that stays:
- `OrderCancelled`: `repeated OrderLineItemFact items = 9` and `Timestamp paid_at = 10`; the numbers 11 and 12 and their former names SHALL be reserved.
- `UndoDecided`: `Timestamp sale_paid_at = 27` and `repeated OrderLineItemFact order_items = 29` (`undo-contract`).

`ReturnRefunded`, `ReturnRequested`, `ReturnSettledOutside`, `CodPlatformShareReversed`, `OrderRefundRecorded`, `PaymentRefunded` and `PaymentService.RefundPayment` SHALL NOT exist.

The comments SHALL state that `OrderCancelled.paid_at` is unset when the order was never paid.

#### Scenario: Net order facts: The correction fields have fixed numbers
- **WHEN** the descriptor test reads `OrderCancelled`
- **THEN** the message has exactly its earlier fields and the two fields with the names, numbers and types above, and 11 and 12 are reserved
- **VERIFIED BY**: `contracts/platform/order/v1/net_facts_compat_test.go` `TestNetFacts_CorrectionFieldsAreFixed`, `contracts/platform/order/v1/lifecycle_compat_test.go` `TestLifecycleContract_ReturnAndEventAdditionsAreFixed`

#### Scenario: One decider: The older way is not in the contract
- **WHEN** the descriptor test looks for the seven removed names, and for `DisputeResolved`
- **THEN** none of the seven exists, and `DisputeResolved` does
- **VERIFIED BY**: `contracts/platform/order/v1/one_decider_contract_test.go` `TestTheOldWayToRefundIsGone`

#### Scenario: Net order facts: The meaning of the correction fields is documented
- **WHEN** a reader opens the comment of `OrderCancelled.paid_at`
- **THEN** it contains the statement of the requirement
- **VERIFIED BY**: `contracts/platform/order/v1/net_facts_compat_test.go` `TestNetFacts_CorrectionFieldsAreDocumented`

#### Scenario: Net order facts: An event without the correction fields still parses
- **WHEN** an `OrderCancelled` written without the two fields, and one written with the former fields 11 and 12, are parsed with the new schema
- **THEN** both parse, in the first `items` is empty and `paid_at` is unset, and in the second the former fields are skipped without an error
- **VERIFIED BY**: `contracts/platform/order/v1/net_facts_compat_test.go` `TestNetFacts_EventsWithoutTheCorrectionFieldsParse`

## REMOVED Requirements

### Requirement: order.events gains four lifecycle messages

**Reason**: `ReturnRequested` is replaced by `ReturnChanged`.

**Migration**: "order.events carries three lifecycle messages" of this capability.

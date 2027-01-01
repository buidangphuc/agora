## MODIFIED Requirements

### Requirement: Order, OrderReturn and existing events gain lifecycle fields

`Order` SHALL gain, with exactly these numbers: `payment_due_at=18`, `ship_by=19`, `shipped_at=20`, `completed_at=21`, `return_window_ends_at=22` (Timestamp), `cancel_reason=23` (`CancelReason`), `auto_complete_at=24` (Timestamp); fields 1-17 SHALL be unchanged; numbers 25 and above belong to q11-checkout-coherence and this slice neither adds nor asserts anything about them. `OrderReturn` SHALL reserve the number 10 and the name `can_escalate`. `OrderCancelled` SHALL gain `CancelReason reason_code = 8`. `OrderPaidEvent` SHALL gain `string seller_id = 7` and `Timestamp ship_by = 8`. The comments SHALL carry the derivations: `payment_due_at` = created_at + 24h and unset for COD and for orders placed before the deploy; `ship_by` = paid_at (COD: created_at) + 2 days; `return_window_ends_at` = completed_at + 15 days; `auto_complete_at` = delivered_at + 7 days and unset unless SHIPPED; durations are env config read when the field is snapshotted.

#### Scenario: Order lifecycle contract: Order lifecycle fields have fixed numbers
- **WHEN** the descriptor test reads `Order`
- **THEN** fields 1 to 17 equal the committed expectations and fields 18 to 24 are `payment_due_at`, `ship_by`, `shipped_at`, `completed_at`, `return_window_ends_at`, `cancel_reason` (`CancelReason`), `auto_complete_at` with the types above (fields numbered 25 or higher are not asserted; q11-checkout-coherence owns them)
- **VERIFIED BY**: Go descriptor test `lifecycle_compat_test.go` (tasks 2.1)

#### Scenario: Order lifecycle contract: Return and event additions are fixed
- **WHEN** the descriptor test reads `OrderReturn`, `OrderCancelled` and `OrderPaidEvent`
- **THEN** `OrderCancelled.reason_code`=8 (`CancelReason`), `OrderPaidEvent.seller_id`=7 (string) and `OrderPaidEvent.ship_by`=8 (Timestamp) exist, `OrderReturn` has no field 10, and every other previously existing field of the three messages keeps its name and number
- **VERIFIED BY**: Go descriptor test `lifecycle_compat_test.go` (tasks 2.1)

#### Scenario: Order lifecycle contract: Order with lifecycle fields round-trips
- **WHEN** an `Order` with `payment_due_at` 2026-10-17T00:00:00Z, `cancel_reason` `CANCEL_REASON_PAYMENT_EXPIRED` and `auto_complete_at` 2026-10-24T00:00:00Z is serialised and parsed
- **THEN** every field parses back equal, and an `Order` with none of fields 18-24 set parses back with all seven unset (COD has no `payment_due_at`)
- **VERIFIED BY**: Go round-trip test `lifecycle_compat_test.go` (tasks 2.1)

#### Scenario: Order lifecycle contract: Old readers skip the new Order fields
- **WHEN** bytes of an `Order` carrying fields 18-24 are parsed with a schema that knows only fields 1-17
- **THEN** parsing succeeds, fields 1-17 are intact and 18-24 are skipped without error
- **VERIFIED BY**: Go test `lifecycle_compat_test.go` (tasks 2.1)

#### Scenario: Order lifecycle contract: Unknown cancel reason value parses
- **WHEN** `Order` bytes whose `cancel_reason` varint is 99 are parsed
- **THEN** parsing succeeds and the stored enum number is 99 (proto3 open enum), so a consumer built later can still read the order
- **VERIFIED BY**: Go test `lifecycle_compat_test.go` (tasks 2.1)

#### Scenario: Order lifecycle contract: Derivation rules are documented
- **WHEN** a reader opens the comments of the `Order` fields 18-24
- **THEN** they contain the derivations listed in the requirement (created_at + 24h, unset for COD, before the deploy, 2 days, 15 days, delivered_at, 7 days)
- **VERIFIED BY**: comment-text assertion in `lifecycle_compat_test.go` (tasks 2.1)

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
- **WHEN** the descriptor test looks for the seven removed names
- **THEN** none of the seven exists
- **VERIFIED BY**: `contracts/platform/order/v1/one_decider_contract_test.go` `TestTheOldWayToRefundIsGone`

#### Scenario: Net order facts: The meaning of the correction fields is documented
- **WHEN** a reader opens the comment of `OrderCancelled.paid_at`
- **THEN** it contains the statement of the requirement
- **VERIFIED BY**: `contracts/platform/order/v1/net_facts_compat_test.go` `TestNetFacts_CorrectionFieldsAreDocumented`

#### Scenario: Net order facts: An event without the correction fields still parses
- **WHEN** an `OrderCancelled` written without the two fields, and one written with the former fields 11 and 12, are parsed with the new schema
- **THEN** both parse, in the first `items` is empty and `paid_at` is unset, and in the second the former fields are skipped without an error
- **VERIFIED BY**: `contracts/platform/order/v1/net_facts_compat_test.go` `TestNetFacts_EventsWithoutTheCorrectionFieldsParse`

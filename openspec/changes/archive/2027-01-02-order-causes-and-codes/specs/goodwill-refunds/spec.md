## MODIFIED Requirements

### Requirement: A staff refund is audited before it is decided

When `OrderService.CreateGoodwillRefund` is called by a principal of type user holding `payment.refund`, the system SHALL write one `audit` event with `action=order.goodwill_refund`, `target_type=order`, `target_id` equal to the order id, `actor_id` equal to the caller's id and `metadata` holding exactly `refund_id`, `goods_amount`, `shipping_amount`, `borne_by` and `reason`, and only then decide the refund. The refund id SHALL be recorded as it was sent. The note SHALL NOT be copied. Calls that are refused before the audit write (a wrong request, an unknown order, a missing right) SHALL write no event.

#### Scenario: Admin refund writes one audit event and refunds
- **WHEN** a member with `payment.refund` and user id "adm-1" gives back 200000 of the goods of the shipped order "O-1" with the refund id "rf-1"
- **THEN** the call returns success, the order has 200000 goods undone, and exactly one audit event exists with action `order.goodwill_refund`, target `order`/"O-1", actor "adm-1" and metadata `refund_id`="rf-1", `goods_amount`="200000", `shipping_amount`="0", `borne_by`="UNDO_BEARER_SELLER"
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_audit_test.go` `TestAStaffRefundWritesOneAuditEvent`

#### Scenario: Audit is written before the refund
- **WHEN** a staff refund runs
- **THEN** the recorded call order is the audit write first and the transaction of the refund second
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_audit_test.go` `TestAStaffRefundIsAuditedFirst`

#### Scenario: Admin refund is audited end to end
- **WHEN** a member with `payment.refund` refunds 200000 of a paid order through the gateway with the refund id "rf-e2e-1"
- **THEN** the call succeeds and QueryAuditLog by target_type `order` and the order id returns exactly one event with action `order.goodwill_refund`, the member's user id as actor and metadata `refund_id`="rf-e2e-1" and `goods_amount`="200000"
- **VERIFIED BY**: `e2e/tests/e2e/features/payment/admin_refund_audit.feature` `Admin refund is audited end to end`

#### Scenario: Admin who is the order's seller is audited
- **WHEN** a user holding `payment.refund` who is also the seller of the order refunds a part of it
- **THEN** the call returns success and exactly one audit event exists with action `order.goodwill_refund` and that user's id as actor
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_audit_test.go` `TestAMemberWhoSellsIsAudited`

#### Scenario: Audit is called as the service principal
- **WHEN** the audit client of `order` sends the event of a staff refund
- **THEN** the outgoing principal is `service-order` of type `service` with the scope `audit.write`, and the principal of the caller is absent
- **VERIFIED BY**: `contexts/ordering/order/internal/upstream/audit_test.go` `TestAuditWriterUsesServicePrincipal`

#### Scenario: Reason is not copied into the audit event
- **WHEN** a member with `payment.refund` refunds with the note "buyer complaint 123" and a refund id of 64 characters
- **THEN** the metadata keys are exactly the four of the requirement, the refund id is not cut, and no value holds the note
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_audit_test.go` `TestTheAuditOfARefundHoldsNoNote`

#### Scenario: Refusal before the audit write writes no event
- **WHEN** a member with `payment.refund` calls it with an empty order id, an invalid refund id, a sum of 0, no reason code, or an unknown order, and a visitor calls it
- **THEN** the calls return `InvalidArgument` (first four), `NotFound` and `Unauthenticated`, and no audit event is written
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_audit_test.go` `TestARefusedRequestIsNotAudited`

### Requirement: The seller and staff give money back, and staff say who bears it

`CreateGoodwillRefund` SHALL be open to the seller of the order and to a principal of type user with `payment.refund`, who acts as staff on an own order too. Everybody else, a service included, SHALL get `PERMISSION_DENIED`, and a visitor `UNAUTHENTICATED`. Goods and shipping SHALL NOT be negative and their sum SHALL be above 0; the request SHALL name a reason code, and the note SHALL have at most 500 characters after trimming and at least 1 for OTHER. The note SHALL be kept with the undo and SHALL NOT be answered, logged, audited or sent in an event. The answer SHALL name the undo, its parts, its channel and its claim, and not the order. Staff SHALL be able to name the seller or AGORA as the bearer, and a refund without a named bearer SHALL be borne by the seller; a seller who names AGORA SHALL get `PERMISSION_DENIED`. The bearer SHALL be in the audit entry, in the undo and in its event, and SHALL NOT change what the buyer gets.

#### Scenario: Goodwill: Nobody else gives money back

- **WHEN** a visitor, the buyer, another seller, a user with `payment.view` and `order.edit`, and a service with every permission name call it for a paid order
- **THEN** the visitor gets `UNAUTHENTICATED`, the others `PERMISSION_DENIED`, and nothing is undone or audited
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_test.go` `TestNobodyElseGivesMoneyBack`

#### Scenario: Goodwill: A wrong request is refused before anything is read

- **WHEN** a call has no order id, a refund id of 0 or 65 characters or with a space, a negative amount, a sum of 0, no reason code, or a note of 501 characters
- **THEN** each fails with `INVALID_ARGUMENT`, and no audit entry and no undo exist
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_test.go` `TestAWrongGoodwillRequestIsRefused`

#### Scenario: Goodwill: The note stays with the undo

- **WHEN** staff refund with a note
- **THEN** the note is in `order_undos`, and it is missing in the answer, the audit entry, the outbox and the log
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_test.go` `TestTheNoteOfAGoodwillRefundStaysWithTheUndo`

#### Scenario: Goodwill: Staff choose who bears a refund

- **WHEN** a seller names AGORA, and staff name AGORA, SELLER and nobody for equal orders, paid online and in cash
- **THEN** the seller gets `PERMISSION_DENIED` and nothing is written or audited; the refunds of staff have the same parts, the bearers AGORA, SELLER and SELLER in undo, event and audit entry
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_test.go` `TestStaffChooseWhoBearsAGoodwillRefund`

#### Scenario: Goodwill: A repeat with another bearer is another refund

- **WHEN** an applied refund id of a refund borne by the seller is sent again with AGORA
- **THEN** the call fails with `REFUND_ID_TAKEN` and nothing is written
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestARepeatWithAnotherBearerIsRefused`

## ADDED Requirements

### Requirement: A goodwill refund names why it is paid

`CreateGoodwillRefund` SHALL take a `GoodwillReason` other than UNSPECIFIED, keep it with the undo and answer it to staff; the note is optional, required for OTHER, and at most 500 characters.

#### Scenario: A goodwill refund without a reason
- **WHEN** staff refund without a reason, or with OTHER and no note
- **THEN** the call is refused and nothing is refunded
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_reason_test.go` `TestAGoodwillRefundNeedsAReason`

# goodwill-refunds Specification

## Purpose
Says who may give money back without a request of the buyer, how much of an order that may take, and how `order` decides and records it once.

## Requirements

### Requirement: Order decides a goodwill refund like every other undo

`order` SHALL decide a goodwill refund under the lock of the order row and write one undo `rpc:<refund_id>` of kind GOODWILL with `UndoDecided` in the same transaction. The caller names the goods and the shipping to give back; the parts SHALL come from `undocalc`. The goods and the shipping SHALL each be at most what is left of them without what the claims that are PENDING or APPROVED reserve (`undo-record`) and what the open holds reserve (`dispute-holds`). Of an order without a paid time the goods SHALL also be at most what is left without the largest REJECTED claim that the buyer can still dispute, counted with the goods that a ruling would give for it now, so that claims for the same goods are not reserved twice; a claim that is only rejected SHALL NOT hold the shipping. Else the call SHALL fail with `FAILED_PRECONDITION`, reason `REFUND_ABOVE_REST` and both rests. The buyer SHALL have paid: the order has a paid time and is PAID, SHIPPED or COMPLETED, or it has none, is delivered and is SHIPPED or COMPLETED, else the reason is `ORDER_NOT_REFUNDABLE`. A refund of a PAID order that would leave all its goods undone, or nothing of an order whose vouchers paid all goods, SHALL fail with the reason `CANCEL_ORDER_INSTEAD`. A goodwill refund SHALL close the goods only when goods were paid and the goods undone reach them; then the sold count SHALL fall as after a return. When vouchers paid all goods, a goodwill refund SHALL NOT close the goods or take the voucher part of the goods back, because the buyer keeps the goods;
once every unit is back it SHALL keep `all_goods_undone`. A goodwill refund SHALL have no time limit and SHALL give no voucher back.

#### Scenario: Goodwill: A part of an order is given back

- **GIVEN** a shipped order of 392000 dong and 37000 xu with 397000 for goods, of which a return of 82396 is decided
- **WHEN** its seller gives 20000 of the goods back with the refund id R1
- **THEN** the undo `rpc:R1` has seq 2, channel PROVIDER, 18275 dong, 1725 xu and a voucher part of 2519, and one `UndoDecided` with the kind GOODWILL and the bearer SELLER exists
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestAGoodwillRefundWritesOneUndo`

#### Scenario: Goodwill: The value of an open return cannot be taken

- **WHEN** a claim of 300000 without goods on the untouched order waits for its answer, and staff refund 97001 of the goods, then 97000 with the shipping of 32000
- **THEN** the first fails with `REFUND_ABOVE_REST`, `goods_left` 97000 and `shipping_left` 32000, the second succeeds, and the claim can still be decided in full
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestAGoodwillRefundCannotTakeTheValueOfAnOpenReturn`

#### Scenario: Goodwill: Claims of the same goods are reserved once

- **WHEN** a completed cash order of 500000 has a claim of 300000 without goods rejected and a second one of 300000 rejected or still open, both inside the time for a dispute, and the seller refunds 200001 and then 200000 of the goods
- **THEN** the first fails with `REFUND_ABOVE_REST` and `goods_left` 200000 and the second succeeds
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestAClaimAskedAgainAfterARejectionIsReservedOnce`

#### Scenario: Goodwill: A full refund before shipping is refused

- **WHEN** a paid order that is not shipped gets a refund of all its goods, of 300000 and then of the last 97000, and of the whole shipping fee alone
- **THEN** the first and the third fail with `CANCEL_ORDER_INSTEAD` and write nothing, the others succeed, and after shipping the last 97000 are accepted
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestAFullRefundBeforeShippingIsRefused`

#### Scenario: Goodwill: The buyer keeps goods that vouchers paid

- **GIVEN** an order with goods of 100000 and shipping of 30000, of which a platform voucher paid 100000
- **WHEN** staff give back the shipping of 30000 once the order is shipped, and on two equal orders 10000 before a return of every unit as defective, and 29999 before a cancel of the paid order
- **THEN** the first undo has a voucher part of 0, `all_goods_undone` is false and the sold count stays; the return of 20000 and the cancel of 1 each carry the voucher of 100000 and `all_goods_undone`; and a refund of 30000 before shipping fails with `CANCEL_ORDER_INSTEAD`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestAGoodwillRefundLeavesGoodsThatVouchersPaid`

#### Scenario: Goodwill: An order that nobody paid cannot be refunded

- **WHEN** a refund is asked for an unpaid online order, a cash order that is placed or on the road, and a cancelled order that was paid
- **THEN** each fails with `ORDER_NOT_REFUNDABLE` and writes nothing
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestAGoodwillRefundNeedsAPaidOrder`

#### Scenario: Goodwill: Refunds and returns at once keep the caps

- **WHEN** eight goodwill refunds, two decisions of returns and a new request reach one order at the same time
- **THEN** no call fails with an internal error, and what is undone and reserved never passes the goods or the shipping paid
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestGoodwillAndReturnsAtOnceKeepTheCaps`

#### Scenario: Goodwill: Goods given back leave the sold count once

- **WHEN** the goods of a completed order are given back in part by a return and the rest by a goodwill refund, and then its shipping
- **THEN** the sold count of its listings falls once, with the refund that takes the last goods
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestGoodsGivenBackLeaveTheSoldCountOnce`

#### Scenario: Goodwill: A failed write leaves the order unchanged

- **WHEN** building or enqueueing `UndoDecided` fails during a goodwill refund of an online and of a cash order
- **THEN** no undo, no claim and no event exist, and nothing of the order is undone
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestAFailedGoodwillRefundLeavesTheOrderUnchanged`

#### Scenario: Goodwill: A cash order is refundable once delivered

- **WHEN** a shipped and a completed cash order, each with and without a delivery, get a refund
- **THEN** only the delivered ones are accepted
- **VERIFIED BY**: `contexts/ordering/order/internal/store` `TestACashGoodwillNeedsADelivery`

#### Scenario: Return lines: A rejected return does not hold the fee

- **WHEN** a return of all units of the worked order of 397000 goods and 32000 shipping, bought in cash, is rejected, and staff give the 32000 as goodwill: after the same units were claimed again out of a change of mind and decided, on an equal order after 397000 without goods were decided, and on a third with no other claim, whose return staff then rule for the buyer
- **THEN** all three goodwill refunds are accepted, and the ruling on the third gives 397000 goods and no shipping, 429000 in all
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestARejectedReturnDoesNotHoldTheFee`

#### Scenario: Goodwill: The value of a rejected cash return can be given later

- **GIVEN** a completed cash order of 500000 whose claim of 300000 without goods was rejected
- **WHEN** the seller refunds 300000 of the goods on day 6, again on day 8 after the return window, and for an equal order on the day after the buyer lost his dispute
- **THEN** the first fails with `REFUND_ABOVE_REST` and `goods_left` 200000, and the other two succeed
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestTheValueOfARejectedCashReturnCanBeGivenLater`

#### Scenario: Goodwill: A disputed return keeps its value

- **GIVEN** an online and a cash order of 500000, each with a rejected claim of 300000 without goods and an open hold
- **WHEN** the seller refunds 200001 and then 200000 of the goods, and staff then rule for the buyer
- **THEN** the first fails with `REFUND_ABOVE_REST`, the second succeeds, and the ruling gives 300000 on both orders
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestADisputedReturnKeepsItsValue`

#### Scenario: Goodwill: Only a dispute holds the fee

- **GIVEN** two completed cash orders with 397000 for goods and 32000 for shipping, whose returns of all goods as defective, 429000 with the shipping, were rejected
- **WHEN** the seller gives the 32000 as goodwill, on the first before the buyer disputes and on the second after it, and staff award everything on both
- **THEN** the first refund is accepted and its ruling gives 397000, the second fails with `REFUND_ABOVE_REST` and `shipping_left` 0 and its ruling gives 429000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestOnlyADisputeHoldsTheFee`

### Requirement: A refund id is applied once

A refund id SHALL have 1 to 64 characters of letters, digits, `.`, `_`, `:` and `-`, else the call SHALL fail with `INVALID_ARGUMENT`. A call that repeats an applied id with the same order, goods, shipping and bearer SHALL answer the stored refund and write nothing, whatever the order allows by then. Any other use of an applied id SHALL fail with `ALREADY_EXISTS` and reason `REFUND_ID_TAKEN`. The gateway SHALL make one attempt per call.

#### Scenario: Goodwill: A repeat refunds once

- **WHEN** the refund that took all that was left of a shipped order is sent again, and eight calls with one new id reach another order at the same time
- **THEN** every call succeeds with the same undo id and parts, and each order has one undo for the id
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestARepeatedRefundIDRefundsOnce`

#### Scenario: Goodwill: An id cannot be used for another refund

- **WHEN** an applied id is sent with other goods, with the amount moved to shipping, for another order, and for two orders at the same time
- **THEN** each other use fails with `REFUND_ID_TAKEN`, of the two at once exactly one succeeds, and nothing else is written
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestAnAppliedRefundIDIsRefusedForAnotherRefund`

#### Scenario: Goodwill: The gateway does not repeat a refund

- **WHEN** `order` answers `UNAVAILABLE` to a `CreateGoodwillRefund` through the gateway
- **THEN** the gateway made one attempt and passes the error on
- **VERIFIED BY**: `edge/gateway/internal/edge/write_once_test.go` `TestOnlyRepeatableReadsAreRetriedOnUnavailable`

### Requirement: A goodwill refund of a cash order is a claim on the cash

For an order that was never paid online `order` SHALL write, in the transaction of the refund, a return of kind REFUND_ONLY that is already REFUND_DECIDED, and the undo SHALL have the channel SELLER_CASH and carry its return id. The cash SHALL follow `cash-refund-claims`, and the buyer SHALL be able to dispute it from 3 days after the decision. No `ReturnChanged` SHALL be written for this claim. The kind of its undo, GOODWILL, and not the kind of the claim SHALL tell it from a claim without goods that a buyer asked for. The cash that a seller reports for it SHALL count for his flag when he decided the refund himself, and SHALL NOT when staff did (`seller-cod-flags`).

#### Scenario: Goodwill: A cash refund is owed by the seller

- **WHEN** staff give back 20000 of the goods of a completed cash order of 392000 dong and 37000 xu
- **THEN** one return of kind REFUND_ONLY exists with the state SELLER_OWES, the seller owes 18276, 1724 xu go back to the buyer at once, and no event says that a return was asked for
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestACashGoodwillIsAClaimOnTheCash`

#### Scenario: Goodwill: The cash is followed to its end

- **WHEN** the seller reports the cash of a goodwill refund and the buyer confirms it, and the buyer of another one that stays owed asks for a dispute 2 days and 3 days after the decision
- **THEN** the first ends in CASH_DONE, and the second cannot be disputed on day 2 and can on day 3
- **VERIFIED BY**: `contexts/ordering/order/internal/order/goodwill_test.go` `TestTheCashOfAGoodwillIsFollowedToItsEnd`

#### Scenario: Goodwill: A cash refund in two browsers

- **WHEN** a member with `order.view` and `payment.refund` refunds a completed cash order on its page, the seller reports the cash and the buyer confirms it
- **THEN** the buyer sees "Hoàn tiền thiện chí" with the cash, and the claim ends as done
- **VERIFIED BY**: `e2e/tests/e2e/features/order/goodwill_refund.feature` `Goodwill: Staff refund a cash order and the buyer confirms`

#### Scenario: Goodwill: Staff cannot answer a claim that nobody asked for

- **WHEN** a goodwill refund in cash and a claim without goods of a buyer are shown to the buyer, the seller and staff
- **THEN** the first reads "Hoàn tiền thiện chí" and no app offers to approve or to reject it, and the second reads "Hoàn tiền, không trả hàng" and can be approved and rejected
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `names a goodwill refund and offers only its cash steps`; `apps/buyer/src/features/order/UndoSection.test.tsx` `names a goodwill refund and offers only its cash steps`; `apps/admin/src/features/orders/ReturnQueueView.test.tsx` `names a goodwill refund and offers only its cash steps`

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

### Requirement: A staff refund fails closed when audit is unavailable

If the audit event cannot be written (`audit` returns an error or times out after 2 s), a `CreateGoodwillRefund` by `payment.refund` SHALL return `Unavailable` with message `audit trail unavailable`, and no undo, no claim and no event SHALL exist.

#### Scenario: Audit error leaves the order unchanged
- **WHEN** `audit` returns an error during a staff refund of an online and of a cash order
- **THEN** each call returns `Unavailable` with message `audit trail unavailable`, nothing of the orders is undone, and the outbox is empty
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_audit_test.go` `TestAStaffRefundFailsClosed`

#### Scenario: Audit timeout is bounded and refuses the refund
- **WHEN** `audit` does not answer within the SDK audit write bound of 2 s during a staff refund
- **THEN** the call returns `Unavailable` within 3 s and no refund is decided
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_audit_test.go` `TestASlowAuditRefusesTheRefund`

### Requirement: A repeated staff refund is decided once

The refund SHALL remain idempotent by `refund_id` and capped by what is left of the order on the staff path, including after a failure that follows a successful audit write.

#### Scenario: Retry after audit success and refund failure refunds once
- **WHEN** a staff refund of 200000 with refund id "R-1" gets a successful audit write and then a failing transaction (`Internal`), and the same request is sent again with the database healthy
- **THEN** the first call returns `Internal`, the second success, the order has one undo `rpc:R-1`, and the audit trail holds 2 `order.goodwill_refund` events with `refund_id`="R-1" for the order
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_audit_test.go` `TestARetryAfterAFailureRefundsOnce`

#### Scenario: Replay of an applied refund id does not move money again
- **WHEN** a member with `payment.refund` sends the same refund twice after the first succeeded
- **THEN** both calls return the same undo, and the order has one undo for the id and one `UndoDecided`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_audit_test.go` `TestAReplayOfAStaffRefundRefundsOnce`

#### Scenario: Refund above the remainder is refused on the admin path
- **WHEN** a member with `payment.refund` refunds 300001 of the goods of an order with 300000 left
- **THEN** the call returns `FailedPrecondition` with reason `REFUND_ABOVE_REST`, and nothing more of the order is undone
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_audit_test.go` `TestAStaffRefundAboveTheRestIsRefused`

### Requirement: A refund by the seller needs no audit

A refund by the order's seller (no `payment.refund`) SHALL make no audit call and SHALL NOT depend on `audit`. A caller who is neither the seller nor a holder of `payment.refund` SHALL be denied with `PermissionDenied` and no event.

#### Scenario: Seller refund writes no audit event
- **WHEN** the order's seller gives back 200000 of a shipped order, once with `audit` up and once with it down
- **THEN** both calls return success, and zero audit events exist for the order
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_audit_test.go` `TestASellerRefundNeedsNoAudit`

#### Scenario: Non-seller non-admin is denied without an event
- **WHEN** the buyer, and a user who is not the order's seller and holds no `payment.refund`, call it
- **THEN** each call returns `PermissionDenied`, nothing is undone and no audit event is written
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_test.go` `TestNobodyElseGivesMoneyBack`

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

### Requirement: A goodwill refund names why it is paid

`CreateGoodwillRefund` SHALL take a `GoodwillReason` other than UNSPECIFIED, keep it with the undo and answer it to staff; the note is optional, required for OTHER, and at most 500 characters.

#### Scenario: A goodwill refund without a reason
- **WHEN** staff refund without a reason, or with OTHER and no note
- **THEN** the call is refused and nothing is refunded
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_reason_test.go` `TestAGoodwillRefundNeedsAReason`

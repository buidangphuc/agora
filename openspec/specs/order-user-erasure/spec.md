# order-user-erasure Specification

## Purpose
Removes the contact data of an erased user from `order`.

## Requirements

### Requirement: order erases a user's contact data on UserErased

On `identity.events/UserErased` `order` SHALL, in one transaction and keyed only by the event's `user_id`,
replace `recipient_name`, `phone`, `street`, `ward_name` and `province_name` of `shipping_address` with empty values and remove its
`ward_code` and `province_code` on every order whose `buyer_id` is the user, empty `reason` on every return whose `buyer_id` is the
user, empty `cash_close_note` and `note` on every undo of an order whose buyer or seller is the user, and the note of every hold that staff closed on such an order, delete the user's cart items, delete the flags raised on the user as a seller (`seller-cod-flags`), and delete the user's stored enforcement
status. It SHALL mark every order of the user as one with an erased buyer or an erased seller, so that no event asks for a notice in that name (`undo-stages`). It SHALL keep order and return ids, buyer and seller ids, items, amounts,
statuses and sagas. It SHALL consume with its own consumer group and DLQ `identity.events.order.dlq`,
SHALL be idempotent by user id. Of the other event types on the topic it SHALL handle
only `UserStatusChanged` (`order-lifecycle-guards`) and SHALL ignore the rest.

#### Scenario: ORD-1 Buyer contact data is masked and accounting data is kept
- **GIVEN** buyer U has 3 orders with recipient "Nguyễn Văn A", phone "0901234567" and a street address, one return with reason "Hàng bị vỡ", and 2 cart items
- **WHEN** a `UserErased` event for U is consumed
- **THEN** all 3 orders have an empty recipient name, phone, street, ward name and province name and no unit code, are answered with `buyer_erased`, the return reason is empty, U has 0 cart items, and order ids, `buyer_id`, `seller_id`, `total_amount` and items are byte-identical to before, and the 3 orders are marked with an erased buyer and not with an erased seller
- **VERIFIED BY**: `contexts/ordering/order/internal/events/user_erased_contract_test.go` `TestTheErasureThatIdentityProducesMasksTheOrdersOfThatUser`; `contexts/ordering/order/internal/store/user_erasure_test.go` `TestEraseUser`

#### Scenario: ORD-2 Another user's data is untouched
- **GIVEN** users U and W each have orders, returns and cart items
- **WHEN** a `UserErased` event for U is consumed
- **THEN** W's orders, returns and cart items are unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/store/user_erasure_test.go` `TestEraseUser`

#### Scenario: ORD-3 A redelivered event changes nothing
- **GIVEN** a `UserErased` event for U was consumed
- **WHEN** the same event, and then a second event with a new event id for U, are consumed
- **THEN** both complete without error, no row differs from after the first handling, and the DLQ stays empty
- **VERIFIED BY**: `contexts/ordering/order/internal/events/user_erasure_test.go` `TestErasureConsumerRedeliveryChangesNothing`

#### Scenario: ORD-4 A user with no data is a no-op
- **WHEN** a `UserErased` event for a user with no orders, returns or cart items is consumed
- **THEN** the handler completes OK and no row in any table changes
- **VERIFIED BY**: contexts/ordering/order/internal/store TestEraseUser

#### Scenario: ORD-5 A seller's orders keep the buyers' addresses
- **GIVEN** U is a seller (roles include seller) of an order placed by buyer B
- **WHEN** a `UserErased` event for U is consumed
- **THEN** B's recipient name, phone and address on that order are unchanged and the order still names U's id as `seller_id`
- **VERIFIED BY**: contexts/ordering/order/internal/store TestEraseUser

#### Scenario: ORD-6 A malformed event is parked, not applied
- **WHEN** a `UserErased` event with an empty `user_id`, or an envelope that does not decode, is consumed
- **THEN** no row changes and the record is written to `identity.events.order.dlq`
- **VERIFIED BY**: `contexts/ordering/order/internal/events/user_erasure_test.go` `TestErasureLoopParksMalformedRecordsAndAppliesNothing`

#### Scenario: ORD-7 A store error is retried and leaves no partial erasure
- **GIVEN** the order database fails after the cart delete but before the commit
- **WHEN** a `UserErased` event for U is consumed
- **THEN** the transaction rolls back (orders still unmasked), the record is retried, and after the database recovers all of U's data is masked and the DLQ is empty
- **VERIFIED BY**: contexts/ordering/order/internal/store TestEraseUserRollsBack

#### Scenario: ORD-8 Other identity events are ignored
- **WHEN** a `UserRegistered` or `SessionRevoked` event for U is consumed
- **THEN** no order, return or cart row changes
- **VERIFIED BY**: contexts/ordering/order/internal/events TestErasureConsumerIgnoresOtherEvents

#### Scenario: ORD-9 The masked order stays readable by its parties
- **GIVEN** U's data was erased and a seller S owns one of U's orders
- **WHEN** S reads that order through `GetOrder`
- **THEN** the order returns with recipient name empty, its original total and items, and the call succeeds
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/user_obligations_test.go` `TestGetOrderAfterBuyerErasure`; `contexts/ordering/order/internal/store/user_erasure_test.go` `TestEraseUser`

#### Scenario: Seller ban: Erasing a user removes the stored ban
- **WHEN** a `UserErased` event arrives for a user whose ban is stored
- **THEN** no enforcement row of that user is left, and the rows of other users are unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/events/user_erasure_test.go` `TestErasureRemovesTheStoredBan`, `contexts/ordering/order/internal/store/seller_enforcement_test.go` `TestEraseUserDeletesTheStoredBan`

#### Scenario: COD claims: Erasing a seller removes the flags
- **WHEN** a `UserErased` event arrives for a seller with an open and a resolved flag
- **THEN** no flag of that seller is left and the flags of other sellers are unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_flags_test.go` `TestErasingASellerRemovesTheFlags`

#### Scenario: Cash refund: The note of a closed cash is masked
- **WHEN** staff closed the cash of a return with a note, and the buyer or the seller of that return is erased
- **THEN** the note reads empty, the amounts and states of the undo are unchanged, and the note of an order without that user is not touched
- **VERIFIED BY**: `contexts/ordering/order/internal/store/user_erasure_test.go` `TestEraseUserMasksTheNoteOfAClosedCash`

#### Scenario: Goodwill: The note of a goodwill refund is masked
- **WHEN** an order has a goodwill refund with a note, and its buyer or its seller is erased
- **THEN** the note reads empty, the amounts of the undo are unchanged, and the note of an order without that user is not touched
- **VERIFIED BY**: `contexts/ordering/order/internal/store/user_erasure_test.go` `TestEraseUserMasksTheNoteOfAGoodwillRefund`

#### Scenario: Dispute hold: The note of a closed hold is masked

- **WHEN** staff closed a hold with a note, and the buyer or the seller of the order is erased
- **THEN** the note reads empty, the times and the reason of the hold are unchanged, and the note of an order without that user is not touched
- **VERIFIED BY**: `contexts/ordering/order/internal/store/user_erasure_test.go` `TestEraseUserMasksTheNoteOfAClosedHold`

### Requirement: Rows erased before hold empty values too

The migration of this change SHALL give an order that was erased before, known by its flag or by the former mask, empty address fields and `buyer_erased`, and SHALL empty the former mask in reasons and notes.

#### Scenario: An order erased before the change
- **WHEN** the migration runs over orders, returns, undos and holds that hold the former mask
- **THEN** they hold empty values, the order is marked erased, and only a close by staff has the reason OTHER
- **VERIFIED BY**: `contexts/ordering/order/internal/store/codes_migration_test.go` `TestOlderRowsAreCleanedForCodesAndReasons`

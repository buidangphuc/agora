## ADDED Requirements

### Requirement: An error of promotion names no user

The error of a failed look-up of a seller's subscription or of a voucher by its code SHALL NOT hold the seller id or the code, because the error text is logged and an erasure does not reach the log.

#### Scenario: PRO-24 A failed look-up names no user and no voucher code
- **WHEN** the look-up of a subscription by seller id or of a voucher by code fails because the request was cancelled
- **THEN** the error text contains neither the seller id nor the code
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/error_text_test.go` `TestAFailedLookUpNamesNoUserAndNoVoucherCode`

## MODIFIED Requirements

### Requirement: promotion releases a user's vouchers and state on UserErased

On `identity.events/UserErased` `promotion` SHALL, in one transaction and keyed only by the event's `user_id`,
deactivate every voucher whose `owner_user_id` or `seller_id` is the user (setting `active` false and `deactivated_at`), cancel
every flash sale of the user that has not ended (setting `cancelled_at`) and delete the user's `new_user_voucher_state` row. It SHALL keep voucher reservations and redemptions with buyer id and
discount amount, and the vouchers and flash sales of other users. It SHALL consume with its own consumer group, SHALL write
malformed records to `identity.events.promotion.dlq`, SHALL be idempotent by user id, and SHALL ignore every other
event type.

#### Scenario: PRO-1 Owned vouchers are deactivated and state is deleted
- **GIVEN** user U owns 1 new-user voucher (kind 2, active), has a `new_user_voucher_state` row, and 2 committed reservations of 20000 and 30000
- **WHEN** a `UserErased` event for U is consumed
- **THEN** the voucher has `active` false and a `deactivated_at`, U's state row is gone, and the 2 reservations keep their buyer id, `status` and `discount_amount`
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/user_erased_contract_test.go` `TestTheErasureThatIdentityProducesEndsTheWelcomeVoucher`; `contexts/growth/promotion/internal/store/erasure_test.go` `TestEraseUser`

#### Scenario: PRO-2 Other users' vouchers and state are untouched
- **GIVEN** user W owns an active voucher and has a state row, and W's shop has a voucher
- **WHEN** a `UserErased` event for U is consumed
- **THEN** W's voucher, state row and shop voucher are unchanged
- **VERIFIED BY**: contexts/growth/promotion/internal/store TestEraseUser

#### Scenario: PRO-3 A redelivered event changes nothing
- **GIVEN** a `UserErased` event for U was consumed
- **WHEN** the same event, and then a second event with a new event id for U, are consumed
- **THEN** both complete without error, `deactivated_at` keeps its first value, and the DLQ stays empty
- **VERIFIED BY**: contexts/growth/promotion/internal/store TestEraseUserIdempotent

#### Scenario: PRO-4 A user with no promotion data is a no-op
- **WHEN** a `UserErased` event for a user who owns no voucher and has no state row is consumed
- **THEN** the handler completes OK and no row changes
- **VERIFIED BY**: contexts/growth/promotion/internal/store TestEraseUser

#### Scenario: PRO-5 A malformed event is parked, not applied
- **WHEN** a `UserErased` event with an empty `user_id`, or an envelope that does not decode, is consumed
- **THEN** no row changes and the record is written to `identity.events.promotion.dlq`
- **VERIFIED BY**: contexts/growth/promotion/internal/consumer TestErasureConsumerParksMalformed

#### Scenario: PRO-6 A store error is retried and leaves no partial erasure
- **GIVEN** the promotion database fails after the voucher update but before the commit
- **WHEN** a `UserErased` event for U is consumed
- **THEN** the transaction rolls back (voucher still active, state row still present), the record is retried, and after recovery both are applied and the DLQ is empty
- **VERIFIED BY**: contexts/growth/promotion/internal/store TestEraseUserRollsBack

#### Scenario: PRO-7 The existing identity consumer is not disturbed
- **WHEN** a `UserRegistered` event is consumed after the erasure consumer was added
- **THEN** the new-user voucher flow behaves as before (state row written) and the erasure consumer ignores that event
- **VERIFIED BY**: contexts/growth/promotion/internal/consumer TestIdentityConsumerUnchangedByErasure

#### Scenario: PRO-8 A deactivated voucher cannot be redeemed
- **GIVEN** U's owned voucher was deactivated by erasure
- **WHEN** any caller reserves that voucher code at checkout
- **THEN** the reservation is refused as an inactive voucher and no quota is consumed
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_inactive_test.go` `TestValidateAndReserve_V1b_inactiveCreatesNoHold`; `contexts/growth/promotion/internal/consumer/user_erased_contract_test.go` `TestTheErasureThatIdentityProducesEndsTheWelcomeVoucher`

#### Scenario: PRO-9 A voucher owner cannot trigger erasure through the API
- **WHEN** a signed-in USER principal calls any `VoucherService` RPC naming another user's id, or a `UserErased` envelope is produced to another topic
- **THEN** the voucher API denies the call with `PERMISSION_DENIED` where it is routed, nothing is erased, and only records read from `identity.events` ever drive erasure
- **VERIFIED BY**: contexts/growth/promotion/internal/consumer TestErasureOnlyFromIdentityEvents

#### Scenario: PRO-25 The shop vouchers and flash sales of an erased seller end
- **GIVEN** seller U has a shop voucher that buyer B saved, a running, a planned, an ended and a cancelled flash sale, and seller W has a saved shop voucher and a running flash sale
- **WHEN** the `UserErased` of U is applied twice
- **THEN** the voucher of U is not active and B no longer sees it, the running and the planned flash sale of U are cancelled at the time of the first erasure, and all other rows are unchanged
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/erasure_shop_test.go` `TestEraseUserEndsTheShopVouchersAndFlashSales`

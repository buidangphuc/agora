# promotion-user-erasure Specification

## Purpose
Releases the vouchers of an erased user and removes their state from `promotion`.

## Requirements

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

### Requirement: promotion remembers erased users and skips their late events

The erasure SHALL store the lowercase hex HMAC-SHA256 of the user id in `promotion_erased_users`, in the erasure transaction and without expiry, and SHALL NOT store or log the raw id for it. The key SHALL come from `ERASURE_TOMBSTONE_SECRET`, which SHALL NOT be empty and SHALL be required when `ENV` is staging or prod. A `UserRegistered`, `ReferralAttributed` or `ReferralRejected` whose user is remembered SHALL store nothing and issue no voucher, SHALL be logged without the user and SHALL count as handled. The look-up and the writes of an event SHALL run in one transaction under a lock per user that excludes the erasure of the same user. An erasure that overlaps a verdict sweep SHALL leave no usable voucher.

#### Scenario: PRO-10 Late events of an erased user create nothing
- **WHEN** a `UserRegistered` or a referral verdict of a user arrives after the `UserErased` of that user, and a `UserRegistered` of another user follows
- **THEN** the erased user has no usable voucher and no state row, also after the verdict timeout, no event is dead-lettered, and the other user gets the voucher
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/late_events_pg_test.go` `TestLateEventsOfAnErasedUserCreateNothing`, `contexts/growth/promotion/internal/app/late_events_test.go` `TestAppSkipsTheLateRegistrationOfAnErasedUserAndGoesOn`

#### Scenario: PRO-11 An event and the erasure of the same user overlap
- **WHEN** a `UserRegistered` or a verdict is handled while the erasure of that user is not committed, or the erasure starts while the event is not committed
- **THEN** the later one waits for the earlier one, and in the end the user has no usable voucher and no state row
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/late_events_pg_test.go` `TestALateEventDuringTheErasureCreatesNothing`, `contexts/growth/promotion/internal/consumer/late_events_pg_test.go` `TestAnErasureDuringAnEventRemovesWhatTheEventStored`

#### Scenario: PRO-12 An erasure during the verdict sweep leaves no usable voucher
- **WHEN** the verdict sweep has issued a voucher that is not committed and the erasure of that user starts
- **THEN** the voucher is inactive and the state row is gone after both, and the other users of the sweep keep their vouchers
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/late_events_pg_test.go` `TestAnErasureDuringTheVerdictSweepLeavesNoUsableVoucher`

#### Scenario: PRO-13 An erased user is remembered by a keyed hash only
- **WHEN** a user is erased three times and the bookkeeping purge runs 20 years later
- **THEN** `promotion_erased_users` holds one unchanged row with the HMAC of the id and no raw id
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/late_events_pg_test.go` `TestAnErasedUserIsRememberedByKeyedHashWithoutExpiry`

#### Scenario: PRO-14 A failed erasure remembers nobody
- **WHEN** the erasure transaction fails after the user was remembered
- **THEN** `promotion_erased_users` has no row for the user and the event is retried
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/late_events_pg_test.go` `TestAFailedErasureRemembersNobody`

#### Scenario: PRO-15 A skipped event is logged without the user
- **WHEN** a late event of an erased user is skipped
- **THEN** the log names the event type and contains neither the user id nor its hash
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/late_events_pg_test.go` `TestASkippedEventIsLoggedWithoutTheUser`

#### Scenario: PRO-16 The key of the hash is required
- **WHEN** `promotion` starts with an empty `ERASURE_TOMBSTONE_SECRET`, or without it and `ENV` staging or prod
- **THEN** loading the settings fails and names the variable
- **VERIFIED BY**: `contexts/growth/promotion/internal/config/erasure_secret_test.go` `TestEmptyTombstoneSecretIsRefused`, `contexts/growth/promotion/internal/config/erasure_secret_test.go` `TestStrictEnvRequiresTombstoneSecret`

### Requirement: promotion stores nothing for an erased caller

`CreateVoucher`, `ValidateAndReserve` (for its buyer), `CreateCampaign`, `Subscribe` and `CreateAdCampaign` SHALL look the user whose id they would store up under the lock per user that the erasure takes, in the transaction of the write, and SHALL store nothing when the user is remembered as erased. The caller SHALL get `NOT_FOUND` with the message `user not found`, as from `identity`. The renewal sweep SHALL pass over a seller who was erased meanwhile without an error and without a charge.

#### Scenario: PRO-17 A call with the token of an erased user is not found
- **WHEN** an erased user, whose access token is still valid, creates a shop voucher, a flash sale or an ad campaign or subscribes to a plan, or `order` reserves a voucher for that user
- **THEN** each call returns `NOT_FOUND` with `user not found` and no row holds the user id
- **VERIFIED BY**: `contexts/growth/promotion/internal/app/erased_calls_test.go` `TestCallsWithTheTokenOfAnErasedUserAreNotFoundAndStoreNothing`

#### Scenario: PRO-18 A call and the erasure of its user overlap
- **WHEN** one of these calls runs while the erasure of its user is not committed
- **THEN** the call waits, is refused as erased and stores nothing, and the same call of another user succeeds
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/erased_calls_pg_test.go` `TestACallDuringTheErasureOfItsUserStoresNothing`, `contexts/growth/promotion/internal/store/erased_calls_pg_test.go` `TestTheCallsWorkForAUserWhoIsNotErased`

#### Scenario: PRO-19 The renewal sweep passes over an erased seller
- **WHEN** a seller is erased after the renewal sweep selected the subscription
- **THEN** the sweep reports no error for that seller
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/renewal_erased_test.go` `TestTheRenewalSweepGoesOnWhenASellerWasErasedMeanwhile`

### Requirement: The erasure deletes the xu account

On `UserErased` `promotion` SHALL delete the xu account, lots and entries of the user in the erasure transaction. A check-in with a token that is still valid SHALL get `NOT_FOUND` with `user not found`, and a released reward that arrives later SHALL count as handled; neither SHALL create an account.

#### Scenario: PRO-20 Nothing brings an erased xu account back
- **WHEN** a user with a check-in and a reward is erased, and then a new reward event and a check-in of that user arrive
- **THEN** no account, lot or entry of the user exists, the event is not dead-lettered and the check-in answers `NOT_FOUND`
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/xu_reward_test.go` `TestNothingBringsAnErasedXuAccountBack`

#### Scenario: PRO-21 The accounts of other users stay
- **WHEN** a user is erased while another user has xu
- **THEN** the balance and the entries of the other user are unchanged
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/xu_reward_test.go` `TestNothingBringsAnErasedXuAccountBack`

### Requirement: The holds of an erased user lose the user

On `UserErased` `promotion` SHALL empty `user_id` in the xu holds of the user and delete their lots in the erasure transaction. A later release of such a hold SHALL be answered as done, return 0 xu and create no account.

#### Scenario: PRO-22 A late release after the erasure books nothing
- **WHEN** a user with a bound hold is erased and the hold is released afterwards
- **THEN** the release answers success with 0 xu, the hold is closed without a user id, and no account, lot or entry exists
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_hold_pg_test.go` `TestAReleaseAfterTheErasureBooksNothing`

### Requirement: The flash holds of an erased user lose the buyer

On `UserErased` `promotion` SHALL empty `buyer_id` in the flash holds of the user in the erasure transaction and keep the holds, because they carry the sold stock. A later reserve for that user SHALL be refused and store nothing.

#### Scenario: PRO-24 Flash holds lose the erased buyer
- **WHEN** a user with a committed and a live flash hold is erased
- **THEN** both holds have an empty `buyer_id` and the same units and status, and the holds of another user are unchanged
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/flash_buyer_limit_test.go` `TestErasureEmptiesTheBuyerOfFlashHolds`

#### Scenario: PRO-25 A late reserve for an erased user stores nothing
- **WHEN** a reserve for an erased user arrives after the erasure
- **THEN** it is refused as an erased user and no hold exists
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/flash_buyer_limit_test.go` `TestALateReserveForAnErasedUserStoresNothing`

### Requirement: An error of promotion names no user

The error of a failed look-up of a seller's subscription or of a voucher by its code SHALL NOT hold the seller id or the code, because the error text is logged and an erasure does not reach the log.

#### Scenario: PRO-24 A failed look-up names no user and no voucher code
- **WHEN** the look-up of a subscription by seller id or of a voucher by code fails because the request was cancelled
- **THEN** the error text contains neither the seller id nor the code
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/error_text_test.go` `TestAFailedLookUpNamesNoUserAndNoVoucherCode`

### Requirement: The erasure deletes the saved vouchers

On `UserErased` `promotion` SHALL delete the voucher saves of the user in the erasure transaction. A save with a token that is still valid SHALL get `NOT_FOUND` with `user not found` and store nothing. The saved vouchers themselves and the saves of other users SHALL stay.

#### Scenario: PRO-23 The saves of an erased user are gone
- **WHEN** two users save the same voucher, one of them is erased, and that user saves the voucher again
- **THEN** the late save is refused, only the save of the other user exists, and the voucher is unchanged
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/voucher_save_pg_test.go` `TestTheErasureDeletesTheSaves`

### Requirement: The account status of an erased user is deleted

On `UserErased` `promotion` SHALL delete the row of the user in `promotion_account_status` in the erasure transaction. WHEN a `UserStatusChanged` of an erased user is consumed later, THE SYSTEM SHALL store nothing.

#### Scenario: Account status: Nothing is left after the erasure
- **WHEN** a banned user is erased and another status event of the user arrives afterwards
- **THEN** `promotion_account_status` has no row of the user and the row of another user is unchanged
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/account_status_pg_test.go` `TestTheAccountStatusOfAnErasedUserIsGone`

#### Scenario: Account status: A failed erasure keeps the row
- **WHEN** the erasure of a banned user fails after the row was deleted
- **THEN** the row is still there and the ads of the user are still not served
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/account_status_pg_test.go` `TestAFailedErasureKeepsTheAccountStatus`

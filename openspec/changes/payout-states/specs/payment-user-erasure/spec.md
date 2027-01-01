## RENAMED Requirements

- FROM: `### Requirement: payment masks a user's payout bank details on UserErased`
- TO: `### Requirement: payment empties the bank details of an erased user`

## MODIFIED Requirements

### Requirement: payment empties the bank details of an erased user

On `identity.events/UserErased` `payment` SHALL, in one transaction under the seller lock of the user and keyed only by the event's `user_id`,
store the user in `erased_accounts`, empty `account_number` and `account_name` on every payout request whose `seller_id` is the user,
whatever its status, and empty the note of every correction of the user's wallet. Whether an account is erased SHALL be read from
`erased_accounts` and never from a text in another column, and the service SHALL answer it as `account_erased` and write no text in place
of the details. After the erasure `RequestPayout` of that user SHALL be refused with
`PERMISSION_DENIED` and store nothing, except for a repeated idempotency key, which returns the first payout. This SHALL be decided
under the same lock. It SHALL keep payout ids, `bank_code`, amounts, statuses, bank references, the wallet ledger and payment
transactions. It SHALL consume with its own consumer group and DLQ `identity.events.payment.dlq`, SHALL be
idempotent by user id, and SHALL ignore every other event type on the topic.

#### Scenario: PER-1 Bank details are masked and money records are kept
- **GIVEN** seller S has 3 payout requests (PENDING, COMPLETED, REJECTED) with account number "0123456789" and account name "NGUYEN VAN A", a correction with a note, and ledger entries summing to 400000
- **WHEN** a `UserErased` event for S is consumed
- **THEN** S stands in `erased_accounts`, `account_number` and `account_name` of the 3 payout requests and the note are empty, and their ids, `bank_code`, `amount`, `status`, `bank_reference` and S's ledger sum of 400000 are unchanged
- **VERIFIED BY**: `contexts/payment/payment/internal/events/user_erased_contract_test.go` `TestTheErasureThatIdentityProducesErasesThePayoutsOfThatUser`; `contexts/payment/payment/internal/store/payout_erasure_test.go` `TestEraseSellerPayouts`

#### Scenario: PER-2 Another seller's payouts are untouched
- **GIVEN** sellers S and T each have payout requests and a correction with a note
- **WHEN** a `UserErased` event for S is consumed
- **THEN** T's `account_number`, `account_name` and note are unchanged
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_erasure_test.go` `TestEraseSellerPayouts`

#### Scenario: PER-3 A redelivered event changes nothing
- **GIVEN** a `UserErased` event for S was consumed
- **WHEN** the same event, and then a second event with a new event id for S, are consumed
- **THEN** both complete without error, no row differs from after the first handling, and the DLQ stays empty
- **VERIFIED BY**: `contexts/payment/payment/internal/events/user_erasure_test.go` `TestErasureConsumerRedeliveryChangesNothing`, `contexts/payment/payment/internal/store/payout_erasure_test.go` `TestEraseSellerPayouts`

#### Scenario: PER-4 A user without payouts is a no-op
- **WHEN** a `UserErased` event for a buyer with payment transactions but no payout requests is consumed
- **THEN** the handler completes OK, the buyer stands in `erased_accounts` and no payment transaction or ledger row changes
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_erasure_test.go` `TestEraseSellerPayouts`, `contexts/payment/payment/internal/events/user_erasure_test.go` `TestErasureConsumerUserWithoutPayoutsIsNoop`

#### Scenario: PER-5 A malformed event is parked, not applied
- **WHEN** a `UserErased` event with an empty `user_id`, or an envelope that does not decode, is consumed
- **THEN** no row changes and the record is written to `identity.events.payment.dlq`
- **VERIFIED BY**: `contexts/payment/payment/internal/app/erasure_test.go` `TestErasureConsumerParksMalformed`

#### Scenario: PER-6 A store error is retried and leaves no partial erasure
- **GIVEN** the payment database fails during the update of the payouts
- **WHEN** a `UserErased` event for S is consumed
- **THEN** S is not marked and no payout request is emptied until the database recovers, the record is retried, and afterwards S is marked, all of S's payout requests are emptied and the DLQ is empty
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_erasure_test.go` `TestEraseSellerPayoutsRollsBack`

#### Scenario: PER-7 Other identity events are ignored
- **WHEN** a `UserRegistered` or `UserStatusChanged` event for S is consumed
- **THEN** no payout request changes and S is not marked
- **VERIFIED BY**: `contexts/payment/payment/internal/app/erasure_test.go` `TestErasureConsumerIgnoresOtherEvents`

#### Scenario: PER-8 Payout history shows the mask
- **GIVEN** S's data was erased
- **WHEN** a member with `payout.view` lists S's payout history
- **THEN** each entry has `account_erased` true and an empty `account_number` and `account_name` with its original amount and status
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_obligations_test.go` `TestListPayoutHistoryShowsMaskAfterErasure`

#### Scenario: PER-9 A typed text does not erase an account
- **WHEN** a seller who is not erased asks for a payout with the account number and the name "Đã xóa", and the payout is listed and rejected
- **THEN** the row reads `account_erased` false, and the money is back in the wallet of the seller
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_erasure_test.go` `TestATypedTextDoesNotEraseAnAccount`

#### Scenario: PER-10 An erasure and a payout that comes back do not overlap
- **WHEN** the erasure of a seller and the return of his completed payout by the bank run at the same time, 20 times
- **THEN** each time either the money is in the wallet and the payout is not unclaimed, or it is on ADJUSTMENT and the payout is unclaimed, and one way back exists
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_erasure_test.go` `TestAnErasureAndAPayoutThatComesBackDoNotOverlap`

#### Scenario: PER-11 A request and an erasure leave no bank details
- **WHEN** a seller with withdrawable money asks for a payout and his account is erased at the same time, 20 times
- **THEN** each time either the payout is stored and its account number and name are empty, or the request is refused and no payout is stored
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_erasure_test.go` `TestARequestAndAnErasureLeaveNoBankDetails`

#### Scenario: PER-12 An erased seller cannot ask for a payout
- **WHEN** an erased seller with a positive balance asks for a payout with a new key, and repeats a key from before the erasure
- **THEN** the first fails with `PERMISSION_DENIED` without a reason and stores nothing, and the second returns the first payout with empty bank details
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_resolve_test.go` `TestAnErasedSellerCannotAskForAPayout`

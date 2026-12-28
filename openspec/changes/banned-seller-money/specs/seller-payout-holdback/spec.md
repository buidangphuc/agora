## ADDED Requirements

### Requirement: Money of a banned seller stays until a person decides

`payment` SHALL store status and time of each `UserStatusChanged`, in the consumer group `payment.account-status` that starts at the beginning of `identity.events`, and an older event SHALL change nothing. The same group SHALL delete the row on `UserErased`. For a seller with status `banned`, `RequestPayout` SHALL fail with `FAILED_PRECONDITION`, reason `SELLER_BANNED`, except for a repeated idempotency key, which returns the first payout. `ResolvePayout` with COMPLETED SHALL fail the same way unless `release_banned` is set; REJECTED SHALL work as before. `release_banned` SHALL be accepted only from a principal of type user with the scope `admin` (`PERMISSION_DENIED`) and only with COMPLETED (`INVALID_ARGUMENT`), and the audit entry SHALL hold it. Status and decision SHALL take the seller lock. `ListPayouts` SHALL carry `seller_banned`; `can_complete` SHALL speak of the money only.

#### Scenario: Banned money: A request before the ban
- **WHEN** a seller asks for a payout, is banned, and an admin completes it without and then with the release
- **THEN** the first call is refused with `SELLER_BANNED`, the second pays and its audit entry holds `release_banned`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/banned_seller_test.go` `TestThePayoutOfABannedSellerNeedsARelease`

#### Scenario: Banned money: Rejecting works
- **WHEN** an admin rejects the payout of a banned seller
- **THEN** the amount is back in the balance
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/banned_seller_test.go` `TestThePayoutOfABannedSellerCanBeRejected`

#### Scenario: Banned money: A new request
- **WHEN** a banned seller asks for a payout, and repeats a key from before the ban
- **THEN** the first is refused with `SELLER_BANNED`, the second returns the first payout
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/banned_seller_test.go` `TestABannedSellerCannotAskForAPayout`

#### Scenario: Banned money: A service cannot release
- **WHEN** a service with `payment:write` completes with the release, and an admin rejects with it
- **THEN** the first gets `PERMISSION_DENIED`, the second `INVALID_ARGUMENT`, and nothing is audited
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/banned_seller_test.go` `TestOnlyAPersonReleasesMoneyOfABannedSeller`

#### Scenario: Banned money: Old and late events
- **WHEN** a ban was sent before the first start of the group, an older `active` arrives later, and then the ban is lifted
- **THEN** the seller is banned until the last event
- **VERIFIED BY**: `contexts/payment/payment/internal/events/account_status_kafka_test.go` `TestABanBeforeTheFirstStartIsApplied`; `contexts/payment/payment/internal/store/account_status_pg_test.go` `TestAnOlderStatusChangesNothing`

#### Scenario: Banned money: A ban at the moment of the decision
- **WHEN** 20 decisions and bans run at the same time
- **THEN** no payout is completed after the ban is stored
- **VERIFIED BY**: `contexts/payment/payment/internal/store/account_status_pg_test.go` `TestABanAndADecisionDoNotOverlap`

#### Scenario: Banned money: Erasure
- **WHEN** the account of a banned seller is erased
- **THEN** no status row is left
- **VERIFIED BY**: `contexts/payment/payment/internal/events/account_status_test.go` `TestTheErasureDeletesTheStatus`

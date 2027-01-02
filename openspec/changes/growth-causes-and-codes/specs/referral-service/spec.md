## MODIFIED Requirements

### Requirement: Referral codes are minted once per user and redeeming attributes the referee without crediting

`CreateReferralCode` SHALL return the caller's code, minting `REF` followed by 8 characters of a UUID when none exists, and SHALL return the same code on every later call. `GetMyReferral` SHALL return the caller's code (minted on first read), `invited_count`, `pending_xu` (sum of the caller's `PENDING` rewards), `released_xu` (sum of the caller's `RELEASED` rewards) and `rewards_total` equal to `released_xu`. `RedeemReferral` SHALL attribute the caller as referee of the code's owner exactly as the `UserRegistered` consumer does (referral row with status `ATTRIBUTED`, outbox event `ReferralAttributed` in the same transaction) and SHALL NOT append any reward or credit anything. `RedeemReferral` SHALL return `InvalidArgument` for an empty code and `NotFound` for an unknown code, and SHALL return `FailedPrecondition` with an English message and the reason `SELF_REFERRAL`, `ALREADY_REDEEMED`, `NOT_ELIGIBLE`, `ALREADY_PURCHASED`, `REGISTRATION_PENDING` or `REFERRER_CAPPED` (domain `referral`) when the code is the caller's own, when the caller already has a referral, when the code owner has reached the lifetime cap, or when the caller is not eligible: eligible means a stored registration time (from `UserRegistered`) younger than `REFERRAL_REDEEM_MAX_ACCOUNT_AGE` and no stored `OrderCompleted` for the caller. A failed redeem SHALL write no row.

#### Scenario: Creating a code twice returns the same code
- **WHEN** a user calls `CreateReferralCode` twice
- **THEN** both responses carry the same code, which matches `^REF[0-9a-f]{8}$`
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestCreateThenGetRoundtrip`

#### Scenario: Redeeming attributes the referee and credits nothing
- **WHEN** `bob`, registered 1 hour ago with no completed order, redeems the code of `alice`
- **THEN** `alice`'s `invited_count` is 1, `pending_xu` and `released_xu` are 0, her reward list is empty, the referral is `ATTRIBUTED` and one `ReferralAttributed` outbox row exists
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestRedeemAttributesWithoutCredit`

#### Scenario: An empty code is rejected
- **WHEN** a user calls `RedeemReferral` with an empty code
- **THEN** the call returns `InvalidArgument` and no row is written
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestRedeemEmptyCodeIsInvalidArgument`

#### Scenario: An unknown code is not found
- **WHEN** a user calls `RedeemReferral` with the code `NOT-A-REAL-CODE`
- **THEN** the call returns `NotFound`, and the referral page shows "Mã giới thiệu không tồn tại." in the error toast and under the field, chosen by the code and not by the message
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestHandlerScopesToPrincipal`, `apps/buyer/src/features/account/referral/actions.test.ts` `tells the buyer that an unknown code does not exist, by code and not by message`

#### Scenario: Self-referral and a second redeem are refused
- **WHEN** `alice` redeems her own code, and separately `bob` redeems `alice`'s code and then `carol`'s code
- **THEN** the own-code call and the second call of `bob` return `FailedPrecondition` with their reasons, and `alice` has no reward and one referral
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestRedeemRejectsSelfAndUnknown` and `TestRedeemRejectsSecondRedeem`

#### Scenario: The second redeem is refused by the database too
- **WHEN** two redeems for the same referee run against Postgres
- **THEN** the second returns the already-redeemed error and `referrals` holds one row for that referee
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestPostgresRedeemTwiceIsAlreadyRedeemed`

#### Scenario: An anonymous caller cannot redeem
- **WHEN** a call without a verified principal sends `RedeemReferral` with the valid code of `alice`
- **THEN** the call returns `Unauthenticated`, `alice`'s `invited_count` stays 0 and no outbox row is written
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestAnonymousRedeemWritesNothing`

#### Scenario: Users are isolated in the ledger
- **WHEN** rewards exist for `alice` and `bob` and each lists and sums its own
- **THEN** each sees only its own rows and totals
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestCrossUserIsolation`

#### Scenario: An account older than the limit cannot redeem
- **WHEN** `dave`, whose stored registration is 169 hours old with `REFERRAL_REDEEM_MAX_ACCOUNT_AGE=168h`, redeems a valid code
- **THEN** the call returns `FailedPrecondition` with the reason `NOT_ELIGIBLE` and no row is written
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestRedeemRefusesOldAccount`

#### Scenario: An account exactly at the age limit is refused and one just under is accepted
- **WHEN** two buyers registered 168h and 167h59m ago redeem a valid code with `REFERRAL_REDEEM_MAX_ACCOUNT_AGE=168h`
- **THEN** the first call returns `FailedPrecondition` and the second succeeds
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestRedeemAgeBoundary`

#### Scenario: An account with a completed order cannot redeem
- **WHEN** `erin`, registered 1 hour ago, has a stored `OrderCompleted` and redeems a valid code
- **THEN** the call returns `FailedPrecondition` with the reason `ALREADY_PURCHASED` and no referral row is written
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestRedeemRefusesAfterCompletedOrder`

#### Scenario: An account with no stored registration cannot redeem
- **WHEN** a buyer for whom no `UserRegistered` was ever consumed redeems a valid code
- **THEN** the call returns `FailedPrecondition` with the reason `REGISTRATION_PENDING` and no row is written
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestRedeemRefusesUnknownRegistration`

#### Scenario: A code owner at the lifetime cap refuses a manual redeem
- **WHEN** `alice` has 50 non-void rewards and an eligible `bob` redeems her code with `REFERRAL_LIFETIME_CAP=50`
- **THEN** the call returns `FailedPrecondition` and no referral row is written
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestRedeemRefusesCappedReferrer`

## ADDED Requirements

### Requirement: Referral refusals name their cause and the age limit is sent

`RedeemReferral` SHALL answer `NOT_ELIGIBLE` with `max_account_age_seconds` for an account that is too old, `ALREADY_PURCHASED` for one with a completed order and `REGISTRATION_PENDING` for one whose registration has not arrived. `GetMyReferral` SHALL send the age limit.

#### Scenario: Refusal causes: Each redeem refusal names its cause
- **WHEN** an old account, a buyer with an order and an unknown account redeem a code
- **THEN** each redeem is refused with a reason of its own, not a shared one, the old one with the age limit
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/refusal_causes_test.go` `TestEachRedeemRefusalNamesItsCause`

#### Scenario: Refusal causes: The summary sends the age limit
- **WHEN** a user reads the referral summary
- **THEN** it holds `redeem_max_account_age_seconds`
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/refusal_causes_test.go` `TestMyReferralSendsTheAgeLimit`

## MODIFIED Requirements

### Requirement: Signup attributes a referral from identity.events asynchronously

`referral` SHALL consume `identity.events` (envelope type `platform.identity.v1.UserRegistered`) with a durable consumer group and ignore every other envelope type. For each event it SHALL, in one transaction, record the processed event id, upsert the user's registration time (`registered_at`, the earliest one seen) and, when `referral_code` is non-empty, resolve the code. A code owned by another user whose owner is under the lifetime cap SHALL create one `referrals` row with status `ATTRIBUTED` and one outbox row `ReferralAttributed{referee_id, referrer_id, attributed_at}`. Otherwise it SHALL write one outbox row `ReferralRejected{referee_id, reason}` with `UNKNOWN_CODE`, `SELF_REFERRAL` or `REFERRER_CAPPED`. An event with an empty `referral_code` SHALL emit nothing. When the referee already has a referral row, the event SHALL change nothing except the processed event id and registration time, and SHALL emit no event. The consumers expose no RPC and the only identity they use is the event's `user_id`; no caller-supplied identity is trusted. Outbox rows SHALL be published to `referral.events` keyed by referee id with envelope type `platform.referral.v1.<Message>` and a stable event id derived from the message name and the referee id. A malformed event SHALL go to the dead-letter topic and SHALL NOT block later events.

#### Scenario: A valid code creates an attributed referral
- **WHEN** `UserRegistered{user_id: bob, referral_code: <alice's code>}` is consumed
- **THEN** `referrals` holds one row for `bob` with referrer `alice` and status `ATTRIBUTED`, and `referral.events` carries one `ReferralAttributed` keyed by `bob` within 10 seconds
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestUserRegisteredAttributes`

#### Scenario: An unknown code is rejected with a verdict event
- **WHEN** `UserRegistered` carries the code `NOT-A-REAL-CODE`
- **THEN** no referral row is created and one `ReferralRejected` with reason `UNKNOWN_CODE` is emitted
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestUserRegisteredUnknownCode`

#### Scenario: A self-referral is rejected with a verdict event
- **WHEN** `UserRegistered` carries the code owned by the registering user
- **THEN** no referral row is created and one `ReferralRejected` with reason `SELF_REFERRAL` is emitted
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestUserRegisteredSelfReferral`

#### Scenario: A capped inviter is rejected with a verdict event
- **WHEN** `UserRegistered` carries the code of an inviter who has 50 non-void rewards with `REFERRAL_LIFETIME_CAP=50`
- **THEN** no referral row is created and one `ReferralRejected` with reason `REFERRER_CAPPED` is emitted
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestUserRegisteredCappedReferrer`

#### Scenario: A signup without a code stores the registration and emits nothing
- **WHEN** `UserRegistered` with an empty `referral_code` is consumed
- **THEN** the user's `registered_at` is stored, no referral row exists and no outbox row is written
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestUserRegisteredWithoutCode`

#### Scenario: A redelivered signup creates nothing twice
- **WHEN** the same `UserRegistered` event id is delivered twice
- **THEN** `referrals` holds one row for the referee, the outbox holds one row, and `referral.events` carries one message with that stable event id
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestUserRegisteredRedelivery`

#### Scenario: A signup for a referee who already has a referral changes nothing
- **WHEN** `bob` already has a referral row and a `UserRegistered` with a new event id for `bob` carries another user's code
- **THEN** the referral row keeps its referrer and status, and no outbox row is written
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestUserRegisteredForAlreadyReferredUser`

#### Scenario: A malformed event is dead-lettered
- **WHEN** a record on `identity.events` has an envelope type `platform.identity.v1.UserRegistered` and an undecodable payload
- **THEN** the record is published to `REFERRAL_IDENTITY_DLQ_TOPIC`, no row is written and the next valid event is processed
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestMalformedUserRegisteredIsDeadLettered`

#### Scenario: Referral rows are committed atomically with the event
- **WHEN** the outbox insert fails while a valid `UserRegistered` is handled
- **THEN** the transaction rolls back, no referral row exists, and the event is retried
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestAttributionRollsBackWithOutbox`

#### Scenario: A later signup event does not make the account younger
- **WHEN** `UserRegistered` of `bob` is consumed, and then another event id of `bob` with a time two days later
- **THEN** `registered_at` stays the first time; an event with an earlier time moves it back
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestALaterSignupEventDoesNotMakeTheAccountYounger`

## ADDED Requirements

### Requirement: Dead-letter topics of referral are named after the topic they serve

The dead-letter topic of `order.events` SHALL be `order.events.referral.dlq` and the one of sign-ups on `identity.events` SHALL be
`identity.events.referral-signup.dlq`, because `identity.events.referral.dlq` holds the erasure events.

#### Scenario: Default names of the dead-letter topics
- **WHEN** `referral` loads its settings without the keys of the dead-letter topics
- **THEN** the names are `order.events.referral.dlq` and `identity.events.referral-signup.dlq`
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestReferralSettingsDefaults`

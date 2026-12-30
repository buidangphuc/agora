## MODIFIED Requirements

### Requirement: Register announces the new user atomically

The system SHALL write one `UserRegistered{user_id, referral_code, registered_at}` row to `identity_outbox_events` in the
same database transaction as the user insert, keyed by the new user id, with envelope type
`platform.identity.v1.UserRegistered` and event id equal to the outbox row id. The relay SHALL publish it to
`identity.events` at least once with a stable event id.

#### Scenario: One event per successful registration

- **WHEN** a visitor registers successfully
- **THEN** exactly one `identity_outbox_events` row with type `platform.identity.v1.UserRegistered` exists for the new user id, and its `registered_at` is within 5 seconds of the user's `created_at`
- **VERIFIED BY**: `contexts/identity/identity/internal/store/users_registered_pg_test.go` `TestCreateRegisteredWritesUserAndEventTogether`

#### Scenario: A duplicate username writes no event

- **WHEN** a visitor registers a phone number that already exists
- **THEN** Register returns the existing conflict error and no `UserRegistered` row is added for that attempt
- **VERIFIED BY**: `contexts/identity/identity/internal/store/users_registered_pg_test.go` `TestCreateRegisteredDuplicateUsernameWritesNoEvent`

#### Scenario: The user row and the event commit together

- **WHEN** the outbox insert fails during Register (error injected at store level)
- **THEN** Register returns an internal error that is not the conflict error, and no user row is written, so no account exists without its event
- **VERIFIED BY**: `contexts/identity/identity/internal/store` `TestCreateRegisteredOutboxInsertFailureRollsBackUser`; `contexts/identity/identity/internal/store` `TestCreateRegisteredEnqueueFailureRollsBackUser`

#### Scenario: Redelivery carries a stable event id

- **WHEN** the relay publishes the same outbox row twice
- **THEN** both Kafka messages carry the same envelope `event_id`, equal to the outbox row id, and the same key (the user id)
- **VERIFIED BY**: `contexts/identity/identity/internal/events` `TestBuildUserRegisteredEnvelopeStableEventID`

#### Scenario: Register does not depend on downstream services

- **WHEN** a visitor registers while `referral`, `promotion` and Kafka are stopped
- **THEN** Register still returns success within the existing Register latency budget and the outbox row stays pending until the relay can publish
- **VERIFIED BY**: `contexts/identity/identity/internal/app/outbox_test.go` `TestKafkaOutageKeepsReadinessAndAuth`, `contexts/identity/identity/internal/app/outbox_test.go` `TestTransientPublishFailuresNeverPark`, `contexts/identity/identity/internal/app/register_outage_test.go` `TestRegisterDuringBrokerOutageDeliversReferralCodeLater`

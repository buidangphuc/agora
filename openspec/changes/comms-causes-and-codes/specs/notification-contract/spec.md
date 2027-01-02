## ADDED Requirements

### Requirement: Notification rules name their reason and stored codes are known

Switching off the notices about money SHALL be refused with `MONEY_NOTICES_MANDATORY` of the domain `notification`. The database SHALL accept only the notification types, codes and alert types of the contract.

#### Scenario: Notice refusals: Money notices name their reason

- **WHEN** a user switches off the money notices
- **THEN** the call is `INVALID_ARGUMENT` with that reason
- **VERIFIED BY**: `contexts/messaging/notification/internal/rpc/refusal_test.go` `TestSwitchingOffMoneyNamesItsReason`

#### Scenario: Notice refusals: The database holds the notice codes

- **WHEN** a type, code or alert type outside the contract is written
- **THEN** the database refuses it
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/checks_pg_test.go` `TestTheChecksOfANoticeMatchTheContract`


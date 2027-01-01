## MODIFIED Requirements

### Requirement: A notice about money cannot be switched off

Every notice of a claim, a refund, a cancel, a payout, a wallet or money that fits no order SHALL have the type MONEY, and `notification` SHALL store it whatever the preferences of the reader say. `UpdateNotificationPrefs` SHALL refuse to switch MONEY off with `INVALID_ARGUMENT` and store nothing.

#### Scenario: Money notices: A stored switch has no effect

- **WHEN** the stored preferences of a buyer have ORDER and MONEY off, and a refund and a shipped order arrive, and those of a seller are the same and a failed payout arrives
- **THEN** the notices about the refund and the payout are stored and the one about the shipping is not
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/prefs_gate_test.go` `TestAStoredSwitchDoesNotStopMoney`

#### Scenario: Money notices: Switching off is refused

- **WHEN** a user sends preferences with MONEY false and CHAT false
- **THEN** the call fails with `INVALID_ARGUMENT` and CHAT stays on
- **VERIFIED BY**: `contexts/messaging/notification/internal/rpc/rpc_test.go` `TestMoneyCannotBeSwitchedOff`

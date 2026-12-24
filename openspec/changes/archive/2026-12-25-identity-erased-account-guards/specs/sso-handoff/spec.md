## ADDED Requirements

### Requirement: A redeem holds the account until its session is stored

`RedeemHandoffCode` SHALL lock the user row before the code row and SHALL hold it until the redeem ends. A status change or password change of the account SHALL wait for the redeem and then revoke the new session. The erasure sweeper SHALL skip the account and erase it, with the new session, on a later tick.

#### Scenario: An erasure during a redeem does not block it
- **WHEN** the erasure sweeper reaches the account after the code was claimed and before the session insert
- **THEN** the sweeper skips the account, the redeem succeeds, and the next tick erases the account and leaves no session
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/redeem_lock_order_pg_test.go` `TestErasureDuringARedeemNeitherBlocksItNorLeavesItsSession_Postgres`

#### Scenario: A restriction during a redeem revokes the new session
- **WHEN** an admin sets the account to `RESTRICTED` after the code was claimed and before the session insert
- **THEN** the redeem succeeds, then the source session and the new session are revoked with one `SessionRevoked` row each
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/redeem_lock_order_pg_test.go` `TestRestrictionDuringARedeemRevokesTheNewSession_Postgres`

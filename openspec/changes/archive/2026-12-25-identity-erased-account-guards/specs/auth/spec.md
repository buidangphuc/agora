## MODIFIED Requirements

### Requirement: Password change and reset revoke sessions

`ChangePassword` SHALL, in the same transaction as the password update, lock the user row, compare the stored password hash with the one that the old password was checked against, revoke every non-revoked session of the user except the session of the calling access token (clearing both refresh hashes) and enqueue one `SessionRevoked` outbox row per revoked session (`session_id`, `user_id`, `expires_at` = now plus the access-token TTL, aggregate = the user id). When the call carries no session id every session SHALL be revoked. `ResetPassword` SHALL revoke every session the same way. Sessions that were already revoked SHALL NOT be emitted again. When the hash differs the call SHALL fail like a wrong old password. A wrong old password or a rolled-back transaction SHALL revoke nothing and enqueue nothing. A login racing the transaction SHALL either be revoked by it or be created after it with the new password.

#### Scenario: Changing the password revokes other sessions and keeps the current one
- **WHEN** a user with sessions A, B and C changes the password from session A
- **THEN** B and C are revoked, refreshing with B's refresh token fails `UNAUTHENTICATED`, A stays active, and exactly two `SessionRevoked` rows exist for B and C in the same transaction as the new hash
- **VERIFIED BY**: `identity` `internal/rpc` `TestChangePasswordRevokesOtherSessionsKeepsCaller`

#### Scenario: The forced-change flow keeps the caller's refresh token
- **WHEN** a user with `must_change_password` changes the password and refreshes with the existing refresh token of the calling session
- **THEN** the refresh succeeds and the new access token carries scope `eval.label`
- **VERIFIED BY**: `identity` `internal/rpc` `TestForcedChange_RefreshDoesNotLiftForcedChange`

#### Scenario: A reset revokes every session
- **WHEN** a user with two active sessions resets the password with a valid token
- **THEN** both sessions are revoked, both refresh tokens fail `UNAUTHENTICATED` and two `SessionRevoked` rows exist
- **VERIFIED BY**: `identity` `internal/store` `TestResetPasswordTxRevokesAllSessionsWithEvents`

#### Scenario: A wrong old password revokes nothing
- **WHEN** `ChangePassword` is called with a wrong old password
- **THEN** the call fails, no session is revoked and no `SessionRevoked` row is written
- **VERIFIED BY**: `identity` `internal/identity` `TestChangePassword_WrongOldPasswordRevokesNothing`

#### Scenario: A failing enqueue rolls the password change back
- **WHEN** enqueueing a `SessionRevoked` row fails
- **THEN** the password hash and every session are unchanged
- **VERIFIED BY**: `identity` `internal/store` `TestUpdatePasswordTxRollsBackWhenEnqueueFails`

#### Scenario: Already revoked sessions are not announced again
- **WHEN** a user has one active and one already revoked session and resets the password
- **THEN** one `SessionRevoked` row is written
- **VERIFIED BY**: `identity` `internal/store` `TestUpdatePasswordTxSkipsAlreadyRevoked`

#### Scenario: A call without a session id revokes all sessions
- **WHEN** the password is changed with no session id in the context
- **THEN** every session of the user is revoked
- **VERIFIED BY**: `identity` `internal/identity` `TestChangePassword_NoCallerSessionRevokesAll`

#### Scenario: A concurrent login never leaves an old-password session alive
- **WHEN** a login runs concurrently with a password change
- **THEN** the login's session is revoked by the change or is created after the change commits
- **VERIFIED BY**: `identity` `internal/store` `TestUpdatePasswordTxSerialisesAgainstCreateSession`

#### Scenario: A password replaced during the call refuses the change
- **WHEN** a second `ChangePassword` commits between the password check of the first one and its update
- **THEN** the first call fails with the same error as a wrong old password, the password of the second call stays valid and its session stays active
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/change_password_race_pg_test.go` `TestChangePasswordThatCheckedAReplacedPasswordIsRefused_Postgres`

## ADDED Requirements

### Requirement: Password reset is atomic and single-use

`ResetPassword` SHALL hash the new password first, then in one database transaction claim the token with a conditional update (not used, `expires_at` not before the service clock's now), set the new password hash, clear `must_change_password`, mark every other unused reset token of the same user used and revoke the user's sessions (see "Password change and reset revoke sessions"). Of any number of concurrent calls with the same token exactly one SHALL succeed. A failure after the claim SHALL roll the claim back so the token stays usable. When no row is claimed the call SHALL read the token to return the same distinct errors as before: unknown token, `already used`, `expired`. A new password that fails validation SHALL be refused before the token is touched. Every timestamp of issue, creation and expiry check SHALL come from the service clock.

#### Scenario: Concurrent use of one token succeeds once
- **WHEN** 8 calls to `ResetPassword` with the same valid token and different new passwords run concurrently
- **THEN** exactly one returns success, the other 7 fail `already used`, and the stored password verifies only with the winner's password
- **VERIFIED BY**: team-identity `internal/store` `TestResetPasswordTxConcurrentSameTokenOneWinner`

#### Scenario: A failure after the claim leaves the token usable
- **WHEN** the password update or the session revocation fails inside the reset transaction
- **THEN** the call fails, the token row is still unused and the password hash is unchanged
- **VERIFIED BY**: team-identity `internal/store` `TestResetPasswordTxRollsBackClaimOnFailure`

#### Scenario: A used token is refused
- **WHEN** a token that already reset a password is presented again
- **THEN** the call fails `already used` and the password is unchanged
- **VERIFIED BY**: team-identity `internal/identity` `TestResetPassword_UsedTokenRefused`

#### Scenario: Expiry follows the service clock and is inclusive
- **WHEN** a token expiring at T is presented with the service clock at T, and another with the clock at T plus 1 second
- **THEN** the first succeeds and the second fails `expired`, whatever the wall clock reads
- **VERIFIED BY**: team-identity `internal/identity` `TestResetPassword_ExpiryUsesServiceClock`

#### Scenario: Other outstanding tokens die with a successful reset
- **WHEN** a user holds three unused reset tokens and one of them resets the password
- **THEN** the other two fail `already used`
- **VERIFIED BY**: team-identity `internal/store` `TestResetPasswordTxInvalidatesOtherTokens`

#### Scenario: An unknown token changes nothing
- **WHEN** a token that was never issued is presented
- **THEN** the call fails with the existing invalid-token error and no password, token or session changes
- **VERIFIED BY**: team-identity `internal/identity` `TestResetPassword_UnknownTokenChangesNothing`

#### Scenario: A short password does not burn the token
- **WHEN** a valid token is presented with a new password below the minimum length
- **THEN** the call fails `INVALID_ARGUMENT` and the same token still resets with a valid password afterwards
- **VERIFIED BY**: team-identity `internal/identity` `TestResetPassword_ShortPasswordKeepsToken`

### Requirement: Password change and reset revoke sessions

`ChangePassword` SHALL, in the same transaction as the password update, lock the user row, revoke every non-revoked session of the user except the session of the calling access token (clearing both refresh hashes) and enqueue one `SessionRevoked` outbox row per revoked session (`session_id`, `user_id`, `expires_at` = now plus the access-token TTL, aggregate = the user id). When the call carries no session id every session SHALL be revoked. `ResetPassword` SHALL revoke every session the same way. Sessions that were already revoked SHALL NOT be emitted again. A wrong old password or a rolled-back transaction SHALL revoke nothing and enqueue nothing. A login racing the transaction SHALL either be revoked by it or be created after it with the new password.

#### Scenario: Changing the password revokes other sessions and keeps the current one
- **WHEN** a user with sessions A, B and C changes the password from session A
- **THEN** B and C are revoked, refreshing with B's refresh token fails `UNAUTHENTICATED`, A stays active, and exactly two `SessionRevoked` rows exist for B and C in the same transaction as the new hash
- **VERIFIED BY**: team-identity `internal/rpc` `TestChangePasswordRevokesOtherSessionsKeepsCaller`

#### Scenario: The forced-change flow keeps the caller's refresh token
- **WHEN** a user with `must_change_password` changes the password and refreshes with the existing refresh token of the calling session
- **THEN** the refresh succeeds and the new access token carries scope `eval.label`
- **VERIFIED BY**: team-identity `internal/rpc` `TestForcedChange_RefreshDoesNotLiftForcedChange`

#### Scenario: A reset revokes every session
- **WHEN** a user with two active sessions resets the password with a valid token
- **THEN** both sessions are revoked, both refresh tokens fail `UNAUTHENTICATED` and two `SessionRevoked` rows exist
- **VERIFIED BY**: team-identity `internal/store` `TestResetPasswordTxRevokesAllSessionsWithEvents`

#### Scenario: A wrong old password revokes nothing
- **WHEN** `ChangePassword` is called with a wrong old password
- **THEN** the call fails, no session is revoked and no `SessionRevoked` row is written
- **VERIFIED BY**: team-identity `internal/identity` `TestChangePassword_WrongOldPasswordRevokesNothing`

#### Scenario: A failing enqueue rolls the password change back
- **WHEN** enqueueing a `SessionRevoked` row fails
- **THEN** the password hash and every session are unchanged
- **VERIFIED BY**: team-identity `internal/store` `TestUpdatePasswordTxRollsBackWhenEnqueueFails`

#### Scenario: Already revoked sessions are not announced again
- **WHEN** a user has one active and one already revoked session and resets the password
- **THEN** one `SessionRevoked` row is written
- **VERIFIED BY**: team-identity `internal/store` `TestUpdatePasswordTxSkipsAlreadyRevoked`

#### Scenario: A call without a session id revokes all sessions
- **WHEN** the password is changed with no session id in the context
- **THEN** every session of the user is revoked
- **VERIFIED BY**: team-identity `internal/identity` `TestChangePassword_NoCallerSessionRevokesAll`

#### Scenario: A concurrent login never leaves an old-password session alive
- **WHEN** a login runs concurrently with a password change
- **THEN** the login's session is revoked by the change or is created after the change commits
- **VERIFIED BY**: team-identity `internal/store` `TestUpdatePasswordTxSerialisesAgainstCreateSession`

### Requirement: Unknown usernames are indistinguishable at login and password reset

`Login` for an unknown username, or for an account whose stored password hash is empty, SHALL run one bcrypt comparison against a fixed dummy hash generated at the production cost before returning the same invalid-credentials error as a wrong password, recording nothing. `RequestPasswordReset` for an unknown username SHALL return success with `expires_at` 15 minutes after the service clock's now and an empty `reset_token` (also when `PASSWORD_RESET_EXPOSE_TOKEN` is on), create no token row and log no identifier. A lookup error other than not-found SHALL still be returned as an error. An empty username SHALL still return `INVALID_ARGUMENT`. Existing users keep today's behaviour. No account lockout is introduced.

#### Scenario: An unknown username costs one bcrypt comparison
- **WHEN** `Login` is called for a username that does not exist
- **THEN** exactly one password comparison runs against the dummy hash and the call fails with the same error and message as a wrong password
- **VERIFIED BY**: team-identity `internal/identity` `TestLoginUnknownUsernameRunsDummyCompare`

#### Scenario: A deleted account answers like an unknown username
- **WHEN** `Login` is called for an erased account (empty password hash)
- **THEN** one dummy comparison runs and the error equals the unknown-username error
- **VERIFIED BY**: team-identity `internal/identity` `TestLoginToDeletedAccountFailsLikeUnknownUsername`

#### Scenario: A wrong password and a right password are unchanged
- **WHEN** a known user logs in with a wrong and then the right password
- **THEN** a failure entry then a success entry are recorded and the token is issued only for the second
- **VERIFIED BY**: team-identity `internal/identity` `TestLoginRecordsEvents`

#### Scenario: Password reset for an unknown username reports success
- **WHEN** `RequestPasswordReset` is called for a username that does not exist, with token exposure on
- **THEN** the call succeeds with `expires_at` 900 seconds after now, an empty `reset_token`, and no row exists in `password_reset_tokens`
- **VERIFIED BY**: team-identity `internal/rpc` `TestRequestPasswordResetUnknownUserSucceedsWithoutToken`

#### Scenario: Password reset for a known user still issues a token
- **WHEN** `RequestPasswordReset` is called for an existing user with token exposure on
- **THEN** the response carries a non-empty `reset_token` that resets the password once
- **VERIFIED BY**: team-identity `internal/rpc` `TestRequestPasswordResetAndResetPasswordHandler`

#### Scenario: A lookup failure is not masked as success
- **WHEN** the user lookup fails with a database error
- **THEN** `RequestPasswordReset` returns an error, not success
- **VERIFIED BY**: team-identity `internal/identity` `TestIssuePasswordReset_LookupErrorReturned`

#### Scenario: An empty username is refused
- **WHEN** `RequestPasswordReset` is called with an empty or blank username
- **THEN** the call fails `INVALID_ARGUMENT`
- **VERIFIED BY**: team-identity `internal/rpc` `TestRequestPasswordResetEmptyUsernameInvalid`

#### Scenario: The unknown-username path writes no log of the name
- **WHEN** `RequestPasswordReset` runs for an unknown username with log capture on
- **THEN** no captured line contains the username
- **VERIFIED BY**: team-identity `internal/rpc` `TestPasswordResetLogsCarryNoPersonalData`

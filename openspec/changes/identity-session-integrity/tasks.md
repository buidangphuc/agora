Shared contract for every packet:

- No proto, go-sdk, gateway or migration change in this change; the `SessionRevoked` message and its builder already exist.
- Check command per service: `go build ./... && go vet ./... && go test ./...` in the service through `~/.cache/agora-env/buildlock.sh` with `GO_SDK_REQUIRE_DOCKER=1`, then `make lint`.
- No comments in code diffs; never log a raw user id, username, reset token or session id.
- New store capabilities are interfaces injected through constructors; no type-assertion discovery, no database triggers.

## 1. team-identity: reset, sessions, deletion, enumeration

Owns: `team-identity/internal/identity/auth.go`, `team-identity/internal/identity/auth_test.go`, `team-identity/internal/identity/auth_reset_test.go`, `team-identity/internal/identity/auth_enumeration_test.go`, `team-identity/internal/identity/deleted_account_test.go`, `team-identity/internal/identity/refresh.go`, `team-identity/internal/identity/account_deletion.go`, `team-identity/internal/identity/erasure_sweeper.go`, `team-identity/internal/identity/erasure_sweeper_test.go`, `team-identity/internal/store/users.go`, `team-identity/internal/store/users_pg.go`, `team-identity/internal/store/account_deletion.go`, `team-identity/internal/store/storetest/users.go`, `team-identity/internal/store/password_pg_test.go`, `team-identity/internal/store/account_deletion_pg_test.go`, `team-identity/internal/rpc/auth.go`, `team-identity/internal/rpc/auth_test.go`, `team-identity/internal/rpc/server_test.go`, `team-identity/internal/rpc/forced_password_change_test.go`, `team-identity/internal/rpc/password_reset_log_test.go`, `team-identity/internal/rpc/privacy.go`, `team-identity/internal/rpc/privacy_deletion_test.go`, `team-identity/internal/app/app.go`, `team-identity/internal/app/erasure_sweeper_test.go`.

- [ ] 1.1 Service clock: replace the three `time.Now()` in `IssuePasswordReset` and `ResetPassword` with `s.clock()`; verify `TestResetPassword_ExpiryUsesServiceClock`
- [ ] 1.2 Store: one transactional reset method (conditional claim `RETURNING user_id`, password update, other tokens marked used, session revocation with `SessionRevoked` enqueue) replacing `GetResetToken` + `UpdatePassword` + `MarkResetTokenUsed` on the reset path; in-memory repo mirrors it; service hashes first, then calls it, and reads the token on zero rows for `already used` / `expired`; verify `TestResetPasswordTxConcurrentSameTokenOneWinner`, `TestResetPasswordTxRollsBackClaimOnFailure`, `TestResetPasswordTxInvalidatesOtherTokens`, `TestResetPassword_UsedTokenRefused`, `TestResetPassword_UnknownTokenChangesNothing`, `TestResetPassword_ShortPasswordKeepsToken`, `ResetPassword success and prevents reuse`
- [ ] 1.3 Store: `UpdatePassword` becomes a transaction taking `keepSessionID` and the `EnqueueFn` of the existing `revokedEvent` builder (lock user `FOR UPDATE`, update hash and `must_change_password`, `UPDATE sessions ... RETURNING`, sorted, one enqueue per session, copy of the `SetStatus` pattern); verify `TestUpdatePasswordTxRollsBackWhenEnqueueFails`, `TestUpdatePasswordTxSkipsAlreadyRevoked`, `TestUpdatePasswordTxSerialisesAgainstCreateSession`, `TestResetPasswordTxRevokesAllSessionsWithEvents`
- [ ] 1.4 `ChangePassword` handler passes the caller's session id (`callerSID`); no id revokes all; verify `TestChangePasswordRevokesOtherSessionsKeepsCaller`, `TestForcedChange_RefreshDoesNotLiftForcedChange`, `TestChangePassword_WrongOldPasswordRevokesNothing`, `TestChangePassword_NoCallerSessionRevokesAll`
- [ ] 1.5 Login dummy compare: fixed dummy bcrypt hash at the production cost, compared on not-found and on an empty stored hash; verify `TestLoginUnknownUsernameRunsDummyCompare`, `TestLoginToDeletedAccountFailsLikeUnknownUsername`, `TestLoginRecordsEvents`, `TestLoginSucceedsWhenRecordingFails`
- [ ] 1.6 `IssuePasswordReset` / `RequestPasswordReset`: unknown username returns success, `expires_at` now plus 15 min, empty token, no row, no identifying log; other lookup errors returned; verify `TestRequestPasswordResetUnknownUserSucceedsWithoutToken`, `TestRequestPasswordResetAndResetPasswordHandler`, `TestIssuePasswordReset_LookupErrorReturned`, `TestRequestPasswordResetEmptyUsernameInvalid`, `TestPasswordResetLogsCarryNoPersonalData`
- [ ] 1.7 `ScheduleDeletion` takes an `EnqueueFn`; `RETURNING` the revoked sessions, one `SessionRevoked` each in the same transaction, none when the request repeats; `DeletionRepository` and the privacy handler pass the builder; verify `TestScheduleDeletionEnqueuesSessionRevokedPerRevokedSession`, `TestScheduleDeletionRepeatEnqueuesNothing`, `TestScheduleDeletionRollbackLeavesNoOutboxRow`, `TestRequestAccountDeletionOtherSessionsRevokedCurrentStays`
- [ ] 1.8 Erasure store split: list due accounts (ordered, keyset-paged) and erase one (relock `FOR UPDATE SKIP LOCKED`, re-check still due and not cancelled, enqueue `SessionRevoked` for non-revoked sessions before `UserErased`); verify `TestEraseOneEnqueuesSessionRevokedBeforeUserErased`, `TestEraseOneRechecksStillDueUnderLock`, `TestEraseDueErasesDueAccount`, `TestEraseDueIgnoresNotYetDue`, `TestEraseDueIgnoresCancelledAccount`, `TestEraseDueIsIdempotent`, `TestEraseDueSkipsLockedRows`
- [ ] 1.9 Sweeper: inject `ObligationSource` through `NewErasureSweeper`, check both sources per due account before erasing with the same category rule as `Request`, skip on blocker or error, page through all due accounts per tick, log the skip count only; wire the existing obligation clients in `app.go`; verify `TestEraserOpenObligationDefersErasure`, `TestEraserErasesAfterObligationClears`, `TestEraserObligationSourceErrorFailsClosed`, `TestEraserBlockedAccountsDoNotStarveOthers`, `TestEraserSkipLogCarriesCountOnly`, `TestEraserDueAccountIsErasedAndPublishesUserErased`, `TestEraserErasureCompletesWithin49HoursOfRequestWithHourlySweeps`, `TestEraserOneFailingAccountDoesNotStopBatch`, `team-identity/internal/app` erasure sweeper test

## 2. team-audit: full UUID ids

Owns: `team-audit/internal/store/store.go`, `team-audit/internal/store/storetest/memory.go`, `team-audit/internal/store/store_test.go`, `team-audit/internal/store/id_test.go`.

- [ ] 2.1 `NewEventID` returns `audit_` plus the full UUID in both stores; verify `TestNewEventIDIsFullUUID`, `TestNewEventIDHundredThousandDistinct`, `TestLegacyShortIDRowStillListed`, `TestUniqueViolationMapsToAlreadyExists`

## 3. team-verification: abandoned upload sweep

Owns: `team-verification/internal/retention/sweeper.go`, `team-verification/internal/retention/sweeper_test.go`, `team-verification/internal/retention/abandoned_test.go`, `team-verification/internal/store/documents.go`, `team-verification/internal/store/abandoned_pg_test.go`.

- [ ] 3.1 Store: list abandoned grants (`used_at IS NULL AND expires_at < now - 1h`, bounded batch) and delete one only while `used_at IS NULL`; verify `TestDeleteAbandonedGrantSkipsUsed`
- [ ] 3.2 Sweeper tick: for each abandoned grant delete the object (absent counts as deleted) then the row; failures keep the row and never stop the batch; verify `TestSweepsAbandonedGrantAndObject`, `TestAbandonedGrantInsideMarginKept`, `TestUsedGrantNeverSwept`, `TestAbandonedGrantRetriedAfterStorageFailure`, `TestAbandonedGrantWithoutObjectRemoved`, `TestSweeperRetriesFailedObjectDelete`

## 4. Manifests and docs

Owns: `team-identity/FEATURES.yaml`, `team-identity/README.md`, `team-audit/FEATURES.yaml`, `team-audit/README.md`, `team-verification/FEATURES.yaml`, `team-verification/README.md`. Runs after packets 1, 2 and 3.

- [ ] 4.1 FEATURES.yaml entries: atomic single-use reset, password change and reset revoke sessions, erasure re-checks obligations, deletion and erasure announce `SessionRevoked`, uniform unknown-username answers, full-UUID audit id, abandoned upload sweep, each citing the scenario titles above; verify the manifest schema check in `platform-e2e`
- [ ] 4.2 READMEs: reset and change semantics, sweeper obligation re-check and skip behaviour, audit id format, abandoned-grant margin; verify `openspec validate identity-session-integrity --strict`

## 5. e2e track

Owns: `platform-e2e/tests/e2e/features/auth/password_reset_privacy.feature`, `platform-e2e/tests/e2e/step_definitions/test_password_reset_privacy.py`, `platform-e2e/tests/e2e/step_definitions/password_reset_privacy_steps.py`. Runs after packet 1.

- [ ] 5.1 Scenario "Password reset for an unknown username reports success" through the gateway: the call returns 200 with no token for a username that does not exist and for an existing one alike in shape (the existing `auth/password_reset.feature` and `auth_steps.py` keep working: they request a reset for an existing user and swallow errors); verify `pytest --collect-only -q tests/e2e/features/auth` collects the new scenario and `auth/password_reset.feature::User requests a password reset token` still collects
- [ ] 5.2 Scenario "Changing the password revokes the other sessions": two logins, change password from the first, refresh with the second token fails `UNAUTHENTICATED`, the first still refreshes; verify the scenario collects and runs on the local stack

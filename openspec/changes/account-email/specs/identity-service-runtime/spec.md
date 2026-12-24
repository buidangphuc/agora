## ADDED Requirements

### Requirement: Expired mails and reset tokens are purged

The retention sweeper SHALL delete `account_mails` and `password_reset_tokens` rows 24 hours after their `expires_at`, in batches of `SESSION_SWEEP_BATCH_SIZE`. It SHALL log counts only.

#### Scenario: Account email: A sweep deletes old mails and reset tokens and keeps the others
- **WHEN** a sweep runs over mails and reset tokens that expired 25 hours ago, expired 23 hours ago and are still live, with more old rows than one batch
- **THEN** only the rows that expired 25 hours ago are gone
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_mail_pg_test.go` `TestPurgeAccountMailsAndResetTokens`, `contexts/identity/identity/internal/identity/session_sweeper_mail_test.go` `TestSweeperPurgesMailsInBatches`

#### Scenario: Account email: A failed mail purge does not stop the sweeper
- **WHEN** the purge of the mails fails on one tick
- **THEN** the tick logs a warning with counts only, returns no error, and the next tick purges the rows
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/session_sweeper_mail_test.go` `TestSweeperSurvivesAFailedMailPurge`

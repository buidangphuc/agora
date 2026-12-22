## Why

The 2026-12-17 pattern review found session and identity defects, confirmed against the code at `0d4bdac9e`:

- `ResetPassword` reads the token, hashes, updates the password and marks the token used in three separate pool calls (`team-identity/internal/identity/auth.go:363-395`); `MarkResetTokenUsed` has no `AND NOT used` (`internal/store/users_pg.go:196-206`). Two concurrent calls with one token both succeed, and a crash between the two writes leaves the token reusable for its 15 minutes. Other outstanding tokens of the user stay valid. Three `time.Now()` calls bypass the service clock (`auth.go:347,354,381`).
- `UpdatePassword` (`users_pg.go:156-166`) revokes no session and emits no `SessionRevoked`; a thief's session survives a password change or reset and keeps sliding for up to 90 days.
- Deletion obligations are checked only when deletion is requested (`account_deletion.go:72-109`); the 48 h window lets an order or a payout appear and the sweeper (`erasure_sweeper.go:79-93`, `store/account_deletion.go:83-161`) erases the account anyway.
- `ScheduleDeletion` and `eraseOne` revoke or delete sessions without any `SessionRevoked` (`store/account_deletion.go:60-61,137-141`), so the gateway denylist, fed only by that event, keeps honouring the access tokens for up to 3600 s.
- `team-audit` ids are `"audit_" + uuid[:8]` (`internal/store/store.go:28`): 32 bits, collisions near 77k rows; a collision becomes `AlreadyExists`, `auditx.Gate.Do` turns it into `Unavailable` and the privileged action does not run.
- `Login` returns before bcrypt for an unknown username (`auth.go:231-242`), and `RequestPasswordReset` answers `NOT_FOUND` for it (`auth.go:340-343`): two enumeration oracles.
- `team-verification` never sweeps KYC upload grants that were never submitted or expired; the object and row stay until the user is erased (`internal/retention/sweeper.go:73-81`).

Decisions by the user (2026-12-18, not reopened): D1 the erasure sweeper re-checks obligations right before erasing and, while a blocker exists, skips the user and retries on later ticks, the request staying valid; D2 login runs a dummy bcrypt compare for an unknown username and `RequestPasswordReset` answers success whether or not the user exists, no account lockout in this round.

initiative: review-fixes-2026-12-18 (no `plans/` folder; decisions in the coordinator scratchpad)

## What Changes

- team-identity `ResetPassword`: hash first, then one transaction that claims the token (`UPDATE password_reset_tokens SET used = true WHERE token_hash = $1 AND NOT used AND expires_at >= $now RETURNING user_id`), updates the password, marks the user's other unused reset tokens used and revokes every session of the user, emitting one `SessionRevoked` per session. Zero claimed rows triggers a follow-up read so `already used` and `expired` stay distinct. All times come from the service clock.
- team-identity `ChangePassword`: the password update, the revocation of every session except the caller's (`x-principal-sid`) and one `SessionRevoked` per revoked session commit in one transaction (user row locked `FOR UPDATE`, serialising against `CreateSession`'s `FOR SHARE`). The caller's session stays, so the pinned forced-change flow keeps working.
- team-identity deletion: `ScheduleDeletion` and the erasure of one account enqueue one `SessionRevoked` per revoked or deleted session in the same transaction, before `UserErased`. The sweeper lists due accounts, asks the obligation sources (the same `ObligationSource` used at request time, injected through the constructor) right before each erasure and skips an account with a blocker or an unreachable source; the store splits "list due" from "erase one". The scenario "Erasure completes within 72 h" gains "unless an obligation remains".
- team-identity login and reset privacy: `Login` compares against a fixed dummy bcrypt hash of the production cost when the username is unknown (or the stored hash is unusable); `RequestPasswordReset` returns success with an `expires_at` and an empty `reset_token` for an unknown username and creates nothing.
- team-audit: event ids become `"audit_" + <full uuid>` (42 characters, fits `VARCHAR(64)`); no migration.
- team-verification: the retention sweeper also deletes grants with `used_at IS NULL` and `expires_at` older than one hour: object first, then the grant row.
- Spec deltas: `auth` (ADDED three requirements), `identity-account-deletion` (MODIFIED two requirements), `audit-service-runtime` (ADDED), `kyc-documents` (ADDED).

## Defaults chosen

Each line is a fork the user did not decide; flip any at review.

- Reset hashing: bcrypt runs before the transaction, so a hashing failure never burns the token. Existing convention: hash before store write in `ChangePassword`.
- Reset errors: distinct `already used` and `expired` kept (clients and tests rely on them), at the cost of one follow-up read when the claim returns no row.
- Other outstanding reset tokens of the user are marked used on a successful reset (a reset proves control; stale tokens are leftover attack surface).
- Expiry boundary is inclusive (`expires_at >= now` succeeds), same as today's `After` check.
- `ChangePassword` revokes every session except the caller's; with no session id in the context it revokes all. Reset revokes all (no current session). Forced by `TestForcedChange_RefreshDoesNotLiftForcedChange`.
- Revocation events are per session `SessionRevoked` built by the existing builder (`expires_at = now + JWT_TTL_SECONDS`), not a gateway user-level denylist on `UserErased` (no gateway or proto change). Sessions already revoked are not re-emitted.
- Erasure: no cap on retries and no auto-cancel or notification while blocked; a blocked account is skipped with a count in the tick log (no user id). The sweeper pages through all due accounts per tick so a permanently blocked account never starves others.
- The obligation check runs outside the erase transaction (network calls stay out of it); a window between check and erase remains and is accepted.
- Dummy compare also covers an account whose stored hash is empty (deleted accounts), so those do not answer faster than unknown names.
- Unknown-user reset answers `expires_at = now + 15 min`, the length of a real token, and no `reset_token` even when `PASSWORD_RESET_EXPOSE_TOKEN` is on. A lookup error other than not-found is still returned as an error. A residual timing difference (no insert) is accepted.
- Audit id keeps the `audit_` prefix; existing short ids stay.
- Abandoned-upload margin is 1 hour after `expires_at`, runs in the existing retention sweeper tick, needs no migration or index; object deletion first, a missing object counts as deleted.
- No proto, go-sdk or gateway change, so there is no `## 0.` packet.

## Out of scope

- I3 refresh-token reuse older than one rotation: the `session-refresh` spec mandates "rejected without revoking".
- I7a audit-before-action (`auditx.Gate`) and I7b network calls in handoff transactions: spec-mandated (`go-platform-sdk`, `sso-handoff`).
- I7c KYC overwrite after submit and the `Stat` call inside the submit transaction: fork undecided; only the abandoned-upload sweep is in.
- I5 `team-notification` id (`noti_` + 8 hex): fixed by the listing-stock change that owns team-notification.
- Account lockout and login-history based throttling (D2: none this round); the register conflict oracle.

## Non-functional requirements

- Latency: `ResetPassword` and `ChangePassword` p95 within 20 ms of today beyond the bcrypt cost (one transaction replaces three calls; session revocation touches a handful of rows). Unknown-username `Login` now costs one bcrypt compare, like a wrong password.
- Availability: erasure and the abandoned-upload sweep are best effort per tick; a failing source or storage never stops the batch. No migration, so no deploy ordering.
- Limits: one `SessionRevoked` outbox row per revoked session, bounded by the existing per-user session cap; the sweeper processes due accounts in batches of the configured size.

## Data classification

| Field | Class | Purpose | Basis | Retention |
|---|---|---|---|---|
| `password_reset_tokens` (hash, used, expires) | Credential material (hash only) | Single-use reset | Contract | Existing: purged with the user on erasure |
| `SessionRevoked` outbox rows (session id, user id) | Pseudonymous identifiers | Gateway denylist | Legitimate interest (security) | Existing outbox purge |
| Audit event id | Random identifier, not personal | Primary key | n/a | Existing audit retention |
| `kyc_upload_grants` and KYC objects | Identity document (sensitive) | Delete uploads nobody submitted | Data minimisation (consent withdrawn by not submitting) | Deleted 1 h after grant expiry; submitted documents keep the existing retention |

Logs carry no raw user id, reset token, username or session id; skip counts only.

## Threat model

- Assets: accounts, live sessions, reset tokens, erasure and KYC data.
- Abuse: replaying or racing a reset token; keeping a stolen session across a password change; creating obligations inside the deletion window and being erased with money attached; enumerating usernames by login timing or reset response; filling storage with abandoned KYC uploads; forcing audit id collisions to block privileged actions.
- Authz: `ChangePassword` requires an authenticated user and only the own account; `ResetPassword` and `RequestPasswordReset` stay public; the sweepers are internal jobs with no RPC.

## Open questions

- Unknown-user reset returns a fabricated `expires_at`; clients that display it would show a time for a token that was never sent (no caller in the gateway or frontends reads it).
- KYC overwrite-after-submit (ETag pin, immutable copy or versioning) remains undecided.

## MODIFIED Requirements

### Requirement: RefreshSession rotates the token with a sliding expiry

`AuthService.RefreshSession` SHALL accept a live refresh token and return a new access token and a new refresh token for the same session id (`sid`). It SHALL set `refresh_expires_at` to now plus 30 days, update `last_seen`, move the presented hash to `prev_refresh_hash`, and set `rotated_at`. Scopes SHALL be derived from the user's current roles. The new refresh token SHALL be the base64url HMAC-SHA256 of the presented token under `REFRESH_TOKEN_HMAC_SECRET` (43 characters), so the same presented token always gives the same successor and only hashes are stored.

#### Scenario: Successful rotation
- **WHEN** a client presents the current valid refresh token R1
- **THEN** the response holds an access token whose `sid` equals the original session id, a refresh token R2 different from R1, and `refresh_expires_at` 30 days (+/- 5 s) after now
- **VERIFIED BY**: team-identity `internal/identity` `TestRefreshRotatesAndKeepsSid`

#### Scenario: Expiry slides on use
- **WHEN** a session whose `refresh_expires_at` is 1 day away is refreshed
- **THEN** the new `refresh_expires_at` is 30 days after now
- **VERIFIED BY**: team-identity `internal/identity` `TestRefreshExtendsExpiry`

#### Scenario: The rotated token is the only live one
- **WHEN** R1 was rotated into R2 more than 60 s ago and the client presents R2
- **THEN** the call succeeds and returns R3
- **VERIFIED BY**: team-identity `internal/identity` `TestRefreshChain`

#### Scenario: Scopes follow current roles
- **WHEN** a user's roles changed between login and refresh
- **THEN** the new access token carries the scopes of the current roles
- **VERIFIED BY**: team-identity `internal/identity` `TestRefreshRederivesScopes`

#### Scenario: A token resolves only to its owning session
- **WHEN** sessions S1 (user A) and S2 (user B) both exist and S2's refresh token is presented
- **THEN** the response carries user B's principal and S2's `sid`, and S1's row (hashes, `refresh_expires_at`, `last_seen`, `rotated_at`) is unchanged
- **VERIFIED BY**: team-identity `internal/identity` `TestRefreshBindsToOwningSession`

#### Scenario: Missing or oversized token is Unauthenticated
- **WHEN** `refresh_token` is empty, or is 257 bytes
- **THEN** the call returns `Unauthenticated` with the same message as an unknown token (never `InvalidArgument`) and no session row changes
- **VERIFIED BY**: team-identity `internal/rpc` `TestRefreshSessionRejectsBadInput_MissingOrOversizedIsUnauthenticated`

#### Scenario: Maximum-length token is accepted for lookup
- **WHEN** `refresh_token` is exactly 256 bytes and matches no session
- **THEN** the call returns `Unauthenticated` through the normal lookup
- **VERIFIED BY**: team-identity `internal/rpc` `TestRefreshSessionMaxLengthBoundary_256BytesGoesThroughLookup`

#### Scenario: Refresh is callable without a Principal
- **WHEN** `RefreshSession` is called with no principal metadata
- **THEN** the call is not rejected for missing authentication and the authz coverage test classifies it as public
- **VERIFIED BY**: team-identity `internal/authz` `TestRefreshSessionIsPublic`

#### Scenario: Identity database down is not a logout
- **WHEN** the database is unreachable during `RefreshSession` with a valid token
- **THEN** the call returns `Unavailable`, and after the database recovers the same token is still accepted and the session is not revoked
- **VERIFIED BY**: team-identity `internal/identity` `TestRefreshDBDownIsUnavailableNotRevoked`

## REMOVED Requirements

### Requirement: Reuse of a rotated token revokes the session

**Reason**: The grace replay now returns the successor token within 60 s, and a token older than one rotation revokes the session instead of being refused only.

**Migration**: Replaced by "Presenting a used refresh token revokes the session" in this capability. Clients need no change: a non-empty `refresh_token` replaces the stored one, an empty one keeps it.

## ADDED Requirements

### Requirement: Presenting a used refresh token revokes the session

WHEN the immediately previous refresh token is presented more than 60 s after rotation, or any older refresh token of the session is presented at any time, THE SYSTEM SHALL revoke the whole session, clear its refresh hashes and publish `SessionRevoked` in the same database transaction. Within 60 s (inclusive) of rotation, `RefreshSession` SHALL answer a replay of the immediately previous token with a fresh access token for the same `sid`, the same successor refresh token and its unchanged `refresh_expires_at`, without rotating. The successor SHALL be returned only when its hash equals the session's current `refresh_hash`; otherwise (for example after the key changed) `refresh_token` SHALL be empty. Revoking SHALL clear both hashes, so every token of a revoked session, including a prev-hash replay inside the grace window, SHALL get `Unauthenticated`.

#### Scenario: Reuse after the grace window revokes
- **WHEN** R1 was rotated into R2 and R1 is presented 61 s later
- **THEN** the call returns `Unauthenticated`, R2 is rejected afterwards with `Unauthenticated`, `ListSessions` for the user no longer lists the session as active, and the row's `refresh_hash` and `prev_refresh_hash` are NULL
- **VERIFIED BY**: team-identity `internal/identity` `TestRefreshReuseRevokesSession`

#### Scenario: SessionRevoked is published on reuse
- **WHEN** reuse is detected
- **THEN** exactly one outbox row of type `platform.identity.v1.SessionRevoked` is written with the session id and user id, and `expires_at` is now plus the access-token TTL
- **VERIFIED BY**: team-identity `internal/store` `TestReuseWritesSessionRevokedOutbox` (Postgres)

#### Scenario: Revoke and event are atomic
- **WHEN** writing the outbox row fails during reuse handling
- **THEN** the session stays unrevoked and the call returns `Internal`, not `Unauthenticated`
- **VERIFIED BY**: team-identity `internal/store` `TestReuseOutboxFailureRollsBack`

#### Scenario: Grace window boundary
- **WHEN** R1 is re-presented exactly 60 s after rotation, and again at 60 s plus 1 ms
- **THEN** the first call returns an access token with the original `sid` and R2, and the second returns `Unauthenticated` and revokes the session
- **VERIFIED BY**: team-identity `internal/identity` `TestRefreshGraceBoundary`

#### Scenario: Grace replay returns the same successor token
- **WHEN** R1 (rotated into R2) is replayed inside the grace window
- **THEN** the response has a valid access token for the same `sid`, `refresh_token` R2 with the expiry of the first response, and the row still holds R2's hash and its `refresh_expires_at` unchanged
- **VERIFIED BY**: team-identity `internal/identity` `TestRefreshGraceReturnsSameSuccessor`

#### Scenario: Parallel tabs do not trip reuse detection
- **WHEN** two requests present R1 concurrently
- **THEN** exactly one call rotates the row, the other is answered as a grace replay with the same successor R2, both access tokens carry the same `sid`, and the session stays active
- **VERIFIED BY**: team-identity `internal/store` `TestRefreshConcurrentSameToken_Postgres` (row lock)

#### Scenario: Token older than one rotation revokes the session
- **WHEN** R1 was rotated into R2, then R2 into R3, and R1 is presented
- **THEN** the call returns `Unauthenticated`, also when R1 was rotated less than 60 s ago, the session is revoked, R2 and R3 are rejected afterwards, and exactly one `SessionRevoked` outbox row is written
- **VERIFIED BY**: team-identity `internal/identity` `TestRefreshOlderGenerationRevokesSession`

#### Scenario: Prev-token replay within grace after logout
- **WHEN** R1 was rotated into R2, the user calls `SessionService.RevokeSession` and R1 is replayed 5 s after rotation
- **THEN** the call returns `Unauthenticated` (same message as unknown), no access token is issued and no further outbox row is written
- **VERIFIED BY**: team-identity `internal/identity` `TestRefreshPrevTokenAfterLogoutUnauthenticated`

#### Scenario: Lost response retried after the grace window counts as reuse
- **WHEN** a rotation response is lost and the client retries R1 61 s later
- **THEN** the call returns `Unauthenticated` and the session is revoked
- **VERIFIED BY**: team-identity `internal/identity` `TestRefreshLostResponseRetryIsReuse`

#### Scenario: Lost response retried within the grace window keeps the session
- **WHEN** the response of the rotation of R1 into R2 is lost and the client retries R1 5 s later, then presents the returned token an hour later
- **THEN** the retry returns R2, the later call rotates it, and the session stays active
- **VERIFIED BY**: team-identity `internal/identity` `TestRefreshLostResponseReplayReturnsSameSuccessor`

#### Scenario: Grace replay after the server key changed returns an access token only
- **WHEN** R1 was rotated into R2, the server restarts with another `REFRESH_TOKEN_HMAC_SECRET`, and R1 is replayed inside the grace window
- **THEN** the response has an access token for the same `sid`, an empty `refresh_token` and no `refresh_expires_at`, and R2 still rotates
- **VERIFIED BY**: team-identity `internal/identity` `TestRefreshGraceReplayAfterKeyChangeReturnsAccessOnly`

### Requirement: Used refresh tokens are kept per session and purged with it

Migration `0025_used_refresh_tokens` SHALL add the table `session_used_refresh_tokens` (token hash as primary key, session id, `used_at`), holding only SHA-256 hashes. A rotation SHALL record the hash that leaves `prev_refresh_hash` in the same transaction. Rows SHALL be deleted with their session by the retention purge and by account erasure. A recorded hash of a revoked session SHALL behave like an unknown token, and one of a session past its refresh expiry SHALL change nothing.

#### Scenario: Used token hashes are deleted with their session
- **WHEN** two sessions have recorded used tokens and the retention purge deletes one of the sessions
- **THEN** the used rows of the deleted session are gone and those of the other session remain
- **VERIFIED BY**: team-identity `internal/store` `TestUsedRefreshTokensArePurgedWithTheSession_Postgres`

#### Scenario: Concurrent replays of an older token publish one event
- **WHEN** six calls present the same token two rotations old at once
- **THEN** exactly one call revokes the session, the others are refused without a write, and exactly one outbox row exists
- **VERIFIED BY**: team-identity `internal/store` `TestOlderGenerationConcurrentReplayWritesOneEvent_Postgres`

#### Scenario: An older token of an expired session changes nothing
- **WHEN** the session's `refresh_expires_at` is in the past and a token two rotations old is presented
- **THEN** the token is refused as expired, the row is unchanged and no outbox row is written
- **VERIFIED BY**: team-identity `internal/store` `TestOlderGenerationOnExpiredSessionChangesNothing_Postgres`

#### Scenario: The used token migration keeps live sessions and is reversible
- **WHEN** a session that rotated before migration 0025 rotates again after it, its first token is presented, and then the down and up migrations run
- **THEN** the rotation succeeds, the first token revokes the session, the down migration removes the table and the up migration applies again
- **VERIFIED BY**: team-identity `internal/store` `TestMigration0025UpDown_Postgres`

### Requirement: The refresh token key is a guarded required secret

team-identity SHALL read `REFRESH_TOKEN_HMAC_SECRET` and SHALL refuse to load in every ENV when it is empty, blank or shorter than 32 characters, with an error naming the variable. In a strict ENV it SHALL refuse the development value committed in `.env.example` and the compose file, with an error containing `refusing to start` and no secret text. The local Vault seed SHALL generate the value for team-identity only and keep an existing one, and no manifest SHALL hold a literal value.

#### Scenario: The refresh token key is required in every ENV
- **WHEN** settings load with `ENV=local` and `ENV=production` and the key is empty, blank, 31 characters or 32 characters long
- **THEN** the first three are refused with an error naming `REFRESH_TOKEN_HMAC_SECRET` and the last one loads
- **VERIFIED BY**: team-identity `internal/config` `TestRefreshTokenSecretRequiredInEveryEnv`

#### Scenario: The committed refresh token key is refused in a strict ENV
- **WHEN** settings load with the committed development value in `staging`, `production` and `local`
- **THEN** the first two are refused with `refusing to start` and without the secret in the text, and `local` loads
- **VERIFIED BY**: team-identity `internal/config` `TestStrictEnvRefusesDevRefreshTokenSecret`

#### Scenario: The Vault seed generates the refresh token key once
- **WHEN** the vault-config script is inspected
- **THEN** it reads the existing `REFRESH_TOKEN_HMAC_SECRET` of `svc/team-identity/config`, generates a random one only when none exists, and writes it for no other service
- **VERIFIED BY**: `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_vault_seed_generates_and_keeps_the_refresh_token_secret_for_identity_only`

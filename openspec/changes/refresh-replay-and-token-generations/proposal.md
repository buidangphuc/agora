## Why

Two defects in the refresh path of team-identity, recorded as R1 and G19 in `plans/agora-next/plan.md` (item A5):

- R1: a client that loses the response of a refresh (the frontend's 3 s timeout, a closed tab, a dropped connection) keeps the old token. A replay within 10 s returned an access token but no refresh token, and any later use of the old token revoked the session, so the user was logged out.
- G19: a token two or more rotations old was refused without revoking. A thief who rotated a stolen token twice kept the session while the owner was only logged out.

## What Changes

- The next refresh token is an HMAC-SHA256 of the presented one under a server key, so a replay in the grace returns the same successor. Only hashes are stored, as before. The successor is returned only when its hash is the live one.
- The grace grows from 10 s to 60 s (decision 3 of the plan). A stolen token that was just rotated therefore stays usable up to 50 s longer.
- `REFRESH_TOKEN_HMAC_SECRET` is a new required secret of team-identity: at least 32 characters in every ENV, and the committed development value is refused in staging and production.
- Migration `0025_used_refresh_tokens` keeps the hashes of older used tokens per session. Presenting one revokes the session with one `SessionRevoked`.
- The `RefreshSession` proto comment states the new semantics. No field, message or RPC changes.
- The frontends need no code change: they already store a non-empty `refresh_token` and keep the cookie when it is empty.

## Capabilities

### Modified Capabilities

- `session-refresh`: grace replay, reuse of older tokens, used-token table, the new key.
- `identity-auth-contract`: documented grace semantics.
- `frontend-session-continuity`: S27 (new) renews the refresh cookie on a replay; S19 now covers only an empty `refresh_token`.
- `identity-session-rotation-client`: wording of the grace replay result.

## Impact

- `team-identity` (service, store, config, one additive migration), compose, Vault seed, the vendored identity proto copies, `fe-platform/packages/api-client` generated comment and its vendored tarballs, two `platform-e2e` scenarios.
- Deploy: the key must exist in `svc/team-identity/config` before the new version starts, and `migrate up` runs first. On an existing cluster `vault-config` is synced and the ExternalSecret refreshed before the image is published (`platform-gitops/docs/runbooks/refresh-token-key-rollout.md`); otherwise the new pods crash-loop until the hourly refresh. Sessions from before the deploy keep working.
- Rollback: revert the code and leave the table.

## Non-functional requirements

- One extra insert per rotation after the first, and one extra indexed lookup only when a token matches no live session. The used-token table grows by at most one row per rotation and shrinks with the session purge.
- Rotation, recording and revocation stay in one transaction with the session row locked.

## Data classification

- Refresh tokens and `REFRESH_TOKEN_HMAC_SECRET` are secrets: never logged, never in an error text, never stored raw. The new table holds SHA-256 hashes, a session id and a time, and no personal data.

## Threat model

- Stolen database: hashes alone give no usable token, as before. Deriving a successor needs the server key and a raw token.
- Leaked server key: it does not help without a raw token, but whoever holds a raw token and the key can compute its successors. The key is therefore kept only in Vault and team-identity.
- Stolen token replayed within 60 s of its rotation: the thief receives the live successor. The next divergence between thief and owner presents a used token and revokes the session.
- Stolen token rotated several times by the thief: the owner's next refresh presents an older token and revokes the session (G19).

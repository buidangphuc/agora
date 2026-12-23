# team-identity

Go gRPC service that owns the **identity bounded context**: users and bcrypt credentials, RS256
token issuance, the JWKS endpoint, role-to-scope resolution, shipping addresses, sessions and
password reset. It is the sole token issuer (ADR-0003, ADR-0006): it holds the RSA private key and
publishes only the public key; `team-gateway` verifies tokens against the JWKS. It owns `identity_db`
(Rule 3: no other service connects to it). Status: deployed in the local compose stack, port `:50053`
(gRPC) and `:50063` (HTTP JWKS).

## Contract

gRPC on `GRPC_PORT` (default `50053`). Authorization is enforced in handlers only through
`interceptor.RequirePrincipal`, which reads the gateway-forwarded `x-principal-id` /
`x-principal-type` / `x-principal-scopes` metadata and rejects missing or anonymous principals
with `UNAUTHENTICATED`. Scope gating for the public RPCs is the gateway's job; this service does
not check scopes except in `GetPublicProfiles` (`identity.read`), `AccountAdminService` (`admin`) and
`ConsentLookupService` (`consent.read`).

| Service / RPC | Rule in this service |
|---|---|
| `AuthService.Register` | No principal check. Role `seller` or `buyer`; anything else (including `admin` and `labeler`) becomes `buyer`. Username non-empty, password >= 4 chars. Creates a session and returns a token with `sid`. |
| `AuthService.Login` | No principal check. Creates a session, returns token. Wrong credentials: `UNAUTHENTICATED`; an unknown username, or an account whose stored hash is empty (erased), first runs one bcrypt compare against a fixed dummy hash so it costs the same as a wrong password and returns the same error (`internal/identity/auth.go`). For an account with `users.must_change_password` the result has `must_change_password=true` and the token carries no scopes; `RefreshSession` keeps both until the password is changed (`internal/identity/auth.go:267`, `internal/identity/refresh.go:112`). |
| `AuthService.Register` | Public. Optional `referral_code`: trimmed, kept (case preserved) only when it matches `^[A-Za-z0-9_-]{1,32}$`, otherwise dropped, never rejected; the response is identical for valid, unknown and malformed codes. The user row and a `UserRegistered` outbox row commit in one transaction; a duplicate username writes no event (`internal/identity/auth.go`). |
| `AuthService.GetMyAccount` | `RequireUser` (`UNAUTHENTICATED` anonymous, `PERMISSION_DENIED` service principal). No request fields; returns `{user_id, created_at}` of the verified principal only; `NOT_FOUND` when the row is missing. |
| `AuthService.ChangePassword` | `RequirePrincipal` and a `PRINCIPAL_TYPE_USER` principal (`PERMISSION_DENIED` for service principals). Always targets the principal's id; `user_id` in the request body is ignored, except that a caller with a forced change naming another user is `PERMISSION_DENIED` (`internal/rpc/auth.go:99`). Verifies the old password; during a forced change the new password must differ from the old one (`INVALID_ARGUMENT`, `internal/identity/auth.go:307`). The new hash, the revocation of every other non-revoked session and one `SessionRevoked` outbox row per revoked session commit in one transaction (user row `FOR UPDATE`); the caller's session (`x-principal-sid`) stays, so a forced-change refresh keeps working, and without a session id every session is revoked. A wrong old password revokes nothing. |
| `AuthService.RequestPasswordReset` | No principal check. Returns `expires_at` (15 min TTL on the service clock, SHA-256 hash stored); the raw reset token is returned in the response only when `PASSWORD_RESET_EXPOSE_TOKEN=true` (dev/e2e; startup refuses it when `ENV=prod`). An unknown username answers success with `expires_at` now plus 15 min and an empty `reset_token` (also with exposure on), creates no row and logs nothing; a lookup error other than not-found is returned as an error. |
| `AuthService.ResetPassword` | No principal check. Token must exist, be unused and unexpired (inclusive at `expires_at`, service clock). The new password is hashed first (a short password never burns the token), then one transaction locks the user, claims the token with `UPDATE ... WHERE NOT used AND expires_at >= now RETURNING`, sets the hash, marks the user's other unused reset tokens used and revokes every session with one `SessionRevoked` row each. Of concurrent calls with one token exactly one wins; a failure rolls the claim back. With no row claimed a follow-up read keeps `already used`, `expired` and unknown token distinct. |
| `AuthService.RefreshSession` | No principal check; the refresh token is the credential. Rotates the refresh token: the successor is an HMAC-SHA256 of the presented token under `REFRESH_TOKEN_HMAC_SECRET`, so a replay within 60 s of the rotation returns the same successor (a client that lost the response recovers). The successor is left empty when its hash is not the live one, for example after a key change. A later replay is reuse and revokes the session, and so does any older token of that session at any time, with one `SessionRevoked` (`internal/identity/refresh.go`, `internal/store/session.go`). `PERMISSION_DENIED` for a `SUSPENDED` or `BANNED` account. |
| `AuthService.CreateHandoffCode` | `RequireUser` plus the caller's session id from `x-principal-sid` (`UNAUTHENTICATED` without one). Target app `HANDOFF_APP_BUYER` or `HANDOFF_APP_SELLER` (unspecified or unknown is `INVALID_ARGUMENT`); the account must be `ACTIVE` (`PERMISSION_DENIED` otherwise). Mints a 43-character base64url code, stores only its SHA-256 hash bound to the user, the source session and the target app, TTL 60 s, at most 10 live codes per user (`RESOURCE_EXHAUSTED` above). Writes an `auth.handoff_mint` audit event in the same transaction (fails closed) (`internal/identity/handoff.go:57`). |
| `AuthService.PeekHandoffCode` | No principal check; the code is the credential. Returns the username and expiry without consuming the code. Any unknown, expired, redeemed or wrong-target code, an inactive account or a revoked source session is the same `UNAUTHENTICATED` (`internal/identity/handoff.go:197`). |
| `AuthService.RedeemHandoffCode` | No principal check. Consumes the code once (same checks and the same single `UNAUTHENTICATED` as Peek), writes an `auth.handoff_redeem` audit event (fails closed) and issues a new session, token and refresh token for the target app (`internal/identity/handoff.go:161`). |
| `AuthService.BecomeSeller` | `RequireUser` plus a live, unrevoked session from `x-principal-sid` (`UNAUTHENTICATED` otherwise). `terms_version` must equal the first `SELLER_TERMS_VERSIONS` entry (`INVALID_ARGUMENT` otherwise); a non-`ACTIVE` account is `PERMISSION_DENIED`. Adds the `seller` role, stores `seller_terms_version` and `seller_terms_accepted_at`, writes a `UserRoleGranted` outbox row and, before commit, an `auth.become_seller` audit event (metadata `terms_version`, `result=granted`) in one transaction; when team-audit is down it fails `UNAVAILABLE` with `ErrorInfo{identity.platform, AUDIT_UNAVAILABLE}` and nothing is written. A user who is already a seller gets a token with no change, no event and no audit entry. Returns a re-signed access token on the same session, no refresh token (`internal/identity/become_seller.go:47`). |
| `AuthService.Register` (legal versions) | `terms_version` must equal the first `LEGAL_TERMS_VERSIONS` entry and `privacy_version` the first `PRIVACY_POLICY_VERSIONS` entry (`INVALID_ARGUMENT` naming the field otherwise); the user row and two `consents` rows (`TERMS`, `PRIVACY_POLICY`, source `register`) commit in one transaction (`internal/identity/auth.go`). |
| `AuthService.Login`, `RefreshSession` (deleted account) | A `deleted` account gets the same `UNAUTHENTICATED` as wrong credentials; a refresh revokes the session and fails (`internal/identity/auth.go`, `internal/identity/refresh.go`). |
| `PrivacyService.RecordConsent` | `RequireUser`. 1-6 records, one per purpose, `version` 1-32 chars, `source` one of `banner`, `register`, `account`, `seller_onboarding`. `TERMS` and `PRIVACY_POLICY` must be granted at the current (first) configured version, `SELLER_TERMS` at any `SELLER_TERMS_VERSIONS` entry; any violation is `INVALID_ARGUMENT`. Appends rows to `consents` (`internal/rpc/privacy.go:62`). |
| `PrivacyService.ListMyConsents` | `RequireUser`; the caller's consent rows, newest first, page size default 20, max 100; a bad cursor is `INVALID_ARGUMENT` (`internal/rpc/privacy.go:112`). |
| `PrivacyService.RequestAccountDeletion` | `RequireUser`; `password` required (`INVALID_ARGUMENT`), wrong password `PERMISSION_DENIED`. Asks team-order `GetUserObligations` and team-payment `GetPayoutObligations`; open orders, open returns, a wallet balance or pending payouts are `FAILED_PRECONDITION` naming the categories, an unreachable upstream is `UNAVAILABLE`. Sets `users.deletion_requested_at` and `erase_after` (now + `ACCOUNT_DELETION_CANCEL_WINDOW`) and revokes every session except the one in `x-principal-sid` (forwarded by the gateway, `team-gateway/internal/edge/privacy.go:76`); an admin caller is audited first as `account.deletion_request` (`internal/rpc/privacy.go:161`, `internal/identity/account_deletion.go`). |
| `PrivacyService.CancelAccountDeletion` | `RequireUser`; clears a pending deletion, `FAILED_PRECONDITION` when none is pending; admin callers audited as `account.deletion_cancel` (`internal/rpc/privacy.go:199`). |
| `PrivacyService.GetAccountDeletionStatus` | `RequireUser`; returns `pending` and `erase_after` (`internal/rpc/privacy.go:222`). |
| `PrivacyService.ExportMyData` | `RequireUser`; returns a JSON document (account, addresses, sessions, login history, consents) as bytes; login history then sessions are halved and flagged `truncated` while it exceeds the size cap; DB network errors are `UNAVAILABLE` (`internal/rpc/export.go:147`). |
| `AddressService.List/Create/Update/Delete/SetDefault` | `RequirePrincipal`; every query is scoped to the caller's id. |
| `SessionService.ListSessions`, `ListLoginHistory` | `RequirePrincipal`; scoped to the caller. History page size default 20, max 100, cursor is a numeric offset. |
| `SessionService.RevokeSession` | `RequirePrincipal`; only the caller's own session (`NOT_FOUND` otherwise). Writes a `SessionRevoked` outbox row in the same transaction. |
| `PublicProfileService.GetPublicProfiles` | Service principal (`PRINCIPAL_TYPE_SERVICE`) with scope `identity.read` only; otherwise `PERMISSION_DENIED`. Max 100 ids (`InvalidArgument` above). Returns `{user_id, display_name}` where display name is the username. |
| `AccountAdminService.ListUsers` | Scope `admin` (`PERMISSION_DENIED` otherwise); username prefix or exact id, optional status filter. |
| `AccountAdminService.SetUserStatus` | Scope `admin`. Writes a `user.set_status` audit entry to team-audit first (fails `UNAVAILABLE` with no change if it is down). Refuses the caller's own id or another admin (`FAILED_PRECONDITION`). Moving to `RESTRICTED`, `SUSPENDED` or `BANNED` revokes all of the user's sessions. |
| `AccountAdminService.CreateLabeler` | Scope `admin` (`PERMISSION_DENIED` otherwise). Username must match `^[a-z0-9._-]{3,64}$` (`INVALID_ARGUMENT`); a taken username is `ALREADY_EXISTS`. Generates a one-time password (16 random bytes, base64url, 22 chars) returned once in the response and stored only as a bcrypt hash; creates the user with role `labeler` only and `must_change_password=true`, no consent rows and no `UserRegistered` event. Writes a `labeler.create` audit entry (metadata `role=labeler`) first and fails `UNAVAILABLE` with no user created if team-audit is down (`internal/identity/create_labeler.go:20`, `internal/rpc/accountadmin.go:144`). |
| `ConsentLookupService.GetUserConsent` | Service principal with scope `consent.read` (`PERMISSION_DENIED` for user principals or a service without it). Unspecified purpose or empty `user_id` is `INVALID_ARGUMENT`. Returns `granted` of the newest `consents` row for that user and purpose (ties by highest row id); no row, an unknown or a deleted user is `false` (`internal/rpc/consent_lookup.go:35`, `internal/store/consents.go:123`). |
| Forced password change | Every unary RPC on the registered identity services except `AuthService.ChangePassword` is `PERMISSION_DENIED` ("password change required") for a user principal with no scopes whose account has `must_change_password` set (`internal/rpc/register.go:48`, `internal/rpc/auth.go:177`). |
| `grpc.health.v1.Health` | Open. |
| `ServerReflection` | Registered when `GRPC_REFLECTION_ENABLED=true`. |

HTTP on `JWKS_HTTP_PORT` (default `50063`): `GET /.well-known/jwks.json`, unauthenticated, serves the
signer's single public key (`kid` = `JWT_KID`), `Cache-Control: public, max-age=300`.

Role to scopes (`internal/authz/scopes.go`):

| Role | Scopes |
|---|---|
| `buyer` | `listing.read`, `search:read`, `search:write`, `engagement:read`, `engagement:write`, `recommendations:read`, `ai:use` |
| `seller` | buyer scopes plus `listing.write` |
| `admin` | seller scopes plus `admin`, `order.admin`, `promotion.admin`, `eval.label`, `eval.admin` |
| `labeler` | `eval.label` only |

Token claims (`internal/token/jwt.go`): RS256, header `kid`; `sub`, `name`, `typ` (`user`), `scopes`,
`sid` (session id, omitted if no session), `status` (`restricted` only, omitted otherwise; the seller app reads it), `iat`, `exp` (`JWT_TTL_SECONDS`). `identity.read` is not in
any role, so no user token can carry it, and nothing in this service mints service tokens. The service-only
scopes per service principal are pinned in `internal/authz/service_principals.go:5`: `service-team-notification` `identity.read`,
`service-team-eval` `consent.read`, `service-team-ai` `features.read`, `eval.run`.

Upstream: team-audit `AuditService.WriteAuditEvent` (`UPSTREAM_AUDIT_ADDR`), used by `SetUserStatus`, `CreateHandoffCode`, `RedeemHandoffCode`, the first `BecomeSeller` grant and admin account-deletion requests. team-order `GetUserObligations` (`UPSTREAM_ORDER_ADDR`) and team-payment `GetPayoutObligations` (`UPSTREAM_PAYMENT_ADDR`) gate `RequestAccountDeletion` (`internal/upstream/obligations.go`). Vendored contracts only: `platform.common.v1.Principal`,
`platform.events.v1.EventEnvelope`, `platform.identity.v1.*`.

## Events

| Direction | Topic | Type | Key |
|---|---|---|---|
| Produces | `identity.events` (`IDENTITY_EVENTS_TOPIC`) | `platform.identity.v1.SessionRevoked` in an `EventEnvelope` | user id |
| Produces | `identity.events` | `platform.identity.v1.UserStatusChanged` in an `EventEnvelope` (on every `SetUserStatus` call) | user id |
| Produces | `identity.events` | `platform.identity.v1.UserRoleGranted` in an `EventEnvelope` (when `BecomeSeller` adds the `seller` role; `internal/events/publisher.go:97`) | user id |
| Produces | `identity.events` | `platform.identity.v1.UserRegistered` in an `EventEnvelope` (one per successful `Register`, same transaction as the user row; payload `user_id`, `referral_code` (empty when none), `registered_at`; the seed admin emits none; relay logs hash `referral_code`) | user id |
| Produces | `identity.events` | `platform.identity.v1.UserErased` in an `EventEnvelope` (one per account the erasure sweeper erases, same transaction; payload `user_id`, `roles`, `erased_at`; internal only; `internal/identity/erasure_sweeper.go:18`) | user id |
| Consumes | none | | |

`RevokeSession` inserts the outbox row in the same transaction as `sessions.revoked = true`. So do `ChangePassword`, `ResetPassword`, `RequestAccountDeletion` (every session except the caller's) and account erasure (every non-revoked session, enqueued before `UserErased`); already revoked sessions are not announced again. The
SDK outbox relayer (`pkg/outbox`) always runs and publishes pending rows to `IDENTITY_EVENTS_TOPIC`
keyed by the user id, with `event-id`, `event-type`, `x-request-id` and `traceparent` headers. A broker
outage never parks a row: transient failures retry without a limit and only a permanent record error
parks one. Published rows older than 7 days (`OUTBOX_PURGE_RETENTION`, checked every
`OUTBOX_PURGE_INTERVAL`) are purged; pending and failed rows are never purged. The envelope carries an expiry of session creation time plus `JWT_TTL_SECONDS`, which is how
the gateway knows how long to deny that session's token.

## Data

Database `identity_db`. Migrations in `internal/store/migrations/` (golang-migrate, up/down pairs):

| Migration | Tables |
|---|---|
| `0001_users` | `users` (id, username unique, password_hash, roles[], created_at) |
| `0002_addresses` | `user_addresses` |
| `0003_password_reset_tokens` | `password_reset_tokens` (PK = SHA-256 token hash) |
| `0004_sessions` | `sessions`, `login_history` |
| `0005_identity_outbox_events` | `identity_outbox_events` (claimed with `FOR UPDATE SKIP LOCKED`) |
| `0006_session_refresh` | adds `sessions.refresh_hash`, `prev_refresh_hash`, `refresh_expires_at`, `rotated_at` |
| `0007_user_status` | adds `users.status` (`active`, `restricted`, `suspended`, `banned`), `status_reason`, `status_until`, `status_changed_at` |
| `0008`-`0019` | session `revoked_at` and the outbox `seq` migration and requeue (see deploy order below) |
| `0020_handoff_codes` | `handoff_codes` (PK = SHA-256 code hash, user id, source session id, target app, expiry, `redeemed_at`) |
| `0021_seller_terms` | adds `users.seller_terms_version`, `seller_terms_accepted_at` |
| `0022_consents` | `consents` (user id, purpose, granted, version, source, `recorded_at`), append-only |
| `0023_account_deletion` | adds `users.deletion_requested_at`, `erase_after`; status `deleted` allowed |
| `0024_must_change_password` | adds `users.must_change_password` (default `false`; set only by `CreateLabeler`) |
| `0025_used_refresh_tokens` | `session_used_refresh_tokens` (PK = SHA-256 token hash, session id, `used_at`): refresh tokens two or more rotations old, deleted with their session |

Retention: `sessions` and `login_history` rows are purged by a background sweeper once older than
`SESSION_RETENTION` (default 30d) and `LOGIN_HISTORY_RETENTION` (default 180d), in batches every
`SESSION_SWEEP_INTERVAL`; the used refresh token hashes of a session go with it (`ON DELETE CASCADE`). Invalid (zero, negative, unparseable) values stop startup.

Account erasure: every `ACCOUNT_ERASURE_SWEEP_INTERVAL` the erasure sweeper takes users whose `erase_after` has passed, deletes their `user_addresses`, `sessions`, `login_history`, `handoff_codes` and `password_reset_tokens` rows, blanks the password hash and roles, sets status `deleted` and enqueues `UserErased`, one transaction per user (`internal/store/account_deletion.go:119`). `consents` rows are kept. Before each erasure the sweeper asks the same order and payment obligation sources as `RequestAccountDeletion` (open orders, open returns, wallet balance, pending payouts); an account with a blocker, or whose source is unreachable, is skipped for that tick with its request untouched and re-checked on every later tick (no cap, no auto-cancel). The tick lists due accounts in keyset pages (`erase_after`, id) so blocked accounts never starve others, and logs only the count (`accounts_deferred`). `EraseOne` re-locks the row `FOR UPDATE SKIP LOCKED` and re-checks it is still due; the check-to-erase window stays open.

All user-owned tables reference `users(id)` with `ON DELETE CASCADE`. Migrations are never run by the
service at boot. Run `server migrate up` (the `team-identity-migrate` job in the root compose does
this) before the service starts; standalone use `make migrate UNIT=team-identity`. A dirty `schema_migrations` state
fails the subcommand and needs manual repair.

Deploy order: `REFRESH_TOKEN_HMAC_SECRET` must be in `team-identity-env` first (on an existing cluster `vault-config` syncs before
this service, `platform-gitops/docs/runbooks/refresh-token-key-rollout.md`), then run `migrate up`, then roll out the service. Migration `0019` requeues outbox rows
that earlier versions parked as `failed`. To requeue parked rows again by hand:

```sql
UPDATE identity_outbox_events SET status='pending', attempts=0, available_at=now(), locked_until=NULL, error=NULL WHERE status='failed';
```

## Configuration

Read by `internal/config/config.go`. `make check-env UNIT=team-identity` (part of `make check UNIT=team-identity`) fails if `.env.example`
drifts from the config structs. The service has no enable flags: Postgres, Kafka, the outbox relayer
and the session sweeper are always on.

| Variable | Default | Notes |
|---|---|---|
| `ENV` | required | `local`, `test`, `staging` or `production` |
| `LOG_LEVEL` | `info` | |
| `LOG_JSON` | `true` | |
| `GRPC_HOST` | `0.0.0.0` | Also the bind host for JWKS |
| `GRPC_PORT` | required | Compose uses `50053` |
| `GRPC_REFLECTION_ENABLED` | `false` | Set `GRPC_REFLECTION_ENABLED=true` to serve reflection; accepted only when `ENV` is `local` or `test` |
| `SHUTDOWN_GRACE` | `10s` | |
| `SHUTDOWN_DRAIN_DELAY` | `0s` | Wait after health reports NOT_SERVING, before gRPC stops |
| `DATABASE_URL` | empty | Required |
| `DB_MAX_CONNS` | `10` | |
| `KAFKA_BROKERS` | empty | Comma-separated |
| `IDENTITY_EVENTS_TOPIC` | `identity.events` | |
| `OUTBOX_POLL_INTERVAL` | `1s` | Go duration |
| `OUTBOX_BATCH_SIZE` | `100` | |
| `OUTBOX_CLAIM_LOCK` | `60s` | |
| `OUTBOX_PURGE_RETENTION` | `168h` | Published rows older than this (7 days) are purged; must be > 0 |
| `OUTBOX_PURGE_INTERVAL` | `1h` | Must be > 0 |
| `SESSION_RETENTION` | `720h` | Go duration, must be > 0; sessions older than this are purged |
| `LOGIN_HISTORY_RETENTION` | `4320h` | Go duration, must be > 0; login_history rows older than this are purged |
| `SESSION_SWEEP_INTERVAL` | `1h` | Go duration, must be > 0 |
| `SESSION_SWEEP_BATCH_SIZE` | `500` | Rows deleted per batch, must be > 0 |
| `JWT_PRIVATE_KEY` | empty | Required. PEM RSA key (PKCS#1 or PKCS#8); literal `\n` and surrounding quotes are accepted |
| `JWT_KID` | empty | Required |
| `JWKS_HTTP_PORT` | `50063` | |
| `JWT_TTL_SECONDS` | `3600` | Must be > 0 |
| `REFRESH_TOKEN_HMAC_SECRET` | empty | Required, >= 32 characters. Key that derives the next refresh token from the presented one. The committed development value is refused when `ENV` is staging or production. Changing it logs nobody out; only a replay in progress gets an empty `refresh_token`. Vault: `svc/team-identity/config` |
| `SEED_ADMIN_ENABLED` | `false` | Opt-in first admin |
| `SEED_ADMIN_USERNAME` | `admin` | |
| `SEED_ADMIN_PASSWORD` | empty | Required, >= 12 chars, when seeding is enabled |
| `SELLER_TERMS_VERSIONS` | empty | Required. Comma-separated seller terms versions (`.env.example` and compose set `2026-11-02`); the first entry is current and is the only value `BecomeSeller` accepts, compared byte for byte; older entries are kept for record only. Startup fails when empty |
| `HANDOFF_TTL_OVERRIDE` | empty | Go duration; accepted only when `ENV=test`, negative is refused (`internal/config/config.go:137`). When set, `internal/app/app.go:135` passes it to `WithHandoffTTL`; unset keeps the 60 s TTL |
| `PASSWORD_RESET_EXPOSE_TOKEN` | `false` | Return the raw reset token from `RequestPasswordReset`. Dev/e2e only; config load fails when `ENV=prod` |
| `LEGAL_TERMS_VERSIONS` | empty | Required. Comma-separated; the first entry is the current terms version `Register` and `RecordConsent` accept (`.env.example`: `2026-11`) |
| `PRIVACY_POLICY_VERSIONS` | empty | Required. Same shape for the privacy policy |
| `ACCOUNT_DELETION_CANCEL_WINDOW` | `48h` | Must be > 0; time between a deletion request and erasure |
| `ACCOUNT_ERASURE_SWEEP_INTERVAL` | `1h` | Must be > 0 |
| `UPSTREAM_ORDER_ADDR` | empty | Required. team-order gRPC address (obligation check) |
| `UPSTREAM_PAYMENT_ADDR` | empty | Required. team-payment gRPC address (obligation check) |
| `UPSTREAM_AUDIT_ADDR` | empty | Required. team-audit gRPC address; user-status changes, hand-off mint and redeem and a first seller grant fail closed when it is down |
| `LOG_KEY_FP_SECRET` | empty | |
| `OTEL_ENABLED` | `false` | |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | empty | `.env.example` sets `http://localhost:4317` |
| `OTEL_SERVICE_NAME` | empty | |

Admin seed: with `SEED_ADMIN_ENABLED=true` the user is created only if absent and an existing
password is never overwritten. A missing or short password aborts startup. A seeding failure after
that (for example a DB error) is only logged as a warning. The local compose stack enables it with a
dev password; deployment manifests must not (platform-gitops has a check). Older databases may still
hold an `admin` / `admin123` row from earlier versions that seeded unconditionally: delete or
rotate it (`users.password_hash` is bcrypt). Tokens already issued stay valid until they expire.

## Run locally

Whole stack (service, migrate job, redpanda, shared Postgres), from the repo root:

```bash
docker compose up -d --build team-identity
```

Compose wires `KAFKA_BROKERS`, `JWKS_HTTP_PORT=50063`, a dev signing key and `SEED_ADMIN_*`.
The shared `postgres` container serves `identity_db` in-network as `postgres:5432`.

Standalone, from the repository root with the shared Postgres on `:5432` (`make` does not load the file, export its variables first):

```bash
docker compose up -d postgres redpanda
cp team-identity/.env.example team-identity/.env     # then set JWT_PRIVATE_KEY, see below
make proto UNIT=team-identity               # generated/ is gitignored
make migrate UNIT=team-identity             # runs `server migrate up`
make run UNIT=team-identity
```

`.env.example` ships `JWT_PRIVATE_KEY=dev-rsa-private-key-pem-change-me`, which is not a PEM and
makes startup fail. Generate a key with `openssl genrsa 2048` and put it in `.env` as one line with
`\n` escapes.

Smoke checks:

```bash
grpcurl -plaintext localhost:50053 grpc.health.v1.Health/Check
curl -i http://localhost:50063/.well-known/jwks.json
grpcurl -plaintext -d '{"username":"seller_dan","password":"SecurePassword123","role":"seller"}' \
  localhost:50053 platform.identity.v1.AuthService/Register
```

## Build, test and lint

| Command | What it does |
|---|---|
| `make proto UNIT=team-identity` | `buf generate` from `platform-core/packages/proto` into `generated/` (needs `buf`; the plugins are remote on buf.build) |
| `make check UNIT=team-identity` | The merge gate: `check-env`, format, lint (shared `.golangci.yml`), `go vet ./...`, `go test ./...` |
| `make check-env UNIT=team-identity` | `TestEnvExampleInSync` only |
| `make test UNIT=team-identity` | `go test ./...` |

Postgres-backed tests start a throwaway container through the SDK `testkit` and need docker. Treat
`make check UNIT=team-identity` as the gate.

## Spec and verification

`FEATURES.yaml` (492 features: 69 `automated`, 423 `not-testable`; login, register, password reset, addresses, logout, the RS256/JWKS
set including key rotation, session revocation/device+IP, SSO hand-off and seller onboarding) maps each feature to its platform-e2e
scenario in `covered_by`. Verify with `make -C platform-e2e features-check`, and for an OpenSpec
change `make -C platform-e2e spec-check CHANGE=<id>`. Changes go through OpenSpec
(`openspec/changes/<id>` at the repo root): propose, update `FEATURES.yaml`, add the e2e scenario,
then implement, per the root README's ASDLC. `PublicProfileService` has no `FEATURES.yaml` entry.

## Gotchas

- `generated/` is gitignored; run `make proto UNIT=team-identity` before building or testing.
- The contract is `platform-core/packages/proto` (ADR-0021). Change it there and regenerate. A package this unit starts to use
  also goes in the `paths` of `buf.gen.yaml` and `buf.gen.local.yaml`.
- The Dockerfile sets `GRPC_PORT=50053` and `EXPOSE`s only `50053`, not the JWKS port. Compose does
  not depend on `EXPOSE`.
- `RevokeSession` only records and relays an event. Enforcement happens at the gateway, which must
  consume `identity.events`; the refresh path also rejects revoked sessions (`NOT revoked` in the lookup), but nothing else reads `sessions.revoked` to gate requests.
- With Kafka unreachable, outbox rows stay pending and are relayed once the broker is back; login and readiness are unaffected.
- Health: `liveness` always serves while the process is up; the empty service name follows Postgres and drops to NOT_SERVING first on shutdown. An unknown service name returns `NOT_FOUND`.
- JWKS publishes exactly one key (the signer's). `BuildJWKS` accepts several, but `internal/app` passes one,
  so rotation means redeploying with a new `JWT_KID` and key.
- In-memory repositories exist for tests only; the server always uses Postgres.

## Known gaps

- `sessions.last_seen` is set at creation; refresh rotation also updates the session ip, device and last_seen from the request client context. An empty client context on refresh keeps the stored ip and device unchanged; no other call updates last_seen.
- Identity trusts `x-principal-*` metadata without verification (ADR-0010 interim: NetworkPolicy only).
  Anything that can reach `:50053` directly can impersonate any principal.
- There is no out-of-band delivery (email/SMS) of the reset token, so with the default
  `PASSWORD_RESET_EXPOSE_TOKEN=false` a caller of `RequestPasswordReset` never receives it. With it
  `true` (dev/e2e) the RPC allows takeover of any account by username.
- `Register` conflicts (`ALREADY_EXISTS`) still allow username enumeration; unknown usernames at `Login` and `RequestPasswordReset` no longer do (a residual timing gap remains for reset: no insert). There is no account lockout.
- Display name is the username; there is no separate profile field.

## Links

- Root rules: [`../AGENTS.md`](../AGENTS.md)
- ADRs in `../platform-core/docs/ADR/`: `0002-async-broker.md`, `0003-auth-model.md`,
  `0006-rs256-jwks-auth.md`, `0010-service-zero-trust.md`

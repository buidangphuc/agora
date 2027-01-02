# identity

Go gRPC service that owns the **identity bounded context**: users and bcrypt credentials, RS256
token issuance, the JWKS endpoint, role-to-scope resolution, shipping addresses, sessions and
password reset. It is the sole token issuer (ADR-0003, ADR-0006): it holds the RSA private key and
publishes only the public key; `gateway` verifies tokens against the JWKS. It owns `identity_db`
(Rule 3: no other service connects to it). Status: deployed in the local compose stack, port `:50053`
(gRPC) and `:50063` (HTTP JWKS).

## Contract

gRPC on `GRPC_PORT` (required; compose and the chart set `50053`). Authorization is enforced in handlers only through
the SDK `auth` package (`RequireUser`, `RequireService`, `RequireScopes`), which reads the gateway-forwarded `x-principal-id` /
`x-principal-type` / `x-principal-scopes` metadata and rejects missing or anonymous principals
with `UNAUTHENTICATED`. Scope gating for the public RPCs is the gateway's job; this service does
not check scopes except in `GetPublicProfiles` (`identity.read`), `AccountAdminService` (`user.view`, `user.set_status`, `staff.manage`, `insight.view`), `StaffService` (`staff.manage`) and
`ConsentLookupService` (`consent.read`) and `AccountMailService` (`identity.mail`).

| Service / RPC | Rule in this service |
|---|---|
| `AuthService.Register` | No principal check. Role `seller` or `buyer`; anything else (including `admin` and `labeler`) becomes `buyer`. `phone` is required: a Vietnamese mobile number in any spelling, stored as `+84` and 9 digits (`PHONE_INVALID`; a taken number is `ALREADY_EXISTS` with `PHONE_TAKEN`). `display_name` is optional. Password 4 characters to 72 bytes. Creates a session and returns a token with `sid`. |
| `AuthService.Login` | No principal check. `identifier` is a phone number or a confirmed email address, compared without case (`internal/identity/login_id.go`). Creates a session, returns token. Wrong credentials: `UNAUTHENTICATED`; an unknown or unconfirmed identifier, a text that is neither, or an account whose stored hash is empty (erased), first runs one bcrypt compare against a fixed dummy hash so it costs the same as a wrong password and returns the same error (`internal/identity/auth.go`). Five failures of one identifier within 15 minutes of each other start a back-off of 1 s that doubles to 30 s: `RESOURCE_EXHAUSTED` with `LOGIN_BACKOFF`, before any password compare and the same for unknown identifiers (`internal/identity/login_backoff.go`). An address (`x-client-ip`) with a successful login of the account in the last 30 days skips it; a login or a password reset clears it. For an account with `users.must_change_password` the result has `must_change_password=true` and the token carries no scopes; `RefreshSession` keeps both until the password is changed (`issue` in `internal/identity/auth.go`, `RefreshSession` in `internal/identity/refresh.go`). |
| `AuthService.Register` | Public. Optional `referral_code`: trimmed, kept (case preserved) only when it matches `^[A-Za-z0-9_-]{1,32}$`, otherwise dropped, never rejected; the response is identical for valid, unknown and malformed codes. The user row and a `UserRegistered` outbox row commit in one transaction; a duplicate phone number writes no event (`internal/identity/auth.go`). |
| `AuthService.GetMyAccount` | `RequireUser` (`UNAUTHENTICATED` anonymous, `PERMISSION_DENIED` service principal). No request fields; returns `{user_id, created_at, email, email_verified, pending_email}` of the verified principal only; `NOT_FOUND` when the row is missing. |
| `AuthService.Register` (email) | Optional `email`, checked and normalised by `NormalizeEmail` (`INVALID_ARGUMENT` with the reason `EMAIL_INVALID`): at most 254 ASCII characters, domain in lower case. It is stored as `pending_email`; the mail row and the `AccountMailRequested` outbox row commit with the user (`internal/identity/account_email.go`). |
| `AuthService.SetMyEmail` | `RequireUser`; needs the current password (`PERMISSION_DENIED` with the reason `CURRENT_PASSWORD_WRONG` when wrong), which is checked again under the user row lock. Stores `pending_email`, disables the earlier links and requests a mail in one transaction; the confirmed address stays until the new one is confirmed. At most one mail per 60 s and 3 per hour (`RESOURCE_EXHAUSTED`), counted from `account_mails`, the one of the registration included. |
| `AuthService.ResendEmailVerification` | `RequireUser`; a new link for the pending address under the same cap; `FAILED_PRECONDITION` without one. |
| `AuthService.ConfirmEmail` | No principal check; the link token is the credential (24 h, single use, SHA-256 hash stored). Unknown, used, expired and replaced links get one `INVALID_ARGUMENT`. Moves `pending_email` to `email` and ends the unused reset tokens of the user. |
| `AccountMailService.IssueAccountMail` | Service principal `service-notification` with scope `identity.mail` only. Mints the link token of a mail (replacing an earlier one) and returns it with the address: the pending one for `VERIFY_EMAIL`, the confirmed one for `RESET_PASSWORD`, whose hash goes to `password_reset_tokens` with the expiry of the mail; `FAILED_PRECONDITION` when the mail is not deliverable any more. Not routed at the gateway. |
| `AuthService.ChangePassword` | `RequireUser` (`PERMISSION_DENIED` for service principals). Always targets the principal's id; `user_id` in the request body is ignored, except that a caller with a forced change naming another user is `PERMISSION_DENIED` (`ChangePassword` in `internal/rpc/auth.go`). Verifies the old password; during a forced change the new password must differ from the old one (`INVALID_ARGUMENT`, `ChangePassword` in `internal/identity/auth.go`). The new hash, the revocation of every other non-revoked session and one `SessionRevoked` outbox row per revoked session commit in one transaction (user row `FOR UPDATE`); the caller's session (`x-principal-sid`) stays, so a forced-change refresh keeps working, and without a session id every session is revoked. The same transaction ends the unused reset tokens and the reset mails that have no link yet. A wrong old password revokes nothing. The checked hash is compared again under the user row lock, so a password replaced during the call is a wrong old password (`PERMISSION_DENIED` with the reason `CURRENT_PASSWORD_WRONG`). |
| `AuthService.RequestPasswordReset` | No principal check. Answers an empty message before any lookup, the same for every identifier (phone number or email address). `INVALID_ARGUMENT` for a blank identifier, one over 256 bytes or one with a NUL character; `RESOURCE_EXHAUSTED` for everybody while 1,000 requests wait. A worker (`internal/identity/password_reset.go`) then requests a mail for an account that is not deleted and has a confirmed address, at most 3 per hour, with a link that lives 15 min. It tries a database error 8 times, finishes the queue within 1.5 s at shutdown and logs only the number of dropped requests; a crash loses the queue. |
| `AuthService.ResetPassword` | No principal check. Token must exist, be unused and unexpired (inclusive at `expires_at`, service clock). The token is looked up before the new password is hashed, so a dead token costs no hash and a password under 4 characters or over 72 bytes (`INVALID_ARGUMENT`, the limit of bcrypt) never burns the token; then one transaction locks the user, claims the token with `UPDATE ... WHERE NOT used AND expires_at >= now RETURNING`, sets the hash, marks the user's other unused reset tokens used, disables the reset mails that have no link yet and revokes every session with one `SessionRevoked` row each. Of concurrent calls with one token exactly one wins; a failure rolls the claim back. With no row claimed a follow-up read keeps `already used`, `expired` and unknown token distinct. |
| `AuthService.RefreshSession` | No principal check; the refresh token is the credential. Rotates the refresh token: the successor is an HMAC-SHA256 of the presented token under `REFRESH_TOKEN_HMAC_SECRET`, so a replay within 60 s of the rotation returns the same successor (a client that lost the response recovers). The successor is left empty when its hash is not the live one, for example after a key change. A later replay is reuse and revokes the session, and so does any older token of that session at any time, with one `SessionRevoked` (`internal/identity/refresh.go`, `internal/store/session.go`). `PERMISSION_DENIED` for a `SUSPENDED` or `BANNED` account. |
| `AuthService.CreateHandoffCode` | `RequireUser` plus the caller's session id from `x-principal-sid` (`UNAUTHENTICATED` without one). Target app `HANDOFF_APP_BUYER` or `HANDOFF_APP_SELLER` (unspecified or unknown is `INVALID_ARGUMENT`); the account must be `ACTIVE` and not `staff` (`PERMISSION_DENIED` otherwise). Mints a 43-character base64url code, stores only its SHA-256 hash bound to the user, the source session and the target app, TTL 60 s, at most 10 live codes per user (`RESOURCE_EXHAUSTED` above). Writes an `auth.handoff_mint` audit event in the same transaction (fails closed) (`internal/identity/handoff.go:57`). |
| `AuthService.PeekHandoffCode` | No principal check; the code is the credential. Returns `account_label` (the display name, or the masked login) and the expiry without consuming the code. Any unknown, expired, redeemed or wrong-target code, an inactive account or a revoked source session is the same `UNAUTHENTICATED` (`internal/identity/handoff.go:197`). |
| `AuthService.RedeemHandoffCode` | No principal check. Consumes the code once (same checks and the same single `UNAUTHENTICATED` as Peek), writes an `auth.handoff_redeem` audit event (fails closed) and issues a new session, token and refresh token for the target app (`internal/identity/handoff.go:161`). |
| `AuthService.BecomeSeller` | `RequireUser` plus a live, unrevoked session from `x-principal-sid` (`UNAUTHENTICATED` otherwise). `terms_version` must equal the first `SELLER_TERMS_VERSIONS` entry (`INVALID_ARGUMENT` otherwise); a non-`ACTIVE` account or a `labeler` or `staff` account is `PERMISSION_DENIED`. Adds the `seller` role, stores `seller_terms_version` and `seller_terms_accepted_at` and writes, before commit, an `auth.become_seller` audit event (metadata `terms_version`, `result=granted`) in one transaction; when `audit` is down it fails `UNAVAILABLE` with `ErrorInfo{identity.platform, AUDIT_UNAVAILABLE}` and nothing is written. A user who is already a seller gets a token with no change and no audit entry. Returns a re-signed access token on the same session, no refresh token (`internal/identity/become_seller.go:47`). |
| `AuthService.Register` (legal versions) | `terms_version` must equal the first `LEGAL_TERMS_VERSIONS` entry and `privacy_version` the first `PRIVACY_POLICY_VERSIONS` entry (`INVALID_ARGUMENT` with the reason `TERMS_OUTDATED` or `PRIVACY_POLICY_OUTDATED` otherwise); the user row and two `consents` rows (`TERMS`, `PRIVACY_POLICY`, source `register`) commit in one transaction (`internal/identity/auth.go`). |
| `AuthService.Login`, `RefreshSession` (deleted account) | A `deleted` account gets the same `UNAUTHENTICATED` as wrong credentials; a refresh revokes the session and fails (`internal/identity/auth.go`, `internal/identity/refresh.go`). The session insert of `Login` and `RedeemHandoffCode` checks the status and the password hash again under the user row lock, so an erasure or a password change that commits during the call refuses it (`CreateSessionForPassword` in `internal/store/session.go`). The token takes its scopes and `status` claim from the status read there. |
| `PrivacyService.RecordConsent` | `RequireUser`. 1-6 records, one per purpose, `version` 1-32 chars, `source` one of `banner`, `register`, `account`, `seller_onboarding`. `TERMS` and `PRIVACY_POLICY` must be granted at the current (first) configured version, `SELLER_TERMS` at any `SELLER_TERMS_VERSIONS` entry; any violation is `INVALID_ARGUMENT`, an erased account is `NOT_FOUND`. Appends rows to `consents` (`internal/rpc/privacy.go:62`). |
| `PrivacyService.ListMyConsents` | `RequireUser`; the caller's consent rows, newest first, page size default 20, max 100; a bad cursor is `INVALID_ARGUMENT` (`internal/rpc/privacy.go:112`). |
| `PrivacyService.RequestAccountDeletion` | `RequireUser`; `password` required (`INVALID_ARGUMENT`), wrong password `PERMISSION_DENIED`, and so is a password replaced during the call (the hash is compared again under the user row lock). Asks `order` `GetUserObligations` and `payment` `GetPayoutObligations`; open orders, open returns, open refunds, a wallet balance, a wallet debt or pending payouts are `FAILED_PRECONDITION` with one reason each (`OPEN_ORDERS`, `OPEN_RETURNS`, `OPEN_REFUNDS`, `WALLET_BALANCE`, `WALLET_DEBT`, `PENDING_PAYOUTS`; `ErrorInfo` domain `identity`, `internal/rpc/errors.go`), an unreachable upstream is `UNAVAILABLE`. `WALLET_DEBT` ends when new sales cover the debt, or when staff with `wallet.adjust` book a repayment or a write-off in `payment`; a write-off waits until the seller has no open payout. A payout that is approved and not yet transferred counts as pending; one that failed is money in the wallet again. Sets `users.deletion_requested_at` and `erase_after` (now + `ACCOUNT_DELETION_CANCEL_WINDOW`) and revokes every session except the one in `x-principal-sid` (forwarded by the gateway, `edge/gateway/internal/edge/privacy.go:76`). An account with the role `staff` or `admin` is `FAILED_PRECONDITION`, decided under the user row lock, and nothing is stored or audited; cancelling a pending request of such an account is audited as `account.deletion_cancel` (`internal/rpc/privacy.go`, `internal/identity/account_deletion.go`). |
| `PrivacyService.CancelAccountDeletion` | `RequireUser`; clears a pending deletion, `FAILED_PRECONDITION` when none is pending; a staff or owner account (read from the row) is audited as `account.deletion_cancel` (`internal/rpc/privacy.go`). |
| `PrivacyService.GetAccountDeletionStatus` | `RequireUser`; returns `pending` and `erase_after` (`internal/rpc/privacy.go:222`). |
| `PrivacyService.ExportMyData` | `RequireUser`; returns a JSON document (account, addresses, sessions, login history, consents) as bytes; login history then sessions are halved and flagged `truncated` while it exceeds the size cap; DB network errors are `UNAVAILABLE` (`internal/rpc/export.go:147`). |
| `AddressService.List/Create/Update/Delete/SetDefault` | `RequireUser`; every query is scoped to the caller's id. `INVALID_ARGUMENT` for an unknown province and for a ward that is not in the province; the names in the answer come from `contracts/admin-units`. A change of the default address locks the user row, so a user has at most one default. An erased account is `NOT_FOUND`. |
| `SessionService.ListSessions`, `ListLoginHistory` | `RequireUser`; scoped to the caller. History page size default 20, max 100, cursor is a numeric offset. |
| `SessionService.RevokeSession` | `RequireUser`; only the caller's own session (`NOT_FOUND` otherwise). Writes a `SessionRevoked` outbox row in the same transaction. |
| `PublicProfileService.GetPublicProfiles` | Service principal (`PRINCIPAL_TYPE_SERVICE`) with scope `identity.read` only; otherwise `PERMISSION_DENIED`. Max 100 ids (`InvalidArgument` above). Returns `{user_id, display_name}` where the display name is empty when the user has none; never a phone number or an address. Held by `service-notification`, `service-engagement` and `service-chat`. |
| `AuthService.UpdateMyProfile` | `RequireUser`; sets the display name of the caller: 1 to 40 characters without control characters (`DISPLAY_NAME_INVALID`), empty removes it. The `name` claim follows at the next refresh. |
| `AccountAdminService.ListUsers` | User principal with the staff permission `user.view` (`PERMISSION_DENIED` otherwise, also for `admin` alone); exact id, phone number or confirmed address, or display name prefix, newest first, optional status filter (`USER_STATUS_DELETED` finds erased accounts). Rows carry the display name and a masked login, never the full number or address. |
| `AccountAdminService.GetAccountStats` | User principal with the staff permission `insight.view` (`PERMISSION_DENIED` otherwise). New accounts per week (Monday 00:00 in Vietnam, 12 weeks by default, at most 26) and the latest personalisation answers, counted in the database (`internal/store/account_stats.go`). Admins, labelers and staff never count; an erased account stays in the sign-ups only. |
| `AccountAdminService.SetUserStatus` | User principal with the staff permission `user.set_status`. `reason` is required and is one of `UserStatusReason` other than `EMPLOYMENT_ENDED` and `EMPLOYMENT_RESTORED` (`INVALID_ARGUMENT`). Login and refresh of a suspended or banned user answer `PERMISSION_DENIED` with the reason `ACCOUNT_LOCKED`. Writes a `user.set_status` audit entry to `audit` first (fails `UNAVAILABLE` with no change if it is down). Refuses the caller's own id, an account with the role `staff` or `admin` (decided again under the user row lock) or an erased account (`FAILED_PRECONDITION`; for an erased account with the `ErrorInfo` reason `USER_ERASED`, domain `identity.platform`). Moving to `RESTRICTED`, `SUSPENDED` or `BANNED` revokes all of the user's sessions. |
| `AccountAdminService.CreateLabeler` | User principal with the staff permission `staff.manage` (`PERMISSION_DENIED` otherwise). `identifier` is a phone number or an email address (`INVALID_ARGUMENT` otherwise); an address is stored as confirmed, because the admin vouches for it; a taken one is `ALREADY_EXISTS`. Generates a one-time password (16 random bytes, base64url, 22 chars) returned once in the response and stored only as a bcrypt hash; creates the user with role `labeler` only and `must_change_password=true`, no consent rows and no `UserRegistered` event. Writes a `labeler.create` audit entry (metadata `role=labeler`) first and fails `UNAVAILABLE` with no user created if `audit` is down (`internal/identity/create_labeler.go:20`, `internal/rpc/accountadmin.go:144`). |
| `StaffService.CreateStaff` | Scope `staff.manage`. `identifier` as in `CreateLabeler` (a taken one is `ALREADY_EXISTS`), `display_name` 1 to 100 characters, at most 20 groups (an unknown one is `INVALID_ARGUMENT`). Creates the account with role `staff` only, a one-time password returned once and `must_change_password=true`; account, memberships and the `staff.create` audit entry commit together (`internal/staff/service.go`, `internal/store/staff_pg.go`). |
| `StaffService.ListStaff`, `GetStaff` | Scope `staff.manage`. Accounts with role `staff` or `admin`, newest first: masked login, groups in use, status, last successful login, `is_owner`, `employment_ended`. `GetStaff` is `NOT_FOUND` for any other account. |
| `StaffService.SetStaffGroups` | Scope `staff.manage`. Replaces the groups of a staff account (at most 20; `NOT_FOUND` without the role `staff`, `INVALID_ARGUMENT` for an unknown or archived group, `FAILED_PRECONDITION` after `EndStaff`). A removed group revokes every session with one `SessionRevoked` each; an addition revokes none. Audit `staff.set_groups` (added and removed group ids) before commit. |
| `StaffService.CreateStaffGroup`, `ListStaffGroups` | Scope `staff.manage`. Name 1 to 60 characters (unique without case, else `ALREADY_EXISTS`), description at most 300, 1 to 50 permissions of `staffperm` that a group may hold, each with its `view` (`INVALID_ARGUMENT` otherwise). Audit `staff_group.create` before commit. So `wallet.adjust` needs `wallet.view`. No group gets it by a migration: only an owner has it until he gives it. The person who decides payouts should not hold it too while no second person is asked for. Nobody corrects the own wallet or decides about the own payout, so an owner who also sells needs another member with `payout.decide`. |
| `StaffService.UpdateStaffGroup`, `ArchiveStaffGroup` | Scope `staff.manage`. Same rules as creating; `NOT_FOUND` for an unknown or archived group. Taking a permission away or archiving revokes every session of the members. Audit `staff_group.update` or `staff_group.archive` (added and removed permissions, number of members) before commit. |
| `StaffService.EndStaff`, `RestoreStaff` | Scope `staff.manage`. Ending removes the memberships, sets `banned` with reason `employment_ended`, revokes sessions, voids open password mails and publishes `UserStatusChanged` in one transaction; `FAILED_PRECONDITION` for an owner or an ended person. Restoring needs an ended person and sets `active` (`employment_restored`), no group and a new one-time password. Audit `staff.end` (removed group ids) or `staff.restore` before commit. |
| `StaffService.ResetStaffPassword` | Scope `staff.manage`. New one-time password that must be changed, open password mails voided, every session revoked, login back-off cleared. `FAILED_PRECONDITION` for the caller and after `EndStaff`. Audit `staff.reset_password` before commit. |
| `StaffService.SetOwner` | Scope `staff.manage`. Adding needs an active `staff` account without pending deletion, `buyer` or `seller`. Taking back needs another active owner, leaves exactly `staff` and revokes every session (`FAILED_PRECONDITION` otherwise). All active owners and the target are locked by id. Audit `staff.set_owner` (`owner`) before commit. |
| `ConsentLookupService.GetUserConsent` | Service principal `service-eval` with scope `consent.read` (`PERMISSION_DENIED` for user principals, a service without the scope, or any other service id). Unspecified purpose or empty `user_id` is `INVALID_ARGUMENT`. Returns `granted` of the newest `consents` row for that user and purpose (ties by highest row id); no row, an unknown or a deleted user is `false` (`GetUserConsent` in `internal/rpc/consent_lookup.go`, `internal/store/consents.go:123`). |
| Forced password change | Every unary RPC on the registered identity services except `AuthService.ChangePassword` is `PERMISSION_DENIED` ("password change required") for a user principal with no scopes whose account has `must_change_password` set (`forcedChangeGuard` in `internal/rpc/register.go`, `denyForcedChange` in `internal/rpc/auth.go`). |
| `grpc.health.v1.Health` | Open. |
| `ServerReflection` | Registered when `GRPC_REFLECTION_ENABLED=true`. |
| `AddressService.CreateAddress`, `UpdateAddress` | `RequireUser`. `phone` follows the rule of the login, mobile numbers only, stored as `+84` (`PHONE_INVALID`); `recipient_name` at most 80 and `street` at most 200 characters, no control characters (`RECIPIENT_NAME_INVALID`, `STREET_INVALID`, metadata `limit`). |

Refusals for a state or a limit carry an `ErrorInfo` of the domain `identity`, one reason per cause, with `limit`, `min`, `max` or `retry_at` as metadata. The list is `contracts/testdata/refusal-reasons.json`.

HTTP on `JWKS_HTTP_PORT` (default `50063`): `GET /.well-known/jwks.json`, unauthenticated, serves the
signer's single public key (`kid` = `JWT_KID`), `Cache-Control: public, max-age=300`.

Role to scopes (`internal/authz/scopes.go`):

| Role | Scopes |
|---|---|
| `buyer` | `listing.read`, `shop.read`, `search:read`, `search:write`, `engagement:read`, `engagement:write`, `recommendations:read`, `ai:use` |
| `seller` | buyer scopes plus `listing.write`, `shop.write` |
| `admin` | seller scopes plus the whole staff catalogue (`packages/go/pkg/staffperm`); no role and no group gets the old scopes `admin`, `order.admin` or `promotion.admin` |
| `staff` | `listing.read`, `search:read`, `shop.read`; plus the permissions of the groups of the person |
| `labeler` | `eval.label` only |

Account status narrows the role scopes (`ScopesForUser`): any status other than `active` loses `listing.write` and `shop.write`, and a
`deleted` account gets no scopes. A status other than `active` also loses every permission of the staff catalogue.
A group permission that the catalogue does not know, or that only the owner holds, is left out.

Token claims (`internal/token/jwt.go`): RS256, header `kid`; `sub`, `name`, `typ` (`user`), `scopes`,
`sid` (session id, omitted if no session), `status` (`restricted` only, omitted otherwise; the seller app reads it), `iat`, `exp` (`JWT_TTL_SECONDS`; at most 15 minutes for the roles `staff` and `admin`). `identity.read` is not in
any role, so no user token can carry it, and nothing in this service mints service tokens. The service-only
scopes per service principal are pinned in `internal/authz/service_principals.go:5`: `service-notification` `identity.read` and `identity.mail`,
`service-eval` `consent.read`, `service-ai` `features.read`, `eval.run`.

Upstream: `audit` `AuditService.WriteAuditEvent` (`UPSTREAM_AUDIT_ADDR`), used by `SetUserStatus`, `CreateLabeler`, `CreateStaff`, `SetStaffGroups`, `CreateStaffGroup`, `CreateHandoffCode`, `RedeemHandoffCode`, the first `BecomeSeller` grant, the other `StaffService` changes and the cancel of a deletion request of a staff or owner account. `order` `GetUserObligations` (`UPSTREAM_ORDER_ADDR`) and `payment` `GetPayoutObligations` (`UPSTREAM_PAYMENT_ADDR`) gate `RequestAccountDeletion` and the erasure sweeper (`internal/upstream/obligations.go`), called as `service-identity` with `order.internal.read` and `payment.internal.read`. Shared contract types: `platform.common.v1.Principal`,
`platform.events.v1.EventEnvelope`, `platform.identity.v1.*`.

## Events

| Direction | Topic | Type | Key |
|---|---|---|---|
| Produces | `identity.events` (`IDENTITY_EVENTS_TOPIC`) | `platform.identity.v1.SessionRevoked` in an `EventEnvelope` | user id |
| Produces | `identity.events` | `platform.identity.v1.UserStatusChanged` in an `EventEnvelope` (on every `SetUserStatus`, `EndStaff` and `RestoreStaff` call, and with reason `suspension_expired` when an expired suspension is lifted at login, hand-off mint, hand-off redeem or by the session sweeper) | user id |
| Produces | `identity.events` | `platform.identity.v1.UserRegistered` in an `EventEnvelope` (one per successful `Register`, same transaction as the user row; payload `user_id`, `referral_code` (empty when none), `registered_at`; the seed admin emits none; relay logs hash `referral_code`) | user id |
| Produces | `identity.events` | `platform.identity.v1.UserErased` in an `EventEnvelope` (one per account the erasure sweeper erases, same transaction; payload `user_id`, `roles`, `erased_at`; internal only; `internal/identity/erasure_sweeper.go:18`) | user id |
| Produces | `identity.events` | `platform.identity.v1.AccountMailRequested` in an `EventEnvelope` (one per requested mail, same transaction as the `account_mails` row; payload `mail_id`, `purpose`; never an address or a token) | user id |
| Consumes | none | | |

`RevokeSession` inserts the outbox row in the same transaction as `sessions.revoked = true`. So do `ChangePassword`, `ResetPassword`, `SetStaffGroups` (when a group is taken away), `RequestAccountDeletion` (every session except the caller's) and account erasure (every non-revoked session, enqueued before `UserErased`); already revoked sessions are not announced again. The
SDK outbox relayer (`pkg/outbox`) always runs and publishes pending rows to `IDENTITY_EVENTS_TOPIC`
keyed by the user id, with `event-id`, `event-type`, `x-request-id` and `traceparent` headers. A broker
outage never parks a row: transient failures retry without a limit and only a permanent record error
parks one. Published rows older than 7 days (`OUTBOX_PURGE_RETENTION`, checked every
`OUTBOX_PURGE_INTERVAL`) are purged; pending and failed rows are never purged. The event carries an `expires_at` of the revocation time plus `JWT_TTL_SECONDS`, which is how
the gateway knows how long to deny that session's token.

## Data

Database `identity_db`, role `identity_app`, which reads and writes rows only. The migrations `0001_init` and `0002_staff_groups` in `contexts/identity/migrations/identity` (golang-migrate) create the schema:

| Table | Holds |
|---|---|
| `users` | id, `phone` (E.164, unique; empty for an admin or labeler with an address), `display_name`, `password_hash`, `roles[]`, `created_at`; `status` (`active`, `restricted`, `suspended`, `banned`, `deleted`), `status_reason`, `status_until`, `status_changed_at`; `seller_terms_version`, `seller_terms_accepted_at`; `deletion_requested_at`, `erase_after`; `must_change_password` (default `false`; set by `CreateLabeler` and `CreateStaff`); `email` with `email_verified_at` (the confirmed address, unique without case), `pending_email` |
| `login_throttle` | PK = HMAC of the normalised login under a key derived from `REFRESH_TOKEN_HMAC_SECRET`; `failures`, `last_failed_at`, `blocked_until` |
| `account_mails` | id, user id, purpose (`VERIFY_EMAIL`, `RESET_PASSWORD`), SHA-256 token hash (confirmation links only), `created_at`, `expires_at`, `used_at`; never an address. A disabled mail has no hash and `expires_at = created_at` |
| `user_addresses` | shipping address book; `province_code` and `ward_code` are the official codes of `contracts/admin-units` |
| `password_reset_tokens` | PK = SHA-256 token hash, user id, `mail_id` (unique: one token per reset mail), `expires_at`, `used` |
| `sessions` | device, IP, `refresh_hash`, `prev_refresh_hash`, `refresh_expires_at`, `rotated_at`, `revoked`, `revoked_at` |
| `session_used_refresh_tokens` | PK = SHA-256 token hash, session id, `used_at`: refresh tokens two or more rotations old, deleted with their session |
| `login_history` | IP, user agent, success |
| `handoff_codes` | PK = SHA-256 code hash, user id, source session id, target app, expiry, `redeemed_at` |
| `consents` | user id, purpose, granted, version, source, `recorded_at`; append-only |
| `staff_groups`, `staff_group_permissions`, `staff_group_members` | groups of staff, their permissions and member user ids; a name is unique without case among groups in use |
| `identity_outbox_events` | outbox rows in the SDK shape (claimed with `FOR UPDATE SKIP LOCKED`) |

Retention: `sessions` and `login_history` rows are purged by a background sweeper once older than
`SESSION_RETENTION` (default 30d) and `LOGIN_HISTORY_RETENTION` (default 180d), in batches every
`SESSION_SWEEP_INTERVAL`; the used refresh token hashes of a session go with it (`ON DELETE CASCADE`). The same sweeper deletes `account_mails` and `password_reset_tokens` 24 h after they expire and `login_throttle` rows 24 h after the last failure. Before that it lifts every expired suspension (`internal/identity/suspension_sweep.go`), so a lift comes at most one interval late without a login. Invalid (zero, negative, unparseable) values stop startup.

Account erasure: every `ACCOUNT_ERASURE_SWEEP_INTERVAL` the erasure sweeper takes users whose `erase_after` has passed, deletes their `user_addresses`, `sessions`, `login_history`, `handoff_codes`, `password_reset_tokens`, `account_mails` and `staff_group_members` rows, clears the phone number, the display name, the password hash, the roles and the email addresses, sets status `deleted` and enqueues `UserErased`, one transaction per user (`EraseOne` in `internal/store/account_deletion.go`). `consents` rows are kept. Before each erasure the sweeper asks the same order and payment obligation sources as `RequestAccountDeletion` (open orders, open returns, open refunds, wallet balance, wallet debt, pending payouts); an account with a blocker, or whose source is unreachable, is skipped for that tick with its request untouched and re-checked on every later tick (no cap, no auto-cancel). So the first tick after a wallet debt ended erases a waiting account. A bank that returns a payout later does not come back to `identity`; `payment` keeps that money apart. The tick lists due accounts in keyset pages (`erase_after`, id) so blocked accounts never starve others, and logs only the count (`accounts_deferred`). `EraseOne` re-locks the row `FOR UPDATE SKIP LOCKED` and re-checks it is still due; an account with role `admin` stays pending while no other active owner without a pending deletion exists; the check-to-erase window stays open.

Lock order: a transaction that stores data for an existing user locks the `users` row first and only then rows of `sessions`,
`handoff_codes`, `password_reset_tokens`, `account_mails`, `user_addresses`, `consents` or the outbox. It reads the status with that lock and
stores nothing for a `deleted` account. Two lock strengths are in use in `internal/store`:

- `FOR UPDATE` when it changes the user or needs the calls of one user one after another: `lockUser`, `lockUserWithPassword`, `lockPendingEmail`,
  `SetStatus`, `ScheduleDeletion`, `GrantSeller`, `EraseOne` (with `SKIP LOCKED`).
- `FOR SHARE` (`createSession`) or `FOR KEY SHARE` (`shareUser`, `RecordLogin`) when it only adds a row. `RedeemHandoffCode` keeps
  `FOR KEY SHARE` until it ends, because its session insert and the lift of an expired suspension run on a second connection and a stronger lock would block them.

`CreateStaff` and `SetStaffGroups` lock the `staff_groups` rows by id (`FOR SHARE`) before any `users` row; `SetStaffGroups` then takes
`FOR UPDATE` on the user. `UpdateStaffGroup` and `ArchiveStaffGroup` lock the group `FOR UPDATE` and then its members by id.
`SetOwner` locks every active owner and the target by id.

A transaction that touches only existing rows of one other table (refresh rotation, session revoke, address delete, the purges) takes no
`users` lock and must not take one later.

All user-owned tables reference `users(id)` with `ON DELETE CASCADE`, except `consents`, which references it without a cascade. The service holds no migration, never migrates at boot and takes no argument. The image `agora-identity-migrations`
(`infra/docker/migrations.Dockerfile`, argument `identity`) applies the SQL as the role `identity_owner` before the service starts (the `identity-migrate` job
in the root compose); standalone use `make migrate UNIT=contexts/identity/identity`. A dirty `schema_migrations` state
fails the run and needs manual repair. A database created before the single initial migration has to be
created again (`infra/compose/README.md`, "Data").

Deploy order: `REFRESH_TOKEN_HMAC_SECRET` must be in the Secret `identity-env` first (`docs/asdlc/release.md`, "Before a
release"), then run the migrations, then roll out the service. Outbox rows
parked as `failed` are requeued with `packages/go/cmd/outbox-requeue -table identity_outbox_events`
(`docs/runbooks/alerts.md`, "OutboxRowsParked").

## Configuration

Read by `internal/config/config.go`. `make check-env UNIT=contexts/identity/identity` (part of `make check UNIT=contexts/identity/identity`) fails if `.env.example`
drifts from the config structs. The service has no enable flags: Postgres, Kafka, the outbox relayer
and the session sweeper are always on.

| Variable | Default | Notes |
|---|---|---|
| `ENV` | required | `local`, `test`, `staging` (`stage`) or `production` (`prod`) |
| `LOG_LEVEL` | `info` | |
| `LOG_JSON` | `true` | |
| `GRPC_HOST` | `0.0.0.0` | Also the bind host for JWKS |
| `GRPC_PORT` | required | Compose uses `50053` |
| `GRPC_REFLECTION_ENABLED` | `false` | Set `GRPC_REFLECTION_ENABLED=true` to serve reflection; accepted only when `ENV` is `local` or `test` |
| `SHUTDOWN_GRACE` | `10s` | |
| `SHUTDOWN_DRAIN_DELAY` | `0s` | Wait after health reports NOT_SERVING, before gRPC stops |
| `DATABASE_URL` | empty | Required |
| `DB_MAX_CONNS` | `10` | |
| `KAFKA_BROKERS` | `localhost:9092` when `ENV` is local or test | Comma-separated; required when `ENV` is staging or production |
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
| `REFRESH_TOKEN_HMAC_SECRET` | empty | Required, >= 32 characters. Key that derives the next refresh token from the presented one. The committed development value is refused when `ENV` is staging or production. Changing it logs nobody out; only a replay in progress gets an empty `refresh_token`. On a cluster: the Secret `identity-env` |
| `SEED_ADMIN_ENABLED` | `false` | Opt-in first admin |
| `SEED_ADMIN_EMAIL` | `admin@agora.test` | Login of the seeded admin, stored as a confirmed address |
| `SEED_ADMIN_PASSWORD` | empty | Required, >= 12 chars, when seeding is enabled |
| `SELLER_TERMS_VERSIONS` | empty | Required. Comma-separated seller terms versions (`.env.example` and compose set `2026-11-02`); the first entry is current and is the only value `BecomeSeller` accepts, compared byte for byte; older entries are kept for record only. Startup fails when empty |
| `HANDOFF_TTL_OVERRIDE` | empty | Go duration; accepted only when `ENV=test`, negative is refused (`Handoff.ResolveFor` in `internal/config/config.go`). When set, `internal/app/app.go` passes it to `WithHandoffTTL`; unset keeps the 60 s TTL |
| `LEGAL_TERMS_VERSIONS` | empty | Required. Comma-separated; the first entry is the current terms version `Register` and `RecordConsent` accept (`.env.example`: `2026-11`) |
| `PRIVACY_POLICY_VERSIONS` | empty | Required. Same shape for the privacy policy |
| `ACCOUNT_DELETION_CANCEL_WINDOW` | `48h` | Must be > 0; time between a deletion request and erasure |
| `ACCOUNT_ERASURE_SWEEP_INTERVAL` | `1h` | Must be > 0 |
| `UPSTREAM_ORDER_ADDR` | empty | Required. `order` gRPC address (obligation check) |
| `UPSTREAM_PAYMENT_ADDR` | empty | Required. `payment` gRPC address (obligation check) |
| `UPSTREAM_AUDIT_ADDR` | empty | Required. `audit` gRPC address; user-status changes, hand-off mint and redeem and a first seller grant fail closed when it is down |
| `LOG_KEY_FP_SECRET` | a built-in development value when `ENV` is local or test | Key of the fingerprints that replace user ids and referral codes in the relay logs; required when `ENV` is staging or production |
| `OTEL_ENABLED` | `false` | |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | empty | `.env.example` sets `localhost:4317` |
| `OTEL_SERVICE_NAME` | empty (then `identity`) | |

Admin seed: with `SEED_ADMIN_ENABLED=true` the user is created only if absent and an existing
password is never overwritten. A missing or short password aborts startup. A seeding failure after
that (for example a DB error) is only logged as a warning. The local compose stack enables it with a
dev password; deployment manifests must not hold a value of it (gitops has a check). Older databases may still
hold an `admin` / `admin123` row from earlier versions that seeded unconditionally: delete or
rotate it (`users.password_hash` is bcrypt). Tokens already issued stay valid until they expire.

## Run locally

Whole stack (service, migrate job, redpanda, shared Postgres), from the repo root:

```bash
docker compose up -d --build identity
```

Compose wires `KAFKA_BROKERS`, a dev signing key and `SEED_ADMIN_*`.
The shared `postgres` container serves `identity_db` in-network as `postgres:5432`.

Standalone, from the repository root with the shared Postgres on `:5432` (`make` does not load the file, export its variables first):

```bash
docker compose up -d postgres redpanda
cp contexts/identity/identity/.env.example contexts/identity/identity/.env     # then set JWT_PRIVATE_KEY, see below
make proto   # writes packages/go/gen; once, and after a proto change
make migrate UNIT=contexts/identity/identity             # with DATABASE_URL of the login identity_migrator
make run UNIT=contexts/identity/identity
```

`.env.example` ships `JWT_PRIVATE_KEY=dev-rsa-private-key-pem-change-me`, which is not a PEM and
makes startup fail. Generate a key with `openssl genrsa 2048` and put it in `.env` as one line with
`\n` escapes.

Smoke checks for the standalone run (compose publishes neither port; `grpcurl` without a proto file needs `GRPC_REFLECTION_ENABLED=true`):

```bash
grpcurl -plaintext localhost:50053 grpc.health.v1.Health/Check
curl -i http://localhost:50063/.well-known/jwks.json
grpcurl -plaintext -d '{"phone":"0912345678","display_name":"Dan","password":"SecurePassword123","role":"seller","terms_version":"2026-11","privacy_version":"2026-11"}' \
  localhost:50053 platform.identity.v1.AuthService/Register
```

## Build, test and lint

| Command | What it does |
|---|---|
| `make proto` | `buf generate` of the whole contract into `packages/go/gen` (needs `buf`, and network for the remote plugins) |
| `make check UNIT=contexts/identity/identity` | The merge gate: `go vet ./...`, lint and format (shared `packages/go/.golangci.yml`), `go test -race ./...`, `check-env` |
| `make check-env UNIT=contexts/identity/identity` | `TestEnvExampleInSync` only |
| `make test UNIT=contexts/identity/identity` | `go test -race ./...` |

Postgres-backed tests start a throwaway container through the SDK `testkit` and need docker. Treat
`make check UNIT=contexts/identity/identity` as the gate.

## Spec and verification

`FEATURES.yaml` (652 features: 23 `automated`, 629 `not-testable`; login, register, password reset, addresses, logout, the RS256/JWKS
set including key rotation, session revocation/device+IP, SSO hand-off and seller onboarding) maps each feature to its e2e
scenario in `covered_by` or to its lower tests in `tests`. Verify with `make -C e2e features-check`, and for an OpenSpec
change `make -C e2e spec-check CHANGE=<id>`. Changes go through OpenSpec
(`openspec/changes/<id>` at the repo root): propose, update `FEATURES.yaml`, add the e2e scenario,
then implement, per the root README's ASDLC. `PublicProfileService` has no `FEATURES.yaml` entry.

## Gotchas

- The stubs in `packages/go/gen` are shared by every Go unit and gitignored. Run `make proto` after a clone and after a proto change;
  the build, the tests and the image build fail without them. Never hand-edit them.
- The contract is `contracts` (ADR-0021). Change it there and regenerate; `contracts/buf.gen.yaml` covers every package.
- The image sets no `GRPC_PORT`; compose and the chart set `50053`.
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
- A reset link reaches only a user with a confirmed address, and only the mock sender of `notification` delivers it. The server accepts a new
  password of 4 characters.
- `Register` tells whether a phone number is registered (`PHONE_TAKEN`). This is accepted; only a confirmation by SMS would close it. `Login` and `RequestPasswordReset` tell nothing.
- The phone number is not confirmed: no SMS provider exists. Whoever registers a number first keeps it, and no call changes the number of an account.
- An account is never locked. Whoever retries without a pause keeps an owner on a new address waiting, because each failure starts another block of at most 30 s; a known address and a password reset are the ways out. `x-client-ip` only skips a delay. Behind an app that the gateway does not trust (`TRUSTED_PROXIES`), all users share one address.
- An account with a phone number and an address has two back-off counters.
- `.env.example` points `UPSTREAM_AUDIT_ADDR` at `localhost:50061`, which is the `promotion` port (`audit` is `50066`), and
  `KAFKA_BROKERS` at `localhost:9092`, while the compose Redpanda publishes `19092`. Correct both for a standalone run.

## Links

- Root rules: [`../../../AGENTS.md`](../../../AGENTS.md)
- ADRs in `../../../docs/adr/`: `0002-async-broker.md`, `0003-auth-model.md`,
  `0006-rs256-jwks-auth.md`, `0010-service-zero-trust.md`

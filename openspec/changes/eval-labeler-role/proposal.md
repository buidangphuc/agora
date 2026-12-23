## Why

The eval platform (initiative `llm-eval-platform`) needs external contractors who label synthetic assistant traces and
nothing else. Today team-identity has three roles: `admin`, `seller`, `buyer`. A contractor must not be a buyer or an
admin: they must not shop, and they must not see real traces or moderation tools. team-eval also needs to know, server
side, whether a buyer gave analytics consent before it stores a thumbs or behaviour label.

initiative: llm-eval-platform

## What Changes

- **New role `labeler`** in `team-identity/internal/authz`: scope `eval.label` only. It is never self-assignable:
  `NormalizeRole` keeps returning `buyer` for `labeler` (and for `admin`, unknown and empty input), so `Register` cannot
  create one.
- **Admin role** gains `eval.label` and `eval.admin`.
- **New RPC `AccountAdminService.CreateLabeler`** (contract owned by `eval-contract`): request `{username}` only, response
  `{user_id, one_time_password}`. Admin scope only. It creates an account whose only role is `labeler`, with a generated
  one-time password shown once in the response, stored only as the existing password hash, never logged and never put in
  audit metadata. The account is flagged must-change-password: the first login returns `AuthResult.must_change_password = true` and
  a token with an EMPTY scope list that is accepted only by `AuthService.ChangePassword` for the caller's own user_id; every other RPC is denied until it succeeds, and `RefreshSession` re-reads the flag so a refreshed token stays restricted. The new password
  follows the existing policy (minimum length 4) and must differ from the one-time password.
  It is audited (action `labeler.create`, target_type `user`, target_id the new user id) through the same gate as
  `SetUserStatus`: the audit entry is written first, and if the audit store is down the call fails `UNAVAILABLE` and no
  account exists.
- **No in-app terms or consent rows**: the contractor contract is signed outside the system, so creating a labeler writes
  no legal-acceptance or consent record and does NOT emit `UserRegistered`.
- **Service-only consent read** `ConsentLookupService.GetUserConsent(GetUserConsentRequest {user_id, purpose}) -> {granted}`
  (contract owned by `eval-contract`): scope `consent.read`, held only by the service principal `service-team-eval` and
  granted to no role.
- **Service-only scope `eval.run`**, held only by `service-team-ai` (used by `EvalAdminService.RecordEvalRun`), granted to
  no role. Both service-only scopes go in `serviceOnlyScopes` in the coverage test.
- **Service principals** follow the existing metadata pattern (as `servicePrincipalID` in contexts/ordering/order/internal/upstream):
  principal id and scopes arrive in internal gRPC metadata; no token issuance. The gateway overwrites client-supplied
  principal metadata, so external clients cannot claim a service principal.
- `coverage_test.go` declares the new enforced scopes (`eval.label`, `eval.admin`) and the service-only scopes `consent.read` and `eval.run`.

## Capabilities

### New Capabilities
- `identity-labeler-role`: the `labeler` role and its scope, admin-created labeler accounts, the new admin scopes, and
  the service-only consent read.

### Modified Capabilities
- None. Checked against `openspec/specs/auth` and `openspec/specs/session-refresh`: buyer and seller scopes are unchanged, and the
  forced-change rule only narrows the "scopes follow current roles" refresh rule for accounts with the flag set, so no
  existing requirement is contradicted.

## Impact

- `team-identity`: `internal/authz/scopes.go`, `coverage_test.go`, `internal/identity` (new `CreateLabeler`),
  `internal/rpc/accountadmin.go`, `internal/store` (create user with a given role and the must-change flag), the `ConsentLookupService` handler, the
  interceptor tables, `FEATURES.yaml`, unit tests.
- `platform-e2e`: new feature file under `features/identity/`.
- No change to `Register`, the JWT format, or Kafka topics. `CreateLabeler` emits no `UserRegistered` event.
- Adds a must-change-password flag on the user row (migration) and its enforcement at the principal/scope resolution step.

## Non-functional requirements

- `CreateLabeler` p95 <= 300 ms on the local stack, including the audit write (password hashing dominates). Non-gating target: no e2e scenario asserts it, it is checked by hand and recorded.
- Availability: if team-audit is unreachable the call fails closed (`UNAVAILABLE`, no account), as `SetUserStatus` does.
- The consent read p95 <= 50 ms; it is a single indexed read. Non-gating target (not asserted by any scenario). The
  60 s cache is a team-eval concern and is specified and tested in team-eval, not here.
- Limits: `CreateLabeler` username 3 to 64 characters of `[a-z0-9._-]`; the one-time password is 22 base64url characters (128 bits).

## Data classification

| field | class | purpose | consent basis | retention |
|---|---|---|---|---|
| labeler username | personal (contractor identifier) | log in to the labelling screen | contract with the contractor (admin-created, no self sign-up) | until the account is deleted; the existing erasure sweeper applies |
| labeler one-time password | secret | first login only | contract | returned once in the `CreateLabeler` response; stored only as the existing password hash; never logged, never in the audit metadata; replaced at first login |
| audit entry `labeler.create` (actor admin id, target user id) | internal ids, no content | accountability for privileged account creation | legitimate interest (security) | per team-audit retention |
| consent read result (granted yes/no for the requested purpose) | derived from sensitive consent state | let team-eval honour analytics consent | the buyer's own consent record | not stored by this slice; the response carries no other consent data |

## Threat model

- **Assets:** the `labeler` role (access to the labelling queue), the `admin` scopes `eval.admin` and `eval.label`, the
  consent records of buyers.
- **Abuse cases:** (1) a visitor registers with role `labeler` to reach the queue: blocked by `NormalizeRole`. (2) a
  buyer or seller calls `CreateLabeler` to mint accounts: denied by scope `admin`. (3) a labeler escalates through
  `CreateLabeler` or `SetUserStatus`: denied, it holds no `admin`. (4) a hidden account is created without trace: the
  audit entry is written first. (5) a user principal, or a service without `consent.read`, reads another user's consent:
  denied. (6) the consent read leaks more than a boolean: it returns only `granted`. (7) the one-time password leaks via logs, audit or a repeat read: it is never persisted in clear and not retrievable again. (8) a labeler keeps the one-time password as a permanent credential: every call but `ChangePassword` is refused until it is replaced. (9) a user or external client claims `service-team-ai` to record runs: principal metadata is overwritten at the gateway, and `eval.run` is held by no role.
- **Authz rule:** `CreateLabeler` needs scope `admin` (UNAUTHENTICATED without a principal, PERMISSION_DENIED
  otherwise). `GetUserConsent` needs a service principal holding `consent.read`; user principals are rejected. `eval.run` is held only by `service-team-ai`.

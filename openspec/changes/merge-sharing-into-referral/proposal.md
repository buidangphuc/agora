## Why

`team-sharing` is one table and two RPCs in its own service: a container, a migrate job, a database, a consumer group, a
dead-letter topic and a gateway address. ADR-0020 named it the only merge candidate. No reason to split still holds: it
belongs to the same context as `team-referral`, has the same caller, and both erase the same user on the same event.

## What Changes

- `SharingService` runs inside `team-referral` on port 50062. The proto package and the RPCs do not change.
- `share_links` moves to `referral_db`. The two migration histories become one initial migration in
  `team-referral/internal/store/migrations`; databases migrated by older versions are recreated.
- One `UserErased` consumer erases the referral rows and blanks the share link creators in one transaction. The group
  `team-sharing-erasure` and the topic `identity.events.sharing.dlq` are gone.
- The interceptor that hid the anonymous principal is gone. Access is unchanged; a log record of an anonymous call may
  now carry the fingerprint of the literal `anonymous`.
- A share link call whose context is cancelled or expired now returns `Canceled` or `DeadlineExceeded`, logged at Info,
  as every other call of `team-referral` does; it was `Internal` with an error record.
- An applied `UserErased` is logged at Info with the user fingerprint, without the number of share links blanked.
- The cluster creates `identity.events.referral.dlq` with the seven-day retention that the removed topic had.
- The gateway reaches both services through `UPSTREAM_REFERRAL_ADDR`; `UPSTREAM_SHARING_ADDR` is removed.
- `team-sharing` is deleted from compose, GitOps, the context map and the docs. ADR-0022 records the merge.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `sharing-service`: owned by `team-referral`; settings, erasure and logging requirements follow the merge.
- `referral-service`: one initial migration; the reward ledger requirement is replaced without the backfill.
- `deploy-runtime`: the compose list of Go and database services loses `team-sharing`; the cluster lists change with `consolidate-deploy-config`.

## Impact

- `team-referral`, `team-gateway`, `docker-compose.services.yaml`, `platform-core/infra`, `platform-core/docs`,
  `platform-gitops`, `deploy/images`, `platform-e2e`, `team-frontend/FEATURES.yaml`.
- Local databases: recreate `referral_db`. `sharing_db` is no longer created.

## Non-goals

A code link between referral codes and share links, new share link features, and the migrations of other services.

## Non-functional requirements

Share links and referrals share one availability and one connection pool (`DB_MAX_CONNS`, default 10). A resolve is one
indexed update, as before.

## Data classification

`share_links.created_by` is a user id (personal data). It is blanked on `UserErased`, as before, now in the same
transaction as the referral rows. No new data is collected. Logs carry fingerprints only.

## Threat model

No new trust boundary: the gateway stays the only caller, and the network policy of `team-referral` already allows only it.
`CreateShareLink` stays open to anonymous callers without a rate limit in the service; a flood now also uses the
connection pool of the referral RPCs. The gateway rate limit is the control, as before.

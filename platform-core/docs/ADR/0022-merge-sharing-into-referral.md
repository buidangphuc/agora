# ADR-0022 — Merge team-sharing into team-referral

**Status:** Accepted · **Date:** 2026-12-23 · **Relates to:** ADR-0016, ADR-0020, ADR-0021

## Context

`team-sharing` held one table (`share_links`) and two RPCs. For that it had its own container, migrate job, database,
`identity.events` consumer group, dead-letter topic, network policy and gateway address. ADR-0020 named it the only merge
candidate and asked for a separate ADR that applies its split test.

| Reason to split | Holds? |
|---|---|
| Unrelated scope | No. Both belong to Promotion & Growth, and the referral screen creates its invite as a share link |
| Different rate of change | No sign of one: two small services that changed together in the SDK, erasure and deploy work |
| Different scaling need | No. A resolve is one indexed update; run more instances if it grows |
| Fault isolation | Weak. A failure now takes both down; neither is on the checkout path |
| Different security need | No. Same only caller, same network policy. Sharing accepts anonymous callers and referral does not, but each handler decides that |
| Independent growth | None planned |

| Reason to keep together | Holds? |
|---|---|
| One database transaction | Yes, for erasure: one event now erases a user's referral rows and link creators atomically |
| One workflow | Partly: an invite is a referral code sent as a share link |
| Shared data | Only the user id |

## Decision

- `team-referral` serves `platform.referral.v1.ReferralService` and `platform.sharing.v1.SharingService` on one port. The proto
  packages stay separate, so no client changes.
- Share links keep their own package, `internal/sharelink`, with their own repository port. Referral code does not import it.
- `share_links` lives in `referral_db`. One `UserErased` consumer, `team-referral-erasure`, erases both in one transaction and
  parks bad records on `identity.events.referral.dlq`.
- The gateway uses `UPSTREAM_REFERRAL_ADDR` for both. `UPSTREAM_SHARING_ADDR` is removed.
- The interceptor that removed the anonymous principal is dropped in favour of the SDK chain and the check in the handler.
- The migrations of both become one initial file. There is no upgrade path: nothing runs in production, so databases are
  recreated.

## Alternatives considered

- **Keep both services.** Rejected: no reason to split holds, and every platform change is paid twice.
- **Merge into `team-promotion`.** Rejected: it is the largest unit of the context and already holds seller monetisation.
- **Two schemas or two databases in one service.** Rejected: it would lose the single erasure transaction, the main gain.

## Consequences

- Two containers, one database, one consumer group, one topic and one address fewer.
- Share links and referrals share one availability and one connection pool. The service still has no rate limit on anonymous link creation.
- An anonymous call may be logged with the fingerprint of the literal `anonymous`, as in every other service.
- To split again, move `internal/sharelink`, its store file and its handler; the proto package is already separate.

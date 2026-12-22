## Why

go-sdk `v1.1.0` (change `go-sdk-hardening`) is tagged. The 16 Go services still require `v1.0.3`, so none of them gets the consumer retry budget, handler panic containment, `grpcx.Status` sanitising, lifecycle panic recovery, the `outbox.rows` gauge, the unknown-`ENV` refusal or the dependency fixes (`golang.org/x/net` v0.64.0, `klauspost/compress` v1.20.2; three HIGH CVEs reported by trivy in every service `go.mod`).

Bumping alone changes behaviour in two places:

- A consumer built with neither `MaxAttempts` nor `RetryBudget` moves from 5 attempts (about 1.5 s) to the SDK default budget of 5 minutes. The budget is counted per record, offsets are committed per poll and rebalances are blocked during a poll, so 5 minutes per record exceeds the 60 s group rebalance timeout. Nine service tests that wait for a dead-lettered record go red (`team-analytics` 4, `team-order` 2, `team-payment` 3).
- `config.Runtime.Validate` now refuses an `ENV` outside `local`, `test`, `staging`, `stage`, `prod`, `production`. `team-gateway` and `team-engagement` each have a requirement and a test that load with `ENV=dev`, and `deploy-runtime` restates both.

Decisions by the user (2026-12-18):

- Record consumers retry by a time budget of 25 s per record, not by an attempt count.
- Every consumer on the 25 s budget polls one record at a time (`MaxPollRecords: 1`), so one poll takes at most the budget plus two handler calls (the first and the last attempt) and stays under the 60 s rebalance timeout.

## What Changes

- All 16 Go services and the service template require `github.com/buidangphuc/agora/platform-core/packages/go-sdk v1.1.0` (`go mod tidy` applied).
- Retry rule for every `consume.Consumer` a service builds for production, except the two listed below: `RetryBudget: 25 * time.Second`, `MaxPollRecords: 1`, `MaxAttempts` unset. This replaces the implicit 5 attempts (analytics engagement and erasure consumers, domain, eval, notification, order `payment.events`, payment, referral, search, verification), the explicit `MaxAttempts: 5` (chat, engagement) and the explicit `MaxAttempts: 3` (promotion).
- Retry rule for every `consume.BatchConsumer` (team-analytics tracking and listing batches): `RetryBudget: 25 * time.Second`, `MaxAttempts` unset, `MaxPollRecords` unchanged (the budget covers the whole batch).
- Unchanged: the team-order consumers that set `MaxAttempts: math.MaxInt32` (dispute and refund loops that must never dead-letter), and the team-analytics GA4 relay's own 5 delivery attempts inside `Relay.Handle`. The GA4 relay consumer itself follows the record-consumer rule.
- A `consume.Permanent` error and a handler panic are still dead-lettered after one attempt.
- Each requirement that states "5 attempts", "five attempts", "3 attempts" or a timing sum built on them for a consumer is restated with the budget rule; scenario titles that name the attempt count are REMOVED and ADDED under a new title.
- `team-gateway` and `team-engagement`: the requirement that an unrecognised `ENV` loads as non-strict is replaced by "an unrecognised `ENV` fails at load with an error naming `ENV`".
- READMEs that name the SDK version or the attempt count, and `FEATURES.yaml` entries generated from the changed scenarios, follow.

No proto, RPC, schema, event or config key changes.

## Non-goals

- Changing the SDK. A defect found in `v1.1.0` during this change is reported, not patched here.
- The other findings of the 2026-12-17 pattern review (money and quota, AI guard, erasure, promotion gate, `useAsyncAction`).
- Raising the group rebalance timeout or changing commit granularity in the SDK.
- Archived changes and `plans/`.

## Impact

- Repos: the 16 Go `team-*` services and `platform-core/templates/_service-go` (`go.mod`, `go.sum`); consumer wiring and tests of analytics, chat, domain, engagement, eval, notification, order, payment, promotion, referral, search, verification; config tests of gateway and engagement; READMEs and `FEATURES.yaml` of the services whose scenarios change.
- Runtime: a transient failure shorter than 25 s no longer dead-letters a record. A record that keeps failing blocks its partition for up to 25 s (was about 1.5 s) before it is dead-lettered. Consumers on the budget commit after every record, which lowers peak throughput on busy topics (`search-indexer`, notification).
- Callers: a handler that returns a wrapped upstream status outside the SDK pass-through set now answers `Internal`; a wrapped status inside the set keeps its code and loses the upstream message.
- Deploy: a service started with an unrecognised `ENV` (for example `dev`) fails at load.

## Non-functional requirements

- Rebalance safety: the budget clock starts at the first failure and the last attempt may start just before it ends, so one record takes at most first call + 25 s + last call. For every consumer on the budget, `MaxPollRecords x (RetryBudget + two handler calls)` is under the 60 s group rebalance timeout.
- Build: every service builds from the module cache with the tag (no `replace`).
- Tests: a test that waits for a dead-lettered record sets a budget of at most 500 ms through the constructor it exercises, so no test sleeps for the production budget.
- Security gate: `trivy fs --severity HIGH,CRITICAL --ignore-unfixed` reports no finding in any service `go.mod`.

## Data classification

No field is added, removed or logged differently. Dead-letter records keep the key, value and headers they have today; the DLQ log line keeps the keyed fingerprint (`key_fp`) and never the raw key.

| Field | Class | Purpose | Basis | Retention |
|---|---|---|---|---|
| none added | n/a | n/a | n/a | n/a |

## Threat model

- Assets: event delivery (no silent loss), the dead-letter topics, upstream error text.
- Abuse cases:
  - a short dependency outage parks every in-flight record on the DLQ, where nobody replays it (reduced: 25 s budget; replay with `cmd/dlq-redrive`);
  - a record that always fails blocks a partition for ever (refused: the budget ends in the DLQ; only the team-order loops that must never dead-letter keep unbounded retries);
  - a consumer that retries past the rebalance timeout is kicked and re-reads committed work (refused: one record per poll);
  - upstream error text with internal detail reaches a caller through a wrapped status (refused by `grpcx.Status` in `v1.1.0`);
  - a typo in `ENV` runs a service with the permissive local defaults (refused: load fails).
- Authz rule: unchanged; no scope or principal check moves.

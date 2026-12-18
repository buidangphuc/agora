# go-sdk-hardening

## Why

A read-only review of the shared Go SDK on 2026-12-17 (main `badbab2b7`) found defects that every Go service inherits. Paths are relative to `platform-core/packages/go-sdk/`.

- `pkg/consume/consume.go:125-133,214-235`: a plain handler error gets 5 attempts with 100/200/400/800 ms backoff (about 1.5 s), then the record is dead-lettered and committed. `MaxBackoff` (30 s) is never reached. `team-order/internal/events/consumers.go:16-19` uses these defaults and its payment handler returns plain errors on database or promotion failures, so a short outage strands `PaymentSettled` in the DLQ. Nothing in the repo replays a DLQ.
- `pkg/consume/consume.go:215`, `pkg/consume/batch.go:153`, `pkg/lifecycle/lifecycle.go:92-99,262-266`: a panic in a consumer handler, a periodic task or a component crashes the process. The record is never committed or dead-lettered, so the service crash-loops on it. Only gRPC handlers have a recovery interceptor.
- `pkg/grpcx/status.go:62-64`: `status.FromError` also matches a wrapped status, so `fmt.Errorf("get listing %q from domain: %w", id, err)` reaches the client with the upstream code and the whole chain as its message, although the godoc promises upstream text never reaches the caller.
- `pkg/outbox/relayer.go:355-363`: a row parked by a permanent publish error blocks its aggregate until someone requeues it, and the only signal is one log line. `Store.Stats` exists but no service calls it.
- `pkg/config/groups.go:22-42`: `Runtime.Validate` rejects only an empty `ENV`. A typo such as `prd` is neither local nor strict, so mock data, a localhost Kafka default and the public default fingerprint secret are accepted.
- `platform-core/templates/_service-go/internal/app/app.go:50-56`: the template gives components the same budget gRPC needs to drain, the fault `team-order/internal/app/app.go:259-260` already patched.

## What changes

- **Consumer retry budget.** `consume.Options` gains `RetryBudget`. With neither `MaxAttempts` nor `RetryBudget` set, a plain error is retried with backoff (100 ms doubling to 30 s) for 5 minutes before the record is dead-lettered. An explicit `MaxAttempts` without `RetryBudget` keeps today's attempt-count behaviour.
- **Panic recovery.** A handler panic is recovered, logged with its stack and treated as a permanent failure (dead-lettered). A panic in a `lifecycle.Every` task is logged and the next tick runs. A panic in a component makes `lifecycle.Run` shut down in order with an error.
- **DLQ redrive.** New `consume.Redrive` and the command `cmd/dlq-redrive`, which republish dead-lettered records to their source topic.
- **Upstream status sanitising.** `grpcx.Status` returns an error unchanged only when the error itself is a gRPC status. A wrapped upstream status keeps a safe code with a fixed message, or becomes `Internal`.
- **Outbox backlog gauge.** The relayer exports `outbox.rows` by state (pending, backing_off, parked) through OpenTelemetry.
- **Unknown `ENV` is rejected** at load.
- **Template shutdown budget** matches the fixed services.
- **Release** `v1.1.0`: changelog, README, FEATURES entries.

## Breaking notes

- Consumers built with zero `MaxAttempts` and zero `RetryBudget`: a failing record now blocks its partition for up to 5 minutes before it is dead-lettered, instead of about 1.5 seconds. Rebalances stay blocked during the poll, so a member that retries past the group's rebalance timeout is kicked and the record is redelivered to the new owner (at-least-once, as before). Consumers that set `MaxAttempts` are unchanged.
- Handlers that return a wrapped upstream status with code `PermissionDenied`, `Unauthenticated` or any code outside the pass-through set now answer `Internal`. Codes in the set keep their code and lose the upstream message. A service that needs another mapping adds an `ErrorTable` rule, which now takes precedence over a wrapped status.
- A service started with an `ENV` outside `local`, `test`, `staging`, `stage`, `prod`, `production` fails at load. In this repo only `platform-e2e` (Python, not an SDK user) sets another value (`docker`).

Services pin the SDK by tag (`v1.0.3`); nothing changes for them until they bump to `v1.1.0`, which is a separate change per service.

## Impact

- Code: `platform-core/packages/go-sdk/pkg/{consume,grpcx,lifecycle,config,outbox}`, new `platform-core/packages/go-sdk/cmd/dlq-redrive`, `platform-core/templates/_service-go/internal/app/app.go`.
- Docs: SDK `README.md`, `CHANGELOG.md`; `platform-core/FEATURES.yaml` (not-testable entries naming the unit tests).
- Spec: `go-platform-sdk`.
- No proto, database or deploy change. No data classification change: the redrive tool moves existing records between topics of the same cluster and logs key fingerprints only.

## Non-functional requirements

- Availability: a consumer with default options tolerates a dependency outage of up to 5 minutes per record without dead-lettering; a panic in a handler, periodic task or component no longer crash-loops the process.
- Performance: the retry rule adds no work to the success path. The `outbox.rows` callback runs one aggregate query per metrics export interval, not per request. `grpcx.Status` adds one `errors.As` on the error path only.
- Operability: every dead-letter log line states why retrying stopped and after how many attempts; a parked outbox row is visible as `outbox.rows{state="parked"}`; `cmd/dlq-redrive` reports its counts as one JSON line and supports `-dry-run`.
- Compatibility: no exported identifier is removed or changes its signature; services stay on `v1.0.3` until they bump.

## Data classification

No new data is collected, stored or sent to a new destination. `consume.Redrive` copies existing records, with their existing payload classification, between topics of the same Kafka cluster. Logs added by this change carry key fingerprints, attempt counts and scrubbed error text, never raw record keys or user ids; the recovered panic value goes through the existing key scrubber before it is logged or written to the dead-letter `error` header. The gauge carries row counts and a state label only.

## Threat model

- Information disclosure through error text (addressed): a wrapped upstream gRPC status used to reach the client with the upstream message, which can contain internal addresses and identifiers. After this change only a fixed message leaves the service for wrapped statuses.
- Denial of service through a poison record (addressed): a record that panics the handler used to restart the service on every delivery; it is now dead-lettered once.
- Misconfiguration (addressed): an unrecognised `ENV` used to run with local defaults (mock data, default fingerprint secret); it now fails at load.
- Abuse of the redrive command (accepted): whoever can run `cmd/dlq-redrive` with broker access can republish dead-lettered records, including to an arbitrary `-target-topic`. This equals what broker write access already allows; the command adds no credential or network path of its own. Handlers must stay idempotent, as at-least-once delivery already requires.

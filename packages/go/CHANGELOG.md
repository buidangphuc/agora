# Changelog

## Unreleased

- New in `testkit`: `CheckFieldLimits`, which compares the limits of a service with `contracts/testdata/field-limits.json`.
- New package `textcheck`: the check of public texts that `engagement` and `shop` each had. A list of sizes or ages and "ac/dc" are accepted.
- New package `staffperm`: the catalogue of the permissions of staff, the same list as `contracts/testdata/staff-permissions.json`.
- `staffperm` adds `audit.view`, `eval.admin`, `eval.label`, `insight.view`, `plan.view`, `referral.view` and `referral.decide`, with the areas `ai`, `insight` and `plan`.
- `consume.Consumer` and `consume.BatchConsumer` survive a broker outage. An offset commit or a dead-letter write that fails with a transient broker error (broker unreachable, timeout, coordinator loading or moved, any retriable Kafka error) is retried with backoff (`BaseBackoff` doubling to `MaxBackoff`) until it succeeds or the context ends. Before, the first one ended `Run`, and `lifecycle.Run` then stopped the whole service.
- A failed attempt of such a write is logged at WARN, and at ERROR after the tenth.
- New `Consumer.Check` and `BatchConsumer.Check`, with the shape of `healthx.Check`: an error while a commit or dead-letter write is failing, for 30 s after a fetch error, and when no broker answers a ping.
- New `kafkax.Closer(client)`, a lifecycle closer for a consumer client. It allows rebalances, leaves the group and closes the client, and stops waiting when the shutdown context ends, or after `kafkax.CloseTimeout` (10 s). Before, `client.Close()` waited for the group join or for a hanging broker, whatever was left of the shutdown grace.
- New `consume.PartialError`: a `BatchHandler` that returns it names the records of the batch to dead-letter. The others count as handled and the batch is committed. Before, one record that could not be decoded either took its whole batch to the dead-letter topic or had to be dropped.
- `healthx` reports the overall status NOT_SERVING until the first probe has passed. Before, it was SERVING from `New`, so a pod could get traffic before its dependencies had answered once. `liveness` is SERVING from `New`, as before.
- New in `testkit`: `RestartableRedpanda`, a broker that a test can stop and start again on the same address, and `WaitServing`.
- New command `cmd/migrate <folder>`: applies the SQL files of a folder to `DATABASE_URL`. A run that is stopped before the end fails.
- New in `testkit`: `MigratedDB`, `EmptyDB`, `MigratedFrom`, `UnitMigrations` and `CheckMigrations`. They run the database bootstrap of `infra/compose/postgres-init`, so tests use the deployed roles. The fixtures run Postgres 16, as compose and the cluster do; before it was 17.
- New in `testkit`: `GoldenEvent` reads an event envelope with its payload from a JSON file, and `MatchGoldenEvent` compares a produced event with such a file. A producer and its consumers in other contexts test against the same file.
- New `outbox.Store.ListParked` and `Store.CountParked`, the field `RequeueFilter.EventID`, and the command `cmd/outbox-requeue`, which lists parked outbox rows and requeues them with `-apply`.
- New package `undocalc`: `Share` and the calculation of an undo of a sale. It replaces `refundsplit`, which is removed: its `Share` answered the whole part for a value of 0, `undocalc.Share` answers 0, and `Split` is gone.
- New package `vntime`: `Day` and `Monday` give the calendar date and the start of the week in Vietnam.

Upgrade notes:

- Close consumer clients with `stack.Push(kafkax.Closer(client))` instead of `client.Close()`.
- A test that expects SERVING from its first health call must wait for it, for example with `testkit.WaitServing`. A `Health` whose `Run` was not started stays NOT_SERVING.
- `Run` still returns errors that no retry can fix, such as a failed authorization, a dead-letter record over the broker's size limit or a closed client. A missing dead-letter topic is a retriable Kafka error, so it now blocks the consumer with a log record per attempt instead of ending the service.
- An offset commit for a topic that does not exist is retried for 20 s, then logged at ERROR and dropped, so a deleted topic does not block the consumer's other topics. The records of that fetch were handled and may be redelivered.
- While a write is retried nothing is polled and rebalances wait. A member replaced by the group during the outage drops its commit and the records are redelivered. A dead-letter write that timed out may be written twice. Both are at-least-once delivery, as before.
- Do not register `Check` as overall readiness in a service that also answers requests: a Kafka outage would take it out of rotation.

## v1.2.0

- `grpcx.Rule` has optional `Reason` and `Domain`. A matching rule that sets them attaches a `google.rpc.ErrorInfo` detail, so a client can tell causes with the same code apart without reading the message, and logs the wrapped error once at Info (`error rule matched`) with the method, code and reason.
- `grpcx.NewErrorTable` returns an error for a rule that sets only one of `Reason` and `Domain`.

Upgrade notes:

- No change is needed: a rule without a reason sends the same status as before and logs nothing. `grpcx.Rule` has two new fields at the end, so a rule written without field names no longer compiles; name its fields.
- Before you give a rule a reason, check that no error wrapping its target has a user id or contact data formatted into it: the full error text is logged.

## v1.1.1

- `kafkax.Producer` returns from `Publish` and `PublishRecord` at the context deadline, or with `kgo.ErrRecordTimeout` at `RecordDeliveryTimeout`, when a broker hangs or dies mid-request. Before, they blocked until the broker answered, and the outbox relayer kept its row locked for as long. The client keeps the unresolved record until the broker or the delivery timeout settles it, so an abandoned publish no longer cancels records behind it on the partition.
- `upstream.NewClient` pings a silent connection after 30 s and replaces it when no answer comes within 10 s. Before, a connection that died without a reset failed every call for up to about 15 minutes. `grpcx.NewServer` accepts client pings down to every 5 s.
- A panic in a component under `lifecycle.StopAfter` is returned as an error, so `lifecycle.Run` drains and runs the closers instead of the process dying. `StopAfter` leaves out `context.Canceled` errors when another error is present, so a dependent's failure is no longer hidden by the cancellation of its siblings. An error that itself wraps `context.Canceled` still counts as a cancellation.
- `consume` replaces record keys in error text in one pass. Before, short keys in a batch grew the message exponentially (24 one-digit keys gave 32 MB), in logs and in the `dlq-error` header.
- Kafka spans no longer carry the record key in `messaging.kafka.message.key`.

Upgrade notes:

- A publish that ended on a deadline or a cancelled context may still be written later, so a retry can duplicate the record. Consumers dedupe on `event-id`, as at-least-once delivery already requires. A publish fails at once with `kgo.ErrMaxBuffered` when 10,000 records (`kgo.MaxBufferedRecords`) are unresolved, instead of waiting. The caller's record is updated (headers, offset) only when the publish succeeds.
- A gRPC server without this keepalive policy (`go-sdk` before v1.1.1, or ai) closes a connection with `too_many_pings` after about two minutes of a call that carries no data in that time, or after several calls in a row that time out more than 30 s apart. Upgrade servers of long silent calls first, or override the client with `WithDialOptions(grpc.WithKeepaliveParams(...))`.
- On Linux the client also resets a connection whose sent data stays unacknowledged for 10 s.

## v1.1.0

- `consume.Options.RetryBudget`: a failing record is retried with backoff (100 ms doubling to `MaxBackoff`, 30 s by default) for a window counted from its first failure. With neither `MaxAttempts` nor `RetryBudget` set the window is `consume.DefaultRetryBudget` (5 minutes); a set `MaxAttempts` alone keeps the attempt-count behaviour, and with both set the first limit reached dead-letters the record. `BatchConsumer` follows the same rules.
- A panic in a consumer handler or batch handler is recovered, logged with its stack and treated as `Permanent`: the record is dead-lettered and the consumer continues.
- A panic in a `lifecycle.Every` task is logged and the next tick runs; a panic in a component makes `lifecycle.Run` shut down in order and return an error.
- New `consume.Redrive` and the command `cmd/dlq-redrive` republish dead-lettered records to their `dlq-source-topic` (or to `-target-topic`), with `-max` and `-dry-run`.
- `grpcx.Status` returns an error unchanged only when the error value itself is a gRPC status. An error that wraps an upstream status keeps its code with a fixed message for `NotFound`, `InvalidArgument`, `FailedPrecondition`, `AlreadyExists`, `ResourceExhausted`, `Unavailable`, `DeadlineExceeded` and `Canceled`, and becomes `Internal` otherwise. An `ErrorTable` rule takes precedence over a wrapped status.
- The outbox relayer exports the gauge `outbox.rows` with the attribute `state` (`pending`, `backing_off`, `parked`) through OpenTelemetry (`RelayerOptions.Meter`, `Store.RegisterMetrics`); alert on `state=parked`.
- `config.Runtime.Validate` rejects an `ENV` outside `local`, `test`, `staging`, `stage`, `prod`, `production`.
- The service template gives components a shutdown budget that leaves time for the closers after the gRPC drain.
- Dependencies: `golang.org/x/net` v0.64.0 and `github.com/klauspost/compress` v1.20.2 (clear three HIGH CVEs), with the `x/crypto`, `x/mod`, `x/sync`, `x/sys`, `x/text` and `x/tools` versions they require.

Breaking notes:

- Consumers built with zero `MaxAttempts` and zero `RetryBudget`: a failing record now blocks its partition for up to 5 minutes before it is dead-lettered, instead of about 1.5 seconds. Rebalances stay blocked during the poll, so a member that retries past the group's rebalance timeout is kicked and the record is redelivered to the new owner (at-least-once, as before). Consumers that set `MaxAttempts` are unchanged.
- Handlers that return a wrapped upstream status with code `PermissionDenied`, `Unauthenticated` or any code outside the pass-through set now answer `Internal`. Codes in the set keep their code and lose the upstream message. A service that needs another mapping adds an `ErrorTable` rule, which now takes precedence over a wrapped status.
- A service started with an `ENV` outside `local`, `test`, `staging`, `stage`, `prod`, `production` fails at load.

## v1.0.3

- Dependency bump only: `golang.org/x/net` v0.62.0 (clears a HIGH CVE) with the `x/crypto`, `x/sys`, `x/text` and `x/tools` versions it requires. No API or behaviour change.

## v1.0.2

- `postgres.OpenOrLocal` is removed; use `postgres.Open` and `mockdata` for local data.
- gRPC reflection is off by default and turned on with `GRPC_REFLECTION_ENABLED=true`; it is refused when `ENV` is staging or prod.
- `healthx` serves a `liveness` health service for the Kubernetes liveness probe (`probes.livenessService: liveness`).

## v1.0.1

- Module path is now `github.com/buidangphuc/agora/platform-core/packages/go-sdk`, fetchable with a `go-sdk/v1.0.1` tag.
- Services require a tagged release; vendoring tooling (`sync-go-sdk.sh`, `check-go-sdk-vendor.sh`) is removed.
- Shared `.golangci.yml` has no service-local block and one `local-prefixes` entry.
- G2: the SDK keeps no enable flag for any dependency.
- G3: new `pkg/mockdata` and config group `MockData` (`MOCK_DATA`); refused when `Runtime.IsStrict()`.
- G4: new `pkg/auditx` with `config.Audit` (`UPSTREAM_AUDIT_ADDR`), `Dial` and a fail-closed `Gate`.
- G5: `consume` and `kafkax` log `key_fp` (HMAC-SHA256 under `LOG_KEY_FP_SECRET`) instead of the raw key; raw keys are scrubbed from error text.
- G6: `grpcx.Status` maps Postgres unique violation `23505` to `AlreadyExists`.

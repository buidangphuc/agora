# Changelog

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

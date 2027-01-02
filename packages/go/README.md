# packages/go

Last release: v1.2.0. Every Go service now uses these packages from source, so no later tag is made ([ADR-0023](../../docs/adr/0023-one-go-module.md)).

Shared platform layer for Go services: config, logging, tracing, auth, health,
lifecycle, Postgres, migrations, retries and the gRPC server chain.

Design and rules: [ADR-0016](../../docs/adr/0016-go-service-convention-and-sdk.md).
Import path: `github.com/buidangphuc/agora/packages/go/pkg/<package>`, in the root module `github.com/buidangphuc/agora`.

## Packages

All under `pkg/`.

| Package | What it does |
|---|---|
| `reqctx` | Request-id and principal-id accessors on `context.Context`. |
| `config` | `Load[T]()` from env tags: calls `Validate()` on `T` and on every nested or embedded group and joins the errors; `keepempty:"true"` keeps an explicitly empty value. Groups `Runtime` (`ENV` required and one of `local`, `test`, `staging`, `stage`, `prod`, `production`, else `Load` fails; `IsLocal` only for `local`/`test`, `IsStrict`), `GRPC`, `Postgres`, `OTel`, `Kafka`, `Outbox`, `Flags`, `MockData`, `Audit`, `LogKeyFP`. Durations are `time.Duration` fields read as Go durations (`10s`). Also `PositiveDuration` and the `CheckEnvExample` drift check. |
| `logx` | slog setup that adds request id, `principal_fp` (HMAC fingerprint of the principal id under `LOG_KEY_FP_SECRET`, `PrincipalFP`; never the raw id) and trace id from the context. |
| `otelx` | OTLP/gRPC tracer and meter providers; a no-op when disabled; always sets the W3C propagator. |
| `auth` | Principal from `x-principal-*` metadata (`x-principal-sid` fills `Principal.SessionID`), interceptors, `PrincipalType` constants (`TypeUser`, `TypeService`, `TypeAnonymous`), `RequirePrincipal`, `RequireScopes` (exact match), `RequireScopesAllowAnonymous`, `RequireService`, `RequireUser`. |
| `jwtx` | JWT claims and JWKS wire types shared by issuer and verifier. |
| `idempotency` | The `idempotency-key` metadata key, `Validate` and `ErrInvalidKey`. |
| `healthx` | `New(interval, logger) (*Health, error)` (interval must be positive); checker registry polled in the background; flips the gRPC health status, which is NOT_SERVING until the first probe has passed; the `liveness` service reports process liveness and stays serving while a dependency is down; `Drain()` on shutdown. |
| `lifecycle` | Runs `Run(ctx) error` components with an ordered, deadline-bound shutdown, `Stack` for closers, `StopAfter`, `Every(interval, fn, opts...) (Component, error)` with the `RunAtStart` and `WithLogger` options (a panicking task is logged and the next tick runs; a panicking component, also one under `StopAfter`, shuts `Run` down in order with an error), and `HTTP` (graceful HTTP server). Shutdown stays within one `ShutdownGrace` after the drain delay; `CloseGrace` (default a fifth of it, at most 2s) is reserved for the closers. |
| `postgres` | Pool open with ping, health checker, `WithTx` (deferred, time-bounded rollback on error, panic and `runtime.Goexit`). |
| `migrate` | golang-migrate runner over a folder of SQL files. `cmd/migrate` is its command; services do not import it. |
| `enumtext` | `Of` and `Parse`: the one text form of a contract enum value (`prohibited_item`) for tables, events and audit entries; an unknown value has no text and an unknown text is refused. |
| `pagination` | `Clamp` and opaque offset page tokens. |
| `undocalc` | `Share` gives a running part of any amount (cumulative floor, 0 for a whole of 0). `New` and `Calc.Decide` compute the goods, shipping, money, xu, platform voucher and commission of an undo of a sale. `Spread` fixes the value of each line once, `Calc.WithLines` computes from those stored values and `Calc.LineParts` spreads the goods of an undo over them. Units can be undone without counting, and goods can be limited; golden vectors in `contracts/testdata/undo-vectors.json`. |
| `vntime` | `Day` and `Monday` of a moment in Vietnam (UTC+7 all year), the days in which the business counts. Store the moment in UTC and the day as a date. |
| `grpcx` | Server builder (request-id, recovery, logging with `principal_fp`, auth, otelgrpc, health, reflection only when `GRPC_REFLECTION_ENABLED=true`, refused in staging and prod), client keepalive pings accepted down to every 5s, serving that drains, and `Status` with an ordered `ErrorTable` (`NewErrorTable(Rule{Target, Code, Message}...) (ErrorTable, error)`, which rejects nil targets, `codes.OK` and a half-set reason; first match wins; an empty `Message` sends the sentinel's text; optional `Reason` and `Domain`, with optional `Metadata`, add an `ErrorInfo` detail, see v1.2.0 rules). `Status` returns only an error that itself is a gRPC status unchanged; a wrapped upstream status is sanitised (see v1.1.0 rules). Incoming `x-request-id` is kept only if it is at most 128 characters of `[A-Za-z0-9._-]`. |
| `kafkax` | franz-go producer (30s default delivery timeout, honoured even when a broker hangs) and consumer clients with trace and request-id headers; a group client uses `BlockRebalanceOnPoll`; an empty group gives a group-less reader; `Closer` closes a consumer client within the shutdown context; `Checker` for health. |
| `reconcile` | Nightly comparison of two services: `Job` with `Tick` (02:30 Vietnam time, one replica, second run after 15 minutes), `Run`, two gauges and `Command`; the caller gives the `Check` and copies `Schema` into a migration. It reports and never repairs |
| `outbox` | Transactional outbox table (`SchemaSQL`), idempotent `EnqueueTx`, `Purge`, and a relayer that publishes through `Publisher.PublishRecord`, in order per aggregate, with capped-backoff retry (transient errors never park) and parking of record-level errors only (`Permanent`, `Store.Requeue`, `Store.RequeueParked`, `Store.Stats`), and exports the `outbox.rows` gauge by state. Rows carry the `kafkax` headers `event-id`, `event-type`, `x-request-id` and `traceparent` and an optional per-row topic. |
| `consume` | `NewConsumer` and `NewBatchConsumer` (both return an error) with DLQ, `Permanent`, `PartialError` (dead-letters single records of a batch), `Options.RetryBudget`, panic recovery, commit and DLQ writes that outlast a broker outage, `Check` for health, and `Redrive` (command `cmd/dlq-redrive`); the handler ctx carries the trace and request id; one commit per fetch; `Record{Topic, Partition, Offset, Timestamp, Key, Value, Headers []Header}`; `NewDedupe` and `Dedupe` (`Seen`, `Processed`). |
| `upstream` | `NewClient`: lazy gRPC client with principal and request-id propagation, round_robin balancing, keepalive (30s, then 10s to answer), `AsService`, per-call service principal, `WithDialOptions`. |
| `resilience` | `Retry` and `Breaker` return `(Policy, error)` with safe defaults for zero options; `Do`; `Retryable` is an allow-list. `Policy` is opaque. |
| `enumtext` | `Of` and `Parse` of a contract enum: the value name in lower case without the prefix of the enum, for logs, tables and events. |
| `flags` | OpenFeature client over Flipt that fails open; `BooleanEnabled(ctx, flag, def, opts...)` with `WithTargetingKey` and `WithAttributes`; `NewOrDisabled`. Built on `openfeature/isolated`, which upstream marks experimental. |
| `mockdata` | `New(cfg config.MockData, known...)` declares the adapters a service can mock; `Select` picks the mock for an active name; `LogActive` logs the active adapters once at boot. Mock data, not mock services: the real service serves the mock data. |
| `auditx` | `Dial` (service principal, `config.Audit`), `Writer` interface the service implements over its audit client, and a fail-closed `Gate.Do` that refuses the privileged action with `Unavailable` "audit trail unavailable" when the audit write fails. The action names and target types are constants (`catalogue.go`), held against `contracts/testdata/audit-catalogue.json`. |
| `sqlguard` | Test helper: `Check(t, dir, allowed...)` reads the string literals of the Go sources under `dir` (tests left out) and fails on a status, state, kind, type, source, scope, reason or method column compared with, or set to, a typed number or word, and on a parameter (`$2`, `$2::int`) compared with one by `=`, `<>`, `!=` or `IN`: also behind a `::` cast or `COALESCE(column, default)`, in `IS [NOT] DISTINCT FROM`, `ANY`/`ALL`/`SOME`, a later item of an `IN` or `ARRAY` list and the first arm of `CASE column WHEN`. Not read: the value left of the column, literals joined in Go, `CASE $2 WHEN`, a parameter in `IS [NOT] DISTINCT FROM` or beside `<`, `<=`, `>`, `>=`, a parameter right of the typed value (`3 = $2`), the `THEN` and `ELSE` values of a `CASE`, a column in plain parentheses, a column inside another function or double quotes, `LIKE`. An `Allow` entry names file and text with a reason, and fails when it matches nothing. |
| `textcheck` | `Refused(text)`: whether a public text holds a phone number, a link, an email address or a word of `words.txt`. It never returns the text. |
| `staffperm` | The permissions of staff (`Permissions`, `All`, `Known`, `Grantable`, `ViewOf`), held against `contracts/testdata/staff-permissions.json`. |
| `testkit` | Postgres and Redpanda containers (`RestartableRedpanda` can be stopped and started again), `WaitServing`, `SharedPostgres` + `Schema`, `CheckFieldLimits` (the form limits of a service against `contracts/testdata/field-limits.json`), `FreePort`, `Eventually`, `Recorder`, `Produce`/`ReadAll`, and `GoldenEvent`/`MatchGoldenEvent`: one JSON file of an event that the producer's and the consumer's tests share. For a unit with a database: `MigratedDB(t)` gives a test its own migrated database and `EmptyDB(t)` one without migrations, each with the URLs `App` (the service role: rows only) and `Owner` (may change the schema); `CheckMigrations(t)` checks the migration folder of the unit. |

`examples/hello` is the reference service. It wires `config`, `logx`, `otelx`, `healthx`, `postgres`, `auth`, `grpcx` and `lifecycle`; it has no Kafka, outbox, flags or upstream client.

## How a service adopts it

1. Create the service in the root module, at `contexts/<context>/<unit>`, without a `go.mod`, a `buf.gen.yaml` or a Dockerfile. It imports these packages from source, so there is no version to pick, no `replace` and no vendored copy.
2. gRPC stubs come from `gen/`, which `make proto` writes from `contracts/buf.gen.yaml` for every package of the contract. `gen/` is gitignored.
   The service has no Makefile: the root `Makefile` runs it and passes `packages/go/.golangci.yml` as the lint config.
3. Copy `examples/hello` as the starting layout: `cmd/<binary>/main.go`, `internal/app`, `internal/config`, `internal/rpc`.
4. From the repository root run `make check UNIT=<service directory>`; `make help` lists the targets. If the main binary is not `cmd/server`, add a `BIN_<unit>` line to the root `Makefile`.
5. The image is built by `infra/docker/go.Dockerfile` with `UNIT=<service directory>`; it holds every binary under `cmd/` and starts `/server`.

Kubernetes probes: set `probes.livenessService: liveness` in the chart values so the liveness probe uses the `liveness` health service.

A change here reaches every service of the root module in the same commit, so run the suites of those services with it.

## Unreleased rules

- Broker outage: `consume.Consumer` and `consume.BatchConsumer` keep running. An offset commit or a dead-letter write that fails with a transient broker error is retried with backoff (`BaseBackoff` doubling to `MaxBackoff`) until it succeeds or the context ends; the handler does not run again and nothing is polled meanwhile. `Run` returns only at context end or on an error that no retry can fix, such as a failed authorization. Records whose commit was still open at shutdown, or when the group replaced the member, are redelivered, so handlers stay idempotent. A write is logged at WARN per attempt and at ERROR after the tenth.
- Missing topics: a commit for a topic that does not exist is retried for 20 s, then logged at ERROR and dropped, so the consumer's other topics go on. A missing dead-letter topic blocks the consumer, because dropping that write would lose the record.
- `Consumer.Check` and `BatchConsumer.Check` are `healthx` checks that fail while such a write is failing, for 30 s after a fetch error, and when no broker answers a ping. Register them in a process whose only job is consuming. In a service that also answers requests they would take it out of rotation during a Kafka outage.
- Closing: push `kafkax.Closer(client)` on the `lifecycle.Stack` for every consumer client. It leaves the group, and gives up when the shutdown context ends or after `kafkax.CloseTimeout` (10 s); the broker then drops the member at its session timeout.
- First probe: the overall health status is NOT_SERVING from `healthx.New` until the first probe of `Run` has passed. `liveness` is SERVING from the start.

## v1.2.0 rules

- `grpcx.Rule` has optional `Reason` and `Domain`. Set both or neither: `NewErrorTable` returns an error otherwise. `Reason` is a stable UPPER_SNAKE_CASE name that a client may branch on, `Domain` is the service name:

  ```go
  grpcx.Rule{Target: order.ErrPriceChanged, Code: codes.FailedPrecondition, Message: "price changed", Reason: "PRICE_CHANGED", Domain: "order"}
  ```

  A match attaches one `google.rpc.ErrorInfo` detail with the reason, the domain and the optional `Metadata` of the rule. Clients read the detail and never the message text, so a message can be reworded and a reason cannot.
- A match on a rule with a reason logs `error rule matched` once at Info with `method`, `code`, `reason` and `err`, the full wrapped error that the caller does not see. The SDK adds no principal id, metadata or payload, but it does not scrub `err`: do not format ids or contact data into errors (see v1.0.2 rules).
- A rule without a reason sends the same status as before and logs nothing.

## v1.1.0 rules

- Retry window: `consume.Options.RetryBudget` is how long a failing record is retried, counted from its first failure, with backoff from `BaseBackoff` (100 ms) doubling to `MaxBackoff` (30 s). With neither `MaxAttempts` nor `RetryBudget` set the window is `consume.DefaultRetryBudget` (5 minutes). `MaxAttempts` alone keeps the attempt-count behaviour and ignores the default window. With both set, the first limit reached dead-letters the record, so `MaxAttempts: 1000` with `RetryBudget: 1s` stops after about a second. `BatchConsumer` follows the same rules. While a record retries, its partition and the group's rebalances wait: keep `MaxPollRecords` times the window within the group's rebalance timeout.
- Single records of a batch: a `BatchHandler` that has handled its batch except for some records returns `consume.PartialError{{Index: i, Err: err}}`. Only those records go to the dead-letter topic, each with its own error, then the batch is committed and the handler is not called again. Do the writes for the other records first. An index outside the batch dead-letters the whole batch.
- Panics: a panic in a consumer handler or batch handler is recovered, logged with its stack and treated as `Permanent` (dead-lettered, consumer continues). A panic in a `lifecycle.Every` task is logged and the next tick runs. A panic in a component makes `lifecycle.Run` shut down the others in order and return an error.
- Redrive: `consume.Redrive(ctx, client, producer, consume.RedriveOptions{TargetTopic, Max, DryRun, Logger, KeyFP})` republishes the records of a dead-letter topic to the topic in their `dlq-source-topic` header (or to `TargetTopic`), keeping key, value and headers except those starting with `dlq-`. Offsets are committed per polled batch, only for republished records, so a failed publish is read again by the next run. A record without a target is skipped and committed. It stops at the end offsets seen at start, at `Max`, or when `ctx` ends. The command reads `ENV` and `KAFKA_BROKERS` from the environment and prints the report as one JSON line:

  ```sh
  ENV=prod KAFKA_BROKERS=broker:9092 go run ./packages/go/cmd/dlq-redrive \
    -dlq-topic orders.payments.dlq -dry-run
  ENV=prod KAFKA_BROKERS=broker:9092 go run ./packages/go/cmd/dlq-redrive \
    -dlq-topic orders.payments.dlq -max 100
  ```

  Flags: `-dlq-topic` (required), `-group` (default `<dlq-topic>.redrive`), `-target-topic`, `-max` (0 means no limit), `-dry-run`. Fix the cause of the failures first, or the records return to the DLQ.
- `grpcx.Status` order: (1) an error that itself is a gRPC status with a code other than `Unknown` is returned unchanged; (2) `context.Canceled` and `DeadlineExceeded`; (3) the first `ErrorTable` rule that matches with `errors.Is`; (4) Postgres unique violation to `AlreadyExists`; (5) an error wrapping a gRPC status with code `NotFound`, `InvalidArgument`, `FailedPrecondition`, `AlreadyExists`, `ResourceExhausted`, `Unavailable`, `DeadlineExceeded` or `Canceled` keeps the code with a fixed message and is logged at Warn; (6) everything else, including a wrapped `PermissionDenied` or `Unauthenticated`, becomes `Internal` "internal error". Upstream text never reaches the caller from steps 2 to 6; add an `ErrorTable` rule for any other mapping.
- Outbox backlog: the relayer registers the observable gauge `outbox.rows` (unit `{row}`) on `RelayerOptions.Meter` (default: the global meter provider) while `Run` is active; `Store.RegisterMetrics(meter)` does the same for a service that reads its own store. The attribute `state` is `pending`, `backing_off` or `parked`. Alert when `outbox.rows{state="parked"} > 0`: a parked row blocks its aggregate until `Store.Requeue` or `Store.RequeueParked`.
- Parked outbox rows: `Store.ListParked(ctx, filter, limit)` and `Store.CountParked(ctx, filter)` show what a `RequeueFilter` (`EventID`, `Topic`, `ErrorContains`) matches, without payload and aggregate id. The command `cmd/outbox-requeue` reads `DATABASE_URL`, prints the matching rows and their number as one JSON line, and changes them only with `-apply`:

  ```sh
  DATABASE_URL=postgres://... go run ./packages/go/cmd/outbox-requeue \
    -table order_outbox_events -error-contains "MESSAGE_TOO_LARGE"
  DATABASE_URL=postgres://... go run ./packages/go/cmd/outbox-requeue \
    -table order_outbox_events -error-contains "MESSAGE_TOO_LARGE" -apply
  ```

  Flags: `-table` (required), exactly one of `-event-id`, `-topic`, `-error-contains` and `-all`, `-limit` (rows printed, default 100; `-apply` requeues all that match), `-apply`. `-topic` finds only rows that name a topic of their own. Fix the cause first, or the rows are parked again. Exit code 2 means wrong flags, 1 a failed run.
- `ENV` must be one of `local`, `test`, `staging`, `stage`, `prod`, `production` (the strict values case-insensitively); any other value, such as `prd`, fails `Load`.

## v1.0.2 rules

- Environment: `MOCK_DATA` (comma-separated adapter names; refused when `Runtime.IsStrict()`), `UPSTREAM_AUDIT_ADDR` (required when strict), `LOG_KEY_FP_SECRET` (HMAC key for the `key_fp` fingerprint that `consume` and `kafkax` log instead of the raw key).
- No enable flag: the SDK has no `*_ENABLED` switch for any dependency. A service that needs a dependency requires it; use `mockdata` for local data.
- Do not format ids or keys into errors: raw keys are scrubbed from logged and DLQ error text, but an id interpolated into an error string leaks through every other sink. Return sentinel errors and log ids as attributes.
- `grpcx.Status` maps a Postgres unique violation (SQLSTATE 23505) to `AlreadyExists` without exposing the detail.
- The vendoring tooling (`sync-go-sdk.sh`, `check-go-sdk-vendor.sh`) is removed; there is no `third_party/go-sdk` copy.

## Copying from examples/hello

The layout, wiring order and test conventions are in ADR-0016; `examples/hello` is the working version of them.

1. Copy `examples/hello` into the service and rename the import paths, the binary under `cmd/`, and `const service` in `internal/app/app.go`.
2. Keep `cmd/<binary>/main.go` as is; it owns signals, settings and the exit code:

   ```go
   func main() {
   	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
   	defer stop()

   	s, err := config.Load()
   	if err != nil {
   		log.Fatal(err)
   	}
   	if err := app.Run(ctx, s); err != nil {
   		log.Fatal(err)
   	}
   }
   ```
3. In `internal/config`, keep `Settings`, `Validate`, `Load` and `TestEnvExampleInSync`; add service fields and their keys to `.env.example` at the service root.
4. Replace `internal/rpc/hello.go` (a hand-built `grpc.ServiceDesc`, used only to avoid codegen) with your generated registration, and `internal/greeter` with your domain packages. Handlers stay thin: `auth.Require*`, domain call, `grpcx.Status` with your `ErrorTable`. Reflection is off unless `GRPC_REFLECTION_ENABLED=true` (local or test only); it only describes methods once the service has generated descriptors.
5. Drop `internal/store` and `migrations/` if the service has no database. Otherwise put the migrations (`NNNN_name.up.sql`/`.down.sql`) in `contexts/<context>/migrations/<unit>/`, not in the service: the image of `infra/docker/migrations.Dockerfile` applies them in the migrate job, never at boot, and a test `TestMigrationFolder` calls `testkit.CheckMigrations(t)`. Only this example embeds its SQL. Add `internal/events` only when needed.
6. Set goimports `local-prefixes` to your module path (the shared `.golangci.yml` uses `github.com/buidangphuc`).
7. Tests: see ADR-0016 ("Tests") for ports, `grpcx.ServeListener`, `logx.NewTo` and `GO_SDK_REQUIRE_DOCKER`.

## Upgrading to v1

v1 changes API and configuration on purpose; there are no deprecated aliases. The sections below list every breaking change since `go-sdk/v0.2.1`; "From v0.1.1" has the older ones. They are history for this repo: every service builds these packages from source, so there is no tag to upgrade to.

### Renames

| Before | After |
|---|---|
| import `pkg/pgx`, package `pgx` | `pkg/postgres`, package `postgres` (no more `jpgx` alias next to jackc/pgx) |
| `upstream.Dial(addr, opts...)` | `upstream.NewClient(addr, opts...)` |
| `Principal.Type string` | `auth.PrincipalType`; compare with `auth.TypeUser`, `TypeService`, `TypeAnonymous` (convert with `string(...)` where a plain string is needed) |

### Configuration

- `ENV` is required and has no default; it used to default to `local`. An unset `ENV` now fails `Load`, and `IsLocal()` is true only for `local` or `test`. Add `ENV=` to every deployment and to `.env.example`. `OpenOrLocal` is removed; a service opens its pool with `postgres.Open` and uses `mockdata` for local data.
- `Load` calls `Validate()` on every nested or embedded group and joins the errors. A `Settings` that wrapped `Postgres.Validate()` by hand can drop it; one that embeds several groups no longer needs to pick which `Validate` is promoted.
- `KAFKA_BROKERS` loses its tag default and is required when `ENV` is staging, stage, prod or production (`Runtime.IsStrict`); a local or test `ENV` still gets `localhost:9092`. `Load` applies this through `ResolveFor(Runtime)` on `Kafka`, using the `Runtime` embedded in (or held by) your `Settings`; add `KAFKA_BROKERS` to every deployment that uses it.
- `FEATURE_FLAGS_ENABLED` and `config.Flags.Enabled` are removed: flags have no on/off switch. A service always evaluates through Flipt at `FLIPT_ADDR` (default `localhost:9000`), and an unreachable Flipt makes every evaluation return the default written in code. Drop the variable from env files and manifests; set `FLIPT_ADDR` where Flipt runs.
- Every duration is a Go duration (`time.Duration` fields, values like `30s` or `500ms`) and the keys lose their unit suffix. Defaults keep their value.

| Old key (field) | New key (field) | Default |
|---|---|---|
| `SHUTDOWN_GRACE_SECONDS` (`GRPC.ShutdownGraceSeconds float64`, method `ShutdownGrace()`) | `SHUTDOWN_GRACE` (`GRPC.ShutdownGrace`) | `10s` |
| `SHUTDOWN_DRAIN_DELAY_SECONDS` (`GRPC.DrainDelaySeconds float64`, method `DrainDelay()`) | `SHUTDOWN_DRAIN_DELAY` (`GRPC.DrainDelay`) | `0s` |
| `OUTBOX_CLAIM_LOCK_SECONDS` (`Outbox.ClaimLockSeconds int`) | `OUTBOX_CLAIM_LOCK` (`Outbox.ClaimLock`) | `60s` |
| `FEATURE_FLAGS_EVAL_TIMEOUT_MS` (`Flags.EvalTimeoutMS int`) | `FEATURE_FLAGS_EVAL_TIMEOUT` (`Flags.EvalTimeout`) | `500ms` |
| `OUTBOX_MAX_ATTEMPTS` (`Outbox.MaxAttempts int`) | removed: the relayer has no attempt limit; use `RelayerOptions.AlertAfter` | |

  `OUTBOX_POLL_INTERVAL` was already a Go duration. The `ShutdownGrace()` and `DrainDelay()` methods are gone: read the fields. The database has no enable flag (no `DATABASE_ENABLED`); reflection is opt-in through `GRPC_REFLECTION_ENABLED`, which is accepted only when `ENV` is local or test.

### API signatures

| Package | Before | After |
|---|---|---|
| `grpcx` | `ErrorTable map[error]codes.Code` | `NewErrorTable(Rule{Target, Code, Message}...) (ErrorTable, error)`, ordered, first `errors.Is` match wins. An empty `Message` sends `Target.Error()`, not the wrapped chain. `context.Canceled` and `DeadlineExceeded` map to their codes and log at Info. |
| `grpcx` | any `x-request-id` accepted | kept only if at most 128 characters of `[A-Za-z0-9._-]`, else a new id is generated |
| `healthx` | `New(interval, logger) *Health` | `(*Health, error)`; the interval must be positive |
| `lifecycle` | (new in v1) | `Every(interval, fn, opts...) (Component, error)`; shutdown of components and closers shares one `ShutdownGrace`, with `Options.CloseGrace` reserved for the closers |
| `consume` | `NewConsumer(...) *Consumer` | `NewConsumer(...) (*Consumer, error)`; `Options.DLQTopic` is required |
| `consume` | `NewDedupe(table) Dedupe`, `DedupeSchemaSQL(table) string`, `Seen(ctx, pgx.Tx, ...)` | `NewDedupe(table) (Dedupe, error)`, `DedupeSchemaSQL(table) (string, error)`, `Seen(ctx, Executor, ...)`, new `Processed(ctx, Querier, ...)` |
| `consume` | `Record{Topic, Key, Value, Headers map[string]string, Offset}` | `Record{Topic, Partition, Offset, Timestamp, Key, Value, Headers []Header}`; use `Record.Header(key)`. Duplicate headers are kept. DLQ records carry source partition, offset and group headers. |
| `consume` | handler ctx is the poll loop's; commit after every record | handler ctx carries the W3C trace context and request id of the record (batch handlers get a span linked to each record); offsets are committed once per fetch |
| `consume` | (batch consumer new) | `NewBatchConsumer(...) (*BatchConsumer, error)`; a failing batch retries within `BatchOptions.MaxAttempts` and `RetryBudget` (neither set: 5 minutes, see v1.1.0 rules), then goes to the DLQ |
| `outbox` | `Publisher.Publish(ctx, topic, key, value)` | `Publisher.PublishRecord(ctx, *kgo.Record)`; `kafkax.Producer` satisfies both. Records carry the `kafkax` header constants `event-id`, `event-type`, `x-request-id` and `traceparent` (stored at enqueue); the v0 names `event_id` and `event_type` are gone, and the outbox has no header constants of its own. |
| `outbox` | any order; a failed row did not hold back later rows | per aggregate in order: a row is not claimed while an older unpublished row of the same aggregate exists (a parked row blocks its aggregate until `Store.Requeue`). One pass publishes up to `BatchSize` consecutive rows of an aggregate and stops that aggregate at its first failure; an aggregate whose head is parked or backing off is never scanned. The relay batch is bounded by half the claim lock, and each mark has its own `RelayerOptions.MarkTimeout`. |
| `outbox` | any publish error counted toward `MaxAttempts`, then parked | every error retries forever with capped exponential backoff, logged at ERROR once `RelayerOptions.AlertAfter` (default 10) attempts have failed; only an error permanent for the record parks at once: `MessageTooLarge`, `RecordListTooLarge`, `CorruptMessage`, `InvalidRecord`, `InvalidTimestamp`, or any error a custom `Publisher` wraps in `outbox.Permanent`. Unknown topic, authorization and other topic or cluster errors retry, so one missing topic cannot park every aggregate. `Store.RequeueParked(ctx, RequeueFilter{Topic, ErrorContains})` requeues parked rows in bulk. The head scan rotates through the aggregates (cursor with wrap-around), so a busy key cannot starve the others. A budget that expires mid-publish releases the row without counting an attempt. A row with no topic is logged at ERROR and pushed back by one `ClaimLock`, without an attempt. `NewRelayer` rejects `3*MarkTimeout >= ClaimLock/2`; the default `MarkTimeout` is the smaller of 10s and `ClaimLock/8`. |
| `outbox` | `NewStore(pool, table) *Store` and `NewRelayer(...) *Relayer` panic or do not validate; `SchemaSQL(table) string` | `NewStore(pool, table) (*Store, error)`, `NewRelayer(...) (*Relayer, error)` (nil store or publisher, negative or inconsistent options are errors), `SchemaSQL(table) (string, error)`; new `Store.Requeue(ctx, eventID)`, `Store.Stats(ctx)`, `Store.RequeueParked`. Table names are at most 41 characters. |
| `outbox` | `Row` had no topic | optional `Row.Topic` overrides `RelayerOptions.Topic`; an empty `EventID` returns `ErrEmptyEventID`; new `Store.Purge(ctx, olderThan)`. The `principal` column is no longer written. |
| `resilience` | `Retry(o) failsafe.Policy[any]`, `Breaker(o) failsafe.Policy[any]`, `Do(ctx, fn, ...failsafe.Policy[any])` | `Retry(o) (Policy, error)`, `Breaker(o) (Policy, error)`, `Do(ctx, fn, ...Policy)` with an SDK `Policy`. Zero options now take defaults (3 attempts, 100ms to 5s backoff, breaker threshold 5, delay 30s); negative values are rejected; `Do` returns an error for a zero `Policy`. |
| `resilience` | `Retryable` was a deny-list: plain errors and Internal were retried | allow-list: only Unavailable, ResourceExhausted, Aborted and DeadlineExceeded are retried; everything else is not. Pass `RetryOptions.RetryIf` to change that. |
| `flags` | `BooleanEnabled(ctx, flag, def)`; targeting key fixed to `"system"` | `BooleanEnabled(ctx, flag, def, opts ...EvalOption)` on `Evaluator`; the key defaults to the principal id in ctx (`anonymous` without one); `WithTargetingKey`, `WithAttributes`. Fakes that implement `Evaluator` need the new signature. `Close` shuts down only its own provider. `NewWithProvider(ctx, p, timeout, logger)` takes the same leading arguments as `New`. |
| `kafkax` | `NewConsumerClient` | group clients are built with `kgo.BlockRebalanceOnPoll`; `NewProducer` sets a 30s `RecordDeliveryTimeout` by default |

`BlockRebalanceOnPoll` needs a call to `Client.AllowRebalance()` after each fetch is committed. `consume.Consumer` and `consume.BatchConsumer` do it. A service that polls a group client from `kafkax.NewConsumerClient` directly must call `AllowRebalance()` itself, or the group stops rebalancing. Close the client with `kafkax.Closer`; a plain `Close` blocks while a poll holds rebalances.

### Outbox table

`outbox.SchemaSQL(table)` creates the table of a service that has none.

`seq` orders events: `created_at` is the transaction start, so events enqueued in one transaction tie on it.

Parked rows: alert on `Store.Stats(ctx).Parked` (a parked row blocks its aggregate). After fixing the cause, `Store.Requeue(ctx, eventID)` resets one row; `Store.RequeueParked(ctx, outbox.RequeueFilter{Topic: ..., ErrorContains: ...})` resets every parked row that matches; the command `cmd/outbox-requeue` does it from a shell. Do not edit rows by hand. Only an error permanent for the record parks a row (`MessageTooLarge`, `RecordListTooLarge`, `CorruptMessage`, `InvalidRecord`, `InvalidTimestamp`, or one a custom `Publisher` wraps in `outbox.Permanent`); everything else retries and is logged at ERROR after `RelayerOptions.AlertAfter` attempts.

### From v0.1.1

Everything above applies, plus these packages first appeared after v0.1.1 and need no migration, only adoption: `consume`, `kafkax`, `outbox`, `upstream`, `flags`. The v0.1.1 `GRPC`, `Postgres` and `OTel` groups kept their keys apart from the renames above, and `GRPC.Validate()` now rejects a zero `GRPC_PORT`.

### Notes

- `flags` uses `github.com/open-feature/go-sdk/openfeature/isolated`, which upstream marks experimental. It gives each client its own provider and lets `Close` stop only that one; a future upstream change may need a small adaptation in `flags`.

## Module layout

`testkit` and the golangci-lint `tool` directive are in the root module (`go.mod` at the repository root), like every other package here. Moving them to separate modules was evaluated for v1 (review finding m16), when the SDK was its own module, and rejected:

- A second module for `testkit` or the tooling would need its own require in every service and its own release tag.
- The cost they would save is only module-graph size: `go mod tidy` in a service prunes what its packages do not import, so a service that does not import `testkit` does not build testcontainers.

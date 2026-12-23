## ADDED Requirements

### Requirement: The shared Go packages are source of the root module

The shared Go packages SHALL be source of the root module under `packages/go`, and no release tag SHALL be made after `v1.2.0`. Every service SHALL import them from source and SHALL NOT use a released copy, a `replace` directive or a `third_party/go-sdk` directory. `packages/go/README.md` and `packages/go/CHANGELOG.md` SHALL name the same last release. The repository SHALL NOT contain `platform-core/tools/sync-go-sdk.sh`, `platform-core/tools/check-go-sdk-vendor.sh` or their tests.

#### Scenario: The packages belong to the root module
- **WHEN** the root `go.mod` and every `.go` file under `packages/go` are read
- **THEN** the module line is `github.com/buidangphuc/agora`, `packages/go` has no `go.mod`, and no file imports the released SDK path or `github.com/buidangphuc/platform-core/`
- **VERIFIED BY**: `packages/go` `TestPackagesBelongToTheRootModule`

#### Scenario: The last release is documented
- **WHEN** the first release heading of `CHANGELOG.md` and the release line of `README.md` are read
- **THEN** both name `v1.2.0`
- **VERIFIED BY**: `packages/go` `TestLastReleaseIsDocumented`

#### Scenario: Vendoring tooling is gone
- **WHEN** the files `platform-core/tools/sync-go-sdk.sh`, `sync-go-sdk_test.sh`, `check-go-sdk-vendor.sh` and `check-go-sdk-vendor_test.sh` are looked up
- **THEN** none exists and no workflow or `ci_local.sh` references them, otherwise the test fails
- **VERIFIED BY**: `packages/go` `TestVendoringToolingIsRemoved`

### Requirement: Outbox rows publish in order and carry headers

`outbox.Publisher` SHALL be `PublishRecord(ctx, *kgo.Record) error`. The relayer SHALL publish every row as a record keyed by `AggregateID`, on the row's `Topic` or else the relayer's `Topic`, with the `kafkax` headers `event-id`, `event-type`, `x-request-id` and the `traceparent` stored at enqueue. Order SHALL hold per aggregate: a row SHALL NOT be claimed while an older unpublished row of the same aggregate exists, whether it is backing off, leased or parked; other aggregates SHALL NOT be held back. One relay batch SHALL be bounded by half of `Outbox.ClaimLock` (`OUTBOX_CLAIM_LOCK`). `EnqueueTx` SHALL reject an empty `EventID` with `ErrEmptyEventID`, and `Store.Purge(ctx, olderThan)` SHALL delete only published rows older than the duration. Only record-level errors (`MessageTooLarge`, `RecordListTooLarge`, `CorruptMessage`, `InvalidRecord`, `InvalidTimestamp`, or an error wrapped with `outbox.Permanent`) SHALL park a row; every other error SHALL retry with capped backoff, logging at ERROR once attempts exceed `RelayerOptions.AlertAfter`. `Store.Requeue` and `Store.RequeueParked` SHALL return parked rows to pending with attempts reset. The head scan SHALL resume after the last claimed aggregate and wrap around, so every aggregate is served. `SchemaSQL` SHALL create the table of a service that has none.

#### Scenario: Rows of one aggregate publish in enqueue order
- **WHEN** several rows of one aggregate are enqueued, some in the same transaction
- **THEN** they are published in enqueue order
- **VERIFIED BY**: `packages/go/pkg/outbox` `TestOrderPerAggregate`

#### Scenario: A failing row blocks its own aggregate only
- **WHEN** an older row of aggregate A fails and rows of A and B are pending
- **THEN** B's rows are published and A's newer rows wait
- **VERIFIED BY**: `TestFailingRowBlocksItsAggregateOnly`

#### Scenario: Topic-level errors do not park rows
- **WHEN** publishing fails with `UnknownTopicOrPartition` or a topic authorization error
- **THEN** the row backs off and stays pending, and a `MessageTooLarge` error parks it
- **VERIFIED BY**: `TestPublishErrorClassification`

#### Scenario: High aggregate keys are not starved
- **WHEN** more aggregates have a backlog than the batch size
- **THEN** every aggregate publishes a row within a bounded number of passes
- **VERIFIED BY**: `TestHeadScanCursorServesEveryAggregate`

#### Scenario: A parked row keeps blocking its aggregate
- **WHEN** a row of aggregate A is parked as failed
- **THEN** newer rows of A are not claimed
- **VERIFIED BY**: `TestParkedRowBlocksItsAggregate`

#### Scenario: Published records carry the headers
- **WHEN** a row is enqueued in a context with a request id and a trace
- **THEN** the published record has `event-id`, `event-type`, `x-request-id` and `traceparent` headers
- **VERIFIED BY**: `TestPublishedRecordCarriesHeaders`

#### Scenario: A row topic overrides the relayer topic
- **WHEN** one row names a topic and another does not
- **THEN** the first goes to its topic and the second to the relayer's
- **VERIFIED BY**: `TestRowTopicOverridesRelayerTopic`

#### Scenario: A blocked broker cannot outlive the claim lock
- **WHEN** the publisher blocks
- **THEN** `RelayOnce` returns before the claim lock expires and the rows are released
- **VERIFIED BY**: `TestRelayBatchBoundedUnderBlockingPublisher`

#### Scenario: Empty event ids are rejected
- **WHEN** `EnqueueTx` gets a row with an empty `EventID`
- **THEN** it returns `ErrEmptyEventID` and inserts nothing
- **VERIFIED BY**: `TestEnqueueRejectsEmptyEventID`

#### Scenario: Purge removes old published rows only
- **WHEN** `Purge` runs over published, pending and recent rows
- **THEN** only published rows older than the duration are deleted
- **VERIFIED BY**: `TestPurgeDeletesOnlyOldPublishedRows`

#### Scenario: The schema upgrades an old table
- **WHEN** `SchemaSQL` is applied to a table created by v0.2.1
- **THEN** the new columns and indexes exist and old rows keep working
- **VERIFIED BY**: `TestSchemaSQLUpgradesTableFromOldSchema`

## MODIFIED Requirements

### Requirement: The make rules and the lint configuration have one copy

The root `Makefile` and `packages/go/.golangci.yml` SHALL be the only copies of the make rules and the lint configuration of the Go units. `make proto` SHALL generate the Go code of the whole contract. A target that works on one unit SHALL take it as `UNIT=<directory>` and SHALL fail when `UNIT` is missing or names no Go unit. A Go unit SHALL NOT hold a `Makefile`, a `go-service.mk` or a `.golangci.yml`. The root `Makefile` SHALL also hold the gate of the proto contract and of the provisioned dashboards. The shared `.golangci.yml` SHALL NOT contain a `service-local` block; a service-specific exclusion SHALL be a rule scoped by the directory of the service. The goimports `local-prefixes` SHALL be `github.com/buidangphuc`.

#### Scenario: Shared lint file has no service-local block and one prefix
- **WHEN** `.golangci.yml` is parsed
- **THEN** it has no `BEGIN service-local` marker, and `local-prefixes` equals `github.com/buidangphuc`
- **VERIFIED BY**: `packages/go` `TestSharedLintConfigIsServiceNeutral`

#### Scenario: Service exclusions are path-scoped
- **WHEN** every exclusion rule of `.golangci.yml` that names a service is read
- **THEN** each carries a `path` that starts with the directory of a service, and a rule without a `path` does not name a service
- **VERIFIED BY**: `packages/go` `TestServiceExclusionsArePathScoped`

#### Scenario: A unit target without a Go unit is refused
- **WHEN** a unit target such as `check` runs without `UNIT`, and then with `UNIT=no-such-unit`
- **THEN** each run exits non-zero, the first names `UNIT=` and the second names the unknown directory
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_makefile.py` `test_a_unit_target_refuses_a_missing_or_unknown_unit`

#### Scenario: Every Go unit has the full gate and no build file of its own
- **WHEN** `make -n check UNIT=<unit>` runs for every Go unit of `units.yaml`, and the files of these units are listed
- **THEN** each plan has vet, lint with the shared configuration, race tests with Docker required and the environment example check, and no unit holds a `Makefile`, `make/`, `go-service.mk` or `.golangci.yml`
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_makefile.py` `test_every_go_unit_runs_the_full_gate_from_the_root`, `test_no_go_unit_holds_its_own_make_or_lint_file`

#### Scenario: The contract gate runs from the root
- **WHEN** `make -n contract-check` runs at the repository root
- **THEN** the plan has `buf lint`, `buf breaking` and the dashboard checker
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_makefile.py` `test_the_contract_gate_lints_compares_and_checks_dashboards`

#### Scenario: The Go code of every unit comes from one template
- **WHEN** `make -n proto` runs at the repository root
- **THEN** the plan is one `buf generate` in `contracts`
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_makefile.py` `test_the_go_code_of_every_unit_comes_from_the_one_template`

## REMOVED Requirements

### Requirement: Services require the SDK at a git tag

**Reason**: The packages are source of the root module and get no new tag (ADR-0023).
**Migration**: "The shared Go packages are source of the root module" keeps the vendoring scenario.

### Requirement: Outbox rows publish in order with headers

**Reason**: The steps that upgrade a table of an SDK older than v1 are deleted. Every service creates its outbox table in its one initial migration, so no older table exists.
**Migration**: None. "Outbox rows publish in order and carry headers" keeps every other rule and scenario.

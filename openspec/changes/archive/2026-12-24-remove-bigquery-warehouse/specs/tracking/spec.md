## REMOVED Requirements

### Requirement: Idempotent warehouse evolution and GA4 view

**Reason**: The scenarios about the BigQuery migration describe a deleted adapter.

**Migration**: Replaced by "Idempotent DuckDB evolution and GA4 view" in this capability, with the scenarios about DuckDB unchanged.

### Requirement: The warehouse target is swappable behind a WarehouseWriter seam

**Reason**: The BigQuery driver had no query path, no export and no erasure, nothing was deployed with it, and every new column needed a second schema.

**Migration**: Replaced by "The warehouse is one DuckDB file" in this capability. `WAREHOUSE_DRIVER`, `BIGQUERY_DATASET` and `BIGQUERY_TABLE` are removed and ignored. `BIGQUERY_PROJECT` stays: it is the billing project of the GA4 export import.

## ADDED Requirements

### Requirement: The warehouse is one DuckDB file

The `analytics` consumer SHALL store tracking events and facts in the DuckDB file at `DUCKDB_PATH` and in no other warehouse. No setting SHALL select another warehouse. The process that writes the file SHALL always answer the query RPCs of `AnalyticsQueryService` and SHALL always run the listing, engagement and erasure consumers.

#### Scenario: The removed driver settings have no effect
- **WHEN** `config.Load` runs with `WAREHOUSE_DRIVER` set to `bigquery` or to an unknown name, and with `BIGQUERY_DATASET` and `BIGQUERY_TABLE` set
- **THEN** it succeeds and returns the same settings as without them
- **VERIFIED BY**: `contexts/analytics/analytics/internal/config/config_test.go` `TestRemovedWarehouseDriverSettingsAreIgnored`

#### Scenario: The query service is served whatever the removed driver setting says
- **WHEN** the consumer starts with a leftover `WAREHOUSE_DRIVER=bigquery` and an anonymous caller asks for `GetSellerFunnel`
- **THEN** the call returns `Unauthenticated`, not `Unimplemented`, and the overall health status is SERVING
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/run_test.go` `TestQueryServiceIsServedWhateverTheRemovedDriverSays`

### Requirement: Idempotent DuckDB evolution and GA4 view
The DuckDB writer SHALL add the new tracking columns with `ADD COLUMN IF NOT EXISTS` on startup, SHALL take its columns from `warehouse.Schema`, and SHALL expose a `ga4_events` view with the GA4 names of the events and columns.

#### Scenario: DuckDB migrates a legacy database
- **WHEN** the worker opens a database whose `tracking_events` lacks the new columns, twice in a row
- **THEN** both opens succeed, every new column exists once, and prior rows are preserved with NULL in the new columns
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/duckdb_test.go` TestOpenMigratesLegacyTrackingColumns_DuckDBMigratesALegacyDatabase

#### Scenario: A failed schema statement stops the start
- **WHEN** DuckDB refuses a `CREATE` or `ALTER` statement at start
- **THEN** opening the warehouse fails with an error that names the statement and no later statement runs
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/schema_test.go` `TestEnsureSchema_StopsAtTheFailingStatementAndNamesIt`

#### Scenario: Schema parity
- **WHEN** the start statements of the DuckDB writer are compared with `warehouse.Schema`, and the columns of `ga4_events` are read
- **THEN** there is one column statement per schema column in the same order, and the view names `position` as `index` and `event_type` as `event_name`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/schema_test.go` `TestEnsureSchema_RunsTablesThenMigrationsThenViews`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/ga4_test.go` `TestGA4EventsViewUsesGA4ColumnNames`

#### Scenario: Funnel purchases count distinct transaction ids
- **WHEN** `GetSellerFunnel` runs for a seller with 3 `purchase` events sharing `transaction_id=o-1` and 1 `purchase` with `transaction_id=o-2`
- **THEN** the response has `purchases=2`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/service_test.go` TestGetSellerFunnel_CheckoutPurchase (case "Funnel purchases count distinct transaction ids")

#### Scenario: Funnel projects checkout and purchase
- **WHEN** `GetSellerFunnel` runs for a seller with 2 `begin_checkout` and 1 `purchase` events
- **THEN** the response has `begin_checkouts=2` and `purchases=1`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/service_test.go` TestGetSellerFunnel_CheckoutPurchase (case "Funnel projects checkout and purchase")
